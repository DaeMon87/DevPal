// Package config loads DevPal settings from a JSON file with env overrides.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

const fileName = "EnvironmentalConfig.json"

var hostRe = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9.-]*[A-Za-z0-9])?(:[0-9]{1,5})?$`)

// ErrInvalid is returned (wrapped) when settings fail validation.
var ErrInvalid = errors.New("invalid settings")

type Config struct {
	LogLevel   string `json:"LogLevel"`
	Port       string `json:"Port"`
	SQLitePath string `json:"SQLitePath"`
	// WorkDirs are scanned for git projects at startup.
	WorkDirs []string `json:"WorkDirs"`
	// Interface holds options for how the UI presents things.
	Interface InterfaceConfig `json:"Interface"`
	// Git holds the profiles used for git operations over HTTPS.
	Git GitConfig `json:"Git"`
	// SecretError is set when an encrypted value could not be decrypted.
	SecretError string `json:"-"`
}

type GitConfig struct {
	// Profiles are the git accounts a project can be assigned to.
	Profiles []GitProfile `json:"profiles"`
}

// GitProfile is one set of HTTPS credentials for one git host.
type GitProfile struct {
	ID       string `json:"id"` // stable; projects refer to it, so renaming is safe
	Name     string `json:"name"`
	Host     string `json:"host"`     // e.g. github.com
	Username string `json:"username"` // any non-empty name works for personal access tokens
	// AuthorName and AuthorEmail identify commits and merges made with this
	// profile. Optional; set both or neither.
	AuthorName  string `json:"authorName"`
	AuthorEmail string `json:"authorEmail"`
	// Token is the access token. In the file it lives encrypted under
	// "enc_token"; it is never written or served in plain text.
	Token string `json:"-"`
}

type InterfaceConfig struct {
	// GroupProjects groups the Projects page by source directory.
	GroupProjects bool `json:"groupProjects"`
}

func defaults() Config {
	return Config{LogLevel: "INFO", Port: "8080", SQLitePath: "./data/devpal.db", WorkDirs: []string{}, Git: GitConfig{Profiles: []GitProfile{}}}
}

func resolveDir(dir string) string {
	if d := os.Getenv("DEVPAL_CONFIG_DIR"); d != "" {
		return d
	}
	return dir
}

// Load reads EnvironmentalConfig.json from dir (env DEVPAL_CONFIG_DIR overrides
// the dir argument). A missing file is not an error. DEVPAL_PORT, DEVPAL_LOG_LEVEL
// and DEVPAL_SQLITE_PATH override file values. DEVPAL_WORK_DIRS replaces
// WorkDirs; it is a list separated by the OS path-list separator (":" on Linux).
func Load(dir string) (Config, error) {
	c := defaults()
	dir = resolveDir(dir)
	doc, err := readDoc(dir) // also converts the old single-token layout
	if err != nil {
		return c, err
	}
	b, err := json.Marshal(doc)
	if err != nil {
		return c, err
	}
	if err := json.Unmarshal(b, &c); err != nil {
		return c, err
	}
	c.decryptSecrets(dir)
	if v := os.Getenv("DEVPAL_PORT"); v != "" {
		c.Port = v
	}
	if v := os.Getenv("DEVPAL_LOG_LEVEL"); v != "" {
		c.LogLevel = v
	}
	if v := os.Getenv("DEVPAL_SQLITE_PATH"); v != "" {
		c.SQLitePath = v
	}
	if v := os.Getenv("DEVPAL_WORK_DIRS"); v != "" {
		c.WorkDirs = nil
		for _, d := range filepath.SplitList(v) {
			if d != "" {
				c.WorkDirs = append(c.WorkDirs, d)
			}
		}
	}
	return c, nil
}

// envOverrides maps top-level setting names to the env var that overrides them.
var envOverrides = map[string]string{
	"LogLevel":   "DEVPAL_LOG_LEVEL",
	"Port":       "DEVPAL_PORT",
	"SQLitePath": "DEVPAL_SQLITE_PATH",
	"WorkDirs":   "DEVPAL_WORK_DIRS",
}

// Overridden lists the settings currently overridden by environment
// variables. Saving a new file value for these has no effect until the
// variable is unset.
func Overridden() []string {
	out := []string{}
	for k, env := range envOverrides {
		if os.Getenv(env) != "" {
			out = append(out, k)
		}
	}
	return out
}

// Values returns the settings as stored in the config file laid over the
// defaults (nested groups merge key by key), as a generic JSON tree (env overrides are not included).
// Keys the file has but Config doesn't know about are preserved.
func Values(dir string) (map[string]any, error) {
	vals, err := toMap(defaults())
	if err != nil {
		return nil, err
	}
	doc, err := readDoc(dir)
	if err != nil {
		return nil, err
	}
	return hideSecrets(mergeMaps(vals, doc)), nil
}

// Save validates updates and writes them into the config file, replacing
// each top-level key given and keeping all other keys. The write is atomic.
func Save(dir string, updates map[string]any) error {
	doc, err := readDoc(dir)
	if err != nil {
		return err
	}
	prev := captureSecrets(doc)
	for k, v := range updates {
		doc[k] = v
	}
	if err := applySecrets(dir, doc, prev); err != nil {
		return err
	}
	b, err := json.Marshal(doc)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	c := defaults()
	if err := json.Unmarshal(b, &c); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	if err := c.Validate(); err != nil {
		return err
	}
	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	dir = resolveDir(dir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".config-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(append(out, '\n')); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), filepath.Join(dir, fileName))
}

// Validate checks that the values are usable.
func (c Config) Validate() error {
	var lvl slog.Level
	if err := lvl.UnmarshalText([]byte(c.LogLevel)); err != nil {
		return fmt.Errorf("%w: LogLevel %q must be DEBUG, INFO, WARN or ERROR", ErrInvalid, c.LogLevel)
	}
	if n, err := strconv.Atoi(c.Port); err != nil || n < 1 || n > 65535 {
		return fmt.Errorf("%w: Port %q must be a number from 1 to 65535", ErrInvalid, c.Port)
	}
	if c.SQLitePath == "" {
		return fmt.Errorf("%w: SQLitePath must not be empty", ErrInvalid)
	}
	if err := c.Git.validate(); err != nil {
		return err
	}
	for _, d := range c.WorkDirs {
		if d == "" {
			return fmt.Errorf("%w: WorkDirs must not contain empty entries", ErrInvalid)
		}
	}
	return nil
}

func readDoc(dir string) (map[string]any, error) {
	doc := map[string]any{}
	b, err := os.ReadFile(filepath.Join(resolveDir(dir), fileName))
	switch {
	case err == nil:
		if err := json.Unmarshal(b, &doc); err != nil {
			return nil, err
		}
	case !errors.Is(err, os.ErrNotExist):
		return nil, err
	}
	migrateLegacy(doc)
	return doc, nil
}

func toMap(v any) (map[string]any, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	m := map[string]any{}
	return m, json.Unmarshal(b, &m)
}

// mergeMaps overlays b onto a, merging nested objects key by key so that a
// file holding only part of a group still shows the defaults for the rest.
func mergeMaps(a, b map[string]any) map[string]any {
	for k, bv := range b {
		bm, bIsMap := bv.(map[string]any)
		am, aIsMap := a[k].(map[string]any)
		if bIsMap && aIsMap {
			a[k] = mergeMaps(am, bm)
		} else {
			a[k] = bv
		}
	}
	return a
}

func (g GitConfig) validate() error {
	ids, names := map[string]bool{}, map[string]bool{}
	for _, p := range g.Profiles {
		switch {
		case strings.TrimSpace(p.Name) == "":
			return fmt.Errorf("%w: every git profile needs a name", ErrInvalid)
		case !hostRe.MatchString(p.Host):
			return fmt.Errorf("%w: profile %q: host %q must be a host name such as github.com", ErrInvalid, p.Name, p.Host)
		case p.Username == "" || strings.ContainsAny(p.Username, " \t\r\n"):
			return fmt.Errorf("%w: profile %q: username must be a single word", ErrInvalid, p.Name)
		case (p.AuthorName == "") != (p.AuthorEmail == ""):
			return fmt.Errorf("%w: profile %q: set both author name and author email, or neither", ErrInvalid, p.Name)
		case strings.ContainsAny(p.AuthorName+p.AuthorEmail, "\r\n\x00<>") || (p.AuthorEmail != "" && !strings.Contains(p.AuthorEmail, "@")):
			return fmt.Errorf("%w: profile %q: author name or email is not valid", ErrInvalid, p.Name)
		case ids[p.ID]:
			return fmt.Errorf("%w: duplicate profile id", ErrInvalid)
		case names[strings.ToLower(strings.TrimSpace(p.Name))]:
			return fmt.Errorf("%w: two profiles are named %q", ErrInvalid, p.Name)
		}
		ids[p.ID] = true
		names[strings.ToLower(strings.TrimSpace(p.Name))] = true
	}
	return nil
}

// Profile returns the profile with the given ID.
func (g GitConfig) Profile(id string) (GitProfile, bool) {
	for _, p := range g.Profiles {
		if p.ID == id && id != "" {
			return p, true
		}
	}
	return GitProfile{}, false
}
