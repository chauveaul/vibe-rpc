"""The design tokens the views draw with (Theme.swift), and where they come
from: waybar's style sheet when the config's `notch.theme` is "auto" (the
default) and the sheet parses, else the built-in monochrome palette.

On macOS VibeNotch reads noren's sheet; noren copies waybar, so on Linux the
same tokens come from the original. Kept apart from the drawing code so the
look can change without touching layout or behaviour, and GTK-free so it can
be tested anywhere.
"""

import os

from .palette import MONO, opacity, parse

# Font fallback lists for Pango: the first one installed wins.
SANS = "Inter, Cantarell, Noto Sans, DejaVu Sans, Sans"
MONO_FONTS = "JetBrains Mono, Fira Code, Noto Sans Mono, DejaVu Sans Mono, Monospace"

THEMES = ("auto", "mono")


class Theme:
    """A palette plus the semantic colours derived from it. The notch
    silhouette itself always stays black; these colour what's inside it."""

    def __init__(self, palette=MONO):
        self.palette = palette
        for name in ("fg", "fg_dim", "faint", "edge", "veil", "veil2", "accent", "on_accent", "green", "yellow",
                     "orange", "red", "blue", "magenta", "pink"):
            setattr(self, name, getattr(palette, name))
        self.origin = palette.origin
        # Numbers and other monospaced text use the sheet's font-family list,
        # like noren's own modules, with the usual monospace fonts behind it
        # so Pango still finds something when none of them is installed.
        self.mono_family = ", ".join(palette.font_families + [MONO_FONTS])

    def __eq__(self, o):
        return isinstance(o, Theme) and self.palette == o.palette

    def status_color(self, s):
        """Live-activity colour per status."""
        if s in ("working", "trigger"):
            return self.green
        if s == "thinking":
            return self.blue
        if s == "compacting":
            return self.magenta
        if s == "dual":
            return self.pink
        if s == "notification":
            return self.yellow
        if s == "shipped":
            return self.accent
        return self.faint

    def limit_color(self, threshold):
        """Banner accent for a 90 / 95 / 100 % usage-limit crossing."""
        if threshold >= 100:
            return self.red
        if threshold >= 95:
            return self.orange
        return self.yellow

    def meter_color(self, pct):
        """Meter fill: neutral until 80 %, then yellow, then red from 95 %."""
        if pct >= 0.95:
            return self.red
        if pct >= 0.8:
            return self.yellow
        return opacity(self.fg, 0.85)


def style_candidates(env=None, home=None):
    """Where waybar looks for style.css, in its order: $XDG_CONFIG_HOME (or
    ~/.config), then each of $XDG_CONFIG_DIRS (or /etc/xdg)."""
    env = os.environ if env is None else env
    home = os.path.expanduser("~") if home is None else home
    bases = []
    xdg = env.get("XDG_CONFIG_HOME") or ""
    if os.path.isabs(xdg):
        bases.append(xdg)
    bases.append(os.path.join(home, ".config"))
    for d in (env.get("XDG_CONFIG_DIRS") or "/etc/xdg").split(":"):
        if os.path.isabs(d):
            bases.append(d)
    out = []
    for b in bases:
        p = os.path.join(b, "waybar", "style.css")
        if p not in out:
            out.append(p)
    return out


def find_style(env=None, home=None, exists=os.path.isfile):
    """The first waybar style.css that exists, or None."""
    for p in style_candidates(env, home):
        if exists(p):
            return p
    return None


def _stamp(path, stat=os.stat):
    try:
        st = stat(path)
    except OSError:
        return None
    return (st.st_mtime_ns, st.st_size)


class ThemeWatcher:
    """Keeps `theme` in step with waybar's style sheet and the feed's theme
    setting. refresh() is cheap when nothing changed (a stat per watched
    file), so the controller calls it every few seconds: an edit to the
    sheet or anything it imports recolours the notch without a restart, like
    waybar's own reload_style_on_change."""

    def __init__(self, find=None, stat=os.stat):
        self._find = find or find_style
        self._stat = stat
        self.mode = "auto"
        self.style = None  # the sheet last parsed
        self.stamps = {}  # path -> (mtime, size) of the sheet and its imports
        self.parsed = None  # its palette, or None when it gave none
        self.theme = Theme(MONO)
        self._started = False

    def set_mode(self, mode):
        """"auto" | "mono" from the feed; anything else counts as auto.
        Returns whether the theme changed."""
        mode = mode if mode in THEMES else "auto"
        if mode == self.mode:
            return False
        self.mode = mode
        return self._publish()

    def refresh(self, force=False):
        """Re-reads the sheet when it moved or any watched file changed.
        Returns whether the theme changed."""
        style = self._find()
        changed = force or not self._started or style != self.style
        if not changed:
            changed = any(_stamp(p, self._stat) != s for p, s in self.stamps.items())
        if not changed:
            return False
        self._started = True
        result = parse(style) if style else None
        self.style = style
        self.parsed = result[0] if result else None
        watched = result[1] if result else ([style] if style else [])
        self.stamps = {p: _stamp(p, self._stat) for p in watched}
        return self._publish()

    def _publish(self):
        palette = MONO if self.mode == "mono" or self.parsed is None else self.parsed
        if palette == self.theme.palette:
            return False
        self.theme = Theme(palette)
        return True
