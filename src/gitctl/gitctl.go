// Package gitctl runs git operations against a single project's repository
// by shelling out to the git binary.
package gitctl

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"
)

var (
	ErrMergeConflict   = errors.New("merge conflict: the merge was aborted and the branch restored; resolve the conflict manually")
	ErrDirtyTree       = errors.New("working tree has uncommitted changes")
	ErrNothingToCommit = errors.New("nothing to commit")
	ErrInvalidArg      = errors.New("invalid argument")
)

// CommandError carries git's stderr for failed commands.
type CommandError struct {
	Args   []string
	Stderr string
	Err    error
}

func (e *CommandError) Error() string {
	return fmt.Sprintf("git %s: %v: %s", strings.Join(e.Args, " "), e.Err, e.Stderr)
}
func (e *CommandError) Unwrap() error { return e.Err }

// Repo is a git working tree.
type Repo struct {
	Path string
	Bin  string // defaults to "git"
	// Creds, when set, authenticate commands that talk to a remote.
	Creds *Credentials
}

// WithCredentials returns a copy of the repo that authenticates with c.
func (r *Repo) WithCredentials(c *Credentials) *Repo {
	cp := *r
	cp.Creds = c
	return &cp
}

func New(path string) *Repo { return &Repo{Path: path, Bin: "git"} }

func (r *Repo) bin() string {
	if r.Bin == "" {
		return "git"
	}
	return r.Bin
}

// runRaw returns stdout untouched (needed for NUL-separated output).
func (r *Repo) runRaw(ctx context.Context, args ...string) ([]byte, error) {
	cmd := command(ctx, r.bin(), r.Creds, append([]string{"-C", r.Path}, args...)...)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		return out.Bytes(), &CommandError{Args: args, Stderr: strings.TrimSpace(errb.String()), Err: err}
	}
	return out.Bytes(), nil
}

func (r *Repo) run(ctx context.Context, args ...string) (string, error) {
	out, err := r.runRaw(ctx, args...)
	return strings.TrimSpace(string(out)), err
}

// CurrentBranch returns the checked-out branch, or "HEAD" when detached.
func (r *Repo) CurrentBranch(ctx context.Context) (string, error) {
	return r.run(ctx, "rev-parse", "--abbrev-ref", "HEAD")
}

// Head returns the commit SHA of HEAD.
func (r *Repo) Head(ctx context.Context) (string, error) {
	return r.run(ctx, "rev-parse", "HEAD")
}

// Branches returns local branch names mapped to their tip SHA.
func (r *Repo) Branches(ctx context.Context) (map[string]string, error) {
	out, err := r.run(ctx, "for-each-ref", "--format=%(refname:short) %(objectname)", "refs/heads")
	if err != nil {
		return nil, err
	}
	m := map[string]string{}
	for _, line := range strings.Split(out, "\n") {
		if f := strings.Fields(line); len(f) == 2 {
			m[f[0]] = f[1]
		}
	}
	return m, nil
}

// IsClean reports whether tracked files have no uncommitted changes.
func (r *Repo) IsClean(ctx context.Context) (bool, error) {
	out, err := r.run(ctx, "status", "--porcelain", "--untracked-files=no")
	return out == "", err
}

func (r *Repo) validBranch(ctx context.Context, name string) error {
	if name == "" || strings.HasPrefix(name, "-") {
		return fmt.Errorf("%w: branch %q", ErrInvalidArg, name)
	}
	if _, err := r.run(ctx, "check-ref-format", "--branch", name); err != nil {
		return fmt.Errorf("%w: branch %q", ErrInvalidArg, name)
	}
	return nil
}

// SwitchBranch checks out an existing branch, or creates it from the current
// HEAD when create is true.
func (r *Repo) SwitchBranch(ctx context.Context, name string, create bool) error {
	if err := r.validBranch(ctx, name); err != nil {
		return err
	}
	if create {
		_, err := r.run(ctx, "switch", "-c", name)
		return err
	}
	_, err := r.run(ctx, "switch", name)
	return err
}

// Pull fetches all tags and fast-forwards the current branch from its
// upstream. It never creates a merge commit, so it cannot leave a conflict.
// It returns git's summary output.
func (r *Repo) Pull(ctx context.Context) (string, error) {
	return r.run(ctx, "pull", "--tags", "--ff-only")
}

