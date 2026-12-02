#!/usr/bin/env python3
"""VibeNotch for Linux: vibe-rpc's live status panel, docked to a screen edge.

A port of the macOS app (macos/VibeNotch). It streams `vibe-rpc notch-feed`
and shows the same things: a status GIF and session timer while an agent
works, the Discord card, today's stats, usage bars and quick actions on
hover, permission prompts, usage-limit warnings, limit resets and "finished"
banners. It docks to the top, bottom, left or right edge of the screen; drag
it to move it, or right-click it.

Needs Python 3, PyGObject and GTK 3. On Wayland compositors that support
wlr-layer-shell (Hyprland, Sway, KDE Plasma, niri, river, Wayfire...) it uses
gtk-layer-shell; elsewhere (GNOME, X11) it runs as an X11 overlay window,
through XWayland on GNOME.

vibe-rpc embeds this file and launches it with `vibe-rpc notch`; you don't
run it directly. For testing:

    python3 vibenotch.py --vibe-rpc $(command -v vibe-rpc) [--preview MODE] [--edge left]

where MODE is live|expanded|alert|alert2|limit90|limit95|limit100|finished|reset.
VIBENOTCH_DRYRUN=<file> logs button actions to <file> instead of running them.
"""

import ctypes
import json
import math
import os
import shutil
import signal
import subprocess
import sys
import threading
import time
import urllib.request
import warnings

PROCESS_NAME = b"VibeNotch"  # `vibe-rpc notch` finds the app with pgrep -x VibeNotch


def set_process_name():
    try:
        libc = ctypes.CDLL(None)
        libc.prctl(15, ctypes.c_char_p(PROCESS_NAME), 0, 0, 0)  # PR_SET_NAME
    except (OSError, AttributeError):
        pass


set_process_name()  # before the slow imports, so pgrep sees us right away

import gi  # noqa: E402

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
    GtkLayerShell = None

import cairo  # noqa: E402
from gi.repository import Gdk, GdkPixbuf, Gio, GLib, GObject, Gtk, Pango, PangoCairo  # noqa: E402

# ---------------------------------------------------------------------------
# Geometry (mirrors Geometry.swift)
# ---------------------------------------------------------------------------

NOTCH_LEN = 190.0  # Macs without a notch get a 190 pt wide pill, so does Linux
NOTCH_THICK = 32.0
EAR = 74.0
ALERT_ROW = 42.0
EXPANDED_H = (660.0, 210.0)  # top / bottom edge (width, height)
EXPANDED_V = (340.0, 514.0)  # left / right edge (width, height)
ALERT_ROWS_W = 428.0  # row area of a side-edge alert
SHADOW_PAD = 40.0

EDGES = ("top", "bottom", "left", "right")

HIDDEN, LIVE, EXPANDED, ALERT, LIMIT = "hidden", "live", "expanded", "alert", "limit"


def vertical(edge):
    return edge in ("left", "right")


def mode_size(kind, n, edge):
    """(along, across): length parallel to the edge and depth into the screen."""
    if kind == HIDDEN:
        return NOTCH_LEN, NOTCH_THICK
    if kind == LIVE:
        return NOTCH_LEN + 2 * EAR, NOTCH_THICK
    if kind == EXPANDED:
        w, h = EXPANDED_V if vertical(edge) else EXPANDED_H
        return (h, w) if vertical(edge) else (w, h)
    rows = max(1, n)
    if vertical(edge):
        return rows * ALERT_ROW + 20, NOTCH_THICK + 4 + ALERT_ROWS_W + 16
    min_w = 460 if kind == ALERT else 440
    width = min(EXPANDED_H[0], max(NOTCH_LEN + 2 * EAR, min_w))
    return width, NOTCH_THICK + 10 + rows * ALERT_ROW


def strip_depth(edge):
    """How far the transparent window reaches into the screen."""
    if vertical(edge):
        return max(EXPANDED_V[0], NOTCH_THICK + 4 + ALERT_ROWS_W + 16) + SHADOW_PAD
    return max(EXPANDED_H[1], NOTCH_THICK + 10 + 3 * ALERT_ROW) + SHADOW_PAD


class Rect:
    __slots__ = ("x", "y", "w", "h")

    def __init__(self, x, y, w, h):
        self.x, self.y, self.w, self.h = float(x), float(y), float(w), float(h)

    @property
    def maxx(self):
        return self.x + self.w

    @property
    def maxy(self):
        return self.y + self.h

    @property
    def midx(self):
        return self.x + self.w / 2

    @property
    def midy(self):
        return self.y + self.h / 2

    def contains(self, px, py):
        return self.x <= px <= self.maxx and self.y <= py <= self.maxy

    def inset(self, dx, dy):
        return Rect(self.x + dx, self.y + dy, self.w - 2 * dx, self.h - 2 * dy)

    def union(self, o):
        x0, y0 = min(self.x, o.x), min(self.y, o.y)
        return Rect(x0, y0, max(self.maxx, o.maxx) - x0, max(self.maxy, o.maxy) - y0)

    def grow(self, d):
        return Rect(self.x - d, self.y - d, self.w + 2 * d, self.h + 2 * d)

    def __eq__(self, o):
        return isinstance(o, Rect) and (self.x, self.y, self.w, self.h) == (o.x, o.y, o.w, o.h)

    def __repr__(self):
        return "Rect(%g, %g, %g, %g)" % (self.x, self.y, self.w, self.h)


def shape_rect(edge, center, along, across, strip_len, strip_d):
    """The silhouette's rect in window coordinates: flush with the edge,
    centred on `center` along it, kept on screen."""
    c = min(max(center, along / 2), max(along / 2, strip_len - along / 2))
    a0 = c - along / 2
    if edge == "top":
        return Rect(a0, 0, along, across)
    if edge == "bottom":
        return Rect(a0, strip_d - across, along, across)
    if edge == "left":
        return Rect(0, a0, across, along)
    return Rect(strip_d - across, a0, across, along)


def grow_inward(edge, r, along_pad, depth_pad):
    """r widened by along_pad on both ends and deepened by depth_pad."""
    if edge == "top":
        return Rect(r.x - along_pad, r.y, r.w + 2 * along_pad, r.h + depth_pad)
    if edge == "bottom":
        return Rect(r.x - along_pad, r.y - depth_pad, r.w + 2 * along_pad, r.h + depth_pad)
    if edge == "left":
        return Rect(r.x, r.y - along_pad, r.w + depth_pad, r.h + 2 * along_pad)
    return Rect(r.x - depth_pad, r.y - along_pad, r.w + depth_pad, r.h + 2 * along_pad)


def edge_matrix(edge, win_w, win_h):
    """Maps a top-edge frame (x along the edge, y into the screen) onto the window."""
    if edge == "top":
        return cairo.Matrix(1, 0, 0, 1, 0, 0)
    if edge == "bottom":
        return cairo.Matrix(1, 0, 0, -1, 0, win_h)
    if edge == "left":
        return cairo.Matrix(0, 1, 1, 0, 0, 0)
    return cairo.Matrix(0, 1, -1, 0, win_w, 0)


def from_edge_frame(edge, er, win_w, win_h):
    """The inverse of to_edge_frame."""
    if edge == "top":
        return Rect(er.x, er.y, er.w, er.h)
    if edge == "bottom":
        return Rect(er.x, win_h - er.maxy, er.w, er.h)
    if edge == "left":
        return Rect(er.y, er.x, er.h, er.w)
    return Rect(win_w - er.maxy, er.x, er.h, er.w)


def to_edge_frame(edge, r, win_w, win_h):
    """r (window coords) in the top-edge frame."""
    if edge == "top":
        return Rect(r.x, r.y, r.w, r.h)
    if edge == "bottom":
        return Rect(r.x, win_h - r.maxy, r.w, r.h)
    if edge == "left":
        return Rect(r.y, r.x, r.h, r.w)
    return Rect(r.y, win_w - r.maxx, r.h, r.w)


# ---------------------------------------------------------------------------
# Palette (Views.swift)
# ---------------------------------------------------------------------------


def debug(fmt, *args):
    if os.environ.get("VIBENOTCH_DEBUG"):
        sys.stderr.write("vibenotch: " + (fmt % args) + "\n")


def gray(v, a=1.0):
    return (v, v, v, a)


class Palette:
    text = gray(0.96)
    soft = gray(0.78)
    mute = gray(0.55)
    faint = gray(0.37)
    card = (1, 1, 1, 0.06)
    border = (1, 1, 1, 0.09)
    green = (0.29, 0.87, 0.50, 1)
    amber = (0.98, 0.80, 0.08, 1)
    orange = (0.98, 0.57, 0.24, 1)
    red = (0.97, 0.44, 0.44, 1)
    white = (1, 1, 1, 1)
    black = (0, 0, 0, 1)

    @staticmethod
    def limit_color(threshold):
        if threshold >= 100:
            return Palette.red
        if threshold >= 95:
            return Palette.orange
        return Palette.amber

    @staticmethod
    def status_color(s):
        if s in ("working", "thinking", "compacting", "dual", "trigger"):
            return Palette.green
        if s == "notification":
            return Palette.amber
        if s == "shipped":
            return Palette.white
        return Palette.faint


def with_alpha(c, a):
    return (c[0], c[1], c[2], c[3] * a)


# ---------------------------------------------------------------------------
# Drawing helpers
# ---------------------------------------------------------------------------

SANS = "Inter, Cantarell, Noto Sans, DejaVu Sans, Sans"
MONO = "JetBrains Mono, Fira Code, Noto Sans Mono, DejaVu Sans Mono, Monospace"
WEIGHTS = {
    "regular": Pango.Weight.NORMAL,
    "medium": Pango.Weight.MEDIUM,
    "semibold": Pango.Weight.SEMIBOLD,
    "bold": Pango.Weight.BOLD,
    "heavy": Pango.Weight.HEAVY,
}

_pango_ctx = None
_layouts = {}


def layout(text, size, weight="regular", mono=False, width=None, lines=1, tracking=0.0, align="left"):
    """A cached Pango layout: size in px, ellipsized to width."""
    global _pango_ctx
    key = (text, size, weight, mono, width, lines, tracking, align)
    lo = _layouts.get(key)
    if lo is not None:
        return lo
    if _pango_ctx is None:
        _pango_ctx = PangoCairo.FontMap.get_default().create_context()
        opts = cairo.FontOptions()
        opts.set_antialias(cairo.ANTIALIAS_GRAY)
        opts.set_hint_style(cairo.HINT_STYLE_SLIGHT)
        opts.set_hint_metrics(cairo.HINT_METRICS_OFF)
        PangoCairo.context_set_font_options(_pango_ctx, opts)
    lo = Pango.Layout.new(_pango_ctx)
    desc = Pango.FontDescription.from_string(MONO if mono else SANS)
    desc.set_absolute_size(size * Pango.SCALE)
    desc.set_weight(WEIGHTS[weight])
    lo.set_font_description(desc)
    if tracking:
        attrs = Pango.AttrList()
        attrs.insert(Pango.attr_letter_spacing_new(int(tracking * Pango.SCALE)))
        lo.set_attributes(attrs)
    if width is not None:
        lo.set_width(int(max(1, width) * Pango.SCALE))
        lo.set_ellipsize(Pango.EllipsizeMode.END)
        if lines > 1:
            lo.set_wrap(Pango.WrapMode.WORD_CHAR)
            lo.set_height(-lines)
    lo.set_alignment({"left": Pango.Alignment.LEFT, "center": Pango.Alignment.CENTER,
                      "right": Pango.Alignment.RIGHT}[align])
    lo.set_text(text, -1)
    if len(_layouts) > 600:
        _layouts.clear()
    _layouts[key] = lo
    return lo


def text_size(lo):
    w, h = lo.get_pixel_size()
    return float(w), float(h)


def draw_text(cr, x, y, text, size, color, weight="regular", mono=False, width=None, lines=1,
              tracking=0.0, align="left", valign_h=None):
    """Draws text with its top-left at (x, y), or vertically centred in a
    box of height valign_h starting at y. Returns (width, height)."""
    lo = layout(text, size, weight, mono, width, lines, tracking, align)
    w, h = text_size(lo)
    if valign_h is not None:
        y = y + (valign_h - h) / 2
    cr.set_source_rgba(*color)
    cr.move_to(x, y)
    PangoCairo.show_layout(cr, lo)
    cr.new_path()  # don't leave a current point for the next arc to join
    return w, h


def rounded_rect(cr, r, radius):
    rad = max(0.0, min(radius, r.w / 2, r.h / 2))
    if rad <= 0:
        cr.rectangle(r.x, r.y, r.w, r.h)
        return
    cr.new_sub_path()
    cr.arc(r.maxx - rad, r.y + rad, rad, -math.pi / 2, 0)
    cr.arc(r.maxx - rad, r.maxy - rad, rad, 0, math.pi / 2)
    cr.arc(r.x + rad, r.maxy - rad, rad, math.pi / 2, math.pi)
    cr.arc(r.x + rad, r.y + rad, rad, math.pi, 3 * math.pi / 2)
    cr.close_path()


