# PMAI

**AI-powered Product Manager CLI and Discord bot, written in Go.**

PMAI is a multi-project product management tool for the terminal. It keeps projects, tasks, sprints, team members, risks, decisions, milestones and check-ins in a local SQLite database, and uses Google Gemini to generate PRDs, break features down into tasks, estimate, prioritize, plan sprints and write status reports. An optional Discord bot acts as an autonomous PM for a team: it sends standups, deadline reminders and follow-ups by DM and reports to the project lead.

> Note: the Discord bot's slash commands and messages, and much of the AI-generated text, are in Spanish.

## Features

All commands work on the **active project** (`pmai project switch <name>`).

| Command | What it does |
|---|---|
| `project` (`p`) | `create`, `list [--all]`, `switch`, `info`, `archive`, `delete`, `link <owner/repo>` |
| `task` (`t`) | `create`, `list`, `show`, `update`, `move <id> <status>`, `delete`, `block`/`unblock --by <id>`, `timer-start`/`timer-stop`. Tasks have priority, complexity, story points, labels, assignee, sprint, due date and completion criteria |
| `sprint` (`s`) | `create`, `list`, `start`, `complete`, `assign <task> <sprint>`, `board` (kanban view) |
| `team` | `add` (role, skill level, response pattern), `list`, `remove`, `schedule` (timezone, hours, work days), `dayoff`, `availability`, `workload`, `discord --id` |
| `milestone` (`ms`) | `create [--target]`, `list`, `complete` |
| `risk` | Risk register: `add` (impact, likelihood, mitigation, owner), `list [--all]`, `resolve` |
| `decision` (`dec`) | Decision log: `add` (context, decision, who decided), `list` |
| `checkin` (`ci`) | AI-scheduled check-in meetings: `list`, `show`, `complete [--notes]`, `cancel` |
| `dashboard` (`dash`, `d`) | Project overview in the terminal |
| `ai` | Gemini commands: `prd`, `breakdown`, `prioritize`, `report`, `risk-assess`, `standup`, `assign <task>`, `estimate <task>`, `plan-sprint` |
| `chat` | Interactive AI PM chat with project context (`/help`, `/status`, `/board`, `/team`, `/tasks`, `/workload`, `/risks`, `/quit`) |
| `sync` | Pulls the last 30 commits of the linked GitHub repo (via the `gh` CLI). `fixes/closes/resolves/completes #N` marks task N as done. A `#N` reference in a `feat`/`wip`/`impl` commit moves it to in progress |
| `coordinate` (`coord`) | One coordination cycle: GitHub sync, team follow-ups and check-in scheduling |
| `daemon` | Runs `coordinate` on an interval (`--interval`, default 4h) |
| `serve` | Web dashboard (`--port`, default 8080; `--host`, default `0.0.0.0`) |
| `simulate` | End-to-end demo with a fictional team (see the warning below) |
| `bot` | Autonomous PM Discord bot (only in builds with the `discord` tag) |

### Discord bot

With a `discord` build, `pmai bot` connects to Discord and:

- registers these slash commands: `/estado` (dashboard), `/tareas` (task list, filtered by status), `/tablero` (board), `/equipo` (team), `/crear-tarea`, `/mover-tarea`, `/carga` (workload), `/pm` (planning mode with the AI by DM, project lead only) and `/salir`;
- replies to @mentions and DMs using Gemini, and can check images sent as proof of completion;
- runs a schedule: every 30 minutes it checks deadlines and follow-ups. It also sends a morning standup DM to each member, an evening report to the project lead and a weekly performance review on Monday mornings;
- keeps its schedule state in the database, so it survives restarts.

## Architecture

```
main.go
cmd/                  Cobra commands (one file per command group)
internal/ai/          Gemini client (gemini-2.5-flash): prompts, chat sessions, multimodal input, retries on 429
internal/store/       SQLite store (modernc.org/sqlite, pure Go): schema, migrations, queries
internal/models/      Domain types (projects, tasks, sprints, members, risks, ...)
internal/config/      ~/.pmai/config.json (active project)
internal/discord/     Discord bot (discordgo), built only with -tags discord
internal/web/         Web dashboard (net/http with embedded HTML templates)
```

