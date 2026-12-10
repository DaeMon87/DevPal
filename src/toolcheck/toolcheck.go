// Package toolcheck reports whether external tools DevPal depends on are
// installed, and which version they are.
package toolcheck

import (
	"context"
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Tool describes how to detect an external program.
type Tool struct {
	Name        string         // display name, e.g. "git"
	Binary      string         // executable looked up on PATH
	VersionArgs []string       // arguments that print the version
	VersionRe   *regexp.Regexp // first capture group is the version
	MinVersion  string         // optional, dotted numeric, e.g. "2.23"
}

// Result is the outcome of checking one tool.
type Result struct {
	Name      string `json:"name"`
	Available bool   `json:"available"`
	Healthy   bool   `json:"healthy"` // available and meets MinVersion
	Path      string `json:"path,omitempty"`
	Version   string `json:"version,omitempty"`
	Error     string `json:"error,omitempty"`
}

// Git is the definition for the git binary.
var Git = Tool{
	Name:        "git",
	Binary:      "git",
	VersionArgs: []string{"--version"},
	VersionRe:   regexp.MustCompile(`(\d+(?:\.\d+)+)`),
	MinVersion:  "2.23",
}

// Checker runs checks. LookPath and Run are replaceable for tests.
type Checker struct {
	LookPath func(string) (string, error)
	Run      func(ctx context.Context, bin string, args ...string) ([]byte, error)
	Timeout  time.Duration
}

// NewChecker returns a Checker backed by the real system.
func NewChecker() *Checker {
	return &Checker{
		LookPath: exec.LookPath,
		Run: func(ctx context.Context, bin string, args ...string) ([]byte, error) {
			return exec.CommandContext(ctx, bin, args...).CombinedOutput()
		},
		Timeout: 5 * time.Second,
	}
}

// Check reports availability and version of a single tool.
func (c *Checker) Check(ctx context.Context, t Tool) Result {
	r := Result{Name: t.Name}
	path, err := c.LookPath(t.Binary)
	if err != nil {
		r.Error = fmt.Sprintf("%s not found on PATH", t.Binary)
		return r
	}
	r.Path = path
	if c.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, c.Timeout)
		defer cancel()
	}
	out, err := c.Run(ctx, path, t.VersionArgs...)
	if err != nil {
		r.Error = fmt.Sprintf("running %s: %v", t.Binary, err)
		return r
	}
	r.Available = true
	if t.VersionRe != nil {
		if m := t.VersionRe.FindStringSubmatch(string(out)); len(m) > 1 {
			r.Version = m[1]
		}
	}
	if r.Version == "" {
		r.Error = "could not determine version"
		return r
	}
	if t.MinVersion != "" && CompareVersions(r.Version, t.MinVersion) < 0 {
		r.Error = fmt.Sprintf("version %s is older than required %s", r.Version, t.MinVersion)
		return r
	}
	r.Healthy = true
	return r
}

// CheckAll checks every tool in order.
func (c *Checker) CheckAll(ctx context.Context, tools ...Tool) []Result {
	out := make([]Result, 0, len(tools))
	for _, t := range tools {
		out = append(out, c.Check(ctx, t))
	}
	return out
}

// CompareVersions compares dotted numeric versions, returning -1, 0 or 1.
// Non-numeric suffixes in a part (e.g. "1windows") are ignored.
func CompareVersions(a, b string) int {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(pa) || i < len(pb); i++ {
		x, y := part(pa, i), part(pb, i)
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	return 0
}

func part(p []string, i int) int {
	if i >= len(p) {
		return 0
	}
	digits := p[i]
	for j, r := range digits {
		if r < '0' || r > '9' {
			digits = digits[:j]
			break
		}
	}
	n, _ := strconv.Atoi(digits)
	return n
}
