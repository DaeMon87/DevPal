// Package monitor watches registered projects for new commits and runs
// handlers when they appear. It polls branch tips, so it sees commits made
// by DevPal, by another tool, or by a pull or merge.
package monitor

import (
	"context"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/craiga/devpal/src/gitctl"
	"github.com/craiga/devpal/src/projects"
)

// Commit is one new commit.
type Commit = gitctl.LogEntry

// Event describes a branch tip that moved.
type Event struct {
	Project projects.Project `json:"project"`
	Branch  string           `json:"branch"`
	OldSHA  string           `json:"oldSha"`
	NewSHA  string           `json:"newSha"`
	// Commits lists new commits, newest first. When history was rewritten
	// (OldSHA is not an ancestor) it holds only the new tip.
	Commits []Commit `json:"commits"`
}

// Handler is an action triggered by a commit event.
type Handler func(ctx context.Context, e Event)

// Lister is the part of projects.Store the monitor needs.
type Lister interface {
	List() ([]projects.Project, error)
}

type Monitor struct {
	lister   Lister
	logger   *slog.Logger
	interval time.Duration

	mu       sync.Mutex
	handlers []Handler
	state    map[string]map[string]string // project ID -> branch -> sha
}

func New(l Lister, logger *slog.Logger, interval time.Duration) *Monitor {
	if interval <= 0 {
		interval = 5 * time.Second
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &Monitor{lister: l, logger: logger, interval: interval, state: map[string]map[string]string{}}
}

// OnCommit registers a handler. Handlers run in registration order, one
// event at a time; a panicking handler is logged and does not stop others.
func (m *Monitor) OnCommit(h Handler) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.handlers = append(m.handlers, h)
}

// Run polls until ctx is cancelled. The first poll only records a baseline.
func (m *Monitor) Run(ctx context.Context) {
	m.PollOnce(ctx)
	t := time.NewTicker(m.interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			m.PollOnce(ctx)
		}
	}
}

// PollOnce checks every project once and dispatches events for branches
// whose tip changed since the previous poll. Newly seen projects and
// branches establish a baseline and produce no event.
func (m *Monitor) PollOnce(ctx context.Context) {
	list, err := m.lister.List()
	if err != nil {
		m.logger.Error("monitor: list projects", "err", err)
		return
	}
	seen := map[string]bool{}
	for _, p := range list {
		if ctx.Err() != nil {
			return
		}
		seen[p.ID] = true
		for _, e := range m.pollProject(ctx, p) {
			m.dispatch(ctx, e)
		}
	}
	m.mu.Lock()
	for id := range m.state {
		if !seen[id] {
			delete(m.state, id)
		}
	}
	m.mu.Unlock()
}

func (m *Monitor) pollProject(ctx context.Context, p projects.Project) []Event {
	repo := gitctl.New(p.Path)
	tips, err := repo.Branches(ctx)
	if err != nil {
		m.logger.Debug("monitor: skipping project", "project", p.Name, "err", err)
		return nil
	}
	m.mu.Lock()
	prev, known := m.state[p.ID]
	m.state[p.ID] = tips
	m.mu.Unlock()
	if !known {
		return nil
	}
	var events []Event
	for branch, sha := range tips {
		old, ok := prev[branch]
		if !ok || old == sha {
			continue
		}
		events = append(events, Event{
			Project: p, Branch: branch, OldSHA: old, NewSHA: sha,
			Commits: newCommits(ctx, repo, old, sha),
		})
	}
	return events
}

func newCommits(ctx context.Context, repo *gitctl.Repo, old, sha string) []Commit {
	out, err := repo.Log(ctx, old+".."+sha)
	if err != nil || len(out) == 0 {
		out, err = repo.Log(ctx, "-1", sha)
		if err != nil {
			return []Commit{{SHA: sha}}
		}
	}
	return out
}

func (m *Monitor) dispatch(ctx context.Context, e Event) {
	m.mu.Lock()
	hs := append([]Handler(nil), m.handlers...)
	m.mu.Unlock()
	for _, h := range hs {
		func() {
			defer func() {
				if r := recover(); r != nil {
					m.logger.Error("monitor: handler panic", "project", e.Project.Name, "panic", r)
				}
			}()
			h(ctx, e)
		}()
	}
	m.logger.Info("monitor: new commits", "project", e.Project.Name, "branch", e.Branch,
		"count", len(e.Commits), "head", strings.TrimSpace(e.NewSHA))
}
