# ADR 0006: VibeNotch theming from noren's palette

- **Status:** Accepted
- **Date:** 2026-12-13

## Context

VibeNotch sits next to the menu bar, where users of [noren](https://github.com/chauveaul/Noren)
(a waybar-style status bar for macOS) already have a palette and font they chose. A fixed
VibeNotch look clashes with it. Building a separate theme system for VibeNotch means users
configure colours twice.

## Decision

- VibeNotch's design tokens are named after noren's palette: `fg`, `fg-dim`, `edge`, `veil`,
  `veil2`, `accent`, `on-accent`, `green`, `yellow`, `orange`, `red`, `blue`, `magenta`, `pink`,
  plus a monospace font family.
- `notch.theme` picks the look: `auto` (default) or `mono`. With `auto`, VibeNotch asks noren's
  socket for its live style sheet, or reads `~/.config/noren/style.css` (then
  `~/.config/waybar/style.css`) when noren isn't running. It parses `@define-color` tokens,
  following `@import`s and skipping `@media` blocks, with common aliases (`foreground`,
  `primary`, Catppuccin names, `colorN`) and fallbacks to `window#waybar { color }` and the
  focused workspace button. Without a foreground colour it uses `mono`.
- It polls every 3 seconds and recolours when a style file changes. The notch silhouette itself
  stays black. Increase Contrast and Reduce Motion are honoured in both looks.
- When noren runs a bar on the notched display, VibeNotch sizes its side panels to fit inside
  noren's `notch-margin`.

## Consequences

- noren users get a matching notch with no config; everyone else gets the built-in monochrome
  look.
- VibeNotch depends on noren's socket reply shape (`state.style`, `state.config`, `state.bars`)
  and on waybar CSS conventions; changes there need a matching VibeNotch change.
- The Linux notch doesn't read palettes yet.
- Rejected: a VibeNotch theme file (a second place to configure colours); following the macOS
  accent colour only (too little to theme with).
