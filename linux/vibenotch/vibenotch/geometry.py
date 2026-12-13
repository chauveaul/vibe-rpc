"""Sizes and rects of the notch on each screen edge (mirrors Geometry.swift).

Everything is worked out in a "top-edge frame" (x along the edge, y into the
screen) and mapped onto the real edge, so the views only have to be laid out
once.
"""

NOTCH_LEN = 190.0  # Macs without a notch get a 190 pt wide pill, so does Linux
NOTCH_THICK = 32.0
SHADOW_PAD = 40.0

# Corner radii and insets: NotchRadius and NotchMode in VibeNotchCore
# (NotchMode.swift). Keep them equal so both notches have the same shapes.
#
# Islands use makiwm's `geometry-corner-radius 12` / noren's 12 px islands;
# buttons and chips noren's 8 px module radius.
ISLAND_RADIUS = 12.0
CONTROL_RADIUS = 8.0

# Corners are concentric: each shape's bottom radius is the radius of the
# content in its corner plus one gap, and that gap is the same at the sides
# and the bottom. The flare is the concave top corner; the shape's straight
# sides start that far in from its frame.

# Live ears: the status GIF (6 px corners) sits 5 px inside.
LIVE_FLARE = 6.0
LIVE_INSET = 5.0
ART_RADIUS = 6.0
LIVE_RADIUS = ART_RADIUS + LIVE_INSET

# Alerts: rows are islands (12 px corners), 8 px inside.
ALERT_FLARE = 10.0
ALERT_INSET = 8.0
ALERT_RADIUS = ISLAND_RADIUS + ALERT_INSET
ALERT_PADDING = ALERT_FLARE + ALERT_INSET

# Expanded: the action buttons (8 px corners) sit 12 px inside.
EXPANDED_FLARE = 14.0
EXPANDED_INSET = 12.0
EXPANDED_RADIUS = CONTROL_RADIUS + EXPANDED_INSET
EXPANDED_PADDING = EXPANDED_FLARE + EXPANDED_INSET
EXPANDED_WIDTH = 692.0
# The panel below its header: islands, action bar and the gaps between.
EXPANDED_ISLANDS = 124.0
ACTION_BAR = 26.0
PANEL_GAP = 9.0
EXPANDED_BODY = PANEL_GAP + EXPANDED_ISLANDS + PANEL_GAP + ACTION_BAR

EAR = 60.0  # NotchMode.defaultEarWidth
ALERT_ROW = 46.0
ALERT_ROW_GAP = 3.0  # rows are inset this much on both sides inside their slot
ALERT_TOP_GAP = 6.0  # between the notch band and the first row's slot


def header_height(notch_thick=NOTCH_THICK):
    """The expanded header shares the edge strip with the notch band."""
    return max(notch_thick - 4, 20.0)


EXPANDED_H = (EXPANDED_WIDTH, 2 + header_height() + EXPANDED_BODY + EXPANDED_INSET)  # top / bottom edge (w, h)

# Side edges stack the islands along the edge instead: (width, height).
SIDE_HEADER = 26.0
SIDE_ISLANDS = (EXPANDED_ISLANDS, 110.0, 112.0)  # now, today, limits
SIDE_BUTTONS = 26.0 + 8.0 + 26.0  # pause, then Dashboard / Settings / Wrapped
EXPANDED_V = (340.0, 2 * EXPANDED_PADDING + SIDE_HEADER + sum(SIDE_ISLANDS) + 4 * PANEL_GAP + SIDE_BUTTONS)
ALERT_ROWS_W = 428.0  # row area of a side-edge alert

EDGES = ("top", "bottom", "left", "right")

HIDDEN, LIVE, EXPANDED, ALERT, LIMIT = "hidden", "live", "expanded", "alert", "limit"


def vertical(edge):
    return edge in ("left", "right")


def radii(kind):
    """(flare, bottom radius) of the silhouette in each mode."""
    if kind == EXPANDED:
        return EXPANDED_FLARE, EXPANDED_RADIUS
    if kind in (ALERT, LIMIT):
        return ALERT_FLARE, ALERT_RADIUS
    return LIVE_FLARE, LIVE_RADIUS


def alert_depth(n):
    """Top / bottom edge: rows start ALERT_TOP_GAP below the notch band; the
    last row's island ends one inset above the far edge."""
    return NOTCH_THICK + ALERT_TOP_GAP + max(1, n) * ALERT_ROW - ALERT_ROW_GAP + ALERT_INSET


def side_alert_size(n):
    """Left / right edge: (along, across). Rows stack along the edge, one
    padding (flare + inset) from both ends; they sit beside the notch band
    and end one inset before the far edge."""
    along = 2 * ALERT_PADDING + max(1, n) * ALERT_ROW - 2 * ALERT_ROW_GAP
    return along, NOTCH_THICK + ALERT_TOP_GAP + ALERT_ROWS_W + ALERT_INSET


