package envctl

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

// testServer is a small in-process SSH server that runs exec requests with the
// local sh and serves SFTP from the local disk. It lets the Remote tests run
// the real client code without an sshd.
type testServer struct {
	addr    string
	hostKey ssh.PublicKey
	userKey []byte // PEM private key of the authorized user
	noSFTP  bool
}

func newKey(t *testing.T) (ssh.Signer, []byte) {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	block, err := ssh.MarshalPrivateKey(priv, "")
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	return signer, pem.EncodeToMemory(block)
}

func startServer(t *testing.T, noSFTP bool) *testServer {
	t.Helper()
	hostSigner, _ := newKey(t)
	userSigner, userPEM := newKey(t)

	cfg := &ssh.ServerConfig{
		PublicKeyCallback: func(c ssh.ConnMetadata, k ssh.PublicKey) (*ssh.Permissions, error) {
			if c.User() == "tester" && string(k.Marshal()) == string(userSigner.PublicKey().Marshal()) {
				return nil, nil
			}
			return nil, errors.New("unauthorized")
		},
	}
	cfg.AddHostKey(hostSigner)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	srv := &testServer{addr: ln.Addr().String(), hostKey: hostSigner.PublicKey(), userKey: userPEM, noSFTP: noSFTP}
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go srv.serve(conn, cfg)
		}
	}()
	return srv
}

func (s *testServer) serve(conn net.Conn, cfg *ssh.ServerConfig) {
	defer conn.Close()
	sconn, chans, reqs, err := ssh.NewServerConn(conn, cfg)
	if err != nil {
		return
	}
	defer sconn.Close()
	go ssh.DiscardRequests(reqs)
	for nc := range chans {
		if nc.ChannelType() != "session" {
			nc.Reject(ssh.UnknownChannelType, "only sessions")
			continue
		}
		ch, creqs, err := nc.Accept()
		if err != nil {
			return
		}
		go s.session(ch, creqs)
	}
}

func (s *testServer) session(ch ssh.Channel, reqs <-chan *ssh.Request) {
	defer ch.Close()
	var cmd *exec.Cmd
	for req := range reqs {
		switch req.Type {
		case "exec":
			var p struct{ Command string }
			ssh.Unmarshal(req.Payload, &p)
			req.Reply(true, nil)
			// Like a real sshd, run the string with the login shell.
			cmd = exec.Command("sh", "-c", p.Command)
			cmd.Stdin, cmd.Stdout, cmd.Stderr = ch, ch, ch.Stderr()
			status := uint32(0)
			if err := cmd.Run(); err != nil {
				var ee *exec.ExitError
				if errors.As(err, &ee) {
					status = uint32(ee.ExitCode())
				} else {
					status = 127
				}
			}
			ch.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{status}))
			return
		case "subsystem":
			var p struct{ Name string }
			ssh.Unmarshal(req.Payload, &p)
			if p.Name != "sftp" || s.noSFTP {
				req.Reply(false, nil)
				continue
			}
			req.Reply(true, nil)
			srv, err := sftp.NewServer(ch)
			if err != nil {
				return
			}
			srv.Serve()
			return
		default:
			req.Reply(false, nil)
		}
	}
}

func (s *testServer) config(t *testing.T) RemoteConfig {
	return RemoteConfig{
		Addr: s.addr, User: "tester", PrivateKey: s.userKey,
		HostKeyCallback: ssh.FixedHostKey(s.hostKey),
		ConnectTimeout:  5 * time.Second,
	}
}

func dial(t *testing.T, s *testServer) *Remote {
	t.Helper()
	r, err := DialRemote(context.Background(), s.config(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { r.Close() })
	return r
}

func TestRemote(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("needs sh")
	}
	envContract(t, dial(t, startServer(t, false)), t.TempDir())
}

func TestRemoteExecWithoutSFTP(t *testing.T) {
	r := dial(t, startServer(t, true))
	res, err := r.Exec(context.Background(), ExecRequest{Name: "echo", Args: []string{"ok"}})
	if err != nil || res.Stdout != "ok\n" {
		t.Fatalf("exec: %+v, %v", res, err)
	}
	if _, err := r.Stat(context.Background(), "/"); err == nil {
		t.Fatal("expected an error when the server has no sftp")
	}
}

func TestRemoteMissingProgramExits127(t *testing.T) {
	r := dial(t, startServer(t, false))
	res, err := r.Exec(context.Background(), ExecRequest{Name: "definitely-not-a-real-command"})
	if err != nil || res.ExitCode == 0 {
		t.Fatalf("got %+v, %v; want a non-zero exit code", res, err)
	}
}

func TestRemoteConcurrentExec(t *testing.T) {
	r := dial(t, startServer(t, false))
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, err := r.Exec(context.Background(), ExecRequest{Name: "echo", Args: []string{strings.Repeat("x", i+1)}})
			if err != nil || res.Stdout != strings.Repeat("x", i+1)+"\n" {
				t.Errorf("run %d: %+v, %v", i, res, err)
			}
		}()
	}
	wg.Wait()
}

