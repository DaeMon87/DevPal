package web

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"io"
	"log/slog"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"

	"github.com/craiga/devpal/src/config"
	"github.com/craiga/devpal/src/pipelines"
	"github.com/craiga/devpal/src/planning"
	"github.com/craiga/devpal/src/projects"
	"github.com/craiga/devpal/src/settings"
)

type env struct {
	srv  *Server
	dir  string
	proj projects.Project
}

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

func setup(t *testing.T, assignProfile bool) env {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	for k, v := range map[string]string{"GIT_CONFIG_GLOBAL": "/dev/null", "GIT_CONFIG_SYSTEM": "/dev/null", "DEVPAL_CONFIG_DIR": ""} {
		t.Setenv(k, v)
	}
	repo := t.TempDir()
	git(t, repo, "init", "-b", "main")
	os.MkdirAll(filepath.Join(repo, "src"), 0o755)
	os.WriteFile(filepath.Join(repo, "src", "a.txt"), []byte("one\ntwo\n"), 0o644)
	os.WriteFile(filepath.Join(repo, "f"), []byte("base\n"), 0o644)
	// No git identity is configured anywhere: commits only work through a profile's identity.
	git(t, repo, "-c", "user.name=t", "-c", "user.email=t@example.com", "add", ".")
	git(t, repo, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-m", "init")

	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	store, _ := projects.NewSQLiteStore(db)
	runs, _ := pipelines.NewSQLiteStore(db)
	plan, _ := planning.NewSQLiteStore(db)
	p, _ := store.Add("proj", repo)
	cfg := config.Config{Git: config.GitConfig{Profiles: []config.GitProfile{
		{ID: "pr1", Name: "Test", Host: "example.com", Username: "u", AuthorName: "Ada", AuthorEmail: "ada@example.com"},
	}}}
	if assignProfile {
		store.SetGitProfile("pr1", p.ID)
		p.GitProfile = "pr1"
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	mgr := settings.New(t.TempDir(), cfg, new(slog.LevelVar), store, logger)
	return env{srv: New(cfg, logger, store, mgr, runs, plan, "test"), dir: repo, proj: p}
}

func (e env) call(t *testing.T, method, path string, body any) (int, map[string]any) {
	t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, "/api/projects/"+e.proj.ID+path, rd)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := e.srv.app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	raw, _ := io.ReadAll(resp.Body)
	json.Unmarshal(raw, &out)
	return resp.StatusCode, out
}

func TestTreeAndBlobEndpoints(t *testing.T) {
	e := setup(t, false)
	code, out := e.call(t, "GET", "/tree?ref=main&commits=1", nil)
	entries, _ := out["entries"].([]any)
	if code != 200 || len(entries) != 2 {
		t.Fatalf("tree: %d %v", code, out)
	}
	first := entries[0].(map[string]any)
	if first["name"] != "src" || first["type"] != "dir" || first["commit"].(map[string]any)["subject"] != "init" {
		t.Errorf("first entry = %v", first)
	}
	if code, out = e.call(t, "GET", "/blob?ref=main&path=src/a.txt", nil); code != 200 || out["blob"].(map[string]any)["content"] != "one\ntwo\n" {
		t.Errorf("blob: %d %v", code, out)
	}
	for _, bad := range []string{"/blob?path=../../etc/passwd", "/blob?ref=--output%3Dx&path=f", "/tree?path=src/../.."} {
		if code, _ := e.call(t, "GET", bad, nil); code != 400 {
			t.Errorf("%s: status %d, want 400", bad, code)
		}
	}
	if code, _ := e.call(t, "GET", "/blob?ref=main&path=nope.txt", nil); code != 404 {
		t.Errorf("missing file: %d", code)
	}
	if code, _ := e.call(t, "GET", "/tree?ref=nobranch", nil); code != 404 {
		t.Errorf("missing ref: %d", code)
	}
}

func TestCommitNeedsProfileAndUsesItsIdentity(t *testing.T) {
	e := setup(t, false)
	os.WriteFile(filepath.Join(e.dir, "f"), []byte("edit\n"), 0o644)
	code, out := e.call(t, "POST", "/commit", map[string]any{"message": "m"})
	if code != 409 || out["code"] != "profile_required" {
		t.Fatalf("unassigned: %d %v", code, out)
	}

	e = setup(t, true)
	os.WriteFile(filepath.Join(e.dir, "f"), []byte("edit\n"), 0o644)
	if code, out = e.call(t, "GET", "/changes", nil); code != 200 || len(out["changes"].([]any)) != 1 {
		t.Fatalf("changes: %d %v", code, out)
	}
	if code, out = e.call(t, "POST", "/commit", map[string]any{"message": "edit f", "paths": []string{"f"}}); code != 200 || out["sha"] == nil {
		t.Fatalf("commit: %d %v", code, out)
	}
	if got := strings.TrimSpace(git(t, e.dir, "log", "-1", "--format=%an <%ae>")); got != "Ada <ada@example.com>" {
		t.Errorf("author = %q", got)
	}
	if code, out = e.call(t, "POST", "/commit", map[string]any{"message": "again"}); code != 409 || out["code"] != "nothing_to_commit" {
		t.Errorf("empty commit: %d %v", code, out)
	}
}

func TestMergeEndpointReportsConflictAndRestores(t *testing.T) {
	e := setup(t, true)
	git(t, e.dir, "switch", "-c", "feature")
	os.WriteFile(filepath.Join(e.dir, "f"), []byte("feature\n"), 0o644)
	git(t, e.dir, "-c", "user.name=t", "-c", "user.email=t@e.c", "commit", "-am", "feature change")
	git(t, e.dir, "switch", "main")
	os.WriteFile(filepath.Join(e.dir, "f"), []byte("main\n"), 0o644)
	git(t, e.dir, "-c", "user.name=t", "-c", "user.email=t@e.c", "commit", "-am", "main change")
	before := strings.TrimSpace(git(t, e.dir, "rev-parse", "main"))

	code, out := e.call(t, "POST", "/merge", map[string]any{"from": "feature"})
	if code != 409 || out["code"] != "merge_conflict" || !strings.Contains(out["error"].(string), "manually") {
		t.Fatalf("conflict: %d %v", code, out)
	}
	if after := strings.TrimSpace(git(t, e.dir, "rev-parse", "main")); after != before {
		t.Error("main moved after an aborted merge")
	}
	if st := git(t, e.dir, "status", "--porcelain"); st != "" {
		t.Errorf("tree not clean: %q", st)
	}

	git(t, e.dir, "switch", "-c", "clean-branch")
	os.WriteFile(filepath.Join(e.dir, "new"), []byte("n"), 0o644)
	git(t, e.dir, "add", ".")
	git(t, e.dir, "-c", "user.name=t", "-c", "user.email=t@e.c", "commit", "-m", "new")
	git(t, e.dir, "switch", "main")
	if code, out = e.call(t, "POST", "/merge", map[string]any{"from": "clean-branch"}); code != 200 || out["into"] != "main" {
		t.Errorf("clean merge: %d %v", code, out)
	}
	if code, _ = e.call(t, "POST", "/merge", map[string]any{"from": "main"}); code != 400 {
		t.Errorf("merge into itself: %d", code)
	}
}

func TestCreateBranchAndSwitch(t *testing.T) {
	e := setup(t, false)
	if code, _ := e.call(t, "POST", "/switch", map[string]any{"branch": "topic", "create": true}); code != 200 {
		t.Fatalf("create: %d", code)
	}
	if got := strings.TrimSpace(git(t, e.dir, "branch", "--show-current")); got != "topic" {
		t.Errorf("on %q", got)
	}
	if code, out := e.call(t, "GET", "/refs", nil); code != 200 || out["current"] != "topic" {
		t.Errorf("refs: %d %v", code, out)
	}
	if code, _ := e.call(t, "POST", "/switch", map[string]any{"branch": "-x", "create": true}); code != 400 {
		t.Errorf("option-like name: %d", code)
	}
}