def fill_rounded(cr, r, radius, color):
    rounded_rect(cr, r, radius)
    cr.set_source_rgba(*color)
    cr.fill()


def stroke_rounded(cr, r, radius, color, width=1.0):
    rounded_rect(cr, r.inset(width / 2, width / 2), radius - width / 2)
    cr.set_source_rgba(*color)
    cr.set_line_width(width)
    cr.stroke()


def capsule(cr, r):
    rounded_rect(cr, r, r.h / 2)


def quad_to(cr, x0, y0, cx, cy, x2, y2):
    cr.curve_to(x0 + 2 / 3 * (cx - x0), y0 + 2 / 3 * (cy - y0),
                x2 + 2 / 3 * (cx - x2), y2 + 2 / 3 * (cy - y2), x2, y2)


def notch_path(cr, r, top_radius, bottom_radius):
    """NotchShape from Views.swift, in the top-edge frame: flat top flush with
    the edge, small concave flares at the top corners, rounded bottom ones."""
    t = min(top_radius, r.w / 4)
    b = max(0.0, min(bottom_radius, (r.w - 2 * t) / 2, r.h - t))
    x0, y0, x1, y1 = r.x, r.y, r.maxx, r.maxy
    cr.move_to(x0, y0)
    quad_to(cr, x0, y0, x0 + t, y0, x0 + t, y0 + t)
    cr.line_to(x0 + t, y1 - b)
    quad_to(cr, x0 + t, y1 - b, x0 + t, y1, x0 + t + b, y1)
    cr.line_to(x1 - t - b, y1)
    quad_to(cr, x1 - t - b, y1, x1 - t, y1, x1 - t, y1 - b)
    cr.line_to(x1 - t, y0 + t)
    quad_to(cr, x1 - t, y0 + t, x1 - t, y0, x1, y0)
    cr.close_path()


# --- Icons standing in for the SF Symbols the macOS app uses ---------------


def icon(cr, name, cx, cy, s, color):
    """Draws a small glyph centred on (cx, cy), about s px tall."""
    cr.save()
    cr.new_path()
    cr.set_source_rgba(*color)
    cr.set_line_cap(cairo.LINE_CAP_ROUND)
    cr.set_line_join(cairo.LINE_JOIN_ROUND)
    h = s / 2
    if name == "play":
        cr.move_to(cx - h * 0.7, cy - h)
        cr.line_to(cx + h * 0.9, cy)
        cr.line_to(cx - h * 0.7, cy + h)
        cr.close_path()
        cr.fill()
    elif name == "pause":
        bw = s * 0.28
        fill_rounded(cr, Rect(cx - h * 0.75, cy - h, bw, s), 1, color)
        fill_rounded(cr, Rect(cx + h * 0.75 - bw, cy - h, bw, s), 1, color)
    elif name == "grid":
        g = s * 0.42
        gap = s - 2 * g
        for dx in (0, g + gap):
            for dy in (0, g + gap):
                stroke_rounded(cr, Rect(cx - h + dx, cy - h + dy, g, g), 1.5, color, 1.4)
    elif name == "sliders":
        cr.set_line_width(1.4)
        for i, k in enumerate((0.3, 0.7, 0.45)):
            y = cy - h + s * (i + 0.5) / 3
            cr.move_to(cx - h, y)
            cr.line_to(cx + h, y)
            cr.stroke()
            cr.arc(cx - h + s * k, y, s * 0.13, 0, 2 * math.pi)
            cr.fill()
    elif name == "sparkles":
        star(cr, cx - s * 0.08, cy + s * 0.08, s * 0.62)
        star(cr, cx + s * 0.32, cy - s * 0.3, s * 0.3)
        cr.fill()
    elif name == "hourglass":
        cr.set_line_width(1.3)
        cr.move_to(cx - h * 0.7, cy - h)
        cr.line_to(cx + h * 0.7, cy - h)
        cr.line_to(cx - h * 0.7, cy + h)
        cr.line_to(cx + h * 0.7, cy + h)
        cr.close_path()
        cr.stroke()
    elif name == "gauge":
        cr.set_line_width(1.3)
        cr.arc(cx, cy + h * 0.35, h, math.pi, 2 * math.pi)
        cr.stroke()
        cr.move_to(cx, cy + h * 0.35)
        cr.line_to(cx - h * 0.45, cy - h * 0.25)
        cr.stroke()
    elif name == "check":
        cr.set_line_width(max(1.6, s * 0.2))
        cr.move_to(cx - h * 0.8, cy)
        cr.line_to(cx - h * 0.2, cy + h * 0.6)
        cr.line_to(cx + h * 0.85, cy - h * 0.6)
        cr.stroke()
    elif name == "reset":
        cr.set_line_width(max(1.5, s * 0.18))
        cr.arc(cx, cy, h * 0.8, -math.pi * 0.95, math.pi * 0.6)
        cr.stroke()
        ax, ay = cx - h * 0.8, cy - h * 0.05
        cr.move_to(ax - h * 0.45, ay - h * 0.35)
        cr.line_to(ax, ay)
        cr.line_to(ax + h * 0.35, ay - h * 0.45)
        cr.stroke()
    elif name == "open":
        cr.set_line_width(1.3)
        rounded_rect(cr, Rect(cx - h, cy - h * 0.7, s * 0.8, s * 0.85), 2)
        cr.stroke()
        cr.move_to(cx - h * 0.1, cy + h * 0.1)
        cr.line_to(cx + h, cy - h)
        cr.stroke()
        cr.move_to(cx + h * 0.3, cy - h)
        cr.line_to(cx + h, cy - h)
        cr.line_to(cx + h, cy - h * 0.3)
        cr.stroke()
    elif name == "xmark":
        cr.set_line_width(max(1.4, s * 0.2))
        cr.move_to(cx - h, cy - h)
        cr.line_to(cx + h, cy + h)
        cr.move_to(cx + h, cy - h)
        cr.line_to(cx - h, cy + h)
        cr.stroke()
    cr.restore()


def star(cr, cx, cy, s):
    h = s / 2
    k = h * 0.22
    cr.move_to(cx, cy - h)
    cr.curve_to(cx + k * 0.3, cy - k, cx + k, cy - k * 0.3, cx + h, cy)
    cr.curve_to(cx + k, cy + k * 0.3, cx + k * 0.3, cy + k, cx, cy + h)
    cr.curve_to(cx - k * 0.3, cy + k, cx - k, cy + k * 0.3, cx - h, cy)
    cr.curve_to(cx - k, cy - k * 0.3, cx - k * 0.3, cy - k, cx, cy - h)
    cr.close_path()


def brand_mark(cr, x, y, size=18.0):
    """The vibe-rpc double-V + presence-dot icon (BrandMark in Views.swift)."""
    r = Rect(x, y, size, size)
    g = cairo.LinearGradient(0, y, 0, y + size)
    g.add_color_stop_rgb(0, 0.11, 0.12, 0.15)
    g.add_color_stop_rgb(1, 0.04, 0.05, 0.06)
    rounded_rect(cr, r, 5)
    cr.set_source(g)
    cr.fill()
    stroke_rounded(cr, r, 5, (1, 1, 1, 0.24), 0.75)
    w = h = size
    cr.save()
    cr.translate(x, y)
    cr.set_line_cap(cairo.LINE_CAP_ROUND)
    cr.set_line_join(cairo.LINE_JOIN_ROUND)
    cr.set_line_width(w * 0.075)
    cr.set_source_rgba(1, 1, 1, 0.55)
    cr.move_to(w * 0.398, h * 0.295)
    cr.line_to(w * 0.5, h * 0.525)
    cr.line_to(w * 0.602, h * 0.295)
    cr.stroke()
    lg = cairo.LinearGradient(w * 0.3, h * 0.3, w * 0.6, h * 0.8)
    lg.add_color_stop_rgb(0, 1, 1, 1)
    lg.add_color_stop_rgb(1, 0.74, 0.74, 0.74)
    cr.set_source(lg)
    cr.set_line_width(w * 0.125)
    cr.move_to(w * 0.265, h * 0.315)
    cr.line_to(w * 0.5, h * 0.77)
    cr.line_to(w * 0.735, h * 0.315)
    cr.stroke()
    cr.set_source_rgb(1, 1, 1)
    cr.arc(w * 0.5, h * 0.215, w * 0.072, 0, 2 * math.pi)
    cr.fill()
    cr.restore()


# ---------------------------------------------------------------------------
# Images: animated status art and agent logos
# ---------------------------------------------------------------------------


class AnimatedArt:
    """A GIF (or still image) played with GdkPixbuf, scaled once per frame."""

    def __init__(self, anim):
        self.anim = anim
        self.static = anim.is_static_image()
        self.iter = None if self.static else anim.get_iter(None)
        self.cache = {}  # size -> surface for the current frame

    def surface(self, size):
        size = max(1, int(round(size)))
        if not self.static and self.iter.advance(None):
            self.cache.clear()
        s = self.cache.get(size)
        if s is None:
            pb = self.anim.get_static_image() if self.static else self.iter.get_pixbuf()
            if pb is None:
                return None
            w, h = pb.get_width(), pb.get_height()
            k = size / float(max(w, h))  # scale to fit
            sw, sh = max(1, int(round(w * k))), max(1, int(round(h * k)))
            scaled = pb.scale_simple(sw, sh, GdkPixbuf.InterpType.BILINEAR)
            s = Gdk.cairo_surface_create_from_pixbuf(scaled, 1, None)
            self.cache[size] = s
        return s


class ArtLoader:
    """Loads status art from a file or URL, keeping the last few around."""

    def __init__(self, on_ready):
        self.on_ready = on_ready
        self.arts = {}
        self.pending = set()
        self.cache_dir = os.path.join(state_dir(), "vibenotch-art")

    def get(self, key, is_url):
        if key in self.arts:
            return self.arts[key]
        if is_url:
            if key not in self.pending:
                self.pending.add(key)
                threading.Thread(target=self._fetch, args=(key,), daemon=True).start()
            return None
        art = None
        try:
            art = AnimatedArt(GdkPixbuf.PixbufAnimation.new_from_file(key))
        except GLib.Error:
            pass
        self._keep(key, art)
        return art

    def _keep(self, key, art):
        if len(self.arts) > 12:
            self.arts.clear()
        self.arts[key] = art

    def _fetch(self, url):
        path = None
        try:
            os.makedirs(self.cache_dir, mode=0o700, exist_ok=True)
            path = os.path.join(self.cache_dir, "%x.img" % (hash(url) & 0xFFFFFFFF))
            req = urllib.request.Request(url, headers={"User-Agent": "VibeNotch"})
            with urllib.request.urlopen(req, timeout=15) as resp:
                data = resp.read(16 << 20)
            with open(path, "wb") as f:
                f.write(data)
            os.chmod(path, 0o600)
        except Exception:
            path = None

        def done():
            self.pending.discard(url)
            art = None
            if path:
                try:
                    art = AnimatedArt(GdkPixbuf.PixbufAnimation.new_from_file(path))
                except GLib.Error:
                    pass
            self._keep(url, art)
            self.on_ready()
            return False

        GLib.idle_add(done)


AGENT_NAMES = {"claude": "Claude Code", "opencode": "OpenCode", "codex": "Codex", "copilot": "Copilot", "jcode": "jcode"}


def agent_name(source):
    return AGENT_NAMES.get(source, "Antigravity")