func TestRemoteUseAfterClose(t *testing.T) {
	r := dial(t, startServer(t, false))
	r.Close()
	if _, err := r.Exec(context.Background(), ExecRequest{Name: "echo"}); !errors.Is(err, ErrClosed) {
		t.Fatalf("exec: %v, want ErrClosed", err)
	}
	if _, err := r.Stat(context.Background(), "/"); !errors.Is(err, ErrClosed) {
		t.Fatalf("stat: %v, want ErrClosed", err)
	}
	if err := r.Close(); err != nil {
		t.Fatalf("second close: %v", err)
	}
}

func TestDialRemoteRejectsBadConfig(t *testing.T) {
	s := startServer(t, false)
	good := s.config(t)

	noHostKey := good
	noHostKey.HostKeyCallback = nil
	noAuth := good
	noAuth.PrivateKey = nil
	both := good
	both.KnownHostsFile = "/nonexistent"
	badKey := good
	badKey.PrivateKey = []byte("not a key")
	noAddr := good
	noAddr.Addr = ""

	for name, cfg := range map[string]RemoteConfig{
		"no host key check": noHostKey, "no credentials": noAuth,
		"two host key sources": both, "unparseable key": badKey, "no address": noAddr,
	} {
		if _, err := DialRemote(context.Background(), cfg); !errors.Is(err, ErrInvalidArg) {
			t.Errorf("%s: err = %v, want ErrInvalidArg", name, err)
		}
	}
}

func TestDialRemoteWrongHostKey(t *testing.T) {
	s := startServer(t, false)
	other, _ := newKey(t)
	cfg := s.config(t)
	cfg.HostKeyCallback = ssh.FixedHostKey(other.PublicKey())
	if _, err := DialRemote(context.Background(), cfg); err == nil {
		t.Fatal("connected despite a host key mismatch")
	}
}

func TestDialRemoteWrongUserKey(t *testing.T) {
	s := startServer(t, false)
	_, stranger := newKey(t)
	cfg := s.config(t)
	cfg.PrivateKey = stranger
	if _, err := DialRemote(context.Background(), cfg); err == nil {
		t.Fatal("connected with an unauthorized key")
	}
}

func TestDialRemoteKnownHostsFile(t *testing.T) {
	s := startServer(t, false)
	line := "[" + strings.Replace(s.addr, ":", "]:", 1) + " " + string(ssh.MarshalAuthorizedKey(s.hostKey))
	path := filepath.Join(t.TempDir(), "known_hosts")
	if err := os.WriteFile(path, []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := s.config(t)
	cfg.HostKeyCallback, cfg.KnownHostsFile = nil, path
	r, err := DialRemote(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	r.Close()
}

func TestDialRemoteUnreachable(t *testing.T) {
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	addr := ln.Addr().String()
	ln.Close() // nothing listens here now
	_, userPEM := newKey(t)
	signer, _ := newKey(t)
	_, err := DialRemote(context.Background(), RemoteConfig{
		Addr: addr, User: "u", PrivateKey: userPEM,
		HostKeyCallback: ssh.FixedHostKey(signer.PublicKey()), ConnectTimeout: time.Second,
	})
	if err == nil {
		t.Fatal("expected a connection error")
	}
}

func TestCopyBetweenLocalAndRemote(t *testing.T) {
	ctx := context.Background()
	r := dial(t, startServer(t, false))
	l := NewLocal()
	dir := t.TempDir()

	src := filepath.Join(dir, "up.bin")
	data := []byte(strings.Repeat("0123456789abcdef", 1<<16)) // 1 MiB
	if err := os.WriteFile(src, data, 0o600); err != nil {
		t.Fatal(err)
	}
	remotePath := filepath.Join(dir, "remote.bin")
	if n, err := Copy(ctx, l, src, r, remotePath); err != nil || n != int64(len(data)) {
		t.Fatalf("upload: %d, %v", n, err)
	}
	info, err := r.Stat(ctx, remotePath)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("remote stat: %v, %v", info, err)
	}
	back := filepath.Join(dir, "back.bin")
	if n, err := Copy(ctx, r, remotePath, l, back); err != nil || n != int64(len(data)) {
		t.Fatalf("download: %d, %v", n, err)
	}
	got, _ := os.ReadFile(back)
	if string(got) != string(data) {
		t.Fatal("round-tripped content differs")
	}
}

func TestCopyMissingSource(t *testing.T) {
	r := dial(t, startServer(t, false))
	_, err := Copy(context.Background(), r, "/definitely/not/here", NewLocal(), filepath.Join(t.TempDir(), "x"))
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("err = %v, want ErrNotExist", err)
	}
}

func TestRemoteCommandQuoting(t *testing.T) {
	got := remoteCommand(ExecRequest{
		Name: "echo", Args: []string{"it's", "a b"}, Dir: "/tmp/x y",
		Env: map[string]string{"B": "2", "A": "1 2"},
	})
	want := `sh -c 'cd -- '\''/tmp/x y'\'' && exec env A='\''1 2'\'' B='\''2'\'' '\''echo'\'' '\''it'\''\'\'''\''s'\'' '\''a b'\'''`
	if got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
}
