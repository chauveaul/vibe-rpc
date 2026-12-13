"""The notch feed's contract: the golden feeds Go writes from server.NotchFeed
(testdata/notchfeed at the repo root, see
internal/server/notchfeed_golden_test.go) go through the same decoder and
alert rules the panel uses, so a Go change that renames a key fails here."""

import json
import os

import pytest

from vibenotch.alerts import finished_banners, limit_reset_banners, usage_limit_banners, visible_alerts
from vibenotch.feed import LineDecoder, fget

FIXTURES = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "..", "..", "testdata", "notchfeed")
NOW_MS = 1780324200000  # the fixtures' fixed "now"


def load(name):
    """Decodes a fixture the way FeedClient does: one compact line through
    LineDecoder."""
    with open(os.path.join(FIXTURES, name), encoding="utf-8") as fh:
        line = json.dumps(json.load(fh), ensure_ascii=False).encode() + b"\n"
    out = LineDecoder().push(line)
    assert len(out) == 1
    return out[0]


def not_front(pid, app):
    return False


@pytest.mark.parametrize("name", sorted(n for n in os.listdir(FIXTURES) if n.endswith(".json")))
def test_every_fixture_decodes(name):
    f = load(name)
    assert isinstance(f.get("status"), str)
    assert isinstance(fget(f, "today", "hours"), str)
    assert isinstance(fget(f, "usage", "claude", "source"), str)
    assert isinstance(f.get("attention"), list)


def test_fixture_set():
    assert {"minimal.json", "full.json", "legacy.json"} <= set(os.listdir(FIXTURES))


def test_minimal():
    f = load("minimal.json")
    assert f["enabled"] is True and f["daemonUp"] is False and f["active"] is False
    assert f["status"] == "idle"
    assert (f["edge"], f["offset"], f["theme"]) == ("top", 0.5, "auto")
    assert "pausedUntil" not in f and "sessionStart" not in f and "gifPath" not in f
    assert fget(f, "today", "hours") == "0h" and fget(f, "today", "goalLabel") is None
    assert fget(f, "usage", "claude", "source") == "setup"
    assert fget(f, "usage", "claude", "session") is None
    assert fget(f, "usage", "antigravity", "windowHours") == "0h"
    assert f["running"] == [] and f["attention"] == [] and f["finished"] == [] and f["limitResets"] == []
    assert usage_limit_banners(f["usage"], {}, NOW_MS, False) == ([], False)


def test_full():
    f = load("full.json")
    assert f["version"] == "2.11.2"
    assert f["enabled"] and f["daemonUp"] and f["active"] and f["antigravity"] and f["claude"]
    assert f["paused"] is True and f["pausedUntil"] == 1780326900000
    assert (f["edge"], f["offset"], f["theme"]) == ("left", 0.25, "mono")
    assert (f["status"], f["statusLabel"], f["source"], f["model"], f["project"]) == \
        ("working", "Editing main.go", "claude", "Opus 4.5", "demo-app")
    assert (f["appName"], f["details"], f["state"]) == ("Claude Code", "Editing main.go", "demo-app · Opus 4.5")
    assert f["sessionStart"] == 1780321680000
    assert f["gifPath"] == "/tmp/vibe-rpc-fixture/gifs/working.gif"
    assert f["gifUrl"] == "https://example.com/vibe-rpc/working.gif"

    assert f["today"] == {"hours": "3.2h", "activeMs": 11520000, "prompts": 42, "tokens": "1.2M", "cost": "$4.20",
                          "streak": 9, "goalLabel": "3.2h / 4h · 80%", "goalPct": 0.8, "dualHours": "0.5h"}
    assert [(s["source"], s["project"], s["status"], s.get("doing"), s.get("elapsed"), s["onDiscord"])
            for s in f["running"]] == [("claude", "demo-app", "working", "Editing main.go", "42m", True),
                                       ("antigravity", "sample-api", "thinking", None, "7m", False)]

    u = f["usage"]
    assert fget(u, "claude", "source") == "statusline"
    assert fget(u, "claude", "session") == {"pct": 0.42, "resetsAt": 1780331400000}
    assert fget(u, "claude", "week") == {"pct": 0.91, "resetsAt": 1780583400000}
    assert fget(u, "claude", "updatedAt") == 1780324140000
    assert fget(u, "antigravity", "pool") == "gemini"
    assert fget(u, "antigravity", "session") == {"pct": 0.15, "resetsAt": 1780335000000}
    assert fget(u, "antigravity", "week", "resetsAt") == 1780756200000
    assert (fget(u, "antigravity", "windowActiveMs"), fget(u, "antigravity", "windowHours"),
            fget(u, "antigravity", "pct")) == (5400000, "1.5h", 0.3)
    # The weekly Claude window at 91 % is the only one past a warning tier.
    tiers = {}
    banners, changed = usage_limit_banners(u, tiers, NOW_MS, False)
    assert changed and [b.id for b in banners] == ["claude-7d:1780583400000:90"]
    assert banners[0].title == "Claude weekly limit at 91%"

    alerts = visible_alerts(f, set(), not_front)
    assert [(a["id"], a["kind"], a["since"], a.get("hostApp"), a.get("hostAppPid")) for a in alerts] == [
        ("sess-a1:1780324170000", "permission", 1780324170000, "/Applications/Terminal.app", 4242),
        ("sess-b2:1780324110000", "question", 1780324110000, None, None),
    ]
    assert alerts[0]["text"] == "Run go test ./..." and alerts[1]["project"] == "sample-api"

    done, _seen = finished_banners(f["finished"], set(), NOW_MS, False, not_front)
    assert [(b.id, b.title, b.badge) for b in done] == [("finished-sess-c3:1780324195000", "Codex finished", "1m 35s")]
    assert done[0].subtitle == "demo-app · ready for your next prompt"
    assert f["finished"][0]["hostAppPid"] == 4243

    resets, _ = limit_reset_banners(f["limitResets"], {}, [], False, 3)
    assert [(key, b.id, b.title) for key, b in resets] == [
        ("claude-5h", "reset-claude-5h:1780323600", "Claude 5h limit reset"),
        ("agy-gemini-7d", "reset-agy-gemini-7d:1780320600", "Antigravity weekly limit reset"),
    ]
    assert [r["prevPct"] for r in f["limitResets"]] == [87, 64]


def test_legacy():
    """A v2.2.0 daemon: no edge, offset, theme, finished or limitResets."""
    f = load("legacy.json")
    assert f["version"] == "2.2.0"
    for key in ("edge", "offset", "theme", "finished", "limitResets"):
        assert key not in f
    # The controller's fallbacks for a feed without them.
    assert (f.get("edge") or "top", float(f.get("offset", 0.5))) == ("top", 0.5)
    assert (fget(f, "limitResets") or []) == [] and (fget(f, "finished") or []) == []
    assert f["status"] == "working" and f["active"] is True and f["sessionStart"] == 1780321680000
    assert fget(f, "today", "prompts") == 42 and fget(f, "today", "goalLabel") is None
    assert fget(f, "usage", "claude", "session", "pct") == 0.42
    assert fget(f, "usage", "antigravity", "source") == "setup"
    assert fget(f, "usage", "antigravity", "session") is None
    assert [a["id"] for a in visible_alerts(f, set(), not_front)] == ["sess-a1:1780324170000"]
