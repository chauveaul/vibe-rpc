<p align="center"><img src="./assets/vibe-rpc-icon.png" width="112" alt="vibe-rpc icon"></p>

<h1 align="center">vibe-rpc</h1>

<p align="center">Discord Rich Presence and local coding stats for Antigravity, Claude Code, OpenCode, Codex, GitHub Copilot CLI and jcode.</p>

<p align="center">
  <a href="https://github.com/chauveaul/vibe-rpc/actions/workflows/ci.yml"><img src="https://github.com/chauveaul/vibe-rpc/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="https://github.com/chauveaul/vibe-rpc/releases"><img src="https://img.shields.io/github/v/release/chauveaul/vibe-rpc" alt="Latest release"></a>
  <a href="./LICENSE"><img src="https://img.shields.io/github/license/chauveaul/vibe-rpc" alt="MIT license"></a>
</p>

vibe-rpc hooks into your coding agents and shows what they are doing on your Discord profile: the project, the current tool and file, and how long the session has run. It also reads your agents' local transcripts to build stats (active time, tokens, API-equivalent cost, streaks, code churn) that you can browse in a terminal UI or a local web dashboard.

It is a single binary for macOS, Linux and Windows.

<p align="center">
  <img src="./assets/screenshots/discord-claude.png" width="430" alt="Discord card for Claude Code: Vibe Coding in vibe-rpc, editing internal/card/card.go">
  <img src="./assets/screenshots/discord-antigravity.png" width="430" alt="The same Discord card for Antigravity, with its own artwork">
</p>

<p align="center"><img src="./assets/screenshots/dashboard.png" width="880" alt="The vibe-rpc dashboard: the live Discord card, running sessions, insights and 30 days of active coding time"></p>

## Features

- **Discord Rich Presence** with a card per status (working, thinking, compacting, waiting on you, idle, shipped), animated GIFs, rotating extra lines and optional profile buttons.
- **Per-agent control.** Choose which agents to track, and separately which ones may appear on Discord.
- **Per-repository privacy.** Show a repository in full, by name only, or not at all.
- **Local dashboard** at `http://127.0.0.1:47475` with time ranges, a 12-month heatmap, an agent-by-agent comparison, model cost split, languages and leaderboards.
- **Settings editor** in the browser for card text, GIFs, goals, a monthly budget, a webhook and command triggers. Changes apply without restarting.
- **Terminal UI** (`vibe-rpc`) with seven tabs: Now, Today, Week, Streak, Lifetime, Cost and Code.
- **VibeNotch**, a status panel with usage-limit bars, reset notifications and permission prompts. It sits in the MacBook notch on macOS. On Linux it docks to any screen edge you drag it to, and runs vertically on the left and right edges.

<p align="center"><img src="./assets/screenshots/dashboard-agents.png" width="880" alt="Usage quotas for Claude Code and Antigravity, and a side-by-side comparison of Antigravity, Claude Code, OpenCode and Codex"></p>

## Requirements

