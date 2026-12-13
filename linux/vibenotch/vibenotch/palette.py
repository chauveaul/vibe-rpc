"""VibeNotch's colour tokens and the style-sheet parser that fills them
(Palette.swift in VibeNotchCore, rule for rule).

The token names follow noren's palette (`@define-color fg`, `fg-dim`, `edge`,
`veil`, `accent`...), and noren copies waybar, so a waybar style sheet maps
onto them the same way on Linux as noren's does on macOS. Keep this file in
step with Palette.swift: the two apps (and the dashboard's internal/theme)
must make the same palette out of the same sheet.

Colours are (r, g, b, a) tuples in 0-1 sRGB with straight alpha, which is
what cairo's set_source_rgba takes.
"""

import os
import re


def gray(v, a=1.0):
    return (v, v, v, a)


def opacity(c, factor):
    """Like SwiftUI's Color.opacity: multiplies the alpha it already has."""
    return (c[0], c[1], c[2], c[3] * factor)


def blend(a, b):
    """The opaque midpoint of two colours (the fallback orange between yellow and red)."""
    return ((a[0] + b[0]) / 2, (a[1] + b[1]) / 2, (a[2] + b[2]) / 2, 1)


WHITE = gray(1)
BLACK = gray(0)
CLEAR = gray(0, 0)

FIELDS = ("fg", "fg_dim", "faint", "edge", "veil", "veil2", "accent", "on_accent", "green", "yellow", "orange",
          "red", "blue", "magenta", "pink")


class Palette:
    """The tokens, plus the style sheet's first font-family list (empty means
    the built-in monospace list) and where it came from: "mono" or the
    sheet's path."""

    __slots__ = (*FIELDS, "font_families", "origin")

    def __init__(self, font_families=(), origin="mono", **colors):
        for f in FIELDS:
            setattr(self, f, colors[f])
        self.font_families = list(font_families)
        self.origin = origin

    def __eq__(self, o):
        return isinstance(o, Palette) and all(getattr(self, k) == getattr(o, k) for k in self.__slots__)

    def __repr__(self):
        return "Palette(%s)" % self.origin


# The built-in monochrome glass, matching the vibe-rpc dashboard.
MONO = Palette(
    fg=gray(0.96),
    fg_dim=gray(0.66),
    faint=gray(0.42),
    edge=opacity(WHITE, 0.12),
    veil=opacity(WHITE, 0.06),
    veil2=opacity(WHITE, 0.11),
    accent=gray(0.95),
    on_accent=gray(0.04),
    green=(0.29, 0.87, 0.50, 1),
    yellow=(0.98, 0.80, 0.08, 1),
    orange=(0.98, 0.57, 0.24, 1),
    red=(0.97, 0.44, 0.44, 1),
    blue=(0.55, 0.68, 1.00, 1),
    magenta=(0.84, 0.58, 0.98, 1),
    pink=(0.96, 0.52, 0.72, 1),
)

# Swift's CharacterSet.whitespaces: spaces and tabs, not newlines. Python's
# strip() would also eat newlines, and then a value Swift rejects would parse.
_WS = " \t               　"  # noqa: RUF001 - every Unicode space, on purpose


def _matches(pattern, s):
    """Every match of pattern (case-insensitive) in s, each as its groups with
    the whole match first; a group that didn't take part is "" (as in Swift)."""
    return [[m.group(0)] + [g if g is not None else "" for g in m.groups()]
            for m in re.finditer(pattern, s, re.IGNORECASE)]


def _number(s):
    """Swift's Double(s): None for anything that isn't a plain number."""
    if not re.fullmatch(r"[+-]?(?:[0-9]+\.?[0-9]*|\.[0-9]+)(?:[eE][+-]?[0-9]+)?", s):
        return None
    return float(s)


_HEX = re.compile(r"[0-9a-f]*")
_RGB = r"^rgba?\(\s*([0-9.]+)\s*,\s*([0-9.]+)\s*,\s*([0-9.]+)\s*(?:,\s*([0-9.]+%?)\s*)?\)$"


def css_color(raw):
    """The CSS colour syntaxes GTK style sheets use: #rgb[a], #rrggbb[aa],
    rgb() / rgba() and a few names. None for anything else."""
    v = raw.strip(_WS).lower()
    if v == "white":
        return WHITE
    if v == "black":
        return BLACK
    if v == "transparent":
        return CLEAR
    if v.startswith("#"):
        hx = v[1:]
        if not _HEX.fullmatch(hx):
            return None
        if len(hx) in (3, 4):
            full = "".join(ch * 2 for ch in hx)
        elif len(hx) in (6, 8):
            full = hx
        else:
            return None
        n = int(full, 16)
        has = len(full) == 8
        r = ((n >> (24 if has else 16)) & 0xFF) / 255
        g = ((n >> (16 if has else 8)) & 0xFF) / 255
        b = ((n >> (8 if has else 0)) & 0xFF) / 255
        a = (n & 0xFF) / 255 if has else 1
        return (r, g, b, a)
    m = _matches(_RGB, v)
    if m:
        m = m[0]
        r, g, b = _number(m[1]), _number(m[2]), _number(m[3])
        if r is None or g is None or b is None:
            return None
        a = 1.0
        if m[4]:
            if m[4].endswith("%"):
                p = _number(m[4][:-1])
                a = (100 if p is None else p) / 100
            else:
                p = _number(m[4])
                a = 1 if p is None else p
        return (r / 255, g / 255, b / 255, a)
    return None


