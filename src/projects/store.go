// Package projects manages the registry of projects DevPal knows about.
package projects

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

var (
	ErrNotFound = errors.New("project not found")
	ErrInvalid  = errors.New("invalid project")
)

type Project struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Path string `json:"path"`
	// GitProfile is the ID of the git profile used for network operations.
	// Empty means none is assigned yet. The ID may name a profile that has
	// since been deleted; callers treat that as unassigned.
	GitProfile string `json:"gitProfile"`
}

type Store interface {
	List() ([]Project, error)
	Get(id string) (Project, error)
	Add(name, path string) (Project, error)
	Remove(id string) error
	// SetGitProfile assigns a git profile to each project; "" clears it.
	SetGitProfile(profileID string, projectIDs ...string) error
}

type SQLiteStore struct{ db *sql.DB }

func NewSQLiteStore(db *sql.DB) (*SQLiteStore, error) {
	_, err := db.Exec(`CREATE TABLE IF NOT EXISTS projects (
		id TEXT PRIMARY KEY,
		name TEXT NOT NULL,
		path TEXT NOT NULL UNIQUE
	)`)
	if err != nil {
		return nil, err
	}
	if err := addColumnIfMissing(db, "projects", "git_profile", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return nil, err
	}
	return &SQLiteStore{db: db}, nil
}

func (s *SQLiteStore) List() ([]Project, error) {
	rows, err := s.db.Query(`SELECT id, name, path, git_profile FROM projects ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Project{}
	for rows.Next() {
		var p Project
		if err := rows.Scan(&p.ID, &p.Name, &p.Path, &p.GitProfile); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *SQLiteStore) Get(id string) (Project, error) {
	var p Project
	err := s.db.QueryRow(`SELECT id, name, path, git_profile FROM projects WHERE id = ?`, id).Scan(&p.ID, &p.Name, &p.Path, &p.GitProfile)
	if errors.Is(err, sql.ErrNoRows) {
		return p, ErrNotFound
	}
	return p, err
}

// Add registers an existing directory. The path must be absolute and exist.
func (s *SQLiteStore) Add(name, path string) (Project, error) {
	path = filepath.Clean(path)
	if !filepath.IsAbs(path) {
		return Project{}, fmt.Errorf("%w: path must be absolute", ErrInvalid)
	}
	if fi, err := os.Stat(path); err != nil || !fi.IsDir() {
		return Project{}, fmt.Errorf("%w: path is not an existing directory", ErrInvalid)
	}
	if strings.TrimSpace(name) == "" {
		name = filepath.Base(path)
	}
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return Project{}, err
	}
	p := Project{ID: hex.EncodeToString(b), Name: name, Path: path}
	if _, err := s.db.Exec(`INSERT INTO projects (id, name, path) VALUES (?, ?, ?)`, p.ID, p.Name, p.Path); err != nil {
		return Project{}, err
	}
	return p, nil
}

func (s *SQLiteStore) Remove(id string) error {
	res, err := s.db.Exec(`DELETE FROM projects WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *SQLiteStore) SetGitProfile(profileID string, projectIDs ...string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, id := range projectIDs {
		res, err := tx.Exec(`UPDATE projects SET git_profile = ? WHERE id = ?`, profileID, id)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrNotFound
		}
	}
	return tx.Commit()
}

// addColumnIfMissing upgrades a table created before the column existed.
func addColumnIfMissing(db *sql.DB, table, column, def string) error {
	rows, err := db.Query(`PRAGMA table_info(` + table + `)`)
	if err != nil {
		return err
	}
	found := false
	for rows.Next() {
		var cid, notnull, pk int
		var name, typ string
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &typ, &notnull, &dflt, &pk); err != nil {
			rows.Close()
			return err
		}
		if name == column {
			found = true
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil || found {
		return err
	}
	_, err = db.Exec(`ALTER TABLE ` + table + ` ADD COLUMN ` + column + ` ` + def)
	return err
}
