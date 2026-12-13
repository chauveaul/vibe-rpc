# Privacy and security

**vibe-rpc itself collects no data.** There is no telemetry, no analytics, no crash reporting and
no server run by vibe-rpc. Stats, caches and settings stay on your machine, in files only your
user can read (`0700` directories, `0600` files). The reasoning is in
[ADR 0003](adr/0003-privacy-model.md); how to report a problem is in
[SECURITY.md](https://github.com/chauveaul/vibe-rpc/blob/main/SECURITY.md).

## Who sees what

| Party | What they see | When |
| --- | --- | --- |
| **vibe-rpc** | Nothing. | Never |
| **Your agents and their providers** (Antigravity, Claude Code, OpenCode, Codex, Copilot CLI, jcode) | Governed by each provider's policy. vibe-rpc only reads the transcripts and quota files the agents already write, to compute stats on your machine. Turning an agent off under **Settings → Agents** stops vibe-rpc from reading them. | Locally, while running |
| **Discord** (desktop app or arRPC) | Only the card your templates render, after your privacy rules, over Discord's local IPC socket. | While the daemon runs and an agent has **Show on Discord** on |
| **Discord's media proxy and jsDelivr** | A request for a public status GIF (`cdn.jsdelivr.net`), made by Discord when it shows your card. No user data. Upload your own art to your own Discord application and clear `gifBaseUrl` to avoid it ([ADR 0005](adr/0005-gifs-from-jsdelivr.md)). | When the card shows a built-in GIF |
| **GitHub** | Release downloads (checksum-verified); `gh repo view` lookups if you opt in; pushes to the repository you set for readme-sync. | `vibe-rpc upgrade`, `vibe-rpc notch install`, `privacy.autoDetectGithubPrivate`, `vibe-rpc readme-sync` |
| **Your webhook** | JSON `{event, source, project, model, ts}`, after privacy rules. | Only if you set `webhook.url` |
| **Your phone** | The notch feed and dashboard data, read-only, with a token. | Only after `vibe-rpc mobile pair` |

## What is stored

- `~/.vibe-rpc/` (the data dir): aggregate stats, the scan cache, an events log of status changes
  (type and time only), the `vibe-rpc private` list, and a map of recent session ids to their
  working directories so scans can name projects.
- The config file ([Configuration](configuration.md#where-it-lives)).
- The state dir (`$VIBE_RPC_STATE_DIR`, default `vibe-rpc` in the system temp dir): live session
  state, the daemon log and pid. Live state holds the working directory, model, current tool, the
  current file's basename and, while an agent waits on you, the text of its permission or question
  prompt (for VibeNotch). It is cleared as sessions end.

vibe-rpc **never** stores or logs:

- prompt text, assistant responses or source code (prompts are only hashed, to tell a new prompt
  from a repeated one);
- shell commands or their arguments (command triggers match in memory; stats count only the
  binary name, the first word);
- fetched web URLs or domains;
- full file paths in stats or session file lists: unique-file counts use one-way hashes, and
  languages and "most edited" lists use basenames;
- Discord usernames, API keys or OAuth tokens.

## Controlling what Discord shows

Every working directory resolves to one of three levels:

- **public:** everything your templates use.
- **name-only:** the project name, but no tool, file, commit subject, branch, trigger text or
  prompt text.
- **hidden:** no project either, and no shipped or trigger card; the card only says the agent is
  working.

`projectName` in a `.vibe-rpc.json` replaces the folder name for public and name-only. The first rule that
matches wins:

1. A `.vibe-rpc.json` in the repository (or a parent up to the git root) with `"visibility"` or
   `"private": true`.
2. The list `vibe-rpc private on|name-only|off` writes, for that folder and everything below it.
3. `privacy.patterns`: folder names (with `*`) from **Settings → Workspace privacy**, using
   `privacy.mode`.
4. With `privacy.autoDetectGithubPrivate` on: a private GitHub repository (asked through `gh repo
   view`, cached for 5 minutes) gets `privacy.githubPrivateMode`.
5. Otherwise: public.

`vibe-rpc doctor` prints which rule applies to the current folder ("CWD privacy").

The rules apply everywhere the state goes: the Discord card, previews, VibeNotch, the terminal UI,
the mobile feed, webhooks and session cards. The GitHub button only appears for public
repositories.

Other switches:

- Keep an agent off Discord but keep its stats: turn off its **Show on Discord** under
  **Settings → Agents** (`discordSources`).
- Stop reading an agent altogether: turn off its tracking (`sources`).
- Hide everything for a while: `vibe-rpc pause 2h` (`vibe-rpc pause off` resumes).

## The dashboard

`vibe-rpc serve` listens on `127.0.0.1` only (port `47475`, or `VIBE_RPC_PORT`). It refuses
requests whose `Host` isn't `localhost`, `127.0.0.1` or `::1`, so a web page can't reach it
through DNS rebinding, and it refuses cross-origin POSTs, so another site can't change your
settings.

## The mobile listener

Off by default. `vibe-rpc mobile pair` turns it on ([Android app](android.md)):

- It listens on all interfaces on port `47476` (`mobile.port`), separate from the dashboard.
- It only answers `GET` requests: a ping, the notch feed, dashboard data, an SSE stream of the feed
  and the built-in GIFs. Nothing on it can change settings.
- Every request needs `Authorization: Bearer <token>`. The token is 256 random bits
  (`mobile.token`), compared in constant time. `vibe-rpc mobile rotate-token` replaces it.
- Traffic is plain HTTP. Anyone who can capture traffic between your phone and computer can read
  the token and the feed. Use it on a network you trust, over Tailscale/WireGuard, or over USB
  (`adb reverse`). `vibe-rpc mobile off` closes the port.

## Hooks

The hooks `vibe-rpc setup` installs run `vibe-rpc hook`, which reads the event, keeps the fields
listed above and answers with the neutral acknowledgement each agent expects. It never approves or
blocks a tool call. The one exception in form is Antigravity's `PreToolUse`, which is fail-closed:
vibe-rpc must answer `{"decision":"allow"}` or Antigravity would refuse every tool call. Details
per agent are in [Agents](agents.md).
