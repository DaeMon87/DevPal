package planning

import (
	"database/sql"
	"errors"
	"strings"
	"testing"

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

func TestOldNotesTableIsDroppedAndTasksSurvive(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	if _, err := db.Exec(`CREATE TABLE project_notes (project_id TEXT PRIMARY KEY, content TEXT, updated_at TEXT);
		INSERT INTO project_notes VALUES ('p', 'old', 'x')`); err != nil {
		t.Fatal(err)
	}
	s, err := NewSQLiteStore(db)
	if err != nil {
		t.Fatal(err)
	}
	s.AddTask("p", "keep me", "")
	if _, err := NewSQLiteStore(db); err != nil { // a second start must also work
		t.Fatal(err)
	}
	var n int
	db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE name = 'project_notes'`).Scan(&n)
	if n != 0 {
		t.Fatal("project_notes table still exists")
	}
	if tasks, _, _ := s.Tasks("p", 0); len(tasks) != 1 {
		t.Fatalf("tasks lost: %v", tasks)
	}
}

func TestTasksNewestFirstWithLimitAndTotal(t *testing.T) {
	s := newStore(t)
	for _, title := range []string{"a", "b", "c", "d"} {
		if _, err := s.AddTask("p", title, ""); err != nil {
			t.Fatal(err)
		}
	}
	s.AddTask("other", "x", "")
	got, total, err := s.Tasks("p", 3)
	if err != nil {
		t.Fatal(err)
	}
	if total != 4 || len(got) != 3 || got[0].Title != "d" || got[2].Title != "b" {
		t.Fatalf("got %+v total %d", got, total)
	}
	all, _, _ := s.Tasks("p", 0)
	if len(all) != 4 {
		t.Fatalf("limit 0 should return all, got %d", len(all))
	}
	none, total, err := s.Tasks("empty", 3)
	if err != nil || none == nil || len(none) != 0 || total != 0 {
		t.Fatalf("want empty non-nil list, got %v %d %v", none, total, err)
	}
}

func TestAddTaskDefaultsToOpenAndValidates(t *testing.T) {
	s := newStore(t)
	task, err := s.AddTask("p", "  Write docs ", "details")
	if err != nil || task.Status != StatusOpen || task.Title != "Write docs" || task.Description != "details" {
		t.Fatalf("got %+v, %v", task, err)
	}
	if _, err := s.AddTask("p", "   ", ""); !errors.Is(err, ErrInvalid) {
		t.Fatalf("blank title: want ErrInvalid, got %v", err)
	}
	if _, err := s.AddTask("p", strings.Repeat("x", maxTitle+1), ""); !errors.Is(err, ErrInvalid) {
		t.Fatalf("long title: want ErrInvalid, got %v", err)
	}
}

func TestUpdateTask(t *testing.T) {
	s := newStore(t)
	task, _ := s.AddTask("p", "t", "d")
	status := StatusInProgress
	got, err := s.UpdateTask("p", task.ID, TaskUpdate{Status: &status})
	if err != nil || got.Status != StatusInProgress || got.Title != "t" || got.Description != "d" {
		t.Fatalf("got %+v, %v", got, err)
	}
	bad := "done"
	if _, err := s.UpdateTask("p", task.ID, TaskUpdate{Status: &bad}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("bad status: want ErrInvalid, got %v", err)
	}
	empty := ""
	if _, err := s.UpdateTask("p", task.ID, TaskUpdate{Title: &empty}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("empty title: want ErrInvalid, got %v", err)
	}
	if _, err := s.UpdateTask("other", task.ID, TaskUpdate{Status: &status}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("wrong project: want ErrNotFound, got %v", err)
	}
}

func TestDeleteTaskIsScopedToProject(t *testing.T) {
	s := newStore(t)
	task, _ := s.AddTask("p", "t", "")
	if err := s.DeleteTask("other", task.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("wrong project: want ErrNotFound, got %v", err)
	}
	if err := s.DeleteTask("p", task.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteTask("p", task.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second delete: want ErrNotFound, got %v", err)
	}
}
