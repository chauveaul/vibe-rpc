# Getting started

## Requirements

- The Discord desktop app, or Vesktop / arRPC, running on the same machine.
- At least one supported agent: Antigravity, Claude Code, OpenCode, Codex CLI, GitHub Copilot CLI
  or jcode.
- VibeNotch only: macOS 14 or later, or on Linux, Python 3 with PyGObject and GTK 3
  ([details](vibenotch.md#linux)).

## Install

**Homebrew** (macOS and Linux). On macOS this also installs VibeNotch.app:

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

An overlay is also available as `inputs.vibe-rpc.overlays.default`. On Linux the package brings
the Python and GTK libraries the Linux VibeNotch needs.

**Arch Linux:** the `vibe-rpc-bin` package on the AUR.

**Install script** (macOS and Linux). It downloads the latest release, checks its SHA-256 checksum
and installs to `~/.local/bin`:

```bash
curl -fsSL https://raw.githubusercontent.com/chauveaul/vibe-rpc/main/install.sh | sh
```

`VIBE_RPC_VERSION=X.Y.Z` pins a version and `VIBE_RPC_INSTALL_DIR=/usr/local/bin` installs
somewhere else; put them before `sh`.

**Windows:** download the `.zip` for your CPU from
[Releases](https://github.com/chauveaul/vibe-rpc/releases) and put `vibe-rpc.exe` on your `PATH`.

**From source** (Go 1.26 or later):

```bash
go install github.com/chauveaul/vibe-rpc/cmd/vibe-rpc@latest
```

## Set up

```bash
vibe-rpc setup
```

Setup lists the agents it finds on your machine and asks which to track. Pass `--agents
claude,codex` (or `all`) to skip the question. It then:

1. writes a default config,
2. adds hooks to each agent you picked (details per agent in [Agents](agents.md)),
3. runs a self-test of the hook,
4. registers vibe-rpc to start at login (a LaunchAgent on macOS, a systemd user unit on Linux, a
   `Run` registry entry on Windows; `--no-autostart` skips it),
5. scans your existing transcripts,
6. starts the background daemon.

Your existing hooks are kept. Running setup again is safe: it only rewrites vibe-rpc's own
entries.

Start a session in one of your agents and it appears on your Discord profile. Then:

- `vibe-rpc settings` opens the settings editor in your browser (card text, GIFs, agents,
  privacy, VibeNotch).
- `vibe-rpc serve` opens the dashboard at `http://127.0.0.1:47475`.
- `vibe-rpc` with no command opens the terminal UI.
- `vibe-rpc doctor` checks everything if nothing shows up ([Troubleshooting](troubleshooting.md)).

## Usage limits

Claude Code and the Antigravity CLI only report your plan's 5-hour and weekly limits to their
status line. To see them in the dashboard and VibeNotch, turn on **Claude Code usage limits** and
**Antigravity CLI usage limits** in Settings. That makes `vibe-rpc statusline` their status line
command. vibe-rpc won't replace a custom status line you already have; for the Antigravity CLI it
is stacked below the built-in status bar. jcode users on a Claude subscription get limits from
jcode's quota cache automatically ([Agents](agents.md#jcode)).

Codex limits need no setup: vibe-rpc reads them from Codex's session logs. For Copilot CLI it
counts this month's premium requests; set your plan's allowance (**Settings → Copilot premium
requests**, e.g. 300 on Pro) to see a percentage. All of them show in the dashboard, VibeNotch
and the waybar/noren module ([Usage limits](vibenotch.md#usage-limits)).

## Update

Run `vibe-rpc upgrade`, or use your package manager (`brew upgrade vibe-rpc`, `nix profile upgrade
vibe-rpc`, your AUR helper). `vibe-rpc upgrade --check` only checks. On macOS and Linux the daemon
notices a new binary within a minute and restarts into it, relaunching VibeNotch if it changed.

## Uninstall

```bash
vibe-rpc uninstall
```

This stops the daemon and removes the hooks, status lines, MCP entry and login autostart. It
leaves your stats and config: delete `~/.vibe-rpc` and the config folder
([Configuration](configuration.md#where-it-lives)) to remove them, then remove the binary with
whatever installed it.