def strip_media(css):
    """Drops @media { ... } blocks: the notch is always dark, so light variants don't apply."""
    s = css
    while True:
        start = s.find("@media")
        if start < 0:
            return s
        open_ = s.find("{", start + len("@media"))
        if open_ < 0:
            return s[:start]
        depth, end, i = 0, len(s), open_
        while i < len(s):
            if s[i] == "{":
                depth += 1
            if s[i] == "}":
                depth -= 1
                if depth == 0:
                    end = i + 1
                    break
            i += 1
        s = s[:start] + s[end:]


def font_families(css):
    """The names in the first font-family list, unquoted, in order."""
    m = _matches(r"font-family\s*:\s*([^;]+);", css)
    if not m:
        return []
    # Swift's split drops empty pieces ("a,,b"); a blank one (" ") survives as "".
    return [p.strip(_WS).strip("\"'") for p in m[0][1].split(",") if p]


def _decl(prop, block):
    m = _matches(r"(?:^|[;\s])" + re.escape(prop) + r"\s*:\s*([^;]+);", block)
    return m[0][1] if m else None


def palette_from_css(css, origin):
    """The palette in already-loaded CSS (imports inlined, comments removed);
    None when it names no foreground colour."""
    flat = strip_media(css)
    defs = {}
    for m in _matches(r"@define-color\s+([A-Za-z0-9_-]+)\s+([^;]+);", flat):
        defs[m[1].lower()] = m[2].strip(_WS)

    def color(raw, depth=0):
        if raw is None or depth >= 8:
            return None
        v = raw.strip(_WS)
        if v.startswith("@"):
            return color(defs.get(v[1:].lower()), depth + 1)
        am = _matches(r"^alpha\(\s*([^,]+?)\s*,\s*([0-9.]+)\s*\)$", v)
        if am:
            base, a = color(am[0][1], depth + 1), _number(am[0][2])
            if base is not None and a is not None:
                return opacity(base, a)
        return css_color(v)

    def token(*names):
        for n in names:
            c = color(defs.get(n))
            if c is not None:
                return c
        return None

    def first_decl(pattern, *props):
        # The first block that has the property decides; an unreadable value there doesn't fall through.
        for m in _matches(pattern, flat):
            for p in props:
                d = _decl(p, m[1])
                if d is not None:
                    return color(d)
        return None

    waybar_color = first_decl(r"window#waybar\s*\{([^}]*)\}", "color")
    active_button = first_decl(r"#workspaces\s+button\.(?:focused|active)[^{]*\{([^}]*)\}",
                               "background-color", "background")

    fg = token("fg", "foreground", "text", "fg0") or waybar_color
    if fg is None:
        return None  # without a foreground there is no palette to speak of

    def pick(found, fallback):
        return fallback if found is None else found

    m = MONO
    yellow = pick(token("yellow", "warning", "peach", "color3"), m.yellow)
    red = pick(token("red", "critical", "error", "color1"), m.red)
    fg_dim = pick(token("fg-dim", "fg_dim", "subtext0", "subtext", "muted", "comment"), opacity(fg, 0.62))
    return Palette(
        fg=fg,
        fg_dim=fg_dim,
        faint=opacity(fg_dim, 0.7),
        edge=pick(token("edge", "border", "outline"), opacity(fg, 0.14)),
        veil=pick(token("veil"), opacity(fg, 0.07)),
        veil2=pick(token("veil2"), opacity(fg, 0.13)),
        accent=pick(token("accent", "primary", "active", "lavender"), pick(active_button, fg)),
        on_accent=pick(token("on-accent", "on_accent"), gray(0.06)),
        green=pick(token("green", "success", "color2"), m.green),
        yellow=yellow,
        orange=pick(token("orange", "peach"), blend(yellow, red)),
        red=red,
        blue=pick(token("blue", "info", "sapphire", "color4"), m.blue),
        magenta=pick(token("magenta", "purple", "mauve", "color5"), m.magenta),
        pink=pick(token("pink", "flamingo", "rosewater"), m.pink),
        font_families=font_families(flat),
        origin=origin,
    )


def _load(path, depth, files):
    """The file plus its @imports, imports first so later rules win."""
    if depth >= 5 or path in files:
        return ""
    try:
        with open(path, encoding="utf-8") as fh:
            text = fh.read()
    except (OSError, UnicodeDecodeError, ValueError):
        return ""
    files.append(path)
    clean = re.sub(r"/\*[\s\S]*?\*/", "", text)
    folder = os.path.dirname(path)
    out = ""
    for m in _matches(r"@import\s+(?:url\()?\s*[\"']?([^\"')]+)[\"']?\s*\)?\s*;", clean):
        target = m[1] if m[1].startswith("/") else os.path.join(folder, m[1])
        out += _load(os.path.expanduser(target), depth + 1, files) + "\n"
    return out + clean


def parse(style_path):
    """(palette, files) for a style sheet, files being the sheet and every
    @import it read (to watch for edits); None when it can't be read or
    names no foreground."""
    files = []
    css = _load(style_path, 0, files)
    if not css:
        return None
    p = palette_from_css(css, style_path)
    return None if p is None else (p, files)
