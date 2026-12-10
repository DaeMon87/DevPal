package gitctl

import (
	"context"
	"os"
	"os/exec"
)

// Credentials are used for git over HTTPS to one host.
type Credentials struct {
	Host     string // e.g. github.com
	Username string
	Token    string
	// AuthorName and AuthorEmail identify commits and merges made with this
	// profile. Both are optional; git falls back to its own configuration.
	AuthorName  string
	AuthorEmail string
}

// credentialHelper prints the user and token from the environment, so the
// token never appears in a command line or a repo's config.
const credentialHelper = `!f() { echo "username=$DEVPAL_GIT_USER"; echo "password=$DEVPAL_GIT_TOKEN"; }; f`

// command builds a git command. With a token configured it:
//   - answers HTTPS credential requests for the configured host only,
//   - rewrites ssh-style remotes (git@host:path, ssh://git@host/path) for that
//     host to HTTPS, so repos cloned over ssh work with the token,
//   - never prompts for input.
//
// A nil c, or one without a token, runs git with no extra authentication.
func command(ctx context.Context, bin string, c *Credentials, args ...string) *exec.Cmd {
	env := append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_EDITOR=true", "LC_ALL=C")
	var pre []string
	if c != nil && c.Token != "" && c.Host != "" {
		base := "https://" + c.Host + "/"
		pre = []string{
			"-c", "credential.helper=",
			"-c", "credential.https://" + c.Host + ".helper=" + credentialHelper,
			"-c", "url." + base + ".insteadOf=git@" + c.Host + ":",
			"-c", "url." + base + ".insteadOf=ssh://git@" + c.Host + "/",
		}
		env = append(env, "DEVPAL_GIT_USER="+c.Username, "DEVPAL_GIT_TOKEN="+c.Token)
	}
	if c != nil && c.AuthorName != "" && c.AuthorEmail != "" {
		env = append(env,
			"GIT_AUTHOR_NAME="+c.AuthorName, "GIT_AUTHOR_EMAIL="+c.AuthorEmail,
			"GIT_COMMITTER_NAME="+c.AuthorName, "GIT_COMMITTER_EMAIL="+c.AuthorEmail)
	}
	cmd := exec.CommandContext(ctx, bin, append(pre, args...)...)
	cmd.Env = env
	return cmd
}
