// Package web serves the REST API and the built React frontend.
package web

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/static"
	"github.com/gofiber/template/html/v3"

	"github.com/craiga/devpal/src/config"
	"github.com/craiga/devpal/src/gitctl"
	"github.com/craiga/devpal/src/pipelines"
	"github.com/craiga/devpal/src/planning"
	"github.com/craiga/devpal/src/projects"
	"github.com/craiga/devpal/src/settings"
)

type Server struct {
	cfg      config.Config
	logger   *slog.Logger
	projects projects.Store
	settings *settings.Manager
	runs     pipelines.Store
	plan     planning.Store
	version  string
	app      *fiber.App
}

func New(cfg config.Config, logger *slog.Logger, store projects.Store, mgr *settings.Manager, runs pipelines.Store, plan planning.Store, version string) *Server {
	s := &Server{cfg: cfg, logger: logger, projects: store, settings: mgr, runs: runs, plan: plan, version: version}
	s.app = fiber.New(fiber.Config{Views: html.New("./views", ".tmpl")})
	s.routes()
	return s
}

// frontendRoutes must match the react-router paths in frontend/Application.tsx.
var frontendRoutes = []string{"/", "/projects", "/projects/:id", "/projects/:id/browse", "/projects/:id/plan", "/pipelines", "/environments", "/statistics", "/settings"}

func (s *Server) routes() {
	s.app.Use("/", static.New("./public"))

	api := s.app.Group("/api")
	api.Get("/health", s.health)
	api.Get("/settings", s.getSettings)
	api.Put("/settings", s.putSettings)
	api.Post("/settings/directories/validate", s.validateDir)
	api.Post("/settings/directories/rescan", s.rescanDirs)
	api.Get("/settings/directories", s.listDirs)
	api.Post("/projects/clone", s.cloneProject)
	api.Get("/projects/:id/branches", s.projectBranches)
	api.Post("/projects/:id/switch", s.switchBranch)
	api.Post("/projects/:id/pull", s.pullProject)
	api.Post("/projects/:id/push", s.pushProject)
	api.Get("/projects/:id/git", s.projectGit)
	api.Get("/projects/:id/refs", s.projectRefs)
	api.Get("/projects/:id/tree", s.projectTree)
	api.Get("/projects/:id/blob", s.projectBlob)
	api.Get("/projects/:id/changes", s.projectChanges)
	api.Post("/projects/:id/commit", s.commitProject)
	api.Post("/projects/:id/merge", s.mergeProject)
	api.Get("/projects/:id/notes", s.getNotes)
	api.Put("/projects/:id/notes", s.putNotes)
	api.Get("/projects/:id/tasks", s.listTasks)
	api.Post("/projects/:id/tasks", s.addTask)
	api.Patch("/projects/:id/tasks/:taskId", s.updateTask)
	api.Delete("/projects/:id/tasks/:taskId", s.deleteTask)
	api.Get("/git/status", s.gitStatus)
	api.Get("/git/branches", s.allBranches)
	api.Get("/git/profiles", s.listProfiles)
	api.Post("/git/assign-profile", s.assignProfile)
	api.Post("/git/switch-all", s.switchAll)
	api.Post("/git/pull-all", s.pullAll)
	api.Get("/pipelines/last-runs", s.lastRuns)
	api.Get("/projects", s.listProjects)
	api.Post("/projects", s.addProject)
	api.Get("/projects/:id", s.getProject)
	api.Delete("/projects/:id", s.removeProject)

	for _, r := range frontendRoutes {
		s.app.Get(r, func(c fiber.Ctx) error { return c.Render("index", fiber.Map{}) })
	}
}

func (s *Server) Start() error {
	s.logger.Info("listening", "port", s.cfg.Port)
	return s.app.Listen(":" + s.cfg.Port)
}

func (s *Server) Shutdown() error { return s.app.Shutdown() }

func (s *Server) health(c fiber.Ctx) error {
	return c.JSON(fiber.Map{"status": "ok", "version": s.version})
}

func (s *Server) getSettings(c fiber.Ctx) error {
	v, err := s.settings.Get()
	if err != nil {
		return s.fail(c, err)
	}
	return c.JSON(v)
}

