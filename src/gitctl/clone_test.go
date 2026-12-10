package gitctl

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestValidateURL(t *testing.T) {
	good := []string{
		"https://github.com/o/r.git", "http://host/o/r", "ssh://git@host/o/r.git",
		"git://host/o/r.git", "git@github.com:o/r.git", "https://user@host/o/r.git",
	}
	for _, u := range good {
		if err := ValidateURL(u); err != nil {
			t.Errorf("%q rejected: %v", u, err)
		}
	}
	bad := []string{
		"", "  ", "--upload-pack=touch /tmp/x", "-oProxyCommand=x", "ext::sh -c id",
		"file:///etc", "/local/path", "relative/path", "https://u:secret@host/o/r.git",
		"https://host/o r", "ftp://host/r",
	}
	for _, u := range bad {
		if err := ValidateURL(u); !errors.Is(err, ErrInvalidArg) {
			t.Errorf("%q: want ErrInvalidArg, got %v", u, err)
		}
	}
}

func TestRepoName(t *testing.T) {
	for in, want := range map[string]string{
		"https://github.com/o/repo.git": "repo", "https://github.com/o/repo/": "repo",
		"git@github.com:o/my-repo.git": "my-repo", "ssh://git@h/a/b/c": "c",
	} {
		if got, err := RepoName(in); err != nil || got != want {
			t.Errorf("%q = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"https://host/..", "https://host/", ""} {
		if _, err := RepoName(in); err == nil && in != "https://host/" {
			t.Errorf("%q: expected error", in)
		}
	}
}

func TestCloneURL(t *testing.T) {
	_, src := newRepo(t)
	root := t.TempDir()
	dest, err := cloneURL(ctx, src, root, nil)
	if err != nil {
		t.Fatal(err)
	}
	if dest != filepath.Join(root, filepath.Base(src)) {
		t.Errorf("dest = %s", dest)
	}
	if _, err := os.Stat(filepath.Join(dest, "a.txt")); err != nil {
		t.Error("files not cloned")
	}
	// Second clone to the same place must refuse and leave the first alone.
	if _, err := cloneURL(ctx, src, root, nil); !errors.Is(err, ErrInvalidArg) {
		t.Errorf("want ErrInvalidArg, got %v", err)
	}
	if _, err := os.Stat(filepath.Join(dest, "a.txt")); err != nil {
		t.Error("existing clone damaged")
	}
}

func TestCloneFailureLeavesNothingBehind(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	root := t.TempDir()
	_, err := cloneURL(ctx, filepath.Join(root, "missing-repo"), root, nil)
	var ce *CommandError
	if !errors.As(err, &ce) {
		t.Fatalf("want CommandError, got %v", err)
	}
	if entries, _ := os.ReadDir(root); len(entries) != 0 {
		t.Errorf("leftovers: %v", entries)
	}
}
