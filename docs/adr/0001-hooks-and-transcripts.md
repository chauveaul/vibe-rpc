# ADR 0001: Hooks for live state, transcript scanning for stats

- **Status:** Accepted
- **Date:** 2026-11-26

## Context

vibe-rpc needs two different things from each agent. The Discord card and VibeNotch need to know
what is happening *now*: which tool runs, on which file, whether the agent waits on you. The
dashboard, the terminal UI and Wrapped need *history*: tokens, cost, active time, streaks, code
churn, going back months.

Every supported agent can run a command on events (Antigravity, Claude Code, Codex, Copilot CLI
and jcode through their hook configs; OpenCode through a JS plugin). Hooks are immediate but
only see the future, and they carry no token counts. Every agent also writes transcripts to disk
(`~/.claude/projects`, `~/.codex/sessions`, `~/.gemini/antigravity*/brain`, `opencode db`,
`~/.copilot/session-state`, `~/.jcode/sessions`). Transcripts have the full history and the
token usage, but they are written with a lag and in a different format per agent.

## Decision

- **Hooks drive live state.** `vibe-rpc setup` installs hooks that call `vibe-rpc hook <event>
  --source <agent>`. The hook parses the payload, updates one session state file in the state
  directory, prints the ack its agent expects, and exits. It never talks to Discord itself; it
  starts the daemon if it isn't running.
- **Transcripts drive stats.** `internal/scanner` parses transcripts incrementally (a cache of
  file sizes and mtimes) into one aggregate in `~/.vibe-rpc`. The daemon rescans every
  `rescanIntervalSec` (5 minutes by default); `vibe-rpc scan` does it by hand.
- **The daemon joins them.** It reads session state for the card's live fields and the
  aggregate for stats variables. Transcript mtimes also count as a liveness signal, so a session
  whose hooks went quiet but whose transcript is still growing stays live.

## Consequences

- Stats include sessions from before vibe-rpc was installed, and survive a missed hook.
- The card reacts within a second of a tool call, without polling transcripts.
- Each new agent needs two adapters: a hook or plugin installer (`internal/install`) and a
  transcript parser (`internal/scanner`).
- The hook runs inside the agent's tool loop, so it must stay fast, must never block, and must
  always print a valid ack even on bad input.
- Rejected: transcripts only (too slow for "now", no permission prompts); hooks only (no
  history, no tokens); reading agent processes or windows (fragile, needs extra permissions).
