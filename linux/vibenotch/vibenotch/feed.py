"""The `vibe-rpc notch-feed` stream (Feed.swift): finding the binary,
splitting its output into JSON snapshots, and reading fields from them.

The process itself is run by feedclient.FeedClient, which needs GLib; this
module doesn't, so the parsing can be tested on its own.
"""

import json
import os
import shutil


def fget(d, *keys, default=None):
    """d[k1][k2]..., or default when any step is missing or not a dict."""
    for k in keys:
        if not isinstance(d, dict):
            return default
        d = d.get(k)
        if d is None:
            return default
    return d


class LineDecoder:
    """Turns chunks of notch-feed output into snapshots: one JSON object per
    line. Blank lines, broken JSON and anything that isn't an object are
    skipped; a partial line waits for the rest of it."""

    def __init__(self):
        self.buf = b""

    def push(self, chunk):
        """Adds chunk and returns the complete snapshots it finished, in order."""
        self.buf += chunk
        out = []
        while b"\n" in self.buf:
            line, self.buf = self.buf.split(b"\n", 1)
            if not line.strip():
                continue
            try:
                decoded = json.loads(line)
            except ValueError:
                continue
            if isinstance(decoded, dict):
                out.append(decoded)
        return out

    def reset(self):
        self.buf = b""


def binary_candidates(explicit, store, env=None, which=shutil.which, home=None):
    """Where vibe-rpc might be, best first: --vibe-rpc <path> (passed by
    `vibe-rpc notch`), $VIBE_RPC_BIN, the last path that worked, then common
    install locations."""
    env = os.environ if env is None else env
    home = os.path.expanduser("~") if home is None else home
    user = env.get("USER", "")
    return [explicit, env.get("VIBE_RPC_BIN"), store.get("vibeRpcBinary"), which("vibe-rpc"),
            "/usr/bin/vibe-rpc", "/usr/local/bin/vibe-rpc", home + "/.local/bin/vibe-rpc",
            home + "/go/bin/vibe-rpc", home + "/.nix-profile/bin/vibe-rpc",
            "/etc/profiles/per-user/%s/bin/vibe-rpc" % user, "/run/current-system/sw/bin/vibe-rpc",
            "/home/linuxbrew/.linuxbrew/bin/vibe-rpc"]


def locate_binary(store, explicit, **kw):
    """The first candidate that's an executable file, remembered in store."""
    for c in binary_candidates(explicit, store, **kw):
        if c and os.path.isfile(c) and os.access(c, os.X_OK):
            if store.get("vibeRpcBinary") != c:
                store.set("vibeRpcBinary", c)
            return c
    return None


LIVE_STATUSES = ("working", "thinking", "compacting", "notification", "dual", "trigger")


def active_count(f):
    """Sessions doing something right now (the live ear's "×N" badge)."""
    if not f:
        return 0
    running = [s for s in (f.get("running") or []) if isinstance(s, dict)]
    return max(1 if f.get("active") else 0, sum(1 for s in running if s.get("status") in LIVE_STATUSES))


def other_sessions(f):
    """The running sessions other than the one on the Discord card."""
    if not f:
        return []
    out = [s for s in (f.get("running") or []) if isinstance(s, dict)]
    for i, s in enumerate(out):
        if s.get("source") == f.get("source") and (s.get("project") or "") == (f.get("project") or ""):
            del out[i]
            break
    return out
