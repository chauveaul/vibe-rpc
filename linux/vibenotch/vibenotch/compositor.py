"""Which window is in front, and focusing an agent's window.

Each compositor has its own command-line tool for this. detect_backend picks
one from the session's environment; Desktop runs its commands. Both take the
environment, PATH lookup and command runner as arguments so they can be
tested without a desktop.
"""

import json
import os
import shutil
import subprocess
import time

from .system import child_env, exe_of


def run_command(cmd, timeout=0.6):
    """cmd's stdout, or None when it fails, times out or can't start."""
    try:
        out = subprocess.run(cmd, capture_output=True, timeout=timeout, env=child_env())
        if out.returncode == 0:
            return out.stdout.decode("utf-8", "replace")
    except (OSError, subprocess.SubprocessError):
        pass
    return None


def detect_backend(env, which=shutil.which):
    """hyprland, sway, niri, kdotool, xdotool, wmctrl, or None when there's
    no way to ask this desktop about its windows."""
    desktop = (env.get("XDG_CURRENT_DESKTOP") or "").lower()
    if env.get("HYPRLAND_INSTANCE_SIGNATURE") and which("hyprctl"):
        return "hyprland"
    if env.get("SWAYSOCK") and which("swaymsg"):
        return "sway"
    if env.get("NIRI_SOCKET") and which("niri"):
        return "niri"
    if "kde" in desktop and env.get("WAYLAND_DISPLAY") and which("kdotool"):
        return "kdotool"
    if not env.get("WAYLAND_DISPLAY") and env.get("DISPLAY"):
        if which("xdotool"):
            return "xdotool"
        if which("wmctrl") and which("xprop"):
            return "wmctrl"
    return None


def sway_focused_pid(node):
    if node.get("focused") and node.get("pid"):
        return int(node["pid"])
    for child in (node.get("nodes") or []) + (node.get("floating_nodes") or []):
        pid = sway_focused_pid(child)
        if pid:
            return pid
    return None


class Desktop:
    """Best-effort window queries for Hyprland, Sway, niri, KDE (kdotool)
    and X11 (xdotool or wmctrl). Elsewhere (GNOME on Wayland) VibeNotch can't
    tell which window is in front, so alerts always show and clicking one
    dismisses it."""

    def __init__(self, x11_session=None, env=None, which=shutil.which, run=run_command, clock=time.monotonic):
        self.kind = detect_backend(os.environ if env is None else env, which)
        self._run = run
        self._clock = clock
        self._front = (0.0, None)

    def front_pid(self):
        """The pid owning the focused window, or None (cached for 0.5s)."""
        at, pid = self._front
        now = self._clock()
        if now - at < 0.5:
            return pid
        pid = self._query_front()
        self._front = (now, pid)
        return pid

    def _query_front(self):
        k, run = self.kind, self._run
        try:
            if k == "hyprland":
                out = run(["hyprctl", "-j", "activewindow"])
                return int(json.loads(out).get("pid") or 0) or None if out else None
            if k == "sway":
                out = run(["swaymsg", "-t", "get_tree", "-r"])
                return sway_focused_pid(json.loads(out)) if out else None
            if k == "niri":
                out = run(["niri", "msg", "--json", "focused-window"])
                return int((json.loads(out) or {}).get("pid") or 0) or None if out else None
            if k in ("xdotool", "kdotool"):
                out = run([k, "getactivewindow", "getwindowpid"])
                return int(out.strip().splitlines()[-1]) if out and out.strip() else None
            if k == "wmctrl":
                out = run(["xprop", "-root", "_NET_ACTIVE_WINDOW"])
                if not out or "#" not in out:
                    return None
                wid = out.split("#")[-1].strip().split(",")[0]
                out = run(["xprop", "-id", wid, "_NET_WM_PID"])
                return int(out.split("=")[-1]) if out and "=" in out else None
        except (ValueError, TypeError, AttributeError, IndexError):
            return None
        return None

    def is_front_app(self, pid, app, exe_of=exe_of):
        """Whether the agent's app (by pid, or by executable path) is the
        focused window."""
        front = self.front_pid() if self.kind else None
        if not front:
            return False
        if pid and pid > 0 and front == pid:
            return True
        return bool(app) and exe_of(front) == app

    def focus(self, pid):
        """Brings pid's window forward; False when that isn't possible."""
        k, run = self.kind, self._run
        self._front = (0.0, None)
        if not pid or not k:
            return False
        if k == "hyprland":
            return run(["hyprctl", "dispatch", "focuswindow", "pid:%d" % pid]) is not None
        if k == "sway":
            return run(["swaymsg", "[pid=%d] focus" % pid]) is not None
        if k == "niri":
            out = run(["niri", "msg", "--json", "windows"])
            try:
                for w in json.loads(out or "[]"):
                    if w.get("pid") == pid:
                        return run(["niri", "msg", "action", "focus-window", "--id", str(w["id"])]) is not None
            except (ValueError, TypeError, KeyError):
                pass
            return False
        if k in ("xdotool", "kdotool"):
            out = run([k, "search", "--pid", str(pid)])
            wins = (out or "").split()
            if wins:
                return run([k, "windowactivate", wins[-1]]) is not None
            return False
        if k == "wmctrl":
            out = run(["wmctrl", "-lp"])
            for line in (out or "").splitlines():
                parts = line.split()
                if len(parts) > 2 and parts[2] == str(pid):
                    return run(["wmctrl", "-ia", parts[0]]) is not None
        return False
