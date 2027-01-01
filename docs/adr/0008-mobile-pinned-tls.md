# ADR 0008: TLS for the Android app, with the certificate pinned at pairing

- **Status:** Accepted
- **Date:** 2026-12-22

## Context

[ADR 0004](0004-mobile-direct-lan.md) had the daemon serve the phone over plain HTTP. Anyone on the
same Wi-Fi could read the bearer token and the feed (project names, prompts waiting for an answer,
usage), then use the token themselves. The docs told people to stay on networks they trust.

A public certificate authority can't help: the computer has no public name, and its address changes
with the network. But pairing already passes a secret from the computer to the phone out of band,
and a certificate fingerprint can travel the same way.

## Decision

- **TLS only.** The daemon serves the mobile API over TLS 1.2 or later (Android 8 and 9 have no 1.3)
  and has no plain HTTP mode. The app only makes `https://` requests, and its network security
  config refuses cleartext.
- **One self-signed certificate per computer.** `vibe-rpc mobile pair` makes an ECDSA P-256 key and
  certificate if there is none and writes both to `mobile-tls.pem` in the data dir (`0600`, in a
  `0700` directory). It has no expiry date and doesn't name the computer. The code is
  `internal/mobiletls`.
- **The phone pins it.** The pairing link carries the certificate's SHA-256 fingerprint (`fp`). The
  app accepts exactly that certificate and ignores issuer, dates and host name. The check is part
  of the handshake, so the token is never sent to anyone else.
- **Tokens from plain HTTP are replaced.** A token with no certificate next to it predates this
  change. The daemon doesn't listen with one, and `mobile pair` makes a new token along with the
  certificate. With both in place, `mobile pair` keeps them, so a second phone can pair.
- **Old apps can't read new links.** The link has the token in `auth`, not `token`. An app from
  before this change would ignore the fingerprint and send the new token in the clear.
- **`mobile rotate-token` replaces both** and closes open streams.

## Consequences

- Reading the traffic, or answering at the computer's address, no longer gives anyone the token or
  the feed. Public Wi-Fi is fine.
- Every phone paired before has to be updated and paired once more, and both sides have to be
  updated together. Until then the phone shows its last data and the app says to pair again.
- Deleting the data dir also deletes the certificate, so phones must pair again.
- The pairing link is still a secret: whoever has it can read the feed.
- HTTP/2 stays off. The phone holds one long request, and HTTP/1.1 recovers better when it changes
  networks.
- Rejected: only warning about untrusted networks (the token still leaks); accepting any certificate
  the first time (someone in the middle at pairing would be trusted from then on); keeping plain
  HTTP for old apps during a transition (an attacker could always ask for it); a certificate for
  each phone (more to manage, and the token already says who may read).