- **CLI:** [Cobra](https://github.com/spf13/cobra). On each run the root command loads `.env` (via godotenv), opens the store and reads the config.
- **AI:** [google/generative-ai-go](https://github.com/google/generative-ai-go) with `gemini-2.5-flash`.
- **Store:** a single SQLite database at `~/.pmai/pmai.db`, created and migrated on first run.
- **Discord:** [discordgo](https://github.com/bwmarrin/discordgo). It is behind the `discord` build tag, so a default build has no Discord dependency at runtime.
- **GitHub:** `sync` and `simulate` use the [`gh`](https://cli.github.com/) CLI, so `gh` must be installed and logged in.

## Installation

Requires Go 1.25+.

```bash
git clone https://github.com/carrerahaus/pmai.git
cd pmai

# Default build (CLI, AI, web dashboard)
make build            # or: go build -o pmai .

# Build with the Discord bot
go build -tags discord -o pmai .

# Install to $GOPATH/bin (or ~/go/bin)
make install
```

Other targets: `make run` (runs `go run .`) and `make clean`.

## Configuration

Copy `.env.example` to `.env` in the working directory, or export the variables in your shell:

| Variable | Used by | Purpose |
|---|---|---|
| `GEMINI_API_KEY` | `ai`, `chat`, `coordinate`, `simulate`, `bot` | Google Gemini API key |
| `DISCORD_BOT_TOKEN` | `bot` | Discord bot token (required for the bot) |
| `DISCORD_GUILD_ID` | `bot` | Server where slash commands are registered |
| `DISCORD_CHANNEL_ID` | `bot` | Channel for notifications |
| `DISCORD_BOSS_ID` | `bot` | Discord user ID of the project lead, who gets reports and escalations |
| `DISCORD_ALLOWED_MEMBERS` | `bot` | Optional comma-separated list of Discord user IDs allowed to use the bot |

`.env.example` only contains `GEMINI_API_KEY`. The Discord variables are read by `cmd/bot.go`. Never commit your `.env`.

Data lives in `~/.pmai/`: `pmai.db` holds the data and `config.json` stores the active project.

## Usage

```bash
# Create and select a project
pmai project create "Acme" -d "Customer portal rewrite"
pmai project switch Acme
pmai project link acme/portal

# Team
pmai team add "Ana" --role backend --skill senior
pmai team schedule "Ana" --timezone America/Mexico_City --start 09:00 --end 18:00

# Tasks and sprints
pmai task create "Login API" -p high -c moderate -e 5 -a Ana --due 2026-12-20 --criteria "PR merged"
pmai sprint create "Sprint 1" -g "Auth MVP" --start 2026-12-14 --end 2026-12-25
pmai sprint assign 1 1
pmai sprint start 1
pmai sprint board

# AI
pmai ai prd "Passwordless login with magic links"
pmai ai breakdown "Magic link login"
pmai ai estimate 1
pmai ai plan-sprint
pmai chat

# Tracking
pmai risk add "Email provider rate limits" --impact high --likelihood medium -m "Add queue"
pmai decision add "Use magic links" -c "Reduce password resets" -d "Ship magic links first" -b Ana
pmai milestone create "Beta" -t 2027-01-15
pmai sync
pmai dashboard

# Web dashboard and Discord bot
pmai serve --port 8080
pmai bot              # requires a -tags discord build
```

### About `simulate`

`pmai simulate` runs a scripted demo of a fictional project ("Luna") with an invented team. It **writes to your local database** (it replaces any existing "Luna" project). It also **deletes and recreates a private GitHub repo** called `carrerahaus/luna-test-project` through `gh`. This only works with access to that organization; outside it, the repo step fails and is skipped. Review `cmd/simulate.go` before running it.

### Security notes

- The web dashboard has **no authentication** and binds to `0.0.0.0` by default. Use `--host 127.0.0.1`, or put it behind your own auth, on any network you don't trust.

## Project status

Experimental and in active development as an internal tool. There are no tests or releases yet, and the CLI surface may change.
