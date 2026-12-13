import time

from vibenotch.alerts import (Banner, finished_banner, finished_banners, limit_agent_name, limit_reset_banner,
                              limit_reset_banners, limit_subtitle, limit_tier, limit_window_key, usage_limit_banners,
                              visible_alerts, window_subtitle, window_word)
from vibenotch.feed import all_limits, is_long_window, limits_from_usage
from vibenotch.labels import agent_name, turn_length

NOW_MS = 1_700_000_000_000


def never_front(pid, app):
    return False


# -- attention prompts ---------------------------------------------------------


def test_visible_alerts_skips_dismissed_front_and_malformed():
    feed = {"attention": [{"id": "a", "hostAppPid": 1}, {"id": "b", "hostAppPid": 2}, {"id": "c"},
                          {"text": "no id"}, "junk"]}
    dismissed = {"b", "gone"}
    shown = visible_alerts(feed, dismissed, lambda pid, app: pid == 1)
    assert [a["id"] for a in shown] == ["c"]
    assert dismissed == {"b"}  # "gone" was answered, so it's forgotten


def test_visible_alerts_without_feed():
    assert visible_alerts(None, set(), never_front) == []


# -- usage limits ----------------------------------------------------------------


def usage(pct, resets_at=NOW_MS + 3_600_000, source="statusline"):
    return {"claude": {"source": source, "session": {"pct": pct, "resetsAt": resets_at}}}


def test_limit_tier():
    assert [limit_tier(p) for p in (0, 89, 90, 94, 95, 99, 100, 130)] == [0, 0, 90, 90, 95, 95, 100, 100]


def test_usage_limit_banner_once_per_tier():
    tiers = {}
    added, changed = usage_limit_banners(usage(0.91), tiers, NOW_MS, expanded=False)
    assert changed and len(added) == 1
    b = added[0]
    assert b.title == "Claude 5h limit at 91%" and b.threshold == 90 and b.pct == 91 and b.kind == "limit"
    assert b.subtitle.startswith("5-hour window · resets in ")
    # Same tier again: nothing new.
    added, changed = usage_limit_banners(usage(0.93), tiers, NOW_MS, expanded=False)
    assert added == [] and not changed
    # Next tier: a new banner.
    added, _ = usage_limit_banners(usage(1.0), tiers, NOW_MS, expanded=False)
    assert [b.title for b in added] == ["Claude 5h limit reached"]


def test_usage_limit_needs_the_statusline_source():
    added, changed = usage_limit_banners(usage(0.99, source="setup"), {}, NOW_MS, expanded=False)
    assert added == [] and not changed


def test_usage_limit_while_expanded_records_without_banner():
    tiers = {}
    added, changed = usage_limit_banners(usage(0.96), tiers, NOW_MS, expanded=True)
    assert added == [] and changed and list(tiers.values()) == [95]


def test_usage_limit_tiers_expire_with_their_window():
    tiers = {"claude-5h:%d" % (NOW_MS - 1): 95, "claude-7d:%d" % (NOW_MS + 1): 90, "odd": 90}
    _, changed = usage_limit_banners({}, tiers, NOW_MS, expanded=False)
    assert changed and set(tiers) == {"claude-7d:%d" % (NOW_MS + 1), "odd"}


def test_antigravity_weekly_limit_uses_its_pool():
    u = {"antigravity": {"source": "statusline", "pool": "3p", "week": {"pct": 0.9, "resetsAt": 0}}}
    tiers = {}
    added, _ = usage_limit_banners(u, tiers, NOW_MS, expanded=False)
    assert [b.id for b in added] == ["agy-3p-7d:0:90"]
    assert added[0].title == "Antigravity weekly limit at 90%" and added[0].subtitle == "3P weekly"


def test_limit_subtitle_without_reset_time():
    assert limit_subtitle(None, False, 0) == "5-hour window"
    assert limit_subtitle("gemini", False, 0) == "Gemini pool"


# -- limit resets --------------------------------------------------------------------


def reset(window="5h", reset_at=NOW_MS, source="claude", id="1"):
    return {"id": id, "source": source, "window": window, "resetAt": reset_at}


def test_limit_reset_banner_once_per_reset():
    seen = {}
    added, changed = limit_reset_banners([reset()], seen, [], expanded=False, max_banners=3)
    assert changed and [(k, b.kind, b.title) for k, b in added] == [("claude-5h", "limitReset", "Claude 5h limit reset")]
    assert seen == {"claude-5h": NOW_MS}
    # The same reset (or one within two minutes of it) isn't announced again.
    added, changed = limit_reset_banners([reset(reset_at=NOW_MS + 60_000)], seen, [], False, 3)
    assert added == [] and not changed


def test_limit_reset_waits_for_a_free_slot():
    full = [Banner(str(i), "claude", "t", "s", kind="finished") for i in range(3)]
    seen = {}
    added, changed = limit_reset_banners([reset()], seen, full, False, 3)
    assert added == [] and not changed and seen == {}


def test_limit_reset_replaces_its_limit_banner_even_when_full():
    full = [Banner("claude-5h:%d:95" % NOW_MS, "claude", "t", "s"),
            Banner("x", "claude", "t", "s", kind="finished"), Banner("y", "claude", "t", "s", kind="finished")]
    added, _ = limit_reset_banners([reset()], {}, full, False, 3)
    assert len(added) == 1


def test_limit_reset_while_expanded_is_recorded_silently():
    seen = {}
    added, changed = limit_reset_banners([reset(window="7d", source="antigravity")], seen, [], True, 3)
    assert added == [] and changed and seen == {"agy-gemini-7d": NOW_MS}