class AgentLogos:
    """The agent's icon from the icon theme when its app is installed,
    otherwise vibe-rpc's own art for it (AgentLogo in Views.swift)."""

    THEME_NAMES = {
        "claude": ("claude", "claude-desktop", "com.anthropic.claude"),
        "antigravity": ("antigravity", "google-antigravity", "com.google.antigravity"),
        "codex": ("codex", "openai-codex", "com.openai.codex"),
        "opencode": ("opencode", "ai.opencode.desktop"),
        "copilot": (),
        "jcode": ("jcode",),
    }

    def __init__(self):
        self.cache = {}
        self.gif_dir = os.path.join(os.environ.get("VIBE_RPC_DATA_DIR") or os.path.expanduser("~/.vibe-rpc"), "gifs")

    def surface(self, source):
        if source not in self.THEME_NAMES:
            source = "antigravity"
        s = self.cache.get(source)
        if s is None:
            s = self._load(source)
            self.cache[source] = s
        return s

    def _load(self, source):
        theme = Gtk.IconTheme.get_default()
        for name in self.THEME_NAMES[source]:
            try:
                if theme.has_icon(name):
                    pb = theme.load_icon(name, 64, Gtk.IconLookupFlags.FORCE_SIZE)
                    if pb is not None:
                        return Gdk.cairo_surface_create_from_pixbuf(pb, 1, None)
            except GLib.Error:
                pass
        if source in ("claude", "antigravity"):
            gif = os.path.join(self.gif_dir, ("claude" if source == "claude" else "agy") + "-idle.gif")
            try:
                pb = GdkPixbuf.Pixbuf.new_from_file_at_scale(gif, 64, 64, True)
                return Gdk.cairo_surface_create_from_pixbuf(pb, 1, None)
            except GLib.Error:
                pass
        return self._tile(source)

    @staticmethod
    def _tile(source):
        bg = {"codex": (0.16, 0.13, 0.24), "copilot": (0.13, 0.16, 0.21), "jcode": (0.21, 0.13, 0.10)}.get(source, (0.16, 0.16, 0.16))
        surf = cairo.ImageSurface(cairo.FORMAT_ARGB32, 64, 64)
        cr = cairo.Context(surf)
        fill_rounded(cr, Rect(0, 0, 64, 64), 14, bg + (1,))
        cr.set_source_rgb(1, 1, 1)
        if source == "jcode":
            cr.set_source_rgb(0.98, 0.75, 0.14)
            cr.move_to(36, 12)
            cr.line_to(19, 34)
            cr.line_to(31, 34)
            cr.line_to(27, 52)
            cr.line_to(45, 30)
            cr.line_to(33, 30)
            cr.close_path()
            cr.fill()
        elif source == "copilot":  # original art: an airplane, not GitHub's mark
            cr.save()
            cr.translate(32, 32)
            cr.rotate(math.radians(45))
            cr.move_to(0, -19)
            cr.curve_to(3, -19, 3.5, -14, 3.5, -10)
            cr.line_to(3.5, -4)
            cr.line_to(18, 5)
            cr.line_to(18, 9)
            cr.line_to(3.5, 4)
            cr.line_to(3.5, 12)
            cr.line_to(8, 16)
            cr.line_to(8, 19)
            cr.line_to(0, 16.5)
            cr.line_to(-8, 19)
            cr.line_to(-8, 16)
            cr.line_to(-3.5, 12)
            cr.line_to(-3.5, 4)
            cr.line_to(-18, 9)
            cr.line_to(-18, 5)
            cr.line_to(-3.5, -4)
            cr.line_to(-3.5, -10)
            cr.curve_to(-3.5, -14, -3, -19, 0, -19)
            cr.close_path()
            cr.fill()
            cr.restore()
        elif source == "codex":
            draw_text(cr, 0, 0, "{ }", 28, Palette.white, "bold", mono=True, width=64, align="center", valign_h=64)
        elif source == "opencode":
            draw_text(cr, 0, 0, "</>", 24, Palette.white, "bold", mono=True, width=64, align="center", valign_h=64)
        else:
            icon(cr, "sparkles", 32, 32, 30, Palette.mute)
        return surf


def paint_surface_fit(cr, surf, r, alpha=1.0):
    sw, sh = surf.get_width(), surf.get_height()
    if sw <= 0 or sh <= 0:
        return
    k = min(r.w / sw, r.h / sh)
    cr.save()
    cr.translate(r.x + (r.w - sw * k) / 2, r.y + (r.h - sh * k) / 2)
    cr.scale(k, k)
    cr.set_source_surface(surf, 0, 0)
    cr.get_source().set_filter(cairo.FILTER_GOOD)
    cr.paint_with_alpha(alpha)
    cr.restore()


# ---------------------------------------------------------------------------
# Feed (Feed.swift)
# ---------------------------------------------------------------------------


def state_dir():
    base = os.environ.get("XDG_STATE_HOME") or os.path.expanduser("~/.local/state")
    return os.path.join(base, "vibe-rpc")


class Store:
    """Small persistent key/value store (UserDefaults on macOS)."""

    def __init__(self):
        self.path = os.path.join(state_dir(), "vibenotch.json")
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


def locate_binary(store, explicit):
    """--vibe-rpc <path> (passed by `vibe-rpc notch`), $VIBE_RPC_BIN, the
    last path that worked, then common install locations."""
    home = os.path.expanduser("~")
    user = os.environ.get("USER", "")
    cands = [explicit, os.environ.get("VIBE_RPC_BIN"), store.get("vibeRpcBinary"), shutil.which("vibe-rpc"),
             "/usr/bin/vibe-rpc", "/usr/local/bin/vibe-rpc", home + "/.local/bin/vibe-rpc",
             home + "/go/bin/vibe-rpc", home + "/.nix-profile/bin/vibe-rpc",
             "/etc/profiles/per-user/%s/bin/vibe-rpc" % user, "/run/current-system/sw/bin/vibe-rpc",
             "/home/linuxbrew/.linuxbrew/bin/vibe-rpc"]
    for c in cands:
        if c and os.path.isfile(c) and os.access(c, os.X_OK):
            if store.get("vibeRpcBinary") != c:
                store.set("vibeRpcBinary", c)
            return c
    return None


class FeedClient:
    """Runs `vibe-rpc notch-feed` and hands each JSON line to on_feed.
    Restarts the feed if it exits (e.g. after `vibe-rpc upgrade`)."""

    def __init__(self, binary, on_feed):
        self.binary = binary
        self.on_feed = on_feed
        self.feed = None
        self.problem = None if binary else "vibe-rpc not found. Install it, then relaunch with `vibe-rpc notch`."
        self.proc = None
        self.buf = b""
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
        self.buf += chunk
        while b"\n" in self.buf:
            line, self.buf = self.buf.split(b"\n", 1)
            if not line.strip():
                continue
            try:
                decoded = json.loads(line)
            except ValueError:
                continue
            if isinstance(decoded, dict):
                self.problem = None
                if decoded != self.feed:
                    self.feed = decoded
                    self.on_feed(decoded)
        return True

    def _exited(self):
        p, self.proc, self.buf, self.watch = self.proc, None, b"", None
        if p is not None:
            try:
                p.stdout.close()
                p.wait(timeout=1)
            except Exception:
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
            p = subprocess.Popen([self.binary] + list(args), stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
                                 stdin=subprocess.DEVNULL, env=child_env(), start_new_session=True)
            GLib.child_watch_add(GLib.PRIORITY_DEFAULT, p.pid, lambda *a: None)  # reap it
        except OSError:
            pass


def fget(d, *keys, default=None):
    for k in keys:
        if not isinstance(d, dict):
            return default
        d = d.get(k)
        if d is None:
            return default
    return d


# ---------------------------------------------------------------------------
# Desktop: which window is in front, and focusing an agent's window
# ---------------------------------------------------------------------------


def _run(cmd, timeout=0.6):
    try:
        out = subprocess.run(cmd, capture_output=True, timeout=timeout, env=child_env())
        if out.returncode == 0:
            return out.stdout.decode("utf-8", "replace")
    except (OSError, subprocess.SubprocessError):
        pass
    return None


class Desktop:
    """Best-effort window queries for Hyprland, Sway, niri, KDE (kdotool)
    and X11 (xdotool or wmctrl). Elsewhere (GNOME on Wayland) VibeNotch can't
    tell which window is in front, so alerts always show and clicking one
    dismisses it."""

    def __init__(self, x11_session):
        env = os.environ
        desktop = (env.get("XDG_CURRENT_DESKTOP") or "").lower()
        self.kind = None
        if env.get("HYPRLAND_INSTANCE_SIGNATURE") and shutil.which("hyprctl"):
            self.kind = "hyprland"
        elif env.get("SWAYSOCK") and shutil.which("swaymsg"):
            self.kind = "sway"
        elif env.get("NIRI_SOCKET") and shutil.which("niri"):
            self.kind = "niri"
        elif "kde" in desktop and env.get("WAYLAND_DISPLAY") and shutil.which("kdotool"):
            self.kind = "kdotool"
        elif not env.get("WAYLAND_DISPLAY") and env.get("DISPLAY"):
            if shutil.which("xdotool"):
                self.kind = "xdotool"
            elif shutil.which("wmctrl") and shutil.which("xprop"):
                self.kind = "wmctrl"
        self._front = (0.0, None)

    def front_pid(self):
        """The pid owning the focused window, or None (cached for 0.5s)."""
        at, pid = self._front
        now = time.monotonic()
        if now - at < 0.5:
            return pid
        pid = self._query_front()
        self._front = (now, pid)
        return pid

    def _query_front(self):
        k = self.kind
        try:
            if k == "hyprland":
                out = _run(["hyprctl", "-j", "activewindow"])
                return int(json.loads(out).get("pid") or 0) or None if out else None
            if k == "sway":
                out = _run(["swaymsg", "-t", "get_tree", "-r"])
                return _sway_focused_pid(json.loads(out)) if out else None
            if k == "niri":
                out = _run(["niri", "msg", "--json", "focused-window"])
                return int((json.loads(out) or {}).get("pid") or 0) or None if out else None
            if k in ("xdotool", "kdotool"):
                out = _run([k, "getactivewindow", "getwindowpid"])
                return int(out.strip().splitlines()[-1]) if out and out.strip() else None
            if k == "wmctrl":
                out = _run(["xprop", "-root", "_NET_ACTIVE_WINDOW"])
                if not out or "#" not in out:
                    return None
                wid = out.split("#")[-1].strip().split(",")[0]
                out = _run(["xprop", "-id", wid, "_NET_WM_PID"])
                return int(out.split("=")[-1]) if out and "=" in out else None
        except (ValueError, TypeError, AttributeError, IndexError):
            return None
        return None

    def focus(self, pid):
        """Brings pid's window forward; False when that isn't possible."""
        k = self.kind
        self._front = (0.0, None)
        if not pid or not k:
            return False
        if k == "hyprland":
            return _run(["hyprctl", "dispatch", "focuswindow", "pid:%d" % pid]) is not None
        if k == "sway":
            return _run(["swaymsg", "[pid=%d] focus" % pid]) is not None
        if k == "niri":
            out = _run(["niri", "msg", "--json", "windows"])
            try:
                for w in json.loads(out or "[]"):
                    if w.get("pid") == pid:
                        return _run(["niri", "msg", "action", "focus-window", "--id", str(w["id"])]) is not None
            except (ValueError, TypeError, KeyError):
                pass
            return False
        if k in ("xdotool", "kdotool"):
            out = _run([k, "search", "--pid", str(pid)])
            wins = (out or "").split()
            if wins:
                return _run([k, "windowactivate", wins[-1]]) is not None
            return False
        if k == "wmctrl":
            out = _run(["wmctrl", "-lp"])
            for line in (out or "").splitlines():
                parts = line.split()
                if len(parts) > 2 and parts[2] == str(pid):
                    return _run(["wmctrl", "-ia", parts[0]]) is not None
        return False


def _sway_focused_pid(node):
    if node.get("focused") and node.get("pid"):
        return int(node["pid"])
    for child in (node.get("nodes") or []) + (node.get("floating_nodes") or []):
        pid = _sway_focused_pid(child)
        if pid:
            return pid
    return None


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


# ---------------------------------------------------------------------------
# Sleep and screen lock (logind), so overnight limit resets wait for you
# ---------------------------------------------------------------------------


