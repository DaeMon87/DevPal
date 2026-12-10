// Package planning holds a project's notes (a Markdown file in the project) and its task items (SQLite).
package planning

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Task statuses.
const (
	StatusOpen       = "open"
	StatusInProgress = "in_progress"
	StatusCompleted  = "completed"
	StatusClosed     = "closed"
)

const (
	maxTitle       = 200
	maxDescription = 5000
)

var (
	ErrInvalid  = errors.New("invalid planning data")
	ErrNotFound = errors.New("task not found")
)

func validStatus(s string) bool {
	switch s {
	case StatusOpen, StatusInProgress, StatusCompleted, StatusClosed:
		return true
	}
	return false
}

// Task is one item on a project's task list.
type Task struct {
	ID          int64     `json:"id"`
	ProjectID   string    `json:"projectId"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

// TaskUpdate holds the fields to change. Nil fields are left as they are.
type TaskUpdate struct {
	Title       *string `json:"title"`
	Description *string `json:"description"`
	Status      *string `json:"status"`
}

type Store interface {
	// Tasks returns the newest tasks first, at most limit of them (limit <= 0
	// means all), plus the project's total task count.
	Tasks(projectID string, limit int) ([]Task, int, error)
	AddTask(projectID, title, description string) (Task, error)
	UpdateTask(projectID string, id int64, u TaskUpdate) (Task, error)
	DeleteTask(projectID string, id int64) error
}

type SQLiteStore struct{ db *sql.DB }

func NewSQLiteStore(db *sql.DB) (*SQLiteStore, error) {
	// Notes were briefly stored in the database. They are files in the project now, and the old
	// table's contents were deliberately discarded. Safe to delete this statement once no database has the table.
	if _, err := db.Exec(`DROP TABLE IF EXISTS project_notes`); err != nil {
		return nil, err
	}
	_, err := db.Exec(`CREATE TABLE IF NOT EXISTS project_tasks (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		project_id TEXT NOT NULL,
		title TEXT NOT NULL,
		description TEXT NOT NULL DEFAULT '',
		status TEXT NOT NULL CHECK (status IN ('open','in_progress','completed','closed')),
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL
	);
	CREATE INDEX IF NOT EXISTS idx_project_tasks_project ON project_tasks (project_id, id)`)
	if err != nil {
		return nil, err
	}
	return &SQLiteStore{db: db}, nil
}

func now() string { return time.Now().UTC().Format(time.RFC3339) }

const taskColumns = `id, project_id, title, description, status, created_at, updated_at`

type scanner interface{ Scan(dest ...any) error }

func scanTask(r scanner) (Task, error) {
	var t Task
	var created, updated string
	if err := r.Scan(&t.ID, &t.ProjectID, &t.Title, &t.Description, &t.Status, &created, &updated); err != nil {
		return Task{}, err
	}
	var err error
	if t.CreatedAt, err = time.Parse(time.RFC3339, created); err != nil {
		return Task{}, err
	}
	t.UpdatedAt, err = time.Parse(time.RFC3339, updated)
	return t, err
}

func (s *SQLiteStore) Tasks(projectID string, limit int) ([]Task, int, error) {
	var total int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM project_tasks WHERE project_id = ?`, projectID).Scan(&total); err != nil {
		return nil, 0, err
	}
	q := `SELECT ` + taskColumns + ` FROM project_tasks WHERE project_id = ? ORDER BY id DESC`
	args := []any{projectID}
	if limit > 0 {
		q += ` LIMIT ?`
		args = append(args, limit)
	}
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	tasks := []Task{}
	for rows.Next() {
		t, err := scanTask(rows)
		if err != nil {
			return nil, 0, err
		}
		tasks = append(tasks, t)
	}
	return tasks, total, rows.Err()
}

func checkText(title, description string) error {
	switch {
	case title == "":
		return fmt.Errorf("%w: a task title is required", ErrInvalid)
	case len(title) > maxTitle:
		return fmt.Errorf("%w: title is longer than %d bytes", ErrInvalid, maxTitle)
	case len(description) > maxDescription:
		return fmt.Errorf("%w: description is longer than %d bytes", ErrInvalid, maxDescription)
	}
	return nil
}

func (s *SQLiteStore) AddTask(projectID, title, description string) (Task, error) {
	title = strings.TrimSpace(title)
	if err := checkText(title, description); err != nil {
		return Task{}, err
	}
	ts := now()
	res, err := s.db.Exec(`INSERT INTO project_tasks (project_id, title, description, status, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)`, projectID, title, description, StatusOpen, ts, ts)
	if err != nil {
		return Task{}, err
	}
	id, _ := res.LastInsertId()
	return s.task(projectID, id)
}

func (s *SQLiteStore) task(projectID string, id int64) (Task, error) {
	t, err := scanTask(s.db.QueryRow(`SELECT `+taskColumns+` FROM project_tasks WHERE id = ? AND project_id = ?`, id, projectID))
	if errors.Is(err, sql.ErrNoRows) {
		return Task{}, ErrNotFound
	}
	return t, err
}

func (s *SQLiteStore) UpdateTask(projectID string, id int64, u TaskUpdate) (Task, error) {
	t, err := s.task(projectID, id)
	if err != nil {
		return Task{}, err
	}
	if u.Title != nil {
		t.Title = strings.TrimSpace(*u.Title)
	}
	if u.Description != nil {
		t.Description = *u.Description
	}
	if u.Status != nil {
		if !validStatus(*u.Status) {
			return Task{}, fmt.Errorf("%w: status %q", ErrInvalid, *u.Status)
		}
		t.Status = *u.Status
	}
	if err := checkText(t.Title, t.Description); err != nil {
		return Task{}, err
	}
	if _, err := s.db.Exec(`UPDATE project_tasks SET title = ?, description = ?, status = ?, updated_at = ? WHERE id = ? AND project_id = ?`,
		t.Title, t.Description, t.Status, now(), id, projectID); err != nil {
		return Task{}, err
	}
	return s.task(projectID, id)
}

func (s *SQLiteStore) DeleteTask(projectID string, id int64) error {
	res, err := s.db.Exec(`DELETE FROM project_tasks WHERE id = ? AND project_id = ?`, id, projectID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}
