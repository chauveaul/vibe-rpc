import pytest

import vibenotch.geometry as g

from vibenotch.geometry import (ALERT, ALERT_ROW, EAR, EDGES, EXPANDED, EXPANDED_H, EXPANDED_V, HIDDEN, LIMIT, LIVE,
                                NOTCH_LEN, NOTCH_THICK, SHADOW_PAD, Rect, from_edge_frame, grow_inward, mode_size,
                                shape_rect, strip_depth, to_edge_frame, vertical)


def test_vertical():
    assert [vertical(e) for e in EDGES] == [False, False, True, True]


@pytest.mark.parametrize("edge", EDGES)
def test_hidden_and_live_sizes_ignore_the_edge(edge):
    assert mode_size(HIDDEN, 0, edge) == (NOTCH_LEN, NOTCH_THICK)
    assert mode_size(LIVE, 0, edge) == (NOTCH_LEN + 2 * EAR, NOTCH_THICK)


def test_expanded_size_follows_the_edge():
    assert mode_size(EXPANDED, 0, "top") == EXPANDED_H
    assert mode_size(EXPANDED, 0, "bottom") == EXPANDED_H
    # Side edges: (along, across) is (height, width).
    assert mode_size(EXPANDED, 0, "left") == (EXPANDED_V[1], EXPANDED_V[0])


def test_alert_rows_grow_the_panel():
    # NotchModeSizeTests on macOS: at least 480 wide; 32 + 6 + n * 46 - 3 + 8 deep, one row minimum.
    assert mode_size(ALERT, 1, "top") == (480, 89)
    assert mode_size(ALERT, 2, "top") == (480, 135)
    assert mode_size(ALERT, 0, "top") == (480, 89)
    assert mode_size(LIMIT, 3, "bottom") == (460, 181)
    along, across = mode_size(ALERT, 2, "right")
    assert along == 2 * ALERT_ROW + 30 and across > along


@pytest.mark.parametrize("edge", EDGES)
def test_strip_is_deep_enough_for_every_mode(edge):
    d = strip_depth(edge)
    for kind, n in ((HIDDEN, 0), (LIVE, 0), (EXPANDED, 0), (ALERT, 3), (LIMIT, 3)):
        assert mode_size(kind, n, edge)[1] + SHADOW_PAD <= d


def test_shape_rect_is_flush_with_each_edge():
    assert shape_rect("top", 500, 100, 30, 1000, 300) == Rect(450, 0, 100, 30)
    assert shape_rect("bottom", 500, 100, 30, 1000, 300) == Rect(450, 270, 100, 30)
    assert shape_rect("left", 500, 100, 30, 1000, 300) == Rect(0, 450, 30, 100)
    assert shape_rect("right", 500, 100, 30, 1000, 300) == Rect(270, 450, 30, 100)


def test_shape_rect_stays_on_screen():
    assert shape_rect("top", 0, 100, 30, 1000, 300).x == 0
    assert shape_rect("top", 1000, 100, 30, 1000, 300).maxx == 1000
    # Longer than the strip: pinned to the start rather than going negative.
    assert shape_rect("top", 50, 400, 30, 300, 300).x == 0


def test_grow_inward_never_crosses_the_edge():
    r = Rect(100, 0, 50, 30)
    assert grow_inward("top", r, 5, 8) == Rect(95, 0, 60, 38)
    assert grow_inward("bottom", Rect(100, 270, 50, 30), 5, 8) == Rect(95, 262, 60, 38)
    assert grow_inward("left", Rect(0, 100, 30, 50), 5, 8) == Rect(0, 95, 38, 60)
    assert grow_inward("right", Rect(270, 100, 30, 50), 5, 8) == Rect(262, 95, 38, 60)


@pytest.mark.parametrize("edge", EDGES)
def test_edge_frame_round_trips(edge):
    w, h = 1920.0, 300.0
    if vertical(edge):
        w, h = 300.0, 1080.0
    r = shape_rect(edge, 400, 120, 40, h if vertical(edge) else w, w if vertical(edge) else h)
    er = to_edge_frame(edge, r, w, h)
    # In the top-edge frame the silhouette always hangs from y = 0.
    assert er.y == 0 and er.w == 120 and er.h == 40
    assert from_edge_frame(edge, er, w, h) == r


def test_rect_helpers():
    r = Rect(10, 20, 30, 40)
    assert (r.maxx, r.maxy, r.midx, r.midy) == (40, 60, 25, 40)
    assert r.contains(10, 20) and r.contains(40, 60) and not r.contains(41, 30)
    assert r.inset(5, 5) == Rect(15, 25, 20, 30)
    assert r.grow(2) == Rect(8, 18, 34, 44)
    assert r.union(Rect(0, 0, 5, 5)) == Rect(0, 0, 40, 60)


# -- NotchMode's constants and concentric corners -----------------------------------


def test_constants_match_notchmode():
    # The numbers in NotchMode.swift / NotchRadius, so both notches share their shapes.
    assert (g.ISLAND_RADIUS, g.CONTROL_RADIUS) == (12, 8)
    assert (g.LIVE_FLARE, g.LIVE_INSET, g.ART_RADIUS, g.LIVE_RADIUS) == (6, 5, 6, 11)
    assert (g.ALERT_FLARE, g.ALERT_INSET, g.ALERT_RADIUS, g.ALERT_PADDING) == (10, 8, 20, 18)
    assert (g.EXPANDED_FLARE, g.EXPANDED_INSET, g.EXPANDED_RADIUS, g.EXPANDED_PADDING) == (14, 12, 20, 26)
    assert (g.EAR, g.ALERT_ROW, g.ALERT_ROW_GAP, g.EXPANDED_WIDTH, g.EXPANDED_BODY) == (60, 46, 3, 692, 168)


