package projects

import (
	"database/sql"
	"errors"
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

func TestAddListGetRemove(t *testing.T) {
	s := newStore(t)
	p, err := s.Add("", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if p.Name == "" {
		t.Error("expected default name from path")
	}
	if got, _ := s.List(); len(got) != 1 {
		t.Errorf("list len = %d, want 1", len(got))
	}
	if _, err := s.Get(p.ID); err != nil {
		t.Error(err)
	}
	if err := s.Remove(p.ID); err != nil {
		t.Error(err)
	}
	if _, err := s.Get(p.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("want ErrNotFound, got %v", err)
	}
}

func TestAddRejectsBadPaths(t *testing.T) {
	s := newStore(t)
	for _, path := range []string{"relative/dir", "/definitely/not/here"} {
		if _, err := s.Add("x", path); !errors.Is(err, ErrInvalid) {
			t.Errorf("%q: want ErrInvalid, got %v", path, err)
		}
	}
}

func TestOpeningAnOldDatabaseAddsTheProfileColumn(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	defer db.Close()
	db.Exec(`CREATE TABLE projects (id TEXT PRIMARY KEY, name TEXT NOT NULL, path TEXT NOT NULL UNIQUE)`)
	db.Exec(`INSERT INTO projects VALUES ('1','old','/old')`)
	s, err := NewSQLiteStore(db)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := NewSQLiteStore(db); err != nil { // running twice must be harmless
		t.Fatal(err)
	}
	p, err := s.Get("1")
	if err != nil || p.Name != "old" || p.GitProfile != "" {
		t.Errorf("p=%+v err=%v", p, err)
	}
}
