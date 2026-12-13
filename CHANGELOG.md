# Changelog

vibe-rpc's releases, newest first. Generated with [git-cliff](https://git-cliff.org) from the
commit history (`git cliff -o CHANGELOG.md`).

## 2.11.2 (2026-12-13)

### Features

- Antigravity: no premature "finished" or false permission alerts
  - Stop: Antigravity's loop also stops while commands it sent to the background run (fullyIdle false) and resumes the same prompt when they finish. Only a fully idle stop is a finished turn now; a cancel or an error isn't one either.
  - Permission alerts: PreToolUse fires before the CLI decides whether a call needs the user (auto mode runs a safety classifier first), so the 2s timing heuristic flagged commands that then ran on their own. For CLI sessions, read the CLI's own log instead: alert from its "Surfacing tool confirmation" line until the answer. This also catches MCP tool prompts. Desktop app sessions, which keep no such log, still use the heuristic.

## 2.11.1 (2026-12-13)

### VibeNotch

- VibeNotch: concentric corner radii

## 2.11.0 (2026-12-13)

### VibeNotch

- VibeNotch visual refresh, noren/makiwm integration, Waybar statusline
  - VibeNotch: rounded islands with a veil fill, thin outline and monospace numbers; Auto (noren palette and font) or Monochrome look, set in Settings → VibeNotch (notch.theme). Follows Increase Contrast and Reduce Motion.
  - Compact live ears (60pt), smaller activity bars, and an "1h23" timer past an hour so it no longer overflows the ear.
  - noren: recolors from its @define-color palette and fits inside its notch-margin. makiwm: alerts focus the agent's window, waiting agents mark it urgent, and the notch hides during Overview.
  - `vibe-rpc statusline --format waybar [--watch]` prints JSON for Waybar/noren custom modules.

### Android

- Android: fix boot crash from dataSync FGS on Android 15+ (use specialUse, fail gracefully)
- Android: enlarge heatmap widget cells to fill widget, dynamic month title

## 2.10.0 (2026-12-05)

### Features

- Add readme-sync CLI and daemon auto-sync for GitHub README heatmaps
- Read Antigravity limits from jcode's model cache

### Fixes

- Fix jcode usage overcount, hook races, and idle status during long tools
  - Scanner: derive fresh input from prompt_tokens (input_tokens often already includes cache reads), and stop counting tool results, image placeholders and todo auto-pokes as user prompts. jcode cache entries are re-parsed.
  - Hooks: a SessionStart racing jcode's turn_start merges instead of wiping the turn; out-of-order Stop/PostToolUse no longer idle a newer turn or reopen a session that just ended.
  - A tool still running keeps the session working (up to 5 min) instead of showing idle after the idle threshold.

## 2.9.0 (2026-12-04)

### Features

- Add command confirmation alerts and universal dual-wielding

## 2.8.3 (2026-12-04)

### Fixes

- Fix jcode Discord app name and standalone source handling

## 2.8.2 (2026-12-02)

### Features

- Add Last 12 Months activity heatmap widget and mobile API data

## 2.8.1 (2026-12-02)

### Fixes

- Fix vibe-rpc mobile pair/rotate/off SaveDiff argument order

## 2.8.0 (2026-12-02)

### Features

- Harden privacy and add direct-PC Android companion app with widgets

## 2.7.0 (2026-12-02)

### Features

- Track jcode as a sixth agent with live Claude usage limits

## 2.6.0 (2026-11-29)

### VibeNotch

