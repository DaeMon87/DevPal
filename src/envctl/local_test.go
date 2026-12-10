package envctl

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// envContract runs the same checks against any Environment. dir is a scratch
// directory in that environment; it must also be valid on the local disk so
// the Local and Remote tests can share it (the test SSH server runs here).
func envContract(t *testing.T, env Environment, dir string) {
	ctx := context.Background()

	t.Run("exec output and exit code", func(t *testing.T) {
		res, err := env.Exec(ctx, ExecRequest{Name: "sh", Args: []string{"-c", "echo out; echo err >&2; exit 3"}})
		if err != nil {
			t.Fatal(err)
		}
		if res.Stdout != "out\n" || res.Stderr != "err\n" || res.ExitCode != 3 {
			t.Fatalf("got %+v", res)
		}
	})

	t.Run("exec args are not interpreted by a shell", func(t *testing.T) {
		nasty := `a b 'c' "d" $HOME ; echo pwned`
		res, err := env.Exec(ctx, ExecRequest{Name: "printf", Args: []string{"%s|", nasty, "x y"}})
		if err != nil {
			t.Fatal(err)
		}
		if want := nasty + "|x y|"; res.Stdout != want {
			t.Fatalf("got %q, want %q", res.Stdout, want)
		}
	})

	t.Run("exec dir env and stdin", func(t *testing.T) {
		res, err := env.Exec(ctx, ExecRequest{
			Name: "sh", Args: []string{"-c", `pwd; echo "$FOO"; cat`},
			Dir: dir, Env: map[string]string{"FOO": "it's $fine"},
			Stdin: strings.NewReader("from stdin"),
		})
		if err != nil {
			t.Fatal(err)
		}
		real, _ := filepath.EvalSymlinks(dir)
		if want := real + "\nit's $fine\nfrom stdin"; res.Stdout != want {
			t.Fatalf("got %q, want %q", res.Stdout, want)
		}
	})

	t.Run("exec streams to writers", func(t *testing.T) {
		var live bytes.Buffer
		res, err := env.Exec(ctx, ExecRequest{Name: "echo", Args: []string{"hi"}, Stdout: &live})
		if err != nil {
			t.Fatal(err)
		}
		if live.String() != "hi\n" || res.Stdout != "hi\n" {
			t.Fatalf("live %q captured %q", live.String(), res.Stdout)
		}
	})

	t.Run("exec output cap", func(t *testing.T) {
		res, err := env.Exec(ctx, ExecRequest{Name: "sh", Args: []string{"-c", "printf 0123456789"}, MaxOutput: 4})
		if err != nil {
			t.Fatal(err)
		}
		if res.Stdout != "0123" || !res.StdoutTruncated || res.StderrTruncated {
			t.Fatalf("got %+v", res)
		}
	})

	t.Run("exec timeout", func(t *testing.T) {
		start := time.Now()
		_, err := env.Exec(ctx, ExecRequest{Name: "sleep", Args: []string{"30"}, Timeout: 200 * time.Millisecond})
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("err = %v, want deadline exceeded", err)
		}
		if time.Since(start) > 10*time.Second {
			t.Fatal("took too long to stop")
		}
	})

	t.Run("exec rejects bad requests", func(t *testing.T) {
		for name, req := range map[string]ExecRequest{
			"empty name": {},
			"nul":        {Name: "echo", Args: []string{"a\x00b"}},
			"bad env":    {Name: "echo", Env: map[string]string{"A B": "x"}},
			"dash name":  {Name: "-n"},
		} {
			if _, err := env.Exec(ctx, req); !errors.Is(err, ErrInvalidArg) {
				t.Errorf("%s: err = %v, want ErrInvalidArg", name, err)
			}
		}
	})

	t.Run("files", func(t *testing.T) {
		sub := filepath.Join(dir, "a", "b")
		if err := env.MkdirAll(ctx, sub, 0o755); err != nil {
			t.Fatal(err)
		}
		file := filepath.Join(sub, "f.txt")
		n, err := env.WriteFile(ctx, file, strings.NewReader("hello"), 0o640)
		if err != nil || n != 5 {
			t.Fatalf("write: %d, %v", n, err)
		}
		info, err := env.Stat(ctx, file)
		if err != nil {
			t.Fatal(err)
		}
		if info.Size() != 5 || info.Mode().Perm() != 0o640 {
			t.Fatalf("stat: size %d mode %v", info.Size(), info.Mode())
		}
		var got bytes.Buffer
		if _, err := env.ReadFile(ctx, file, &got); err != nil || got.String() != "hello" {
			t.Fatalf("read: %q, %v", got.String(), err)
		}
		// overwrite with shorter content truncates
		if _, err := env.WriteFile(ctx, file, strings.NewReader("hi"), 0o640); err != nil {
			t.Fatal(err)
		}
		got.Reset()
		env.ReadFile(ctx, file, &got)
		if got.String() != "hi" {
			t.Fatalf("after overwrite: %q", got.String())
		}
		env.WriteFile(ctx, filepath.Join(sub, "a.txt"), strings.NewReader(""), 0o644)
		list, err := env.ReadDir(ctx, sub)
		if err != nil || len(list) != 2 || list[0].Name() != "a.txt" || list[1].Name() != "f.txt" {
			t.Fatalf("readdir: %v, %v", list, err)
		}
		if err := env.Remove(ctx, file); err != nil {
			t.Fatal(err)
		}
		if _, err := env.Stat(ctx, file); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("stat after remove: %v, want ErrNotExist", err)
		}
	})

	t.Run("read missing file", func(t *testing.T) {
		_, err := env.ReadFile(ctx, filepath.Join(dir, "nope"), &bytes.Buffer{})
		if !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("err = %v, want ErrNotExist", err)
		}
	})

	t.Run("failed write leaves no partial file", func(t *testing.T) {
		file := filepath.Join(dir, "partial.txt")
		_, err := env.WriteFile(ctx, file, &failingReader{}, 0o644)
		if err == nil {
			t.Fatal("expected error")
		}
		if _, err := env.Stat(ctx, file); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("partial file remains: %v", err)
		}
	})

	t.Run("canceled context stops a write", func(t *testing.T) {
		c, cancel := context.WithCancel(ctx)
		cancel()
		file := filepath.Join(dir, "canceled.txt")
		if _, err := env.WriteFile(c, file, strings.NewReader("x"), 0o644); !errors.Is(err, context.Canceled) {
			t.Fatalf("err = %v, want canceled", err)
		}
	})
}

