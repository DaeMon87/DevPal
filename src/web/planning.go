package web

import (
	"errors"
	"strconv"

	"github.com/gofiber/fiber/v3"

	"github.com/craiga/devpal/src/planning"
	"github.com/craiga/devpal/src/projects"
)

// planProject returns the project, or answers 404 itself and returns ok=false.
func (s *Server) planProject(c fiber.Ctx) (projects.Project, bool, error) {
	p, err := s.projects.Get(c.Params("id"))
	if err != nil {
		return p, false, s.fail(c, err)
	}
	return p, true, nil
}

func (s *Server) failPlan(c fiber.Ctx, err error) error {
	switch {
	case errors.Is(err, planning.ErrNotFound):
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": err.Error()})
	case errors.Is(err, planning.ErrConflict):
		return c.Status(fiber.StatusConflict).JSON(fiber.Map{"error": "The notes file was changed outside DevPal since you opened it. Reload it to see the latest version.", "code": "notes_changed"})
	case errors.Is(err, planning.ErrInvalid):
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return s.fail(c, err)
}

// getNotes returns the project's notes file (docs/PROJECTPLAN.md, or PROJECTPLAN.md in the project root).
func (s *Server) getNotes(c fiber.Ctx) error {
	p, ok, err := s.planProject(c)
	if !ok {
		return err
	}
	n, err := planning.ReadNotes(p.Path)
	if err != nil {
		return s.failPlan(c, err)
	}
	return c.JSON(n)
}

// putNotes writes the notes file. "version" is optional; when sent, the save fails with 409 if the file
// changed since that version was read.
func (s *Server) putNotes(c fiber.Ctx) error {
	p, ok, err := s.planProject(c)
	if !ok {
		return err
	}
	var in struct {
		Content *string `json:"content"`
		Version *string `json:"version"`
	}
	if err := c.Bind().JSON(&in); err != nil || in.Content == nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "content is required"})
	}
	n, err := planning.WriteNotes(p.Path, *in.Content, in.Version)
	if err != nil {
		return s.failPlan(c, err)
	}
	s.logger.Info("notes saved", "project", p.Name, "path", n.Path)
	return c.JSON(n)
}

// listTasks returns a project's tasks, newest first. ?limit=N returns only the
// newest N; "total" is always the full count.
func (s *Server) listTasks(c fiber.Ctx) error {
	p, ok, err := s.planProject(c)
	if !ok {
		return err
	}
	limit := 0
	if v := c.Query("limit"); v != "" {
		if limit, err = strconv.Atoi(v); err != nil || limit < 0 {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "limit must be a non-negative number"})
		}
	}
	tasks, total, err := s.plan.Tasks(p.ID, limit)
	if err != nil {
		return s.fail(c, err)
	}
	return c.JSON(fiber.Map{"tasks": tasks, "total": total})
}

func (s *Server) addTask(c fiber.Ctx) error {
	p, ok, err := s.planProject(c)
	if !ok {
		return err
	}
	var in struct{ Title, Description string }
	if err := c.Bind().JSON(&in); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid JSON body"})
	}
	t, err := s.plan.AddTask(p.ID, in.Title, in.Description)
	if err != nil {
		return s.failPlan(c, err)
	}
	return c.Status(fiber.StatusCreated).JSON(t)
}

func taskID(c fiber.Ctx) (int64, bool) {
	n, err := strconv.ParseInt(c.Params("taskId"), 10, 64)
	return n, err == nil
}

func (s *Server) updateTask(c fiber.Ctx) error {
	p, ok, err := s.planProject(c)
	if !ok {
		return err
	}
	tid, valid := taskID(c)
	var in planning.TaskUpdate
	if !valid || c.Bind().JSON(&in) != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid task or JSON body"})
	}
	t, err := s.plan.UpdateTask(p.ID, tid, in)
	if err != nil {
		return s.failPlan(c, err)
	}
	return c.JSON(t)
}

func (s *Server) deleteTask(c fiber.Ctx) error {
	p, ok, err := s.planProject(c)
	if !ok {
		return err
	}
	tid, valid := taskID(c)
	if !valid {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid task"})
	}
	if err := s.plan.DeleteTask(p.ID, tid); err != nil {
		return s.failPlan(c, err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}
