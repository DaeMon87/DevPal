package gitctl

import (
	"context"
	"slices"
	"strings"
	"testing"
)

var testCreds = &Credentials{Host: "github.com", Username: "me", Token: "ghp_SECRET"}

func TestCommandWithoutTokenAddsNothing(t *testing.T) {
	for _, c := range []*Credentials{nil, {Host: "github.com", Username: "me"}} {
		cmd := command(context.Background(), "git", c, "status")
		if !slices.Equal(cmd.Args[1:], []string{"status"}) {
			t.Errorf("args = %v", cmd.Args)
		}
	}
}

func TestTokenIsInEnvNotArgs(t *testing.T) {
	cmd := command(context.Background(), "git", testCreds, "pull")
	if strings.Contains(strings.Join(cmd.Args, " "), "ghp_SECRET") {
		t.Error("token appears in command line")
	}
	if !slices.Contains(cmd.Env, "DEVPAL_GIT_TOKEN=ghp_SECRET") || !slices.Contains(cmd.Env, "DEVPAL_GIT_USER=me") {
		t.Error("credentials not passed through the environment")
	}
}

func TestRepoUsesItsOwnCredentials(t *testing.T) {
	a := New("/x")
	b := a.WithCredentials(testCreds)
	if a.Creds != nil || b.Creds != testCreds {
		t.Error("WithCredentials must copy, not mutate")
	}
}

// These two run real git offline: they check the configuration we build
// rewrites ssh remotes and answers credential requests only for the host.
func TestSSHRemotesAreRewrittenToHTTPS(t *testing.T) {
	newRepo(t) // skips when git is missing and isolates git config
	for in, want := range map[string]string{
		"git@github.com:o/r.git":         "https://github.com/o/r.git",
		"ssh://git@github.com/o/r.git":   "https://github.com/o/r.git",
		"git@gitlab.example.com:o/r.git": "git@gitlab.example.com:o/r.git", // other hosts untouched
	} {
		out, err := command(context.Background(), "git", testCreds, "ls-remote", "--get-url", in).Output()
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.TrimSpace(string(out)); got != want {
			t.Errorf("%s -> %s, want %s", in, got, want)
		}
	}
}

func TestCredentialHelperAnswersOnlyForConfiguredHost(t *testing.T) {
	newRepo(t)
	fill := func(c *Credentials, host string) string {
		cmd := command(context.Background(), "git", c, "credential", "fill")
		cmd.Stdin = strings.NewReader("protocol=https\nhost=" + host + "\n\n")
		out, _ := cmd.Output() // fails (no prompt) when no helper answers
		return string(out)
	}
	if out := fill(testCreds, "github.com"); !strings.Contains(out, "username=me") || !strings.Contains(out, "password=ghp_SECRET") {
		t.Errorf("configured host: %q", out)
	}
	if out := fill(testCreds, "evil.example.com"); strings.Contains(out, "ghp_SECRET") {
		t.Errorf("token offered to another host: %q", out)
	}
	work := &Credentials{Host: "gitlab.example.com", Username: "w", Token: "glpat_WORK"}
	if out := fill(work, "github.com"); strings.Contains(out, "glpat_WORK") || strings.Contains(out, "ghp_SECRET") {
		t.Errorf("another profile's token offered: %q", out)
	}
}
