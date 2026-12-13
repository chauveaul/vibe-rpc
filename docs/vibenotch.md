# VibeNotch

VibeNotch is a small live panel. On macOS it sits around the MacBook notch; on Linux it docks to a
screen edge; on Windows it is an icon in the notification area. All three read the same feed as
`vibe-rpc notch-feed` ([ADR 0002](adr/0002-notch-feed.md)). The macOS and Linux panels show:

- **While an agent works:** the status GIF and the session timer on either side of the notch.
- **On hover:** your Discord card, today's stats, a Limits card and buttons for pause, dashboard,
  settings and Wrapped.
- **When an agent asks for permission or asks a question:** the panel drops down with one row per
  agent. Clicking a row takes you to that agent's terminal or editor. On macOS, Claude Code
  prompts can also be answered from the row ([Allow or deny from the notch](#allow-or-deny-from-the-notch)).
- **Plan limits:** a warning at 90 %, 95 % and 100 % of any agent's limit, and a green banner when
  a Claude Code or Antigravity limit resets after use, including resets that happened while your
  computer was asleep (shown when you wake and unlock it). `notch.limitResetAlerts` turns the
  reset banner off.
- **Finished turns:** a short banner when an agent finishes a turn that ran for 10 seconds or more,
  unless you're already in its terminal or editor. `notch.finishAlerts` turns it off.

![VibeNotch while an agent works: the status art with a ×3 badge for three running sessions on the left of the notch, activity bars and the 46:12 session timer on the right](https://raw.githubusercontent.com/chauveaul/vibe-rpc/main/assets/screenshots/notch-live.png)

![The expanded panel: the Discord card for a Claude Code session, today's tokens, cost and streak, limit bars for Claude, Antigravity, Codex and Copilot, and the action buttons](https://raw.githubusercontent.com/chauveaul/vibe-rpc/main/assets/screenshots/notch-expanded.png)

![Two alert rows below the notch: Claude Code asks permission to run go test in vibe-rpc, Codex asks a question in makiwm](https://raw.githubusercontent.com/chauveaul/vibe-rpc/main/assets/screenshots/notch-alerts.png)

![A usage-limit warning banner: Claude 5h limit at 95 %, resetting in 48 minutes](https://raw.githubusercontent.com/chauveaul/vibe-rpc/main/assets/screenshots/notch-limit.png)

![A green banner: the Antigravity 5h limit (Gemini pool) has reset and is ready to use](https://raw.githubusercontent.com/chauveaul/vibe-rpc/main/assets/screenshots/notch-limit-reset.png)

![A green banner: Claude Code finished a 2m 14s turn in vibe-rpc](https://raw.githubusercontent.com/chauveaul/vibe-rpc/main/assets/screenshots/notch-finished.png)

```bash
vibe-rpc notch           # turn it on
vibe-rpc notch off       # turn it off
```

The daemon keeps it running across logins while `notch.enabled` is on, and relaunches it after an
upgrade.

## Usage limits

The Limits card has one row per limit window the feed's `limits` list reports, for every agent:

| Agent | Windows | Where vibe-rpc gets them |
| --- | --- | --- |
| Claude Code | 5-hour and weekly | Its status line, once **Claude Code usage limits** is on in Settings ([Getting started](getting-started.md#usage-limits)) |
| Antigravity CLI | 5-hour and weekly, Gemini or third-party pool | Its status line, once **Antigravity CLI usage limits** is on. Until then the row shows active time in the last 5 hours |
| Codex | 5-hour and weekly on Plus and Pro, one 30-day window on the free plan | The rate limits Codex writes into its session logs (`$CODEX_HOME/sessions`). Nothing to set up; the row appears after your next Codex turn |
| Copilot CLI | This month's premium requests, reset on the 1st at 00:00 UTC | The requests Copilot CLI on this computer used this month, from `$COPILOT_HOME/session-state` |

Copilot CLI doesn't store your plan's allowance, so the Copilot row shows a count (`37 req`) and
raises no warnings until you set `budget.copilotPremiumRequests` (in Settings: **Copilot premium
requests**, for example 300 on Pro). Then it shows `37/300` with a bar and warns at 90 %. Copilot
in editors, on github.com or on another computer uses the same allowance but isn't counted.

The same list feeds the dashboard's usage quotas, the waybar/noren module
([Ecosystem](ecosystem.md#noren-or-waybar-module)) and the warnings above. Only agents you track
(**Settings → Agents**) are read. The Android app and the Windows tray's limit alerts still cover
Claude Code and Antigravity only.

## Allow or deny from the notch

On macOS, VibeNotch can answer a Claude Code permission prompt for you: the alert row shows the
exact command, file or URL the agent wants to use, with **Allow once** and **Deny** buttons and a
countdown. It's off by default. Turn it on in **Settings → VibeNotch** ("Answer Claude Code
permission prompts from the notch"), or in the config:

```json
"decisions": { "enabled": true, "timeoutSec": 30 }
```

![A decision row: Claude Code wants to use Bash for git push origin feature/notch-snapshots in vibe-rpc, with 26 seconds left and Allow once and Deny buttons](https://raw.githubusercontent.com/chauveaul/vibe-rpc/main/assets/screenshots/notch-decide.png)

How it works: when Claude Code raises a permission prompt and VibeNotch is running, vibe-rpc's
`PermissionRequest` hook holds the prompt for up to `decisions.timeoutSec` seconds (default 30,
5 to 120) and waits for your click. VibeNotch passes the click to the hook with the hidden
`vibe-rpc decide <request-id> allow|deny` command. **Allow once** allows this one call; it adds
nothing to Claude Code's permission rules. **Deny** refuses it with the message "Denied from
VibeNotch".

Claude Code shows its own prompt only after the hook answers. So while this is on, the prompt
reaches your terminal after the wait runs out, not straight away. If you don't click, or anything
goes wrong, the hook gives no answer and Claude Code asks you as usual. Nothing is ever allowed
without a click.

The buttons don't appear (and the hook doesn't wait) when:

- the setting is off, VibeNotch isn't running, or you're not on macOS;
- the agent isn't Claude Code (the table below says why);
- the tool is `AskUserQuestion`, `ExitPlanMode` or `Monitor`, whose approval carries more than a
  yes or no;
- the command or input is longer than 300 characters, since you should see all of what you
  approve.

Other agents keep the plain alert that jumps to their window:

| Agent | Can its hook answer a prompt? |
| --- | --- |
| Claude Code | Yes, through `PermissionRequest` |
| Codex | Its `PermissionRequest` hook could, but vibe-rpc installs it with a 5-second timeout, and changing that makes Codex ask you to trust the hook again. Not yet |
| Copilot CLI | Its `permissionRequest` hook fires before Copilot checks its own permissions, not only when you'd see a prompt. Not used |
| OpenCode | Permissions go through an in-process plugin API, not a hook's output. Not used |
| Antigravity, jcode | They have no event for a prompt you'd see; answering on their pre-tool hook would hold every tool call. Not used |

The security model is in [Privacy and security](privacy.md#answering-prompts-from-the-notch).

## Hotkeys

vibe-rpc never grabs keys itself. Two commands drive a running VibeNotch, for whatever owns your
keyboard to bind:

```bash
vibe-rpc notch toggle   # open the panel, or close it when it's open
vibe-rpc notch jump     # focus the agent that has waited longest, like clicking its alert
```

They talk to VibeNotch over a Unix socket, `<stateDir>/notch.sock` (owner-only, and VibeNotch
checks the caller's user id). This works with the macOS app; the Linux VibeNotch and the Windows
tray don't take these actions yet. If you set `VIBE_RPC_STATE_DIR`, set it for VibeNotch and your
hotkey tool alike.

Examples. Hotkey daemons often start commands with a minimal `PATH`, so use the absolute path
(`command -v vibe-rpc` prints it; Homebrew on Apple Silicon puts it in `/opt/homebrew/bin`).

[makiwm](https://github.com/chauveaul/makiwm), in `config.kdl`:

```kdl
binds {
    Mod+N { spawn "/opt/homebrew/bin/vibe-rpc" "notch" "jump"; }
    Mod+Shift+N { spawn "/opt/homebrew/bin/vibe-rpc" "notch" "toggle"; }
}
```

[skhd](https://github.com/koekeishiya/skhd), in `~/.skhdrc`:

```text
alt - n : vibe-rpc notch jump
```

Raycast: a script command, then give it a hotkey in Raycast's settings:

```bash
#!/bin/bash
# @raycast.schemaVersion 1
# @raycast.title Jump to waiting agent
# @raycast.mode silent
/opt/homebrew/bin/vibe-rpc notch jump
```

noren, in the vibe-rpc module ([Ecosystem](ecosystem.md#noren-or-waybar-module)):

```jsonc
"on-click": "vibe-rpc notch toggle"
```

## macOS

Requires macOS 14 or later. It needs no Accessibility or Screen Recording permission.

- **Homebrew** installs VibeNotch.app with vibe-rpc, and `brew upgrade` updates both.
- **Other installs:** `vibe-rpc notch install` downloads VibeNotch.app from the latest release
  into `~/Applications` and checks its SHA-256. `vibe-rpc upgrade` updates it with the binary.
- **From source** (requires Xcode): `macos/VibeNotch/build-app.sh --install`.

VibeNotch finds the vibe-rpc binary from the `--vibe-rpc` argument `vibe-rpc notch` passes, then
`$VIBE_RPC_BIN`, then the last path that worked, then `/opt/homebrew/bin`, `/usr/local/bin`,
`~/.local/bin` and `~/go/bin`.

### Look

VibeNotch draws its panel as rounded islands: a soft veil fill, a thin outline and a monospace
font for numbers. Pick the look in **Settings → VibeNotch** (`notch.theme`):

- **Auto** (the default) uses [noren](ecosystem.md#noren)'s palette and font when you have it set
  up, and Monochrome otherwise.
- **Monochrome** (`mono`) keeps the built-in palette, which matches the dashboard.

| Monochrome | A noren palette |
| --- | --- |
| ![The expanded panel in the built-in monochrome palette](https://raw.githubusercontent.com/chauveaul/vibe-rpc/main/assets/screenshots/notch-expanded.png) | ![The expanded panel in a noren palette, with blue-grey text, a blue goal bar and pastel status colours](https://raw.githubusercontent.com/chauveaul/vibe-rpc/main/assets/screenshots/notch-expanded-palette.png) |
| ![Alert rows in the monochrome palette, with yellow Permission and Question badges](https://raw.githubusercontent.com/chauveaul/vibe-rpc/main/assets/screenshots/notch-alerts.png) | ![Alert rows in a noren palette, with pale yellow badges and blue-grey details](https://raw.githubusercontent.com/chauveaul/vibe-rpc/main/assets/screenshots/notch-alerts-palette.png) |

Both looks follow the Increase Contrast and Reduce Motion accessibility settings. With Reduce
Motion, VibeNotch fades instead of springing, and the activity bars stop moving.

The dashboard, Settings and Wrapped pages use the same design tokens. They load `/theme.css`
from the local server, which vibe-rpc builds from the same choice: with Auto and a style sheet,
the sheet's palette as it is (light if its background is light); with Monochrome or no sheet, the
built-in palette, dark or light to match your system. Both raise contrast under the system's
Increase Contrast setting. The pages pick up an edit to the sheet on the next page load.

### How Auto picks colours

With Auto, VibeNotch looks for a style sheet every 3 seconds: the one noren reports over its socket
when noren is running, else `~/.config/noren/style.css`, else `~/.config/waybar/style.css`. It
reads its `@define-color` tokens, following `@import`s and skipping `@media` blocks (the notch
is always dark), and recolours when the file changes. The notch shape itself stays black.

| VibeNotch token | Names it looks for, in order |
| --- | --- |
| foreground | `fg`, `foreground`, `text`, `fg0`, then `window#waybar { color }` |
| dimmed text | `fg-dim`, `fg_dim`, `subtext0`, `subtext`, `muted`, `comment` |
| outline | `edge`, `border`, `outline` |
| fills | `veil`, `veil2` |
| accent | `accent`, `primary`, `active`, `lavender`, then the focused workspace button's background |
| text on accent | `on-accent`, `on_accent` |
| status colours | `green`/`success`/`color2`, `yellow`/`warning`/`peach`/`color3`, `orange`/`peach`, `red`/`critical`/`error`/`color1`, `blue`/`info`/`sapphire`/`color4`, `magenta`/`purple`/`mauve`/`color5`, `pink`/`flamingo`/`rosewater` |
| numbers font | the first installed family in the first `font-family` |

A sheet without a foreground colour falls back to Monochrome; missing tokens fall back to values
derived from the foreground or to the built-in palette. The design is in
[ADR 0006](adr/0006-vibenotch-theming.md).

### Which display

`notch.display` (**Settings → VibeNotch → Display**) picks the screen:

- **`builtin`** (the default): the display with the notch. With the lid closed, or on a Mac
  without a notch, the built-in display, else the main one.
- **`main`**: the display with the menu bar.
- **`focused`**: the display [makiwm](ecosystem.md#makiwm) says is focused. It falls back to
  `builtin` when makiwm isn't running.

An open panel doesn't jump to another screen; it moves once it closes. On a display without a
notch VibeNotch sits at the top centre as a pill. If noren runs a bar along the top of that
display, VibeNotch leaves live status to the bar: it hides its resting pill and ears and only
draws alerts, banners and the panel. Add the [vibe-rpc module](ecosystem.md#noren-or-waybar-module)
to the bar to keep live status in view. With nothing to hover, open the panel with
`vibe-rpc notch toggle` (for example from the module's `on-click`).

### Quiet during Focus

With `notch.quietDuringFocus` on (the default), "finished" and "limit reset" banners wait while a
macOS Focus (Do Not Disturb, Work, Sleep…) is on. When it ends you get one "finished" banner per
agent and project. Permission prompts, questions and limit warnings still show.

There's no public API for Focus, so VibeNotch reads the file macOS keeps it in,
`~/Library/DoNotDisturb/DB/Assertions.json`. The format is undocumented and may change. macOS may
require **Full Disk Access** to read that folder: if VibeNotch can't read it, banners show as
usual. To grant it, add VibeNotch in **System Settings → Privacy & Security → Full Disk Access**.
Sign VibeNotch first ([below](#signing)), or macOS forgets the grant at the next upgrade.

### Signing

Releases sign VibeNotch.app ad hoc. An ad-hoc signature changes with every build, and macOS ties
the permissions it granted an app (Full Disk Access, keychain answers…) to that signature, so each
upgrade quietly drops them. To give VibeNotch a stable identity:

```bash
vibe-rpc notch sign
```

It creates a self-signed code signing certificate, `vibe-rpc-cert`, in your login keychain if
there isn't one (macOS asks for your password to trust it), re-signs VibeNotch.app with it and
relaunches it. If macOS asks whether codesign may use the key, choose **Always Allow**. After
that, `vibe-rpc notch`, `notch install` and the daemon re-sign each new version before launching
it. They never create the certificate themselves, and an app signed with a Developer ID is left
alone. The reasoning is in [ADR 0007](adr/0007-vibenotch-signing.md).

Self-signing doesn't satisfy Gatekeeper, which only matters if you download the zip in a browser.
The release workflow can sign and notarize the app with a Developer ID; it does so only when the
project's Apple secrets are set.
## Linux

On Linux, VibeNotch docks to a screen edge and uses the macOS design: 60 px ears with the
activity bars and a compact timer (`4:05`, or `1h23` past an hour) while an agent works, and the
same panel, alerts and banners on hover. Its Limits card shows the feed's `limits` rows, and limit
warnings cover every agent in that list.

It starts at the top centre. Drag it along an edge, or onto another edge, to move it. On the left
and right edges it turns vertical: the timer runs along the edge and the panel opens sideways. You
can also right-click it, choose an edge in **Settings → VibeNotch**, or set it from the terminal:

```bash
vibe-rpc notch move left 0.3    # left edge, 30 % of the way down (0 is the top, 1 the bottom)
```

It comes inside the vibe-rpc binary, so it always matches it. It runs with your system's Python and
GTK:

| Distro | Install |
| --- | --- |
| Arch | `sudo pacman -S python-gobject gtk3 gtk-layer-shell` |
| Debian / Ubuntu | `sudo apt install python3-gi python3-gi-cairo gir1.2-gtk-3.0 gir1.2-gtklayershell-0.1` |
| Fedora | `sudo dnf install python3-gobject gtk3 gtk-layer-shell` |
| Nix | Nothing to install: the package brings them |

`vibe-rpc notch install` checks that they're there.

- **Colours:** with `notch.theme` on `auto` (the default), VibeNotch takes its palette from the
  `@define-color` tokens in waybar's `style.css`, read with the same rules as on macOS
  ([how it picks colours](#how-auto-picks-colours)). It looks where waybar does:
  `$XDG_CONFIG_HOME/waybar/style.css`, `~/.config/waybar/style.css`, then each of
  `$XDG_CONFIG_DIRS` (default `/etc/xdg`). It checks the sheet and its imports every 3 seconds and
  recolours when they change. Without a sheet, or with `notch.theme` set to `mono`, it uses the
  built-in palette.
- **Wayland compositors with layer-shell** (Hyprland, Sway, KDE Plasma, niri, river, Wayfire) get
  a native overlay through gtk-layer-shell.
- **GNOME and X11** get an X11 overlay window. On GNOME it runs through XWayland.
- **Clicking an alert** switches to the agent's terminal or editor on Hyprland, Sway, niri, KDE
  (with `kdotool`) and X11 (with `xdotool` or `wmctrl`). Elsewhere a click dismisses the alert,
  and VibeNotch can't tell which window is in front, so alerts stay up while you're in the agent's
  terminal.
- **niri:** while an agent waits on you, VibeNotch marks its window urgent (`niri msg action
  set-window-urgent`), so waybar's `niri/workspaces` module highlights the workspace. The mark is
  cleared when you answer or dismiss the prompt, and niri clears it when you focus the window. It
  only marks a window when it can tell which one belongs to the agent.
- **Multiple monitors:** it uses the primary monitor. Set `VIBENOTCH_MONITOR` to a monitor's
  number or model to pick another.
- **macOS only for now:** Allow / Deny, hotkey actions, display choice and quiet during Focus.

If it doesn't appear, check `vibenotch.log` in the state directory (`$VIBE_RPC_STATE_DIR`, by
default `vibe-rpc` in the system temp dir) and see [Troubleshooting](troubleshooting.md#vibenotch).

## Windows

New, and not yet tested on a real Windows machine: please
[report](https://github.com/chauveaul/vibe-rpc/issues) what you see.

On Windows, VibeNotch is an icon in the notification area, built into vibe-rpc: there's nothing to
install (`vibe-rpc notch install` says so). `vibe-rpc notch` starts it as the hidden
`vibe-rpc notch-tray` command, and the daemon keeps it running. It may start under the **^**
arrow; drag it onto the taskbar to keep it in view.

- **The dot:** green while an agent works, amber when one waits on you, grey when idle, and grey
  with pause bars while paused.
- **Hover** for a tooltip with the status, agent, project, session time and today's hours.
- **Click** (either button) for a menu: **Pause 30m** (or **Resume**), **Dashboard**,
  **Settings** and **Turn off** (which runs `vibe-rpc notch off`).
- **Notifications** (Windows toasts) for permission prompts and questions, finished turns,
  Claude Code and Antigravity limits at 90 %, 95 % and 100 %, and limit resets. A prompt or
  finished turn isn't shown when the agent's window is in front. Each limit alert shows once per
  threshold and reset; the tray remembers them in `vibenotch-tray.json` in the state dir, so a
  restart doesn't repeat them.

`notch.finishAlerts` and `notch.limitResetAlerts` work as on the other platforms. Hotkey actions,
Allow / Deny and the macOS and Linux display settings don't apply.

## Previewing layouts

Both panel apps take `--preview MODE` to pin a shape with sample data: `live`, `expanded`,
`alert`, `alert2`, `limit90`, `limit95`, `limit100`, `finished` and `reset`. The macOS app also
has `decide`, an alert with Allow once / Deny buttons. Useful for screenshots and when changing
the layout:

```bash
cd macos/VibeNotch && swift run VibeNotch --vibe-rpc "$(command -v vibe-rpc)" --preview alert2
python3 linux/vibenotch --vibe-rpc "$(command -v vibe-rpc)" --preview expanded --edge left
```

`VIBENOTCH_DRYRUN=<file>` makes the buttons append the command they would run to the file
instead of running it.

## The feed contract

Every client decodes the same JSON, so the feed has golden fixtures in `testdata/notchfeed/`:

- `minimal.json`: a fresh install with nothing tracked yet;
- `full.json`: every field filled;
- `legacy.json`: a feed from v2.2.0, which current clients must still read.

`TestNotchFeedGolden` in `internal/server` fails when `NotchFeed` and the fixtures disagree. After
changing the feed, fill the new field in `fullNotchFeed` (in `notchfeed_golden_test.go`) and
regenerate:

```bash
UPDATE_GOLDEN=1 go test ./internal/server -run TestNotchFeedGolden
```

Then check the clients still decode them: `swift test` in `macos/VibeNotch`
(`NotchFeedFixtureTests`), `python3 -m pytest linux/vibenotch/tests` (`test_feed_contract.py`) and
`./gradlew :app:testDebugUnitTest` in `android/` (`NotchFeedFixtureTest`). CI runs all three.
New fields should be optional, so older apps keep working against a newer vibe-rpc.
