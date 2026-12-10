# DevPal: Scope

A project assistant that runs beside your code. It works across many projects at once and can focus on a single one. First two feature areas: git operations and a CI/CD pipeline executor.

## Stack (mirrors Ntz)
- Backend: Go, Fiber v3, SQLite (modernc, no CGO), `log/slog`.
- Frontend: React 19 + react-router, built by `esbuild.js` with `esbuild-sass-plugin`, styled with `frontend/hologram.scss` copied from Ntz.
- Run modes: local (`make local-run`, tag `run_as_local`, config from `config/local`) and Docker (`docker compose up`, port 9010).
- Difference from Ntz: no `coretoolkit` dependency (it is private and needs a GitHub token to build). Config is a small JSON file plus `DEVPAL_*` env overrides.

## Current baseline
- Project registry (SQLite): `GET/POST /api/projects`, `GET/DELETE /api/projects/:id`.
- `GET /api/health`.
- UI shell: Dashboard, Projects, Project detail (stub), Pipelines (stub), Settings (stub).

## Planned features
### 1. Git (shell out to the `git` binary, one repo per project)
- Status, branches, log, diff, stage/commit, fetch/pull/push, checkout/create branch.
- Multi-project view: dirty/ahead/behind summary across all registered projects, bulk fetch.
- Single-project focus: full detail view for one repo.

### 2. Pipeline executor
- Pipeline definition: a `.devpal.yaml` in each repo (steps, commands, env, working dir, triggers).
- Runs: queued, executed in order, stdout/stderr streamed to the UI (SSE or WebSocket), exit codes and durations stored in SQLite.
- Triggers: manual first, then git hooks or polling for new commits.
- Run across multiple projects (e.g. "run tests everywhere").

## Planning
- Notes: one Markdown file per project, `docs/PROJECTPLAN.md` (preferred) or `PROJECTPLAN.md` in the project root. DevPal reads and writes it directly, so it is versioned with the code. Saves go through a temporary file and a rename. A save is refused when the file changed on disk after it was loaded, so edits made in an IDE are never overwritten silently.
- Tasks: title, description and status (open, in progress, completed, closed), stored in SQLite per project.
- Product principle: DevPal covers the simple, everyday actions so a large IDE is not needed for them. Advanced work stays in the IDE.

## Decisions needed
1. **Execution isolation.** Pipelines run arbitrary commands. Options: run directly on the host (simple, powerful, risky), or in per-step Docker containers (safer, requires Docker socket access). Recommendation: host execution first, with an explicit allow-list of project paths, container steps later.
2. **Docker and project access.** In Docker, projects must be bind-mounted, and git needs credentials (SSH agent or token). Recommendation: mount a workspace dir and an SSH agent socket.
3. **Auth.** The app can run commands and write to repos. Decided: single user, local. Bind to localhost by default and add a username and password.
4. **Pipeline file format.** Own YAML (recommended) versus reading GitHub Actions or GitLab CI files.
5. **Remote git hosts.** Decided: integrate, host-agnostic, GitHub and GitLab first (one interface, one backend per host).

## Proposed milestones
1. Baseline (done): registry, UI shell, local and Docker runs.
2. Git read-only: status/log/branches per project plus multi-project dashboard.
3. Git write operations.
4. Pipeline runner: manual runs, live logs, history.
5. Triggers, multi-project runs, optional container isolation.
