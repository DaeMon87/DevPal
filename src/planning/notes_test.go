package planning

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, dir, rel, content string) {
	t.Helper()
	full := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func str(s string) *string { return &s }

func TestReadNotesWithNoFile(t *testing.T) {
	n, err := ReadNotes(t.TempDir())
	if err != nil || n.Exists || n.Content != "" || n.Version != "" || n.Path != PreferredNotesPath {
		t.Fatalf("got %+v, %v", n, err)
	}
}

func TestReadNotesPrefersDocsOverRoot(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, RootNotesPath, "root")
	n, _ := ReadNotes(dir)
	if n.Path != RootNotesPath || n.Content != "root" || !n.Exists {
		t.Fatalf("root only: %+v", n)
	}
	write(t, dir, PreferredNotesPath, "docs")
	n, _ = ReadNotes(dir)
	if n.Path != PreferredNotesPath || n.Content != "docs" {
		t.Fatalf("both: %+v", n)
	}
}

func TestWriteCreatesDocsFile(t *testing.T) {
	dir := t.TempDir()
	n, err := WriteNotes(dir, "# Plan\n", str(""))
	if err != nil || !n.Exists || n.Path != PreferredNotesPath || n.Content != "# Plan\n" || n.Version == "" {
		t.Fatalf("got %+v, %v", n, err)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "docs", "PROJECTPLAN.md"))
	if string(b) != "# Plan\n" {
		t.Fatalf("file = %q", b)
	}
	if _, err := os.Stat(filepath.Join(dir, RootNotesPath)); err == nil {
		t.Fatal("must not create a root file")
	}
}

func TestWriteUpdatesRootFileInPlace(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, RootNotesPath, "old")
	cur, _ := ReadNotes(dir)
	n, err := WriteNotes(dir, "new", &cur.Version)
	if err != nil || n.Path != RootNotesPath || n.Content != "new" {
		t.Fatalf("got %+v, %v", n, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "docs")); err == nil {
		t.Fatal("must not create docs/ when a root file is in use")
	}
}

func TestWriteDetectsChangesMadeElsewhere(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, PreferredNotesPath, "v1")
	seen, _ := ReadNotes(dir)
	write(t, dir, PreferredNotesPath, "edited in an IDE")
	if _, err := WriteNotes(dir, "mine", &seen.Version); !errors.Is(err, ErrConflict) {
		t.Fatalf("want ErrConflict, got %v", err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, PreferredNotesPath)); string(b) != "edited in an IDE" {
		t.Fatalf("conflicting save must not write; file = %q", b)
	}
	// A client that expected "no file" conflicts once a file exists.
	if _, err := WriteNotes(dir, "mine", str("")); !errors.Is(err, ErrConflict) {
		t.Fatalf("want ErrConflict, got %v", err)
	}
	// Without a version the save is forced.
	if _, err := WriteNotes(dir, "forced", nil); err != nil {
		t.Fatal(err)
	}
}

func TestWriteKeepsCRLFAndMode(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, PreferredNotesPath, "a\r\nb\r\n")
	if err := os.Chmod(filepath.Join(dir, PreferredNotesPath), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := WriteNotes(dir, "x\ny\n", nil); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(dir, PreferredNotesPath))
	if string(b) != "x\r\ny\r\n" {
		t.Fatalf("file = %q", b)
	}
	if info, _ := os.Stat(filepath.Join(dir, PreferredNotesPath)); info.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %v", info.Mode().Perm())
	}
}

func TestWriteLeavesNoTempFiles(t *testing.T) {
	dir := t.TempDir()
	WriteNotes(dir, "a", nil)
	WriteNotes(dir, "b", nil)
	entries, _ := os.ReadDir(filepath.Join(dir, "docs"))
	if len(entries) != 1 {
		t.Fatalf("docs/ has %d entries, want 1", len(entries))
	}
}

func TestNotesRefuseSymlinksAndOversize(t *testing.T) {
	dir := t.TempDir()
	outside := filepath.Join(t.TempDir(), "secret.md")
	os.WriteFile(outside, []byte("secret"), 0o644)
	os.MkdirAll(filepath.Join(dir, "docs"), 0o755)
	if err := os.Symlink(outside, filepath.Join(dir, PreferredNotesPath)); err != nil {
		t.Skip("symlinks unavailable")
	}
	if _, err := ReadNotes(dir); !errors.Is(err, ErrInvalid) {
		t.Fatalf("read symlink: want ErrInvalid, got %v", err)
	}
	if _, err := WriteNotes(dir, "overwrite", nil); !errors.Is(err, ErrInvalid) {
		t.Fatalf("write symlink: want ErrInvalid, got %v", err)
	}
	if b, _ := os.ReadFile(outside); string(b) != "secret" {
		t.Fatal("the file outside the project was modified")
	}

	clean := t.TempDir()
	if _, err := WriteNotes(clean, strings.Repeat("x", MaxNotes+1), nil); !errors.Is(err, ErrInvalid) {
		t.Fatalf("oversize: want ErrInvalid, got %v", err)
	}
}

func TestDocsDirectorySymlinkCannotEscapeProject(t *testing.T) {
	dir, outside := t.TempDir(), t.TempDir()
	if err := os.Symlink(outside, filepath.Join(dir, "docs")); err != nil {
		t.Skip("symlinks unavailable")
	}
	if _, err := WriteNotes(dir, "x", nil); err == nil {
		t.Fatal("expected an error")
	}
	if entries, _ := os.ReadDir(outside); len(entries) != 0 {
		t.Fatalf("wrote outside the project: %v", entries)
	}
}
