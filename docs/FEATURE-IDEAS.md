# DevPal: feature ideas

Candidate features, drawn from repeated developer tasks. This is a menu to pick from, not a committed plan.

## Evidence behind the list
Only some of this comes from published research. The rest comes from common developer practice, and the priorities are my judgement.

- **Context switching is a main cost.** Developers' work is highly fragmented, with frequent switches between activities ([Meyer et al., *The Work Life of Developers*](https://thomas-zimmermann.com/publications/files/meyer-tse-2018.pdf)). Developers on two or more projects spent on average 17% of their effort on cross-project interruptions ([study summary](https://www.researchgate.net/publication/317989659_Impact_of_task_switching_and_work_interruptions_on_software_development_processes)). Rebuilding the task context (files, apps, state) is the burden ([Detecting Developers' Task Switches](https://www.researchgate.net/publication/340687984_Detecting_Developers'_Task_Switches_and_Types)). This supports "resume where I left off" features.
- **Delivery metrics are standardised.** DORA defines four: deployment frequency, lead time for changes, change failure rate and failed-deployment recovery time ([dora.dev](https://dora.dev/guides/dora-metrics-four-keys/)). These fit the empty Statistics page.
- **Developers consolidate tools.** Tools like lazydocker put containers, logs and stats in one screen ([overview](https://www.x-cmd.com/install/lazydocker/)). Small tools like [portweave](https://github.com/gameweave/portweave) exist just to stop local port clashes between projects and git worktrees.
- **AI use is now common.** The 2025 Stack Overflow survey reports 79% of developers using AI tools, with trust falling ([retrospective](https://stackoverflow.blog/2026/10/01/a-look-back-before-we-look-forward-a-developer-survey-retrospective/)). The ideas below that depend on AI are optional.

## Decisions (from the project owner)
- **Purpose:** simple, everyday actions without opening a large IDE such as IntelliJ. Advanced work stays in the IDE. A feature that needs a lot of UI to do well (hunk staging, rebase, conflict resolution) is out of scope unless asked for. Those rows are marked *advanced* below.
- **Notes:** a Markdown file in the project, `docs/PROJECTPLAN.md`, with a root `PROJECTPLAN.md` also accepted. `docs/` wins when both exist. DevPal creates `docs/PROJECTPLAN.md` when neither exists. Done.
- **Git hosts:** GitHub and GitLab now, and the design must stay host-agnostic so more hosts (Azure DevOps, Bitbucket, others) can be added. Any host feature goes behind one interface with one backend per host, like `envctl`.
- **Users:** single user, local. A username and password will be added. Environment control targets the user's own machine first, then some remote targets through Docker and SSH/SFTP.

## What DevPal already has
Project registry and directory scan, git (status, branches, log, switch, pull, push, commit, merge, file browser), git profiles, environment control (local and SSH, VMware planned), a pipeline run history store, and the new notes and tasks.

## Ideas, grouped by area
Size: S is under a day, M is a few days, L is a week or more.

### 1. Resume and focus (reduces context switching)
| Idea | Why | Size |
|---|---|---|
| **"Where was I" card** per project: last branch, uncommitted changes, last commit, last pipeline result, in-progress tasks | Rebuilds context in one glance. Mostly joins data DevPal already has | S |
| **Link a task to a branch** and show the task on the branch switcher | Connects planning to git | S |
| **Branch name from task** ("create branch from task", e.g. `feature/12-title`) | Removes a repeated manual step | S |
| **Commit message prefill** from the linked task | Same | S |
| **Stash and restore on switch** (auto-stash with a note, offer to pop) | Switching branches with a dirty tree is a constant friction | M |
| **Time spent per task** (start and stop timer on "In progress") | Useful for timesheets, which you already fill in elsewhere | M |
| **Quick capture** (global shortcut to add a task or note to any project) | Keeps ideas from breaking focus | S |

### 2. Git and code review
| Idea | Why | Size |
|---|---|---|
| Diff viewer for working changes and between refs | The commit dialog lists changes but there is no diff yet | M |
| *Advanced:* Stage hunks or lines | Cleaner commits | L |
| Commit history graph and per-file history/blame | Core day-to-day questions: who changed this, when, why | M |
| Stash, amend last commit, revert, tag management | Simple, common operations still missing. Rebase and cherry-pick are *advanced*; leave them to the IDE | M each |
| *Advanced:* Merge conflict helper (list conflicted files, open each, mark resolved) | Today a conflict aborts the merge | L |
| Stale branch cleanup (merged or gone upstream), bulk delete | A frequent chore across many repos | S |
| Multi-repo "run this git command everywhere" (fetch, status, switch exist; add prune, tag) | Matches the "many projects at once" design | S |
| Pull/merge request list and CI status, behind a host-agnostic interface (GitHub and GitLab first, reusing the git profile that already stores the host) | Decision made, so this is unblocked | L |
| Pre-commit checks: secrets scan, large file, lint, in the commit dialog | Catches the mistakes that cost the most | M |
| Conventional-commit helper and changelog generation from commits | Removes release-note drudgery | M |

### 3. Build, test and deploy
| Idea | Why | Size |
|---|---|---|
| Pipeline executor with live logs (already milestone 4) | Foundation for most items here | L |
| **Detected commands**: read `Makefile`, `package.json` scripts, `go.mod`, `pom.xml` and offer them as buttons | Zero-config start, no `.devpal.yaml` needed | M |
| Re-run last failed step; run a single step | Saves repeating whole pipelines | S |
| Run tests on commit (the monitor already detects commits) | Immediate feedback | M |
| Test and coverage results parsing (JUnit XML, `go test -json`) with trend | Makes pass/fail history useful | M |
| **DORA metrics** on the Statistics page: deploys per period, lead time, failure rate, recovery time | Standard, and the page is empty. Needs a "deployment" event recorded by pipelines | M |
| Deployment targets (per project, per environment) with a deploy history and one-click rollback to a previous version | Common repeated task | L |
| Release checklist per project (tag, build, deploy, notes) | A repeatable template, ties to tasks | S |
| Dependency update check and vulnerability scan (`npm audit`, `govulncheck`, `pip-audit`) | Your Makefile already runs these by hand | M |

### 4. Environments, containers and VMs
| Idea | Why | Size |
|---|---|---|
| Docker / Compose view per project: containers, status, start, stop, restart, logs, stats | The lazydocker case, scoped to the project | M |
| VM list with power and snapshots (VMware, per `ENVIRONMENTS.md`) | Already planned | M |
| **Environment profiles**: named sets of VMs and containers to bring up together ("start my work stack") | One click replaces a morning routine | M |
| **Port registry**: show what listens where, flag clashes between projects | Clashing local ports is a known annoyance | M |
| Health checks and uptime for configured URLs | Cheap and useful | S |
| Disk usage and cleanup (images, volumes, build caches, `node_modules`, Go cache) | Disks fill up quietly | M |
| Tool and runtime version check per project (Go, Node, Java, Docker) against what the repo expects (`.nvmrc`, `go.mod`) | Catches "works on my machine" early | M |

### 5. Config, secrets and data
| Idea | Why | Size |
|---|---|---|
| `.env` manager: compare `.env` to `.env.example`, flag missing keys, mask values | A constant setup chore | S |
| Encrypted per-project secrets store (reuse the existing `crypt` package) | Keeps tokens out of files | M |
| Saved connections and queries for databases, plus a read-only query runner | Frequent need, but a security surface; do later | L |
| Local mock/stub servers and saved HTTP requests (your Postman usage suggests demand) | Replaces a separate app for simple cases | L |
| Log viewer with search and highlight (the code viewer already highlights logs) | Pairs with the log files you collect | M |
| Base64, JWT decode, JSON/XML pretty-print, hash, UUID, timestamp conversion | Small, constant daily utilities | S |

### 6. Planning and knowledge (extends the new feature)
| Idea | Why | Size |
|---|---|---|
| Edit a task's title and description in the UI (API supports it already) | Gap in the first run | S |
| Task priority, due date, labels; filter and sort the list | Natural next step. Add only the fields you use | S |
| Markdown tables and images in notes | Gaps in the first renderer | S |
| ~~Notes as a file in the repo~~ | Done: `docs/PROJECTPLAN.md` | - |
| Scan code for `TODO` and `FIXME` and offer to turn them into tasks | Surfaces forgotten work | S |
| Architecture decision records (ADR) template | Lightweight, repeatable | S |
| Per-project README / runbook checklist ("how to run, test, deploy") | Cuts onboarding and return-from-leave time | S |
| Import or sync tasks with Jira (you use Atlassian tools) | Avoids double entry; needs scoping | L |

### 7. Cross-cutting
| Idea | Why | Size |
|---|---|---|
| Global search across projects (files, notes, tasks, commits) | Many-projects design makes this valuable | M |
| Command palette and keyboard shortcuts | Speed | M |
| Notifications (pipeline finished, upstream changed) via ntfy (you already have `ntfy-notify.sh`) | Lets long runs go unwatched | S |
| Automation rules ("when pipeline fails, create a task") | Powerful, but design after pipelines exist | L |
| Username and password login (planned by the owner); hash the password, set a session cookie, keep the default bind on localhost | Needed before pipelines and environment control run commands | S |
| Export/backup of the SQLite data | Notes and tasks now live there | S |
| Optional AI helpers: summarise a diff, draft a commit message, explain a failed log | Only if you want it; trust in AI output is mixed | M |

## Suggested next picks
Re-ranked for "simple actions, no large IDE".
1. **Diff viewer** for working changes and between refs. It is the biggest gap in the everyday git loop.
2. **"Where was I" card and task-to-branch links.** Small, built on what exists, aimed at the best-supported cost (context switching).
3. **Stale branch cleanup, stash, amend last commit.** Simple actions that otherwise send you to the IDE.
4. **Login (username and password).** Do this before the pipeline executor and environment control, since both run commands.
5. **Detected commands plus the pipeline executor,** then DORA metrics on the Statistics page.
6. **Docker/Compose view and environment profiles** for the local machine, then SSH/SFTP and remote Docker targets.
7. **Task editing, priority and filters** to finish the planning feature.

## Still open
- Which git host features matter first: pull request list, CI status, or issue links?
- Should task data also move into the project (for example a task list inside `PROJECTPLAN.md`) so it is versioned with the notes, or stay in DevPal's database?
