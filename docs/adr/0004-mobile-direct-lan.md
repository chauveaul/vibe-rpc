# ADR 0004: Direct-LAN mobile with a bearer token, no cloud relay

- **Status:** Accepted; plain HTTP superseded by [ADR 0008](0008-mobile-pinned-tls.md)
- **Date:** 2026-12-02

## Context

The Android companion app shows the dashboard, home-screen widgets and the same alerts as
VibeNotch (prompts, finished turns, limit resets). Phones usually reach a computer through a
cloud relay and push notifications (FCM). That means a server to run, an account system, and
your agents' activity passing through a third party, which contradicts ADR 0003.

## Decision

- The daemon serves the phone directly. `vibe-rpc mobile pair` sets `mobile.enabled`, generates
  a 256-bit random token (`mobile.token`) and prints a `viberpc://pair?…` URI with host, port and
  token. The daemon then listens on `0.0.0.0:47476` (`mobile.port`).
- Every endpoint is a read-only `GET`: `/api/mobile/ping`, `/feed` (a `NotchFeed`, ADR 0002),
  `/dashboard`, `/stream` (the same feed over Server-Sent Events, sent when it changes, with a
  keepalive every 25 seconds) and `/assets/gifs/<file>`. Each one requires `Authorization:
  Bearer <token>`, compared in constant time.
- The phone keeps the SSE connection open from a foreground service and raises notifications
  itself. No FCM, no relay.
- Reachability is the user's network: the same Wi-Fi, Tailscale/WireGuard, or USB with `adb
  reverse tcp:47476 tcp:47476`.

## Consequences

- Nothing to host and no third party sees the feed.
- The phone only gets updates while it can reach the computer.
- Traffic is plain HTTP, so the token and feed are readable by anyone who can sniff the network
  path. That is acceptable on a home network or a VPN, not on public Wi-Fi; the docs say so.
  `vibe-rpc mobile rotate-token` revokes paired devices.
- The listener is a separate server from the dashboard, which stays on `127.0.0.1` only and has
  write endpoints (settings). Nothing on the mobile listener can change state.
- Rejected: a cloud relay with FCM (cost, accounts, privacy); exposing the dashboard on the LAN
  (it can change settings); TLS with a self-signed certificate (pinning and pairing complexity
  for little gain over a VPN; may be revisited).
