## What and why

<!-- Link the issue, or say what problem this solves. -->

## How it was tested

- [ ] `gofmt -l .` prints nothing, `go vet ./...` and `go test ./...` pass
- [ ] Ran it with a real agent (say which: Antigravity, Claude Code, OpenCode, Codex, Copilot CLI, jcode)
- [ ] VibeNotch changes: built it and checked the shapes with `--preview` (say which display: notched, non-notched, Linux edge)
- [ ] Android changes: `./gradlew :app:assembleDebug` in `android/`
- [ ] `server.NotchFeed` changes: updated the Swift, Python and Kotlin clients together
- [ ] Changed `go.sum`: updated `vendorHash` in `nix/package.nix`
- [ ] Docs in `docs/` updated for user-facing changes (`python3 scripts/gen-template-vars.py` for new template variables)
- [ ] Screenshots for visual changes
