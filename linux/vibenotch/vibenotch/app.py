"""Startup: one instance per session, the right GDK backend, then the main loop."""

import os
import signal
import sys

from .cli import parse_args
from .controller import Controller
from .gtk import Gdk, GLib, GObject, Gtk
from .system import state_dir
from .window import layer_supported

_lock_file = None


def single_instance():
    """Only one VibeNotch per user session."""
    global _lock_file
    import fcntl
    run_dir = os.environ.get("XDG_RUNTIME_DIR") or state_dir()
    try:
        os.makedirs(run_dir, exist_ok=True)
        # Held open, and so locked, for as long as the process runs.
        _lock_file = open(os.path.join(run_dir, "vibenotch.lock"), "w")  # noqa: SIM115
        fcntl.flock(_lock_file, fcntl.LOCK_EX | fcntl.LOCK_NB)
        return True
    except BlockingIOError:
        return False
    except OSError:
        return True


def ensure_backend():
    """Wayland without layer-shell (GNOME) can't place a panel at a screen
    edge, so fall back to X11 through XWayland by restarting once."""
    display = Gdk.Display.get_default()
    if display is None:
        sys.stderr.write("VibeNotch: no display to connect to (WAYLAND_DISPLAY / DISPLAY unset).\n")
        sys.exit(1)
    if GObject.type_name(display.__gtype__) != "GdkWaylandDisplay":
        return
    if layer_supported():
        return
    if os.environ.get("DISPLAY") and not os.environ.get("VIBENOTCH_REEXEC"):
        env = dict(os.environ)
        env["VIBENOTCH_ORIG_GDK_BACKEND"] = env.get("GDK_BACKEND", "")
        env["GDK_BACKEND"] = "x11"
        env["VIBENOTCH_REEXEC"] = "1"
        os.execve(sys.executable, [sys.executable, *sys.argv], env)
    sys.stderr.write("VibeNotch: this compositor has no layer-shell and no XWayland, so the panel can't be "
                     "docked to a screen edge. Install gtk-layer-shell or enable XWayland.\n")


def main():
    args = parse_args(sys.argv[1:])
    ensure_backend()
    if not args["preview"] and not single_instance():
        sys.stderr.write("VibeNotch is already running.\n")
        return 0
    ctl = Controller(args)
    for sig in (signal.SIGTERM, signal.SIGINT, signal.SIGHUP):
        GLib.unix_signal_add(GLib.PRIORITY_DEFAULT, sig, lambda *a: (ctl.quit(), False)[1])
    ctl.start()
    Gtk.main()
    return 0
