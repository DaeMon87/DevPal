package toolcheck

import (
	"context"
	"errors"
	"testing"
)

func fake(path string, lookErr error, out string, runErr error) *Checker {
	return &Checker{
		LookPath: func(string) (string, error) { return path, lookErr },
		Run: func(context.Context, string, ...string) ([]byte, error) {
			return []byte(out), runErr
		},
	}
}

func TestCheck(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name               string
		c                  *Checker
		avail, healthy     bool
		version, wantError string
	}{
		{"ok", fake("/usr/bin/git", nil, "git version 2.43.0\n", nil), true, true, "2.43.0", ""},
		{"windows suffix", fake("/g", nil, "git version 2.40.1.windows.1", nil), true, true, "2.40.1", ""},
		{"missing", fake("", errors.New("nope"), "", nil), false, false, "", "git not found on PATH"},
		{"too old", fake("/g", nil, "git version 2.10.0", nil), true, false, "2.10.0", "version 2.10.0 is older than required 2.23"},
		{"no version", fake("/g", nil, "garbage", nil), true, false, "", "could not determine version"},
		{"run fails", fake("/g", nil, "", errors.New("boom")), false, false, "", "running git: boom"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := tc.c.Check(ctx, Git)
			if r.Available != tc.avail || r.Healthy != tc.healthy || r.Version != tc.version || r.Error != tc.wantError {
				t.Errorf("got %+v", r)
			}
		})
	}
}

func TestCompareVersions(t *testing.T) {
	for _, tc := range []struct {
		a, b string
		want int
	}{{"2.20", "2.20.0", 0}, {"2.9", "2.10", -1}, {"3.0", "2.99.9", 1}, {"2.30.1rc1", "2.30.1", 0}} {
		if got := CompareVersions(tc.a, tc.b); got != tc.want {
			t.Errorf("%s vs %s = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestCheckRealGit(t *testing.T) {
	r := NewChecker().Check(context.Background(), Git)
	if !r.Available {
		t.Skip("git not installed")
	}
	if r.Version == "" {
		t.Errorf("no version: %+v", r)
	}
}
