# ADR 0003: Privacy model

- **Status:** Accepted
- **Date:** 2026-12-02

## Context

vibe-rpc reads everything your agents do: prompts, responses, code, shell commands, file paths.
It then shows part of it on a public Discord profile, and optionally on a phone, a webhook or a
GitHub README. People use it on work repositories. A leak here is a real cost, and "we only keep
it locally" is not enough if the local files end up in a backup or a bug report.

## Decision

- **Never store or log content.** Prompt text, assistant responses, source code and shell
  commands are not written anywhere. Prompt text is hashed only to tell a new prompt from a
  repeated one. Command triggers match the command in memory; stats count only the first word
  (the binary name).
- **Paths become hashes or basenames.** Per-session file lists hold short SHA-256 tokens
  (`state.FileToken`), enough to count unique files. The current file and "most edited" lists
  keep the basename only. The session's working directory is kept, because it names the project
  and decides its privacy rule.
- **Privacy rules apply before anything leaves.** Each working directory resolves to `public`,
  `name-only` or `hidden` (`internal/privacy`): first a `.vibe-rpc.json` in the repository, then
  the list `vibe-rpc private` writes, then `privacy.patterns` in the config, then (opt-in) a `gh
  repo view` lookup for private GitHub repositories. `privacy.Apply` runs on the state before it
  becomes a Discord card, a notch feed, a mobile feed, a webhook payload or a session card.
- **No telemetry.** vibe-rpc sends nothing to its authors. Network calls are Discord's local IPC,
  GitHub Releases when you upgrade, and whatever you configure (webhook, readme-sync, the mobile
  listener, opt-in `gh` lookups).
- **Owner-only files.** Data, state and config are created `0700`/`0600`.
- **Per-agent switches.** Turning an agent off stops vibe-rpc from reading its transcripts and
  quota files; hiding it from Discord keeps local stats but keeps it off the card.

## Consequences

- Some features are impossible by design: no "last prompt" variable, no command history, no
  full-path hotspots.
- New code that reads hook payloads or transcripts must keep to these rules; reviewers check it.
- The default for an unknown repository is `public`. Users who want the opposite set a pattern
  such as `*` with mode `hidden` and allow repositories one by one.
- Live session state still holds the working directory and, while an agent waits on you, its
  permission or question text, so VibeNotch can show it. It lives in the state directory (a temp
  dir by default) and is cleared when the prompt is answered.
