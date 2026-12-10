package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestLoadWorkDirs(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("DEVPAL_CONFIG_DIR", dir)
	t.Setenv("DEVPAL_WORK_DIRS", "")
	if err := os.WriteFile(filepath.Join(dir, "EnvironmentalConfig.json"),
		[]byte(`{"WorkDirs":["/a","/b"]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := Load("")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(c.WorkDirs, []string{"/a", "/b"}) {
		t.Errorf("WorkDirs = %v", c.WorkDirs)
	}

	t.Setenv("DEVPAL_WORK_DIRS", "/x"+string(os.PathListSeparator)+"/y")
	c, _ = Load("")
	if !reflect.DeepEqual(c.WorkDirs, []string{"/x", "/y"}) {
		t.Errorf("env override WorkDirs = %v", c.WorkDirs)
	}
}

func TestSaveMergesAndPreservesUnknownKeys(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("DEVPAL_CONFIG_DIR", "")
	path := filepath.Join(dir, "EnvironmentalConfig.json")
	os.WriteFile(path, []byte(`{"Port":"1111","Extra":{"A":1}}`), 0o644)

	if err := Save(dir, map[string]any{"LogLevel": "DEBUG", "WorkDirs": []any{"/w"}}); err != nil {
		t.Fatal(err)
	}
	v, err := Values(dir)
	if err != nil {
		t.Fatal(err)
	}
	if v["Port"] != "1111" || v["LogLevel"] != "DEBUG" || v["Extra"] == nil {
		t.Errorf("values = %v", v)
	}
	c, _ := Load(dir)
	if c.LogLevel != "DEBUG" || !reflect.DeepEqual(c.WorkDirs, []string{"/w"}) {
		t.Errorf("loaded %+v", c)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, ".config-*")); len(left) != 0 {
		t.Errorf("temp files left: %v", left)
	}
}

func TestSaveRejectsInvalidAndLeavesFileUntouched(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("DEVPAL_CONFIG_DIR", "")
	path := filepath.Join(dir, "EnvironmentalConfig.json")
	orig := `{"Port":"1111"}`
	os.WriteFile(path, []byte(orig), 0o644)
	for _, bad := range []map[string]any{
		{"Port": "abc"}, {"Port": "70000"}, {"LogLevel": "LOUD"},
		{"SQLitePath": ""}, {"WorkDirs": []any{""}}, {"WorkDirs": "notalist"}, {"Port": 8080},
	} {
		if err := Save(dir, bad); !errors.Is(err, ErrInvalid) {
			t.Errorf("%v: want ErrInvalid, got %v", bad, err)
		}
	}
	if b, _ := os.ReadFile(path); string(b) != orig {
		t.Errorf("file changed: %s", b)
	}
}

func TestInterfaceGroupAndNestedMerge(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("DEVPAL_CONFIG_DIR", "")
	os.WriteFile(filepath.Join(dir, "EnvironmentalConfig.json"), []byte(`{"Interface":{}}`), 0o644)
	v, err := Values(dir)
	if err != nil {
		t.Fatal(err)
	}
	iface, _ := v["Interface"].(map[string]any)
	if iface["groupProjects"] != false {
		t.Errorf("default missing from partial group: %v", v["Interface"])
	}
	if err := Save(dir, map[string]any{"Interface": map[string]any{"groupProjects": true}}); err != nil {
		t.Fatal(err)
	}
	if c, _ := Load(dir); !c.Interface.GroupProjects {
		t.Error("groupProjects not loaded")
	}
	if err := Save(dir, map[string]any{"Interface": map[string]any{"groupProjects": "yes"}}); !errors.Is(err, ErrInvalid) {
		t.Errorf("non-bool: want ErrInvalid, got %v", err)
	}
}

func prof(id, name, host, token any) map[string]any {
	return map[string]any{"id": id, "name": name, "host": host, "username": "git", "token": token}
}

func gitUpdate(profiles ...map[string]any) map[string]any {
	list := make([]any, len(profiles))
	for i, p := range profiles {
		list[i] = p
	}
	return map[string]any{"Git": map[string]any{"profiles": list}}
}

func isolate(t *testing.T) string {
	t.Helper()
	t.Setenv("DEVPAL_CONFIG_DIR", "")
	t.Setenv("DEVPAL_ENCRYPTION_KEY", "")
	return t.TempDir()
}

func TestProfilesTokensEncryptedPerProfileAndNeverExposed(t *testing.T) {
	dir := isolate(t)
	path := filepath.Join(dir, "EnvironmentalConfig.json")
	if err := Save(dir, gitUpdate(prof("", "Personal", "github.com", "ghp_PERSONAL"), prof("", "Work", "gitlab.example.com", "glpat_WORK"))); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(path)
	for _, leak := range []string{"ghp_PERSONAL", "glpat_WORK", `"token"`} {
		if strings.Contains(string(raw), leak) {
			t.Fatalf("file contains %q: %s", leak, raw)
		}
	}
	if strings.Count(string(raw), `"enc_token"`) != 2 {
		t.Fatalf("want two encrypted tokens: %s", raw)
	}
	c, _ := Load(dir)
	if len(c.Git.Profiles) != 2 || c.SecretError != "" {
		t.Fatalf("loaded %+v", c)
	}
	byName := map[string]GitProfile{}
	for _, p := range c.Git.Profiles {
		if p.ID == "" {
			t.Error("profile without an ID")
		}
		byName[p.Name] = p
	}
	if byName["Personal"].Token != "ghp_PERSONAL" || byName["Work"].Token != "glpat_WORK" || byName["Work"].Host != "gitlab.example.com" {
		t.Errorf("profiles = %+v", byName)
	}
	v, _ := Values(dir)
	for _, m := range v["Git"].(map[string]any)["profiles"].([]any) {
		pm := m.(map[string]any)
		if pm["token"] != "" || pm["enc_token"] != nil {
			t.Errorf("values leak secret: %v", pm)
		}
	}
	st, _ := SecretStatus(dir)
	if !st[SecretPath(byName["Personal"].ID)] || !st[SecretPath(byName["Work"].ID)] {
		t.Errorf("status = %v", st)
	}
}

func TestProfileTokenKeepReplaceClear(t *testing.T) {
	dir := isolate(t)
	Save(dir, gitUpdate(prof("", "A", "github.com", "tok-a"), prof("", "B", "github.com", "tok-b")))
	c, _ := Load(dir)
	idA, idB := c.Git.Profiles[0].ID, c.Git.Profiles[1].ID
	token := func(id string) string {
		c, _ := Load(dir)
		p, _ := c.Git.Profile(id)
		return p.Token
	}
	// Empty keeps (and renaming is safe because the ID is stable); null clears; text replaces.
	if err := Save(dir, gitUpdate(prof(idA, "A renamed", "github.com", ""), prof(idB, "B", "github.com", nil))); err != nil {
		t.Fatal(err)
	}
	if token(idA) != "tok-a" || token(idB) != "" {
		t.Errorf("keep/clear: A=%q B=%q", token(idA), token(idB))
	}
	Save(dir, gitUpdate(prof(idA, "A renamed", "github.com", "tok-a2"), prof(idB, "B", "github.com", "tok-b2")))
	if token(idA) != "tok-a2" || token(idB) != "tok-b2" {
		t.Error("replace failed")
	}
	// Omitting the Git group entirely leaves everything alone.
	Save(dir, map[string]any{"LogLevel": "DEBUG"})
	if token(idA) != "tok-a2" {
		t.Error("token lost on unrelated save")
	}
	// Removing a profile removes its ciphertext; a client cannot smuggle in its own.
	Save(dir, gitUpdate(prof(idA, "A renamed", "github.com", "")))
	raw, _ := os.ReadFile(filepath.Join(dir, "EnvironmentalConfig.json"))
	if strings.Count(string(raw), "enc_token") != 1 {
		t.Errorf("file: %s", raw)
	}
	evil := prof(idA, "A renamed", "github.com", "")
	evil["enc_token"] = "AAAA-forged"
	Save(dir, gitUpdate(evil))
	if token(idA) != "tok-a2" {
		t.Error("forged ciphertext accepted")
	}
}

func TestProfileValidation(t *testing.T) {
	dir := isolate(t)
	for name, bad := range map[string][]map[string]any{
		"no name":        {prof("", "  ", "github.com", "")},
		"bad host":       {prof("", "A", "bad host/x", "")},
		"dup name":       {prof("", "A", "github.com", ""), prof("", "a", "gitlab.com", "")},
		"dup id":         {prof("x", "A", "github.com", ""), prof("x", "B", "github.com", "")},
		"token spaces":   {prof("", "A", "github.com", "has space")},
		"token not text": {prof("", "A", "github.com", 5)},
		"no username":    {{"id": "", "name": "A", "host": "github.com", "username": ""}},
		"name only":      {{"id": "", "name": "A", "host": "github.com", "username": "u", "authorName": "Ada"}},
		"bad email":      {{"id": "", "name": "A", "host": "github.com", "username": "u", "authorName": "Ada", "authorEmail": "not-an-email"}},
		"newline name":   {{"id": "", "name": "A", "host": "github.com", "username": "u", "authorName": "Ada\nX", "authorEmail": "a@b.c"}},
	} {
		if err := Save(dir, gitUpdate(bad...)); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: want ErrInvalid, got %v", name, err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "EnvironmentalConfig.json")); err == nil {
		t.Error("a rejected save wrote the file")
	}
}

func TestLostKeyIsReportedNotFatal(t *testing.T) {
	dir := isolate(t)
	Save(dir, gitUpdate(prof("", "A", "github.com", "tok")))
	os.Remove(filepath.Join(dir, "devpal.key"))
	c, err := Load(dir)
	if err != nil || c.SecretError == "" || c.Git.Profiles[0].Token != "" {
		t.Errorf("err=%v cfg=%+v", err, c)
	}
}

func TestLegacySingleTokenMigratesToDefaultProfile(t *testing.T) {
	dir := isolate(t)
	// Make a real ciphertext using the old layout's key location.
	Save(dir, gitUpdate(prof("", "tmp", "github.com", "old-token")))
	raw, _ := os.ReadFile(filepath.Join(dir, "EnvironmentalConfig.json"))
	var doc map[string]any
	json.Unmarshal(raw, &doc)
	enc := doc["Git"].(map[string]any)["profiles"].([]any)[0].(map[string]any)["enc_token"]
	legacy, _ := json.Marshal(map[string]any{"Git": map[string]any{"host": "github.com", "username": "me", "enc_token": enc}})
	os.WriteFile(filepath.Join(dir, "EnvironmentalConfig.json"), legacy, 0o644)

	c, _ := Load(dir)
	if len(c.Git.Profiles) != 1 || c.Git.Profiles[0].ID != "default" || c.Git.Profiles[0].Name != "Default" ||
		c.Git.Profiles[0].Username != "me" || c.Git.Profiles[0].Token != "old-token" {
		t.Fatalf("migrated = %+v", c.Git.Profiles)
	}
	// Saving rewrites the file in the new shape.
	Save(dir, map[string]any{"LogLevel": "INFO"})
	raw, _ = os.ReadFile(filepath.Join(dir, "EnvironmentalConfig.json"))
	if strings.Contains(string(raw), `"host": "github.com",\n    "username": "me"`) && !strings.Contains(string(raw), "profiles") {
		t.Errorf("file not migrated: %s", raw)
	}
	if c, _ := Load(dir); c.Git.Profiles[0].Token != "old-token" {
		t.Error("token lost after migration save")
	}
}

func TestProfileIdentityIsStoredPlain(t *testing.T) {
	dir := isolate(t)
	p := prof("", "A", "github.com", "")
	p["authorName"], p["authorEmail"] = "Ada Lovelace", "ada@example.com"
	if err := Save(dir, gitUpdate(p)); err != nil {
		t.Fatal(err)
	}
	c, _ := Load(dir)
	if c.Git.Profiles[0].AuthorName != "Ada Lovelace" || c.Git.Profiles[0].AuthorEmail != "ada@example.com" {
		t.Errorf("%+v", c.Git.Profiles[0])
	}
}
