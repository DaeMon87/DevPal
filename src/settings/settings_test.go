package settings

import (
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	_ "modernc.org/sqlite"

	"github.com/craiga/devpal/src/config"
	"github.com/craiga/devpal/src/projects"
)

func setup(t *testing.T) (*Manager, string, *slog.LevelVar) {
	t.Helper()
	for _, e := range []string{"DEVPAL_CONFIG_DIR", "DEVPAL_PORT", "DEVPAL_LOG_LEVEL", "DEVPAL_SQLITE_PATH", "DEVPAL_WORK_DIRS"} {
		t.Setenv(e, "")
	}
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "EnvironmentalConfig.json"), []byte(`{"LogLevel":"INFO","Port":"8080"}`), 0o644)
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	store, _ := projects.NewSQLiteStore(db)
	cfg, _ := config.Load(dir)
	lv := new(slog.LevelVar)
	return New(dir, cfg, lv, store, slog.Default()), dir, lv
}

func TestUpdateAppliesLiveAndFlagsRestart(t *testing.T) {
	m, dir, lv := setup(t)
	repos := t.TempDir()
	os.MkdirAll(filepath.Join(repos, "proj", ".git"), 0o755)

	out, err := m.Update(map[string]any{"LogLevel": "ERROR", "Port": "9999", "WorkDirs": []any{repos}})
	if err != nil {
		t.Fatal(err)
	}
	if lv.Level() != slog.LevelError {
		t.Errorf("log level not applied: %v", lv.Level())
	}
	if len(out.Applied) != 2 || len(out.RestartRequired) != 1 || out.RestartRequired[0] != "Port" {
		t.Errorf("outcome = %+v", out)
	}
	if out.Scan == nil || len(out.Scan.Added) != 1 {
		t.Errorf("scan = %+v", out.Scan)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "EnvironmentalConfig.json")); len(b) == 0 {
		t.Error("file not written")
	}
	if v, _ := m.Get(); v.Values["Port"] != "9999" {
		t.Errorf("get after save: %v", v.Values)
	}

	// Saving the same values again applies nothing new, but Port stays pending.
	out, _ = m.Update(map[string]any{"LogLevel": "ERROR"})
	if len(out.Applied) != 0 || len(out.RestartRequired) != 1 {
		t.Errorf("second outcome = %+v", out)
	}
}

func TestUpdateInvalidChangesNothing(t *testing.T) {
	m, _, lv := setup(t)
	before := lv.Level()
	if _, err := m.Update(map[string]any{"LogLevel": "DEBUG", "Port": "x"}); err == nil {
		t.Fatal("expected error")
	}
	if lv.Level() != before {
		t.Error("level changed despite invalid save")
	}
}

func TestEnvOverrideBlocksLiveApply(t *testing.T) {
	m, _, lv := setup(t)
	t.Setenv("DEVPAL_LOG_LEVEL", "INFO")
	out, err := m.Update(map[string]any{"LogLevel": "DEBUG"})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Applied) != 0 || lv.Level() != slog.LevelInfo {
		t.Errorf("env-overridden setting applied: %+v", out)
	}
	if len(out.Overridden) != 1 || out.Overridden[0] != "LogLevel" {
		t.Errorf("overridden = %v", out.Overridden)
	}
}

func TestValidateDir(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "f.txt")
	os.WriteFile(file, nil, 0o644)
	if got, err := ValidateDir(" " + dir + "/ "); err != nil || got != dir {
		t.Errorf("got %q, %v", got, err)
	}
	for _, bad := range []string{"", "  ", "relative/x", filepath.Join(dir, "missing"), file} {
		if _, err := ValidateDir(bad); !errors.Is(err, config.ErrInvalid) {
			t.Errorf("%q: want ErrInvalid, got %v", bad, err)
		}
	}
}

