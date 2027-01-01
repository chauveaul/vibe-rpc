# Security

## Supported versions

The latest release gets security fixes. Update with `vibe-rpc upgrade`, `brew upgrade vibe-rpc`
or `nix profile upgrade vibe-rpc`; `vibe-rpc upgrade --check` tells you if you're behind.

## Reporting a vulnerability

Please don't open a public issue. Use GitHub's private reporting instead: the **Security** tab of
[chauveaul/vibe-rpc](https://github.com/chauveaul/vibe-rpc/security) → **Report a
vulnerability**. You'll get an answer within a week, and a fix or a plan within 30 days.

Useful in a report: the version (`vibe-rpc --version`), your OS, which agents you use, what an
attacker needs (a local user, a device on your Wi-Fi, a malicious repository…), and steps to
reproduce.

## What vibe-rpc trusts

The full model is in [docs/privacy.md](docs/privacy.md) and
[ADR 0003](docs/adr/0003-privacy-model.md). In short:

**Hook input.** Your agents run `vibe-rpc hook <event>` and pipe it a JSON payload about the
current tool call. vibe-rpc parses it into a fixed struct, keeps what it needs (session id,
working directory, model, tool name, the file the tool touches) and drops the rest. The prompt
text, when an agent sends it, is only hashed to tell a new prompt from a repeated one. The hook
always prints the acknowledgement its agent expects: `{"continue":true}` for Claude Code (`{}`
for its `PermissionRequest`, so Claude Code still asks you, unless you answer from VibeNotch;
see below), `{}` for Codex, OpenCode, Copilot CLI and jcode, and `{"decision":"allow"}` for Antigravity's `PreToolUse`, which is fail-closed
and would refuse every tool call without it. The Copilot CLI hook command ignores vibe-rpc's
exit status, so a missing or broken binary can't block a tool call.

**What is stored.** Stats and caches live in `~/.vibe-rpc`, settings in the config file, and
live session state in the state directory, all created with owner-only permissions (`0700`
directories, `0600` files). vibe-rpc never stores or logs prompt text, assistant responses,
source code or shell commands. File paths in stats become one-way hashes (for unique-file
counts) or basenames (for languages and "most edited" lists). Live session state keeps the
session's working directory, the current file's basename and, while an agent waits on you, the
text of its permission or question prompt, so VibeNotch can show it.

**Answering prompts from VibeNotch.** Off by default (`decisions.enabled`, macOS and Claude Code
only). When on, Claude Code's `PermissionRequest` hook waits up to `decisions.timeoutSec` (default
30, 5–120) for an Allow once or Deny clicked in VibeNotch, which sends it with `vibe-rpc decide`.
The channel is a per-request Unix socket in a `0700` directory under the state dir that must be a
real directory owned by you; the socket is `0600`; both ends check the peer's user id; each
128-bit request id works once. A timeout or any error means "no decision", so Claude Code asks
you itself: nothing is ever allowed by default. While a prompt waits, live state holds the exact
command, file or URL (up to 300 characters) so the notch can show it in full. The decision log,
`decisions.jsonl`, records the tool name and outcome but never the command text. Details:
[docs/privacy.md](docs/privacy.md#answering-prompts-from-the-notch).

**Network.** vibe-rpc runs no server of its own on the internet and sends no telemetry.

- The dashboard listens on `127.0.0.1` only. It rejects requests whose `Host` isn't localhost
  (DNS rebinding) and cross-origin POSTs.
- Discord gets only the rendered card, over its local IPC socket, after your privacy rules.
- The mobile listener is **off** by default. `vibe-rpc mobile pair` turns it on: it listens on
  all interfaces (default port `47476`), serves read-only `GET` endpoints, and requires a
  256-bit random bearer token on every request, compared in constant time. Traffic is TLS only,
  with a self-signed certificate whose fingerprint the app gets from the pairing link and pins, so
  a device on the same network can't read the token or the feed or pose as your computer. The
  private key is in `~/.vibe-rpc/mobile-tls.pem` (`0600`). `vibe-rpc mobile rotate-token`
  invalidates paired devices; `vibe-rpc mobile off` closes the port. Versions up to 2.13 used
  plain HTTP; pairing again after the update replaces the token they sent.
- VibeNotch's hotkey socket (`notch.sock` in the state dir) is `0600`, and VibeNotch checks the
  caller's user id.
- `vibe-rpc upgrade` and `vibe-rpc notch install` download from GitHub Releases and verify the
  SHA-256 checksum before installing.

## Scope

In scope: anything that leaks prompts, code, commands or private repository names off the
machine against your settings; the mobile listener answering without a valid token or over plain
HTTP, or changing anything; the Android app talking to a computer it wasn't paired with; hooks that block or alter an agent's tool calls; files written readable by other
users; an upgrade that installs an unverified binary; a permission prompt answered from VibeNotch
without your click, or by another user.

Out of scope: what your own templates, webhook URL or command triggers send where you pointed
them; data your agents themselves send to their providers; someone with access to your user
account reading your own files.
