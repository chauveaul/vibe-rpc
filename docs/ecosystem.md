# Ecosystem: makiwm, noren, waybar, niri

vibe-rpc fits into a few tools from the same author and the Linux desktops they mirror. None of
this needs setup beyond what's shown: VibeNotch finds the sockets on its own and works the same as
before when they aren't running.

## makiwm

[makiwm](https://github.com/chauveaul/makiwm) is a scrolling window manager for macOS, like niri.
VibeNotch connects to its socket (`$MAKIWM_SOCKET`, else `$NIRI_SOCKET`, else
`/tmp/makiwm-<uid>.sock`):

- Clicking an alert focuses the agent's own window, even on another workspace. If the agent's app
  has several windows, VibeNotch picks the one whose title contains the project name.
- VibeNotch notices when the agent's window is already focused, and hides while the makiwm
  Overview is open.
- While an agent waits for you, its window is marked urgent. The mark is cleared when you answer
  or focus the window.
- With `notch.display` set to `focused`, VibeNotch follows makiwm's focused display
  ([Which display](vibenotch.md#which-display)).
- Bind `vibe-rpc notch jump` and `vibe-rpc notch toggle` to keys in `config.kdl`. makiwm's `spawn`
  runs with a minimal `PATH`, so give the full path:

  ```kdl
  binds {
      Mod+N { spawn "/opt/homebrew/bin/vibe-rpc" "notch" "jump"; }
      Mod+Shift+N { spawn "/opt/homebrew/bin/vibe-rpc" "notch" "toggle"; }
  }
  ```

## noren

[noren](https://github.com/chauveaul/Noren) is a waybar-compatible status bar for macOS.

- **Colours:** VibeNotch's Auto look uses the `@define-color` palette and font from your noren
  style (`fg`, `accent`, `red`, `green`…), and recolours when you edit it
  ([how it picks colours](vibenotch.md#how-auto-picks-colours)).
- **Layout:** when noren runs a bar on the notched display, VibeNotch's side panels fit inside the
  `notch-margin` noren leaves free.
- **With makiwm:** the urgent mark on a waiting agent's window turns its workspace button in noren
  red.
- **On a display without a notch,** when noren runs a bar there, VibeNotch hides its resting pill
  and leaves live status to the bar's vibe-rpc module (below).

`vibe-rpc doctor` checks all of this on macOS
([Ecosystem checks](troubleshooting.md#ecosystem-checks-macos)).

### noren or waybar module

`vibe-rpc statusline --format waybar --watch` prints a waybar/noren JSON line each time your status
changes (it checks once a second). The same config works in both:

```jsonc
// ~/.config/noren/config.jsonc  (or ~/.config/waybar/config.jsonc)
"modules-right": ["custom/vibe-rpc", "clock"],
"custom/vibe-rpc": {
  "exec": "vibe-rpc statusline --format waybar --watch",
  "return-type": "json",
  "on-click": "vibe-rpc serve"
}
```

When an agent is working, the module shows the project and session time, for example
`vibe-rpc · 12m`. When an agent is waiting for you, it shows `Claude Code needs you`. When nothing
is running, the text is empty, which hides the module. The tooltip lists today's hours, tokens,
cost and streak, any waiting prompts, and one line per agent with limits, for example
`Claude 5h 42% · 7d 93%` or `Copilot mo 37/300`. Each line also has `alt` (the agent),
`percentage` (the fullest usage limit of any agent, 0–100; a Copilot count without an allowance
doesn't count) and these classes:

| Class | When |
| --- | --- |
| `working`, `thinking`, `compacting`, `waiting`, `dual`, `shipped` | The agent's status |
| `attention` | An agent is asking for permission or a reply |
| `idle`, `paused` | Nothing is running, or you paused vibe-rpc |
| `claude`, `codex`, `antigravity`, … | Which agent is active |
| `limit-high` | Some agent's usage limit is at 90 % or more ([Usage limits](vibenotch.md#usage-limits)) |
| `limit-reached` | Some agent's usage limit is at 100 % |

```css
/* ~/.config/noren/style.css */
#custom-vibe-rpc.attention { color: @yellow; }
#custom-vibe-rpc.limit-high { color: @red; }
```

`--template` sets the module's text while an agent is working, with the same
[variables](template-variables.md) as the card. Set `"on-click": "vibe-rpc notch toggle"` instead
to open VibeNotch's panel from the module on macOS ([Hotkeys](vibenotch.md#hotkeys)).

Without `--format`, `vibe-rpc statusline` prints one plain line (default `{sourcePretty} ·
{project} · {modelPretty} · {todayHours} today`) for tmux or a shell prompt. That is also the
command Claude Code and the Antigravity CLI run as their status line when usage limits are on.

## waybar, niri and other Linux compositors

On Linux, VibeNotch uses gtk-layer-shell on niri, Hyprland, Sway, KDE Plasma, river and Wayfire.
Clicking an alert focuses the agent's window through `niri msg` when `$NIRI_SOCKET` is set, and
through `hyprctl`, `swaymsg`, `kdotool`, `xdotool` or `wmctrl` elsewhere
([VibeNotch on Linux](vibenotch.md#linux)).

- **waybar's colours:** VibeNotch on Linux takes its palette from the `@define-color` tokens in
  waybar's `style.css`, the same way the macOS app reads noren's, and recolours within 3 seconds
  of an edit. `notch.theme: "mono"` turns it off.
- **niri urgency:** while an agent waits on you, VibeNotch marks its window urgent, so waybar's
  `niri/workspaces` module gives the workspace its `.urgent` class. The mark goes when you answer
  or focus the window.

```css
/* ~/.config/waybar/style.css */
#workspaces button.urgent { color: @red; }
```
