package projects

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"time"

	"github.com/craiga/devpal/src/gitctl"
)

// CloneTimeout bounds a single clone.
const CloneTimeout = 10 * time.Minute

// Clone clones url into a new directory under root, authenticating with
// creds, and registers it as a project assigned to profileID. root must be one
// of allowedRoots, so callers cannot make DevPal write anywhere else.
func Clone(ctx context.Context, store Store, allowedRoots []string, url, root, profileID string, creds *gitctl.Credentials) (Project, error) {
	root = filepath.Clean(root)
	if !slices.ContainsFunc(allowedRoots, func(r string) bool { return filepath.Clean(r) == root }) {
		return Project{}, fmt.Errorf("%w: %q is not one of the configured source directories", ErrInvalid, root)
	}
	ctx, cancel := context.WithTimeout(ctx, CloneTimeout)
	defer cancel()
	dest, err := gitctl.Clone(ctx, url, root, creds)
	if err != nil {
		if errors.Is(err, gitctl.ErrInvalidArg) {
			return Project{}, fmt.Errorf("%w: %v", ErrInvalid, err)
		}
		return Project{}, err
	}
	p, err := store.Add(filepath.Base(dest), dest)
	if err != nil {
		return Project{}, err
	}
	if err := store.SetGitProfile(profileID, p.ID); err != nil {
		return Project{}, err
	}
	p.GitProfile = profileID
	return p, nil
}
