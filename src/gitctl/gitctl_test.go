package gitctl

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

var ctx = context.Background()

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

func write(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// newRepo creates a repo on branch main with one commit.
func newRepo(t *testing.T) (*Repo, string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_CONFIG_SYSTEM", "/dev/null")
	t.Setenv("GIT_AUTHOR_NAME", "t")
	t.Setenv("GIT_AUTHOR_EMAIL", "t@example.com")
	t.Setenv("GIT_COMMITTER_NAME", "t")
	t.Setenv("GIT_COMMITTER_EMAIL", "t@example.com")
	dir := t.TempDir()
	git(t, dir, "init", "-b", "main")
	write(t, dir, "a.txt", "base\n")
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-m", "init")
	return New(dir), dir
}

func TestSwitchBranch(t *testing.T) {
	r, _ := newRepo(t)
	if err := r.SwitchBranch(ctx, "feature", true); err != nil {
		t.Fatal(err)
	}
	if b, _ := r.CurrentBranch(ctx); b != "feature" {
		t.Errorf("branch = %q", b)
	}
	if err := r.SwitchBranch(ctx, "main", false); err != nil {
		t.Fatal(err)
	}
	if err := r.SwitchBranch(ctx, "nope", false); err == nil {
		t.Error("expected error for missing branch")
	}
	if err := r.SwitchBranch(ctx, "--orphan", true); !errors.Is(err, ErrInvalidArg) {
		t.Errorf("want ErrInvalidArg, got %v", err)
	}
}

func TestCommit(t *testing.T) {
	r, dir := newRepo(t)
	if _, err := r.Commit(ctx, "noop"); !errors.Is(err, ErrNothingToCommit) {
		t.Errorf("want ErrNothingToCommit, got %v", err)
	}
	write(t, dir, "b.txt", "b\n")
	write(t, dir, "c.txt", "c\n")
	sha, err := r.Commit(ctx, "add b", "b.txt")
	if err != nil {
		t.Fatal(err)
	}
	if head, _ := r.Head(ctx); head != sha {
		t.Error("returned SHA is not HEAD")
	}
	if got := git(t, dir, "ls-files"); got != "a.txt\nb.txt\n" {
		t.Errorf("tracked files = %q (c.txt must not be staged)", got)
	}
	if _, err := r.Commit(ctx, " "); !errors.Is(err, ErrInvalidArg) {
		t.Errorf("want ErrInvalidArg, got %v", err)
	}
	if _, err := r.Commit(ctx, "all"); err != nil {
		t.Fatal(err)
	}
}

func TestMergeSuccess(t *testing.T) {
	r, dir := newRepo(t)
	git(t, dir, "checkout", "-b", "feature")
	write(t, dir, "f.txt", "f\n")
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-m", "feat")
	git(t, dir, "checkout", "main")
	if err := r.Merge(ctx, "main", "feature"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "f.txt")); err != nil {
		t.Error("merge did not bring in f.txt")
	}
}

func TestMergeConflictAbortsAndRestores(t *testing.T) {
	r, dir := newRepo(t)
	git(t, dir, "checkout", "-b", "feature")
	write(t, dir, "a.txt", "feature\n")
	git(t, dir, "commit", "-am", "feature change")
	git(t, dir, "checkout", "main")
	write(t, dir, "a.txt", "main\n")
	git(t, dir, "commit", "-am", "main change")
	// Be on a third branch so we also verify the original branch is restored.
	git(t, dir, "checkout", "-b", "other")
	before, _ := r.Branches(ctx)

	err := r.Merge(ctx, "main", "feature")
	if !errors.Is(err, ErrMergeConflict) {
		t.Fatalf("want ErrMergeConflict, got %v", err)
	}
	after, _ := r.Branches(ctx)
	for k, v := range before {
		if after[k] != v {
			t.Errorf("branch %s moved: %s -> %s", k, v, after[k])
		}
	}
	if b, _ := r.CurrentBranch(ctx); b != "other" {
		t.Errorf("current branch = %q, want other", b)
	}
	git(t, dir, "checkout", "main")
	if got, _ := os.ReadFile(filepath.Join(dir, "a.txt")); string(got) != "main\n" {
		t.Errorf("a.txt = %q, want main content", got)
	}
	if r.mergeInProgress(ctx) {
		t.Error("merge still in progress")
	}
	if clean, _ := r.IsClean(ctx); !clean {
		t.Error("tree not clean after abort")
	}
}

func TestMergeRejectsDirtyTree(t *testing.T) {
	r, dir := newRepo(t)
	git(t, dir, "branch", "feature")
	write(t, dir, "a.txt", "dirty\n")
	if err := r.Merge(ctx, "main", "feature"); !errors.Is(err, ErrDirtyTree) {
		t.Errorf("want ErrDirtyTree, got %v", err)
	}
}

