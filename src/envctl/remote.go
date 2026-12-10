package envctl

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

// RemoteConfig describes how to reach a machine over SSH. Commands run over
// SSH and files move over SFTP, both on one connection.
type RemoteConfig struct {
	// Addr is "host" or "host:port". The port defaults to 22.
	Addr string
	User string

	// At least one of PrivateKey and Password is required.
	// PrivateKey is a PEM-encoded key; Passphrase unlocks it if encrypted.
	PrivateKey []byte
	Passphrase []byte
	Password   string

	// Host key verification is mandatory. Set exactly one of these.
	// KnownHostsFile is a path to an OpenSSH known_hosts file.
	KnownHostsFile string
	// HostKeyCallback is for callers that pin a key themselves.
	HostKeyCallback ssh.HostKeyCallback

	// ConnectTimeout bounds the TCP connect and SSH handshake. Default 15s.
	ConnectTimeout time.Duration
}

func (c RemoteConfig) authMethods() ([]ssh.AuthMethod, error) {
	var methods []ssh.AuthMethod
	if len(c.PrivateKey) > 0 {
		var (
			signer ssh.Signer
			err    error
		)
		if len(c.Passphrase) > 0 {
			signer, err = ssh.ParsePrivateKeyWithPassphrase(c.PrivateKey, c.Passphrase)
		} else {
			signer, err = ssh.ParsePrivateKey(c.PrivateKey)
		}
		if err != nil {
			return nil, fmt.Errorf("%w: private key: %v", ErrInvalidArg, err)
		}
		methods = append(methods, ssh.PublicKeys(signer))
	}
	if c.Password != "" {
		methods = append(methods, ssh.Password(c.Password))
	}
	if len(methods) == 0 {
		return nil, fmt.Errorf("%w: a private key or password is required", ErrInvalidArg)
	}
	return methods, nil
}

func (c RemoteConfig) hostKeyCallback() (ssh.HostKeyCallback, error) {
	switch {
	case c.HostKeyCallback != nil && c.KnownHostsFile != "":
		return nil, fmt.Errorf("%w: set only one of KnownHostsFile and HostKeyCallback", ErrInvalidArg)
	case c.HostKeyCallback != nil:
		return c.HostKeyCallback, nil
	case c.KnownHostsFile != "":
		cb, err := knownhosts.New(c.KnownHostsFile)
		if err != nil {
			return nil, fmt.Errorf("%w: known_hosts: %v", ErrInvalidArg, err)
		}
		return cb, nil
	}
	return nil, fmt.Errorf("%w: host key verification is required (set KnownHostsFile or HostKeyCallback)", ErrInvalidArg)
}

// Remote is an Environment reached over SSH (commands) and SFTP (files).
// It is safe for concurrent use.
type Remote struct {
	client *ssh.Client

	mu     sync.Mutex
	sftp   *sftp.Client
	closed bool
}

// DialRemote connects and authenticates. The SFTP subsystem is opened on first
// file use, so a server without SFTP still supports Exec.
func DialRemote(ctx context.Context, cfg RemoteConfig) (*Remote, error) {
	if cfg.Addr == "" || cfg.User == "" {
		return nil, fmt.Errorf("%w: address and user are required", ErrInvalidArg)
	}
	auth, err := cfg.authMethods()
	if err != nil {
		return nil, err
	}
	hostKey, err := cfg.hostKeyCallback()
	if err != nil {
		return nil, err
	}
	addr := cfg.Addr
	if _, _, err := net.SplitHostPort(addr); err != nil {
		addr = net.JoinHostPort(strings.Trim(addr, "[]"), "22")
	}
	timeout := cfg.ConnectTimeout
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("connect %s: %w", addr, err)
	}
	// The handshake does not take a context, so bound it with a deadline and
	// close the connection if the context ends first.
	if dl, ok := ctx.Deadline(); ok {
		conn.SetDeadline(dl)
	}
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	sshConn, chans, reqs, err := ssh.NewClientConn(conn, addr, &ssh.ClientConfig{
		User:            cfg.User,
		Auth:            auth,
		HostKeyCallback: hostKey,
		Timeout:         timeout,
	})
	if !stop() && err == nil {
		// The context ended while the handshake was finishing.
		sshConn.Close()
		err = ctx.Err()
	}
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("ssh %s@%s: %w", cfg.User, addr, err)
	}
	conn.SetDeadline(time.Time{})
	return &Remote{client: ssh.NewClient(sshConn, chans, reqs)}, nil
}

// Close ends the SSH connection and any SFTP session.
func (r *Remote) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return nil
	}
	r.closed = true
	if r.sftp != nil {
		r.sftp.Close()
	}
	return r.client.Close()
}

func (r *Remote) files() (*sftp.Client, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return nil, ErrClosed
	}
	if r.sftp == nil {
		c, err := sftp.NewClient(r.client)
		if err != nil {
			return nil, fmt.Errorf("open sftp: %w", err)
		}
		r.sftp = c
	}
	return r.sftp, nil
}

