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
| **Your phone** | The notch feed and dashboard data, read-only, with a token. That includes the text of waiting prompts and, with `decisions.enabled` on, the command a prompt asks to run. | Only after `vibe-rpc mobile pair` |

## What is stored

- `~/.vibe-rpc/` (the data dir): aggregate stats, the scan cache, an events log of status changes
  (type and time only), the `vibe-rpc private` list, and a map of recent session ids to their
  working directories so scans can name projects.
- The config file ([Configuration](configuration.md#where-it-lives)).
- The state dir (`$VIBE_RPC_STATE_DIR`, default `vibe-rpc` in the system temp dir): live session
  state, the daemon log and pid. Live state holds the working directory, model, current tool, the
  current file's basename and, while an agent waits on you, the text of its permission or question
  prompt (for VibeNotch). It is cleared as sessions end.
- Also in the state dir: `decisions.jsonl`, a log of prompts answered from VibeNotch (below);
  `notch.sock`, VibeNotch's hotkey socket; and on Windows `vibenotch-tray.json`, which limit
  alerts the tray has shown.

vibe-rpc **never** stores or logs:

- prompt text, assistant responses or source code (prompts are only hashed, to tell a new prompt
  from a repeated one);
- shell commands or their arguments (command triggers match in memory; stats count only the
  binary name, the first word). The one exception is a prompt you can answer from VibeNotch: while
  it waits, live state holds the exact command, file or URL, so the notch can show it, and drops
  it when the prompt is answered or times out;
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
repositories. VibeNotch's alerts are the exception: permission prompts, questions and "finished"
banners name the folder and show the prompt text whatever the rule, since they are for you. A
paired phone and the waybar/noren tooltip get them too.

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
  (`mobile.token`), compared in constant time.
- Everything goes over TLS (1.2 or later). `vibe-rpc mobile pair` makes a self-signed certificate
  and puts its SHA-256 fingerprint in the pairing URI. The app accepts that certificate and no
  other, and checks it before it sends the token. Neither side falls back to plain HTTP
  ([ADR 0008](adr/0008-mobile-pinned-tls.md)).
- The certificate and its private key are in `~/.vibe-rpc/mobile-tls.pem`, readable only by you.
  Without that file the listener stays off until you pair again.
- `vibe-rpc mobile rotate-token` replaces the token and the certificate and disconnects paired
  phones. `vibe-rpc mobile off` closes the port.
- Someone watching the network can still see that your phone and computer talk, when and how much.

## Hooks

The hooks `vibe-rpc setup` installs run `vibe-rpc hook`, which reads the event, keeps the fields
listed above and answers with the neutral acknowledgement each agent expects. On its own it never
approves or blocks a tool call. Two exceptions:

- Antigravity's `PreToolUse` is fail-closed: vibe-rpc must answer `{"decision":"allow"}` or
  Antigravity would refuse every tool call.
- With `decisions.enabled` on, Claude Code's `PermissionRequest` hook passes on the answer you
  click in VibeNotch (below).

Details per agent are in [Agents](agents.md).

## Answering prompts from the notch

Off by default (`decisions.enabled`; macOS and Claude Code only,
[how it works](vibenotch.md#allow-or-deny-from-the-notch)). When it's on, the hook holding a
prompt and VibeNotch talk directly, without the daemon:

- The hook opens a fresh Unix socket named after a random 128-bit request id, in
  `<stateDir>/decide/`. vibe-rpc refuses to use that directory unless it is a real directory (not
  a symlink), owned by you, with mode `0700`. The socket is `0600`.
- Both ends check the other's user id (`LOCAL_PEERCRED` on macOS, `SO_PEERCRED` on Linux) and
  refuse anyone else. Where that isn't available, as on Windows, the feature stays off.
- Each id works once. The first valid answer ends the wait and removes the socket; a second
  answer finds nothing to connect to. Sockets left behind by a killed hook are removed after
  10 minutes.
- A timeout, an error, a stopped hook or a malformed answer all mean "no decision": the hook
  prints Claude Code's neutral `{}` and Claude Code asks you itself. Nothing is ever allowed
  without a click, and **Allow once** covers that one call.
- Other programs running as you can already type into your terminal or edit the agent's
  settings, so they are inside the trust boundary; the id only stops guessing and mix-ups.
- `decisions.jsonl` in the state dir (`0600`, rotated at 1 MB) logs each offer: time, request id,
  agent, session id, tool name and outcome (`allow`, `deny`, `timeout` or `error`). It never holds
  the command, file or URL.
