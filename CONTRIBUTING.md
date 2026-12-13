# Contributing to vibe-rpc

Thanks for helping. Bugs and feature ideas go in
[issues](https://github.com/chauveaul/vibe-rpc/issues) (there are templates). For larger
changes, open an issue first so we can agree on the approach. Everyone here follows the
[code of conduct](CODE_OF_CONDUCT.md); security problems go through [SECURITY.md](SECURITY.md),
not public issues.

## How it fits together

Agents call `vibe-rpc hook <event>` through the hooks `vibe-rpc setup` installs. The hook updates
a small session state file and exits. The daemon (`vibe-rpc daemon`, started at login) merges that
state with stats from the agents' transcripts, applies your privacy rules, and writes the card to
Discord over its local IPC socket. It also serves the dashboard on `127.0.0.1:47475` and, if you
pair a phone, a read-only feed on the LAN. VibeNotch and the Linux notch run `vibe-rpc
notch-feed` and read one JSON snapshot per second from its stdout.

The decisions behind this are in [docs/adr/](docs/adr/README.md). `CLAUDE.md` has a diagram.

## Where things live

| Path | Contents |
| --- | --- |
| `cmd/vibe-rpc` | CLI entry point and every command (Cobra) |
| `cmd/gen-gifs` | Generator for the built-in status GIFs (`go run ./cmd/gen-gifs` writes `internal/server/assets/gifs/`) |
| `internal/hook`, `internal/install` | Hook handler, and installing hooks, plugins, status lines and autostart per agent |
| `internal/state`, `internal/privacy` | Session state files; per-repository visibility rules |
| `internal/daemon`, `internal/discord`, `internal/presence`, `internal/format` | Background daemon, Discord IPC, card selection, template variables |
| `internal/scanner`, `internal/stats`, `internal/pricing`, `internal/limits` | Transcript parsing, aggregation, cost estimates, plan usage limits |
| `internal/server` | Dashboard, settings, Wrapped, notch feed, mobile API, waybar output (HTML in `internal/server/assets/`) |
| `internal/tui` | Terminal UI |
| `internal/card`, `internal/readmesync` | PNG cards; pushing them to a GitHub README branch (`vibe-rpc readme-sync`) |
| `internal/notch`, `internal/update` | Installing and launching VibeNotch; `vibe-rpc upgrade` |
| `internal/doctor`, `internal/mcp` | `vibe-rpc doctor`; the MCP server |
| `macos/VibeNotch` | VibeNotch for macOS (SwiftUI, SwiftPM) |
| `linux/vibenotch` | VibeNotch for Linux (Python + GTK 3), embedded in the binary |
| `android/` | Android companion app (Kotlin, Jetpack Compose, home-screen widgets) |
| `nix/package.nix`, `flake.nix` | Nix package |
| `scripts/` | Homebrew formula and AUR package generators, docs generators |
| `docs/` | The documentation site (mdBook), ADRs, release checklist |

## Before you push

```sh
gofmt -l .        # must print nothing
go vet ./...
go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0 run
go test ./...
uvx ruff@0.17.7 check linux/vibenotch      # or: pipx run --spec ruff==0.17.7 ruff check linux/vibenotch
python3 -m pytest linux/vibenotch/tests   # no GTK needed
(cd macos/VibeNotch && swift format lint --strict -r Sources Tests && swift test)   # if you touched VibeNotch
(cd android && ./gradlew :app:ktlintCheck :app:testDebugUnitTest)                  # if you touched Android
```

Linter settings live next to the code: `.golangci.yml`, `linux/vibenotch/ruff.toml`,
`macos/VibeNotch/.swift-format` and `android/.editorconfig`. `swift format format -i -r Sources Tests`
and `./gradlew :app:ktlintFormat` fix most style findings. When a finding is intentional, silence
that one line with the reason (`//nolint:gosec // why`, `# noqa: RULE - why`), not the whole rule.

CI runs the same on Linux and macOS, cross-compiles every release target (macOS, Linux and
Windows on amd64 and arm64) and builds the Nix package. If you change `go.sum`, update
`vendorHash` in `nix/package.nix`: set it to `lib.fakeHash`, run `nix build`, and copy the hash
from the error (the failing CI job prints it too).

If you touch VibeNotch, build it (`macos/VibeNotch/build-app.sh`) and check the shapes you changed
with `--preview` (see `CLAUDE.md`). If you touch the Android app, run `./gradlew
:app:assembleDebug` in `android/`.

## Conventions

- **Tests:** add tests for new behaviour, next to the code. Point config, state and data at temp
  dirs (`t.Setenv("VIBE_RPC_CONFIG", …)`); a test must never read your real files.
- **The notch feed is a contract.** `server.NotchFeed`'s field names are decoded by the Swift,
  Python and Kotlin clients. Change all of them in the same pull request.
- **Privacy:** never store or log prompts, responses, code or shell commands. Use
  `state.FileToken` (a hash) or a basename for file paths. Anything sent off the machine goes
  through `privacy.Apply`. See [docs/privacy.md](docs/privacy.md).
- **Other people's config:** installers add their own marked entries and never replace a hook,
  status line or MCP server that isn't vibe-rpc's.
- **Docs:** user-facing changes update the book in `docs/`. If you add or rename a template
  variable, run `python3 scripts/gen-template-vars.py`. A config key gets a row in
  `docs/configuration.md`.
- **Decisions** that are hard to reverse get an ADR in `docs/adr/` (copy `0000-template.md`).
- **Commits:** a short imperative subject, optionally prefixed with the area (`VibeNotch: …`,
  `Android: …`), and a body that says why. `CHANGELOG.md` is generated from them with
  `git cliff`.

## Releasing

See [docs/release-checklist.md](docs/release-checklist.md). In short: bump `version` in
`nix/package.nix`, commit, push a `vX.Y.Z` tag, and the release workflow does the rest.