// Push sends the current branch to its upstream. When the branch has no
// upstream it is published to "origin" and set up to track it. Git reports
// push progress on stderr, so the returned summary is stderr and stdout combined.
func (r *Repo) Push(ctx context.Context) (string, error) {
	branch, err := r.CurrentBranch(ctx)
	if err != nil {
		return "", err
	}
	if branch == "HEAD" {
		return "", fmt.Errorf("%w: cannot push a detached HEAD", ErrInvalidArg)
	}
	args := []string{"push"}
	if _, err := r.run(ctx, "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{upstream}"); err != nil {
		args = append(args, "--set-upstream", "origin", branch)
	}
	cmd := command(ctx, r.bin(), r.Creds, append([]string{"-C", r.Path}, args...)...)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Run(); err != nil {
		return "", &CommandError{Args: args, Stderr: strings.TrimSpace(out.String()), Err: err}
	}
	return strings.TrimSpace(out.String()), nil
}

// Commit commits the given paths (or everything when paths is empty) and
// returns the new commit SHA. With paths, only those paths are committed even
// if other files are already staged. Untracked paths are added first; changes
// to tracked paths, including deletions and both names of a rename, are
// committed straight from the working tree.
func (r *Repo) Commit(ctx context.Context, message string, paths ...string) (string, error) {
	if strings.TrimSpace(message) == "" {
		return "", fmt.Errorf("%w: empty commit message", ErrInvalidArg)
	}
	if len(paths) == 0 {
		if _, err := r.run(ctx, "add", "-A"); err != nil {
			return "", err
		}
		if _, err := r.run(ctx, "diff", "--cached", "--quiet"); err == nil {
			return "", ErrNothingToCommit
		}
		if _, err := r.run(ctx, "commit", "-m", message); err != nil {
			return "", err
		}
		return r.Head(ctx)
	}
	for _, p := range paths {
		if p == "" || strings.HasPrefix(p, "-") || strings.ContainsAny(p, "\x00\n") {
			return "", fmt.Errorf("%w: path %q", ErrInvalidArg, p)
		}
	}
	scope := append([]string{"--"}, paths...)
	// `git add` rejects a pathspec that only names a deleted or renamed-away
	// file, so add just the untracked ones.
	untracked, err := r.runRaw(ctx, append([]string{"ls-files", "-z", "--others", "--exclude-standard"}, scope...)...)
	if err != nil {
		return "", err
	}
	if len(untracked) > 0 {
		var toAdd []string
		for _, u := range bytes.Split(untracked, []byte{0}) {
			if len(u) > 0 {
				toAdd = append(toAdd, string(u))
			}
		}
		if _, err := r.run(ctx, append([]string{"add", "--"}, toAdd...)...); err != nil {
			return "", err
		}
	}
	if out, err := r.run(ctx, append([]string{"status", "--porcelain"}, scope...)...); err != nil {
		return "", err
	} else if out == "" {
		return "", ErrNothingToCommit
	}
	if _, err := r.run(ctx, append([]string{"commit", "-m", message}, scope...)...); err != nil {
		return "", err
	}
	return r.Head(ctx)
}

// Merge merges branch `from` into branch `into`. On a conflict the merge is
// aborted, the original branch is checked out again and ErrMergeConflict is
// returned, leaving every branch exactly as it was.
func (r *Repo) Merge(ctx context.Context, into, from string) error {
	for _, b := range []string{into, from} {
		if err := r.validBranch(ctx, b); err != nil {
			return err
		}
	}
	clean, err := r.IsClean(ctx)
	if err != nil {
		return err
	}
	if !clean {
		return ErrDirtyTree
	}
	original, err := r.CurrentBranch(ctx)
	if err != nil {
		return err
	}
	if original != into {
		if _, err := r.run(ctx, "switch", into); err != nil {
			return err
		}
	}
	before, err := r.Head(ctx)
	if err != nil {
		return err
	}
	restore := func() {
		if original != into && original != "HEAD" {
			_, _ = r.run(ctx, "switch", original)
		}
	}

	_, mergeErr := r.run(ctx, "merge", "--no-edit", from, "--")
	if mergeErr == nil {
		restore()
		return nil
	}
	// Roll back whatever state the failed merge left behind.
	conflicted := r.mergeInProgress(ctx)
	if conflicted {
		_, _ = r.run(ctx, "merge", "--abort")
	}
	if head, err := r.Head(ctx); err == nil && head != before {
		_, _ = r.run(ctx, "reset", "--hard", before)
	}
	restore()
	if conflicted {
		return ErrMergeConflict
	}
	return mergeErr
}

func (r *Repo) mergeInProgress(ctx context.Context) bool {
	_, err := r.run(ctx, "rev-parse", "-q", "--verify", "MERGE_HEAD")
	return err == nil
}

// LogEntry is a commit summary.
type LogEntry struct {
	SHA     string `json:"sha"`
	Author  string `json:"author"`
	Subject string `json:"subject"`
}

