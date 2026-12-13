# Agents

Each agent needs two things: hooks (or a plugin) for live state, and transcripts for stats
([ADR 0001](adr/0001-hooks-and-transcripts.md)). `vibe-rpc setup` installs the hooks for the
agents you pick; the scanner finds transcripts on its own. Turn an agent's tracking off under
**Settings → Agents** and vibe-rpc stops reading its files; turn off **Show on Discord** to keep
its stats but keep it off your card.

| Agent | Hooks installed in | History read from | Cost |
| --- | --- | --- | --- |
| Antigravity | `~/.gemini/config/hooks.json` | `~/.gemini/antigravity-cli/brain`, `antigravity/brain`, `antigravity-ide/brain` | estimated |
| Claude Code | `~/.claude/settings.json` | `~/.claude/projects` | estimated |
| Codex | `$CODEX_HOME/hooks.json` (`~/.codex`) | `$CODEX_HOME/sessions`, `archived_sessions` | $0 (not recorded) |
| OpenCode | plugin `plugin/vibe-rpc.js` in OpenCode's config dir | `opencode db` | OpenCode's own |
| Copilot CLI | `$COPILOT_HOME/hooks/vibe-rpc.json` (`~/.copilot`) | `$COPILOT_HOME/session-state` | $0 (premium requests) |
| jcode | `[hooks]` in `$JCODE_HOME/config.toml` (`~/.jcode`) | `$JCODE_HOME/sessions` | estimated |

Every hook runs `vibe-rpc hook <event> --source <agent>`. It records the event and prints a neutral
acknowledgement; it never approves or blocks a tool call.

## Antigravity

vibe-rpc installs one hooks file for the Antigravity desktop app and CLI
(`~/.gemini/config/hooks.json`, a `vibe-rpc` group with `SessionStart`, `PreInvocation`,
`PostInvocation`, `PreToolUse`, `PostToolUse` and `Stop`). Antigravity's `PreToolUse` is
fail-closed, so the hook answers `{"decision":"allow"}`; without it Antigravity would refuse every
tool call.

- **Permission prompts.** Antigravity's hooks have no permission event. For CLI sessions,
  vibe-rpc reads the CLI's own log and raises an alert from its "Surfacing tool confirmation" line
  until you answer (MCP tool prompts included). The desktop app keeps no such log, so for its
  sessions vibe-rpc guesses: a tool call that hasn't finished after two seconds counts as waiting.
- **"Finished" banners** only fire when a turn is fully idle. Antigravity also stops while
  commands it sent to the background run, then resumes the same prompt.
- **Usage limits** come from the CLI's status line (`~/.gemini/antigravity-cli/settings.json`),
  once you turn on **Antigravity CLI usage limits** in Settings. vibe-rpc uses
  `stack_with_default`, so the built-in bar stays.
- **MCP.** `vibe-rpc mcp install` registers vibe-rpc's MCP server in
  `~/.gemini/config/mcp_config.json`, so the agent can ask for your stats (`get_today`,
  `get_lifetime_stats`, `get_top_files`, `get_model_split`, `get_recap`).

## Claude Code

Setup adds vibe-rpc's hooks to `~/.claude/settings.json` for `SessionStart`, `UserPromptSubmit`,
`PreToolUse`, `PostToolUse`, `PostToolUseFailure`, `PermissionRequest`, `Notification`,
`PreCompact`, `PostCompact`, `Stop`, `StopFailure`, `SubagentStop` and `SessionEnd`, each marked
`"_vibeRpc": true`. Your own hooks stay. `--no-claude` skips them.