def test_radii_are_concentric():
    assert g.LIVE_RADIUS == g.ART_RADIUS + g.LIVE_INSET
    assert g.ALERT_RADIUS == g.ISLAND_RADIUS + g.ALERT_INSET
    assert g.EXPANDED_RADIUS == g.CONTROL_RADIUS + g.EXPANDED_INSET
    assert g.radii(LIVE) == g.radii(HIDDEN) == (6, 11)
    assert g.radii(ALERT) == g.radii(LIMIT) == (10, 20)
    assert g.radii(EXPANDED) == (14, 20)


@pytest.mark.parametrize("notch,want", [(32, 28), (38, 34), (24, 20), (10, 20)])
def test_header_height_has_a_floor(notch, want):
    assert g.header_height(notch) == want


def test_sizes_match_notchmode():
    # NotchModeSizeTests with Linux's 190 x 32 pill standing in for the notch.
    assert mode_size(LIVE, 0, "top") == (190 + 120, 32)
    assert mode_size(EXPANDED, 0, "top") == (692, 210)  # 2 + header 28 + body 168 + inset 12
    assert mode_size(LIMIT, 1, "top") == (460, 89)


def gaps(outer, inner):
    """(left, top, right, bottom) distances from inner's edges to outer's."""
    return inner.x - outer.x, inner.y - outer.y, outer.maxx - inner.maxx, outer.maxy - inner.maxy


@pytest.mark.parametrize("edge", EDGES)
def test_alert_islands_sit_one_inset_inside_the_shape(edge):
    n = 3
    along, across = mode_size(ALERT, n, edge)
    r = shape_rect(edge, 1000, along, across, 2000, strip_depth(edge))
    rows = g.alert_islands(edge, r, n)
    assert len(rows) == n and all(row.h == g.ALERT_ROW - 2 * g.ALERT_ROW_GAP for row in rows)
    box = rows[0].union(rows[-1])
    left, top, right, bottom = gaps(r, box)
    inset, pad, band = g.ALERT_INSET, g.ALERT_PADDING, NOTCH_THICK + g.ALERT_TOP_GAP
    # One padding (flare + inset) from the flared ends, one inset from the
    # far edge, clear of the notch band at the screen edge.
    want = {"top": (pad, band + 3, pad, inset), "bottom": (pad, inset, pad, band + 3),
            "left": (band, pad, inset, pad), "right": (inset, pad, band, pad)}[edge]
    assert (left, top, right, bottom) == want
    # Nearest the band first.
    first, last = rows[0], rows[-1]
    near = {"top": first.y < last.y, "bottom": first.y > last.y}.get(edge, first.y < last.y)
    assert near


@pytest.mark.parametrize("edge", EDGES)
def test_expanded_layout_fits_with_concentric_buttons(edge):
    along, across = mode_size(EXPANDED, 0, edge)
    r = shape_rect(edge, 1000, along, across, 2000, strip_depth(edge))
    lay = g.expanded_layout(edge, r)
    parts = [lay["header"], lay["now"], lay["today"], lay["limits"]]
    parts += lay["pages"] + [lay["pause"]] if vertical(edge) else [lay["actions"]]
    box = parts[0]
    for p in parts[1:]:
        assert p.w > 0 and p.h > 0
        box = box.union(p)
    left, top, right, bottom = gaps(r, box)
    pad, inset = g.EXPANDED_PADDING, g.EXPANDED_INSET
    want = {"top": (pad, 2, pad, inset), "bottom": (pad, inset, pad, 2),
            "left": (inset, pad, inset, pad), "right": (inset, pad, inset, pad)}[edge]
    assert (left, top, right, bottom) == want
    if not vertical(edge):
        # The islands sit side by side, one gap apart, the limits one taking the rest.
        assert lay["today"].x - lay["now"].maxx == g.PANEL_GAP == lay["limits"].x - lay["today"].maxx
        assert lay["limits"].maxx == lay["actions"].maxx
        # The header stays by the screen edge, as the menu-bar strip does on macOS.
        assert (lay["header"].y < lay["now"].y) == (edge == "top")


@pytest.mark.parametrize("edge", EDGES)
def test_live_art_is_concentric_with_the_ear(edge):
    along, across = mode_size(LIVE, 0, edge)
    r = shape_rect(edge, 1000, along, across, 2000, strip_depth(edge))
    art, end = g.live_layout(edge, r)
    assert art.w == art.h == NOTCH_THICK - 2 * g.LIVE_INSET
    left, top, right, bottom = gaps(r, art)
    if vertical(edge):
        assert (left, right, top) == (g.LIVE_INSET, g.LIVE_INSET, g.LIVE_FLARE + g.LIVE_INSET)
        assert end == r.maxy - g.LIVE_FLARE - g.LIVE_INSET
    else:
        assert (top, bottom, left) == (g.LIVE_INSET, g.LIVE_INSET, g.LIVE_FLARE + g.LIVE_INSET)
        assert end == r.maxx - g.LIVE_FLARE - g.LIVE_INSET
