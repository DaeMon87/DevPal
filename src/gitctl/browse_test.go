package gitctl

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func browseRepo(t *testing.T) (*Repo, string) {
	r, dir := newRepo(t)
	os.MkdirAll(filepath.Join(dir, "src", "deep"), 0o755)
	os.MkdirAll(filepath.Join(dir, "docs"), 0o755)
	write(t, dir, "src/main.go", "package main\n\nfunc main() {}\n")
	write(t, dir, "src/deep/x.txt", "x")
	write(t, dir, "docs/Readme.md", "# hi")
	write(t, dir, "Zebra.txt", "z")
	write(t, dir, "bin.dat", "ab\x00cd")
	write(t, dir, "big.txt", strings.Repeat("0123456789\n", 1000))
	os.Symlink("src/main.go", filepath.Join(dir, "link"))
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-m", "add files")
	git(t, dir, "tag", "v1")
	return r, dir
}

func TestTreeListsDirsFirstAndNestedDirs(t *testing.T) {
	r, _ := browseRepo(t)
	root, err := r.Tree(ctx, "main", "")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range root {
		got = append(got, e.Type[:1]+":"+e.Name)
	}
	want := "d:docs d:src f:a.txt f:big.txt f:bin.dat s:link f:Zebra.txt"
	if strings.Join(got, " ") != want {
		t.Errorf("root = %v\nwant   %s", got, want)
	}
	sub, err := r.Tree(ctx, "v1", "src/deep/")
	if err != nil || len(sub) != 1 || sub[0].Path != "src/deep/x.txt" || sub[0].Size != 1 {
		t.Errorf("sub = %+v err=%v", sub, err)
	}
}

func TestTreeAndBlobRejectBadInput(t *testing.T) {
	r, _ := browseRepo(t)
	for _, bad := range []string{"-x", "--output=/tmp/x", "a..b", "main:src", "a b", "", "ma\nin"} {
		if _, err := r.Tree(ctx, bad, ""); !errors.Is(err, ErrInvalidArg) {
			t.Errorf("ref %q: want ErrInvalidArg, got %v", bad, err)
		}
	}
	for _, bad := range []string{"../etc", "src/../../x", "src//x", "./src", "a/./b"} {
		if _, err := r.Tree(ctx, "main", bad); !errors.Is(err, ErrInvalidArg) {
			t.Errorf("path %q: want ErrInvalidArg, got %v", bad, err)
		}
	}
	if _, err := r.Tree(ctx, "no-such-branch", ""); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing ref: %v", err)
	}
	if _, err := r.Tree(ctx, "main", "nope"); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing dir: %v", err)
	}
	if _, err := r.Tree(ctx, "main", "a.txt"); !errors.Is(err, ErrNotFound) {
		t.Errorf("a file is not a directory: %v", err)
	}
	if _, err := r.ReadBlob(ctx, "main", "src", 100); !errors.Is(err, ErrNotFound) {
		t.Errorf("a directory is not a file: %v", err)
	}
}

func TestReadBlob(t *testing.T) {
	r, _ := browseRepo(t)
	b, err := r.ReadBlob(ctx, "main", "src/main.go", 1<<20)
	if err != nil || b.Content != "package main\n\nfunc main() {}\n" || b.Lines != 3 || b.Binary || b.Truncated {
		t.Errorf("text blob = %+v err=%v", b, err)
	}
	b, _ = r.ReadBlob(ctx, "main", "bin.dat", 1<<20)
	if !b.Binary || b.Content != "" || b.Size != 5 {
		t.Errorf("binary blob = %+v", b)
	}
	b, _ = r.ReadBlob(ctx, "main", "big.txt", 100)
	if !b.Truncated || len(b.Content) != 100 || b.Size != 11000 {
		t.Errorf("truncated blob: truncated=%v len=%d size=%d", b.Truncated, len(b.Content), b.Size)
	}
	if b, _ := r.ReadBlob(ctx, "main", "link", 100); b.Content != "src/main.go" {
		t.Errorf("symlink shows its target: %+v", b)
	}
	// Reads the committed version, not the working tree.
	write(t, r.Path, "a.txt", "changed in working tree")
	if b, _ := r.ReadBlob(ctx, "main", "a.txt", 100); b.Content != "base\n" {
		t.Errorf("blob read from the working tree: %q", b.Content)
	}
}

