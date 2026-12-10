package monitor

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/craiga/devpal/src/gitctl"
	"github.com/craiga/devpal/src/projects"
)

type fakeLister struct{ list []projects.Project }

func (f *fakeLister) List() ([]projects.Project, error) { return f.list, nil }

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func commit(t *testing.T, dir, file, msg string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, file), []byte(msg), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-m", msg)
}

func setup(t *testing.T) (string, *fakeLister, *Monitor, *[]Event) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	for k, v := range map[string]string{
		"GIT_CONFIG_GLOBAL": "/dev/null", "GIT_CONFIG_SYSTEM": "/dev/null",
		"GIT_AUTHOR_NAME": "t", "GIT_AUTHOR_EMAIL": "t@example.com",
		"GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@example.com",
	} {
		t.Setenv(k, v)
	}
	dir := t.TempDir()
	git(t, dir, "init", "-b", "main")
	commit(t, dir, "a", "first")
	l := &fakeLister{list: []projects.Project{{ID: "p1", Name: "proj", Path: dir}}}
	m := New(l, nil, 0)
	var events []Event
	m.OnCommit(func(_ context.Context, e Event) { events = append(events, e) })
	return dir, l, m, &events
}

func TestBaselineProducesNoEventsAndNoChangeNoEvents(t *testing.T) {
	_, _, m, events := setup(t)
	ctx := context.Background()
	m.PollOnce(ctx)
	m.PollOnce(ctx)
	if len(*events) != 0 {
		t.Fatalf("got %d events, want 0", len(*events))
	}
}

func TestDetectsExternalCommits(t *testing.T) {
	dir, _, m, events := setup(t)
	ctx := context.Background()
	m.PollOnce(ctx)

	// Commits made outside DevPal, two in one interval.
	commit(t, dir, "b", "second")
	commit(t, dir, "c", "third")
	m.PollOnce(ctx)

	if len(*events) != 1 {
		t.Fatalf("got %d events, want 1", len(*events))
	}
	e := (*events)[0]
	head, _ := gitctl.New(dir).Head(ctx)
	if e.Branch != "main" || e.NewSHA != head || e.Project.ID != "p1" {
		t.Errorf("unexpected event %+v", e)
	}
	if len(e.Commits) != 2 || e.Commits[0].Subject != "third" || e.Commits[1].Subject != "second" {
		t.Errorf("commits = %+v", e.Commits)
	}

	m.PollOnce(ctx)
	if len(*events) != 1 {
		t.Error("event repeated without a new commit")
	}
}

func TestDetectsCommitOnOtherBranchAndIgnoresNewBranchAndSwitch(t *testing.T) {
	dir, _, m, events := setup(t)
	ctx := context.Background()
	m.PollOnce(ctx)

	git(t, dir, "checkout", "-b", "feature") // new branch, no commits
	m.PollOnce(ctx)
	if len(*events) != 0 {
		t.Fatalf("branch creation/switch fired %d events", len(*events))
	}
	commit(t, dir, "f", "feat")
	m.PollOnce(ctx)
	if len(*events) != 1 || (*events)[0].Branch != "feature" {
		t.Fatalf("events = %+v", *events)
	}
}

func TestRewrittenHistoryReportsNewTip(t *testing.T) {
	dir, _, m, events := setup(t)
	ctx := context.Background()
	commit(t, dir, "b", "second")
	m.PollOnce(ctx)
	git(t, dir, "reset", "--hard", "HEAD~1")
	commit(t, dir, "x", "replacement")
	m.PollOnce(ctx)
	if len(*events) != 1 || len((*events)[0].Commits) != 1 || (*events)[0].Commits[0].Subject != "replacement" {
		t.Fatalf("events = %+v", *events)
	}
}

func TestHandlerPanicDoesNotStopOthers(t *testing.T) {
	dir, _, m, events := setup(t)
	ctx := context.Background()
	m.handlers = append([]Handler{func(context.Context, Event) { panic("boom") }}, m.handlers...)
	m.PollOnce(ctx)
	commit(t, dir, "b", "second")
	m.PollOnce(ctx)
	if len(*events) != 1 {
		t.Fatalf("second handler not run after panic: %d", len(*events))
	}
}

func TestNonGitProjectIsSkippedAndRemovedProjectForgotten(t *testing.T) {
	dir, l, m, events := setup(t)
	ctx := context.Background()
	l.list = append(l.list, projects.Project{ID: "p2", Name: "plain", Path: t.TempDir()})
	m.PollOnce(ctx) // must not panic or emit
	if len(*events) != 0 {
		t.Fatal("unexpected events")
	}
	l.list = l.list[:0]
	m.PollOnce(ctx)
	if len(m.state) != 0 {
		t.Error("state kept for removed projects")
	}
	// Re-adding re-baselines: a commit made while it was unregistered is not reported.
	commit(t, dir, "b", "while away")
	l.list = []projects.Project{{ID: "p1", Name: "proj", Path: dir}}
	m.PollOnce(ctx)
	if len(*events) != 0 {
		t.Error("re-added project should re-baseline")
	}
}

func TestRunStopsOnCancel(t *testing.T) {
	_, _, m, _ := setup(t)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { m.Run(ctx); close(done) }()
	cancel()
	<-done
}
