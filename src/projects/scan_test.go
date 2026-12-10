package projects

import (
	"os"
	"path/filepath"
	"testing"
)

func mk(t *testing.T, root string, rel ...string) {
	t.Helper()
	for _, r := range rel {
		if err := os.MkdirAll(filepath.Join(root, r), 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

func TestScanWorkDirs(t *testing.T) {
	s := newStore(t)
	root := t.TempDir()
	mk(t, root,
		"alpha/.git",            // project
		"alpha/nested/.git",     // inside a project: ignored
		"group/beta/.git",       // depth 2
		"plain/sub",             // not a git dir
		".hidden/gamma/.git",    // hidden: skipped
		"node_modules/dep/.git", // skipped
		"a/b/c/d/deep/.git",     // deeper than default depth
	)
	if err := os.WriteFile(filepath.Join(root, "wt.txt"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	mk(t, root, "worktree")
	if err := os.WriteFile(filepath.Join(root, "worktree", ".git"), []byte("gitdir: x"), 0o644); err != nil {
		t.Fatal(err)
	}

	res, err := ScanWorkDirs(s, []string{root, "/definitely/not/here"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, p := range res.Added {
		got[filepath.Base(p.Path)] = true
	}
	want := map[string]bool{"alpha": true, "beta": true, "worktree": true}
	if len(got) != len(want) {
		t.Fatalf("added %v, want %v", got, want)
	}
	for k := range want {
		if !got[k] {
			t.Errorf("missing %s in %v", k, got)
		}
	}
	if len(res.Errors) != 1 {
		t.Errorf("errors = %v, want 1 (missing work dir)", res.Errors)
	}

	// Second scan is idempotent.
	res, err = ScanWorkDirs(s, []string{root}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Added) != 0 || len(res.Skipped) != 3 {
		t.Errorf("rescan added=%d skipped=%d", len(res.Added), len(res.Skipped))
	}
	if all, _ := s.List(); len(all) != 3 {
		t.Errorf("store has %d projects, want 3", len(all))
	}
}

func TestScanDepthLimit(t *testing.T) {
	s := newStore(t)
	root := t.TempDir()
	mk(t, root, "a/b/.git")
	res, _ := ScanWorkDirs(s, []string{root}, 1)
	if len(res.Added) != 0 {
		t.Errorf("depth 1 should not reach a/b, added %v", res.Added)
	}
	res, _ = ScanWorkDirs(s, []string{root}, 2)
	if len(res.Added) != 1 {
		t.Errorf("depth 2 should find a/b, added %v", res.Added)
	}
}
