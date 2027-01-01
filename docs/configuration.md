# Configuration

Most settings are easiest to change in the browser: `vibe-rpc settings`. Changes apply without
restarting. Everything is stored in one JSON file, which you can also edit by hand.

## Where it lives

| OS | Config file |
| --- | --- |
| macOS | `~/Library/Application Support/vibe-rpc/config.json` |
| Linux | `$XDG_CONFIG_HOME/vibe-rpc/config.json` (default `~/.config/vibe-rpc/`) |
| Windows | `%APPDATA%\vibe-rpc\config.json` |

The file holds only what you changed. vibe-rpc deep-merges it onto its built-in defaults: objects
merge key by key, lists and plain values replace the default. The settings editor writes only the
keys you changed, so new defaults in later versions still reach you. If the file isn't valid JSON,
vibe-rpc logs it and runs on the defaults.

## Environment variables

| Variable | Purpose |
| --- | --- |
| `VIBE_RPC_CONFIG` | Use a different config file |
| `VIBE_RPC_DATA_DIR` | Where stats are stored (default `~/.vibe-rpc`) |
| `VIBE_RPC_STATE_DIR` | Where the daemon keeps its log and live state (default: a `vibe-rpc` folder in the system temp dir) |
| `VIBE_RPC_PORT` | Port for the local dashboard (default `47475`) |
| `VIBE_RPC_PRIVATE_LIST` | Use a different file for the `vibe-rpc private` list (default `private-list.json` in the data dir) |
| `VIBE_RPC_NO_AUTOSTART` | `1` stops hooks from starting the daemon |
| `VIBE_RPC_BIN` | The vibe-rpc binary VibeNotch should run, if it can't find it |
| `VIBENOTCH_MONITOR` | Linux VibeNotch: a monitor number or model to use instead of the primary one |

Agents' own variables are respected too: `CODEX_HOME`, `COPILOT_HOME`, `JCODE_HOME`,
`OPENCODE_CONFIG_DIR`, `XDG_CONFIG_HOME` and `CLAUDE_CONFIG_DIR` (for `.claude.json`).

## Discord application

| Key | Default | What it does |
| --- | --- | --- |
| `clientId` | `"1575595772760559656"` | The Discord application the card belongs to. The default is vibe-rpc's shared app. Use your own (from the Discord Developer Portal, 17–21 digits) to upload your own art |
| `appName` | `"Antigravity"` | The name Discord shows ("Playing …") for Antigravity sessions, and the fallback project name |
| `dynamicAppName` | `true` | Name the activity after the agent that's working (`Claude Code`, `Codex`…), or several agents when more than one is |
| `activityType` | `0` | `0` Playing, `2` Listening to, `3` Watching, `5` Competing in |
| `showElapsed` | `true` | Show the session timer on the card |
| `showPartySize` | `true` | Show "N of N" when several sessions run at once |

## Agents

| Key | Default | What it does |
| --- | --- | --- |
| `sources.<agent>` | `true` | Track this agent at all: stats, dashboard, notch. `false` stops vibe-rpc from reading its files. Agents: `antigravity`, `claude`, `opencode`, `codex`, `copilot`, `jcode`. `vibe-rpc setup` writes your choice here |
| `discordSources.<agent>` | `true` | Let a tracked agent appear on Discord. `false` keeps its stats but keeps it off the card |

## The card

The card's text comes from templates with `{variable}` placeholders
([Template variables](template-variables.md)). A `·` separator next to an empty value disappears,
so `{a} · {b}` with an empty `{b}` renders as just `{a}`. Discord cuts each line at 128
characters.

| Key | Default | What it does |
| --- | --- | --- |
| `presence.byStatus.<status>` | see below | The card for one status: `details` (first line), `state` (second line), `largeImageText` (image tooltip) and an optional `rotation` |
| `presence.byStatus.<status>.rotation` | idle and working have some | Extra frames that take turns with the main one every `rotationIntervalMs`. Each frame has `details`, `state`, `largeImageText` and `requires` |
| `…rotation[].requires` | none | A variable name, or a list of them. The frame only shows when all are non-empty and non-zero, e.g. `"requires": "goalLabel"` |
| `presence.largeImageText` | `"{modelPretty} · {allHours} coding · {streakLabel}"` | Image tooltip when the status doesn't set one |
| `presence.smallImageKey` | `"{statusIcon}"` | The small badge image (an asset key or URL; templates allowed) |
| `presence.smallImageText` | `"{statusVerbose}"` | The badge's tooltip |
| `presence.githubButton` | `true` | Add a "View on GitHub →" button for public repositories with a GitHub remote |
| `presence.buttons` | `[]` | Up to two `{ "label": …, "url": … }` buttons (http or https; templates allowed). The GitHub button counts toward the two |
| `presence.details`, `presence.state`, `presence.rotation` | unset | Fallback card for a status with no `byStatus` entry |
| `rotationIntervalMs` | `12000` | How long each rotation frame stays |

