package gitctl

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// ErrNotFound means the ref or path does not exist in the repository.
var ErrNotFound = errors.New("not found in repository")

var refRe = regexp.MustCompile(`^[A-Za-z0-9._/@+-]+$`)

// cleanRef accepts branch names, tag names and commit IDs. It rejects
// anything git would read as an option or as "ref:path" syntax.
func cleanRef(ref string) (string, error) {
	if ref == "" || strings.HasPrefix(ref, "-") || strings.Contains(ref, "..") || !refRe.MatchString(ref) {
		return "", fmt.Errorf("%w: ref %q", ErrInvalidArg, ref)
	}
	return ref, nil
}

// cleanRepoPath normalises a repository-relative path ("" is the root) and
// rejects anything that could climb out of the tree.
func cleanRepoPath(p string) (string, error) {
	p = strings.Trim(p, "/")
	if p == "" {
		return "", nil
	}
	if strings.ContainsAny(p, "\x00\n") {
		return "", fmt.Errorf("%w: path", ErrInvalidArg)
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return "", fmt.Errorf("%w: path %q", ErrInvalidArg, p)
		}
	}
	return p, nil
}

func (r *Repo) resolve(ctx context.Context, ref string) (string, error) {
	ref, err := cleanRef(ref)
	if err != nil {
		return "", err
	}
	sha, err := r.run(ctx, "rev-parse", "--verify", "--quiet", ref+"^{commit}")
	if err != nil || sha == "" {
		return "", fmt.Errorf("%w: ref %q", ErrNotFound, ref)
	}
	return sha, nil
}

// TreeEntry is one item in a directory listing.
type TreeEntry struct {
	Name string `json:"name"`
	Path string `json:"path"`
	Type string `json:"type"` // dir, file, symlink or submodule
	Size int64  `json:"size,omitempty"`
	// Last commit that touched the entry, filled by AddLastCommits.
	Commit *CommitInfo `json:"commit,omitempty"`
}

type CommitInfo struct {
	SHA     string `json:"sha"`
	Author  string `json:"author"`
	Date    string `json:"date"` // RFC 3339
	Subject string `json:"subject"`
}

// Tree lists the directory dir (repo-relative, "" for the root) at ref,
// directories first, then files, each group in case-insensitive order.
func (r *Repo) Tree(ctx context.Context, ref, dir string) ([]TreeEntry, error) {
	sha, err := r.resolve(ctx, ref)
	if err != nil {
		return nil, err
	}
	dir, err = cleanRepoPath(dir)
	if err != nil {
		return nil, err
	}
	spec := sha
	if dir != "" {
		spec = sha + ":" + dir
	}
	if dir != "" {
		if t, err := r.run(ctx, "cat-file", "-t", spec); err != nil || t != "tree" {
			return nil, fmt.Errorf("%w: directory %q", ErrNotFound, dir)
		}
	}
	out, err := r.runRaw(ctx, "ls-tree", "-z", "-l", spec)
	if err != nil {
		return nil, err
	}
	entries := []TreeEntry{}
	for _, rec := range bytes.Split(out, []byte{0}) {
		if len(rec) == 0 {
			continue
		}
		meta, name, ok := strings.Cut(string(rec), "\t")
		f := strings.Fields(meta)
		if !ok || len(f) < 4 {
			continue
		}
		e := TreeEntry{Name: name, Path: path.Join(dir, name)}
		switch {
		case f[1] == "tree":
			e.Type = "dir"
		case f[1] == "commit":
			e.Type = "submodule"
		case f[0] == "120000":
			e.Type = "symlink"
		default:
			e.Type = "file"
		}
		if n, err := strconv.ParseInt(f[3], 10, 64); err == nil {
			e.Size = n
		}
		entries = append(entries, e)
	}
	sort.SliceStable(entries, func(i, j int) bool {
		di, dj := entries[i].Type == "dir", entries[j].Type == "dir"
		if di != dj {
			return di
		}
		return strings.ToLower(entries[i].Name) < strings.ToLower(entries[j].Name)
	})
	return entries, nil
}

// LastCommit returns the most recent commit at ref that touched p.
func (r *Repo) LastCommit(ctx context.Context, ref, p string) (*CommitInfo, error) {
	sha, err := r.resolve(ctx, ref)
	if err != nil {
		return nil, err
	}
	p, err = cleanRepoPath(p)
	if err != nil {
		return nil, err
	}
	args := []string{"log", "-1", "--format=%H%x1f%an%x1f%aI%x1f%s", sha, "--"}
	if p != "" {
		args = append(args, p)
	}
	out, err := r.run(ctx, args...)
	if err != nil || out == "" {
		return nil, err
	}
	f := strings.SplitN(out, "\x1f", 4)
	if len(f) != 4 {
		return nil, nil
	}
	return &CommitInfo{SHA: f[0], Author: f[1], Date: f[2], Subject: f[3]}, nil
}

// Blob is a file's content at a ref.
type Blob struct {
	Path      string `json:"path"`
	Size      int64  `json:"size"`
	Binary    bool   `json:"binary"`
	Truncated bool   `json:"truncated"` // content holds only the first MaxBytes
	Content   string `json:"content"`
	Lines     int    `json:"lines"`
}

