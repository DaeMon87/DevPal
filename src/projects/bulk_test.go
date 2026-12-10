package projects

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/craiga/devpal/src/gitctl"
)

func g(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

func gitEnv(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	for k, v := range map[string]string{
		"GIT_CONFIG_GLOBAL": "/dev/null", "GIT_CONFIG_SYSTEM": "/dev/null",
		"GIT_AUTHOR_NAME": "t", "GIT_AUTHOR_EMAIL": "t@example.com",
		"GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@example.com",
	} {
		t.Setenv(k, v)
	}
}

func mkRepo(t *testing.T, root, name string, branches ...string) string {
	t.Helper()
	dir := filepath.Join(root, name)
	os.MkdirAll(dir, 0o755)
	g(t, dir, "init", "-b", "main")
	os.WriteFile(filepath.Join(dir, "f"), []byte(name), 0o644)
	g(t, dir, "add", ".")
	g(t, dir, "commit", "-m", "init")
	for _, b := range branches {
		g(t, dir, "branch", b)
	}
	return dir
}

func commitIn(t *testing.T, dir, file string) {
	t.Helper()
	os.WriteFile(filepath.Join(dir, file), []byte(file), 0o644)
	g(t, dir, "add", ".")
	g(t, dir, "commit", "-m", file)
}

type fakeCreds map[string]gitctl.Credentials

func (f fakeCreds) Credentials(id string) (*gitctl.Credentials, bool) {
	c, ok := f[id]
	return &c, ok
}

func byName(res []BulkResult) map[string]BulkResult {
	m := map[string]BulkResult{}
	for _, r := range res {
		m[r.Name] = r
	}
	return m
}

func TestBranchesMergedAcrossProjects(t *testing.T) {
	gitEnv(t)
	s, root := newStore(t), t.TempDir()
	s.Add("a", mkRepo(t, root, "a", "feature", "only-a"))
	s.Add("b", mkRepo(t, root, "b", "feature"))
	s.Add("c", mkRepo(t, root, "c"))
	s.Add("plain", t.TempDir()) // not a repo: skipped, not counted
	total, entries, err := Branches(context.Background(), s)
	if err != nil {
		t.Fatal(err)
	}
	if total != 3 {
		t.Errorf("total = %d, want 3", total)
	}
	want := []BranchEntry{{"main", 3, 3}, {"feature", 2, 0}, {"only-a", 1, 0}}
	if len(entries) != len(want) {
		t.Fatalf("entries = %+v", entries)
	}
	for i := range want {
		if entries[i] != want[i] {
			t.Errorf("entry %d = %+v, want %+v", i, entries[i], want[i])
		}
	}
}

func TestSwitchAll(t *testing.T) {
	gitEnv(t)
	ctx := context.Background()
	s, root := newStore(t), t.TempDir()
	s.Add("has", mkRepo(t, root, "has", "feature"))
	onIt := mkRepo(t, root, "onit", "feature")
	g(t, onIt, "switch", "feature")
	s.Add("onit", onIt)
	s.Add("lacks", mkRepo(t, root, "lacks"))
	dirty := mkRepo(t, root, "dirty", "feature")
	s.Add("dirty", dirty)
	// A change that conflicts with the branch switch: feature has a different f.
	g(t, dirty, "switch", "feature")
	commitIn(t, dirty, "f")
	g(t, dirty, "switch", "main")
	os.WriteFile(filepath.Join(dirty, "f"), []byte("local edit"), 0o644)
	// A remote-only branch should be created as a tracking branch.
	origin := mkRepo(t, root, "origin-src", "remote-only")
	clone := filepath.Join(root, "clone")
	g(t, root, "clone", origin, clone)
	s.Add("clone", clone)

	res, err := SwitchAll(ctx, s, "feature")
	if err != nil {
		t.Fatal(err)
	}
	m := byName(res)
	for name, want := range map[string]string{"has": StatusSwitched, "onit": StatusAlready, "lacks": StatusMissing, "dirty": StatusFailed, "clone": StatusMissing} {
		if m[name].Status != want {
			t.Errorf("%s: status %q (%s), want %q", name, m[name].Status, m[name].Message, want)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(dirty, "f")); string(b) != "local edit" {
		t.Error("failed switch lost the local edit")
	}
	if cur := g(t, filepath.Join(root, "has"), "branch", "--show-current"); cur != "feature\n" {
		t.Errorf("has is on %q", cur)
	}

	res, _ = SwitchAll(ctx, s, "remote-only")
	if r := byName(res)["clone"]; r.Status != StatusSwitched {
		t.Errorf("remote-only: %+v", r)
	}
	if cur := g(t, clone, "branch", "--show-current"); cur != "remote-only\n" {
		t.Errorf("clone is on %q", cur)
	}
}

func TestPullAll(t *testing.T) {
	gitEnv(t)
	ctx := context.Background()
	s, root := newStore(t), t.TempDir()
	origin := mkRepo(t, root, "origin-src")
	behind, current, diverged := filepath.Join(root, "behind"), filepath.Join(root, "current"), filepath.Join(root, "diverged")
	for _, d := range []string{behind, current, diverged} {
		g(t, root, "clone", origin, d)
	}
	commitIn(t, origin, "new.txt")
	g(t, current, "pull") // already has it
	commitIn(t, diverged, "local.txt")
	for name, d := range map[string]string{"behind": behind, "current": current, "diverged": diverged} {
		p, _ := s.Add(name, d)
		s.SetGitProfile("p1", p.ID)
	}
	nr, _ := s.Add("noremote", mkRepo(t, root, "noremote"))
	s.SetGitProfile("p1", nr.ID)
	s.Add("unassigned", mkRepo(t, root, "unassigned"))
	gone, _ := s.Add("deleted-profile", mkRepo(t, root, "gone"))
	s.SetGitProfile("deleted", gone.ID)

	res, err := PullAll(ctx, s, fakeCreds{"p1": {Host: "example.com", Username: "u", Token: "t"}})
	if err != nil {
		t.Fatal(err)
	}
	m := byName(res)
	for name, want := range map[string]string{"behind": StatusUpdated, "current": StatusUpToDate, "diverged": StatusFailed, "noremote": StatusFailed, "unassigned": StatusNoProfile, "deleted-profile": StatusNoProfile} {
		if m[name].Status != want {
			t.Errorf("%s: %q (%s), want %q", name, m[name].Status, m[name].Message, want)
		}
	}
	if _, err := os.Stat(filepath.Join(behind, "new.txt")); err != nil {
		t.Error("behind was not updated")
	}
}

func TestSetGitProfileAndMigration(t *testing.T) {
	s := newStore(t)
	p, _ := s.Add("p", t.TempDir())
	if p.GitProfile != "" {
		t.Error("new project must have no profile")
	}
	if err := s.SetGitProfile("abc", p.ID); err != nil {
		t.Fatal(err)
	}
	got, _ := s.Get(p.ID)
	if got.GitProfile != "abc" {
		t.Errorf("Get: %q", got.GitProfile)
	}
	if list, _ := s.List(); list[0].GitProfile != "abc" {
		t.Errorf("List: %q", list[0].GitProfile)
	}
	if err := s.SetGitProfile("x", "nope"); !errors.Is(err, ErrNotFound) {
		t.Errorf("want ErrNotFound, got %v", err)
	}
	if got, _ := s.Get(p.ID); got.GitProfile != "abc" {
		t.Error("failed bulk assignment must not partially apply")
	}
}
