# Android app

The Android companion app lives in `android/`. It shows the live dashboard, delivers the same
alerts as VibeNotch (permission and question prompts, finished turns, usage-limit resets), and has
5 home-screen widgets: **Last 12 Months** (heatmap), **Live Status**, **Usage Quotas**, **Today &
Streak** and **Running Sessions**. It needs Android 8.0 (API 26) or later.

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

There is no published APK yet. Build and install it from `android/` (JDK 17 and the Android SDK):

```bash
cd android
./gradlew :app:assembleDebug
adb install app/build/outputs/apk/debug/app-debug.apk
```
