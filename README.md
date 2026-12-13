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

**Documentation: [chauveaul.github.io/vibe-rpc](https://chauveaul.github.io/vibe-rpc/)**

## Features

- **Discord Rich Presence** with a card per status (working, thinking, compacting, waiting on you, idle, shipped), animated GIFs, rotating extra lines and optional profile buttons. Every line is a template you can edit ([variables](https://chauveaul.github.io/vibe-rpc/template-variables.html)).
- **Per-agent control.** Choose which agents to track, and separately which ones may appear on Discord.
- **Per-repository privacy.** Show a repository in full, by name only, or not at all. No telemetry, and prompts, code and commands are never stored ([privacy](https://chauveaul.github.io/vibe-rpc/privacy.html)).
- **Local dashboard** at `http://127.0.0.1:47475` with time ranges, a 12-month heatmap, an agent-by-agent comparison, model cost split, languages and leaderboards, plus a settings editor and Wrapped.
- **Terminal UI** (`vibe-rpc`) with seven tabs: Now, Today, Week, Streak, Lifetime, Cost and Code.
- **VibeNotch**, a status panel with usage-limit bars for every agent, permission prompts, and limit-reset and "finished" banners. It sits in the MacBook notch on macOS, where you can also allow or deny Claude Code prompts, and docks to any screen edge on Linux; both follow your [noren](https://github.com/chauveaul/Noren) or waybar palette. On Windows it's a tray icon with notifications ([VibeNotch](https://chauveaul.github.io/vibe-rpc/vibenotch.html)).
- **Android app** with the dashboard, 5 home-screen widgets and the same alerts, talking directly to your computer: no cloud. Download the APK from [Releases](https://github.com/chauveaul/vibe-rpc/releases) ([Android](https://chauveaul.github.io/vibe-rpc/android.html)).
- **Status line** for tmux, prompts, waybar and noren, and integration with [makiwm](https://github.com/chauveaul/makiwm) ([ecosystem](https://chauveaul.github.io/vibe-rpc/ecosystem.html)).

<p align="center"><img src="./assets/screenshots/notch-expanded.png" width="692" alt="Expanded VibeNotch panel: the Discord card for a Claude Code session with its model and timer, two other running sessions, today's tokens, cost and streak, limit bars for Claude, Antigravity, Codex and Copilot, and pause, dashboard, settings and Wrapped buttons"></p>

<p align="center"><img src="./assets/screenshots/notch-alerts.png" width="480" alt="VibeNotch dropped below the notch with two alert rows: Claude Code asking permission to run go test in vibe-rpc, and Codex asking a question in makiwm, each with a jump arrow and a dismiss button"></p>

<p align="center"><img src="./assets/screenshots/dashboard-agents.png" width="880" alt="Usage quotas for Claude Code and Antigravity, and a side-by-side comparison of Antigravity, Claude Code, OpenCode and Codex"></p>

## Install

You need the Discord desktop app (or Vesktop / arRPC) on the same machine and at least one supported agent.

```bash
brew install chauveaul/tap/vibe-rpc                                              # Homebrew, macOS and Linux
nix profile install github:chauveaul/vibe-rpc                                     # Nix
curl -fsSL https://raw.githubusercontent.com/chauveaul/vibe-rpc/main/install.sh | sh   # install script
go install github.com/chauveaul/vibe-rpc/cmd/vibe-rpc@latest                      # from source, Go 1.26+
```

Arch users can install `vibe-rpc-bin` from the AUR. On Windows, download the `.zip` for your CPU from [Releases](https://github.com/chauveaul/vibe-rpc/releases). The install script takes `VIBE_RPC_VERSION=X.Y.Z` to pin a version and `VIBE_RPC_INSTALL_DIR` to install elsewhere. NixOS, Home Manager and the overlay are covered in [Getting started](https://chauveaul.github.io/vibe-rpc/getting-started.html).

## Getting started

```bash
vibe-rpc setup
```

Setup lists the agents it finds and asks which to track (or pass `--agents claude,codex`, or `all`). It adds hooks to each one, keeping your existing hooks, registers vibe-rpc to start at login, scans your existing transcripts and starts the background daemon. Start a session in one of your agents and it appears on your Discord profile.

```bash
vibe-rpc settings   # customise the card, agents, privacy and VibeNotch in your browser
vibe-rpc serve      # the dashboard
vibe-rpc notch      # turn on VibeNotch
vibe-rpc doctor     # if nothing shows up
vibe-rpc upgrade    # update (or use your package manager)
vibe-rpc uninstall  # remove hooks and autostart; keeps your stats
```

## Documentation

- [Getting started](https://chauveaul.github.io/vibe-rpc/getting-started.html): install, setup, usage limits, updating
- [Agents](https://chauveaul.github.io/vibe-rpc/agents.html): what setup does for each agent, and their quirks
- [Commands](https://chauveaul.github.io/vibe-rpc/commands.html): every command and its flags
- [Configuration](https://chauveaul.github.io/vibe-rpc/configuration.html): every `config.json` key and environment variable
- [Template variables](https://chauveaul.github.io/vibe-rpc/template-variables.html): what you can put on the card
- [VibeNotch](https://chauveaul.github.io/vibe-rpc/vibenotch.html), [Android app](https://chauveaul.github.io/vibe-rpc/android.html), [Ecosystem](https://chauveaul.github.io/vibe-rpc/ecosystem.html)
- [Privacy and security](https://chauveaul.github.io/vibe-rpc/privacy.html) and [Troubleshooting](https://chauveaul.github.io/vibe-rpc/troubleshooting.html)

The same pages are in [`docs/`](docs/) in this repository.

## Contributing

Bug reports and pull requests are welcome. For larger changes, please open an issue first so we can agree on the approach. [CONTRIBUTING.md](CONTRIBUTING.md) has the layout of the code and the checks to run, and [docs/adr/](docs/adr/README.md) the design decisions. Security issues go through [SECURITY.md](SECURITY.md).

```bash
git clone https://github.com/chauveaul/vibe-rpc.git
cd vibe-rpc
go build ./cmd/vibe-rpc
go vet ./... && go test ./...
```

## License

[MIT](./LICENSE)
