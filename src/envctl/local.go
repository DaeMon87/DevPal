package envctl

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"sort"
	"time"
)

// Local runs commands with os/exec and handles files with the os package.
type Local struct{}

// NewLocal returns an Environment for the machine DevPal is running on.
func NewLocal() *Local { return &Local{} }

func (*Local) Close() error { return nil }

func (*Local) Exec(ctx context.Context, req ExecRequest) (ExecResult, error) {
	if err := req.validate(); err != nil {
		return ExecResult{}, err
	}
	if req.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, req.Timeout)
		defer cancel()
	}
	cmd := exec.CommandContext(ctx, req.Name, req.Args...)
	cmd.Dir = req.Dir
	cmd.Stdin = req.Stdin
	if len(req.Env) > 0 {
		cmd.Env = os.Environ()
		for k, v := range req.Env {
			cmd.Env = append(cmd.Env, k+"="+v)
		}
	}
	out := &cappedBuffer{max: req.maxOutput()}
	errb := &cappedBuffer{max: req.maxOutput()}
	cmd.Stdout, cmd.Stderr = out.tee(req.Stdout), errb.tee(req.Stderr)
	// Without a WaitDelay, a child that holds the pipes open after being
	// killed would block Run forever.
	cmd.WaitDelay = 2 * time.Second

	start := time.Now()
	err := cmd.Run()
	res := ExecResult{Duration: time.Since(start)}
	res.Stdout, res.StdoutTruncated = out.snapshot()
	res.Stderr, res.StderrTruncated = errb.snapshot()
	if err == nil {
		return res, nil
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		res.ExitCode = -1
		return res, fmt.Errorf("%s: %w", req.Name, ctxErr)
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		res.ExitCode = exitErr.ExitCode()
		return res, nil
	}
	return res, fmt.Errorf("run %s: %w", req.Name, err)
}

func (*Local) ReadFile(ctx context.Context, path string, w io.Writer) (int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	return io.Copy(ctxWriter{ctx, w}, f)
}

func (*Local) WriteFile(ctx context.Context, path string, r io.Reader, perm fs.FileMode) (int64, error) {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, perm)
	if err != nil {
		return 0, err
	}
	n, err := io.Copy(f, ctxReader{ctx, r})
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(path)
		return n, err
	}
	// OpenFile applies the umask; make the mode match what was asked for.
	if err := os.Chmod(path, perm); err != nil {
		return n, err
	}
	return n, nil
}

func (*Local) Stat(_ context.Context, path string) (fs.FileInfo, error) { return os.Stat(path) }

func (*Local) ReadDir(_ context.Context, path string) ([]fs.FileInfo, error) {
	entries, err := os.ReadDir(path) // sorted by name
	if err != nil {
		return nil, err
	}
	infos := make([]fs.FileInfo, 0, len(entries))
	for _, e := range entries {
		info, err := e.Info()
		if errors.Is(err, fs.ErrNotExist) {
			continue // removed while listing
		}
		if err != nil {
			return nil, err
		}
		infos = append(infos, info)
	}
	sort.Slice(infos, func(i, j int) bool { return infos[i].Name() < infos[j].Name() })
	return infos, nil
}

func (*Local) MkdirAll(_ context.Context, path string, perm fs.FileMode) error {
	return os.MkdirAll(path, perm)
}

func (*Local) Remove(_ context.Context, path string) error { return os.Remove(path) }