func TestLastCommitRefsAndChanges(t *testing.T) {
	r, dir := browseRepo(t)
	c, err := r.LastCommit(ctx, "main", "src")
	if err != nil || c == nil || c.Subject != "add files" || c.Author == "" || c.Date == "" {
		t.Errorf("last commit = %+v err=%v", c, err)
	}
	if c, _ := r.LastCommit(ctx, "main", "a.txt"); c == nil || c.Subject != "init" {
		t.Errorf("a.txt last commit = %+v", c)
	}
	git(t, dir, "branch", "feature")
	rs, err := r.Refs(ctx)
	if err != nil || rs.Current != "main" || strings.Join(rs.Branches, ",") != "feature,main" || len(rs.Tags) != 1 || rs.Tags[0] != "v1" {
		t.Errorf("refs = %+v err=%v", rs, err)
	}

	write(t, dir, "a.txt", "edited")
	write(t, dir, "new file.txt", "n")
	git(t, dir, "rm", "-q", "Zebra.txt")
	git(t, dir, "mv", "docs/Readme.md", "docs/Moved.md")
	ch, err := r.Changes(ctx)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, c := range ch {
		got[c.Path] = c.Status
	}
	want := map[string]string{"a.txt": "modified", "new file.txt": "untracked", "Zebra.txt": "deleted", "docs/Moved.md": "renamed"}
	if len(got) != len(want) {
		t.Fatalf("changes = %v", got)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %q, want %q (all: %v)", k, got[k], v, got)
		}
	}
}

func TestCommitOnlyGivenPathsAndIdentity(t *testing.T) {
	r, dir := newRepo(t)
	write(t, dir, "a.txt", "changed")
	write(t, dir, "b.txt", "b")
	git(t, dir, "add", "b.txt") // already staged, but not requested
	if _, err := r.Commit(ctx, "only a", "a.txt"); err != nil {
		t.Fatal(err)
	}
	if got := git(t, dir, "show", "--name-only", "--format=", "HEAD"); strings.TrimSpace(got) != "a.txt" {
		t.Errorf("commit contained %q", got)
	}
	creds := &Credentials{AuthorName: "Ada Lovelace", AuthorEmail: "ada@example.com"}
	cr := r.WithCredentials(creds)
	if _, err := cr.Commit(ctx, "with identity"); err != nil {
		t.Fatal(err)
	}
	if got := git(t, dir, "log", "-1", "--format=%an <%ae> / %cn <%ce>"); strings.TrimSpace(got) != "Ada Lovelace <ada@example.com> / Ada Lovelace <ada@example.com>" {
		t.Errorf("identity = %q", got)
	}
}

func TestCommitHandlesRenamesDeletionsAndUntracked(t *testing.T) {
	r, dir := newRepo(t)
	write(t, dir, "keep.txt", "k")
	write(t, dir, "old.txt", "o")
	write(t, dir, "gone.txt", "g")
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-m", "setup")

	git(t, dir, "mv", "old.txt", "new.txt")   // staged rename
	os.Remove(filepath.Join(dir, "gone.txt")) // unstaged deletion
	write(t, dir, "keep.txt", "changed")      // unstaged edit we will not commit
	os.MkdirAll(filepath.Join(dir, "sub"), 0o755)
	write(t, dir, "sub/fresh.txt", "f") // untracked, selected
	write(t, dir, "skipped.txt", "s")   // untracked, not selected

	ch, _ := r.Changes(ctx)
	var rename Change
	for _, c := range ch {
		if c.Status == "renamed" {
			rename = c
		}
	}
	if rename.Path != "new.txt" || rename.OrigPath != "old.txt" {
		t.Fatalf("rename = %+v", rename)
	}

	if _, err := r.Commit(ctx, "selected", rename.Path, rename.OrigPath, "gone.txt", "sub/fresh.txt"); err != nil {
		t.Fatal(err)
	}
	if got := strings.Fields(git(t, dir, "show", "--name-status", "--format=", "HEAD")); strings.Join(got, " ") != "D gone.txt R100 old.txt new.txt A sub/fresh.txt" {
		t.Errorf("commit contained %v", got)
	}
	left := git(t, dir, "status", "--porcelain")
	if !strings.Contains(left, " M keep.txt") || !strings.Contains(left, "?? skipped.txt") || strings.Contains(left, "new.txt") {
		t.Errorf("working tree after commit:\n%s", left)
	}
	if _, err := r.Commit(ctx, "again", "skipped.txt", "keep.txt"); err != nil {
		t.Fatal(err) // keep.txt is still modified, so this is a real commit
	}
	if _, err := r.Commit(ctx, "nothing", "keep.txt"); !errors.Is(err, ErrNothingToCommit) {
		t.Errorf("want ErrNothingToCommit, got %v", err)
	}
	for _, bad := range []string{"-A", "a\nb", ""} {
		if _, err := r.Commit(ctx, "m", bad); !errors.Is(err, ErrInvalidArg) {
			t.Errorf("path %q: want ErrInvalidArg, got %v", bad, err)
		}
	}
}
