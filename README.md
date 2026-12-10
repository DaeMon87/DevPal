# DevPal

A local assistant for software developers. It handles the simple, everyday project actions (git, planning, and later builds and environments) so you don't need to open a large IDE for them. Advanced work stays in your IDE.

DevPal runs on your own machine as a single-user web app. It works across many projects at once and can focus on one.

> **Status:** early development. There is no login yet, so keep it on localhost.

## Features

| Area | What works today |
|---|---|
| **Projects** | Registry of local repositories, found by scanning the directories you configure. Clone a repository into a configured directory. |
| **Git** | Per project: status, branches, switch or create a branch, pull, push, commit, merge. A file browser with syntax highlighting at any branch, tag or commit. Across all projects: status summary, switch every project to a branch, pull every project. |
| **Git profiles** | Several named profiles (host, username, token, author identity), so GitHub, GitLab or other hosts can be used side by side. Tokens are stored encrypted. Each project picks its profile. |
| **Plan** | Per project notes and a task list. Notes are Markdown in `docs/PROJECTPLAN.md` (or `PROJECTPLAN.md` in the project root). Tasks have a title, description and status (open, in progress, completed, closed). The project screen shows the 3 latest tasks. |
| **Commit monitor** | Watches registered projects and logs when a new commit appears. |
| **Pipelines, Statistics** | Placeholder pages. Not implemented yet. |
| **Environments** | The page keeps a list of environments in your browser's local storage. It doesn't control anything yet. The backend package `src/envctl` already runs commands and transfers files locally and over SSH/SFTP, and isn't connected to the UI yet. |

See [`docs/SCOPE.md`](docs/SCOPE.md) for the design and milestones, [`docs/FEATURE-IDEAS.md`](docs/FEATURE-IDEAS.md) for candidate features, and [`docs/ENVIRONMENTS.md`](docs/ENVIRONMENTS.md) for environment and VM control notes.

## Notes and tasks

- **Notes** are a plain file in the project, so they are versioned with your code. DevPal prefers `docs/PROJECTPLAN.md`, accepts `PROJECTPLAN.md` in the root, and creates `docs/PROJECTPLAN.md` when neither exists. Saving a file that changed on disk since you opened it is refused, so edits made in an IDE are never overwritten.
- **Tasks** are stored in DevPal's SQLite database, not in the repository.
- Notes render as Markdown: headings, emphasis, code blocks, links, quotes, lists and task lists. Tables and images aren't supported yet.

## Requirements

- `git` on the machine that runs DevPal.
- To run from source: Go 1.26 or newer, and Node.js 24 (the version the Dockerfile uses) with npm.
- To run in Docker: Docker with Compose.

## Run locally

```bash
make frontend-install   # npm ci
make local-run          # builds the frontend and the Go binary, then starts DevPal
```

The local build reads its configuration from `config/local/EnvironmentalConfig.json` and stores data in `./data/devpal.db`. The default port is `8080`.

## Run with Docker

```bash
docker compose up --build
```

Then open <http://localhost:9010>.

- The container runs as your user so git accepts the mounted repositories. If your user and group IDs aren't 1000, set `DEVPAL_UID` and `DEVPAL_GID`.
- `compose.yaml` mounts a host directory of projects. Edit that line to point at your own projects, then add the container path under **Source Directories** in Settings.
- Data and settings (including the encrypted git tokens and their key) live in the `devpal-data` volume.

## Configuration

DevPal reads `EnvironmentalConfig.json` (see [`config/EnvironmentalConfig.example.json`](config/EnvironmentalConfig.example.json)). Most settings are edited in the **Settings** screen: source directories, git profiles and the log level.

| Setting | Environment variable | Default |
|---|---|---|
| Port | `DEVPAL_PORT` | `8080` |
| Log level | `DEVPAL_LOG_LEVEL` | `INFO` |
| SQLite path | `DEVPAL_SQLITE_PATH` | `./data/devpal.db` |
| Source directories | `DEVPAL_WORK_DIRS` | none |
| Config directory | `DEVPAL_CONFIG_DIR` | `./config` (`./config/local` for local builds) |

## Development

```bash
make test             # Go tests
npm test              # frontend tests (syntax highlighting, Markdown parser)
npm run typecheck     # TypeScript
make audit            # gofmt, vet, staticcheck, govulncheck, race tests, npm audit
make help             # all targets
```

**Stack:** Go with Fiber v3, SQLite (pure Go, no CGO) and `log/slog` on the backend. React 19 with react-router on the frontend, built by esbuild.

```
src/            Go packages: web (REST API), gitctl, projects, planning, pipelines,
                settings, config, crypt, envctl, monitor, toolcheck
frontend/       React app (pages, components, lib, styles)
views/          HTML shell served for every frontend route
config/         Example and local configuration
docs/           Design notes
tests/          Frontend tests
```

## Security

DevPal can run `git` against your repositories and write files in them, and it will run pipeline and environment commands. Until login is added:

- Don't expose it beyond localhost.
- Keep it off shared or public networks.

Git tokens are encrypted with a key kept next to the configuration. Don't commit `config/devpal.key` or `config/local/devpal.key`. The repository's `.gitignore` already excludes them.

## License

No license has been chosen yet.
