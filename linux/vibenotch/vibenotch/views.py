"""The views (Views.swift), drawn with cairo in window coordinates.

The look matches macOS: a black silhouette holding islands drawn like
noren's (and waybar themes'): a veil fill, a 1 px edge, 12 px corners, mono
numbers. Every colour comes from the Theme, so waybar's palette recolours the
notch. Where things go is worked out in geometry (alert_islands,
expanded_layout, live_layout) from the same constants as NotchMode.
"""

import math
import os
import time

from .drawing import (brand_mark, capsule, draw_text, fill_rounded, icon, layout, paint_surface_fit, rounded_rect,
                      stroke_rounded, text_size)
from .alerts import limit_agent_name, window_word
from .feed import active_count, all_limits, fget, is_long_window, other_sessions
from .geometry import (ACTION_BAR, ART_RADIUS, CONTROL_RADIUS, ISLAND_RADIUS, Rect, alert_islands, expanded_layout,
                       live_layout, vertical)
from .gtk import PangoCairo
from .labels import agent_name, elapsed_label, reset_short, resets_label, since_label
from .palette import BLACK, opacity
from .spring import bar_level, bars_style


class HitRegion:
    __slots__ = ("rect", "action", "tip", "key")

    def __init__(self, rect, action, tip=None, key=None):
        self.rect, self.action, self.tip, self.key = rect, action, tip, key


PAGES = (("grid", "Dashboard", "serve"), ("sliders", "Settings", "settings"), ("sparkles", "Wrapped", "wrapped"))