func (s *Server) putSettings(c fiber.Ctx) error {
	var in struct {
		Values map[string]any `json:"values"`
	}
	if err := c.Bind().JSON(&in); err != nil || in.Values == nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid JSON body"})
	}
	out, err := s.settings.Update(in.Values)
	if err != nil {
		return s.fail(c, err)
	}
	return c.JSON(out)
}

func (s *Server) validateDir(c fiber.Ctx) error {
	var in struct{ Path string }
	if err := c.Bind().JSON(&in); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid JSON body"})
	}
	p, err := settings.ValidateDir(in.Path)
	if err != nil {
		return s.fail(c, err)
	}
	return c.JSON(fiber.Map{"path": p})
}

func (s *Server) rescanDirs(c fiber.Ctx) error {
	var in struct{ Paths []string }
	if err := c.Bind().JSON(&in); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid JSON body"})
	}
	res, err := s.settings.Rescan(in.Paths)
	if err != nil {
		return s.fail(c, err)
	}
	return c.JSON(res)
}

// gitStatus returns git status for every registered project, keyed by project
// ID. A project whose status can't be read (not a repo, missing) gets an
// "error" entry instead of failing the whole request.
func (s *Server) gitStatus(c fiber.Ctx) error {
	list, err := s.projects.List()
	if err != nil {
		return s.fail(c, err)
	}
	type entry struct {
		*gitctl.Status
		Error string `json:"error,omitempty"`
	}
	out := make(map[string]entry, len(list))
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, 4)
	for _, p := range list {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
			defer cancel()
			st, err := gitctl.New(p.Path).Status(ctx)
			e := entry{Status: &st}
			if err != nil {
				s.logger.Debug("git status failed", "project", p.Name, "err", err)
				e = entry{Error: "not a readable git repository"}
			}
			mu.Lock()
			out[p.ID] = e
			mu.Unlock()
		}()
	}
	wg.Wait()
	return c.JSON(out)
}

// lastRuns returns each project's most recent pipeline run, keyed by project
// ID. Projects that have never run are not in the map.
func (s *Server) lastRuns(c fiber.Ctx) error {
	runs, err := s.runs.LastRuns()
	if err != nil {
		return s.fail(c, err)
	}
	return c.JSON(runs)
}

// codeProfileRequired tells the UI to ask which git profile to use.
const codeProfileRequired = "profile_required"

// withValidProfile clears a profile ID that no longer exists, so the UI sees
// such projects as unassigned.
func (s *Server) withValidProfile(p projects.Project) projects.Project {
	if _, ok := s.settings.Credentials(p.GitProfile); !ok {
		p.GitProfile = ""
	}
	return p
}

func (s *Server) listProfiles(c fiber.Ctx) error {
	return c.JSON(fiber.Map{"profiles": s.settings.Profiles()})
}

// assignProfile sets the git profile of one or more projects.
func (s *Server) assignProfile(c fiber.Ctx) error {
	var in struct {
		ProfileID  string   `json:"profileId"`
		ProjectIDs []string `json:"projectIds"`
	}
	if err := c.Bind().JSON(&in); err != nil || len(in.ProjectIDs) == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "projectIds and profileId are required"})
	}
	if _, ok := s.settings.Credentials(in.ProfileID); !ok {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "that git profile does not exist"})
	}
	if err := s.projects.SetGitProfile(in.ProfileID, in.ProjectIDs...); err != nil {
		return s.fail(c, err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}

func (s *Server) listDirs(c fiber.Ctx) error {
	return c.JSON(fiber.Map{"directories": s.settings.WorkDirs()})
}

func (s *Server) cloneProject(c fiber.Ctx) error {
	var in struct{ URL, Dir, Profile string }
	if err := c.Bind().JSON(&in); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid JSON body"})
	}
	creds, ok := s.settings.Credentials(in.Profile)
	if !ok {
		return c.Status(fiber.StatusConflict).JSON(fiber.Map{"error": "choose a git profile for this clone", "code": codeProfileRequired})
	}
	p, err := projects.Clone(c.Context(), s.projects, s.settings.WorkDirs(), in.URL, in.Dir, in.Profile, creds)
	if err != nil {
		var ce *gitctl.CommandError
		if errors.As(err, &ce) {
			msg := ce.Stderr
			if msg == "" {
				msg = ce.Error()
			}
			return c.Status(fiber.StatusUnprocessableEntity).JSON(fiber.Map{"error": "git clone failed: " + msg})
		}
		return s.fail(c, err)
	}
	s.logger.Info("project cloned", "project", p.Name, "path", p.Path)
	return c.Status(fiber.StatusCreated).JSON(p)
}

