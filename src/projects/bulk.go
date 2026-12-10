package projects

import (
	"context"
	"errors"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/craiga/devpal/src/gitctl"
)

// Outcomes of a bulk action on one project.
const (
	StatusSwitched  = "switched"
	StatusAlready   = "already"    // switch: already on the branch
	StatusMissing   = "missing"    // switch: the project has no such branch
	StatusUpdated   = "updated"    // pull: new commits fetched
	StatusUpToDate  = "up-to-date" // pull: nothing to do
	StatusFailed    = "failed"
	StatusNoProfile = "no-profile" // pull: no git profile assigned
)

// BulkResult reports what happened to one project.
type BulkResult struct {
	ProjectID string `json:"projectId"`
	Name      string `json:"name"`
	Status    string `json:"status"`
	Message   string `json:"message,omitempty"`
}

// BranchEntry is one branch name merged across all projects.
type BranchEntry struct {
	Name     string `json:"name"`
	Projects int    `json:"projects"` // projects that have it, locally or on a remote
	Current  int    `json:"current"`  // projects currently on it
}

const bulkWorkers = 4

// Credentials looks up the git credentials of a profile. ok is false when the
// profile does not exist (never assigned, or since deleted).
type Credentials interface {
	Credentials(profileID string) (creds *gitctl.Credentials, ok bool)
}

// parallel calls fn(0..n-1) with a few workers at a time and waits for all.
func parallel(n int, fn func(i int)) {
	sem := make(chan struct{}, bulkWorkers)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			fn(i)
		}()
	}
	wg.Wait()
}

// forEach runs fn for every project and returns the results in project order,
// whatever order they finish in.
func forEach(list []Project, fn func(Project) BulkResult) []BulkResult {
	out := make([]BulkResult, len(list))
	parallel(len(list), func(i int) {
		r := fn(list[i])
		r.ProjectID, r.Name = list[i].ID, list[i].Name
		out[i] = r
	})
	return out
}

func gitMessage(err error) string {
	var ce *gitctl.CommandError
	if errors.As(err, &ce) && ce.Stderr != "" {
		return ce.Stderr
	}
	return err.Error()
}

// Branches merges the branch names of every project, most widely shared first.
// Projects that can't be read (not a repository) are skipped.
func Branches(ctx context.Context, store Store) (total int, entries []BranchEntry, err error) {
	list, err := store.List()
	if err != nil {
		return 0, nil, err
	}
	sets := make([]*gitctl.BranchSet, len(list))
	parallel(len(list), func(i int) {
		cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		if bs, err := gitctl.New(list[i].Path).BranchSet(cctx); err == nil {
			sets[i] = &bs
		}
	})
	merged := map[string]*BranchEntry{}
	for _, bs := range sets {
		if bs == nil {
			continue
		}
		total++
		names := slices.Concat(bs.Local, bs.Remote)
		slices.Sort(names)
		for _, n := range slices.Compact(names) {
			e := merged[n]
			if e == nil {
				e = &BranchEntry{Name: n}
				merged[n] = e
			}
			e.Projects++
			if n == bs.Current {
				e.Current++
			}
		}
	}
	entries = make([]BranchEntry, 0, len(merged))
	for _, e := range merged {
		entries = append(entries, *e)
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].Projects != entries[j].Projects {
			return entries[i].Projects > entries[j].Projects
		}
		return strings.ToLower(entries[i].Name) < strings.ToLower(entries[j].Name)
	})
	return total, entries, nil
}

// SwitchAll switches every project to branch. Projects without the branch are
// reported as missing and left alone. A branch that exists only on a remote is
// created as a tracking branch by git.
func SwitchAll(ctx context.Context, store Store, branch string) ([]BulkResult, error) {
	list, err := store.List()
	if err != nil {
		return nil, err
	}
	return forEach(list, func(p Project) BulkResult {
		cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		repo := gitctl.New(p.Path)
		bs, err := repo.BranchSet(cctx)
		if err != nil {
			return BulkResult{Status: StatusFailed, Message: gitMessage(err)}
		}
		switch {
		case bs.Current == branch:
			return BulkResult{Status: StatusAlready, Message: "Already on " + branch}
		case !bs.Has(branch):
			return BulkResult{Status: StatusMissing, Message: "No branch named " + branch}
		}
		if err := repo.SwitchBranch(cctx, branch, false); err != nil {
			return BulkResult{Status: StatusFailed, Message: gitMessage(err)}
		}
		return BulkResult{Status: StatusSwitched, Message: "Switched to " + branch}
	}), nil
}

// PullAll runs a fast-forward-only pull (with tags) in every project.
// Each project uses its own git profile; a project without one is reported,
// not pulled.
func PullAll(ctx context.Context, store Store, creds Credentials) ([]BulkResult, error) {
	list, err := store.List()
	if err != nil {
		return nil, err
	}
	return forEach(list, func(p Project) BulkResult {
		cctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
		defer cancel()
		c, ok := creds.Credentials(p.GitProfile)
		if !ok {
			return BulkResult{Status: StatusNoProfile, Message: "No git profile assigned"}
		}
		out, err := gitctl.New(p.Path).WithCredentials(c).Pull(cctx)
		switch {
		case err != nil:
			return BulkResult{Status: StatusFailed, Message: gitMessage(err)}
		case strings.Contains(out, "Already up to date"):
			return BulkResult{Status: StatusUpToDate, Message: "Already up to date"}
		}
		return BulkResult{Status: StatusUpdated, Message: out}
	}), nil
}