class UI:
    def __init__(self, ctl, cr, interactive):
        self.ctl, self.cr, self.interactive = ctl, cr, interactive
        self.feed = ctl.feed.feed
        self.edge = ctl.edge
        self.t = ctl.themes.theme

    def hit(self, rect, action, tip=None, key=None):
        if self.interactive:
            self.ctl.hits.append(HitRegion(rect, action, tip, key))

    def hovered(self, key):
        return self.interactive and key is not None and self.ctl.hover_key == key

    def _scale(self):
        return max(1, self.ctl.win.get_scale_factor())

    # -- building blocks ---------------------------------------------------------

    def island(self, r, title=None, padding=11.0, fill=None):
        """A noren-style island: veil fill, 1 px edge, 12 px corners. Returns
        where its content starts."""
        t = self.t
        fill_rounded(self.cr, r, ISLAND_RADIUS, fill or t.veil)
        stroke_rounded(self.cr, r, ISLAND_RADIUS, t.edge)
        y = r.y + padding
        if title:
            _, h = draw_text(self.cr, r.x + padding, y, title.upper(), 8.5, t.faint, "bold", mono=True, tracking=1.1)
            y += h + 7
        return y

    def chip(self, x, y, label, ic=None, tint=None):
        """A small rounded label: an icon and mono text on a faint fill. Returns its width."""
        t, cr = self.t, self.cr
        color = tint or t.fg_dim
        lo = layout(label, 9.5, "medium", mono=True)
        tw, th = text_size(lo)
        w = 6 + (8.5 + 4 if ic else 0) + tw + 6
        r = Rect(x, y, w, 18)
        fill_rounded(cr, r, 6, opacity(tint or t.fg, 0.14 if tint else 0.08))
        tx = x + 6
        if ic:
            icon(cr, ic, tx + 4.25, r.midy, 8.5, color)
            tx += 8.5 + 4
        cr.set_source_rgba(*color)
        cr.move_to(tx, r.y + (r.h - th) / 2)
        PangoCairo.show_layout(cr, lo)
        cr.new_path()
        return w

    def accent_bar(self, body, color):
        """The coloured bar on a banner's or alert's leading edge."""
        fill_rounded(self.cr, Rect(body.x + 6, body.y + 9, 3, body.h - 18), 1.5, color)
        return body.x + 6 + 3

    def status_art(self, r, corner):
        cr = self.cr
        cr.save()
        rounded_rect(cr, r, corner)
        cr.clip()
        cr.set_source_rgba(*self.t.veil)
        cr.paint()
        f = self.feed or {}
        art = None
        if f.get("gifPath"):
            art = self.ctl.loader.get(f["gifPath"], False)
        elif f.get("gifUrl"):
            art = self.ctl.loader.get(f["gifUrl"], True)
        surf = art.surface(r.w * self._scale()) if art else None
        if surf is not None:
            paint_surface_fit(cr, surf, r)
        else:
            icon(cr, "sparkles", r.midx, r.midy, min(r.w, r.h) * 0.45, self.t.fg_dim)
        cr.restore()

    def activity_bars(self, x, y, color, status, height=10.0):
        """Four bars in a 16k x height box at (x, y), k = height / 12."""
        k = height / 12
        style = bars_style(status)
        now = time.monotonic()
        animate = not self.ctl.reduce_motion
        for i in range(4):
            h = max(3.0, height * bar_level(style, i, now, animate))
            capsule(self.cr, Rect(x + i * 4.5 * k, y + (height - h) / 2, 2.5 * k, h))
            self.cr.set_source_rgba(*color)
            self.cr.fill()
        return 16 * k

    # -- live ears -----------------------------------------------------------------

    def live(self, r):
        cr, t = self.cr, self.t
        f = self.feed or {}
        status = f.get("status", "")
        art, end = live_layout(self.edge, r)
        self.status_art(art, ART_RADIUS)
        others = active_count(f) - 1
        if others > 0:
            # "×3" on the art's corner when several agents are busy.
            lo = layout("×%d" % (others + 1), 8, "bold", mono=True)
            tw, th = text_size(lo)
            b = Rect(art.maxx - (tw + 6) + 9, art.maxy - 11 + 3, tw + 6, 11)
            capsule(cr, b.grow(0.75))
            cr.set_source_rgba(*BLACK)
            cr.fill()
            capsule(cr, b)
            cr.set_source_rgba(*t.accent)
            cr.fill()
            cr.set_source_rgba(*t.on_accent)
            cr.move_to(b.x + 3, b.y + (b.h - th) / 2)
            PangoCairo.show_layout(cr, lo)
            cr.new_path()

        clock = elapsed_label(f.get("sessionStart"), fget(f, "today", "hours", default=""), compact=True)
        lo = layout(clock, 10.5, "semibold", mono=True)
        tw, th = text_size(lo)
        bars_w = 16 * 10 / 12.0
        length = bars_w + 4 + tw
        color = t.status_color(status)
        cr.save()
        if vertical(self.edge):
            # Side edges: bars and timer run along the edge, read bottom-up on
            # the left and top-down on the right.
            cr.translate(r.midx, end - length / 2)
            cr.rotate(-math.pi / 2 if self.edge == "left" else math.pi / 2)
            cr.translate(-length / 2, 0)
        else:
            cr.translate(end - length, r.midy)
        self.activity_bars(0, -5, color, status)
        cr.set_source_rgba(*t.fg)
        cr.move_to(bars_w + 4, -th / 2)
        PangoCairo.show_layout(cr, lo)
        cr.new_path()
        cr.restore()

    # -- expanded ----------------------------------------------------------------------

    def expanded(self, r):
        f = self.feed
        problem = self.ctl.feed.problem
        lay = expanded_layout(self.edge, r)
        self.header(lay["header"], f)
        if problem and f is None:
            # Where the islands and buttons would be.
            parts = [lay["now"], lay["limits"]] + (lay["pages"] if "pages" in lay else [lay["actions"]])
            area = parts[0]
            for p in parts[1:]:
                area = area.union(p)
            draw_text(self.cr, area.x, area.y, problem, 12, self.t.fg_dim, width=area.w, lines=4, align="center",
                      valign_h=area.h)
            return
        self.now_island(lay["now"], f)
        self.today_island(lay["today"], f)
        self.limits_island(lay["limits"], f)
        if "pages" in lay:
            self.side_actions(lay["pause"], lay["pages"], f)
        else:
            self.action_bar(lay["actions"], f)

    def header(self, r, f):
        t = self.t
        brand_mark(self.cr, r.x, r.y + (r.h - 18) / 2)
        tx = r.x + 18 + 7
        w, _ = draw_text(self.cr, tx, r.y, "vibe-rpc", 12, t.fg, "bold", valign_h=r.h)
        v = (f or {}).get("version")
        if v:
            draw_text(self.cr, tx + w + 7, r.y, "v" + v, 9.5, t.faint, mono=True, valign_h=r.h)
        self.status_pill(r, f)

    def status_pill(self, r, f):
        cr, t = self.cr, self.t
        status = (f or {}).get("status", "stale")
        if f is None:
            label = "Starting…"
        elif f.get("paused"):
            label = "Paused"
        elif not f.get("daemonUp"):
            label = "Daemon stopped"
        elif status == "dual":
            label = "Dual wielding"
        else:
            label = f.get("statusLabel") or status.capitalize()
        lo = layout(label, 11, "semibold", width=min(180, r.w - 150))
        tw, th = text_size(lo)
        pw, ph = 9 + 6 + 6 + tw + 9, 20
        pr = Rect(r.maxx - pw, r.y + (r.h - ph) / 2, pw, ph)
        capsule(cr, pr)
        cr.set_source_rgba(*t.veil)
        cr.fill()
        capsule(cr, pr.inset(0.5, 0.5))
        cr.set_source_rgba(*t.edge)
        cr.set_line_width(1)
        cr.stroke()
        dot = t.faint if (f or {}).get("paused") else t.status_color(status)
        cr.set_source_rgba(*dot)
        cr.arc(pr.x + 9 + 3, pr.midy, 3, 0, 2 * math.pi)
        cr.fill()
        cr.set_source_rgba(*t.fg_dim)
        cr.move_to(pr.x + 9 + 12, pr.y + (ph - th) / 2)
        PangoCairo.show_layout(cr, lo)
        cr.new_path()

    def now_island(self, r, f):
        """The live Discord card and the other running sessions."""
        cr, t = self.cr, self.t
        self.island(r, padding=10)
        f = f or {}
        active = bool(f.get("active")) and not f.get("paused")
        color = t.status_color(f.get("status", ""))
        art = Rect(r.x + 10, r.y + 10, 52, 52)
        self.status_art(art, 11)
        stroke_rounded(cr, art, 11, opacity(color, 0.9 if active else 0.2), 1.5)
        tx = art.maxx + 10
        tw = r.maxx - 10 - tx
        y = art.y
        _, h = draw_text(cr, tx, y, f.get("appName") or "vibe-rpc", 13, t.fg, "semibold", width=tw)
        y += h + 2
        if f.get("details"):
            _, h = draw_text(cr, tx, y, f["details"], 11.5, t.fg_dim, width=tw, lines=2)
            y += h + 2
        draw_text(cr, tx, y, f.get("state") or "", 10, t.faint, mono=True, width=tw)

        y = art.maxy + 7
        x = r.x + 10
        if active:
            if f.get("model"):
                x += self.chip(x, y, f["model"], "cpu") + 5
            if f.get("sessionStart"):
                self.chip(x, y, elapsed_label(f["sessionStart"], ""), "clock", tint=color)
        else:
            paused = bool(f.get("paused"))
            self.chip(x, y, "paused" if paused else "idle", "pause" if paused else "moon")

        others = other_sessions(f)
        y += 18 + 7
        if not others or y + 12 > r.maxy - 6:
            return
        x, right = r.x + 10, r.maxx - 10
        for s in others[:2]:
            paint_surface_fit(cr, self.ctl.logos.surface(s.get("source")), Rect(x, y, 12, 12))
            x += 16
            name = s.get("project") or agent_name(s.get("source"))
            w, _ = draw_text(cr, x, y, name, 9.5, t.fg_dim, mono=True, width=max(1, right - x), valign_h=12)
            x += w + 4
            if s.get("elapsed") and x < right:
                w, _ = draw_text(cr, x, y, s["elapsed"], 9.5, t.faint, mono=True, width=max(1, right - x),
                                 valign_h=12)
                x += w
            x += 8
            if x >= right:
                return
        if len(others) > 2 and x < right:
            draw_text(cr, x, y, "+%d" % (len(others) - 2), 9.5, t.faint, mono=True, valign_h=12)

    def today_island(self, r, f):
        cr, t = self.cr, self.t
        y = self.island(r, "Today")
        d = fget(f, "today") or {}
        x, w = r.x + 11, r.w - 22
        tokens = str(d.get("tokens", "0"))
        unit = layout("tok", 9.5, mono=True)
        uw, uh = text_size(unit)
        size = 23.0
        lo = layout(tokens, size, "bold", mono=True)
        while text_size(lo)[0] > w - uw - 4 and size > 14:
            size -= 1
            lo = layout(tokens, size, "bold", mono=True)
        tw, th = text_size(lo)
        cr.set_source_rgba(*t.fg)
        cr.move_to(x, y - 3)
        PangoCairo.show_layout(cr, lo)
        cr.new_path()
        # "tok" on the number's baseline.
        base = y - 3 + lo.get_baseline() / 1024.0
        cr.set_source_rgba(*t.faint)
        cr.move_to(x + tw + 4, base - unit.get_baseline() / 1024.0)
        PangoCairo.show_layout(cr, unit)
        cr.new_path()
        y += th - 3 + 4
        streak = int(d.get("streak") or 0)
        for ic, text, tint in (("clock", "%s · %s" % (d.get("hours", "0h"), d.get("cost", "$0")), None),
                               ("flame", "%d-day streak" % streak, t.orange if streak > 0 else None)):
            icon(cr, ic, x + 5.5, y + 6.5, 9, tint or t.faint)
            draw_text(cr, x + 16, y, text, 10, t.fg_dim, mono=True, width=w - 16, valign_h=13)
            y += 13 + 3
        goal = float(d.get("goalPct") or 0)
        if goal > 0 or d.get("goalLabel"):
            y = max(y + 4, r.maxy - 11 - 4) if vertical(self.edge) else y + 4
            track = Rect(x, y, w, 4)
            capsule(cr, track)
            cr.set_source_rgba(*t.veil2)
            cr.fill()
            capsule(cr, Rect(x, y, max(4, w * min(1, goal)), 4))
            cr.set_source_rgba(*(t.green if goal >= 1 else t.accent))
            cr.fill()
            self.hit(Rect(x, y - 4, w, 12), None, d.get("goalLabel") or "Daily goal")

    def limits_island(self, r, f):
        """Every recorded limit window, one row each: Claude Code's and
        Antigravity's plan limits, then any other agent's (Codex, Copilot...).
        Until Antigravity CLI's status line is on, its row is the rolling
        5-hour active time instead. Rows that don't fit become "+N more"."""
        y = self.island(r, "Limits")
        x, w = r.x + 11, r.w - 22
        u = fget(f, "usage") or {}
        lims = all_limits(f)
        claude = [x_ for x_ in lims if x_.get("agent") == "claude"]
        agy = [x_ for x_ in lims if x_.get("agent") == "antigravity"]
        others = [x_ for x_ in lims if x_.get("agent") not in ("claude", "antigravity")]
        rows = []  # (draw, args)
        if not claude:
            rows.append((self.limit_hint, (u.get("claude") or {}).get("source", "setup"), "Claude"))
        rows += [(self.limit_row, lim) for lim in claude]
        if not agy:
            a = u.get("antigravity") or {}
            rows.append((self.usage_row, "Agy 5h", a.get("pct", 0), 0, False, "Active time in the last 5h",
                         a.get("windowHours", "0h")))
            rows.append((self.limit_hint, a.get("source", "setup"), "Agy"))
        rows += [(self.limit_row, lim) for lim in agy + others]
        step = 14 + (3 if len(rows) > 4 else 5)
        fit = max(1, int((r.maxy - 11 - y + (step - 14)) // step))
        if len(rows) > fit:
            more = len(rows) - (fit - 1)
            rows = rows[:fit - 1]
            draw_text(self.cr, x, y + len(rows) * step, "+%d more · Dashboard" % more, 9, self.t.faint,
                      mono=True, width=w, valign_h=14)
            self.hit(Rect(x, y + len(rows) * step, w, 14), lambda: self.ctl.open_page("serve"), None, "limits-more")
        for i, (draw, *args) in enumerate(rows):
            draw(x, y + i * step, w, *args)

    def limit_row(self, x, y, w, lim):
        """One entry of the feed's limits list as a usage row."""
        agent = limit_agent_name(lim.get("agent") or "")
        pool = {"3p": " 3P", "gemini": " Gemini"}.get(lim.get("pool") or "", "")
        window = lim.get("window") or ""
        pct = None if lim.get("noPct") else float(lim.get("pct") or 0)
        self.usage_row(x, y, w, lim.get("label") or lim.get("id"), pct, int(lim.get("resetsAt") or 0),
                       is_long_window(window), "%s%s %s" % (agent, pool, window_word(window)), lim.get("value"))

    def usage_row(self, x, y, w, label, pct, resets, is_long, tip_prefix, value=None):
        cr, t = self.cr, self.t
        rh = 14
        draw_text(cr, x, y, label, 9.5, t.fg_dim, "medium", mono=True, width=56, valign_h=rh)
        if not value:
            value = "—" if pct is None else "%d%%" % int(round(pct * 100))
        bar = Rect(x + 56 + 6, y + (rh - 5) / 2, w - 56 - 6 - 6 - 32 - 6 - 34, 5)
        capsule(cr, bar)
        cr.set_source_rgba(*t.veil2)
        cr.fill()
        if pct is not None:
            fw = max(4 if pct > 0 else 0, bar.w * min(1, pct))
            if fw > 0:
                capsule(cr, Rect(bar.x, bar.y, fw, bar.h))
                cr.set_source_rgba(*t.meter_color(pct))
                cr.fill()
        draw_text(cr, bar.maxx + 6, y, value, 10, t.fg, "semibold", mono=True, width=32, align="right", valign_h=rh)
        draw_text(cr, x + w - 34, y, reset_short(resets, is_long), 9, t.faint, mono=True, width=34, align="right",
                  valign_h=rh)
        tip = resets_label(tip_prefix, resets, is_long) if resets else tip_prefix
        self.hit(Rect(x, y, w, rh), None, tip)

    def limit_hint(self, x, y, w, source, agent):
        """Stands in for an agent's bars until its limits can be read; a nudge towards Settings."""
        t = self.t
        text = {"waiting": "%s limits after its next reply" % agent,
                "other": "Custom %s status line in use" % agent}.get(source, "Turn on %s limits in Settings" % agent)
        key = "hint-%s" % agent
        color = t.fg_dim if self.hovered(key) and source != "waiting" else t.faint
        icon(self.cr, "hourglass" if source == "waiting" else "gauge", x + 4.5, y + 7, 9, color)
        draw_text(self.cr, x + 14, y, text, 10, color, width=w - 14, valign_h=14)
        if source != "waiting":
            self.hit(Rect(x, y, w, 14), lambda: self.ctl.open_page("settings"), None, key)

    def action_bar(self, r, f):
        paused = bool(fget(f, "paused"))
        x = r.x
        w = self.action_button(Rect(x, r.y, 0, r.h), "play" if paused else "pause", "Resume" if paused else "Pause 30m",
                               self.ctl.pause_toggle, prominent=paused, key="pause")
        x += w + 6
        until = fget(f, "pausedUntil")
        if paused and until:
            draw_text(self.cr, x, r.y, "until " + time.strftime("%H:%M", time.localtime(until / 1000.0)), 9.5,
                      self.t.faint, mono=True, valign_h=r.h)
        right = r.maxx
        for ic, label, page in reversed(PAGES):
            bw = self.button_width(label)
            self.action_button(Rect(right - bw, r.y, bw, r.h), ic, label, lambda p=page: self.ctl.open_page(p),
                               key=page)
            right -= bw + 6

    def side_actions(self, pause_r, pages, f):
        paused = bool(fget(f, "paused"))
        label = "Resume" if paused else "Pause 30m"
        until = fget(f, "pausedUntil")
        if paused and until:
            label += " (until %s)" % time.strftime("%H:%M", time.localtime(until / 1000.0))
        self.action_button(pause_r, "play" if paused else "pause", label, self.ctl.pause_toggle, prominent=paused,
                           key="pause", fill=True)
        for (ic, label, page), r in zip(PAGES, pages):
            self.action_button(r, ic, label, lambda p=page: self.ctl.open_page(p), key=page, fill=True)

    @staticmethod
    def button_width(label):
        return 10 + 9.5 + 5 + text_size(layout(label, 11, "semibold"))[0] + 10

    def action_button(self, r, ic, label, action, prominent=False, key=None, fill=False):
        """noren's module look: 8 px corners, veil, veil2 on hover; accent when prominent."""
        cr, t = self.cr, self.t
        lo = layout(label, 11, "semibold")
        tw, th = text_size(lo)
        w = r.w if (fill or r.w > 0) else self.button_width(label)
        br = Rect(r.x, r.y, w, r.h or ACTION_BAR)
        hover = self.hovered(key)
        fill_rounded(cr, br, CONTROL_RADIUS, t.accent if prominent else (t.veil2 if hover else t.veil))
        if not prominent:
            stroke_rounded(cr, br, CONTROL_RADIUS, t.edge if hover else opacity(t.edge, 0.6))
        fg = t.on_accent if prominent else (t.fg if hover else t.fg_dim)
        content_w = 9.5 + 5 + tw
        cx = br.x + (br.w - content_w) / 2
        icon(cr, ic, cx + 4.75, br.midy, 9.5, fg)
        cr.set_source_rgba(*fg)
        cr.move_to(cx + 9.5 + 5, br.y + (br.h - th) / 2)
        PangoCairo.show_layout(cr, lo)
        cr.new_path()
        self.hit(br, action, label, key)
        return w

    # -- attention alerts --------------------------------------------------------------

    def alert_stack(self, r):
        alerts = self.ctl.alerts
        for a, body in zip(alerts, alert_islands(self.edge, r, len(alerts))):
            self.alert_row(body, a)

    def alert_row(self, body, a):
        """Rows that drop out of the notch when an agent needs a permission or
        an answer. Clicking a row jumps to the agent's window; × dismisses it."""
        cr, t = self.cr, self.t
        key = "alert-%s" % a.get("id")
        hover = self.hovered(key)
        self.island(body, fill=t.veil2 if hover else t.veil)
        x = self.accent_bar(body, t.yellow) + 10
        logo = Rect(x, body.midy - 13, 26, 26)
        paint_surface_fit(cr, self.ctl.logos.surface(a.get("source")), logo)
        x = logo.maxx + 10

        close = Rect(body.maxx - 8 - 20, body.midy - 10, 20, 20)
        right = close.x - 8
        has_host = bool(a.get("hostApp")) or (a.get("hostAppPid") or 0) > 0
        if has_host:
            icon(cr, "arrow", right - 5, body.midy, 10, t.fg if hover else t.faint)
            right -= 10 + 10
        kind = "Question" if a.get("kind") == "question" else "Permission"
        lo = layout(kind, 9, "bold", mono=True)
        kw, kh = text_size(lo)
        chip = Rect(right - kw - 12, body.midy - 9, kw + 12, 18)
        fill_rounded(cr, chip, 6, opacity(t.yellow, 0.14))
        cr.set_source_rgba(*t.yellow)
        cr.move_to(chip.x + 6, chip.y + (chip.h - kh) / 2)
        PangoCairo.show_layout(cr, lo)
        cr.new_path()

        tw = chip.x - 10 - x
        _, h1 = draw_text(cr, x, body.y + 5, a.get("text") or "Needs your attention", 12, t.fg, "semibold", width=tw)
        parts = [agent_name(a.get("source"))]
        if a.get("project"):
            parts.append(a["project"])
        parts.append(since_label(a.get("since", 0)))
        draw_text(cr, x, body.y + 5 + h1 + 1, " · ".join(parts), 9.5, t.fg_dim, mono=True, width=tw)
        host = a.get("hostApp")
        tip = "Switch to " + os.path.splitext(os.path.basename(host))[0] if host else a.get("text")
        self.hit(Rect(body.x, body.y, close.x - 4 - body.x, body.h), lambda: self.ctl.focus_alert(a), tip, key)

        ckey = key + "-x"
        cr.arc(close.midx, close.midy, 10, 0, 2 * math.pi)
        cr.set_source_rgba(*(t.edge if self.hovered(ckey) else t.veil2))
        cr.fill()
        icon(cr, "xmark", close.midx, close.midy, 7, t.fg if self.hovered(ckey) else t.fg_dim)
        self.hit(close, lambda: self.ctl.dismiss_alert(a), "Dismiss", ckey)

    # -- banners (usage limits, resets, finished turns) -------------------------------

    def banner_stack(self, r):
        banners = self.ctl.banners
        for b, body in zip(banners, alert_islands(self.edge, r, len(banners))):
            self.banner_row(body, b)

    def banner_row(self, body, b):
        """A banner island: accent bar, agent logo, title + mono subtitle, a
        badge, and the remaining lifetime as a thin accent line along the bottom."""
        cr, t = self.cr, self.t
        accent = t.green if b.kind in ("finished", "limitReset") else t.limit_color(b.threshold)
        cr.save()
        rounded_rect(cr, body, ISLAND_RADIUS)
        cr.clip()
        cr.set_source_rgba(*t.veil)
        cr.paint()
        remaining = 1.0 if b.preview else max(0.0, 1 - (time.monotonic() - b.born) / b.lifetime)
        cr.rectangle(body.x, body.maxy - 2, body.w * remaining, 2)
        cr.set_source_rgba(*opacity(accent, 0.7))
        cr.fill()
        cr.restore()
        stroke_rounded(cr, body, ISLAND_RADIUS, t.edge)

        x = self.accent_bar(body, accent) + 10
        logo = Rect(x, body.midy - 13, 26, 26)
        paint_surface_fit(cr, self.ctl.logos.surface(b.source), logo)
        # Badge: "95%", "2m 14s" or "0%" with an icon.
        label = "%d%%" % b.pct if b.kind == "limit" else b.badge
        lo = layout(label, 10.5, "bold", mono=True)
        lw, lh = text_size(lo)
        has_icon = b.kind in ("finished", "limitReset")
        bw = 8 + (9 + 4 if has_icon else 0) + lw + 8
        badge = Rect(body.maxx - 10 - bw, body.midy - 10, bw, 20)
        fill_rounded(cr, badge, 6, opacity(accent, 0.14))
        bx = badge.x + 8
        if has_icon:
            icon(cr, "check" if b.kind == "finished" else "reset", bx + 4.5, badge.midy, 9, accent)
            bx += 9 + 4
        cr.set_source_rgba(*accent)
        cr.move_to(bx, badge.y + (badge.h - lh) / 2)
        PangoCairo.show_layout(cr, lo)
        cr.new_path()
        tx = logo.maxx + 10
        tw = badge.x - 10 - tx
        _, h1 = draw_text(cr, tx, body.y + 5, b.title, 12, t.fg, "semibold", width=tw)
        draw_text(cr, tx, body.y + 5 + h1 + 1, b.subtitle, 9.5, t.fg_dim, mono=True, width=tw)