// Log runs `git log` with the given revision args (e.g. "a..b" or "-1", "sha").
func (r *Repo) Log(ctx context.Context, revArgs ...string) ([]LogEntry, error) {
	args := append([]string{"log", "--format=%H%x1f%an%x1f%s"}, revArgs...)
	out, err := r.run(ctx, append(args, "--")...)
	if err != nil || out == "" {
		return nil, err
	}
	var entries []LogEntry
	for _, line := range strings.Split(out, "\n") {
		f := strings.SplitN(line, "\x1f", 3)
		if len(f) == 3 {
			entries = append(entries, LogEntry{SHA: f[0], Author: f[1], Subject: f[2]})
		}
	}
	return entries, nil
}

// Status is a snapshot of a repository's state.
type Status struct {
	Branch   string `json:"branch"`             // "HEAD" when detached
	SHA      string `json:"sha"`                // abbreviated; empty before the first commit
	Subject  string `json:"subject"`            // subject line of HEAD
	Dirty    int    `json:"dirty"`              // changed or untracked paths
	Upstream string `json:"upstream,omitempty"` // e.g. origin/main; empty when none
	Ahead    int    `json:"ahead"`
	Behind   int    `json:"behind"`
	// FetchedAt is when the repo last fetched (mtime of FETCH_HEAD), RFC 3339.
	// Empty when it has never fetched. Ahead/Behind are only as fresh as this.
	FetchedAt string `json:"fetchedAt,omitempty"`
}

// Status reports branch, HEAD commit, uncommitted changes and position
// relative to the upstream branch.
func (r *Repo) Status(ctx context.Context) (Status, error) {
	var st Status
	out, err := r.run(ctx, "status", "--porcelain=v2", "--branch")
	if err != nil {
		return st, err
	}
	for _, line := range strings.Split(out, "\n") {
		switch {
		case strings.HasPrefix(line, "# branch.head "):
			st.Branch = strings.TrimPrefix(line, "# branch.head ")
			if st.Branch == "(detached)" {
				st.Branch = "HEAD"
			}
		case strings.HasPrefix(line, "# branch.upstream "):
			st.Upstream = strings.TrimPrefix(line, "# branch.upstream ")
		case strings.HasPrefix(line, "# branch.ab "):
			fmt.Sscanf(strings.TrimPrefix(line, "# branch.ab "), "+%d -%d", &st.Ahead, &st.Behind)
		case line != "" && !strings.HasPrefix(line, "#"):
			st.Dirty++
		}
	}
	// A repo with no commits has no HEAD to describe.
	if info, err := r.run(ctx, "log", "-1", "--format=%h%x1f%s"); err == nil && info != "" {
		parts := strings.SplitN(info, "\x1f", 2)
		st.SHA = parts[0]
		if len(parts) == 2 {
			st.Subject = parts[1]
		}
	}
	if p, err := r.run(ctx, "rev-parse", "--path-format=absolute", "--git-path", "FETCH_HEAD"); err == nil {
		if fi, err := os.Stat(p); err == nil {
			st.FetchedAt = fi.ModTime().UTC().Format(time.RFC3339)
		}
	}
	return st, nil
}

// BranchSet lists a repository's branches. Remote names have the remote's
// name removed ("origin/main" is "main"); "HEAD" pointers are skipped.
type BranchSet struct {
	Local   []string
	Remote  []string
	Current string // empty when detached or no commits yet
}

// Has reports whether the branch exists locally or on any remote.
func (b BranchSet) Has(name string) bool {
	return slices.Contains(b.Local, name) || slices.Contains(b.Remote, name)
}

func (r *Repo) BranchSet(ctx context.Context) (BranchSet, error) {
	var bs BranchSet
	out, err := r.run(ctx, "for-each-ref", "--format=%(refname)", "refs/heads", "refs/remotes")
	if err != nil {
		return bs, err
	}
	for _, ref := range strings.Split(out, "\n") {
		switch {
		case strings.HasPrefix(ref, "refs/heads/"):
			bs.Local = append(bs.Local, strings.TrimPrefix(ref, "refs/heads/"))
		case strings.HasPrefix(ref, "refs/remotes/"):
			rest := strings.TrimPrefix(ref, "refs/remotes/")
			if _, name, ok := strings.Cut(rest, "/"); ok && name != "HEAD" {
				bs.Remote = append(bs.Remote, name)
			}
		}
	}
	if cur, err := r.CurrentBranch(ctx); err == nil && cur != "HEAD" {
		bs.Current = cur
	}
	return bs, nil
}
