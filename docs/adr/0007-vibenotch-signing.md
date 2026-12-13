# ADR 0007: Sign VibeNotch with a local certificate, Developer ID optional

- **Status:** Accepted
- **Date:** 2026-12-13

## Context

`macos/VibeNotch/build-app.sh` signs VibeNotch.app ad hoc (`codesign --sign -`). An ad-hoc
signature is only a hash of the build, so its designated requirement is just that hash: every
release, `brew upgrade` or local build gives VibeNotch a new code identity. macOS keys what it
allowed an app to that identity (privacy permissions in TCC, "Always Allow" keychain answers,
firewall rules), so upgrades quietly reset them. VibeNotch asks for little today, but every new
feature that touches TCC would hit this after each upgrade.

Gatekeeper is a smaller problem than it looks. VibeNotch reaches users three ways: inside the
Homebrew formula's prefix, through `vibe-rpc notch install` (downloaded over Go's HTTP client),
or from a dev build. None of them sets the quarantine attribute, so Gatekeeper never checks the
app. Only someone who downloads the zip in a browser sees the "unidentified developer" warning.

There are two ways to get a stable identity:

- **Developer ID and notarization** in `release.yml`. This fixes both problems for everyone, but
  it needs a paid Apple Developer account and its certificate, Apple ID and app password as
  repository secrets. The repo has no such account or secrets today.
- **A local self-signed certificate**, as makiwm does (`makiwm setup --sign`). The user creates
  a code signing identity once in their login keychain and the app gets re-signed with it. For a
  self-signed leaf, codesign writes the designated requirement as `identifier
  "io.github.chauveaul.vibenotch" and certificate leaf = H"…"`, which stays the same across
  builds as long as the certificate does. It costs nothing, but each user opts in on their own
  machine, and it doesn't help Gatekeeper.

## Decision

- **Self-signed by default.** `vibe-rpc notch sign` (macOS) creates a self-signed code signing
  identity named `vibe-rpc-cert` in the login keychain if it is missing: a 10-year RSA
  certificate with the codeSigning extended key usage, made with the system LibreSSL, imported
  with codesign allowed to use the key, then trusted for code signing (macOS asks for the user's
  password). It then re-signs the VibeNotch.app that `notch.Find` resolves (the Homebrew bundle,
  `~/Applications`, `/Applications` or a dev build) and quits and relaunches a running copy. The
  code is `internal/notch/sign.go`.
- **Automatic re-signing, never automatic creation.** Before launching VibeNotch, the daemon
  (`ensureNotch`, which also relaunches it when it sees an upgraded bundle), `notch on` and
  `notch install` call `KeepSigned`. It re-signs only an ad-hoc signed app, and only when a
  trusted `vibe-rpc-cert` already exists. It never creates or trusts an identity, so nothing
  touches the keychain until the user runs `notch sign`. A failure is logged or printed and
  VibeNotch still launches with its ad-hoc signature. The daemon gives up on that version after
  one failed attempt and gives codesign 30 seconds, so a keychain prompt nobody answers can't
  stall its loop.
- **Developer ID signatures are left alone.** An app signed by "Developer ID Application: …" is
  already stable and notarized, so neither `notch sign` nor `KeepSigned` re-signs it.
- **Releases stay ad hoc unless secrets exist.** `release.yml` still ships an ad-hoc signed zip.
  An optional step re-signs it with a Developer ID (hardened runtime, secure timestamp) from a
  throwaway keychain, notarizes it with `notarytool`, and staples the ticket. It runs only when
  `APPLE_DEVELOPER_ID_P12`, `APPLE_DEVELOPER_ID_P12_PASSWORD`, `APPLE_ID`, `APPLE_TEAM_ID` and
  `APPLE_APP_PASSWORD` are all set, and skips with a `::warning::` otherwise.

## Consequences

- After one `vibe-rpc notch sign`, VibeNotch keeps its permissions across `brew upgrade`,
  `vibe-rpc upgrade`, `notch install` and local builds. The signature changes once, so macOS may
  ask for permissions one last time.
- The first signing may show a "codesign wants to use the key" prompt. The command asks users to
  choose "Always Allow"; otherwise the daemon's later re-signs can prompt too, or time out.
- Re-signing modifies the installed bundle: in the Homebrew Cellar, `~/Applications` or
  `/Applications`. A bundle the user can't write, or one that macOS's App Management protection
  guards, fails with a message that says what to change.
- Users who never run `notch sign` see no change: same ad-hoc signature, same behaviour.
- Self-signing does nothing for Gatekeeper. Browser downloads still warn until the project adds
  the Developer ID secrets. Once it does, the release step takes over and local re-signing
  steps aside on its own.
- The certificate is per machine and expires after 10 years. Running `notch sign` again reuses
  it; deleting it from Keychain Access means creating a new one, and macOS asks for permissions
  once more.