func (s *Server) allBranches(c fiber.Ctx) error {
	total, entries, err := projects.Branches(c.Context(), s.projects)
	if err != nil {
		return s.fail(c, err)
	}
	return c.JSON(fiber.Map{"total": total, "branches": entries})
}

func (s *Server) switchAll(c fiber.Ctx) error {
	var in struct{ Branch string }
	if err := c.Bind().JSON(&in); err != nil || strings.TrimSpace(in.Branch) == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "a branch name is required"})
	}
	if strings.HasPrefix(in.Branch, "-") {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid branch name"})
	}
	res, err := projects.SwitchAll(c.Context(), s.projects, in.Branch)
	if err != nil {
		return s.fail(c, err)
	}
	s.logger.Info("switch all", "branch", in.Branch, "projects", len(res))
	return c.JSON(fiber.Map{"results": res})
}

func (s *Server) pullAll(c fiber.Ctx) error {
	res, err := projects.PullAll(c.Context(), s.projects, s.settings)
	if err != nil {
		return s.fail(c, err)
	}
	s.logger.Info("pull all", "projects", len(res))
	return c.JSON(fiber.Map{"results": res})
}

// profileRepo looks up a project and its git profile. When the project has no
// valid profile it answers 409 profile_required itself and returns ok=false.
func (s *Server) profileRepo(c fiber.Ctx) (p projects.Project, repo *gitctl.Repo, ok bool, err error) {
	p, err = s.projects.Get(c.Params("id"))
	if err != nil {
		return p, nil, false, s.fail(c, err)
	}
	creds, found := s.settings.Credentials(p.GitProfile)
	if !found {
		return p, nil, false, c.Status(fiber.StatusConflict).JSON(fiber.Map{"error": p.Name + " has no git profile assigned", "code": codeProfileRequired})
	}
	return p, gitctl.New(p.Path).WithCredentials(creds), true, nil
}

func (s *Server) projectGit(c fiber.Ctx) error {
	repo, err := s.gitRepo(c)
	if err != nil {
		return s.fail(c, err)
	}
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	st, err := repo.Status(ctx)
	if err != nil {
		return c.JSON(fiber.Map{"error": "not a readable git repository"})
	}
	return c.JSON(st)
}

func (s *Server) projectRefs(c fiber.Ctx) error {
	repo, err := s.gitRepo(c)
	if err != nil {
		return s.fail(c, err)
	}
	refs, err := repo.Refs(c.Context())
	if err != nil {
		return s.failGit(c, err)
	}
	return c.JSON(refs)
}

// refParam is the ref query parameter, defaulting to the checked-out commit.
func refParam(c fiber.Ctx) string {
	if r := c.Query("ref"); r != "" {
		return r
	}
	return "HEAD"
}

const maxBlobBytes = 1 << 20 // larger files are shown truncated

// projectTree lists a directory at a ref. With commits=1 each entry also gets
// the last commit that touched it (first 100 entries only; it costs one git
// call each).
func (s *Server) projectTree(c fiber.Ctx) error {
	repo, err := s.gitRepo(c)
	if err != nil {
		return s.fail(c, err)
	}
	ref, dir := refParam(c), c.Query("path")
	ctx, cancel := context.WithTimeout(c.Context(), 20*time.Second)
	defer cancel()
	entries, err := repo.Tree(ctx, ref, dir)
	if err != nil {
		return s.failGit(c, err)
	}
	if c.Query("commits") == "1" {
		var wg sync.WaitGroup
		sem := make(chan struct{}, 8)
		for i := range entries {
			if i >= 100 {
				break
			}
			wg.Add(1)
			go func() {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()
				cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
				defer cancel()
				if ci, err := repo.LastCommit(cctx, ref, entries[i].Path); err == nil {
					entries[i].Commit = ci
				}
			}()
		}
		wg.Wait()
	}
	return c.JSON(fiber.Map{"ref": ref, "path": strings.Trim(dir, "/"), "entries": entries})
}

