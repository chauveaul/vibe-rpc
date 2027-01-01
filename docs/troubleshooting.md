# Troubleshooting

Start with:

```bash
vibe-rpc doctor          # check everything
vibe-rpc doctor --fix    # repair what it can, then check
vibe-rpc status          # what the daemon thinks and what Discord shows right now
vibe-rpc logs            # the latest daemon log lines (-n 200 for more)
```

## Reading `vibe-rpc doctor`

Each line is one check: `✓` fine, `!` a warning, `✗` a failure, `·` information. A `fix:` line
under it says what to run.

| Check | What it means | If it isn't ✓ |
| --- | --- | --- |
| **Binary** | The version, Go version, platform and path of the binary you ran. | Make sure it's the one your hooks call (Homebrew, Nix and `~/.local/bin` installs can coexist). Running `vibe-rpc setup` with the right one repoints hooks and status lines. |
| **Config** | The config file, the Discord `clientId`, `appName` and whether Antigravity and Claude Code are tracked. | ✗ `clientId is unset/malformed`: set a 17–21 digit Discord application ID in `vibe-rpc settings`, or remove `clientId` from `config.json` to use the default. |
| **Antigravity hooks** | Whether `~/.gemini/config/hooks.json` has a `vibe-rpc` group. | `vibe-rpc setup` or `vibe-rpc doctor --fix`. |
| **Claude Code hooks** | Whether `~/.claude/settings.json` has vibe-rpc's hooks. | `vibe-rpc setup` or `vibe-rpc doctor --fix`. |
| **OpenCode plugin**, **Codex hooks**, **Copilot CLI hooks**, **jcode hooks** | Whether that agent's hooks (or OpenCode's plugin) are wired, and where. | `vibe-rpc setup` or `vibe-rpc doctor --fix`. |
| **Daemon** | Whether the daemon runs, its pid and the age of its last heartbeat. | `vibe-rpc start`. A heartbeat older than a minute or so means it's stuck: `vibe-rpc restart`. |
| **Discord IPC** | Whether the daemon is connected to Discord, read from its log: `connected (desktop client)` or `(arRPC / Vesktop bridge)`, or a socket was found. | `no Discord IPC socket found`: open the Discord desktop app (the browser version has no IPC). See [below](#nothing-shows-on-discord). |
| **claude-rpc daemon** | Only shown when the older claude-rpc daemon is also running. | Both fight over your presence: `claude-rpc stop`. |
| **Transcripts** | How many Antigravity and Claude Code transcript folders were found. | A warning on a fresh install is normal until you've used an agent. Other agents' history isn't counted here. |
| **Aggregate cache** | Whether stats have been built, and how many sessions. | `vibe-rpc scan`. |
| **CWD privacy** | Which privacy level applies to the folder you ran doctor in, and why (`.vibe-rpc.json`, the private list, a pattern, a private GitHub repo, or the default). | Information only. See [Privacy](privacy.md#controlling-what-discord-shows). |

Hook checks only appear for agents that are tracked (**Settings → Agents**) and installed on this
computer, and `doctor --fix` only wires those. On macOS, an **Ecosystem** section follows when
makiwm or noren is installed (below).

## Ecosystem checks (macOS)

These look at [makiwm and noren](ecosystem.md) the way VibeNotch does: the same sockets, config
files and style sheet. Both are optional, so nothing here is ever a failure unless noren can't
load its config. Doctor only reads; it never edits their files.

| Check | What it means | If it isn't ✓ |
| --- | --- | --- |
| **makiwm** | makiwm's version and socket (`$MAKIWM_SOCKET`, else `$NIRI_SOCKET`, else `/tmp/makiwm-<uid>.sock`). | Not running: start it. A socket that doesn't answer was left by a crash: restart makiwm. |
| **VibeNotch ↔ makiwm** | Whether the running VibeNotch holds a connection to makiwm's event stream (it needs that to follow focus, Overview and the focused display). Read with `lsof`. | VibeNotch retries every 3 seconds. If it stays, check `MAKIWM_SOCKET` is the same for both, or restart VibeNotch: `vibe-rpc notch off && vibe-rpc notch`. |
| **noren** | noren's version and socket, or the error noren reports. When it isn't running, doctor checks its files instead. | A reported error: fix the config or style, then `noren msg reload`. |
| **noren config** | The config file noren uses, its `include`s, and anything that doesn't parse. | ✗ means noren can't load it; `noren validate` says why. |
| **noren notch-margin** | Whether the bar on the built-in display leaves room for VibeNotch's 60 pt ears plus a gap. With less, VibeNotch narrows its ears (to 48 pt at least); with less than that, they overlap noren's islands. A bar with `"notch": "ignore"` puts modules under the ears. | Raise `"notch-margin"` on that bar to the value doctor names, or drop `"notch": "ignore"`. |
| **noren module** | Whether a bar shows the `custom/vibe-rpc` module, runs `vibe-rpc statusline` with `--watch`, and has `"return-type": "json"`. Information only when it's missing. | `vibe-rpc doctor --fix` prints the snippet to paste ([module config](ecosystem.md#noren-or-waybar-module)). "noren hasn't loaded it": `noren msg reload`. |
| **Notch theme** | Which style sheet the Auto look reads, how many colours it found and where the foreground comes from, or why it falls back to mono. | Add `@define-color fg #…;` to the sheet, or fix what doctor lists ([how Auto picks colours](vibenotch.md#how-auto-picks-colours)). |

## Nothing shows on Discord

1. **Discord:** the desktop app (or Vesktop / arRPC) must run on the same machine, logged in. In
   Discord, **Settings → Activity Privacy → Share your detected activities with others** must be
   on. On Linux, vibe-rpc looks for the socket in `$XDG_RUNTIME_DIR` (or `$TMPDIR`), including the
   Snap and Flatpak locations.
2. **The daemon:** `vibe-rpc status`. If it's stopped, `vibe-rpc start`. If you ran `vibe-rpc stop`,
   hooks won't restart it until you start it again.
3. **The agent:** start a new session after setup (Copilot CLI only loads hooks in new sessions;
   Codex asks you to trust them once). `vibe-rpc status` should show the session within a second
   of the agent using a tool.
4. **Show on Discord:** the agent must be tracked and allowed on Discord (**Settings → Agents**).
5. **Pause:** `vibe-rpc pause status`; `vibe-rpc pause off` resumes.
6. **Privacy:** a hidden repository still shows a card, without the project. If the card shows
   but looks wrong, `vibe-rpc preview` renders every status with your config.

## The card shows a static icon instead of a GIF

With the default `clientId`, GIFs come from jsDelivr through `gifBaseUrl`. If you cleared
`gifBaseUrl`, built-in images fall back to a static Antigravity logo. With your own `clientId` and
no `gifBaseUrl`, upload the GIFs (`vibe-rpc assets export`) to your application's Rich Presence
art assets with the same names. Discord caches images for a while; give it a few minutes.

## Stats look wrong or empty

- `vibe-rpc scan --force` re-parses every transcript.
- Check the agent is tracked (**Settings → Agents**); untracked agents aren't read.
- Codex and Copilot CLI cost shows as $0 by design ([Agents](agents.md)).
- Imported an old machine's transcripts? `vibe-rpc backfill <dir>`.

## Usage bars are empty

Codex limits appear after your next Codex turn. Copilot shows a count until you set
`budget.copilotPremiumRequests`. Claude Code and Antigravity bars need the status line hooks: turn
on **Claude Code usage limits** and **Antigravity CLI usage limits** in Settings. vibe-rpc won't replace a custom status line you already have; remove yours
first, or call `vibe-rpc statusline` from it (it reads the JSON on stdin). The bars fill after the
agent's next status line refresh.

## VibeNotch

- **Doesn't appear:** `vibe-rpc notch` (it also turns `notch.enabled` on). On macOS without
  Homebrew, `vibe-rpc notch install` first.
- **"vibe-rpc not found" in the panel:** relaunch with `vibe-rpc notch`, or set `VIBE_RPC_BIN`.
- **Linux:** `vibe-rpc notch install` checks Python, PyGObject and GTK. The log is `vibenotch.log`
  in the state directory; `VIBENOTCH_DEBUG=1` adds detail. Clicking alerts needs a supported
  compositor or `xdotool`/`wmctrl` ([VibeNotch on Linux](vibenotch.md#linux)). No colours from
  waybar: check `notch.theme` is `auto` and your `style.css` has `@define-color fg …`.
- **Prompts stay up while you're in the agent's window:** VibeNotch couldn't tell which window is
  in front (GNOME on Wayland, or a terminal it doesn't recognise).
- **No Allow / Deny buttons:** they need macOS, Claude Code and `decisions.enabled`, and don't
  appear for long commands or for `AskUserQuestion`, `ExitPlanMode` and `Monitor`
  ([details](vibenotch.md#allow-or-deny-from-the-notch)). If Claude Code's own prompt seems late,
  that's the wait: lower `decisions.timeoutSec` or turn the feature off.
- **"that prompt isn't waiting any more":** the wait ran out, or the prompt was answered in the
  terminal. Answer it in the agent.
- **`vibe-rpc notch toggle` or `jump` says VibeNotch isn't running or is too old:** start it with
  `vibe-rpc notch`, or update it with `vibe-rpc notch install` (or `vibe-rpc upgrade`). The Linux
  VibeNotch and the Windows tray don't take these actions yet.
- **"Finished" banners don't show during Focus:** that's `notch.quietDuringFocus`; they show when
  the Focus ends. If they show during Focus anyway, VibeNotch can't read
  `~/Library/DoNotDisturb/DB/Assertions.json`; see [Quiet during Focus](vibenotch.md#quiet-during-focus).
- **macOS asks for VibeNotch's permissions again after an upgrade:** run `vibe-rpc notch sign`
  once ([Signing](vibenotch.md#signing)).
- **Windows: no dot in the notification area:** look under the **^** arrow. `vibe-rpc notch`
  restarts it. The tray is new and untested on real Windows; please report problems.

## Android app can't connect

- `vibe-rpc mobile status` shows whether the listener is on and which addresses your computer has.
- The phone and computer must reach each other: same Wi-Fi (not a guest network that isolates
  clients), the same Tailscale network, or USB with `adb reverse tcp:47476 tcp:47476` and host
  `127.0.0.1`.
- A firewall on the computer must allow incoming TCP on port 47476.
- After `vibe-rpc mobile rotate-token`, pair again.
- "Pair again to reconnect", or `mobile status` says it isn't listening: the phone was paired before
  the connection was encrypted. Update the app and vibe-rpc, then
  [pair again](android.md#phones-paired-before-the-connection-was-encrypted).
- "This isn't the PC you paired with": another device answered at that address, or your computer has
  a new certificate (`rotate-token`, or `~/.vibe-rpc` was deleted). In the second case, pair again.

## Starting over

```bash
vibe-rpc uninstall
vibe-rpc setup
```

Uninstall keeps your stats and config, so this only rewrites hooks, status lines and autostart.
