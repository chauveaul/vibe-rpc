# Commands

`vibe-rpc` with no command opens the terminal UI (tabs: Now, Today, Week, Streak, Lifetime, Cost,
Code). `vibe-rpc <command> --help` lists every flag of a command.

## Start

| Command | What it does |
| --- | --- |
| `vibe-rpc setup` (alias `install`) | Pick agents, add hooks, scan history and start the daemon. Flags: `--agents antigravity,claude,opencode,codex,copilot,jcode` (or `all`), `--no-autostart`, `--no-claude`, `--no-opencode`, `--no-codex`, `--no-copilot`, `--no-jcode` |
| `vibe-rpc settings` | Open the settings editor in your browser |
| `vibe-rpc upgrade` (alias `update`) | Update to the latest release. `--check` only checks; `--force` reinstalls |
| `vibe-rpc uninstall` | Stop the daemon and remove hooks, status lines, MCP entry and autostart; keeps your stats |
| `vibe-rpc completion <shell>` | Shell completion scripts |

## Discord

| Command | What it does |
| --- | --- |
| `vibe-rpc status` | Daemon state and what Discord shows right now. `--dump` prints raw state, variables and activity as JSON |
| `vibe-rpc preview` | Render every status card with your config and stats |
| `vibe-rpc private [on\|off\|name-only\|status]` | Hide the current repository on Discord, or show only its name |
| `vibe-rpc pause [30m\|2h\|off\|status]` | Hide your Discord status for a while (`resume` and `unpause` are aliases) |
| `vibe-rpc vars` | Template variables and their live values ([reference](template-variables.md)) |

## Stats

| Command | What it does |
| --- | --- |
| `vibe-rpc today` | Today's time, tokens and cost |
| `vibe-rpc week` | The last 7 days, one line each. `--compare` compares with the 7 days before |
| `vibe-rpc projects [name]` | Projects by active time, or one in detail. `--limit 15` |
| `vibe-rpc recap [today\|yesterday\|week\|Nd]` | A standup summary, yesterday by default, as Markdown or `--json` |
| `vibe-rpc insights` | Peak hour, best day, streaks and hotspots |
| `vibe-rpc export` | All your stats as JSON, or days as CSV with `--csv`. `--out <file>` |

## Share

| Command | What it does |
| --- | --- |
| `vibe-rpc serve` | Open the dashboard (`http://127.0.0.1:47475`). `--port`, `--no-open` |
| `vibe-rpc wrapped` | Your stats as a slide-by-slide story |
| `vibe-rpc statcards [badge\|card\|calendar\|session-card]` | Badges, cards and heatmaps as SVG, or PNG with `--png`. `--metric hours\|tokens\|streak\|cost\|sessions\|lines`, `--scale 1-4`, `--out` |
| `vibe-rpc readme-sync [setup <owner/repo>\|status\|off]` | Render PNG cards and push them to an orphan branch (`vibe-rpc-stats`) of a GitHub repository, for a profile README. The daemon re-syncs every `--interval` minutes (default 60). `--cards activity,card`, `--dry-run`, `--force` |
| `vibe-rpc statusline` | One-line status for tmux, prompts and agents. `--template '{project} · {todayHours}'`; `--format waybar [--watch]` prints JSON for waybar and noren ([Ecosystem](ecosystem.md)) |
| `vibe-rpc assets export [dir]` | Save the built-in Antigravity status GIFs, to upload to your own Discord application |

## Extras

| Command | What it does |
| --- | --- |
| `vibe-rpc notch [on\|off\|install\|move <edge> [offset]]` | Turn VibeNotch on or off, install it, or move it on Linux ([VibeNotch](vibenotch.md)) |
| `vibe-rpc mobile [pair\|status\|rotate-token\|off]` | Pair and manage the Android app. `--port`, `--host` ([Android app](android.md)) |
| `vibe-rpc mcp [install\|uninstall]` | Run the MCP server on stdio, or register it with Antigravity |

## Daemon

| Command | What it does |
| --- | --- |
| `vibe-rpc start` / `stop` / `restart` | Control the background daemon |
| `vibe-rpc logs` (aliases `tail`, `log`) | The latest daemon log lines. `-n 40` |

## Fix

| Command | What it does |
| --- | --- |
| `vibe-rpc doctor` | Check hooks, config, daemon and Discord. `--fix` repairs what it can ([Troubleshooting](troubleshooting.md)) |
| `vibe-rpc scan` (alias `rescan`) | Re-read transcripts into your stats, incrementally. `--force` re-parses everything |
| `vibe-rpc backfill <dir>` | Import transcripts from an archive folder |

## Internal

These are hidden from the help screen: `vibe-rpc hook <event> --source <agent>` (what the agents'
hooks run), `vibe-rpc daemon` (the daemon in the foreground) and `vibe-rpc notch-feed` (the JSON
lines VibeNotch reads, [ADR 0002](adr/0002-notch-feed.md)).
