// Package envctl runs commands and moves files on an environment: the machine
// DevPal runs on (Local) or another machine reached over SSH and SFTP (Remote).
//
// Both implement Environment, so callers do not care where work happens.
// Inside Docker, "local" is the container, not the host.
package envctl

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"regexp"
	"strings"
	"sync"
	"time"
)

var (
	ErrInvalidArg = errors.New("invalid argument")
	ErrClosed     = errors.New("environment is closed")
)

// DefaultMaxOutput caps the stdout and stderr captured per stream when
// ExecRequest.MaxOutput is zero.
const DefaultMaxOutput = 10 << 20

// Environment is a place where commands run and files live.
// Paths use the environment's own conventions (OS paths for Local, slash
// paths for Remote). Relative remote paths resolve against the SSH user's home.
type Environment interface {
	// Exec runs a program. A program that exits non-zero is not an error: the
	// code is in ExecResult.ExitCode. An error means the program could not be
	// started or run to completion (bad request, lost connection, canceled
	// context, timeout).
	Exec(ctx context.Context, req ExecRequest) (ExecResult, error)
	// ReadFile streams the file at path into w and returns the bytes copied.
	ReadFile(ctx context.Context, path string, w io.Writer) (int64, error)
	// WriteFile creates or truncates the file at path with the given
	// permissions and fills it from r. A failed write removes the partial file.
	WriteFile(ctx context.Context, path string, r io.Reader, perm fs.FileMode) (int64, error)
	Stat(ctx context.Context, path string) (fs.FileInfo, error)
	// ReadDir lists a directory, sorted by name.
	ReadDir(ctx context.Context, path string) ([]fs.FileInfo, error)
	// MkdirAll creates a directory and any missing parents.
	MkdirAll(ctx context.Context, path string, perm fs.FileMode) error
	// Remove deletes a file or an empty directory.
	Remove(ctx context.Context, path string) error
	Close() error
}

// ExecRequest describes one program run. Name and Args are passed as an
// argument vector; no shell is involved. To use shell syntax run
// Name "sh" with Args ["-c", script].
type ExecRequest struct {
	Name string
	Args []string
	Dir  string            // working directory; empty means the default
	Env  map[string]string // added to the inherited environment
	// Stdin is optional.
	Stdin io.Reader
	// Stdout and Stderr, when set, receive output as it is produced (for live
	// logs), in addition to the capture in ExecResult.
	Stdout, Stderr io.Writer
	// Timeout, when positive, cancels the run after that long.
	Timeout time.Duration
	// MaxOutput caps captured bytes per stream. Zero means DefaultMaxOutput.
	// Writers in Stdout and Stderr always get everything.
	MaxOutput int
}

// ExecResult is the outcome of a finished program run.
type ExecResult struct {
	Stdout          string
	Stderr          string
	StdoutTruncated bool
	StderrTruncated bool
	// ExitCode is the program's exit status, or -1 when it was ended by a signal.
	ExitCode int
	Duration time.Duration
}

var envKeyRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

func (r ExecRequest) validate() error {
	if r.Name == "" {
		return fmt.Errorf("%w: command name is empty", ErrInvalidArg)
	}
	if strings.HasPrefix(r.Name, "-") {
		// Would be read as an option by exec or env on the remote side.
		return fmt.Errorf("%w: command name %q starts with '-'", ErrInvalidArg, r.Name)
	}
	for _, s := range append([]string{r.Name, r.Dir}, r.Args...) {
		if strings.ContainsRune(s, 0) {
			return fmt.Errorf("%w: NUL byte in command", ErrInvalidArg)
		}
	}
	for k, v := range r.Env {
		if !envKeyRe.MatchString(k) {
			return fmt.Errorf("%w: environment variable name %q", ErrInvalidArg, k)
		}
		if strings.ContainsRune(v, 0) {
			return fmt.Errorf("%w: NUL byte in value of %s", ErrInvalidArg, k)
		}
	}
	return nil
}

func (r ExecRequest) maxOutput() int {
	if r.MaxOutput > 0 {
		return r.MaxOutput
	}
	return DefaultMaxOutput
}

// Copy transfers one file between environments (or within one), keeping the
// source's permission bits. It works for local to remote, remote to local and
// remote to remote. Directories are not supported.
func Copy(ctx context.Context, src Environment, srcPath string, dst Environment, dstPath string) (int64, error) {
	info, err := src.Stat(ctx, srcPath)
	if err != nil {
		return 0, err
	}
	if !info.Mode().IsRegular() {
		return 0, fmt.Errorf("%w: %s is not a regular file", ErrInvalidArg, srcPath)
	}
	pr, pw := io.Pipe()
	go func() {
		_, err := src.ReadFile(ctx, srcPath, pw)
		pw.CloseWithError(err) // nil error closes with io.EOF
	}()
	n, err := dst.WriteFile(ctx, dstPath, pr, info.Mode().Perm())
	// Unblock the reader goroutine if the write stopped early.
	pr.CloseWithError(err)
	return n, err
}

// cappedBuffer keeps at most max bytes and records whether it dropped any.
// It is safe for concurrent use: after a canceled SSH run the stream copiers
// may still write while the result is read.
type cappedBuffer struct {
	mu        sync.Mutex
	buf       []byte
	max       int
	truncated bool
}

func (c *cappedBuffer) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if room := c.max - len(c.buf); room < len(p) {
		c.truncated = true
		if room > 0 {
			c.buf = append(c.buf, p[:room]...)
		}
	} else {
		c.buf = append(c.buf, p...)
	}
	return len(p), nil
}

func (c *cappedBuffer) snapshot() (string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return string(c.buf), c.truncated
}

// tee returns a writer that fills c and also forwards to extra when set.
func (c *cappedBuffer) tee(extra io.Writer) io.Writer {
	if extra == nil {
		return c
	}
	return io.MultiWriter(c, extra)
}

// ctxReader fails reads once ctx is done, so copies stop on cancellation.
type ctxReader struct {
	ctx context.Context
	r   io.Reader
}

func (c ctxReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}

// ctxWriter fails writes once ctx is done.
type ctxWriter struct {
	ctx context.Context
	w   io.Writer
}

func (c ctxWriter) Write(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.w.Write(p)
}