type failingReader struct{ n int }

func (f *failingReader) Read(p []byte) (int, error) {
	if f.n++; f.n > 1 {
		return 0, errors.New("boom")
	}
	copy(p, "partial")
	return 7, nil
}

func TestLocal(t *testing.T) {
	env := NewLocal()
	defer env.Close()
	envContract(t, env, t.TempDir())
}

func TestLocalCommandNotFound(t *testing.T) {
	_, err := NewLocal().Exec(context.Background(), ExecRequest{Name: "definitely-not-a-real-command"})
	if err == nil {
		t.Fatal("expected error for a missing program")
	}
}

func TestCopyLocalToLocal(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	src := filepath.Join(dir, "src.sh")
	if err := os.WriteFile(src, []byte("#!/bin/sh\n"), 0o750); err != nil {
		t.Fatal(err)
	}
	os.Chmod(src, 0o750)
	dst := filepath.Join(dir, "dst.sh")
	l := NewLocal()
	if n, err := Copy(ctx, l, src, l, dst); err != nil || n != 10 {
		t.Fatalf("copy: %d, %v", n, err)
	}
	info, _ := os.Stat(dst)
	if info.Mode().Perm() != 0o750 {
		t.Fatalf("mode = %v, want 0750", info.Mode().Perm())
	}
}

func TestCopyRejectsDirectory(t *testing.T) {
	l := NewLocal()
	_, err := Copy(context.Background(), l, t.TempDir(), l, filepath.Join(t.TempDir(), "x"))
	if !errors.Is(err, ErrInvalidArg) {
		t.Fatalf("err = %v, want ErrInvalidArg", err)
	}
}
