"""What to show as prompts and banners (NotchController.swift).

Plain functions over the feed, so the rules can be tested without a window:
the controller calls them, then handles timers and redraws.
"""

import time

from .feed import fget
from .labels import agent_name, is_today, resets_label, turn_length


class Banner:
    """A transient banner: a usage limit, a limit reset or a finished turn
    (LimitAlert in NotchController.swift)."""

    def __init__(self, id, source, title, subtitle, threshold=0, pct=0, preview=False, kind="limit",
                 badge="", lifetime=10.0):
        self.id, self.source, self.title, self.subtitle = id, source, title, subtitle
        self.threshold, self.pct, self.preview = threshold, pct, preview
        self.kind, self.badge, self.lifetime = kind, badge, lifetime
        self.born = time.monotonic()


def limit_window_key(source, pool, window):
    if source == "claude":
        return "claude-%s" % window
    return "agy-%s-%s" % (pool or "gemini", window)


def limit_subtitle(pool, is_week, resets_at):
    if pool:
        name = "3P" if pool == "3p" else "Gemini"
        prefix = "%s weekly" % name if is_week else "%s pool" % name
    else:
        prefix = "Weekly" if is_week else "5-hour window"
    if resets_at <= 0:
        return prefix
    return resets_label(prefix, resets_at, is_week)


def limit_reset_subtitle(source, pool, window, reset_at_ms):
    is_week = window == "7d"
    if source != "claude" and pool:
        name = "3P" if pool == "3p" else "Gemini"
        prefix = "%s weekly" % name if is_week else "%s pool" % name
    else:
        prefix = "Weekly window" if is_week else "5-hour window"
    if reset_at_ms <= 0 or time.time() - reset_at_ms / 1000.0 < 120:
        return "%s · ready to use" % prefix
    t = reset_at_ms / 1000.0
    return "%s · reset %s" % (prefix, time.strftime("%H:%M" if is_today(t) else "%a %H:%M", time.localtime(t)))


def limit_reset_banner(id, source, pool, window, reset_at_ms, preview):
    agent = "Claude" if source == "claude" else "Antigravity"
    win = "weekly" if window == "7d" else "5h"
    return Banner(id, source, "%s %s limit reset" % (agent, win),
                  limit_reset_subtitle(source, pool, window, reset_at_ms),
                  preview=preview, kind="limitReset", badge="0%", lifetime=10)


def finished_banner(id, source, project, turn_ms, preview):
    sub = "%s · ready for your next prompt" % project if project else "Ready for your next prompt"
    return Banner(id, source, "%s finished" % agent_name(source), sub, preview=preview, kind="finished",
                  badge=turn_length(turn_ms), lifetime=6)


# ---------------------------------------------------------------------------
# Rules
# ---------------------------------------------------------------------------


def visible_alerts(feed, dismissed, is_front_app):
    """The attention prompts worth showing: not dismissed, and not from the
    app that's already in front. Forgets dismissals of answered prompts
    (dismissed is updated in place)."""
    f = feed or {}
    incoming = [a for a in (f.get("attention") or []) if isinstance(a, dict) and a.get("id")]
    ids = {a["id"] for a in incoming}
    dismissed &= ids  # forget answered prompts
    return [a for a in incoming if a["id"] not in dismissed
            and not is_front_app(a.get("hostAppPid"), a.get("hostApp"))]


def limit_tier(pct):
    """The warning tier a usage percentage has reached: 90, 95, 100 or 0."""
    return 100 if pct >= 100 else 95 if pct >= 95 else 90 if pct >= 90 else 0