def test_limit_window_key():
    assert limit_window_key("claude", "3p", "7d") == "claude-7d"
    assert limit_window_key("antigravity", None, "5h") == "agy-gemini-5h"


def test_limit_reset_banner_text():
    b = limit_reset_banner("r", "antigravity", "3p", "7d", 0, False)
    assert b.title == "Antigravity weekly limit reset" and b.subtitle == "3P weekly · ready to use" and b.badge == "0%"


# -- finished turns ----------------------------------------------------------------


def turn(id, at=NOW_MS - 1000, **kw):
    return dict(id=id, at=at, source="claude", project="vibe-rpc", turnMs=134000, **kw)


def test_finished_banner_for_recent_turns_only():
    added, seen = finished_banners([turn("a"), turn("old", at=NOW_MS - 20000), {"at": NOW_MS}], set(), NOW_MS,
                                   False, never_front)
    assert [b.id for b in added] == ["finished-a"]
    assert added[0].title == "Claude Code finished" and added[0].badge == "2m 14s" and added[0].lifetime == 6
    assert seen == {"a", "old"}
    # Each turn is only considered once.
    added, _ = finished_banners([turn("a")], seen, NOW_MS, False, never_front)
    assert added == []


def test_finished_skipped_when_expanded_or_in_front():
    added, seen = finished_banners([turn("a")], set(), NOW_MS, True, never_front)
    assert added == [] and seen == {"a"}
    added, _ = finished_banners([turn("b", hostAppPid=7)], set(), NOW_MS, False, lambda pid, app: pid == 7)
    assert added == []


def test_finished_seen_set_is_trimmed():
    seen = {str(i) for i in range(201)}
    _, seen = finished_banners([turn("a")], seen, NOW_MS, False, never_front)
    assert seen == {"a"}


def test_finished_banner_text():
    assert finished_banner("f", "codex", "", 0, False).subtitle == "Ready for your next prompt"
    assert agent_name("unknown") == "Antigravity"
    assert [turn_length(ms) for ms in (0, 5000, 134000, 3_700_000)] == ["done", "5s", "2m 14s", "1h 1m"]


def test_banner_born_now():
    before = time.monotonic()
    assert Banner("i", "claude", "t", "s").born >= before


# -- the feed's `limits` list --------------------------------------------------------

def lim(lid, agent, window, pct, resets=NOW_MS + 3_600_000, **kw):
    return dict(id=lid, agent=agent, window=window, label=lid, pct=pct, resetsAt=resets, **kw)


def test_all_limits_prefers_the_list_and_falls_back_to_usage():
    listed = [lim("codex-5h", "codex", "5h", 0.5), {"no": "id"}, "junk"]
    assert all_limits({"limits": listed, "usage": usage(0.9)}) == listed[:1]
    assert all_limits({"limits": [], "usage": usage(0.9)}) == []  # an empty list is an answer too
    rebuilt = all_limits({"usage": usage(0.9)})
    assert [(x["id"], x["agent"], x["window"], x["label"]) for x in rebuilt] == [("claude-5h", "claude", "5h",
                                                                                   "Claude 5h")]
    agy = {"antigravity": {"source": "statusline", "pool": "3p", "session": {"pct": 0.1}, "week": {"pct": 0.2}}}
    assert [x["id"] for x in limits_from_usage(agy)] == ["agy-3p-5h", "agy-3p-7d"]
    assert limits_from_usage({"claude": {"source": "setup", "session": {"pct": 1}}}) == []


def test_window_words_and_names():
    assert [window_word(w) for w in ("5h", "week", "7d", "month", "30d")] == ["5h", "weekly", "weekly", "monthly",
                                                                             "30d"]
    assert [is_long_window(w) for w in ("5h", "week", "7d", "month", "30d", "")] == [False, True, True, True, True,
                                                                                     False]
    assert [limit_agent_name(a) for a in ("claude", "codex", "copilot", "antigravity")] == [
        "Claude", "Codex", "Copilot", "Antigravity"]


def test_window_subtitle():
    assert window_subtitle(None, "5h", 0) == "5-hour window"
    assert window_subtitle(None, "month", 0) == "Monthly"
    assert window_subtitle(None, "30d", 0) == "30d window"
    assert window_subtitle("3p", "week", 0) == "3P weekly"
    assert window_subtitle("gemini", "5h", NOW_MS).startswith("Gemini pool · resets in ")
    now = NOW_MS / 1000
    far = time.localtime(now + 20 * 86400)
    assert window_subtitle(None, "month", (now + 20 * 86400) * 1000, now=now) == \
        "Monthly · resets %s %d" % (time.strftime("%b", far), far.tm_mday)


def test_limit_banners_from_the_list_cover_any_agent():
    tiers = {}
    limits = [lim("codex-week", "codex", "week", 0.96), lim("copilot-month", "copilot", "month", 0, noPct=True,
                                                            value="37 req"),
              lim("claude-5h", "claude", "5h", 0.5)]
    added, changed = usage_limit_banners({}, tiers, NOW_MS, False, limits=limits)
    assert changed and [b.id for b in added] == ["codex-week:%d:95" % (NOW_MS + 3_600_000)]
    assert added[0].title == "Codex weekly limit at 96%" and added[0].source == "codex"
    assert added[0].subtitle.startswith("Weekly · resets ")
    # The list replaces usage entirely: usage's Claude window at 91 % isn't read.
    assert usage_limit_banners(usage(0.91), {}, NOW_MS, False, limits=[]) == ([], False)
