"""Paths, saved settings, and the processes VibeNotch runs or looks at."""

import json
import os
import sys


def debug(fmt, *args):
    if os.environ.get("VIBENOTCH_DEBUG"):
        sys.stderr.write("vibenotch: " + (fmt % args) + "\n")


def state_dir():
    base = os.environ.get("XDG_STATE_HOME") or os.path.expanduser("~/.local/state")
    return os.path.join(base, "vibe-rpc")


class Store:
    """Small persistent key/value store (UserDefaults on macOS)."""

    def __init__(self, path=None):
        self.path = path or os.path.join(state_dir(), "vibenotch.json")
        try:
            with open(self.path) as f:
                self.data = json.load(f)
            if not isinstance(self.data, dict):
                self.data = {}
        except (OSError, ValueError):
            self.data = {}

    def get(self, key, default=None):
        return self.data.get(key, default)

    def set(self, key, value):
        self.data[key] = value
        try:
            os.makedirs(os.path.dirname(self.path), mode=0o700, exist_ok=True)
            tmp = self.path + ".tmp"
            with open(tmp, "w") as f:
                json.dump(self.data, f)
            os.chmod(tmp, 0o600)
            os.replace(tmp, self.path)
        except OSError:
            pass


def child_env():
    """The environment for commands we run, without our X11 fallback."""
    env = dict(os.environ)
    env.pop("VIBENOTCH_REEXEC", None)
    orig = env.pop("VIBENOTCH_ORIG_GDK_BACKEND", None)
    if orig is not None:
        if orig:
            env["GDK_BACKEND"] = orig
        else:
            env.pop("GDK_BACKEND", None)
    return env


def exe_of(pid):
    try:
        return os.readlink("/proc/%d/exe" % pid)
    except (OSError, TypeError):
        return None


def pid_alive(pid):
    try:
        os.kill(pid, 0)
        return True
    except PermissionError:
        return True
    except (OSError, TypeError):
        return False