def usage_limit_banners(usage, notified_tiers, now_ms, expanded):
    """Banners for usage windows that crossed 90, 95 or 100 % since the last
    warning. notified_tiers maps "<window>:<resetsAt>" to the highest tier
    already shown in that cycle; it's updated in place, and the second value
    returned says whether it changed (so it can be saved). While the panel is
    open the tiers are recorded but no banner is made: the Usage card shows it."""
    changed = False
    for key in list(notified_tiers):
        try:
            reset_ms = int(key.rsplit(":", 1)[-1])
        except ValueError:
            continue
        if 0 < reset_ms <= now_ms:
            del notified_tiers[key]
            changed = True
    cands = []
    if fget(usage, "claude", "source") == "statusline":
        for win, wk in (("session", "5h"), ("week", "7d")):
            w = fget(usage, "claude", win)
            if w:
                cands.append(("claude-%s" % wk, "claude", None, wk == "7d", w))
    if fget(usage, "antigravity", "source") == "statusline":
        pool = fget(usage, "antigravity", "pool") or "gemini"
        for win, wk in (("session", "5h"), ("week", "7d")):
            w = fget(usage, "antigravity", win)
            if w:
                cands.append(("agy-%s-%s" % (pool, wk), "antigravity", pool, wk == "7d", w))
    added = []
    for key, source, pool, is_week, w in cands:
        pct = int(round(float(w.get("pct", 0)) * 100))
        resets_at = int(w.get("resetsAt", 0) or 0)
        cycle = "%s:%d" % (key, resets_at)
        if pct < 85 and resets_at == 0 and cycle in notified_tiers:
            del notified_tiers[cycle]
            changed = True
        threshold = limit_tier(pct)
        if not threshold or threshold <= notified_tiers.get(cycle, 0):
            continue
        notified_tiers[cycle] = threshold
        changed = True
        if expanded:
            continue  # already looking at the Usage card
        agent = "Claude" if source == "claude" else "Antigravity"
        label = "weekly" if is_week else "5h"
        title = "%s %s limit reached" % (agent, label) if threshold >= 100 \
            else "%s %s limit at %d%%" % (agent, label, pct)
        added.append(Banner("%s:%d" % (cycle, threshold), source, title,
                            limit_subtitle(pool, is_week, resets_at), threshold=threshold, pct=pct))
    return added, changed


def limit_reset_banners(resets, notified_resets, banners, expanded, max_banners):
    """Banners for usage windows that reset since the last one was shown.
    notified_resets maps a window key to the resetAt last announced; it's
    updated in place. A reset takes the place of that window's limit banner
    or a free slot, and otherwise waits for one. Returns ([(window key,
    banner)], changed)."""
    changed = False
    added = []
    slots = max(0, max_banners - len(banners))
    for r in resets:
        key = limit_window_key(r.get("source"), r.get("pool"), r.get("window"))
        reset_at = int(r.get("resetAt", 0) or 0)
        prev = notified_resets.get(key, 0)
        if reset_at <= prev or abs(reset_at - prev) <= 120000:
            continue
        if expanded:
            notified_resets[key] = reset_at
            changed = True
            continue
        replaces = any(b.kind == "limit" and b.id.startswith(key + ":") for b in banners)
        if not replaces and slots <= 0:
            continue  # waits for a free slot
        if not replaces:
            slots -= 1
        notified_resets[key] = reset_at
        changed = True
        added.append((key, limit_reset_banner("reset-%s" % r.get("id"), r.get("source"), r.get("pool"),
                                              r.get("window"), reset_at, False)))
    return added, changed


def finished_banners(finished, seen, now_ms, expanded, is_front_app):
    """Banners saying an agent finished, for turns that ended in the last
    20 seconds, unless the panel is open or the agent's app is in front.
    Each turn is considered once; seen remembers them. Returns (banners,
    seen), where seen may be a new, trimmed set."""
    added = []
    for f in finished:
        fid = f.get("id")
        if not fid or fid in seen:
            continue
        seen.add(fid)
        if now_ms - int(f.get("at", 0)) >= 20000 or expanded:
            continue
        if is_front_app(f.get("hostAppPid"), f.get("hostApp")):
            continue
        added.append(finished_banner("finished-%s" % fid, f.get("source"), f.get("project") or "",
                                     int(f.get("turnMs", 0) or 0), False))
    if len(seen) > 200:
        seen = {f.get("id") for f in finished}
    return added, seen
