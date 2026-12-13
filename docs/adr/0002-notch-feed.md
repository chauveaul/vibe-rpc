# ADR 0002: The notch feed is JSON lines on a child process's stdout

- **Status:** Accepted
- **Date:** 2026-11-26

## Context

VibeNotch (SwiftUI on macOS, later Python + GTK on Linux) shows the same live state as the
Discord card plus today's stats, usage limits and prompts. It needs a steady stream of
snapshots. The daemon already has everything; the question is how the app gets it.

## Decision

The app starts `vibe-rpc notch-feed` (a hidden command) as a child process and reads its stdout.
The command prints one `server.NotchFeed` JSON object per line, about once a second, built by
`server.BuildNotchFeed()` from the same state and aggregate the daemon uses. When the app quits,
the next write fails and the command exits. When the command exits (for example after `vibe-rpc
upgrade` replaced the binary), the app restarts it after two seconds.

The app finds the binary from `--vibe-rpc <path>` (which `vibe-rpc notch` passes), then
`VIBE_RPC_BIN`, then the last path that worked, then common install locations. Buttons in the
app run other `vibe-rpc` commands (`pause`, `serve`, `settings`…) the same way.

`NotchFeed` field names are a contract: the Swift, Python and Kotlin (Android, over SSE, ADR
0004) clients decode them. Fields are added, not renamed or removed, and all clients change in
the same pull request.

## Consequences

- No port, socket file or auth: the pipe belongs to the app that started the process.
- The app can't drift from the binary's idea of state, and a new binary takes effect on the next
  restart of the feed.
- One extra process per notch app, rebuilding the snapshot every second. It's small.
- Rejected: HTTP on the dashboard port (needs the dashboard running and a way to protect it);
  a Unix socket served by the daemon (more lifecycle code, and the daemon may be restarting);
  the app reading state files itself (duplicates the merge, privacy and formatting logic in
  Swift and Python).