func (s *Server) projectBlob(c fiber.Ctx) error {
	repo, err := s.gitRepo(c)
	if err != nil {
		return s.fail(c, err)
	}
	ctx, cancel := context.WithTimeout(c.Context(), 20*time.Second)
	defer cancel()
	b, err := repo.ReadBlob(ctx, refParam(c), c.Query("path"), maxBlobBytes)
	if err != nil {
		return s.failGit(c, err)
	}
	return c.JSON(fiber.Map{"blob": b, "maxBytes": maxBlobBytes})
}

func (s *Server) projectChanges(c fiber.Ctx) error {
	repo, err := s.gitRepo(c)
	if err != nil {
		return s.fail(c, err)
	}
	ch, err := repo.Changes(c.Context())
	if err != nil {
		return s.failGit(c, err)
	}
	return c.JSON(fiber.Map{"changes": ch})
}

func (s *Server) commitProject(c fiber.Ctx) error {
	var in struct {
		Message string
		Paths   []string
	}
	if err := c.Bind().JSON(&in); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid JSON body"})
	}
	p, repo, ok, err := s.profileRepo(c)
	if !ok {
		return err
	}
	sha, err := repo.Commit(c.Context(), in.Message, in.Paths...)
	if err != nil {
		return s.failGit(c, err)
	}
	s.logger.Info("commit", "project", p.Name, "sha", sha)
	return c.JSON(fiber.Map{"sha": sha})
}

// mergeProject merges a local branch into the checked-out branch. On a
// conflict the merge is aborted and everything is left as it was.
func (s *Server) mergeProject(c fiber.Ctx) error {
	var in struct{ From string }
	if err := c.Bind().JSON(&in); err != nil || strings.TrimSpace(in.From) == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "a branch to merge is required"})
	}
	p, repo, ok, err := s.profileRepo(c)
	if !ok {
		return err
	}
	cur, err := repo.CurrentBranch(c.Context())
	if err != nil {
		return s.failGit(c, err)
	}
	if cur == "HEAD" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "HEAD is detached; switch to a branch before merging"})
	}
	if in.From == cur {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "cannot merge a branch into itself"})
	}
	if err := repo.Merge(c.Context(), cur, in.From); err != nil {
		return s.failGit(c, err)
	}
	s.logger.Info("merge", "project", p.Name, "from", in.From, "into", cur)
	return c.JSON(fiber.Map{"into": cur, "from": in.From})
}

// gitRepo looks up a project and returns its repo handle.
func (s *Server) gitRepo(c fiber.Ctx) (*gitctl.Repo, error) {
	p, err := s.projects.Get(c.Params("id"))
	if err != nil {
		return nil, err
	}
	return gitctl.New(p.Path), nil
}

// failGit reports a git failure with git's own message, since the user
// can act on it (dirty tree, diverged branch, unknown branch).
func (s *Server) failGit(c fiber.Ctx, err error) error {
	var ce *gitctl.CommandError
	switch {
	case errors.As(err, &ce):
		msg := ce.Stderr
		if msg == "" {
			msg = ce.Error()
		}
		return c.Status(fiber.StatusUnprocessableEntity).JSON(fiber.Map{"error": msg})
	case errors.Is(err, gitctl.ErrInvalidArg):
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	case errors.Is(err, gitctl.ErrNotFound):
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": err.Error()})
	case errors.Is(err, gitctl.ErrMergeConflict):
		return c.Status(fiber.StatusConflict).JSON(fiber.Map{"error": "A merge conflict occurred. The merge was aborted and the branch is back to how it was. Resolve the conflict manually.", "code": "merge_conflict"})
	case errors.Is(err, gitctl.ErrDirtyTree):
		return c.Status(fiber.StatusConflict).JSON(fiber.Map{"error": "The working tree has uncommitted changes. Commit or discard them first.", "code": "dirty_tree"})
	case errors.Is(err, gitctl.ErrNothingToCommit):
		return c.Status(fiber.StatusConflict).JSON(fiber.Map{"error": "There is nothing to commit.", "code": "nothing_to_commit"})
	}
	return s.fail(c, err)
}