Statuses: `working`, `thinking`, `compacting`, `notification` (waiting on you), `idle`, `shipped`
(you just committed, pushed, tagged or opened a PR), `dual` (two agents at once). `stale` means
the session went away; `trigger` is a matched [command trigger](#command-triggers).

`vibe-rpc preview` prints every status with your config; `vibe-rpc status` shows the live card.

## Images

| Key | Default | What it does |
| --- | --- | --- |
| `gifBaseUrl` | `https://cdn.jsdelivr.net/gh/chauveaul/vibe-rpc@main/internal/server/assets/gifs` | Where Discord fetches the built-in GIFs from ([ADR 0005](adr/0005-gifs-from-jsdelivr.md)). Empty with your own `clientId`: built-in images map to Portal asset keys (`agy-working`…); upload them with `vibe-rpc assets export` |
| `statusAssets.<status>` | `/assets/gifs/agy-<status>.gif` | Antigravity's image per status, also the fallback for every agent, and the image for `dual`. A `/assets/gifs/…` path, an `https://` URL or a Portal asset key |
| `claudeStatusAssets`, `openCodeStatusAssets`, `codexStatusAssets`, `copilotStatusAssets`, `jcodeStatusAssets` | built-in GIFs | The same per agent |
| `modelAssets` | unset | Images by model, used when no status image matches: keys `neon`, `flashLite`, `flash`, `pro`, `fable`, `opus`, `sonnet`, `haiku` and `default` |
| `statusIcons.<status>` | `working`, `thinking`, `idle`… | What `{statusIcon}` (the small badge) resolves to per status. Empty means the status name |

## Timing

| Key | Default | What it does |
| --- | --- | --- |
| `updateIntervalMs` | `4000` | How often the daemon rebuilds the card (minimum 1000) |
| `minActivityGapMs` | `4000` | Minimum time between two writes to Discord |
| `maxActivityWrites` / `activityWindowMs` | `4` / `20000` | At most this many writes per window (Discord rate-limits presence updates) |
| `presenceKeepaliveSec` | 60 (desktop), 20 (arRPC) | Re-send an unchanged card this often so it doesn't expire |
| `rescanIntervalSec` | `300` | How often the daemon rescans transcripts (minimum 30) |
| `idleThresholdSec` | `60` | No activity for this long: the session is idle |
| `staleSessionMin` | `5` | No activity for this long: the session is gone (minimum 1) |
| `liveSessionThresholdSec` | `90` | A transcript written to this recently counts as a live session |
| `notificationWindowSec` | `8` | How long "waiting on you" stays before it falls back to idle |
| `shippedFrameSec` | `60` | How long the shipped card stays after a commit or push (`0` turns it off) |
| `idleWhenOpen` | `false` | Keep showing an idle card even when no live session or agent process is found |
| `processDetection` | `true` | Look for running Antigravity and Claude Code processes to keep an idle card up |
| `hideWhenStale` | `true` | Clear the card when the session is gone |
| `autostart` | `true` | Let hooks start the daemon when it isn't running (unless you ran `vibe-rpc stop`) |

## Goals and budget

| Key | Default | What it does |
| --- | --- | --- |
| `goals.dailyHours` | off | A daily active-time goal, shown as `{goalLabel}`. Takes precedence over the two below |
| `goals.dailyPrompts` | off | A daily prompt goal |
| `goals.weeklyHours` | off | A weekly active-time goal |
| `budget.monthly` | off | A monthly API-equivalent spend budget, shown as `{budgetLabel}` |
| `budget.warnAtPct` | `80` | Highlight the budget meter from this percentage |
| `budget.copilotPremiumRequests` | off | Your Copilot plan's monthly premium requests (e.g. `300` on Pro). Without it the Copilot limit shows a count, with no percentage or alerts ([Usage limits](vibenotch.md#usage-limits)) |

## Alerts

| Key | Default | What it does |
| --- | --- | --- |
| `notify.enabled` | `false` | A desktop notification when an agent starts waiting on you (skipped while VibeNotch runs) |
| `notify.onNotification` | `true` | Notify on "waiting on you" (the only event today) |
| `webhook.url` | unset | POST JSON `{event, source, project, model, ts}` here on status changes |
| `webhook.on` | `["shipped", "notification"]` | Which statuses fire the webhook: `shipped`, `notification`, `working`, `thinking`, `compacting`, `idle`, `stale`, `dual`, `trigger` |

## Command triggers

When an agent runs a shell command that matches a trigger, the card shows the trigger's text for
`triggerFrameSec` seconds. The command is matched in memory and never stored.

| Key | Default | What it does |
| --- | --- | --- |
| `triggers` | `[]` | A list of `{ "match": <regex, case-insensitive>, "details": …, "state": …, "largeImageText": … }` |
| `triggerFrameSec` | `20` | How long a trigger card stays |

```json
"triggers": [
  { "match": "^(go|cargo|npm) test", "details": "Running tests in {project}", "state": "{modelPretty}" }
]
```

## Privacy

| Key | Default | What it does |
| --- | --- | --- |
| `privacy.patterns` | `[]` | Folder names (the last path segment; `*` wildcards) to hide |
| `privacy.mode` | `"hidden"` | What a pattern match does: `hidden` or `name-only` (`public` also allowed) |
| `privacy.autoDetectGithubPrivate` | `false` | Ask `gh repo view` whether a repository is private on GitHub |
| `privacy.githubPrivateMode` | `"hidden"` | What a private GitHub repository gets |

A repository can also carry its own rule in a `.vibe-rpc.json` at its root:

```json
{ "visibility": "name-only", "projectName": "client-work" }
```

`visibility` is `public`, `name-only` or `hidden` (`"private": true` means hidden); `projectName`
replaces the folder name on the card. `vibe-rpc private on|off|name-only` writes the current
folder to a list in the data dir instead. The order of precedence is in
[Privacy and security](privacy.md#controlling-what-discord-shows).

## VibeNotch

| Key | Default | What it does |
| --- | --- | --- |
| `notch.enabled` | `false` | Keep VibeNotch running (`vibe-rpc notch` / `notch off` set it) |
| `notch.finishAlerts` | `true` | A short banner when an agent finishes a turn of 10 seconds or more |
| `notch.limitResetAlerts` | `true` | A banner when a 5-hour or weekly limit resets after use |
| `notch.theme` | `"auto"` | `auto`: the `@define-color` palette of noren's style sheet on macOS, or waybar's on Linux, when there is one, else monochrome. `mono`: always the built-in palette. The dashboard pages follow it too ([Look](vibenotch.md#look)) |
| `notch.display` | `"builtin"` | macOS: `builtin` (the notched display), `main` (the one with the menu bar) or `focused` (follows makiwm) ([Which display](vibenotch.md#which-display)) |
| `notch.quietDuringFocus` | `true` | macOS: hold "finished" and "limit reset" banners while a Focus is on ([Quiet during Focus](vibenotch.md#quiet-during-focus)) |
| `notch.edge` | `"top"` | Linux: `top`, `bottom`, `left` or `right` |
| `notch.offset` | centred (`0.5`) | Linux: position along the edge, 0 (left or top) to 1 (right or bottom) |
| `decisions.enabled` | `false` | macOS, Claude Code: answer permission prompts from VibeNotch with Allow once / Deny ([details](vibenotch.md#allow-or-deny-from-the-notch)) |
| `decisions.timeoutSec` | `30` | How long the hook holds a prompt for your click before Claude Code asks in the terminal, 5–120 |

## Android app

| Key | Default | What it does |
| --- | --- | --- |
| `mobile.enabled` | `false` | Serve the read-only feed on the LAN (`vibe-rpc mobile pair` / `off`) |
| `mobile.port` | `47476` | Its port |
| `mobile.token` | generated | The bearer token the app sends. `vibe-rpc mobile rotate-token` replaces it, and the certificate in `~/.vibe-rpc/mobile-tls.pem` |

## README sync

| Key | Default | What it does |
| --- | --- | --- |
| `readmeSync.enabled` | `false` | Let the daemon push PNG cards on a schedule (`vibe-rpc readme-sync setup`) |
| `readmeSync.remote` | unset | `owner/repo` (pushed over SSH) or a git URL |
| `readmeSync.branch` | `"vibe-rpc-stats"` | The orphan branch, force-pushed with a single commit |
| `readmeSync.intervalMin` | `60` | Minutes between syncs (minimum 5) |
| `readmeSync.scale` | `2` | PNG pixel density, 1–4 |
| `readmeSync.cards` | `["activity"]` | Which cards: `activity` (the heatmap), `card` |
