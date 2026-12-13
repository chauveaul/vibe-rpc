"""Short human labels: agent names, clocks, "12s ago" and reset times."""

import time

AGENT_NAMES = {"claude": "Claude Code", "opencode": "OpenCode", "codex": "Codex", "copilot": "Copilot", "jcode": "jcode"}


def agent_name(source):
    return AGENT_NAMES.get(source, "Antigravity")


def turn_length(ms):
    s = int(ms // 1000)
    if s <= 0:
        return "done"
    if s < 60:
        return "%ds" % s
    if s < 3600:
        return "%dm %ds" % (s // 60, s % 60)
    return "%dh %dm" % (s // 3600, (s % 3600) // 60)


def is_today(t):
    return time.localtime(t)[:3] == time.localtime()[:3]


def resets_label(prefix, resets_at_ms, is_week):
    """When a usage window resets: "<prefix> · resets 14:00" for weekly
    windows (a weekday when it isn't today), "<prefix> · resets in 2h 14m"
    for the 5-hour one."""
    t = resets_at_ms / 1000.0
    if is_week:
        return "%s · resets %s" % (prefix, time.strftime("%H:%M" if is_today(t) else "%a", time.localtime(t)))
    s = max(0, int(t - time.time()))
    h, m = s // 3600, (s % 3600) // 60
    return "%s · resets in %s" % (prefix, "%dh %dm" % (h, m) if h > 0 else "%dm" % m)


def elapsed_label(start_ms, fallback, compact=False, now=None):
    """The session timer: "4:05", "1:23:45", or with compact (the narrow live
    ear) "1h23" past an hour. fallback when there's no session start."""
    if not start_ms or start_ms <= 0:
        return fallback
    now = time.time() if now is None else now
    s = max(0, int(now) - int(start_ms // 1000))
    h, m, sec = s // 3600, (s % 3600) // 60, s % 60
    if h > 0:
        return "%dh%02d" % (h, m) if compact else "%d:%02d:%02d" % (h, m, sec)
    return "%d:%02d" % (m, sec)


def reset_short(resets_at_ms, is_week, now=None):
    """A limit row's reset column: "2h14m", "38m", or the weekday a weekly
    window resets when that's more than a day away. "" when unknown."""
    if not resets_at_ms or resets_at_ms <= 0:
        return ""
    now = time.time() if now is None else now
    t = resets_at_ms / 1000.0
    if is_week and t - now > 86400:
        return time.strftime("%a", time.localtime(t))
    s = max(0, int(t - now))
    h, m = s // 3600, (s % 3600) // 60
    return "%dh%dm" % (h, m) if h > 0 else "%dm" % m


def since_label(ms):
    s = max(0, int(time.time()) - int(ms // 1000))
    if s < 60:
        return "%ds ago" % s
    if s < 3600:
        return "%dm ago" % (s // 60)
    return "%dh ago" % (s // 3600)
