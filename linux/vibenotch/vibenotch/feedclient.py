"""Runs `vibe-rpc notch-feed` and the other vibe-rpc commands the buttons use."""

import os
import subprocess
import time

from .feed import LineDecoder
from .gtk import GLib
from .system import child_env


class FeedClient:
    """Runs `vibe-rpc notch-feed` and hands each JSON line to on_feed.
    Restarts the feed if it exits (e.g. after `vibe-rpc upgrade`)."""

    def __init__(self, binary, on_feed):
        self.binary = binary
        self.on_feed = on_feed
        self.feed = None
        self.problem = None if binary else "vibe-rpc not found. Install it, then relaunch with `vibe-rpc notch`."
        self.proc = None
        self.decoder = LineDecoder()
        self.stopped = False
        self.watch = None

    def start(self):
        if not self.binary or self.proc is not None or self.stopped:
            return
        try:
            self.proc = subprocess.Popen([self.binary, "notch-feed"], stdout=subprocess.PIPE,
                                         stderr=subprocess.DEVNULL, stdin=subprocess.DEVNULL, env=child_env())
        except OSError as e:
            self.problem = "Couldn't start %s: %s" % (self.binary, e)
            return
        fd = self.proc.stdout.fileno()
        self.watch = GLib.io_add_watch(fd, GLib.PRIORITY_DEFAULT, GLib.IO_IN | GLib.IO_HUP | GLib.IO_ERR, self._readable)

    def _readable(self, fd, cond):
        chunk = b""
        if cond & GLib.IO_IN:
            try:
                chunk = os.read(fd, 1 << 16)
            except OSError:
                chunk = b""
        if not chunk:
            self._exited()
            return False
        for decoded in self.decoder.push(chunk):
            self.problem = None
            if decoded != self.feed:
                self.feed = decoded
                self.on_feed(decoded)
        return True

    def _exited(self):
        p, self.proc, self.watch = self.proc, None, None
        self.decoder.reset()
        if p is not None:
            try:
                p.stdout.close()
                p.wait(timeout=1)
            except Exception:  # noqa: S110 - the child is already gone or going
                pass
        if not self.stopped:
            GLib.timeout_add(2000, lambda: (self.start(), False)[1])

    def stop(self):
        self.stopped = True
        if self.proc is not None:
            try:
                self.proc.terminate()
            except OSError:
                pass

    def run(self, args):
        """Runs a vibe-rpc subcommand in the background (pause, serve...)."""
        log = os.environ.get("VIBENOTCH_DRYRUN")
        if log:
            with open(log, "a") as f:
                f.write("%f %s\n" % (time.time(), " ".join(args)))
            return
        if not self.binary:
            return
        try:
            p = subprocess.Popen([self.binary, *list(args)], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
                                 stdin=subprocess.DEVNULL, env=child_env(), start_new_session=True)
            GLib.child_watch_add(GLib.PRIORITY_DEFAULT, p.pid, lambda *a: None)  # reap it
        except OSError:
            pass
