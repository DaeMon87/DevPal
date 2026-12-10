package gitctl

import (
	"bytes"
	"context"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// scpLike matches git's "user@host:path/to/repo.git" shorthand.
var scpLike = regexp.MustCompile(`^[A-Za-z0-9._-]+@[A-Za-z0-9.-]+:[^\s]+$`)

// ValidateURL accepts https, http, ssh and git URLs and scp-style
// addresses. It rejects option-like input, other transports (ext::, file://),
// and URLs with an embedded password, which git would store in plain text in
// the repo's config.
func ValidateURL(raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return fmt.Errorf("%w: enter a repository URL", ErrInvalidArg)
	}
	if strings.HasPrefix(raw, "-") || strings.ContainsAny(raw, " \t\r\n") {
		return fmt.Errorf("%w: %q is not a valid repository URL", ErrInvalidArg, raw)
	}
	if scpLike.MatchString(raw) {
		return nil
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return fmt.Errorf("%w: %q is not a valid repository URL", ErrInvalidArg, raw)
	}
	switch u.Scheme {
	case "https", "http", "ssh", "git":
	default:
		return fmt.Errorf("%w: URL scheme %q is not supported (use https, ssh or git)", ErrInvalidArg, u.Scheme)
	}
	if _, hasPw := u.User.Password(); hasPw {
		return fmt.Errorf("%w: do not put a password or token in the URL", ErrInvalidArg)
	}
	return nil
}

// RepoName derives the directory name git would use for a URL.
func RepoName(raw string) (string, error) {
	s := strings.TrimRight(strings.TrimSpace(raw), "/")
	s = strings.TrimSuffix(s, ".git")
	if i := strings.LastIndexAny(s, "/:"); i >= 0 {
		s = s[i+1:]
	}
	if s == "" || s == "." || s == ".." || strings.ContainsAny(s, `\`) {
		return "", fmt.Errorf("%w: cannot derive a project name from %q", ErrInvalidArg, raw)
	}
	return s, nil
}

// Clone clones a repository into a new directory under root, named after the
// repository, and returns the new directory. It refuses to touch an existing
// path. Git never prompts, so private repos need creds (a git profile).
func Clone(ctx context.Context, rawURL, root string, creds *Credentials) (string, error) {
	if err := ValidateURL(rawURL); err != nil {
		return "", err
	}
	return cloneURL(ctx, strings.TrimSpace(rawURL), root, creds)
}

func cloneURL(ctx context.Context, rawURL, root string, creds *Credentials) (string, error) {
	name, err := RepoName(rawURL)
	if err != nil {
		return "", err
	}
	dest := filepath.Join(root, name)
	if _, err := os.Lstat(dest); err == nil {
		return "", fmt.Errorf("%w: %s already exists", ErrInvalidArg, dest)
	}
	args := []string{"clone", "--", rawURL, dest}
	cmd := command(ctx, "git", creds, args...)
	var errb bytes.Buffer
	cmd.Stderr = &errb
	if err := cmd.Run(); err != nil {
		_ = os.RemoveAll(dest) // we verified it did not exist, so anything there is a partial clone
		return "", &CommandError{Args: []string{"clone", rawURL}, Stderr: strings.TrimSpace(errb.String()), Err: err}
	}
	return dest, nil
}