- The Discord desktop app, or Vesktop / arRPC, running on the same machine.
- At least one supported agent: [Antigravity](https://antigravity.google), [Claude Code](https://claude.com/claude-code), [OpenCode](https://opencode.ai), [Codex CLI](https://developers.openai.com/codex), [GitHub Copilot CLI](https://github.com/features/copilot/cli) or [jcode](https://github.com/1jehuang/jcode).
- VibeNotch only: macOS 14 or later, or on Linux, Python 3 with PyGObject and GTK 3 ([details](#vibenotch-on-linux)).

## Install

**Homebrew** (macOS and Linux):

```bash
brew install chauveaul/tap/vibe-rpc
```

**Nix** (flakes):

```bash
nix profile install github:chauveaul/vibe-rpc
```

On NixOS or with Home Manager, add the flake as an input and use its package:

```nix
inputs.vibe-rpc.url = "github:chauveaul/vibe-rpc";

# in your configuration
environment.systemPackages = [ inputs.vibe-rpc.packages.${pkgs.stdenv.hostPlatform.system}.default ];
```

An overlay is also available as `inputs.vibe-rpc.overlays.default`.

**Install script** (macOS and Linux). It downloads the latest release, checks its SHA-256 checksum and installs to `~/.local/bin`:

```bash
curl -fsSL https://raw.githubusercontent.com/chauveaul/vibe-rpc/main/install.sh | sh
```

To pin a version or install somewhere else, set `VIBE_RPC_VERSION` (a release number without the `v`) or `VIBE_RPC_INSTALL_DIR` for `sh`:

```bash
curl -fsSL https://raw.githubusercontent.com/chauveaul/vibe-rpc/main/install.sh | VIBE_RPC_VERSION=X.Y.Z VIBE_RPC_INSTALL_DIR=/usr/local/bin sh
```

**Windows:** download the `.zip` for your CPU from [Releases](https://github.com/chauveaul/vibe-rpc/releases) and put `vibe-rpc.exe` on your `PATH`.

**From source** (Go 1.26 or later):

```bash
go install github.com/chauveaul/vibe-rpc/cmd/vibe-rpc@latest
```

To update, run `vibe-rpc upgrade`, or use your package manager if you installed with Homebrew or Nix (`nix profile upgrade vibe-rpc`). On macOS and Linux the background daemon notices the new version within a minute and restarts into it, relaunching VibeNotch if it changed.

## Getting started

```bash
vibe-rpc setup
```

Setup lists the agents it finds on your machine and asks which to track. Pass `--agents claude,codex` (or `all`) to skip the question. It then:

1. writes a default config,
2. adds hooks to each agent you picked (Antigravity: `~/.gemini/config/hooks.json`, Claude Code: `~/.claude/settings.json`, Codex: `~/.codex/hooks.json`, Copilot CLI: its own file, `~/.copilot/hooks/vibe-rpc.json`, OpenCode: a plugin in `~/.config/opencode/plugin/`, jcode: `[hooks]` in `~/.jcode/config.toml`),
3. registers vibe-rpc to start at login,
4. scans your existing transcripts,
5. starts the background daemon.

Your existing hooks are kept. Codex asks you to trust new hooks the first time it runs them. Copilot CLI picks up its hooks in sessions started after setup.

Start a session in one of your agents and it appears on your Discord profile. Run `vibe-rpc settings` to customise the card, or `vibe-rpc doctor` if nothing shows up.

## Commands

| Command                                                    | What it does                                                            |
| ---------------------------------------------------------- | ----------------------------------------------------------------------- |
| `vibe-rpc`                                                 | Open the terminal UI                                                    |
| `vibe-rpc setup`                                           | Pick agents, add hooks, scan history and start the daemon               |
| `vibe-rpc serve` / `settings` / `wrapped`                  | Open the dashboard, settings editor or Wrapped in your browser          |
| `vibe-rpc start` / `stop` / `restart` / `logs`             | Control the background daemon                                           |
| `vibe-rpc status [--dump]`                                 | Show the daemon state and the current Discord card                      |
| `vibe-rpc preview`                                         | Render every status card with your current config                       |
| `vibe-rpc vars`                                            | List template variables and their live values                           |
| `vibe-rpc today` / `week` / `projects`                     | Print stats in the terminal                                             |
| `vibe-rpc recap [today\|yesterday\|week\|7d]`              | Print a standup recap (Markdown, or `--json`)                           |
| `vibe-rpc insights`                                        | Print habits such as peak hour and best day                             |
| `vibe-rpc statcards [badge\|card\|calendar\|session-card]` | Render a shareable SVG, or a PNG with `--png`                           |
| `vibe-rpc readme-sync [setup <owner/repo>\|status\|off]`   | Auto-sync rendered activity PNGs to an orphan GitHub README branch      |
| `vibe-rpc export [--csv]`                                  | Export your stats as JSON or CSV                                        |
| `vibe-rpc scan [--force]`                                  | Rescan transcripts (incremental by default)                             |
| `vibe-rpc backfill <dir>`                                  | Import transcripts from an archive directory                            |
| `vibe-rpc pause [30m\|2h\|off]`                            | Hide your Discord status for a while                                    |
| `vibe-rpc private [on\|off\|name-only\|status]`            | Set Discord visibility for the current repository                       |
| `vibe-rpc statusline [--format waybar] [--watch]`          | Print a one-line status for tmux, prompts or bars (noren, Waybar)       |
| `vibe-rpc mcp [install\|uninstall]`                        | Run the MCP server, or register it with Antigravity                     |
| `vibe-rpc notch [on\|off\|install\|move]`                  | Install, toggle or move VibeNotch                                       |
| `vibe-rpc mobile [pair\|status\|rotate-token\|off]`         | Pair and manage the Android companion app                               |
| `vibe-rpc assets export [dir]`                             | Save the built-in status GIFs, to upload to your own Discord app        |
| `vibe-rpc doctor [--fix]`                                  | Check hooks, config, daemon and Discord connection, and repair them     |
| `vibe-rpc upgrade [--check]`                               | Update to the latest release                                            |
| `vibe-rpc uninstall`                                       | Stop the daemon and remove hooks, status lines, MCP entry and autostart |

Run `vibe-rpc <command> --help` for all flags.

## Configuration

Most settings are easiest to change in the browser (`vibe-rpc settings`). They are stored in `config.json`:

| OS      | Config file                                                             |
| ------- | ----------------------------------------------------------------------- |
| macOS   | `~/Library/Application Support/vibe-rpc/config.json`                    |
| Linux   | `$XDG_CONFIG_HOME/vibe-rpc/config.json` (default `~/.config/vibe-rpc/`) |
| Windows | `%APPDATA%\vibe-rpc\config.json`                                        |

Card text uses template variables such as `{project}`, `{currentToolPretty}` or `{tokensLabel}`. Run `vibe-rpc vars` to see all of them with their current values.

Environment variables:

| Variable             | Purpose                                                                                                |
| -------------------- | ------------------------------------------------------------------------------------------------------ |
| `VIBE_RPC_CONFIG`    | Use a different config file                                                                            |
| `VIBE_RPC_DATA_DIR`  | Where stats are stored (default `~/.vibe-rpc`)                                                         |
| `VIBE_RPC_STATE_DIR` | Where the daemon keeps its log and runtime state (default: a `vibe-rpc` folder in the system temp dir) |
| `VIBE_RPC_PORT`      | Port for the local dashboard (default `47475`)                                                         |

### Usage limits

Claude Code and Antigravity CLI only report plan limits to their status line. To see 5-hour and weekly limits in the dashboard and VibeNotch, turn on **Claude Code usage limits** and **Antigravity CLI usage limits** in Settings. vibe-rpc will not replace a custom status line you already have. For Antigravity it is added below the built-in status bar. If you use a Claude subscription through **jcode**, vibe-rpc also reads jcode's live Anthropic quota cache (`~/.jcode/anthropic_usage_cache.json`) automatically and merges it with Claude Code's limits.

### Agent notes

- **OpenCode** history is read with `opencode db`.
- **Codex** history is read from `~/.codex/sessions`. Codex does not record cost, so its API-equivalent cost shows as $0.
- **Copilot CLI** history is read from `~/.copilot/session-state` (`$COPILOT_HOME` if set). Copilot bills premium requests rather than tokens, so its cost shows as $0. Input and cache tokens are only recorded when a session exits normally; output tokens are always counted.
- **jcode** history is read from `~/.jcode/sessions` (`$JCODE_HOME` if set), including live `.journal.jsonl` appends. Live Anthropic subscription limits are read from `~/.jcode/anthropic_usage_cache.json`.

## VibeNotch (macOS)

VibeNotch puts a small panel around the MacBook notch. While an agent works, the status GIF and a session timer sit on either side of the notch:

<p align="center"><img src="./assets/screenshots/notch-live.png" width="367" alt="VibeNotch while an agent works: the status GIF left of the notch and the session timer right of it"></p>

Hover below the notch to see your Discord card, today's stats, usage bars and buttons for pause, dashboard, settings and Wrapped:

<p align="center"><img src="./assets/screenshots/notch-expanded.png" width="658" alt="Expanded VibeNotch panel with the Discord card, today's tokens and cost, Claude and Antigravity usage bars, and action buttons"></p>

When an agent asks for permission or asks you a question, the panel drops down with one row per agent. Clicking a row takes you to that agent's terminal or editor:

<p align="center"><img src="./assets/screenshots/notch-alerts.png" width="458" alt="VibeNotch alerts: Codex and Claude Code each waiting for permission in the vibe-rpc project"></p>

It also warns you when a plan limit reaches 90 %, 95 % and 100 %:

<p align="center"><img src="./assets/screenshots/notch-limit.png" width="438" alt="VibeNotch alert: Antigravity 5-hour limit at 95 percent, with the reset time"></p>

When a 5-hour or weekly plan limit resets after non-zero usage, a green banner lets you know it's ready again — including resets that happened overnight while your Mac was asleep or off, shown when you wake and unlock it. You can turn it off in Settings:

<p align="center"><img src="./assets/screenshots/notch-limit-reset.png" width="438" alt="VibeNotch banner: Claude 5-hour limit reset, 5-hour window ready to use, 0 percent"></p>

When an agent finishes a turn that ran for 10 seconds or more, a short banner says so for a few seconds, unless you're already in that agent's terminal or editor. You can turn it off in Settings:

<p align="center"><img src="./assets/screenshots/notch-finished.png" width="438" alt="VibeNotch banner: Claude Code finished in vibe-rpc after 2 minutes 14 seconds"></p>

```bash
vibe-rpc notch install   # download VibeNotch.app into ~/Applications
vibe-rpc notch           # turn it on
vibe-rpc notch off       # turn it off
```

With Homebrew, VibeNotch is installed with vibe-rpc and `brew upgrade` updates both; you don't need `notch install`. Other installs keep VibeNotch in `~/Applications`, and `vibe-rpc upgrade` updates it along with the binary.

It has two looks, Auto (your [noren](#ecosystem-makiwm--noren) palette) and Monochrome ([Look](#look)), and works with [makiwm and noren](#ecosystem-makiwm--noren) when they run.

The daemon keeps it running across logins. It needs no Accessibility or Screen Recording permission, and on Macs without a notch it sits at the top centre of the screen. To build it yourself (requires Xcode): `macos/VibeNotch/build-app.sh --install`.

### Look

VibeNotch draws its panel as rounded islands: a soft veil fill, a thin outline and a monospace font for numbers. You can pick the look in Settings → VibeNotch:

- **Auto** (the default) uses [noren](#ecosystem-makiwm--noren)'s palette and font when you have it set up, and Monochrome otherwise.
- **Monochrome** keeps the built-in palette.

Both looks follow the Increase Contrast and Reduce Motion accessibility settings. With Reduce Motion, VibeNotch fades instead of springing, and the activity bars stop moving.

## Ecosystem: makiwm & noren

VibeNotch works with [makiwm](https://github.com/chauveaul/makiwm) (a scrolling window manager for macOS, like niri) and [noren](https://github.com/chauveaul/Noren) (a status bar for macOS, like Waybar). There is nothing to set up: VibeNotch finds their sockets by itself and works the same as before when they aren't running.

| With | What happens |
| ---- | ------------ |
| noren | VibeNotch uses the colors and font in your noren style (`@define-color` names such as `fg`, `accent`, `red` and `green`), and recolors when you edit the style. Its side panels fit inside the `notch-margin` noren leaves free. |
| makiwm | Clicking an alert focuses the agent's own window, including on another workspace. If the agent's app has several windows, VibeNotch picks the one whose title contains the project name. |
| makiwm + noren | While an agent waits for you, its window is marked urgent, so its workspace button in noren turns red. The mark is cleared when you answer or focus the window. |
| makiwm | The notch hides while the makiwm Overview is open, and VibeNotch notices when the agent's window is already focused. |

### noren module

`vibe-rpc statusline --format waybar --watch` prints a Waybar/noren JSON line each time your status changes. To add it as a noren module:

```jsonc
// ~/.config/noren/config.jsonc
"modules-right": ["custom/vibe-rpc", "clock"],
"custom/vibe-rpc": {
  "exec": "vibe-rpc statusline --format waybar --watch",
  "return-type": "json",
  "on-click": "vibe-rpc serve"
}
```

When an agent is working, the module shows the project and session time, for example `vibe-rpc · 12m`. When an agent is waiting for you, it shows `Claude Code needs you`. When nothing is running, it is hidden. The tooltip lists today's hours, tokens, cost and streak, and your plan limits. Each line also includes the highest plan-limit percentage as `percentage`, and these CSS classes:

| Class | When |
| ----- | ---- |
| `working`, `thinking`, `compacting`, `waiting`, `dual`, `shipped` | The agent's status |
| `attention` | An agent is asking for permission or a reply |
| `idle`, `paused` | Nothing is running, or you paused vibe-rpc |
| `claude`, `codex`, `antigravity`, … | Which agent is active |
| `limit-high`, `limit-reached` | A plan limit is at 90 % or more, or at 100 % |

```css
/* ~/.config/noren/style.css */
#custom-vibe-rpc.attention { color: @yellow; }
#custom-vibe-rpc.limit-high { color: @red; }
```

The `--template` option works here too. It sets the module's text while an agent is working.

## VibeNotch on Linux

On Linux, VibeNotch docks to a screen edge instead of the notch and does everything the macOS app does: the status GIF and timer while an agent works, the full panel on hover, permission prompts, usage-limit warnings, and the limit-reset and "finished" banners.

It starts at the top centre of the screen. Drag it along an edge, or onto another edge, to move it. On the left and right edges it turns vertical: the timer runs along the edge and the panel opens sideways. You can also right-click it, choose an edge in **Settings → VibeNotch**, or set it from the terminal:

```bash
vibe-rpc notch                  # turn it on
vibe-rpc notch move left 0.3    # left edge, 30 % of the way down (0 is the top, 1 the bottom)
vibe-rpc notch off              # turn it off
```

The Linux VibeNotch uses its own dark palette; the Auto (noren) look and the makiwm integration are macOS only for now.

VibeNotch comes inside the vibe-rpc binary, so it updates with it. It runs with your system's Python and GTK:

| Distro          | Install                                                                                 |
| --------------- | --------------------------------------------------------------------------------------- |
| Arch            | `sudo pacman -S python-gobject gtk3 gtk-layer-shell`                                    |
| Debian / Ubuntu | `sudo apt install python3-gi python3-gi-cairo gir1.2-gtk-3.0 gir1.2-gtklayershell-0.1` |
| Fedora          | `sudo dnf install python3-gobject gtk3 gtk-layer-shell`                                 |
| Nix             | Nothing to install: the package brings them                                             |

`vibe-rpc notch install` checks that they're there.

- **Wayland compositors with layer-shell** (Hyprland, Sway, KDE Plasma, niri, river, Wayfire) get a native overlay through gtk-layer-shell.
- **GNOME and X11** get an X11 overlay window. On GNOME it runs through XWayland.
- **Clicking an alert** switches to the agent's terminal or editor on Hyprland, Sway, niri, KDE (with `kdotool`) and X11 (with `xdotool` or `wmctrl`). Elsewhere a click dismisses the alert, and VibeNotch can't tell which window is in front, so alerts stay up while you're in the agent's terminal.
- **Multiple monitors:** it uses the primary monitor. Set `VIBENOTCH_MONITOR` to a monitor's number or model to pick another.

If it doesn't appear, check `vibenotch.log` in the state directory (`$VIBE_RPC_STATE_DIR`, by default `/tmp/vibe-rpc`).

## Android companion app

The native Android companion app lives in `android/`. It shows the live dashboard, delivers the same real-time alerts as VibeNotch (**Permission & Question prompts**, **Turn Finished**, and **Usage Limit Resets**), and provides 5 home-screen widgets (**Last 12 Months Heatmap**, **Live Status**, **Usage Quotas**, **Today & Streak**, and **Running Sessions**).

All communication happens **directly between your Android device and your PC** over LAN Wi-Fi, Tailscale/WireGuard, or USB (`adb reverse`) using a read-only Bearer-token authenticated HTTP/SSE endpoint served by the daemon — zero cloud servers, zero Firebase/FCM, and zero third-party push relays.

```bash
# Enable the read-only companion listener on your PC and print pairing details
vibe-rpc mobile pair

# Check status, rotate the token, or disable LAN listening
vibe-rpc mobile status
vibe-rpc mobile rotate-token
vibe-rpc mobile off
```

Build and install the Android APK from `android/`:

```bash
cd android
./gradlew :app:assembleDebug
adb install app/build/outputs/apk/debug/app-debug.apk
```

Then open **vibe-rpc** on your phone, paste the `viberpc://pair?...` URI (or enter your PC's IP, port `47476`, and token manually), and pin any of the 5 widgets to your home screen. Over USB without Wi-Fi, run `adb reverse tcp:47476 tcp:47476` and use host `127.0.0.1`.

## Privacy

**`vibe-rpc` itself collects no data.** There is no telemetry, no analytics, no crash reporting, and no backend server operated by `vibe-rpc`. All stats, caches, and configuration stay on your machine (stored with owner-only `0700`/`0600` permissions).

### Who collects what

| Party | What they see / collect | When |
| --- | --- | --- |
| **vibe-rpc (this app)** | **Nothing.** Zero telemetry or remote data collection. | Never |
| **Your AI coding tools & subscriptions** (Antigravity, Claude Code, OpenCode, Codex, Copilot CLI, jcode) | Governed by each provider's own privacy policy. `vibe-rpc` only reads the local transcripts and quota files already written by the agents you enable, and only to compute local stats on your machine. Disabling an agent under **Settings → Agents** stops `vibe-rpc` from reading its transcripts and quota caches. | Locally, while running |
| **Discord** (desktop client / arRPC) | Only the Rich Presence card fields produced by your templates (e.g. status, model, elapsed time, and—for public repos—project/branch), sent over Discord's local IPC socket. By default, animated avatars are fetched through Discord's media proxy from `cdn.jsdelivr.net`; upload your own Discord Developer Portal assets and clear `gifBaseUrl` if you want no external image URLs. | While the daemon is running and an agent has **Show on Discord** enabled |
| **GitHub API** | Standard HTTPS release requests for version checks and SHA-256-verified binary downloads, or `gh repo view` visibility lookups if you opt in. | Only when you run `vibe-rpc upgrade` or `vibe-rpc notch install`, or if you explicitly enable `privacy.autoDetectGithubPrivate` (off by default) |
| **Custom webhook** | JSON payload `{event, source, project, model, ts}` POSTed to the URL you configure. | Off by default; only if you set a webhook URL in Settings |

### What stays local — and what is never stored

`vibe-rpc` writes only local files: aggregate stats and scan cache in `~/.vibe-rpc/`, your settings in the config directory above, and transient session state / daemon logs in the state directory (`$VIBE_RPC_STATE_DIR`, default `$TMPDIR/vibe-rpc`).

`vibe-rpc` **never** stores or logs:
- Prompt text, assistant responses, or source code
- Raw shell commands or command arguments (triggers are matched in memory; only the first binary name is counted in local stats)
- Fetched web URLs or domains
- Full file paths in scan caches or session state (only one-way hashes for unique-file counts, and basenames for language detection)
- Discord usernames, API keys, or OAuth tokens

### Controlling what Discord shows

Discord only receives what your card templates render, filtered by your privacy rules (which also apply to local previews, VibeNotch, TUI, and shareable session cards):
- To keep a repository off your profile, run `vibe-rpc private on` inside it, or set it to **Hidden** or **Name only** under **Settings → Workspace privacy**.
- To keep an agent off Discord while still tracking its local stats, turn off its **Show on Discord** switch under **Settings → Agents**.
- To stop `vibe-rpc` from reading an agent's data altogether, turn off its tracking toggle under **Settings → Agents**.

## Uninstall

```bash
vibe-rpc uninstall
```

This stops the daemon and removes the hooks, status lines, MCP entry and login autostart. It leaves your stats and config in place; delete `~/.vibe-rpc` and the config folder above to remove them, then remove the binary with whatever installed it (`brew uninstall vibe-rpc` or `nix profile remove vibe-rpc`).

## Contributing

Bug reports and pull requests are welcome. For larger changes, please open an issue first so we can agree on the approach.

```bash
git clone https://github.com/chauveaul/vibe-rpc.git
cd vibe-rpc
go build ./cmd/vibe-rpc
go vet ./...
go test ./...
```

CI runs `go vet` and `go test` on Linux and macOS, and cross-compiles every release target (macOS, Linux and Windows on amd64 and arm64). Please run `gofmt` on changed files and add tests for new behaviour. CI also builds the Nix package; if you change `go.sum`, update `vendorHash` in `nix/package.nix` (the failing build prints the new value).

Where things live:

| Path                                                       | Contents                                                          |
| ---------------------------------------------------------- | ----------------------------------------------------------------- |
| `cmd/vibe-rpc`                                             | CLI entry point and commands                                      |
| `cmd/gen-gifs`                                             | Generator for the built-in status GIFs (`go run ./cmd/gen-gifs`)  |
| `internal/daemon`, `internal/discord`, `internal/presence` | Background daemon, Discord IPC and card selection                 |
| `internal/hook`, `internal/install`                        | Agent hook handler and hook installation                          |
| `internal/scanner`, `internal/stats`, `internal/pricing`   | Transcript parsing, aggregation and cost estimates                |
| `internal/server`                                          | Web dashboard, settings and Wrapped (HTML templates in `assets/`) |
| `internal/tui`                                             | Terminal UI                                                       |
| `internal/card`                                            | PNG card rendering                                                |
| `internal/readmesync`                                      | `vibe-rpc readme-sync`: pushes PNG cards to a GitHub README branch |
| `macos/VibeNotch`                                          | SwiftUI notch app                                                 |
| `linux/vibenotch`                                          | Linux VibeNotch (Python + GTK 3), embedded in the binary          |
| `android/`                                                 | Native Android companion app (Jetpack Compose + home widgets)     |
| `nix/package.nix`, `flake.nix`                             | Nix package                                                       |
| `scripts/`                                                 | Homebrew formula and AUR package generators                       |
| `docs/`                                                    | Documentation site (mdBook), ADRs and release checklist           |

## License

[MIT](./LICENSE)
