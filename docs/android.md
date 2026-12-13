# Android app

The Android companion app lives in `android/`. It shows the live dashboard, delivers the same
alerts as VibeNotch (permission and question prompts, finished turns, usage-limit resets), and has
5 home-screen widgets: **Last 12 Months** (heatmap), **Live Status**, **Usage Quotas**, **Today &
Streak** and **Running Sessions**. It needs Android 8.0 (API 26) or later.

Its notifications are worded like VibeNotch's banners ("Claude Code finished", "vibe-rpc · ready
for your next prompt"), so an alert reads the same on the computer and the phone. On Android 12
and later the app takes its colours from your wallpaper (Material You); on older versions it uses
VibeNotch's monochrome palette. The widgets are styled like the notch's islands. Usage bars show
Claude Code and Antigravity limits; Codex and Copilot aren't in the app yet.

## Install

Download `vibe-rpc-android-<version>.apk` from the
[latest release](https://github.com/chauveaul/vibe-rpc/releases/latest) on your phone and open it.
Android asks you to allow installs from your browser or file manager the first time. Each release
also has a `.sha256` file to check the download against:

```bash
shasum -a 256 -c vibe-rpc-android-<version>.apk.sha256
```

Releases are signed with the same key, so a newer APK installs over the old one. A debug build you made
yourself has a different key: uninstall it first. Prereleases have
no APK, and releases before the APK job existed (v2.11.2 and earlier) have none either; build it
yourself ([below](#build-it)) for those.

The phone talks **directly to your computer**: over the same Wi-Fi, over Tailscale/WireGuard, or
over USB with `adb reverse`. There is no cloud server, no Firebase/FCM and no push relay
([ADR 0004](adr/0004-mobile-direct-lan.md)). The computer serves a read-only feed that needs a
token on every request.

## Pair

```bash
vibe-rpc mobile pair
```

This turns on the listener (`mobile.enabled`), creates a token if there is none, makes sure the
daemon runs, and prints the host, port (`47476`), token and a `viberpc://pair?…` URI. If the
printed address isn't the one your phone can reach (say, you use Tailscale), pass it:
`vibe-rpc mobile pair --host 100.x.y.z`. `--port` picks another port.

Then open **vibe-rpc** on your phone and paste the URI, or enter the host, port and token by hand,
and pin any of the 5 widgets to your home screen.

Over USB without Wi-Fi:

```bash
adb reverse tcp:47476 tcp:47476
```

and use host `127.0.0.1` in the app.

## Manage

```bash
vibe-rpc mobile status         # on or off, the port, the daemon, your LAN/VPN addresses
vibe-rpc mobile rotate-token   # new token; paired phones must pair again
vibe-rpc mobile off            # stop listening on the network
```

## Security

The listener answers on every network interface, only to `GET` requests, and only with a valid
bearer token. It can't change settings. Traffic is plain HTTP, so someone who can watch your
network can read the token and the feed: use it at home, over a VPN, or over USB, not on public
Wi-Fi. More in [Privacy and security](privacy.md#the-mobile-listener).

## Build it

CI builds, lints and unit-tests the app on every change to `android/` (the `Android` workflow), and
the release workflow attaches a signed APK to each stable release. To build and install a debug
copy yourself from `android/` (JDK 17 or later and the Android SDK):

```bash
cd android
./gradlew :app:assembleDebug
adb install app/build/outputs/apk/debug/app-debug.apk
```
