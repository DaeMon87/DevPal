// Package settings reads and saves the config file and applies saved
// changes to the running application where that is possible.
package settings

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/craiga/devpal/src/config"
	"github.com/craiga/devpal/src/gitctl"
	"github.com/craiga/devpal/src/projects"
)

// Manager owns the running configuration.
type Manager struct {
	dir      string
	level    *slog.LevelVar
	store    projects.Store
	logger   *slog.Logger
	scanFunc func(projects.Store, []string, int) (projects.ScanResult, error)

	mu      sync.Mutex
	current config.Config // what the running process is using
}

func New(dir string, current config.Config, level *slog.LevelVar, store projects.Store, logger *slog.Logger) *Manager {
	return &Manager{dir: dir, current: current, level: level, store: store, logger: logger, scanFunc: projects.ScanWorkDirs}
}

// View is what the settings screen loads.
type View struct {
	Values     map[string]any `json:"values"`
	Overridden []string       `json:"overridden"` // settings an env var currently overrides
	// Secrets maps each encrypted setting (e.g. "Git.token") to whether a
	// value is stored. The values themselves are never sent.
	Secrets map[string]bool `json:"secrets"`
	// Warning describes a problem with stored secrets, if any.
	Warning string `json:"warning,omitempty"`
}

// Outcome reports what a save did.
type Outcome struct {
	View
	Applied         []string             `json:"applied"`         // took effect immediately
	RestartRequired []string             `json:"restartRequired"` // saved, effective after restart
	Scan            *projects.ScanResult `json:"scan,omitempty"`  // set when WorkDirs changed
}

func (m *Manager) Get() (View, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.view()
}

// view builds the View; the caller must hold m.mu.
func (m *Manager) view() (View, error) {
	vals, err := config.Values(m.dir)
	if err != nil {
		return View{}, err
	}
	st, err := config.SecretStatus(m.dir)
	if err != nil {
		return View{}, err
	}
	return View{Values: vals, Overridden: config.Overridden(), Secrets: st, Warning: m.current.SecretError}, nil
}

// Update writes the settings to the config file, then applies the changes
// that can take effect without a restart.
func (m *Manager) Update(updates map[string]any) (Outcome, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if err := config.Save(m.dir, updates); err != nil {
		return Outcome{}, err
	}
	next, err := config.Load(m.dir) // file plus env overrides = effective values
	if err != nil {
		return Outcome{}, err
	}
	out := Outcome{Applied: []string{}, RestartRequired: []string{}}
	old := m.current

	if next.LogLevel != old.LogLevel {
		var lvl slog.Level
		if err := lvl.UnmarshalText([]byte(next.LogLevel)); err == nil {
			m.level.Set(lvl)
			out.Applied = append(out.Applied, "LogLevel")
		}
	}
	if !slices.Equal(next.WorkDirs, old.WorkDirs) {
		res, err := m.scanFunc(m.store, next.WorkDirs, 0)
		if err != nil {
			m.logger.Error("settings: scan work dirs", "err", err)
		} else {
			out.Scan = &res
			out.Applied = append(out.Applied, "WorkDirs")
		}
	}
	if !slices.Equal(next.Git.Profiles, old.Git.Profiles) {
		out.Applied = append(out.Applied, "Git") // looked up per action, so no restart needed
	}
	if next.Port != old.Port {
		out.RestartRequired = append(out.RestartRequired, "Port")
	}
	if next.SQLitePath != old.SQLitePath {
		out.RestartRequired = append(out.RestartRequired, "SQLitePath")
	}
	// Record applied values only; restart-only values keep reflecting the
	// running process so they stay flagged until it restarts.
	m.current.LogLevel = next.LogLevel
	m.current.WorkDirs = next.WorkDirs
	m.current.Git = next.Git
	m.current.SecretError = next.SecretError

	if out.View, err = m.view(); err != nil {
		return Outcome{}, err
	}
	m.logger.Info("settings saved", "applied", out.Applied, "restartRequired", out.RestartRequired)
	return out, nil
}

// ValidateDir checks that path is an absolute path to an existing directory
// and returns it cleaned (no trailing slash, no "..").
func ValidateDir(path string) (string, error) {
	path = filepath.Clean(strings.TrimSpace(path))
	switch {
	case path == ".":
		return "", fmt.Errorf("%w: enter a directory path", config.ErrInvalid)
	case !filepath.IsAbs(path):
		return "", fmt.Errorf("%w: %q is not an absolute path", config.ErrInvalid, path)
	}
	fi, err := os.Stat(path)
	if err != nil {
		return "", fmt.Errorf("%w: %q does not exist or cannot be read", config.ErrInvalid, path)
	}
	if !fi.IsDir() {
		return "", fmt.Errorf("%w: %q is not a directory", config.ErrInvalid, path)
	}
	return path, nil
}

// Rescan scans the given directories (one or many). Directories that fail validation
// are reported in the result's Errors and do not stop the others.
func (m *Manager) Rescan(paths []string) (projects.ScanResult, error) {
	valid := []string{}
	var bad []string
	for _, p := range paths {
		c, err := ValidateDir(p)
		if err != nil {
			bad = append(bad, strings.TrimPrefix(err.Error(), config.ErrInvalid.Error()+": "))
			continue
		}
		valid = append(valid, c)
	}
	res, err := m.scanFunc(m.store, valid, 0)
	res.Errors = append(res.Errors, bad...)
	return res, err
}

// WorkDirs returns the source directories the running app is using.
func (m *Manager) WorkDirs() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.current.WorkDirs)
}

// ProfileInfo is a git profile without its token, safe to send to the browser.
type ProfileInfo struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Host     string `json:"host"`
	Username string `json:"username"`
}

// Profiles lists the git profiles the running app is using.
func (m *Manager) Profiles() []ProfileInfo {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]ProfileInfo, 0, len(m.current.Git.Profiles))
	for _, p := range m.current.Git.Profiles {
		out = append(out, ProfileInfo{ID: p.ID, Name: p.Name, Host: p.Host, Username: p.Username})
	}
	return out
}

// Credentials returns the credentials of a git profile. ok is false when the
// profile does not exist. A profile whose token is missing still returns ok,
// so git runs unauthenticated and reports its own error.
func (m *Manager) Credentials(profileID string) (*gitctl.Credentials, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.current.Git.Profile(profileID)
	if !ok {
		return nil, false
	}
	return &gitctl.Credentials{Host: p.Host, Username: p.Username, Token: p.Token, AuthorName: p.AuthorName, AuthorEmail: p.AuthorEmail}, true
}
