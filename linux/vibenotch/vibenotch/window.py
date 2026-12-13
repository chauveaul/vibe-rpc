"""The window: a transparent strip docked to one screen edge."""

import os

from .geometry import strip_depth, vertical
from .gtk import Gdk, Gtk, GtkLayerShell


def layer_supported():
    if GtkLayerShell is None:
        return False
    if hasattr(GtkLayerShell, "is_supported"):
        return GtkLayerShell.is_supported()
    return True  # gtk-layer-shell < 0.6 can't tell; assume the compositor has it


class Notch(Gtk.Window):
    """A transparent strip along one screen edge. The notch silhouette is
    drawn inside it; outside the silhouette clicks pass through to the apps
    below (the input region follows the visible shape)."""

    def __init__(self, ctl, layer, composited_hint=True):
        self.layer = layer
        Gtk.Window.__init__(self, type=Gtk.WindowType.TOPLEVEL if layer else Gtk.WindowType.POPUP)
        self.ctl = ctl
        self.set_title("VibeNotch")
        self.set_decorated(False)
        self.set_app_paintable(True)
        self.set_skip_taskbar_hint(True)
        self.set_skip_pager_hint(True)
        self.set_accept_focus(False)
        self.set_resizable(True)
        screen = self.get_screen()
        visual = screen.get_rgba_visual()
        if visual is not None:
            self.set_visual(visual)
        self.composited = visual is not None and screen.is_composited()
        if layer:
            L = GtkLayerShell
            L.init_for_window(self)
            L.set_layer(self, L.Layer.OVERLAY)
            L.set_namespace(self, "vibenotch")
            L.set_exclusive_zone(self, -1)
            if hasattr(L, "set_keyboard_mode"):
                L.set_keyboard_mode(self, L.KeyboardMode.NONE)
            else:
                L.set_keyboard_interactivity(self, False)
        self.add_events(Gdk.EventMask.POINTER_MOTION_MASK | Gdk.EventMask.BUTTON_PRESS_MASK |
                        Gdk.EventMask.BUTTON_RELEASE_MASK | Gdk.EventMask.LEAVE_NOTIFY_MASK |
                        Gdk.EventMask.ENTER_NOTIFY_MASK)
        self.set_has_tooltip(True)
        self.connect("draw", self.ctl.draw)
        self.connect("motion-notify-event", self.ctl.on_motion)
        self.connect("leave-notify-event", self.ctl.on_leave)
        self.connect("enter-notify-event", self.ctl.on_enter)
        self.connect("button-press-event", self.ctl.on_press)
        self.connect("button-release-event", self.ctl.on_release)
        self.connect("query-tooltip", self.ctl.on_tooltip)
        self.connect("size-allocate", lambda *a: self.ctl.on_resized())

    def monitor(self):
        display = self.get_display()
        want = os.environ.get("VIBENOTCH_MONITOR")
        if want:
            for i in range(display.get_n_monitors()):
                m = display.get_monitor(i)
                if want in (str(i), m.get_model() or "", m.get_manufacturer() or ""):
                    return m
        return display.get_primary_monitor() or display.get_monitor(0)

    def place(self, edge):
        """Docks the strip to edge on the chosen monitor."""
        mon = self.monitor()
        geo = mon.get_geometry() if mon is not None else Gdk.Rectangle()
        if mon is None:
            geo.width, geo.height = 1920, 1080
        d = int(strip_depth(edge))
        if self.layer:
            L = GtkLayerShell
            if mon is not None:
                L.set_monitor(self, mon)
            want = {"top": (L.Edge.TOP, L.Edge.LEFT, L.Edge.RIGHT),
                    "bottom": (L.Edge.BOTTOM, L.Edge.LEFT, L.Edge.RIGHT),
                    "left": (L.Edge.LEFT, L.Edge.TOP, L.Edge.BOTTOM),
                    "right": (L.Edge.RIGHT, L.Edge.TOP, L.Edge.BOTTOM)}[edge]
            for e in (L.Edge.TOP, L.Edge.BOTTOM, L.Edge.LEFT, L.Edge.RIGHT):
                L.set_anchor(self, e, e in want)
                L.set_margin(self, e, 0)
            if vertical(edge):
                self.set_size_request(d, -1)
                self.resize(d, max(1, geo.height))
            else:
                self.set_size_request(-1, d)
                self.resize(max(1, geo.width), d)
        else:
            if edge == "top":
                x, y, w, h = geo.x, geo.y, geo.width, d
            elif edge == "bottom":
                x, y, w, h = geo.x, geo.y + geo.height - d, geo.width, d
            elif edge == "left":
                x, y, w, h = geo.x, geo.y, d, geo.height
            else:
                x, y, w, h = geo.x + geo.width - d, geo.y, d, geo.height
            self.set_size_request(w, h)
            self.resize(w, h)
            self.move(x, y)
        return geo
