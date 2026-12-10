package pipelines

import (
	"database/sql"
	"errors"
	"testing"
	"time"

	_ "modernc.org/sqlite"
)

func newStore(t *testing.T) *SQLiteStore {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	s, err := NewSQLiteStore(db)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func run(project, status string, finished time.Time) Run {
	return Run{ProjectID: project, Status: status, StartedAt: finished.Add(-time.Minute), FinishedAt: finished}
}

func TestLastRunsReturnsLatestPerProject(t *testing.T) {
	s := newStore(t)
	now := time.Now().UTC().Truncate(time.Second)
	for _, r := range []Run{
		run("a", StatusError, now.Add(-3*time.Hour)),
		run("a", StatusSuccess, now.Add(-time.Hour)),
		run("b", StatusWarning, now.Add(-2*time.Hour)),
	} {
		if _, err := s.Record(r); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.LastRuns()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got["a"].Status != StatusSuccess || got["b"].Status != StatusWarning {
		t.Fatalf("got %+v", got)
	}
	if !got["a"].FinishedAt.Equal(now.Add(-time.Hour)) {
		t.Errorf("finishedAt = %v", got["a"].FinishedAt)
	}
	if _, ok := got["never"]; ok {
		t.Error("project without runs must be absent")
	}
}

func TestRecordRejectsInvalid(t *testing.T) {
	s := newStore(t)
	now := time.Now()
	for _, r := range []Run{
		run("a", "passed", now), run("", StatusSuccess, now),
		{ProjectID: "a", Status: StatusSuccess, StartedAt: now, FinishedAt: now.Add(-time.Hour)},
	} {
		if _, err := s.Record(r); !errors.Is(err, ErrInvalid) {
			t.Errorf("%+v: want ErrInvalid, got %v", r, err)
		}
	}
}