def mode_size(kind, n, edge):
    """(along, across): length parallel to the edge and depth into the screen."""
    if kind == HIDDEN:
        return NOTCH_LEN, NOTCH_THICK
    if kind == LIVE:
        return NOTCH_LEN + 2 * EAR, NOTCH_THICK
    if kind == EXPANDED:
        w, h = EXPANDED_V if vertical(edge) else EXPANDED_H
        return (h, w) if vertical(edge) else (w, h)
    if vertical(edge):
        return side_alert_size(n)
    min_w = 480 if kind == ALERT else 460
    width = min(EXPANDED_WIDTH, max(NOTCH_LEN + 2 * EAR, min_w))
    return width, alert_depth(n)


def strip_depth(edge):
    """How far the transparent window reaches into the screen."""
    if vertical(edge):
        return max(EXPANDED_V[0], side_alert_size(3)[1]) + SHADOW_PAD
    return max(EXPANDED_H[1], alert_depth(3)) + SHADOW_PAD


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


# --- Where things go inside each shape (window coordinates) ----------------


def alert_islands(edge, r, n):
    """The n alert / banner islands inside the shape r, nearest the notch
    band first. Top / bottom: full-width rows, one padding from the sides.
    Left / right: rows stacked along the edge beside the band."""
    t, h = NOTCH_THICK, ALERT_ROW - 2 * ALERT_ROW_GAP
    if edge == "top":
        y0 = r.y + t + ALERT_TOP_GAP + ALERT_ROW_GAP
        return [Rect(r.x + ALERT_PADDING, y0 + i * ALERT_ROW, r.w - 2 * ALERT_PADDING, h) for i in range(n)]
    if edge == "bottom":
        y0 = r.maxy - t - ALERT_TOP_GAP - ALERT_ROW + ALERT_ROW_GAP
        return [Rect(r.x + ALERT_PADDING, y0 - i * ALERT_ROW, r.w - 2 * ALERT_PADDING, h) for i in range(n)]
    x = r.x + t + ALERT_TOP_GAP if edge == "left" else r.x + ALERT_INSET
    return [Rect(x, r.y + ALERT_PADDING + i * ALERT_ROW, ALERT_ROWS_W, h) for i in range(n)]


def expanded_layout(edge, r):
    """The expanded panel's parts: header, the now / today / limits islands
    and the action bar ("actions"; on side edges "pause" plus the three
    page buttons in "pages")."""
    if not vertical(edge):
        # The header shares the band by the screen edge with the notch, as on
        # macOS; on the bottom edge the panel is mirrored so it still does.
        hh = header_height()
        x, w = r.x + EXPANDED_PADDING, r.w - 2 * EXPANDED_PADDING
        if edge == "top":
            hy = r.y + 2
            iy = hy + hh + PANEL_GAP
            ay = iy + EXPANDED_ISLANDS + PANEL_GAP
        else:
            ay = r.y + EXPANDED_INSET
            iy = ay + ACTION_BAR + PANEL_GAP
            hy = iy + EXPANDED_ISLANDS + PANEL_GAP
        now_w, today_w = 262.0, 140.0
        lx = x + now_w + today_w + 2 * PANEL_GAP
        return {"header": Rect(x, hy, w, hh),
                "now": Rect(x, iy, now_w, EXPANDED_ISLANDS),
                "today": Rect(x + now_w + PANEL_GAP, iy, today_w, EXPANDED_ISLANDS),
                "limits": Rect(lx, iy, x + w - lx, EXPANDED_ISLANDS),
                "actions": Rect(x, ay, w, ACTION_BAR)}
    x, w = r.x + EXPANDED_INSET, r.w - 2 * EXPANDED_INSET
    y = r.y + EXPANDED_PADDING
    out = {"header": Rect(x, y, w, SIDE_HEADER)}
    y += SIDE_HEADER + PANEL_GAP
    for name, h in zip(("now", "today", "limits"), SIDE_ISLANDS):
        out[name] = Rect(x, y, w, h)
        y += h + PANEL_GAP
    out["pause"] = Rect(x, y, w, ACTION_BAR)
    y += ACTION_BAR + 8
    third = (w - 16) / 3
    out["pages"] = [Rect(x + i * (third + 8), y, third, ACTION_BAR) for i in range(3)]
    return out


def live_layout(edge, r):
    """(art, timer end) for the live ears: the status art's rect in the first
    ear, and the point the timer's far end lines up to in the other one (x on
    the top / bottom edge, y on the side edges). Both sit one flare + inset
    from the ends and one inset from the band's sides, so their corners are
    concentric with the shape's."""
    side = NOTCH_THICK - 2 * LIVE_INSET
    pad = LIVE_FLARE + LIVE_INSET
    if vertical(edge):
        return Rect(r.x + (r.w - side) / 2, r.y + pad, side, side), r.maxy - pad
    return Rect(r.x + pad, r.y + (r.h - side) / 2, side, side), r.maxx - pad