func TestPullFetchesTagsAndFastForwards(t *testing.T) {
	origin, odir := newRepo(t)
	_ = origin
	clone := t.TempDir()
	git(t, clone, "clone", odir, ".")
	write(t, odir, "n.txt", "new\n")
	git(t, odir, "add", ".")
	git(t, odir, "commit", "-m", "new")
	git(t, odir, "tag", "v1.0.0")

	r := New(clone)
	if _, err := r.Pull(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(clone, "n.txt")); err != nil {
		t.Error("pull did not bring in n.txt")
	}
	if got := git(t, clone, "tag", "-l", "v1.0.0"); got != "v1.0.0\n" {
		t.Errorf("tag not fetched: %q", got)
	}
}

func TestStatus(t *testing.T) {
	origin, odir := newRepo(t)
	_ = origin
	clone := t.TempDir()
	git(t, clone, "clone", odir, ".")
	r := New(clone)

	st, err := r.Status(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if st.Branch != "main" || st.Upstream != "origin/main" || st.Subject != "init" || st.SHA == "" ||
		st.Dirty != 0 || st.Ahead != 0 || st.Behind != 0 || st.FetchedAt != "" {
		t.Errorf("clean status = %+v", st)
	}

	// Ahead by one commit, one modified file, one untracked file.
	write(t, clone, "x.txt", "x\n")
	git(t, clone, "add", ".")
	git(t, clone, "commit", "-m", "local")
	write(t, clone, "a.txt", "changed\n")
	write(t, clone, "untracked.txt", "u\n")
	// Origin gains two commits; fetch to see them as behind.
	for _, n := range []string{"o1.txt", "o2.txt"} {
		write(t, odir, n, n)
		git(t, odir, "add", ".")
		git(t, odir, "commit", "-m", n)
	}
	git(t, clone, "fetch")
	st, _ = r.Status(ctx)
	if st.FetchedAt == "" {
		t.Error("FetchedAt empty after fetch")
	}
	if st.Ahead != 1 || st.Behind != 2 || st.Dirty != 2 || st.Subject != "local" {
		t.Errorf("status = %+v", st)
	}
}

func TestStatusNoUpstreamAndNoCommits(t *testing.T) {
	r, dir := newRepo(t)
	st, err := r.Status(ctx)
	if err != nil || st.Upstream != "" || st.FetchedAt != "" || st.Branch != "main" {
		t.Errorf("st=%+v err=%v", st, err)
	}
	git(t, dir, "checkout", "--orphan", "empty")
	git(t, dir, "rm", "-rf", ".")
	st, err = r.Status(ctx)
	if err != nil || st.Branch != "empty" || st.SHA != "" {
		t.Errorf("empty repo: st=%+v err=%v", st, err)
	}
}

func TestPullReturnsOutputAndRejectsDivergence(t *testing.T) {
	_, odir := newRepo(t)
	clone := t.TempDir()
	git(t, clone, "clone", odir, ".")
	r := New(clone)
	if out, err := r.Pull(ctx); err != nil || out == "" {
		t.Fatalf("up-to-date pull: out=%q err=%v", out, err)
	}
	write(t, odir, "o.txt", "o")
	git(t, odir, "add", ".")
	git(t, odir, "commit", "-m", "o")
	write(t, clone, "l.txt", "l")
	git(t, clone, "add", ".")
	git(t, clone, "commit", "-m", "l")
	before, _ := r.Head(ctx)
	if _, err := r.Pull(ctx); err == nil {
		t.Fatal("diverged pull should fail with --ff-only")
	}
	if after, _ := r.Head(ctx); after != before {
		t.Error("diverged pull moved HEAD")
	}
}

func TestPushPublishesAndUpdatesUpstream(t *testing.T) {
	_, dir := newRepo(t)
	bare := t.TempDir()
	git(t, bare, "init", "--bare")
	git(t, dir, "remote", "add", "origin", bare)
	r := New(dir)
	branch, _ := r.CurrentBranch(ctx)

	// No upstream yet: Push publishes the branch and tracks it.
	if _, err := r.Push(ctx); err != nil {
		t.Fatal(err)
	}
	if st, _ := r.Status(ctx); st.Upstream != "origin/"+branch {
		t.Errorf("upstream = %q", st.Upstream)
	}
	// With an upstream: a new commit is pushed.
	write(t, dir, "p.txt", "p")
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-m", "p")
	if _, err := r.Push(ctx); err != nil {
		t.Fatal(err)
	}
	head, _ := r.Head(ctx)
	if got := strings.TrimSpace(git(t, bare, "rev-parse", branch)); got != head {
		t.Errorf("remote %s = %s, want %s", branch, got, head)
	}
}

func TestPushRejectsDetachedHead(t *testing.T) {
	_, dir := newRepo(t)
	git(t, dir, "checkout", "--detach")
	if _, err := New(dir).Push(ctx); !errors.Is(err, ErrInvalidArg) {
		t.Errorf("want ErrInvalidArg, got %v", err)
	}
}