class Presence:
    def __init__(self, on_change):
        self.on_change = on_change
        self.asleep = False
        self.screensaver = False
        self.locked = False
        self.session_path = None
        self.system = None
        try:
            self.system = Gio.bus_get_sync(Gio.BusType.SYSTEM, None)
        except GLib.Error:
            pass
        if self.system is not None:
            self.system.signal_subscribe("org.freedesktop.login1", "org.freedesktop.login1.Manager",
                                         "PrepareForSleep", "/org/freedesktop/login1", None,
                                         Gio.DBusSignalFlags.NONE, self._sleep, None)
            self.session_path = self._find_session()
            if self.session_path:
                for sig in ("Lock", "Unlock"):
                    self.system.signal_subscribe("org.freedesktop.login1", "org.freedesktop.login1.Session",
                                                 sig, self.session_path, None, Gio.DBusSignalFlags.NONE,
                                                 self._lock, None)
                self.system.signal_subscribe("org.freedesktop.login1", "org.freedesktop.DBus.Properties",
                                             "PropertiesChanged", self.session_path, None,
                                             Gio.DBusSignalFlags.NONE, self._props, None)
                self.locked = self._locked_hint()
        try:
            session = Gio.bus_get_sync(Gio.BusType.SESSION, None)
            for iface in ("org.freedesktop.ScreenSaver", "org.gnome.ScreenSaver"):
                session.signal_subscribe(None, iface, "ActiveChanged", None, None, Gio.DBusSignalFlags.NONE,
                                         self._screensaver, None)
        except GLib.Error:
            pass

    @property
    def away(self):
        return self.asleep or self.screensaver or self.locked

    def _call(self, path, iface, method, params, reply):
        return self.system.call_sync("org.freedesktop.login1", path, iface, method, params,
                                     GLib.VariantType.new(reply), Gio.DBusCallFlags.NONE, 1000, None)

    def _find_session(self):
        sid = os.environ.get("XDG_SESSION_ID")
        try:
            if sid:
                return self._call("/org/freedesktop/login1", "org.freedesktop.login1.Manager", "GetSession",
                                  GLib.Variant("(s)", (sid,)), "(o)").unpack()[0]
        except GLib.Error:
            pass
        try:  # started by the daemon's systemd user unit: use the user's display session
            v = self._call("/org/freedesktop/login1/user/self", "org.freedesktop.DBus.Properties", "Get",
                           GLib.Variant("(ss)", ("org.freedesktop.login1.User", "Display")), "(v)")
            path = v.unpack()[0][1]
            return path if path and path != "/" else None
        except (GLib.Error, IndexError, TypeError):
            return None

    def _locked_hint(self):
        try:
            v = self._call(self.session_path, "org.freedesktop.DBus.Properties", "Get",
                           GLib.Variant("(ss)", ("org.freedesktop.login1.Session", "LockedHint")), "(v)")
            return bool(v.unpack()[0])
        except GLib.Error:
            return False

    def _sleep(self, conn, sender, path, iface, signal_name, params, data):
        self.asleep = bool(params.unpack()[0])
        self.on_change(not self.asleep)

    def _lock(self, conn, sender, path, iface, signal_name, params, data):
        self.locked = signal_name == "Lock"
        self.on_change(not self.locked)

    def _props(self, conn, sender, path, iface, signal_name, params, data):
        changed = params.unpack()[1]
        if "LockedHint" in changed:
            self.locked = bool(changed["LockedHint"])
            self.on_change(not self.locked)

    def _screensaver(self, conn, sender, path, iface, signal_name, params, data):
        self.screensaver = bool(params.unpack()[0])
        self.on_change(not self.screensaver)


# ---------------------------------------------------------------------------
# Springs: SwiftUI's .spring(response: 0.38, dampingFraction: 0.82)
# ---------------------------------------------------------------------------


class Spring:
    RESPONSE = 0.38
    DAMPING = 0.82

    def __init__(self, value):
        self.value = float(value)
        self.target = float(value)
        self.velocity = 0.0

    def set(self, target, animate=True):
        self.target = float(target)
        if not animate:
            self.value, self.velocity = self.target, 0.0

    def step(self, dt):
        """Advances dt seconds; returns True while still moving."""
        if self.value == self.target and self.velocity == 0:
            return False
        omega = 2 * math.pi / self.RESPONSE
        k, c = omega * omega, 2 * self.DAMPING * omega
        steps = max(1, int(dt / (1 / 240.0)))
        h = dt / steps
        for _ in range(steps):
            a = -k * (self.value - self.target) - c * self.velocity
            self.velocity += a * h
            self.value += self.velocity * h
        scale = max(1.0, abs(self.target))
        if abs(self.value - self.target) < 0.002 * scale and abs(self.velocity) < 0.05 * scale:
            self.value, self.velocity = self.target, 0.0
            return False
        return True


# ---------------------------------------------------------------------------
# Banners (LimitAlert in NotchController.swift)
# ---------------------------------------------------------------------------


class Banner:
    def __init__(self, id, source, title, subtitle, threshold=0, pct=0, preview=False, kind="limit",
                 badge="", lifetime=10.0):
        self.id, self.source, self.title, self.subtitle = id, source, title, subtitle
        self.threshold, self.pct, self.preview = threshold, pct, preview
        self.kind, self.badge, self.lifetime = kind, badge, lifetime
        self.born = time.monotonic()


