"""Sizes and rects of the notch on each screen edge (mirrors Geometry.swift).

Everything is worked out in a "top-edge frame" (x along the edge, y into the
screen) and mapped onto the real edge, so the views only have to be laid out
once.
"""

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