- Bring VibeNotch to Linux, docked to any screen edge
  - linux/vibenotch/vibenotch.py ports the macOS app to Python + GTK 3: the same hidden / live / expanded / alert / banner states, limit, reset and finished logic, spring animations and look, drawn with cairo. It uses gtk-layer-shell on Wayland compositors that have it and an X11 overlay elsewhere (XWayland on GNOME). Drag it along or onto any edge; on the left and right edges it turns vertical. The right-click menu, Settings and `vibe-rpc notch move <edge> [offset]` move it too. Alert clicks focus the agent's window on Hyprland, Sway, niri, KDE (kdotool) and X11 (xdotool/wmctrl). logind and the screensaver hold limit-reset banners while asleep or locked.
  - The script is embedded in the binary (go:embed) and written to ~/.vibe-rpc/notch on launch, so it always matches the binary. internal/notch launches it detached, finds the display when the daemon started from systemd before the desktop, checks for PyGObject and GTK, and relaunches it after upgrades. The daemon logs a failed launch once.
  - Config gains notch.edge and notch.offset, sent in the notch feed. proc.HostApp finds the owning terminal or editor on Linux.
  - Nix installs a wrapped libexec/vibe-rpc/vibenotch with its own Python, GTK and gtk-layer-shell; the AUR package lists them as optdepends. CI checks the script compiles.

## 2.5.0 (2026-11-28)

### Features

- OpenCode: install a plugin that loads on OpenCode 2.x
  - announces a session on first activity, since plugins load in the background and can miss session.created (opencode run, resumed sessions)
  - sends hook calls one at a time, in order, so a late SessionStart can't reset state an earlier UserPromptSubmit wrote
  - reports failed tool calls as PostToolUseFailure
- Save the Codex tracking choice during setup
- Track GitHub Copilot CLI as a fifth agent
  - Live: `vibe-rpc setup` writes vibe-rpc's own hooks file, $COPILOT_HOME/hooks/vibe-rpc.json (default ~/.copilot), using PascalCase events so Copilot sends the snake_case payload the hook already reads. Every command swallows its exit status (Copilot fails closed on a non-zero preToolUse hook) and prints {}, so it never approves or blocks a tool call. Only permission and input notifications raise the notch; ask_user shows as a question. Uninstall deletes the file and nothing else.
  - History: session-state/<id>/events.jsonl is parsed per file with the existing cache: prompts, tools (minus report_intent), bash commands and ships, edit/create/apply_patch files and line counts, subagents and active time. Output tokens come from each assistant.message; input and cache tokens from session.shutdown's per-model metrics (inputTokens includes cache reads). Cost stays $0: Copilot bills premium requests. Older sessions without a cwd infer the project from tool paths.
  - Copilot joins config (sources, Show on Discord, status assets), detection, setup (--agents …copilot, --no-copilot), session listing, presence, the dashboard, TUI, PNG cards, Settings (Agents table and GIF picker), VibeNotch (slate airplane tile) and the README. New blue paper-plane status GIFs; only copilot-* files were rendered.

### Fixes

- Isolate the notch feed test from the machine's Claude usage

### Docs

- Document VibeNotch limit-reset notifications in README

## 2.4.5 (2026-11-28)

### VibeNotch

- VibeNotch: notify when usage limits reset (including after wake)

## 2.4.4 (2026-11-27)

### Fixes

- Keep Claude Code usage limits fresh during subagents and merge ~/.claude.json cache
  - Add refreshInterval (30s default, preserving user overrides) to Claude Code's vibe-rpc statusLine and upgrade existing installs via RepairStatusLines
  - Merge Claude Code's ~/.claude.json cachedUsageUtilization (mtime+size cached) in limits.Load() so /usage and background cache refreshes show up immediately
  - Merge 5h/7d windows monotonically within the same resets_at window so idle sessions ticking refreshInterval cannot regress newer readings, while still resetting cleanly on window rollover
  - Bump Nix package version to 2.4.4

## 2.4.3 (2026-11-27)

### Fixes

- Don't label Codex and OpenCode sessions as Gemini

### VibeNotch