- For `PermissionRequest` the hook prints `{}`, so Claude Code shows you its prompt. On macOS you
  can opt in to answering these prompts from VibeNotch instead (`decisions.enabled`,
  [Allow or deny from the notch](vibenotch.md#allow-or-deny-from-the-notch)).
- Claude Code's "waiting for your input" notification after every turn shows as **Waiting** on
  Discord but doesn't raise a VibeNotch alert. Permission prompts and `AskUserQuestion` do.
- **Usage limits:** turn on **Claude Code usage limits** in Settings. vibe-rpc becomes the status
  line command with a 30-second `refreshInterval`, so limits stay fresh while subagents run. It
  also merges the cache Claude Code writes to `~/.claude.json`.

## Codex

Setup merges vibe-rpc's hooks into `$CODEX_HOME/hooks.json` (default `~/.codex/hooks.json`) for
`SessionStart`, `UserPromptSubmit`, `PreToolUse`, `PostToolUse`, `PermissionRequest`,
`PreCompact`, `PostCompact`, `Stop` and `SessionEnd`. `--no-codex` skips them.

- Codex asks you to trust new hooks the first time it runs them.
- The hook prints `{}`: an "allow" could skip Codex's own approval prompt.
- `PermissionRequest` raises a VibeNotch alert; `apply_patch`'s target shows as the current file.
- Codex doesn't record cost, so its API-equivalent cost shows as $0.
- **Usage limits** need no setup: Codex writes its rate limits into its session logs, and vibe-rpc
  reads the newest ones ([Usage limits](vibenotch.md#usage-limits)).

## OpenCode

OpenCode has no shell hooks, so setup installs a small plugin, `plugin/vibe-rpc.js`, in OpenCode's
config dir (`$OPENCODE_CONFIG_DIR`, else `$XDG_CONFIG_HOME/opencode`, else `~/.config/opencode`).
It forwards session, prompt, tool, permission, idle and compaction events to `vibe-rpc hook`
without waiting for an answer. It's only installed when the `opencode` binary is found.
`--no-opencode` skips it.

- OpenCode 1.x and 2.x have incompatible plugin APIs. The plugin is written for the version you
  have, so **run `vibe-rpc setup` again after a major OpenCode upgrade**.
- History comes from `opencode db`, OpenCode's own export, so there's no SQLite dependency.
- Cost is the one OpenCode records.

## GitHub Copilot CLI

Setup writes its own file, `$COPILOT_HOME/hooks/vibe-rpc.json` (default
`~/.copilot/hooks/vibe-rpc.json`), and touches nothing else. `--no-copilot` skips it.

- Copilot picks up hooks in sessions started after setup.
- Copilot fails closed on a failing `preToolUse` hook, so every command ignores vibe-rpc's exit
  status and prints `{}`.
- Only permission and input notifications raise VibeNotch alerts.
- History is read from `$COPILOT_HOME/session-state`. Copilot bills premium requests, not
  tokens, so cost shows as $0. Input and cache tokens are recorded only when a session exits
  normally; output tokens are always counted.
- **Usage limits:** vibe-rpc counts the premium requests Copilot CLI on this computer used this
  month. Set your plan's allowance in `budget.copilotPremiumRequests` to get a percentage and
  alerts ([Usage limits](vibenotch.md#usage-limits)).
- `~/.copilot` alone doesn't count as installed (Copilot in VS Code creates it too); setup looks
  for the `copilot` binary.

## jcode

Setup adds vibe-rpc's commands under `[hooks]` in `$JCODE_HOME/config.toml` (default
`~/.jcode/config.toml`) for `session_start`, `turn_start`, `pre_tool`, `post_tool`, `turn_end` and
`session_end`. `--no-jcode` skips them.

- jcode passes event data in `JCODE_HOOK_*` environment variables; `pre_tool` also gets the tool
  input on stdin.
- History is read from `$JCODE_HOME/sessions`, including live `.journal.jsonl` appends.
- If you use a Claude subscription through jcode, vibe-rpc reads jcode's quota cache
  (`~/.jcode/anthropic_usage_cache.json`) and merges it with Claude Code's limits. Antigravity
  limits also come from jcode's model cache when it has them.

## Several agents at once

When two agents work at the same time, the card switches to **dual** ("Dual wielding") with the
combined targets, models and projects (`{dualTargets}`, `{dualModels}`, `{dualProjects}`), and
the Discord app name lists both. The dashboard compares agents side by side.
