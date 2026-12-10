package projects

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// DefaultScanDepth is how many directory levels below a work directory are
// searched. Depth 1 means only its direct children.
const DefaultScanDepth = 3

// skipDirs are never descended into while scanning.
var skipDirs = map[string]bool{"node_modules": true, "vendor": true}

// ScanResult summarises one scan.
type ScanResult struct {
	Added   []Project `json:"added"`
	Skipped []string  `json:"skipped"` // git projects already registered
	Errors  []string  `json:"errors"`  // unreadable work dirs or failed adds
}

// ScanWorkDirs looks for git projects under each work directory and
// registers those not already in the store. A directory is a project when it
// contains a ".git" entry (a directory, or a file for worktrees/submodules).
// The search does not descend into a project, into hidden directories, or
// into symlinks. maxDepth <= 0 uses DefaultScanDepth.
func ScanWorkDirs(store Store, workDirs []string, maxDepth int) (ScanResult, error) {
	res := ScanResult{Added: []Project{}, Skipped: []string{}, Errors: []string{}}
	if maxDepth <= 0 {
		maxDepth = DefaultScanDepth
	}
	existing, err := store.List()
	if err != nil {
		return res, err
	}
	known := make(map[string]bool, len(existing))
	for _, p := range existing {
		known[p.Path] = true
	}

	for _, wd := range workDirs {
		root, err := filepath.Abs(wd)
		if err != nil {
			res.Errors = append(res.Errors, wd+": "+err.Error())
			continue
		}
		if fi, err := os.Stat(root); err != nil || !fi.IsDir() {
			res.Errors = append(res.Errors, root+": not an existing directory")
			continue
		}
		walkErr := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				res.Errors = append(res.Errors, path+": "+err.Error())
				if d != nil && d.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			if !d.IsDir() {
				return nil
			}
			if path != root {
				name := d.Name()
				if strings.HasPrefix(name, ".") || skipDirs[name] {
					return fs.SkipDir
				}
				if depth(root, path) > maxDepth {
					return fs.SkipDir
				}
			}
			if _, err := os.Lstat(filepath.Join(path, ".git")); err != nil {
				return nil
			}
			switch {
			case known[path]:
				res.Skipped = append(res.Skipped, path)
			default:
				p, err := store.Add(filepath.Base(path), path)
				if err != nil {
					res.Errors = append(res.Errors, path+": "+err.Error())
				} else {
					known[path] = true
					res.Added = append(res.Added, p)
				}
			}
			return fs.SkipDir // don't search inside a project
		})
		if walkErr != nil {
			res.Errors = append(res.Errors, root+": "+walkErr.Error())
		}
	}
	return res, nil
}

func depth(root, path string) int {
	rel, _ := filepath.Rel(root, path)
	return strings.Count(rel, string(filepath.Separator)) + 1
}