def turn_length(ms):
    s = int(ms // 1000)
    if s <= 0:
        return "done"
    if s < 60:
        return "%ds" % s
    if s < 3600:
        return "%dm %ds" % (s // 60, s % 60)
    return "%dh %dm" % (s // 3600, (s % 3600) // 60)


def limit_window_key(source, pool, window):
    if source == "claude":
        return "claude-%s" % window
    return "agy-%s-%s" % (pool or "gemini", window)


def _is_today(t):
    return time.localtime(t)[:3] == time.localtime()[:3]


def limit_subtitle(pool, is_week, resets_at):
    if pool:
        name = "3P" if pool == "3p" else "Gemini"
        prefix = "%s weekly" % name if is_week else "%s pool" % name
    else:
        prefix = "Weekly" if is_week else "5-hour window"
    if resets_at <= 0:
        return prefix
    t = resets_at / 1000.0
    if is_week:
        return "%s · resets %s" % (prefix, time.strftime("%H:%M" if _is_today(t) else "%a", time.localtime(t)))
    s = max(0, int(t - time.time()))
    h, m = s // 3600, (s % 3600) // 60
    return "%s · resets in %s" % (prefix, "%dh %dm" % (h, m) if h > 0 else "%dm" % m)


def limit_reset_subtitle(source, pool, window, reset_at_ms):
    is_week = window == "7d"
    if source != "claude" and pool:
        name = "3P" if pool == "3p" else "Gemini"
        prefix = "%s weekly" % name if is_week else "%s pool" % name
    else:
        prefix = "Weekly window" if is_week else "5-hour window"
    if reset_at_ms <= 0 or time.time() - reset_at_ms / 1000.0 < 120:
        return "%s · ready to use" % prefix
    t = reset_at_ms / 1000.0
    return "%s · reset %s" % (prefix, time.strftime("%H:%M" if _is_today(t) else "%a %H:%M", time.localtime(t)))


def limit_reset_banner(id, source, pool, window, reset_at_ms, preview):
    agent = "Claude" if source == "claude" else "Antigravity"
    win = "weekly" if window == "7d" else "5h"
    return Banner(id, source, "%s %s limit reset" % (agent, win),
                  limit_reset_subtitle(source, pool, window, reset_at_ms),
                  preview=preview, kind="limitReset", badge="0%", lifetime=10)


def finished_banner(id, source, project, turn_ms, preview):
    sub = "%s · ready for your next prompt" % project if project else "Ready for your next prompt"
    return Banner(id, source, "%s finished" % agent_name(source), sub, preview=preview, kind="finished",
                  badge=turn_length(turn_ms), lifetime=6)


def elapsed_label(start_ms, fallback):
    if not start_ms or start_ms <= 0:
        return fallback
    s = max(0, int(time.time()) - int(start_ms // 1000))
    h, m, sec = s // 3600, (s % 3600) // 60, s % 60
    return "%d:%02d:%02d" % (h, m, sec) if h > 0 else "%d:%02d" % (m, sec)


def since_label(ms):
    s = max(0, int(time.time()) - int(ms // 1000))
    if s < 60:
        return "%ds ago" % s
    if s < 3600:
        return "%dm ago" % (s // 60)
    return "%dh ago" % (s // 3600)


# ---------------------------------------------------------------------------
# The window
# ---------------------------------------------------------------------------


class HitRegion:
    __slots__ = ("rect", "action", "tip", "key")

    def __init__(self, rect, action, tip=None, key=None):
        self.rect, self.action, self.tip, self.key = rect, action, tip, key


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


class Controller:
    """Owns the window and turns pointer position into hidden / live /
    expanded (NotchController.swift)."""

    MAX_BANNERS = 3

    def __init__(self, args):
        self.args = args
        self.store = Store()
        self.preview = args.get("preview")
        self.pinned = {"live": (LIVE, 0), "expanded": (EXPANDED, 0), "alert": (ALERT, 1), "alert2": (ALERT, 2),
                       "limit": (LIMIT, 1), "limit90": (LIMIT, 1), "limit95": (LIMIT, 1), "limit100": (LIMIT, 1),
                       "finished": (LIMIT, 1), "reset": (LIMIT, 1), "limitReset": (LIMIT, 1)}.get(self.preview)
        self.kind, self.count = HIDDEN, 0
        self.alerts = []  # attention prompts worth showing
        self.banners = []  # transient limit / reset / finished banners
        self.dismissed = set()
        self.notified_tiers = dict(self.store.get("notifiedLimitTiers", {}) or {})
        self.notified_resets = {k: int(v) for k, v in (self.store.get("notifiedLimitResets", {}) or {}).items()
                                if isinstance(v, (int, float))}
        self.banner_timers = {}
        self.seen_finished = set()
        self.collapse_timer = None
        self.wake_timer = None

        self.edge = args.get("edge") or "top"
        self.offset = args.get("offset") if args.get("offset") is not None else 0.5
        self.feed_position = None  # last (edge, offset) the feed reported
        self.drag = None  # {"x", "y", "active", ...} while the left button is down
        self.hover_key = None
        self.hits = []
        self.pressed_hit = None

        self.size_along, self.size_across = Spring(NOTCH_LEN), Spring(NOTCH_THICK)
        self.center = Spring(0)
        self.top_r, self.bot_r, self.shadow = Spring(6), Spring(11), Spring(0)
        self.fade = Spring(1)
        self.prev_content = None  # (kind, rect) fading out
        self.last_tick = None
        self.tick_id = None
        self.anim_timer = None
        self.last_area = None
        self.strip = (0.0, 0.0)  # window (w, h)

        self.feed = FeedClient(locate_binary(self.store, args.get("vibe_rpc")), self.on_feed)
        self.loader = ArtLoader(self.redraw)
        self.logos = AgentLogos()

        display = Gdk.Display.get_default()
        self.x11 = GObject.type_name(display.__gtype__) == "GdkX11Display"
        use_layer = not self.x11 and layer_supported()
        self.desktop = Desktop(self.x11)
        self.win = Notch(self, use_layer)
        self.presence = Presence(self.on_presence)

        if self.preview:
            self._seed_preview()

    # -- lifecycle ---------------------------------------------------------

    def start(self):
        self.win.place(self.edge)
        self.win.show_all()
        self.win.get_screen().connect("monitors-changed", lambda *a: self.relayout())
        self.relayout()
        self.refresh_resting()
        self.feed.start()
        GLib.timeout_add(1000, self._second)

    def _second(self):
        # Clocks, "12s ago" labels and limit subtitles tick once a second.
        if self.kind != HIDDEN:
            self.redraw()
        return True

    def quit(self):
        self.feed.stop()
        Gtk.main_quit()

    def _seed_preview(self):
        now = int(time.time() * 1000)
        p = self.preview
        if p in ("alert", "alert2"):
            self.alerts = [{"id": "preview-1", "source": "codex", "project": "vibe-rpc", "kind": "permission",
                            "text": "Allow running `go test ./...`?", "since": now - 12000, "hostAppPid": 1}]
            if p == "alert2":
                self.alerts.append({"id": "preview-2", "source": "claude", "project": "vibe-rpc",
                                    "kind": "permission", "text": "Allow editing internal/notch/linux.go?",
                                    "since": now - 48000, "hostAppPid": 1})
        elif p == "finished":
            self.banners = [finished_banner("preview-finished", "claude", "vibe-rpc", 134000, True)]
        elif p in ("reset", "limitReset"):
            self.banners = [limit_reset_banner("preview-reset", "claude", None, "5h", 0, True)]
        elif p in ("limit", "limit90", "limit95", "limit100"):
            t = {"limit90": 90, "limit100": 100}.get(p, 95)
            title = "Antigravity 5h limit reached" if t >= 100 else "Antigravity 5h limit at %d%%" % t
            self.banners = [Banner("preview-%d" % t, "antigravity", title, "Gemini pool · resets in 2h 14m",
                                   threshold=t, pct=t, preview=True)]

    # -- position ------------------------------------------------------------

    def strip_len(self):
        w, h = self.strip
        return h if vertical(self.edge) else w

    def notch_center(self):
        return self.offset * self.strip_len()

    def target_rect(self, kind=None, count=None):
        kind = self.kind if kind is None else kind
        count = self.count if count is None else count
        along, across = mode_size(kind, count, self.edge)
        w, h = self.strip
        return shape_rect(self.edge, self.notch_center(), along, across, self.strip_len(),
                          w if vertical(self.edge) else h)

    def relayout(self):
        self.win.place(self.edge)
        self.on_resized()

    def on_resized(self):
        w, h = self.win.get_allocated_width(), self.win.get_allocated_height()
        if (w, h) == self.strip or w <= 1 or h <= 1:
            return
        self.strip = (float(w), float(h))
        self.apply_target(animate=False)
        self.redraw(full=True)

    def move_to(self, edge, offset, persist=True, animate=True):
        offset = min(1.0, max(0.0, float(offset)))
        changed_edge = edge != self.edge
        self.edge, self.offset = edge, offset
        if changed_edge:
            self.strip = (0.0, 0.0)
            self.prev_content = None
            self.relayout()
        else:
            self.apply_target(animate=animate)
        if persist:
            self.feed.run(["notch", "move", edge, "%.4f" % offset])

    # -- feed ---------------------------------------------------------------------

    def on_feed(self, f):
        if not f.get("enabled", True) and self.pinned is None:
            self.quit()  # turned off in Settings or with `vibe-rpc notch off`
            return
        pos = (f.get("edge") or "top", float(f.get("offset", 0.5)))
        if pos[0] not in EDGES:
            pos = ("top", pos[1])
        if pos != self.feed_position:
            first = self.feed_position is None
            self.feed_position = pos
            explicit = self.args.get("edge") is not None or self.args.get("offset") is not None
            if not self.drag and not (first and explicit) and (pos[0] != self.edge or abs(pos[1] - self.offset) > 1e-4):
                self.move_to(pos[0], pos[1], persist=False)
        self.refresh_resting()
        self.redraw()

    def on_presence(self, back):
        if self.wake_timer:
            GLib.source_remove(self.wake_timer)
            self.wake_timer = None
        if back:
            def wake():
                self.wake_timer = None
                self.refresh_resting()
                return False
            self.wake_timer = GLib.timeout_add(1500, wake)

    # -- modes ----------------------------------------------------------------------

    def resting_mode(self):
        if self.alerts:
            return ALERT, len(self.alerts)
        if self.banners:
            return LIMIT, len(self.banners)
        f = self.feed.feed
        if f and f.get("active") and not f.get("paused"):
            return LIVE, 0
        return HIDDEN, 0

    def refresh_resting(self):
        if self.pinned is None:
            self.update_alerts()
            self.check_usage_limits()
            self.check_limit_resets()
            self.check_finished()
            if self.kind != EXPANDED and not (self.drag and self.drag.get("active")):
                self.set_mode(*self.resting_mode())
        else:
            self.set_mode(*self.pinned)

    def set_mode(self, kind, count=0):
        if (kind, count) == (self.kind, self.count):
            return
        if kind != self.kind and self.strip[0] > 0:
            self.prev_content = (self.kind, self.target_rect(), self.count)
            self.fade.set(0, animate=False)
            self.fade.set(1)
        self.kind, self.count = kind, count
        self.apply_target()

    def apply_target(self, animate=True):
        if self.strip[0] <= 0:
            return
        animate = animate and self.win.composited
        along, across = mode_size(self.kind, self.count, self.edge)
        r = self.target_rect()
        er = to_edge_frame(self.edge, r, *self.strip)
        expanded = self.kind == EXPANDED
        is_alert = self.kind in (ALERT, LIMIT)
        self.size_along.set(along, animate)
        self.size_across.set(across, animate)
        dragging = bool(self.drag and self.drag.get("active"))
        self.center.set(er.x + er.w / 2, animate and not dragging)
        self.top_r.set(14 if expanded else (10 if is_alert else 6), animate)
        self.bot_r.set(30 if expanded else (22 if is_alert else 11), animate)
        self.shadow.set(0.55 if expanded else (0.4 if is_alert else 0), animate)
        if not animate:
            self.fade.set(1, animate=False)
            self.prev_content = None
        self.update_input_region()
        self.start_ticking()
        self.redraw()

    def update_input_region(self):
        if self.strip[0] <= 0:
            return
        r = self.target_rect()
        if self.drag and self.drag.get("active"):
            region_rect = Rect(0, 0, *self.strip)
        elif self.kind == EXPANDED:
            region_rect = self.expanded_rect()
        elif self.kind in (ALERT, LIMIT):
            region_rect = r
        else:
            region_rect = self.trigger_rect()
        x0, y0 = max(0, int(math.floor(region_rect.x))), max(0, int(math.floor(region_rect.y)))
        x1 = min(int(self.strip[0]), int(math.ceil(region_rect.maxx)))
        y1 = min(int(self.strip[1]), int(math.ceil(region_rect.maxy)))
        region = cairo.Region(cairo.RectangleInt(x0, y0, max(1, x1 - x0), max(1, y1 - y0)))
        self.win.input_shape_combine_region(region)
        if not self.win.composited:
            self.update_window_shape()

    def update_window_shape(self):
        """Without a compositor transparency doesn't work, so cut the window
        to the silhouette instead."""
        w, h = int(self.strip[0]), int(self.strip[1])
        if w <= 0 or h <= 0:
            return
        mask = cairo.ImageSurface(cairo.FORMAT_A1, w, h)
        cr = cairo.Context(mask)
        cr.set_matrix(edge_matrix(self.edge, w, h))
        er = to_edge_frame(self.edge, self.target_rect(), w, h)
        expanded, is_alert = self.kind == EXPANDED, self.kind in (ALERT, LIMIT)
        notch_path(cr, er, 14 if expanded else (10 if is_alert else 6), 30 if expanded else (22 if is_alert else 11))
        cr.fill()
        region = Gdk.cairo_region_create_from_surface(mask)
        self.win.shape_combine_region(region)

    # -- rects in window coordinates (NotchController.swift) ----------------------

    def notch_only_rect(self):
        return self.target_rect(HIDDEN, 0)

    def banner_rect(self):
        r = self.target_rect()
        e = self.edge
        t = NOTCH_THICK
        if e == "top":
            return Rect(r.x, r.y + t, r.w, r.h - t)
        if e == "bottom":
            return Rect(r.x, r.y, r.w, r.h - t)
        if e == "left":
            return Rect(r.x + t, r.y, r.w - t, r.h)
        return Rect(r.x, r.y, r.w - t, r.h)

    def trigger_rect(self):
        if self.kind == ALERT:
            return self.notch_only_rect()
        kind = LIVE if self.kind == LIVE else HIDDEN
        return grow_inward(self.edge, self.target_rect(kind, 0), 6, 8)

    def expanded_rect(self):
        return grow_inward(self.edge, self.target_rect(EXPANDED, 0), 10, 14)

    # -- pointer --------------------------------------------------------------------

    def on_motion(self, win, ev):
        x, y = ev.x, ev.y
        if self.drag is not None:
            self.drag_motion(ev)
            return True
        self.update_hover(x, y)
        self.pointer_at(x, y)
        return False

    def pointer_at(self, x, y):
        if self.pinned is not None:
            return
        if self.kind == EXPANDED:
            if self.expanded_rect().contains(x, y):
                self.cancel_collapse()
            else:
                self.schedule_collapse()
        elif self.kind == LIMIT:
            # Hovering the banner dismisses it; hovering the notch also opens the panel.
            if self.banner_rect().contains(x, y):
                self.dismiss_all_banners()
            elif self.notch_only_rect().contains(x, y):
                self.dismiss_all_banners()
                self.set_mode(EXPANDED)
        elif self.trigger_rect().contains(x, y):
            self.set_mode(EXPANDED)

    def on_enter(self, win, ev):
        if self.drag is None:
            self.update_hover(ev.x, ev.y)
            self.pointer_at(ev.x, ev.y)
        return False

    def on_leave(self, win, ev):
        if self.drag is not None:
            return False
        if ev.detail == Gdk.NotifyType.INFERIOR:
            return False
        self.set_hover(None)
        if self.kind == EXPANDED and self.pinned is None:
            self.schedule_collapse()
        return False

    def cancel_collapse(self):
        if self.collapse_timer:
            GLib.source_remove(self.collapse_timer)
            self.collapse_timer = None

    def schedule_collapse(self):
        if self.collapse_timer:
            return

        def collapse():
            self.collapse_timer = None
            if self.kind == EXPANDED:
                self.set_mode(*self.resting_mode())
                self.set_hover(None)
            return False

        self.collapse_timer = GLib.timeout_add(220, collapse)

    def hit_at(self, x, y):
        for h in reversed(self.hits):
            if h.rect.contains(x, y):
                return h
        return None

    def update_hover(self, x, y):
        h = self.hit_at(x, y)
        self.set_hover(h.key if h else None)

    def set_hover(self, key):
        if key != self.hover_key:
            self.hover_key = key
            self.redraw()

    def on_press(self, win, ev):
        if ev.type != Gdk.EventType.BUTTON_PRESS:
            return True
        if ev.button == 3:
            self.context_menu(ev)
            return True
        if ev.button != 1:
            return False
        h = self.hit_at(ev.x, ev.y)
        self.pressed_hit = h
        if h is None and self.pinned is None:
            # Pressing on the silhouette itself can start a drag.
            self.drag = {"x": ev.x, "y": ev.y, "active": False, "switched": 0.0}
        return True

    def on_release(self, win, ev):
        if ev.button != 1:
            return False
        drag, self.drag = self.drag, None
        if drag is not None and drag["active"]:
            self.finish_drag(ev)
            return True
        h = self.pressed_hit
        self.pressed_hit = None
        if h is not None and h.rect.contains(ev.x, ev.y) and h.action:
            h.action()
        return True

    # -- dragging ------------------------------------------------------------------

    def screen_point(self, x, y):
        """Window coords -> monitor coords (the strip's origin is known)."""
        w, h = self.strip
        mon = self.win.monitor()
        geo = mon.get_geometry() if mon is not None else None
        mw = geo.width if geo else w
        mh = geo.height if geo else h
        if self.edge == "bottom":
            return x, mh - h + y, mw, mh
        if self.edge == "right":
            return mw - w + x, y, mw, mh
        return x, y, mw, mh

    def drag_motion(self, ev):
        d = self.drag
        if not d["active"]:
            if math.hypot(ev.x - d["x"], ev.y - d["y"]) < 5:
                return
            d["active"] = True
            self.cancel_collapse()
            self.set_mode(*self.resting_mode())
            self.update_input_region()
            self.win.get_window().set_cursor(Gdk.Cursor.new_from_name(self.win.get_display(), "grabbing"))
        px, py, mw, mh = self.screen_point(ev.x, ev.y)
        dist = {"top": py, "bottom": mh - py, "left": px, "right": mw - px}
        nearest = min(dist, key=dist.get)
        now = time.monotonic()
        if nearest != self.edge and dist[nearest] + 24 < dist[self.edge] and now - d["switched"] > 0.25:
            d["switched"] = now
            along = py / mh if vertical(nearest) else px / mw
            self.move_to(nearest, along, persist=False)
            self.update_input_region()
            return
        along = (py if vertical(self.edge) else px) / float(mh if vertical(self.edge) else mw)
        self.offset = min(1.0, max(0.0, along))
        self.apply_target()

    def finish_drag(self, ev):
        gw = self.win.get_window()
        if gw is not None:
            gw.set_cursor(None)
        self.offset = min(1.0, max(0.0, self.offset))
        self.feed.run(["notch", "move", self.edge, "%.4f" % self.offset])
        self.apply_target()
        self.refresh_resting()

    # -- context menu --------------------------------------------------------------

    def context_menu(self, ev):
        menu = Gtk.Menu()

        def item(label, cb, checked=None):
            if checked is None:
                mi = Gtk.MenuItem.new_with_label(label)
            else:
                mi = Gtk.CheckMenuItem.new_with_label(label)
                mi.set_draw_as_radio(True)
                mi.set_active(checked)
            mi.connect("activate", lambda *a: cb())
            menu.append(mi)

        item("Settings…", lambda: self.feed.run(["settings"]))
        menu.append(Gtk.SeparatorMenuItem())
        for e in EDGES:
            item("%s edge" % e.capitalize(), lambda e=e: self.move_to(e, self.offset if e == self.edge else 0.5),
                 checked=e == self.edge)
        item("Centre on edge", lambda: self.move_to(self.edge, 0.5))
        menu.append(Gtk.SeparatorMenuItem())
        item("Turn Off VibeNotch", self.turn_off)
        menu.show_all()
        menu.attach_to_widget(self.win, None)
        menu.popup_at_pointer(ev)
        self._menu = menu  # keep a reference while it's open

    # -- alerts (NotchController.swift) ---------------------------------------------

    def is_front_app(self, pid, app):
        front = self.desktop.front_pid() if self.desktop.kind else None
        if not front:
            return False
        if pid and pid > 0 and front == pid:
            return True
        return bool(app) and exe_of(front) == app

    def update_alerts(self):
        f = self.feed.feed or {}
        incoming = [a for a in (f.get("attention") or []) if isinstance(a, dict) and a.get("id")]
        ids = {a["id"] for a in incoming}
        self.dismissed &= ids  # forget answered prompts
        visible = [a for a in incoming if a["id"] not in self.dismissed
                   and not self.is_front_app(a.get("hostAppPid"), a.get("hostApp"))]
        if [a["id"] for a in visible] != [a["id"] for a in self.alerts] or visible != self.alerts:
            self.alerts = visible

    def check_usage_limits(self):
        u = fget(self.feed.feed, "usage")
        if not u:
            return
        now_ms = int(time.time() * 1000)
        changed = False
        for key in list(self.notified_tiers):
            try:
                reset_ms = int(key.rsplit(":", 1)[-1])
            except ValueError:
                continue
            if 0 < reset_ms <= now_ms:
                del self.notified_tiers[key]
                changed = True
        cands = []
        if fget(u, "claude", "source") == "statusline":
            for win, wk in (("session", "5h"), ("week", "7d")):
                w = fget(u, "claude", win)
                if w:
                    cands.append(("claude-%s" % wk, "claude", None, wk == "7d", w))
        if fget(u, "antigravity", "source") == "statusline":
            pool = fget(u, "antigravity", "pool") or "gemini"
            for win, wk in (("session", "5h"), ("week", "7d")):
                w = fget(u, "antigravity", win)
                if w:
                    cands.append(("agy-%s-%s" % (pool, wk), "antigravity", pool, wk == "7d", w))
        added = []
        for key, source, pool, is_week, w in cands:
            pct = int(round(float(w.get("pct", 0)) * 100))
            resets_at = int(w.get("resetsAt", 0) or 0)
            cycle = "%s:%d" % (key, resets_at)
            if pct < 85 and resets_at == 0 and cycle in self.notified_tiers:
                del self.notified_tiers[cycle]
                changed = True
            threshold = 100 if pct >= 100 else 95 if pct >= 95 else 90 if pct >= 90 else 0
            if not threshold or threshold <= self.notified_tiers.get(cycle, 0):
                continue
            self.notified_tiers[cycle] = threshold
            changed = True
            if self.kind == EXPANDED:
                continue  # already looking at the Usage card
            agent = "Claude" if source == "claude" else "Antigravity"
            label = "weekly" if is_week else "5h"
            title = "%s %s limit reached" % (agent, label) if threshold >= 100 \
                else "%s %s limit at %d%%" % (agent, label, pct)
            added.append(Banner("%s:%d" % (cycle, threshold), source, title,
                                limit_subtitle(pool, is_week, resets_at), threshold=threshold, pct=pct))
        if changed:
            self.store.set("notifiedLimitTiers", self.notified_tiers)
        for b in added:
            prefix = b.id.rsplit(":", 1)[0] + ":"
            for old in [x for x in self.banners if x.id.startswith(prefix)]:
                self.cancel_banner_timer(old.id)
            self.banners = [x for x in self.banners if not x.id.startswith(prefix)]
            self.banners.insert(0, b)
        self.trim_banners()
        for b in added:
            self.schedule_banner_dismiss(b)

    def check_limit_resets(self):
        lst = fget(self.feed.feed, "limitResets") or []
        if self.presence.away or not lst:
            return
        changed = False
        added = []
        slots = max(0, self.MAX_BANNERS - len(self.banners))
        for r in lst:
            key = limit_window_key(r.get("source"), r.get("pool"), r.get("window"))
            reset_at = int(r.get("resetAt", 0) or 0)
            prev = self.notified_resets.get(key, 0)
            if reset_at <= prev or abs(reset_at - prev) <= 120000:
                continue
            if self.kind == EXPANDED:
                self.notified_resets[key] = reset_at
                changed = True
                continue
            replaces = any(b.kind == "limit" and b.id.startswith(key + ":") for b in self.banners)
            if not replaces and slots <= 0:
                continue  # waits for a free slot
            if not replaces:
                slots -= 1
            self.notified_resets[key] = reset_at
            changed = True
            added.append((key, limit_reset_banner("reset-%s" % r.get("id"), r.get("source"), r.get("pool"),
                                                  r.get("window"), reset_at, False)))
        if changed:
            self.store.set("notifiedLimitResets", self.notified_resets)
        for key, b in added:
            for old in [x for x in self.banners if x.kind == "limit" and x.id.startswith(key + ":")]:
                self.cancel_banner_timer(old.id)
            self.banners = [x for x in self.banners if not (x.kind == "limit" and x.id.startswith(key + ":"))]
            self.banners.insert(0, b)
        self.trim_banners()
        for _, b in added:
            self.schedule_banner_dismiss(b)

    def check_finished(self):
        lst = fget(self.feed.feed, "finished") or []
        if not lst:
            return
        now_ms = int(time.time() * 1000)
        added = []
        for f in lst:
            fid = f.get("id")
            if not fid or fid in self.seen_finished:
                continue
            self.seen_finished.add(fid)
            if now_ms - int(f.get("at", 0)) >= 20000 or self.kind == EXPANDED:
                continue
            if self.is_front_app(f.get("hostAppPid"), f.get("hostApp")):
                continue
            added.append(finished_banner("finished-%s" % fid, f.get("source"), f.get("project") or "",
                                         int(f.get("turnMs", 0) or 0), False))
        if len(self.seen_finished) > 200:
            self.seen_finished = {f.get("id") for f in lst}
        if not added:
            return
        self.banners = added + self.banners
        self.trim_banners()
        for b in added:
            self.schedule_banner_dismiss(b)

    def trim_banners(self):
        for dropped in self.banners[self.MAX_BANNERS:]:
            self.cancel_banner_timer(dropped.id)
        self.banners = self.banners[:self.MAX_BANNERS]

    def cancel_banner_timer(self, bid):
        t = self.banner_timers.pop(bid, None)
        if t:
            GLib.source_remove(t)

    def schedule_banner_dismiss(self, b):
        self.cancel_banner_timer(b.id)
        b.born = time.monotonic()

        def fire():
            self.banner_timers.pop(b.id, None)
            self.dismiss_banner(b.id)
            return False

        self.banner_timers[b.id] = GLib.timeout_add(int(b.lifetime * 1000), fire)

    def dismiss_banner(self, bid):
        self.cancel_banner_timer(bid)
        if not any(b.id == bid for b in self.banners):
            return
        self.banners = [b for b in self.banners if b.id != bid]
        self.check_limit_resets()
        if self.kind != EXPANDED and self.pinned is None:
            self.set_mode(*self.resting_mode())

    def dismiss_all_banners(self):
        for bid in list(self.banner_timers):
            self.cancel_banner_timer(bid)
        if not self.banners:
            return
        self.banners = []
        if self.kind != EXPANDED and self.pinned is None:
            self.set_mode(*self.resting_mode())

    def focus_alert(self, a):
        """Brings the agent's terminal/editor forward; the alert hides while
        it's in front and disappears once the prompt is answered."""
        pid = a.get("hostAppPid") or 0
        if pid > 0 and pid_alive(pid) and self.desktop.focus(pid):
            GLib.timeout_add(400, lambda: (self.refresh_resting(), False)[1])
            return
        self.dismiss_alert(a)  # nowhere to go: treat the click as "got it"

    def dismiss_alert(self, a):
        self.dismissed.add(a["id"])
        if self.preview:
            self.alerts = [x for x in self.alerts if x["id"] != a["id"]]
        self.refresh_resting()

    # -- actions ----------------------------------------------------------------------

    def pause_toggle(self):
        paused = bool(fget(self.feed.feed, "paused"))
        self.feed.run(["pause", "off"] if paused else ["pause", "30m"])

    def open_page(self, page):
        self.feed.run([page])  # serve | settings | wrapped

    def turn_off(self):
        """Persists notch.enabled = false (so the daemon won't relaunch it), then quits."""
        self.feed.run(["notch", "off"])
        GLib.timeout_add(500, lambda: (self.quit(), False)[1])

    # -- animation ------------------------------------------------------------------

    def needs_frames(self):
        if self.kind == LIVE or self.kind == LIMIT:
            return True  # pulse dot, GIF, banner countdown
        if self.kind == EXPANDED:
            return True  # GIF
        return False

    def start_ticking(self):
        if self.tick_id is None:
            self.last_tick = None
            self.tick_id = self.win.add_tick_callback(self.tick)

    def tick(self, widget, clock):
        t = clock.get_frame_time() / 1e6
        dt = 1 / 60.0 if self.last_tick is None else min(0.05, max(0.0, t - self.last_tick))
        self.last_tick = t
        moving = False
        for s in (self.size_along, self.size_across, self.center, self.top_r, self.bot_r, self.shadow, self.fade):
            moving = s.step(dt) or moving
        if self.fade.value >= 0.999 and not moving:
            self.prev_content = None
        self.redraw()
        if moving:
            return True
        self.tick_id = None
        self.ensure_anim_timer()
        return False

    def ensure_anim_timer(self):
        """Slow frames (20 fps) for the pulse dot, GIFs and countdown bars."""
        if self.needs_frames() and self.anim_timer is None:
            def frame():
                if not self.needs_frames():
                    self.anim_timer = None
                    return False
                if self.tick_id is None:
                    self.redraw()
                return True
            self.anim_timer = GLib.timeout_add(50, frame)

    def anim_rect(self):
        along, across = self.size_along.value, self.size_across.value
        er = Rect(self.center.value - along / 2, 0, along, across)
        return from_edge_frame(self.edge, er, *self.strip)

    def redraw(self, full=False):
        """Repaints around the silhouette only; the strip is mostly empty."""
        w, h = self.strip
        if full or w <= 0:
            self.last_area = None
            self.win.queue_draw()
        else:
            cur = self.anim_rect().union(self.target_rect()).grow(SHADOW_PAD)
            area = cur if self.last_area is None else cur.union(self.last_area)
            self.last_area = cur
            x0, y0 = max(0, int(area.x)), max(0, int(area.y))
            x1, y1 = min(int(w), int(math.ceil(area.maxx))), min(int(h), int(math.ceil(area.maxy)))
            if x1 > x0 and y1 > y0:
                self.win.queue_draw_area(x0, y0, x1 - x0, y1 - y0)
        self.ensure_anim_timer()

    # -- tooltips ---------------------------------------------------------------------

    def on_tooltip(self, win, x, y, keyboard, tooltip):
        h = self.hit_at(x, y)
        if h is None or not h.tip:
            return False
        tooltip.set_text(h.tip)
        r = Gdk.Rectangle()
        r.x, r.y, r.width, r.height = int(h.rect.x), int(h.rect.y), int(h.rect.w), int(h.rect.h)
        tooltip.set_tip_area(r)
        return True

    # -- drawing ------------------------------------------------------------------------

    def draw(self, win, cr):
        cr.set_operator(cairo.OPERATOR_SOURCE)
        cr.set_source_rgba(0, 0, 0, 0)
        cr.paint()
        cr.set_operator(cairo.OPERATOR_OVER)
        w, h = self.strip
        if w <= 0:
            return False
        along, across = self.size_along.value, self.size_across.value
        er = Rect(self.center.value - along / 2, 0, along, across)
        m = edge_matrix(self.edge, w, h)

        # Shadow (a stack of soft fills stands in for SwiftUI's blur).
        sh = self.shadow.value if self.win.composited else 0
        if sh > 0.01:
            cr.save()
            cr.set_matrix(m)
            for i in range(8, 0, -1):
                k = i / 8.0
                spread = 18 * k
                cr.save()
                cr.translate(0, 8 * k)
                notch_path(cr, Rect(er.x - spread, er.y, er.w + 2 * spread, er.h + spread),
                           self.top_r.value + spread, self.bot_r.value + spread)
                cr.set_source_rgba(0, 0, 0, sh * 0.09 * (1 - k * 0.6))
                cr.fill()
                cr.restore()
            cr.restore()

        cr.save()
        cr.set_matrix(m)
        notch_path(cr, er, self.top_r.value, self.bot_r.value)
        cr.restore()
        cr.set_source_rgba(0, 0, 0, 1)
        cr.fill_preserve()
        cr.clip()

        self.hits = []
        fade = max(0.0, min(1.0, self.fade.value))
        if self.prev_content is not None and fade < 1:
            kind, rect, count = self.prev_content
            self.draw_content(cr, kind, rect, count, 1 - fade, 1 - 0.04 * fade, interactive=False)
        self.draw_content(cr, self.kind, self.target_rect(), self.count, fade, 0.96 + 0.04 * fade, interactive=True)
        cr.reset_clip()
        return False

    def draw_content(self, cr, kind, r, count, alpha, scale, interactive):
        if kind == HIDDEN or alpha <= 0.01:
            return
        cr.save()
        ax, ay = {"top": (r.midx, r.y), "bottom": (r.midx, r.maxy), "left": (r.x, r.midy),
                  "right": (r.maxx, r.midy)}[self.edge]
        cr.translate(ax, ay)
        cr.scale(scale, scale)
        cr.translate(-ax, -ay)
        cr.push_group()
        ui = UI(self, cr, interactive)
        if kind == LIVE:
            ui.live(r)
        elif kind == EXPANDED:
            ui.expanded(r)
        elif kind == ALERT:
            ui.alert_stack(r)
        elif kind == LIMIT:
            ui.banner_stack(r)
        cr.pop_group_to_source()
        cr.paint_with_alpha(alpha)
        cr.restore()


# ---------------------------------------------------------------------------
# Views (Views.swift), drawn with cairo in window coordinates
# ---------------------------------------------------------------------------


class UI:
    def __init__(self, ctl, cr, interactive):
        self.ctl, self.cr, self.interactive = ctl, cr, interactive
        self.feed = ctl.feed.feed
        self.edge = ctl.edge

    def hit(self, rect, action, tip=None, key=None):
        if self.interactive:
            self.ctl.hits.append(HitRegion(rect, action, tip, key))

    def hovered(self, key):
        return self.interactive and key is not None and self.ctl.hover_key == key

    # -- status art, pulse dot ----------------------------------------------------

    def status_art(self, r, corner):
        cr = self.cr
        cr.save()
        rounded_rect(cr, r, corner)
        cr.clip()
        cr.set_source_rgba(1, 1, 1, 0.05)
        cr.paint()
        f = self.feed or {}
        art = None
        if f.get("gifPath"):
            art = self.ctl.loader.get(f["gifPath"], False)
        elif f.get("gifUrl"):
            art = self.ctl.loader.get(f["gifUrl"], True)
        surf = art.surface(r.w * self._scale()) if art else None
        if surf is not None:
            paint_surface_fit(cr, surf, r)
        else:
            icon(cr, "sparkles", r.midx, r.midy, min(r.w, r.h) * 0.45, Palette.mute)
        cr.restore()

    def _scale(self):
        return max(1, self.ctl.win.get_scale_factor())

    def pulse_dot(self, cx, cy, color):
        cr = self.cr
        phase = (math.sin(time.monotonic() * math.pi / 0.9) + 1) / 2  # 0.9s ease, autoreversing
        a = 0.55 + 0.45 * phase
        glow = 1 + 3 * phase
        g = cairo.RadialGradient(cx, cy, 0, cx, cy, 3 + glow * 1.6)
        g.add_color_stop_rgba(0, color[0], color[1], color[2], 0.8 * a)
        g.add_color_stop_rgba(1, color[0], color[1], color[2], 0)
        cr.set_source(g)
        cr.arc(cx, cy, 3 + glow * 1.6, 0, 2 * math.pi)
        cr.fill()
        cr.set_source_rgba(color[0], color[1], color[2], a)
        cr.arc(cx, cy, 3, 0, 2 * math.pi)
        cr.fill()

    # -- live ears -----------------------------------------------------------------

    def live(self, r):
        cr = self.cr
        f = self.feed or {}
        clock = elapsed_label(f.get("sessionStart"), fget(f, "today", "hours", default=""))
        color = Palette.status_color(f.get("status", ""))
        if not vertical(self.edge):
            art = NOTCH_THICK - 10
            self.status_art(Rect(r.x + 12, r.y + (r.h - art) / 2, art, art), 6)
            lo = layout(clock, 11, "semibold", mono=True)
            tw, th = text_size(lo)
            tx = r.maxx - 14 - tw
            draw_text(cr, tx, r.y, clock, 11, Palette.text, "semibold", mono=True, valign_h=r.h)
            self.pulse_dot(tx - 6 - 3, r.midy, color)
            return
        # Side edges: the art in the top ear, the clock running along the edge in the bottom one.
        art = NOTCH_THICK - 10
        self.status_art(Rect(r.x + (r.w - art) / 2, r.y + 12, art, art), 6)
        lo = layout(clock, 11, "semibold", mono=True)
        tw, th = text_size(lo)
        cx = r.midx
        cy = r.maxy - 14 - tw / 2
        cr.save()
        cr.translate(cx, cy)
        cr.rotate(-math.pi / 2 if self.edge == "left" else math.pi / 2)
        cr.set_source_rgba(*Palette.text)
        cr.move_to(-tw / 2, -th / 2)
        PangoCairo.show_layout(cr, lo)
        cr.new_path()
        cr.restore()
        self.pulse_dot(cx, cy - tw / 2 - 9, color)

    # -- expanded ----------------------------------------------------------------------

    def expanded(self, r):
        f = self.feed
        problem = self.ctl.feed.problem
        if vertical(self.edge):
            self.expanded_vertical(r, f, problem)
            return
        cr = self.cr
        y = r.y + (14 if self.edge == "bottom" else 4)
        header_h = max(NOTCH_THICK - 6, 20)
        self.header(Rect(r.x + 30, y, r.w - 60, header_h), f)
        y += header_h + 10
        if problem and f is None:
            draw_text(cr, r.x + 30, y, problem, 12, Palette.soft, width=r.w - 60, lines=3, align="center",
                      valign_h=r.maxy - y - 20)
            return
        x = r.x + 26
        self.discord_card(Rect(x, y, 232, 118), f)
        self.today_card(Rect(x + 242, y, 146, 118), f)
        self.usage_card(Rect(x + 242 + 156, y, r.maxx - 26 - (x + 398), 118), f)
        y += 118 + 10
        self.action_bar(Rect(r.x + 26, y, r.w - 52, 26), f)

    def expanded_vertical(self, r, f, problem):
        cr = self.cr
        x, w = r.x + 16, r.w - 32
        y = r.y + 24  # clear of the flares at both ends
        self.header(Rect(x, y, w, 26), f)
        y += 26 + 10
        if problem and f is None:
            draw_text(cr, x, y, problem, 12, Palette.soft, width=w, lines=4, align="center",
                      valign_h=r.maxy - y - 40)
            return
        self.discord_card(Rect(x, y, w, 104), f)
        y += 104 + 10
        self.today_card(Rect(x, y, w, 110), f)
        y += 110 + 10
        self.usage_card(Rect(x, y, w, 112), f)
        y += 112 + 12
        paused = bool(fget(f, "paused"))
        label = "Resume" if paused else "Pause 30m"
        until = fget(f, "pausedUntil")
        if paused and until:
            label += " (paused until %s)" % time.strftime("%H:%M", time.localtime(until / 1000.0))
        self.action_button(Rect(x, y, w, 26), "play" if paused else "pause", label,
                           self.ctl.pause_toggle, prominent=paused, key="pause", fill=True)
        y += 26 + 8
        third = (w - 16) / 3
        for i, (ic, label, page) in enumerate((("grid", "Dashboard", "serve"), ("sliders", "Settings", "settings"),
                                               ("sparkles", "Wrapped", "wrapped"))):
            self.action_button(Rect(x + i * (third + 8), y, third, 26), ic, label,
                               lambda p=page: self.ctl.open_page(p), key=page, fill=True)

    def header(self, r, f):
        cr = self.cr
        brand_mark(cr, r.x, r.y + (r.h - 18) / 2)
        tx = r.x + 18 + 7
        w, _ = draw_text(cr, tx, r.y, "vibe-rpc", 12, Palette.text, "bold", valign_h=r.h)
        v = (f or {}).get("version")
        if v:
            draw_text(cr, tx + w + 7, r.y + 1, "v" + v, 10, Palette.faint, mono=True, valign_h=r.h)
        self.status_pill(r, f)

    def status_pill(self, r, f):
        cr = self.cr
        status = (f or {}).get("status", "stale")
        if f is None:
            label = "Starting…"
        elif f.get("paused"):
            label = "Paused"
        elif not f.get("daemonUp"):
            label = "Daemon stopped"
        elif status == "dual":
            label = "Dual wielding"
        else:
            label = f.get("statusLabel") or status.capitalize()
        lo = layout(label, 11, "semibold", width=min(180, r.w - 150))
        tw, th = text_size(lo)
        pw, ph = tw + 9 * 2 + 12, 20
        pr = Rect(r.maxx - pw, r.y + (r.h - ph) / 2, pw, ph)
        capsule(cr, pr)
        cr.set_source_rgba(1, 1, 1, 0.07)
        cr.fill()
        dot = Palette.faint if (f or {}).get("paused") else Palette.status_color(status)
        cr.set_source_rgba(*dot)
        cr.arc(pr.x + 9 + 3, pr.midy, 3, 0, 2 * math.pi)
        cr.fill()
        cr.set_source_rgba(*Palette.soft)
        cr.move_to(pr.x + 9 + 12, pr.y + (ph - th) / 2)
        PangoCairo.show_layout(cr, lo)
        cr.new_path()

    def card(self, r, title):
        fill_rounded(self.cr, r, 14, Palette.card)
        stroke_rounded(self.cr, r, 14, Palette.border)
        draw_text(self.cr, r.x + 11, r.y + 11, title.upper(), 9, Palette.faint, "bold", mono=True, tracking=1.2)
        return r.y + 11 + 12 + 6  # content top

    def discord_card(self, r, f):
        cr = self.cr
        y = self.card(r, "On Discord")
        f = f or {}
        self.status_art(Rect(r.x + 11, y, 58, 58), 12)
        tx = r.x + 11 + 58 + 10
        tw = r.maxx - 11 - tx
        _, h = draw_text(cr, tx, y, f.get("appName") or "vibe-rpc", 13, Palette.text, "bold", width=tw)
        yy = y + h + 2
        _, h = draw_text(cr, tx, yy, f.get("details") or "", 11.5, Palette.soft, width=tw, lines=2)
        yy += h + 2 if f.get("details") else 0
        _, h = draw_text(cr, tx, yy, f.get("state") or "", 10.5, Palette.mute, mono=True, width=tw)
        yy += h + 3
        if f.get("active") and f.get("sessionStart"):
            line = "%s · %s" % (f.get("model") or "", elapsed_label(f.get("sessionStart"), ""))
            draw_text(cr, tx, yy, line.strip(" ·"), 10, Palette.faint, "medium", mono=True, width=tw)

    def today_card(self, r, f):
        cr = self.cr
        y = self.card(r, "Today")
        t = fget(f, "today") or {}
        x, w = r.x + 11, r.w - 22
        tokens = t.get("tokens", "0")
        size = 26.0
        lo = layout(tokens, size, "heavy")
        while text_size(lo)[0] > w and size > 16:
            size -= 1
            lo = layout(tokens, size, "heavy")
        tw, th = text_size(lo)
        g = cairo.LinearGradient(0, y, 0, y + th)
        g.add_color_stop_rgb(0, 1, 1, 1)
        g.add_color_stop_rgb(1, 0.72, 0.72, 0.72)
        cr.move_to(x, y - 2)
        PangoCairo.layout_path(cr, lo)
        cr.set_source(g)
        cr.fill()
        y += th
        _, h = draw_text(cr, x, y, "tokens · %s coding" % t.get("hours", "0h"), 10.5, Palette.mute, mono=True, width=w)
        y += h + 6
        goal = float(t.get("goalPct") or 0)
        if goal > 0 or t.get("goalLabel"):
            track = Rect(x, y + 2, w, 4)
            capsule(cr, track)
            cr.set_source_rgba(1, 1, 1, 0.08)
            cr.fill()
            capsule(cr, Rect(x, y + 2, max(4, w * min(1, goal)), 4))
            cr.set_source_rgba(1, 1, 1, 0.85)
            cr.fill()
        else:
            draw_text(cr, x, y, "%s · %d-day streak" % (t.get("cost", "$0"), int(t.get("streak") or 0)), 10,
                      Palette.faint, mono=True, width=w)

    def usage_card(self, r, f):
        y = self.card(r, "Usage")
        u = fget(f, "usage") or {}
        x, w = r.x + 11, r.w - 22
        c = u.get("claude") or {}
        a = u.get("antigravity") or {}
        pool = "3P" if a.get("pool") == "3p" else "Gemini"
        if c.get("source", "setup") == "statusline":
            self.usage_row(x, y, w, "Claude 5h", c.get("session"), tip=self.reset_tip(c.get("session"), False, "Claude 5h"))
            y += 19
            self.usage_row(x, y, w, "Claude 7d", c.get("week"), tip=self.reset_tip(c.get("week"), True, "Claude 7d"))
            y += 19
        else:
            y += self.hint(x, y, w, c.get("source", "setup"), claude=True) + 6
        tint = gray(0.74)
        if a.get("source", "setup") == "statusline":
            self.usage_row(x, y, w, "Agy 5h", a.get("session"), tint=tint,
                           tip=self.reset_tip(a.get("session"), False, "Antigravity %s 5h" % pool))
            y += 19
            self.usage_row(x, y, w, "Agy 7d", a.get("week"), tint=tint,
                           tip=self.reset_tip(a.get("week"), True, "Antigravity %s 7d" % pool))
        else:
            self.usage_row(x, y, w, "Agy 5h", {"pct": a.get("pct", 0)}, value=a.get("windowHours", "0h"),
                           tint=gray(0.62), tip="Active time in the last 5h")
            y += 19
            self.hint(x, y, w, a.get("source", "setup"), claude=False)

    def reset_tip(self, win, is_week, prefix):
        if not win or not win.get("resetsAt"):
            return prefix
        t = win["resetsAt"] / 1000.0
        if is_week:
            return "%s · resets %s" % (prefix, time.strftime("%H:%M" if _is_today(t) else "%a", time.localtime(t)))
        s = max(0, int(t - time.time()))
        h, m = s // 3600, (s % 3600) // 60
        return "%s · resets in %s" % (prefix, "%dh %dm" % (h, m) if h > 0 else "%dm" % m)

    def usage_row(self, x, y, w, label, win, value=None, tint=Palette.white, tip=None):
        cr = self.cr
        rh = 13
        draw_text(cr, x, y, label, 9.5, Palette.mute, "semibold", mono=True, width=56, valign_h=rh)
        pct = None if win is None else float(win.get("pct", 0) or 0)
        if value is None:
            value = "—" if pct is None else "%d%%" % int(round(pct * 100))
        bar = Rect(x + 56 + 7, y + (rh - 6) / 2, w - 56 - 34 - 14, 6)
        capsule(cr, bar)
        cr.set_source_rgba(1, 1, 1, 0.08)
        cr.fill()
        if pct is not None:
            fw = max(4 if pct > 0 else 0, bar.w * min(1, pct))
            if fw > 0:
                capsule(cr, Rect(bar.x, bar.y, fw, bar.h))
                if pct >= 0.95:
                    col = (0.97, 0.44, 0.44, 1)
                elif pct >= 0.8:
                    col = Palette.amber
                else:
                    col = with_alpha(tint, 0.9) if tint == Palette.white else tint
                cr.set_source_rgba(*col)
                cr.fill()
        draw_text(cr, x + w - 34, y, value, 10, Palette.text, "semibold", mono=True, width=34, align="right",
                  valign_h=rh)
        if tip:
            self.hit(Rect(x, y, w, rh), None, tip)

    def hint(self, x, y, w, source, claude):
        """ClaudeHint / AgyCompactHint: a nudge towards Settings."""
        cr = self.cr
        if claude:
            text = {"waiting": "Claude limits appear after its next reply",
                    "other": "Custom Claude status line in use"}.get(source, "Turn on Claude limits in Settings")
            size, color, h, lines = 10, Palette.soft, 31, 2
        else:
            text = {"waiting": "Agy limits after next CLI reply",
                    "other": "Custom Agy status line in use"}.get(source, "Turn on Agy limits in Settings")
            size, color, h, lines = 9.5, Palette.mute, 13, 1
        icon(cr, "hourglass" if source == "waiting" else "gauge", x + 5, y + h / 2, size * 0.9, color)
        draw_text(cr, x + 15, y, text, size, color, width=w - 15, lines=lines, valign_h=h)
        if source != "waiting":
            self.hit(Rect(x, y, w, h), lambda: self.ctl.open_page("settings"), None, "hint-%s" % claude)
        return h

    def action_bar(self, r, f):
        paused = bool(fget(f, "paused"))
        x = r.x
        w = self.action_button(Rect(x, r.y, 0, r.h), "play" if paused else "pause", "Resume" if paused else "Pause 30m",
                               self.ctl.pause_toggle, prominent=paused, key="pause")
        x += w + 8
        until = fget(f, "pausedUntil")
        if paused and until:
            draw_text(self.cr, x, r.y, "until " + time.strftime("%H:%M", time.localtime(until / 1000.0)), 10,
                      Palette.faint, mono=True, valign_h=r.h)
        right = r.maxx
        for ic, label, page in reversed((("grid", "Dashboard", "serve"), ("sliders", "Settings", "settings"),
                                         ("sparkles", "Wrapped", "wrapped"))):
            bw = self.button_width(label)
            self.action_button(Rect(right - bw, r.y, bw, r.h), ic, label, lambda p=page: self.ctl.open_page(p),
                               key=page)
            right -= bw + 8

    @staticmethod
    def button_width(label):
        return text_size(layout(label, 11, "semibold"))[0] + 10 + 5 + 22

    def action_button(self, r, ic, label, action, prominent=False, key=None, fill=False):
        cr = self.cr
        lo = layout(label, 11, "semibold")
        tw, th = text_size(lo)
        w = r.w if (fill or r.w > 0) else self.button_width(label)
        br = Rect(r.x, r.y, w, r.h)
        hover = self.hovered(key)
        capsule(cr, br)
        cr.set_source_rgba(*((1, 1, 1, 1) if prominent else (1, 1, 1, 0.14 if hover else 0.07)))
        cr.fill()
        if not prominent:
            capsule(cr, br.inset(0.5, 0.5))
            cr.set_source_rgba(1, 1, 1, 0.1)
            cr.set_line_width(1)
            cr.stroke()
        fg = Palette.black if prominent else Palette.text
        content_w = 10 + 5 + tw
        cx = br.x + (br.w - content_w) / 2
        icon(cr, ic, cx + 5, br.midy, 10, fg)
        cr.set_source_rgba(*fg)
        cr.move_to(cx + 15, br.y + (br.h - th) / 2)
        PangoCairo.show_layout(cr, lo)
        cr.new_path()
        self.hit(br, action, label, key)
        return w

    # -- alerts ------------------------------------------------------------------------

    def rows_area(self, r, n):
        """Where the alert rows go: beside the notch band, nearest first."""
        e = self.edge
        t = NOTCH_THICK
        if e == "top":
            return [Rect(r.x + 16, r.y + t + 4 + i * ALERT_ROW, r.w - 32, ALERT_ROW) for i in range(n)]
        if e == "bottom":
            return [Rect(r.x + 16, r.maxy - t - 4 - (i + 1) * ALERT_ROW, r.w - 32, ALERT_ROW) for i in range(n)]
        x = r.x + t + 4 if e == "left" else r.x + 16
        return [Rect(x, r.y + 10 + i * ALERT_ROW, ALERT_ROWS_W, ALERT_ROW) for i in range(n)]

    def alert_stack(self, r):
        alerts = self.ctl.alerts
        for a, row in zip(alerts, self.rows_area(r, len(alerts))):
            self.alert_row(row, a)

    def alert_row(self, r, a):
        cr = self.cr
        key = "alert-%s" % a.get("id")
        hover = self.hovered(key)
        body = Rect(r.x, r.y + 2, r.w, r.h - 4)
        fill_rounded(cr, body, 12, (1, 1, 1, 0.07 if hover else 0.03))
        x = body.x + 8
        logo = Rect(x, body.midy - 14, 28, 28)
        paint_surface_fit(cr, self.ctl.logos.surface(a.get("source")), logo)
        self.badge_dot(logo.maxx - 4 + 2, logo.y + 4 - 2, Palette.amber)
        x = logo.maxx + 10
        close = Rect(body.maxx - 8 - 20, body.midy - 10, 20, 20)
        has_host = bool(a.get("hostApp")) or (a.get("hostAppPid") or 0) > 0
        text_right = close.x - 10 - (11 + 10 if has_host else 0)
        tw = text_right - x
        _, h1 = draw_text(cr, x, body.y + 5, a.get("text") or "Needs your attention", 12, Palette.text, "semibold",
                          width=tw)
        parts = [agent_name(a.get("source"))]
        if a.get("project"):
            parts.append(a["project"])
        parts.append(since_label(a.get("since", 0)))
        draw_text(cr, x, body.y + 5 + h1 + 1, " · ".join(parts), 10, Palette.mute, mono=True, width=tw)
        if has_host:
            icon(cr, "open", close.x - 10 - 5.5, body.midy, 11, Palette.text if hover else Palette.faint)
        host = a.get("hostApp")
        tip = "Switch to " + os.path.basename(host) if host else a.get("text")
        self.hit(Rect(body.x, body.y, close.x - 5 - body.x, body.h), lambda: self.ctl.focus_alert(a), tip, key)
        ckey = key + "-x"
        cr.arc(close.midx, close.midy, 10, 0, 2 * math.pi)
        cr.set_source_rgba(1, 1, 1, 0.14 if self.hovered(ckey) else 0.07)
        cr.fill()
        icon(cr, "xmark", close.midx, close.midy, 7, Palette.mute)
        self.hit(close, lambda: self.ctl.dismiss_alert(a), "Dismiss", ckey)

    def badge_dot(self, cx, cy, color):
        cr = self.cr
        cr.arc(cx, cy, 4 + 0.75, 0, 2 * math.pi)
        cr.set_source_rgba(0, 0, 0, 1)
        cr.fill()
        cr.arc(cx, cy, 4, 0, 2 * math.pi)
        cr.set_source_rgba(*color)
        cr.fill()

    def banner_stack(self, r):
        banners = self.ctl.banners
        for b, row in zip(banners, self.rows_area(r, len(banners))):
            self.banner_row(row, b)

    def banner_row(self, r, b):
        cr = self.cr
        accent = Palette.green if b.kind in ("finished", "limitReset") else Palette.limit_color(b.threshold)
        body = Rect(r.x, r.y + 2, r.w, r.h - 4)
        cr.save()
        rounded_rect(cr, body, 12)
        cr.clip()
        cr.set_source_rgba(1, 1, 1, 0.04)
        cr.paint()
        content = Rect(body.x, body.y, body.w, body.h - 2)
        x = content.x + 10
        logo = Rect(x, content.midy - 13, 26, 26)
        paint_surface_fit(cr, self.ctl.logos.surface(b.source), logo)
        self.badge_dot(logo.maxx - 4 + 2, logo.y + 4 - 2, accent)
        # Badge: "95%", "2m 14s" or "0%" with an icon.
        label = "%d%%" % b.pct if b.kind == "limit" else b.badge
        lo = layout(label, 11, "bold", mono=True)
        lw, lh = text_size(lo)
        has_icon = b.kind in ("finished", "limitReset")
        bw = lw + 16 + (13 if has_icon else 0)
        badge = Rect(content.maxx - 10 - bw, content.midy - (lh + 6) / 2, bw, lh + 6)
        capsule(cr, badge)
        cr.set_source_rgba(*with_alpha(accent, 0.14))
        cr.fill()
        capsule(cr, badge.inset(0.5, 0.5))
        cr.set_source_rgba(*with_alpha(accent, 0.35))
        cr.set_line_width(1)
        cr.stroke()
        bx = badge.x + 8
        if has_icon:
            icon(cr, "check" if b.kind == "finished" else "reset", bx + 4.5, badge.midy, 9, accent)
            bx += 13
        cr.set_source_rgba(*accent)
        cr.move_to(bx, badge.y + 3)
        PangoCairo.show_layout(cr, lo)
        cr.new_path()
        tx = logo.maxx + 10
        tw = badge.x - 10 - tx
        _, h1 = draw_text(cr, tx, content.y + 5, b.title, 12, Palette.text, "semibold", width=tw)
        draw_text(cr, tx, content.y + 5 + h1 + 1, b.subtitle, 10, Palette.mute, mono=True, width=tw)
        # Countdown bar along the bottom.
        remaining = 1.0 if b.preview else max(0.0, 1 - (time.monotonic() - b.born) / b.lifetime)
        cr.rectangle(body.x, body.maxy - 2, body.w, 2)
        cr.set_source_rgba(1, 1, 1, 0.05)
        cr.fill()
        cr.rectangle(body.x, body.maxy - 2, body.w * remaining, 2)
        cr.set_source_rgba(*with_alpha(accent, 0.65))
        cr.fill()
        cr.restore()


# ---------------------------------------------------------------------------
# Startup
# ---------------------------------------------------------------------------


def parse_args(argv):
    out = {"vibe_rpc": None, "preview": None, "edge": None, "offset": None}
    i = 0
    while i < len(argv):
        a = argv[i]
        nxt = argv[i + 1] if i + 1 < len(argv) else None
        if a == "--vibe-rpc" and nxt is not None:
            out["vibe_rpc"] = nxt
            i += 1
        elif a == "--preview" and nxt is not None:
            out["preview"] = nxt
            i += 1
        elif a == "--edge" and nxt in EDGES:
            out["edge"] = nxt
            i += 1
        elif a == "--offset" and nxt is not None:
            try:
                out["offset"] = min(1.0, max(0.0, float(nxt)))
            except ValueError:
                pass
            i += 1
        elif a in ("-h", "--help"):
            print(__doc__)
            sys.exit(0)
        i += 1
    return out


_lock_file = None


def single_instance():
    """Only one VibeNotch per user session."""
    global _lock_file
    import fcntl
    run_dir = os.environ.get("XDG_RUNTIME_DIR") or state_dir()
    try:
        os.makedirs(run_dir, exist_ok=True)
        _lock_file = open(os.path.join(run_dir, "vibenotch.lock"), "w")
        fcntl.flock(_lock_file, fcntl.LOCK_EX | fcntl.LOCK_NB)
        return True
    except BlockingIOError:
        return False
    except OSError:
        return True


def layer_supported():
    if GtkLayerShell is None:
        return False
    if hasattr(GtkLayerShell, "is_supported"):
        return GtkLayerShell.is_supported()
    return True  # gtk-layer-shell < 0.6 can't tell; assume the compositor has it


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
        os.execve(sys.executable, [sys.executable] + sys.argv, env)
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


if __name__ == "__main__":
    sys.exit(main())
