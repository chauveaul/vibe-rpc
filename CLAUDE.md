# vibe-rpc: notes for coding agents

vibe-rpc is a Go CLI and background daemon that turns coding-agent hook events into Discord Rich
Presence, local stats and a live feed for status clients. Read `CONTRIBUTING.md` for the package
map and conventions, and `docs/adr/` before changing architecture. The user docs are an mdBook in
`docs/` (`mdbook serve`).

## How it fits together

```
agent hook ──> vibe-rpc hook <event> ──> session state (state dir, JSON)
                                              │
transcripts ──> scanner ──> aggregate (~/.vibe-rpc)
                                              │
                                   daemon (vibe-rpc daemon)
                      ┌───────────────────────┼─────────────────────────────┐
              Discord IPC (card)     server.BuildNotchFeed()          localhost dashboard
                                      │            │          │        (127.0.0.1:47475)
                     vibe-rpc notch-feed   mobile SSE      statusline
                     (JSON lines, stdout)  (LAN, token)    --format waybar
                        │         │            │                │
                  VibeNotch    Linux notch   Android app    waybar / noren
                  (macOS)      (Python/GTK)  (Kotlin)       custom module
```

- **Hooks** (`internal/hook`) give live state: what the agent is doing right now. They must
  always print the ack their host expects (`hook.OutputFor`) and never block a tool call.
- **Transcripts** (`internal/scanner`) give history and stats: tokens, cost, time, streaks.
- **The daemon** (`internal/daemon`) merges both, applies privacy (`internal/privacy`), picks a
  card (`internal/presence`, `internal/format`) and writes it to Discord.
- **The notch feed** (`internal/server/notchfeed.go`) is one JSON snapshot, rebuilt every
  second. VibeNotch and the Linux notch run `vibe-rpc notch-feed` as a child process and read
  its stdout; the Android app gets the same snapshot from `GET /api/mobile/stream` (SSE).

## The feed contract

`server.NotchFeed`'s JSON field names are decoded by three clients in three languages:

- Swift: `macos/VibeNotch/Sources/VibeNotchCore/NotchFeed.swift`
- Python: `linux/vibenotch/vibenotch/feed.py`
- Kotlin: `android/app/src/main/java/dev/viberpc/android/model/Models.kt`

Adding a field is safe. Renaming, removing or changing the type of one breaks every client that
isn't updated in the same change. Change all of them together, and keep old fields until the
clients that read them are gone.

## Commands

```sh
gofmt -l .                 # must print nothing
go vet ./...
go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0 run   # settings: .golangci.yml
go test ./...
uvx ruff@0.17.7 check linux/vibenotch                         # settings: linux/vibenotch/ruff.toml
(cd macos/VibeNotch && swift format lint --strict -r Sources Tests)   # settings: .swift-format
(cd android && ./gradlew :app:ktlintCheck)                    # settings: android/.editorconfig
go run ./cmd/vibe-rpc vars # template variables (python3 scripts/gen-template-vars.py regenerates the docs page)
mdbook build               # the docs site
```

## Running the clients

- **VibeNotch (macOS 14+, Xcode):** `macos/VibeNotch/build-app.sh --install`, then
  `vibe-rpc notch`. For a quick loop: `cd macos/VibeNotch && swift run VibeNotch --vibe-rpc
  "$(command -v vibe-rpc)" --preview expanded`.
- **Linux notch (Python 3, PyGObject, GTK 3):** `python3 linux/vibenotch --vibe-rpc
  "$(command -v vibe-rpc)" [--preview MODE] [--edge left]`. The binary embeds the package
  (`linux/vibenotch/embed.go`); `vibe-rpc notch` runs the embedded copy.
- **Android (JDK 17, Android SDK):** `cd android && ./gradlew :app:assembleDebug`, then
  `vibe-rpc mobile pair` on the computer.
- **waybar / noren:** `vibe-rpc statusline --format waybar --watch`.

`--preview MODE` pins a shape with sample data, so you can check a layout without a live agent.
Both notch apps accept the same modes: `live`, `expanded`, `alert` (one prompt), `alert2` (two
prompts), `limit90`, `limit95`, `limit100`, `finished` and `reset`. `VIBENOTCH_DRYRUN=<file>`
logs button actions to the file instead of running them. `VIBE_RPC_BIN` points either app at a
vibe-rpc binary when `--vibe-rpc` isn't given.

The notch screenshots in `assets/screenshots/notch-*.png` come from VibeNotch's snapshot mode,
which renders each shape offscreen (SwiftUI `ImageRenderer`, 2x, transparent outside the shape)
from a fixed demo feed (`Sources/VibeNotch/Snapshot.swift`) and exits: no window, socket or feed
process, and nothing read from the screen. From the repo root:
`macos/VibeNotch/.build/debug/VibeNotch --snapshot assets/screenshots` after `swift build` in
`macos/VibeNotch` (or `cd macos/VibeNotch && swift run VibeNotch --snapshot ../../assets/screenshots`).
It writes `notch-{live,expanded,alerts,decide,limit,limit-reset,finished}.png` in mono and the
same names with `-palette` in a fixed noren-style palette; `--theme mono|palette` writes one set.
Agent logos come from the apps installed on the machine, as in the real notch.

## Tests

Go tests sit next to the code (`internal/<pkg>/*_test.go`, `cmd/vibe-rpc/*_test.go`). Tests that
touch config, state or data directories set `VIBE_RPC_CONFIG`, `VIBE_RPC_STATE_DIR` and
`VIBE_RPC_DATA_DIR` (and `HOME` when agent files are involved) to temp dirs with `t.Setenv`;
never read the real ones. CI (`.github/workflows/ci.yml`) runs
gofmt, golangci-lint (for each GOOS), ruff and swift-format, `go vet` and `go test` on Linux and macOS, the Linux notch's pytest suite
(`python3 -m pytest linux/vibenotch/tests`, no GTK needed), VibeNotch's `swift test`, a cross-build
of every release target, and the Nix build.

## Releasing

The version comes from the tag: GoReleaser sets `internal/paths.Version` through ldflags. Bump
`version` in `nix/package.nix` (the release workflow refuses a tag that doesn't match), commit,
tag `vX.Y.Z` and push the tag. `.github/workflows/release.yml` then builds the binaries, the
VibeNotch zip, the Homebrew formula and the AUR package. The full list is
`docs/release-checklist.md`; `CHANGELOG.md` comes from `git cliff`.

## Ground rules

- Never store or log prompt text, assistant output, source code or shell commands. File paths
  become hashes (`state.FileToken`) or basenames. See `docs/adr/0003-privacy-model.md`.
- Anything that leaves the machine (Discord, webhook, mobile feed) goes through
  `privacy.Apply` first.
- Don't overwrite a user's hook, status line or MCP entry that isn't vibe-rpc's. Installers
  merge and mark their own entries.
- Config defaults live in `config.Default()`. `config.SaveDiff` writes only changed keys, so
  don't freeze defaults into `config.json`.