- VibeNotch: short banner when an agent finishes a turn
  - hook: Stop on a busy session records lastStop and lastTurnMs (StopFailure and repeated Stops don't count).
  - notch feed: `finished` lists turns from the last minute.
  - VibeNotch: optional `finished` decoding, `--preview finished`.

## 2.4.2 (2026-11-27)

### Packaging and releases

- Add Nix and AUR packaging, ship VibeNotch with Homebrew, new help screen
  - Nix flake (nix/package.nix): builds from source with tests and shell completions; CI builds it on Linux and macOS, and the release refuses to publish when its version doesn't match the tag.
  - AUR package vibe-rpc-bin rendered from release checksums (scripts/aur-pkgbuild.sh); published on release once AUR_KEY is set.
  - Homebrew formula ships VibeNotch.app on macOS, so brew upgrade updates it with vibe-rpc. The tap is now published after the VibeNotch build.
  - vibe-rpc prefers the VibeNotch bundled next to it (via Homebrew's opt/).
  - The daemon restarts in place when a new vibe-rpc version lands on disk (macOS/Linux) and relaunches VibeNotch when the installed app changed.
  - `vibe-rpc upgrade` also updates a VibeNotch in ~/Applications.
  - `upgrade` refuses to overwrite pacman (/usr/bin) installs and says how to update Nix ones.
  - Hooks, autostart and the MCP entry use the Nix profile link instead of a /nix/store path that garbage collection deletes.
  - Status lines left pointing at a deleted binary are repaired (daemon start and setup); this had silently stopped plan-limit updates.
  - Claude Code sessions first seen mid-stream no longer show "Gemini".
  - New root help: live daemon/agent status, grouped commands, plain descriptions, colour only in a terminal.
  - README: Nix install, screenshots of the dashboard, Discord cards and VibeNotch (live, expanded, permission alerts, limit alert).

## 2.4.1 (2026-11-27)

### Features

- Clean up UI copy and cover all four agents in user-facing text
  - Drop the "Pure Go SSR (0 bytes JS)" / "Go SSR · Progressive Enhancement" footers and the "zero-JS" serve help; the pages ship an inline script.
  - Wrapped: stop showing "Gemini & Claude" when there is no model data, fix the "unique files touched" wording, plainer empty states.
  - Sentence-case visible headings and range titles; "Wired up —" hints become "Connected."; show "refreshes every 10s" only when it does.
  - Empty states, daemon line, Wrapped kicker/split and insights list the tracked or active agents instead of only Antigravity and Claude Code.
  - PNG card hours bar and legend draw one segment per agent; card, heatmap and SVG poster footers list the agents with sessions.
  - {sourcesActiveLabel} no longer reports Codex/OpenCode as Antigravity.
  - Badge label is "vibe-rpc" (it shows the all-agent total).
  - Add config.JoinAgentNames and format.ActiveAgents.

### Packaging and releases

- Run gofmt on files that had drifted

### Docs

- Rewrite README for users and contributors

## 2.4.0 (2026-11-26)

### Features

- Integrate Codex CLI as a fourth tracked agent
  - History: rollouts in $CODEX_HOME/sessions and archived_sessions (default ~/.codex) are parsed per file with the existing cache. Tokens come from deltas of token_count's cumulative total_token_usage; cached_input_tokens is a subset of input_tokens (per Codex's protocol), so it's split out rather than added. Prompts use user_message events, falling back to real user messages (skipping injected context) for versions that drop that stream. Shell commands (function_call shell / exec_command, local_shell_call), apply_patch edits and line counts, ships, active time/spans and subagents (thread_source / parent_thread_id) feed the aggregate. Codex records no cost, so cost stays $0.
  - Live: `vibe-rpc setup` merges vibe-rpc hook groups into $CODEX_HOME/hooks.json (keeping the user's own hooks; uninstall removes only vibe-rpc's). The hook prints {} for Codex so it never approves or blocks a tool call. PermissionRequest raises a notch alert ("Codex needs your permission: …"); apply_patch's target file shows as the current file.
  - Codex is a fourth agent in config (sources, Show on Discord, status assets), session listing, presence naming, the dashboard comparison, running sessions, the TUI, PNG cards, Settings (Agents table and GIF picker), setup (--agents …codex, --no-codex) and VibeNotch alerts (Codex app icon or a "{ }" tile). New violet "{ }" status GIFs; only codex-* files were rendered.

## 2.3.0 (2026-11-26)

### Features

- Add vibe-rpc notch install, fix alert click-through, and add real BrandMark
  - Add `vibe-rpc notch install` (internal/notch/install.go) to download, optionally SHA-256 verify, safely extract, and atomically install VibeNotch.app from GitHub Releases into ~/Applications (no Xcode needed)
  - Publish VibeNotch_<version>_darwin_all.zip.sha256 in release.yml
  - Bound FirstClickHostingView.hitTest to the visible notch/alert silhouette so transparent panel regions never swallow clicks underneath alerts
  - Replace the placeholder chevron BrandMark with a native vector rendering of the vibe-rpc double-V + presence-dot icon
- Add live usage quotas, goals, and monthly budget to dashboard and TUI
  - Add Usage Quotas (Claude Code 5h/7d + Antigravity Gemini & 3P 5h/7d with reset countdowns) and Goals & Monthly Budget frosted-glass cards to `/` plus GET /api/quotas (internal/server/quotas.go)
  - Upgrade Bubbletea TUI to monochrome platinum theme with live usage quotas on Now, goal bars on Today, monthly budget on Cost, dual-wield hours on Lifetime, and interactive `p` (pause/resume 30m) and `v` (cycle privacy) hotkeys
  - Add unit tests in internal/server/quotas_test.go and internal/tui/tui_test.go
- Add pure-Go PNG export for 12-month heatmap and live session cards
  - Add card.RenderHeatmap / HeatmapPNG (1200x460 x scale) and card.RenderSession / SessionPNG (960x420 x scale) matching the monochrome liquid-glass dashboard aesthetic (internal/card/extras.go)
  - Extend `vibe-rpc calendar --png` and `vibe-rpc session-card --png` with --scale and --out support
  - Add GET /api/heatmap.png and GET /api/session-card.png endpoints and direct PNG export links in the dashboard footer
  - Expand internal/card and internal/server unit/HTTP tests
- Integrate OpenCode and let users choose which agents to track and show
  - History: sessions are read from OpenCode's SQLite database through `opencode db --pure --format json` (no SQLite dependency), one cache entry per session keyed by time_updated. Tokens, OpenCode's own cost, active time/spans, prompts, tools, edits, ships and subagents feed the aggregate. Output goes to a temp file because `opencode db` truncates piped output at 64 KiB. Non-Claude/Gemini model ids keep their own names (the pricing parser read glm-*-flash as Gemini Flash).
  - Live: `vibe-rpc setup` installs ~/.config/opencode/plugin/vibe-rpc.js, which forwards session, prompt, tool, permission, idle and compaction events to `vibe-rpc hook --source opencode` in the Claude-style payload (fire-and-forget; never blocks OpenCode). The hook learns OpenCode's bash/filePath, its question tool, and PermissionReplied to clear permission alerts. Uninstall removes only a plugin vibe-rpc wrote.
  - OpenCode shows as "OpenCode" on Discord, in running sessions and in VibeNotch alerts (with a code-tile logo), and gets its own status GIFs (teal ">_" prompt; gen-gifs takes a name prefix so existing, possibly hand-edited GIFs aren't regenerated). It stays out of the Antigravity + Claude Code dual-wielding presence for now.

## 2.2.0 (2026-11-26)

### VibeNotch

- Add VibeNotch macOS notch companion app, live usage bars, and limit alerts
  - Add VibeNotch (macos/VibeNotch), a native SwiftUI/AppKit macOS notch companion app with live-activity ears, hover-to-expand Discord/Today/Usage panel, quick actions, and clickable attention alerts with host-app focus
  - Stream live NDJSON snapshots via `vibe-rpc notch-feed`, add `vibe-rpc notch [on|off]`, daemon keepalive/autostart, and Settings UI toggles
  - Capture real 5-hour and weekly plan limits from both Claude Code and Antigravity CLI status lines (auto-switching Gemini/3P pools)
  - Add transient 90% / 95% / 100% usage-limit notch notifications that auto-dismiss after 10s or on hover
  - Attach universal VibeNotch.app zip to GitHub Releases in release.yml

## 2.1.1 (2026-11-26)

### Features

- Show a rolling 12-month heatmap on the dashboard
  - Columns are real weeks (Sunday to Saturday), so each row is a weekday; the old grid stacked 91 days in sevens from an arbitrary start. Days after today are blank placeholders.
  - Month labels across the top (skipping ones that would collide) and Mon/Wed/Fri labels down the side.
  - Cells size to fill the card; below ~11px they stop shrinking and the grid scrolls, opening on the most recent weeks (row-reverse, no JS).
  - A footer with active days and total hours in the window, plus a Less-More legend. Hover titles show the full date.

## 2.1.0 (2026-11-26)

### Features

- Basic untested functionality
- Updated gifs
- Add dual-wielding state, custom GIFs, monochrome liquid-glass UI, and live settings UX
  - Dual-wielding presence: detect simultaneous Antigravity + Claude Code sessions, expose combined {dualTargets}/{dualModels}/{dualFiles}/{dualProjects} vars, and switch Discord app name cleanly when either agent exits.
  - Custom animated GIFs: generate 36-frame calm-loop agy-dual.gif and 7 original Claude Code GIFs in pure Go, served via jsDelivr CDN defaults with side-by-side Antigravity/Claude GIF pickers in /settings.
  - Monochrome liquid-glass UI: frosted-glass cards over a smooth GPU-composited drifting 48px dot field with CSS scroll-driven parallax, floating save toast, scroll-position preservation, and progressive-enhancement live preview while typing.
  - Reliability & tests: avoid duplicate GitHub buttons, use p.Exe() fallback in process detection, and expand unit/HTTP tests.
- Rebrand agy-rpc to vibe-rpc
  - Rename module to github.com/chauveaul/vibe-rpc and CLI to vibe-rpc (cmd/vibe-rpc, VIBE_RPC_* env vars, config/data dirs, autostart, hooks, MCP server, web UI, TUI, stat cards, README)
  - Default to the vibe-rpc Discord application (1575595772760559656) and serve GIFs from jsDelivr under chauveaul/vibe-rpc
  - Add new vibe-rpc brand icon (assets/) and refresh the UI brand mark
  - Migrate seamlessly from agy-rpc: move old config/data dirs, replace legacy hooks and autostart entries, upgrade old client ID / GIF URLs, keep honoring .agy-rpc.json privacy files
- Add goals, budget, webhook and trigger sections to /settings
  - Goals & Budget: daily hours / daily prompts / weekly hours goals with a live {goalLabel} readout, and a monthly budget with a month-to-date spend meter that highlights at warnAtPct.
  - Webhook: URL, per-status "fire on" checkboxes, the payload format, and a "Save & send test" button that posts synchronously and reports the HTTP result (notify.PostWebhookSync).
  - Command triggers: add/edit/remove regex triggers and their card text, plus how long the trigger card stays up.
- Restyle Wrapped and add PNG card export
  - vibe-rpc card --png [--out path] [--scale 1-4]
  - GET /api/card.png?scale=1|2|3[&download=1]
- Add Antigravity / Claude Code / Dual preview switcher to /settings
- Add Antigravity vs Claude Code comparison and running sessions to /
- Add vibe-rpc upgrade for self-updating from GitHub Releases

### Fixes

- Bust Discord's media cache for hosted status GIFs

### Packaging and releases

- Keep Homebrew installs on a stable binary path for hooks and autostart
- Add release pipeline: GoReleaser, Homebrew tap, install script, CI