func TestRescanRegistersProjects(t *testing.T) {
	m, _, _ := setup(t)
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "p", ".git"), 0o755)
	res, err := m.Rescan([]string{root})
	if err != nil || len(res.Added) != 1 {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	res, _ = m.Rescan([]string{root})
	if len(res.Added) != 0 || len(res.Skipped) != 1 {
		t.Errorf("second rescan = %+v", res)
	}
	res, err = m.Rescan([]string{"nope"})
	if err != nil || len(res.Errors) != 1 {
		t.Errorf("single bad path: res=%+v err=%v", res, err)
	}
}

func TestRescanManyReportsBadDirsAndScansTheRest(t *testing.T) {
	m, _, _ := setup(t)
	a, b := t.TempDir(), t.TempDir()
	os.MkdirAll(filepath.Join(a, "p1", ".git"), 0o755)
	os.MkdirAll(filepath.Join(b, "p2", ".git"), 0o755)
	res, err := m.Rescan([]string{a, "relative", b})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Added) != 2 || len(res.Errors) != 1 {
		t.Errorf("res = %+v", res)
	}
}

func TestUpdateGitProfilesAppliesAndNeverReturnsTokens(t *testing.T) {
	m, dir, _ := setup(t)
	t.Setenv("DEVPAL_ENCRYPTION_KEY", "")
	profile := func(id, name, host, token string) map[string]any {
		return map[string]any{"id": id, "name": name, "host": host, "username": "git", "token": token}
	}

	out, err := m.Update(map[string]any{"Git": map[string]any{"profiles": []any{
		profile("", "Personal", "github.com", "ghp_SECRET"),
		profile("", "Work", "gitlab.example.com", "glpat_WORK"),
	}}})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(out.Applied, "Git") || len(out.Secrets) != 2 {
		t.Errorf("outcome = %+v", out)
	}
	body, _ := json.Marshal(out)
	for _, leak := range []string{"ghp_SECRET", "glpat_WORK", "enc_token"} {
		if strings.Contains(string(body), leak) {
			t.Errorf("response leaks %q: %s", leak, body)
		}
	}
	if raw, _ := os.ReadFile(filepath.Join(dir, "EnvironmentalConfig.json")); strings.Contains(string(raw), "ghp_SECRET") {
		t.Error("token stored in plain text")
	}

	list := m.Profiles()
	if len(list) != 2 {
		t.Fatalf("profiles = %+v", list)
	}
	byName := map[string]ProfileInfo{}
	for _, p := range list {
		byName[p.Name] = p
	}
	personal, _ := m.Credentials(byName["Personal"].ID)
	work, _ := m.Credentials(byName["Work"].ID)
	if personal.Token != "ghp_SECRET" || personal.Host != "github.com" || work.Token != "glpat_WORK" || work.Host != "gitlab.example.com" {
		t.Errorf("credentials mixed up: %+v %+v", personal, work)
	}
	if _, ok := m.Credentials("nope"); ok {
		t.Error("unknown profile must not resolve")
	}
	if _, ok := m.Credentials(""); ok {
		t.Error("empty profile id must not resolve")
	}

	// Re-saving with empty tokens keeps them and reports no change.
	out, _ = m.Update(map[string]any{"Git": map[string]any{"profiles": []any{
		profile(byName["Personal"].ID, "Personal", "github.com", ""),
		profile(byName["Work"].ID, "Work", "gitlab.example.com", ""),
	}}})
	if slices.Contains(out.Applied, "Git") {
		t.Errorf("unchanged profiles reported applied: %+v", out)
	}
	if c, _ := m.Credentials(byName["Work"].ID); c.Token != "glpat_WORK" {
		t.Error("token lost")
	}

	// Deleting a profile takes effect immediately.
	m.Update(map[string]any{"Git": map[string]any{"profiles": []any{profile(byName["Personal"].ID, "Personal", "github.com", "")}}})
	if _, ok := m.Credentials(byName["Work"].ID); ok {
		t.Error("deleted profile still resolves")
	}
}