// ReadBlob returns the file at ref:p. Content is omitted for binary files
// (a NUL byte in the first 8000 bytes, git's own test) and cut at max bytes.
func (r *Repo) ReadBlob(ctx context.Context, ref, p string, max int64) (Blob, error) {
	b := Blob{}
	sha, err := r.resolve(ctx, ref)
	if err != nil {
		return b, err
	}
	p, err = cleanRepoPath(p)
	if err != nil || p == "" {
		return b, fmt.Errorf("%w: file path", ErrInvalidArg)
	}
	spec := sha + ":" + p
	if t, err := r.run(ctx, "cat-file", "-t", spec); err != nil || t != "blob" {
		return b, fmt.Errorf("%w: file %q", ErrNotFound, p)
	}
	sz, err := r.run(ctx, "cat-file", "-s", spec)
	if err != nil {
		return b, err
	}
	b.Path = p
	b.Size, _ = strconv.ParseInt(sz, 10, 64)

	cctx, cancel := context.WithCancel(ctx)
	defer cancel()
	cmd := command(cctx, r.bin(), r.Creds, "-C", r.Path, "cat-file", "blob", spec)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return b, err
	}
	if err := cmd.Start(); err != nil {
		return b, err
	}
	data, err := io.ReadAll(io.LimitReader(stdout, max))
	cancel() // stop git early when the file is bigger than max
	_ = cmd.Wait()
	if err != nil {
		return b, err
	}
	head := data
	if len(head) > 8000 {
		head = head[:8000]
	}
	if bytes.IndexByte(head, 0) >= 0 {
		b.Binary = true
		return b, nil
	}
	b.Truncated = b.Size > int64(len(data))
	text := string(data)
	if b.Truncated && !utf8.ValidString(text) { // a cut can split a multi-byte character
		text = strings.ToValidUTF8(text, "\uFFFD")
	}
	b.Content = strings.ToValidUTF8(text, "\uFFFD")
	b.Lines = strings.Count(b.Content, "\n")
	if b.Content != "" && !strings.HasSuffix(b.Content, "\n") {
		b.Lines++
	}
	return b, nil
}

// Refs lists what can be browsed.
type Refs struct {
	Current  string   `json:"current"`
	Branches []string `json:"branches"` // local and remote-only, sorted
	Tags     []string `json:"tags"`     // newest first, at most 200
}

func (r *Repo) Refs(ctx context.Context) (Refs, error) {
	rs := Refs{Branches: []string{}, Tags: []string{}}
	bs, err := r.BranchSet(ctx)
	if err != nil {
		return rs, err
	}
	seen := map[string]bool{}
	for _, n := range append(append([]string{}, bs.Local...), bs.Remote...) {
		if !seen[n] {
			seen[n] = true
			rs.Branches = append(rs.Branches, n)
		}
	}
	sort.Strings(rs.Branches)
	rs.Current = bs.Current
	out, err := r.run(ctx, "for-each-ref", "--sort=-creatordate", "--count=200", "--format=%(refname:short)", "refs/tags")
	if err != nil {
		return rs, err
	}
	for _, t := range strings.Split(out, "\n") {
		if t != "" {
			rs.Tags = append(rs.Tags, t)
		}
	}
	return rs, nil
}

// Change is one path with uncommitted changes.
type Change struct {
	Path string `json:"path"`
	// OrigPath is the old name of a renamed file. Commit it together with Path.
	OrigPath string `json:"origPath,omitempty"`
	Status   string `json:"status"` // modified, added, deleted, renamed, untracked, conflicted
	Staged   bool   `json:"staged"`
}

// Changes lists uncommitted changes (at most 500), including untracked files.
func (r *Repo) Changes(ctx context.Context) ([]Change, error) {
	out, err := r.runRaw(ctx, "status", "--porcelain=v1", "-z", "--untracked-files=all")
	if err != nil {
		return nil, err
	}
	recs := bytes.Split(out, []byte{0})
	changes := []Change{}
	for i := 0; i < len(recs) && len(changes) < 500; i++ {
		rec := string(recs[i])
		if len(rec) < 4 {
			continue
		}
		x, y, p := rec[0], rec[1], rec[3:]
		c := Change{Path: p, Staged: x != ' ' && x != '?'}
		if (x == 'R' || x == 'C') && i+1 < len(recs) {
			i++ // the next record is the original name
			c.OrigPath = string(recs[i])
		}
		switch {
		case x == '?' && y == '?':
			c.Status = "untracked"
		case x == 'U' || y == 'U' || (x == 'A' && y == 'A') || (x == 'D' && y == 'D'):
			c.Status = "conflicted"
		case x == 'R' || y == 'R':
			c.Status = "renamed"
		case x == 'A' || y == 'A':
			c.Status = "added"
		case x == 'D' || y == 'D':
			c.Status = "deleted"
		default:
			c.Status = "modified"
		}
		changes = append(changes, c)
	}
	return changes, nil
}
