// Package pipelines stores the results of pipeline runs per project.
// It holds history only; the executor that produces runs is separate.
package pipelines

import (
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// Run statuses.
const (
	StatusSuccess = "success"
	StatusError   = "error"
	StatusWarning = "warning"
)

var ErrInvalid = errors.New("invalid pipeline run")

// Run is one finished pipeline execution.
type Run struct {
	ID         int64     `json:"id"`
	ProjectID  string    `json:"projectId"`
	Status     string    `json:"status"`
	StartedAt  time.Time `json:"startedAt"`
	FinishedAt time.Time `json:"finishedAt"`
}

type Store interface {
	Record(r Run) (Run, error)
	// LastRuns returns each project's most recently recorded run, keyed by
	// project ID. Projects that never ran are absent.
	LastRuns() (map[string]Run, error)
}

type SQLiteStore struct{ db *sql.DB }

func NewSQLiteStore(db *sql.DB) (*SQLiteStore, error) {
	_, err := db.Exec(`CREATE TABLE IF NOT EXISTS pipeline_runs (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		project_id TEXT NOT NULL,
		status TEXT NOT NULL CHECK (status IN ('success','error','warning')),
		started_at TEXT NOT NULL,
		finished_at TEXT NOT NULL
	);
	CREATE INDEX IF NOT EXISTS idx_pipeline_runs_project ON pipeline_runs (project_id, id)`)
	if err != nil {
		return nil, err
	}
	return &SQLiteStore{db: db}, nil
}

func (s *SQLiteStore) Record(r Run) (Run, error) {
	switch r.Status {
	case StatusSuccess, StatusError, StatusWarning:
	default:
		return Run{}, fmt.Errorf("%w: status %q", ErrInvalid, r.Status)
	}
	if r.ProjectID == "" {
		return Run{}, fmt.Errorf("%w: project ID required", ErrInvalid)
	}
	if r.FinishedAt.Before(r.StartedAt) {
		return Run{}, fmt.Errorf("%w: finished before it started", ErrInvalid)
	}
	res, err := s.db.Exec(`INSERT INTO pipeline_runs (project_id, status, started_at, finished_at) VALUES (?, ?, ?, ?)`,
		r.ProjectID, r.Status, r.StartedAt.UTC().Format(time.RFC3339), r.FinishedAt.UTC().Format(time.RFC3339))
	if err != nil {
		return Run{}, err
	}
	r.ID, _ = res.LastInsertId()
	return r, nil
}

func (s *SQLiteStore) LastRuns() (map[string]Run, error) {
	rows, err := s.db.Query(`SELECT id, project_id, status, started_at, finished_at FROM pipeline_runs
		WHERE id IN (SELECT MAX(id) FROM pipeline_runs GROUP BY project_id)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]Run{}
	for rows.Next() {
		var r Run
		var started, finished string
		if err := rows.Scan(&r.ID, &r.ProjectID, &r.Status, &started, &finished); err != nil {
			return nil, err
		}
		if r.StartedAt, err = time.Parse(time.RFC3339, started); err != nil {
			return nil, err
		}
		if r.FinishedAt, err = time.Parse(time.RFC3339, finished); err != nil {
			return nil, err
		}
		out[r.ProjectID] = r
	}
	return out, rows.Err()
}
