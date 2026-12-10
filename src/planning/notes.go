package planning

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strconv"
	"strings"
	"time"
)

// A project's notes live in a Markdown file inside the project, so they are versioned with the code.
// docs/PROJECTPLAN.md is preferred. A PROJECTPLAN.md in the project root is also accepted.
const (
	PreferredNotesPath = "docs/PROJECTPLAN.md"
	RootNotesPath      = "PROJECTPLAN.md"
	// MaxNotes caps the size of the notes file (bytes).
	MaxNotes = 1 << 20
)

// ErrConflict means the notes file changed on disk since the caller read it.
var ErrConflict = errors.New("the notes file changed on disk")

// Notes is the state of a project's notes file.
type Notes struct {
	// Path is the file used, relative to the project. When no file exists yet it is where one would be created.
	Path   string `json:"path"`
	Exists bool   `json:"exists"`
	// Content is the file's text; empty when the file does not exist.
	Content string `json:"content"`
	// Version identifies the content (a SHA-256). Send it back when saving to detect edits made elsewhere.
	// It is empty when the file does not exist.
	Version   string    `json:"version"`
	UpdatedAt time.Time `json:"updatedAt"`
}

func versionOf(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// locate returns the notes file in use (docs/ first), or the preferred path with a nil info when none exists.
func locate(root *os.Root) (string, fs.FileInfo, error) {
	for _, p := range []string{PreferredNotesPath, RootNotesPath} {
		info, err := root.Lstat(p)
		switch {
		case err == nil:
			if !info.Mode().IsRegular() {
				return "", nil, fmt.Errorf("%w: %s is not a regular file", ErrInvalid, p)
			}
			return p, info, nil
		case errors.Is(err, fs.ErrNotExist):
			continue
		default:
			return "", nil, fmt.Errorf("%w: %s: %v", ErrInvalid, p, err)
		}
	}
	return PreferredNotesPath, nil, nil
}

func readNotes(root *os.Root) (Notes, error) {
	path, info, err := locate(root)
	if err != nil {
		return Notes{}, err
	}
	n := Notes{Path: path}
	if info == nil {
		return n, nil
	}
	f, err := root.Open(path)
	if err != nil {
		return Notes{}, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, MaxNotes+1))
	if err != nil {
		return Notes{}, err
	}
	if len(b) > MaxNotes {
		return Notes{}, fmt.Errorf("%w: %s is larger than %d bytes", ErrInvalid, path, MaxNotes)
	}
	n.Exists, n.Content, n.Version, n.UpdatedAt = true, string(b), versionOf(b), info.ModTime().UTC()
	return n, nil
}

// ReadNotes reads a project's notes file. A project without one has empty notes.
func ReadNotes(projectDir string) (Notes, error) {
	root, err := os.OpenRoot(projectDir)
	if err != nil {
		return Notes{}, err
	}
	defer root.Close()
	return readNotes(root)
}

// WriteNotes saves the notes to the existing notes file, or creates docs/PROJECTPLAN.md.
// When expectedVersion is not nil it must equal the current version ("" means "no file yet"),
// otherwise ErrConflict is returned and nothing is written. The write goes through a temporary
// file and a rename, so a failure never leaves a half-written notes file.
func WriteNotes(projectDir, content string, expectedVersion *string) (Notes, error) {
	if len(content) > MaxNotes {
		return Notes{}, fmt.Errorf("%w: notes are larger than %d bytes", ErrInvalid, MaxNotes)
	}
	root, err := os.OpenRoot(projectDir)
	if err != nil {
		return Notes{}, err
	}
	defer root.Close()

	cur, err := readNotes(root)
	if err != nil {
		return Notes{}, err
	}
	if expectedVersion != nil && *expectedVersion != cur.Version {
		return Notes{}, ErrConflict
	}

	data := []byte(content)
	mode := fs.FileMode(0o644)
	if cur.Exists {
		if info, err := root.Lstat(cur.Path); err == nil {
			mode = info.Mode().Perm()
		}
		// Keep the file's line endings, so saving does not rewrite every line in git.
		if strings.Contains(cur.Content, "\r\n") {
			data = bytes.ReplaceAll(bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n")), []byte("\n"), []byte("\r\n"))
		}
	} else if err := root.Mkdir("docs", 0o755); err != nil && !errors.Is(err, fs.ErrExist) {
		return Notes{}, fmt.Errorf("%w: cannot create docs/: %v", ErrInvalid, err)
	}

	tmp := cur.Path + ".tmp-" + strconv.FormatInt(time.Now().UnixNano(), 36)
	f, err := root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return Notes{}, err
	}
	_, werr := f.Write(data)
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	if werr == nil {
		werr = root.Rename(tmp, cur.Path)
	}
	if werr != nil {
		root.Remove(tmp)
		return Notes{}, werr
	}
	return readNotes(root)
}
