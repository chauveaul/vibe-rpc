# VibeNotch

VibeNotch is a small live panel. On macOS it sits around the MacBook notch; on Linux it docks to a
screen edge. Both read the same feed from `vibe-rpc notch-feed`
([ADR 0002](adr/0002-notch-feed.md)) and show the same things:

- **While an agent works:** the status GIF and the session timer on either side of the notch.
- **On hover:** your Discord card, today's stats, usage bars and buttons for pause, dashboard,
  settings and Wrapped.
- **When an agent asks for permission or asks a question:** the panel drops down with one row per
  agent. Clicking a row takes you to that agent's terminal or editor.
- **Plan limits:** a warning at 90 %, 95 % and 100 % of a 5-hour or weekly limit, and a green
  banner when a limit resets after use, including resets that happened while your computer was
  asleep (shown when you wake and unlock it). `notch.limitResetAlerts` turns the banner off.
- **Finished turns:** a short banner when an agent finishes a turn that ran for 10 seconds or more,
  unless you're already in its terminal or editor. `notch.finishAlerts` turns it off.

![VibeNotch while an agent works](https://raw.githubusercontent.com/chauveaul/vibe-rpc/main/assets/screenshots/notch-live.png)

![The expanded panel](https://raw.githubusercontent.com/chauveaul/vibe-rpc/main/assets/screenshots/notch-expanded.png)

![Permission alerts](https://raw.githubusercontent.com/chauveaul/vibe-rpc/main/assets/screenshots/notch-alerts.png)

Usage bars need the usage-limit status lines turned on in Settings
([Getting started](getting-started.md#usage-limits)).

```bash
vibe-rpc notch           # turn it on
vibe-rpc notch off       # turn it off
```

The daemon keeps it running across logins while `notch.enabled` is on.

## macOS

Requires macOS 14 or later. It needs no Accessibility or Screen Recording permission. On a Mac
without a notch (or on an external display) it sits at the top centre of the screen.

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

Both looks follow the Increase Contrast and Reduce Motion accessibility settings. With Reduce
Motion, VibeNotch fades instead of springing, and the activity bars stop moving.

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

## Linux

On Linux, VibeNotch docks to a screen edge. It starts at the top centre. Drag it along an edge, or
onto another edge, to move it. On the left and right edges it turns vertical: the timer runs along
the edge and the panel opens sideways. You can also right-click it, choose an edge in **Settings →
VibeNotch**, or set it from the terminal:

```bash
vibe-rpc notch move left 0.3    # left edge, 30 % of the way down (0 is the top, 1 the bottom)
```

The Linux VibeNotch uses its own dark palette; the Auto look and the makiwm integration are macOS
only for now.

It comes inside the vibe-rpc binary, so it always matches it. It runs with your system's Python and
GTK:

| Distro | Install |
| --- | --- |
| Arch | `sudo pacman -S python-gobject gtk3 gtk-layer-shell` |
| Debian / Ubuntu | `sudo apt install python3-gi python3-gi-cairo gir1.2-gtk-3.0 gir1.2-gtklayershell-0.1` |
| Fedora | `sudo dnf install python3-gobject gtk3 gtk-layer-shell` |
| Nix | Nothing to install: the package brings them |

`vibe-rpc notch install` checks that they're there.

- **Wayland compositors with layer-shell** (Hyprland, Sway, KDE Plasma, niri, river, Wayfire) get
  a native overlay through gtk-layer-shell.
- **GNOME and X11** get an X11 overlay window. On GNOME it runs through XWayland.
- **Clicking an alert** switches to the agent's terminal or editor on Hyprland, Sway, niri, KDE
  (with `kdotool`) and X11 (with `xdotool` or `wmctrl`). Elsewhere a click dismisses the alert,
  and VibeNotch can't tell which window is in front, so alerts stay up while you're in the agent's
  terminal.
- **Multiple monitors:** it uses the primary monitor. Set `VIBENOTCH_MONITOR` to a monitor's
  number or model to pick another.

If it doesn't appear, check `vibenotch.log` in the state directory (`$VIBE_RPC_STATE_DIR`, by
default `vibe-rpc` in the system temp dir) and see [Troubleshooting](troubleshooting.md#vibenotch).

## Previewing layouts

Both apps take `--preview MODE` to pin a shape with sample data: `live`, `expanded`, `alert`,
`alert2`, `limit90`, `limit95`, `limit100`, `finished` and `reset`. Useful for screenshots
and when changing the layout:

```bash
cd macos/VibeNotch && swift run VibeNotch --vibe-rpc "$(command -v vibe-rpc)" --preview alert2
python3 linux/vibenotch/vibenotch.py --vibe-rpc "$(command -v vibe-rpc)" --preview expanded --edge left
```

`VIBENOTCH_DRYRUN=<file>` makes the buttons append the command they would run to the file
instead of running it.
