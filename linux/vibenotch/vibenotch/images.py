"""Images: animated status art and agent logos."""

import math
import os
import threading
import urllib.request

from .drawing import draw_text, fill_rounded, icon
from .geometry import Rect
from .gtk import Gdk, GdkPixbuf, GLib, Gtk, cairo
from .system import state_dir
from .theme import Palette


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