// quote makes s one literal word for a POSIX shell.
func quote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// remoteCommand builds the string sent to the SSH server. SSH carries a single
// command line interpreted by the user's login shell, which may not be POSIX,
// so the real work is handed to sh -c with everything quoted.
func remoteCommand(req ExecRequest) string {
	var script strings.Builder
	if req.Dir != "" {
		script.WriteString("cd -- " + quote(req.Dir) + " && ")
	}
	script.WriteString("exec ")
	if len(req.Env) > 0 {
		keys := make([]string, 0, len(req.Env))
		for k := range req.Env {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		script.WriteString("env")
		for _, k := range keys {
			script.WriteString(" " + k + "=" + quote(req.Env[k]))
		}
	}
	script.WriteString(" ")
	script.WriteString(quote(req.Name))
	for _, a := range req.Args {
		script.WriteString(" " + quote(a))
	}
	return "sh -c " + quote(script.String())
}

func (r *Remote) Exec(ctx context.Context, req ExecRequest) (ExecResult, error) {
	if err := req.validate(); err != nil {
		return ExecResult{}, err
	}
	if req.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, req.Timeout)
		defer cancel()
	}
	r.mu.Lock()
	closed := r.closed
	r.mu.Unlock()
	if closed {
		return ExecResult{}, ErrClosed
	}
	sess, err := r.client.NewSession()
	if err != nil {
		return ExecResult{}, fmt.Errorf("open ssh session: %w", err)
	}
	defer sess.Close()

	out := &cappedBuffer{max: req.maxOutput()}
	errb := &cappedBuffer{max: req.maxOutput()}
	sess.Stdin = req.Stdin
	sess.Stdout, sess.Stderr = out.tee(req.Stdout), errb.tee(req.Stderr)

	start := time.Now()
	if err := sess.Start(remoteCommand(req)); err != nil {
		return ExecResult{}, fmt.Errorf("start %s: %w", req.Name, err)
	}
	done := make(chan error, 1)
	go func() { done <- sess.Wait() }()

	var waitErr error
	select {
	case waitErr = <-done:
	case <-ctx.Done():
		// Ask politely, then drop the session. Many servers ignore signals,
		// and closing the channel is what makes Wait return.
		sess.Signal(ssh.SIGTERM)
		sess.Close()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}
		waitErr = ctx.Err()
	}
	res := ExecResult{Duration: time.Since(start)}
	res.Stdout, res.StdoutTruncated = out.snapshot()
	res.Stderr, res.StderrTruncated = errb.snapshot()

	if waitErr == nil {
		return res, nil
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		res.ExitCode = -1
		return res, fmt.Errorf("%s: %w", req.Name, ctxErr)
	}
	var exitErr *ssh.ExitError
	if errors.As(waitErr, &exitErr) {
		res.ExitCode = exitErr.ExitStatus()
		if exitErr.Signal() != "" {
			res.ExitCode = -1
		}
		return res, nil
	}
	return res, fmt.Errorf("run %s: %w", req.Name, waitErr)
}

func (r *Remote) ReadFile(ctx context.Context, path string, w io.Writer) (int64, error) {
	c, err := r.files()
	if err != nil {
		return 0, err
	}
	f, err := c.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	return io.Copy(ctxWriter{ctx, w}, f)
}

func (r *Remote) WriteFile(ctx context.Context, path string, src io.Reader, perm fs.FileMode) (int64, error) {
	c, err := r.files()
	if err != nil {
		return 0, err
	}
	f, err := c.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC)
	if err != nil {
		return 0, err
	}
	n, err := io.Copy(f, ctxReader{ctx, src})
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		c.Remove(path)
		return n, err
	}
	if err := c.Chmod(path, perm); err != nil {
		return n, err
	}
	return n, nil
}

func (r *Remote) Stat(_ context.Context, path string) (fs.FileInfo, error) {
	c, err := r.files()
	if err != nil {
		return nil, err
	}
	return c.Stat(path)
}

func (r *Remote) ReadDir(_ context.Context, path string) ([]fs.FileInfo, error) {
	c, err := r.files()
	if err != nil {
		return nil, err
	}
	infos, err := c.ReadDir(path)
	if err != nil {
		return nil, err
	}
	sort.Slice(infos, func(i, j int) bool { return infos[i].Name() < infos[j].Name() })
	return infos, nil
}

func (r *Remote) MkdirAll(_ context.Context, path string, perm fs.FileMode) error {
	c, err := r.files()
	if err != nil {
		return err
	}
	if info, err := c.Stat(path); err == nil {
		if !info.IsDir() {
			return fmt.Errorf("%s: not a directory", path)
		}
		return nil // already there; leave its mode alone, as os.MkdirAll does
	}
	// sftp's MkdirAll uses the server's default mode; apply perm to the leaf.
	if err := c.MkdirAll(path); err != nil {
		return err
	}
	return c.Chmod(path, perm)
}

func (r *Remote) Remove(_ context.Context, path string) error {
	c, err := r.files()
	if err != nil {
		return err
	}
	return c.Remove(path)
}
