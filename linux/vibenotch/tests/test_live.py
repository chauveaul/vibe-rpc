"""The live ear's pieces: the compact timer, the activity bars and the
"×N" count, plus the limits island's reset column."""

import time

import pytest

from vibenotch.feed import active_count, other_sessions
from vibenotch.labels import elapsed_label, reset_short
from vibenotch.spring import BARS_REST, bar_level, bars_style

NOW = 1_700_000_000.0


@pytest.mark.parametrize("seconds,compact,want", [
    (0, True, "0:00"),
    (65, True, "1:05"),
    (3599, True, "59:59"),
    (3600, True, "1h00"),
    (5000, True, "1h23"),  # ElapsedText(compact: true): "1h23" in the narrow ear
    (36000 + 59 * 60 + 59, True, "10h59"),
    (5000, False, "1:23:20"),  # elsewhere the full clock
])
def test_elapsed_label(seconds, compact, want):
    assert elapsed_label((NOW - seconds) * 1000, "fallback", compact=compact, now=NOW) == want


def test_elapsed_label_falls_back_without_a_start():
    assert elapsed_label(None, "3h 10m", compact=True) == "3h 10m"
    assert elapsed_label(0, "x") == "x"


def test_reset_short():
    assert reset_short(0, False) == ""
    assert reset_short((NOW + 2 * 3600 + 14 * 60 + 30) * 1000, False, now=NOW) == "2h14m"
    assert reset_short((NOW + 38 * 60) * 1000, False, now=NOW) == "38m"
    assert reset_short((NOW - 10) * 1000, False, now=NOW) == "0m"
    # Weekly windows more than a day away show the weekday.
    t = NOW + 3 * 86400
    assert reset_short(t * 1000, True, now=NOW) == time.strftime("%a", time.localtime(t))
    assert reset_short((NOW + 3600) * 1000, True, now=NOW) == "1h0m"


@pytest.mark.parametrize("status,style", [
    ("working", "busy"), ("trigger", "busy"), ("dual", "busy"), ("compacting", "busy"),
    ("thinking", "slow"), ("notification", "breathe"), ("idle", "still"), ("", "still"),
])
def test_bars_style(status, style):
    assert bars_style(status) == style


def test_bar_levels_stay_in_range_and_rest_when_still():
    for style in ("busy", "slow", "breathe"):
        for i in range(4):
            for k in range(200):
                assert 0 < bar_level(style, i, k * 0.037) <= 1
    assert [bar_level("still", i, 5.0) for i in range(4)] == list(BARS_REST)
    # Animations off: every style holds its resting shape.
    assert [bar_level("busy", i, 5.0, animate=False) for i in range(4)] == list(BARS_REST)
    assert bar_level("busy", 0, 0.1) != bar_level("busy", 0, 0.2)


def test_active_count():
    assert active_count(None) == 0
    assert active_count({"active": True}) == 1
    running = [{"status": "working"}, {"status": "thinking"}, {"status": "idle"}, {"status": "stale"}, "junk"]
    assert active_count({"active": True, "running": running}) == 2
    assert active_count({"active": False, "running": [{"status": "idle"}]}) == 0


def test_other_sessions_drop_the_one_on_the_card():
    f = {"source": "claude", "project": "a",
         "running": [{"source": "claude", "project": "a"}, {"source": "codex", "project": "a"},
                     {"source": "claude", "project": "a"}]}
    assert other_sessions(f) == [{"source": "codex", "project": "a"}, {"source": "claude", "project": "a"}]
    assert other_sessions(None) == []
