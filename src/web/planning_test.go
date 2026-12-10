package web

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

func TestNotesEndpointsUseTheProjectFile(t *testing.T) {
	e := setup(t, false)
	code, out := e.call(t, "GET", "/notes", nil)
	if code != 200 || out["exists"] != false || out["path"] != "docs/PROJECTPLAN.md" {
		t.Fatalf("no file yet: %d %v", code, out)
	}
	code, out = e.call(t, "PUT", "/notes", map[string]any{"content": "# Plan", "version": ""})
	if code != 200 || out["content"] != "# Plan" || out["exists"] != true {
		t.Fatalf("save: %d %v", code, out)
	}
	b, err := os.ReadFile(filepath.Join(e.dir, "docs", "PROJECTPLAN.md"))
	if err != nil || string(b) != "# Plan" {
		t.Fatalf("file on disk = %q, %v", b, err)
	}
	version := out["version"]

	// Edited outside DevPal: a save based on the old version is refused.
	os.WriteFile(filepath.Join(e.dir, "docs", "PROJECTPLAN.md"), []byte("# Edited elsewhere"), 0o644)
	if code, out := e.call(t, "PUT", "/notes", map[string]any{"content": "mine", "version": version}); code != 409 || out["code"] != "notes_changed" {
		t.Fatalf("stale save: %d %v", code, out)
	}
	if code, _ := e.call(t, "PUT", "/notes", map[string]any{}); code != 400 {
		t.Errorf("missing content: status %d, want 400", code)
	}
}

func TestTaskEndpoints(t *testing.T) {
	e := setup(t, false)
	var ids []float64
	for _, title := range []string{"a", "b", "c", "d"} {
		code, out := e.call(t, "POST", "/tasks", map[string]any{"title": title})
		if code != 201 || out["status"] != "open" {
			t.Fatalf("add %s: %d %v", title, code, out)
		}
		ids = append(ids, out["id"].(float64))
	}
	if code, _ := e.call(t, "POST", "/tasks", map[string]any{"title": " "}); code != 400 {
		t.Errorf("blank title: status %d, want 400", code)
	}
	code, out := e.call(t, "GET", "/tasks?limit=3", nil)
	tasks, _ := out["tasks"].([]any)
	if code != 200 || len(tasks) != 3 || out["total"] != float64(4) || tasks[0].(map[string]any)["title"] != "d" {
		t.Fatalf("limited list: %d %v", code, out)
	}
	if code, _ := e.call(t, "GET", "/tasks?limit=x", nil); code != 400 {
		t.Errorf("bad limit: status %d, want 400", code)
	}
	path := "/tasks/" + strconv.FormatInt(int64(ids[0]), 10)
	if code, out := e.call(t, "PATCH", path, map[string]any{"status": "in_progress"}); code != 200 || out["status"] != "in_progress" {
		t.Fatalf("patch: %d %v", code, out)
	}
	if code, _ := e.call(t, "PATCH", path, map[string]any{"status": "bogus"}); code != 400 {
		t.Errorf("bad status: status %d, want 400", code)
	}
	if code, _ := e.call(t, "DELETE", path, nil); code != 204 {
		t.Errorf("delete: status %d, want 204", code)
	}
	if code, _ := e.call(t, "DELETE", path, nil); code != 404 {
		t.Errorf("delete again: status %d, want 404", code)
	}
}

func TestPlanningUnknownProject(t *testing.T) {
	e := setup(t, false)
	e.proj.ID = "missing"
	for _, p := range []string{"/notes", "/tasks"} {
		if code, _ := e.call(t, "GET", p, nil); code != 404 {
			t.Errorf("%s: status %d, want 404", p, code)
		}
	}
}
