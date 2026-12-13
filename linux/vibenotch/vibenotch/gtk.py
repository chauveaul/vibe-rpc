"""PyGObject setup: picks the GTK 3 typelib versions once, then hands the
modules out. Everything that draws or talks to GLib imports them from here,
so the version pins live in one place and the GTK-free modules never load gi."""

import warnings

import gi

# PixbufAnimation and GLib.unix_signal_add are deprecated in the newest
# PyGObject / gdk-pixbuf but are what older distros have; keep stderr quiet.
warnings.filterwarnings("ignore", category=DeprecationWarning)
warnings.filterwarnings("ignore", message=".*deprecated.*")

gi.require_version("Gtk", "3.0")
gi.require_version("Gdk", "3.0")
gi.require_version("GdkPixbuf", "2.0")
gi.require_version("Pango", "1.0")
gi.require_version("PangoCairo", "1.0")
try:
    gi.require_version("GtkLayerShell", "0.1")
    from gi.repository import GtkLayerShell
except (ValueError, ImportError):
    GtkLayerShell = None  # optional: without it VibeNotch runs as an X11 overlay

import cairo  # noqa: E402
from gi.repository import Gdk, GdkPixbuf, Gio, GLib, GObject, Gtk, Pango, PangoCairo  # noqa: E402

__all__ = ["cairo", "Gdk", "GdkPixbuf", "Gio", "GLib", "GObject", "Gtk", "GtkLayerShell", "Pango", "PangoCairo"]