func (s *Server) projectBranches(c fiber.Ctx) error {
	repo, err := s.gitRepo(c)
	if err != nil {
		return s.fail(c, err)
	}
	tips, err := repo.Branches(c.Context())
	if err != nil {
		return s.failGit(c, err)
	}
	names := make([]string, 0, len(tips))
	for n := range tips {
		names = append(names, n)
	}
	slices.Sort(names)
	cur, _ := repo.CurrentBranch(c.Context())
	return c.JSON(fiber.Map{"current": cur, "branches": names})
}

func (s *Server) switchBranch(c fiber.Ctx) error {
	repo, err := s.gitRepo(c)
	if err != nil {
		return s.fail(c, err)
	}
	var in struct {
		Branch string
		Create bool
	}
	if err := c.Bind().JSON(&in); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid JSON body"})
	}
	if err := repo.SwitchBranch(c.Context(), in.Branch, in.Create); err != nil {
		return s.failGit(c, err)
	}
	return c.JSON(fiber.Map{"branch": in.Branch})
}

func (s *Server) pullProject(c fiber.Ctx) error {
	p, err := s.projects.Get(c.Params("id"))
	if err != nil {
		return s.fail(c, err)
	}
	creds, ok := s.settings.Credentials(p.GitProfile)
	if !ok {
		return c.Status(fiber.StatusConflict).JSON(fiber.Map{"error": p.Name + " has no git profile assigned", "code": codeProfileRequired})
	}
	ctx, cancel := context.WithTimeout(c.Context(), 2*time.Minute)
	defer cancel()
	out, err := gitctl.New(p.Path).WithCredentials(creds).Pull(ctx)
	if err != nil {
		return s.failGit(c, err)
	}
	return c.JSON(fiber.Map{"output": out})
}

func (s *Server) pushProject(c fiber.Ctx) error {
	p, err := s.projects.Get(c.Params("id"))
	if err != nil {
		return s.fail(c, err)
	}
	creds, ok := s.settings.Credentials(p.GitProfile)
	if !ok {
		return c.Status(fiber.StatusConflict).JSON(fiber.Map{"error": p.Name + " has no git profile assigned", "code": codeProfileRequired})
	}
	ctx, cancel := context.WithTimeout(c.Context(), 2*time.Minute)
	defer cancel()
	out, err := gitctl.New(p.Path).WithCredentials(creds).Push(ctx)
	if err != nil {
		return s.failGit(c, err)
	}
	return c.JSON(fiber.Map{"output": out})
}

func (s *Server) listProjects(c fiber.Ctx) error {
	list, err := s.projects.List()
	if err != nil {
		return s.fail(c, err)
	}
	for i := range list {
		list[i] = s.withValidProfile(list[i])
	}
	return c.JSON(list)
}

func (s *Server) getProject(c fiber.Ctx) error {
	p, err := s.projects.Get(c.Params("id"))
	if err != nil {
		return s.fail(c, err)
	}
	return c.JSON(s.withValidProfile(p))
}

func (s *Server) addProject(c fiber.Ctx) error {
	var in struct{ Name, Path string }
	if err := c.Bind().JSON(&in); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid JSON body"})
	}
	p, err := s.projects.Add(in.Name, in.Path)
	if err != nil {
		return s.fail(c, err)
	}
	return c.Status(fiber.StatusCreated).JSON(p)
}

func (s *Server) removeProject(c fiber.Ctx) error {
	if err := s.projects.Remove(c.Params("id")); err != nil {
		return s.fail(c, err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}

func (s *Server) fail(c fiber.Ctx, err error) error {
	switch {
	case errors.Is(err, projects.ErrNotFound):
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": err.Error()})
	case errors.Is(err, projects.ErrInvalid), errors.Is(err, config.ErrInvalid):
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	s.logger.Error("request failed", "path", c.Path(), "err", err)
	return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "internal error"})
}
