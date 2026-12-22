# Architecture decision records

One file per decision, numbered, never renumbered. Start from `0000-template.md`. Changing a
decision means a new ADR that marks the old one **Superseded by ADR NNNN**; don't rewrite history.

| ADR | Decision | Status |
| --- | --- | --- |
| [0001](0001-hooks-and-transcripts.md) | Hooks for live state, transcript scanning for stats | Accepted |
| [0002](0002-notch-feed.md) | The notch feed is JSON lines on a child process's stdout | Accepted |
| [0003](0003-privacy-model.md) | Hashes and basenames, never prompts or commands; privacy rules before anything leaves | Accepted |
| [0004](0004-mobile-direct-lan.md) | The Android app talks to the computer directly, with a bearer token; no cloud relay | Accepted; plain HTTP superseded by 0008 |
| [0005](0005-gifs-from-jsdelivr.md) | Status GIFs are served to Discord from jsDelivr by default | Accepted |
| [0006](0006-vibenotch-theming.md) | VibeNotch takes its palette from noren's style sheet | Accepted |
| [0007](0007-vibenotch-signing.md) | Sign VibeNotch with a local certificate; Developer ID and notarization optional in releases | Accepted |
| [0008](0008-mobile-pinned-tls.md) | The Android connection is TLS with a certificate pinned at pairing | Accepted |

