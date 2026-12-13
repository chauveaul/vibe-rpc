"""Cairo and Pango drawing helpers, and the glyphs standing in for the SF
Symbols the macOS app uses."""

import math

from .geometry import Rect
from .gtk import Pango, PangoCairo, cairo
from .theme import MONO_FONTS, SANS

WEIGHTS = {
    "regular": Pango.Weight.NORMAL,
    "medium": Pango.Weight.MEDIUM,
    "semibold": Pango.Weight.SEMIBOLD,
    "bold": Pango.Weight.BOLD,
    "heavy": Pango.Weight.HEAVY,
}

_pango_ctx = None
_layouts = {}
_mono_family = MONO_FONTS


def set_mono_family(family):
    """Switches the monospace font list (the style sheet's font-family plus
    the fallbacks, from Theme.mono_family); cached layouts are dropped."""
    global _mono_family
    if family != _mono_family:
        _mono_family = family
        _layouts.clear()


def layout(text, size, weight="regular", mono=False, width=None, lines=1, tracking=0.0, align="left"):
    """A cached Pango layout: size in px, ellipsized to width."""
    global _pango_ctx
    key = (text, size, weight, mono, width, lines, tracking, align, _mono_family)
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
    # set_family takes a comma-separated list as is; from_string would read
    # a family ending in a style word or number ("Iosevka Term 12") as one.
    desc = Pango.FontDescription()
    desc.set_family(_mono_family if mono else SANS)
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
    the edge, small concave flares at the top corners, rounded bottom ones
    (cubic, with the same 0.45 handles as macOS, so they read as continuous)."""
    t = min(top_radius, r.w / 4)
    b = max(0.0, min(bottom_radius, (r.w - 2 * t) / 2, r.h - t))
    x0, y0, x1, y1 = r.x, r.y, r.maxx, r.maxy
    cr.move_to(x0, y0)
    quad_to(cr, x0, y0, x0 + t, y0, x0 + t, y0 + t)
    cr.line_to(x0 + t, y1 - b)
    cr.curve_to(x0 + t, y1 - b * 0.45, x0 + t + b * 0.45, y1, x0 + t + b, y1)
    cr.line_to(x1 - t - b, y1)
    cr.curve_to(x1 - t - b * 0.45, y1, x1 - t, y1 - b * 0.45, x1 - t, y1 - b)
    cr.line_to(x1 - t, y0 + t)
    quad_to(cr, x1 - t, y0 + t, x1 - t, y0, x1, y0)
    cr.close_path()


def edge_matrix(edge, win_w, win_h):
    """Maps a top-edge frame (x along the edge, y into the screen) onto the window."""
    if edge == "top":
        return cairo.Matrix(1, 0, 0, 1, 0, 0)
    if edge == "bottom":
        return cairo.Matrix(1, 0, 0, -1, 0, win_h)
    if edge == "left":
        return cairo.Matrix(0, 1, 1, 0, 0, 0)
    return cairo.Matrix(0, 1, -1, 0, win_w, 0)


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
    elif name == "clock":
        cr.set_line_width(1.2)
        cr.arc(cx, cy, h * 0.9, 0, 2 * math.pi)
        cr.stroke()
        cr.move_to(cx, cy - h * 0.55)
        cr.line_to(cx, cy)
        cr.line_to(cx + h * 0.4, cy + h * 0.2)
        cr.stroke()
    elif name == "flame":
        cr.move_to(cx, cy - h)
        cr.curve_to(cx + h * 0.2, cy - h * 0.4, cx + h * 0.85, cy - h * 0.1, cx + h * 0.75, cy + h * 0.35)
        cr.curve_to(cx + h * 0.65, cy + h * 0.85, cx - h * 0.65, cy + h * 0.85, cx - h * 0.75, cy + h * 0.35)
        cr.curve_to(cx - h * 0.8, cy - h * 0.05, cx - h * 0.3, cy - h * 0.2, cx, cy - h)
        cr.close_path()
        cr.fill()
    elif name == "cpu":
        cr.set_line_width(1.1)
        rounded_rect(cr, Rect(cx - h * 0.6, cy - h * 0.6, s * 0.6, s * 0.6), 1.5)
        cr.stroke()
        for k in (-0.3, 0.3):
            for a, b in ((cx + h * k, cy - h), (cx + h * k, cy + h * 0.6)):
                cr.move_to(a, b)
                cr.line_to(a, b + h * 0.4)
            for a, b in ((cx - h, cy + h * k), (cx + h * 0.6, cy + h * k)):
                cr.move_to(a, b)
                cr.line_to(a + h * 0.4, b)
        cr.stroke()
    elif name == "moon":
        # A disc minus an offset one, clipped to the first: a crescent.
        cr.arc(cx, cy, h * 0.85, 0, 2 * math.pi)
        cr.clip()
        cr.arc(cx, cy, h * 0.85, 0, 2 * math.pi)
        cr.new_sub_path()
        cr.arc(cx + h * 0.45, cy - h * 0.35, h * 0.7, 0, 2 * math.pi)
        cr.set_fill_rule(cairo.FILL_RULE_EVEN_ODD)
        cr.fill()
    elif name == "arrow":
        cr.set_line_width(max(1.4, s * 0.16))
        cr.move_to(cx - h * 0.7, cy + h * 0.7)
        cr.line_to(cx + h * 0.7, cy - h * 0.7)
        cr.move_to(cx - h * 0.2, cy - h * 0.7)
        cr.line_to(cx + h * 0.7, cy - h * 0.7)
        cr.line_to(cx + h * 0.7, cy + h * 0.2)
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
