import pytest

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
    one = mode_size(ALERT, 1, "top")
    three = mode_size(ALERT, 3, "top")
    assert one == (460, NOTCH_THICK + 10 + ALERT_ROW)
    assert three[1] - one[1] == 2 * ALERT_ROW
    assert mode_size(ALERT, 0, "top") == one  # never fewer than one row
    assert mode_size(LIMIT, 1, "top")[0] == 440
    along, across = mode_size(ALERT, 2, "right")
    assert along == 2 * ALERT_ROW + 20 and across > along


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
