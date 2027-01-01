# Release checklist

For every release. Copy it into the release's tracking task and tick it off. A prerelease tag
(`v2.12.0-rc.1`, anything with a `-`) stops after the GitHub release: the Homebrew and AUR jobs
skip it.

## How the version works

There is no version to bump in Go code. GoReleaser sets `internal/paths.Version` from the tag
with `-ldflags -X` (`.goreleaser.yaml`), and the release workflow passes the tag to
`macos/VibeNotch/build-app.sh` as `VIBE_NOTCH_VERSION`. The `"2.0.0"` default in
`internal/paths/paths.go` only shows up in local builds.

The one version you edit by hand is `version` in `nix/package.nix`. The release workflow compares
it with the tag and fails before building anything if they differ.

## Before tagging

- [ ] CI is green on `main`: `go vet` and `go test` on Linux and macOS, the cross-build, the Nix
      build on Linux and macOS.
- [ ] `gofmt -l .` prints nothing.
- [ ] `go.sum` changed since the last release? Then `vendorHash` in `nix/package.nix` must match:
      set it to `lib.fakeHash`, run `nix build .#vibe-rpc`, and copy the hash from the error. (The
      Nix CI job fails when it's stale.)
- [ ] `version` in `nix/package.nix` is the new version, without the `v`.
- [ ] `CHANGELOG.md` is regenerated: `git cliff --tag vX.Y.Z -o CHANGELOG.md`.
- [ ] Docs in `docs/` cover what changed. New template variables:
      `python3 scripts/gen-template-vars.py`. Then `mdbook build` runs without warnings.
- [ ] Commit (`Release vX.Y.Z`; git-cliff skips that subject).

## Tag and push

```sh
git tag vX.Y.Z
git push origin main vX.Y.Z
```

`.github/workflows/release.yml` then runs three jobs:

1. **release** (Ubuntu): checks the Nix version, runs `go test ./...`, runs GoReleaser (archives
   for macOS universal, Linux and Windows on amd64 and arm64, plus
   `vibe-rpc_<version>_checksums.txt`), then pushes the `vibe-rpc-bin` AUR package if the
   `AUR_KEY` secret is set.
2. **release-notch** (macOS): builds `VibeNotch.app` (universal, ad-hoc signed) and uploads
   `VibeNotch_<version>_darwin_all.zip` and its `.sha256` to the release.
3. **homebrew** (Ubuntu, after both): renders `Formula/vibe-rpc.rb` from the checksums and
   pushes it to `chauveaul/homebrew-tap` if the `HOMEBREW_TAP_DEPLOY_KEY` secret is set.

A missing secret is a warning in the job log, not a failure. Read the logs.

## Verify the release

- [ ] The GitHub release has five `vibe-rpc_<version>_*` archives (`darwin_all`, `linux_amd64`,
      `linux_arm64` as `.tar.gz`; `windows_amd64`, `windows_arm64` as `.zip`), the checksums
      file, and the VibeNotch zip with its `.sha256`. Asset names are a contract with `vibe-rpc upgrade` and
      `install.sh`.
- [ ] Homebrew: the tap has a `vibe-rpc <version>` commit, and `brew upgrade vibe-rpc` installs
      the new version with its VibeNotch.app.
- [ ] AUR: `vibe-rpc-bin` shows the new version on aur.archlinux.org.
- [ ] Install script: `curl -fsSL https://raw.githubusercontent.com/chauveaul/vibe-rpc/main/install.sh | sh`
      installs the new version; `vibe-rpc --version` prints it.
- [ ] `vibe-rpc upgrade` from the previous release works and restarts the daemon.
- [ ] `nix profile upgrade vibe-rpc` (or `nix build github:chauveaul/vibe-rpc`) builds.
- [ ] Android APK: not part of the release yet. Once it is, check it's attached and installs over
      the previous one.

## Smoke test

- [ ] `vibe-rpc doctor` is clean on macOS and Linux.
- [ ] A session in at least one agent shows on Discord, then goes idle and clears.
- [ ] VibeNotch on a **notched** MacBook display: live ears while an agent works, hover expands,
      a permission prompt drops down and clicking it focuses the agent.
- [ ] VibeNotch on a **non-notched** display (external monitor or older Mac): it sits at the top
      centre and does the same.
- [ ] Linux notch, if it changed: appears on the top edge, `vibe-rpc notch move left` works.
- [ ] Android, if the feed or the connection changed: the paired app still connects and shows a
      prompt alert.
