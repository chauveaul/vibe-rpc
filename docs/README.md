# vibe-rpc

vibe-rpc hooks into your coding agents and shows what they are doing on your Discord profile: the
project, the current tool and file, and how long the session has run. It also reads your agents'
local transcripts to build stats (active time, tokens, API-equivalent cost, streaks, code churn)
that you can browse in a terminal UI or a local web dashboard.

It supports [Antigravity](https://antigravity.google), [Claude Code](https://claude.com/claude-code),
[OpenCode](https://opencode.ai), [Codex](https://developers.openai.com/codex),
[GitHub Copilot CLI](https://github.com/features/copilot/cli) and
[jcode](https://github.com/1jehuang/jcode). It is a single binary for macOS, Linux and Windows.

![Discord card for Claude Code](https://raw.githubusercontent.com/chauveaul/vibe-rpc/main/assets/screenshots/discord-claude.png)

Around the core there are a few clients that read the same live state:

- **VibeNotch**, a status panel in the MacBook notch on macOS, on any screen edge on Linux, or in
  the Windows notification area, with usage-limit bars, permission prompts and "finished" banners.
- **The Android app**, with the dashboard, home-screen widgets and the same alerts, talking
  directly to your computer.
- **A status line** for tmux, shell prompts, waybar and noren.

Nothing leaves your machine except the Discord card you configure; there is no telemetry. See
[Privacy and security](privacy.md).

## Where to start

- New here: [Getting started](getting-started.md).
- Something specific to one agent: [Agents](agents.md).
- Changing the card: [Configuration](configuration.md) and [Template variables](template-variables.md).
- Nothing shows up: [Troubleshooting](troubleshooting.md).
- Working on vibe-rpc: [CONTRIBUTING.md](https://github.com/chauveaul/vibe-rpc/blob/main/CONTRIBUTING.md)
  and the [architecture decisions](adr/).
