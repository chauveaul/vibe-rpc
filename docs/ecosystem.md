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

## noren

[noren](https://github.com/chauveaul/Noren) is a waybar-compatible status bar for macOS.

- **Colours:** VibeNotch's Auto look uses the `@define-color` palette and font from your noren
  style (`fg`, `accent`, `red`, `green`…), and recolours when you edit it
  ([how it picks colours](vibenotch.md#how-auto-picks-colours)).
- **Layout:** when noren runs a bar on the notched display, VibeNotch's side panels fit inside the
  `notch-margin` noren leaves free.
- **With makiwm:** the urgent mark on a waiting agent's window turns its workspace button in noren
  red.

### noren or waybar module

`vibe-rpc statusline --format waybar --watch` prints a waybar/noren JSON line each time your status
changes. The same config works in both:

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
cost and streak, and your plan limits. Each line also has `alt` (the agent), `percentage` (the
fullest plan limit) and these classes:

| Class | When |
| --- | --- |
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

`--template` sets the module's text while an agent is working, with the same
[variables](template-variables.md) as the card.

Without `--format`, `vibe-rpc statusline` prints one plain line (default `{sourcePretty} ·
{project} · {modelPretty} · {todayHours} today`) for tmux or a shell prompt. That is also the
command Claude Code and the Antigravity CLI run as their status line when usage limits are on.

## niri and other Linux compositors

On Linux, VibeNotch uses gtk-layer-shell on niri, Hyprland, Sway, KDE Plasma, river and Wayfire.
Clicking an alert focuses the agent's window through `niri msg` when `$NIRI_SOCKET` is set, and
through `hyprctl`, `swaymsg`, `kdotool`, `xdotool` or `wmctrl` elsewhere
([VibeNotch on Linux](vibenotch.md#linux)).
