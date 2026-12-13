"""The views (Views.swift), drawn with cairo in window coordinates."""

import math
import os
import time

from .drawing import (brand_mark, capsule, draw_text, fill_rounded, icon, layout, paint_surface_fit, rounded_rect,
                      stroke_rounded, text_size)
from .feed import fget
from .geometry import ALERT_ROW, ALERT_ROWS_W, NOTCH_THICK, Rect, vertical
from .gtk import PangoCairo, cairo
from .labels import agent_name, elapsed_label, resets_label, since_label
from .theme import Palette, gray, with_alpha


class HitRegion:
    __slots__ = ("rect", "action", "tip", "key")

    def __init__(self, rect, action, tip=None, key=None):
        self.rect, self.action, self.tip, self.key = rect, action, tip, key


class UI:
    def __init__(self, ctl, cr, interactive):
        self.ctl, self.cr, self.interactive = ctl, cr, interactive
        self.feed = ctl.feed.feed
        self.edge = ctl.edge

    def hit(self, rect, action, tip=None, key=None):
        if self.interactive:
            self.ctl.hits.append(HitRegion(rect, action, tip, key))

    def hovered(self, key):
        return self.interactive and key is not None and self.ctl.hover_key == key

    # -- status art, pulse dot ----------------------------------------------------

    def status_art(self, r, corner):
        cr = self.cr
        cr.save()
        rounded_rect(cr, r, corner)
        cr.clip()
        cr.set_source_rgba(1, 1, 1, 0.05)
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
            icon(cr, "sparkles", r.midx, r.midy, min(r.w, r.h) * 0.45, Palette.mute)
        cr.restore()

    def _scale(self):
        return max(1, self.ctl.win.get_scale_factor())

    def pulse_dot(self, cx, cy, color):
        cr = self.cr
        phase = (math.sin(time.monotonic() * math.pi / 0.9) + 1) / 2  # 0.9s ease, autoreversing
        a = 0.55 + 0.45 * phase
        glow = 1 + 3 * phase
        g = cairo.RadialGradient(cx, cy, 0, cx, cy, 3 + glow * 1.6)
        g.add_color_stop_rgba(0, color[0], color[1], color[2], 0.8 * a)
        g.add_color_stop_rgba(1, color[0], color[1], color[2], 0)
        cr.set_source(g)
        cr.arc(cx, cy, 3 + glow * 1.6, 0, 2 * math.pi)
        cr.fill()
        cr.set_source_rgba(color[0], color[1], color[2], a)
        cr.arc(cx, cy, 3, 0, 2 * math.pi)
        cr.fill()

    # -- live ears -----------------------------------------------------------------

    def live(self, r):
        cr = self.cr
        f = self.feed or {}
        clock = elapsed_label(f.get("sessionStart"), fget(f, "today", "hours", default=""))
        color = Palette.status_color(f.get("status", ""))
        if not vertical(self.edge):
            art = NOTCH_THICK - 10
            self.status_art(Rect(r.x + 12, r.y + (r.h - art) / 2, art, art), 6)
            lo = layout(clock, 11, "semibold", mono=True)
            tw, th = text_size(lo)
            tx = r.maxx - 14 - tw
            draw_text(cr, tx, r.y, clock, 11, Palette.text, "semibold", mono=True, valign_h=r.h)
            self.pulse_dot(tx - 6 - 3, r.midy, color)
            return
        # Side edges: the art in the top ear, the clock running along the edge in the bottom one.
        art = NOTCH_THICK - 10
        self.status_art(Rect(r.x + (r.w - art) / 2, r.y + 12, art, art), 6)
        lo = layout(clock, 11, "semibold", mono=True)
        tw, th = text_size(lo)
        cx = r.midx
        cy = r.maxy - 14 - tw / 2
        cr.save()
        cr.translate(cx, cy)
        cr.rotate(-math.pi / 2 if self.edge == "left" else math.pi / 2)
        cr.set_source_rgba(*Palette.text)
        cr.move_to(-tw / 2, -th / 2)
        PangoCairo.show_layout(cr, lo)
        cr.new_path()
        cr.restore()
        self.pulse_dot(cx, cy - tw / 2 - 9, color)

    # -- expanded ----------------------------------------------------------------------

    def expanded(self, r):
        f = self.feed
        problem = self.ctl.feed.problem
        if vertical(self.edge):
            self.expanded_vertical(r, f, problem)
            return
        cr = self.cr
        y = r.y + (14 if self.edge == "bottom" else 4)
        header_h = max(NOTCH_THICK - 6, 20)
        self.header(Rect(r.x + 30, y, r.w - 60, header_h), f)
        y += header_h + 10
        if problem and f is None:
            draw_text(cr, r.x + 30, y, problem, 12, Palette.soft, width=r.w - 60, lines=3, align="center",
                      valign_h=r.maxy - y - 20)
            return
        x = r.x + 26
        self.discord_card(Rect(x, y, 232, 118), f)
        self.today_card(Rect(x + 242, y, 146, 118), f)
        self.usage_card(Rect(x + 242 + 156, y, r.maxx - 26 - (x + 398), 118), f)
        y += 118 + 10
        self.action_bar(Rect(r.x + 26, y, r.w - 52, 26), f)

    def expanded_vertical(self, r, f, problem):
        cr = self.cr
        x, w = r.x + 16, r.w - 32
        y = r.y + 24  # clear of the flares at both ends
        self.header(Rect(x, y, w, 26), f)
        y += 26 + 10
        if problem and f is None:
            draw_text(cr, x, y, problem, 12, Palette.soft, width=w, lines=4, align="center",
                      valign_h=r.maxy - y - 40)
            return
        self.discord_card(Rect(x, y, w, 104), f)
        y += 104 + 10
        self.today_card(Rect(x, y, w, 110), f)
        y += 110 + 10
        self.usage_card(Rect(x, y, w, 112), f)
        y += 112 + 12
        paused = bool(fget(f, "paused"))
        label = "Resume" if paused else "Pause 30m"
        until = fget(f, "pausedUntil")
        if paused and until:
            label += " (paused until %s)" % time.strftime("%H:%M", time.localtime(until / 1000.0))
        self.action_button(Rect(x, y, w, 26), "play" if paused else "pause", label,
                           self.ctl.pause_toggle, prominent=paused, key="pause", fill=True)
        y += 26 + 8
        third = (w - 16) / 3
        for i, (ic, label, page) in enumerate((("grid", "Dashboard", "serve"), ("sliders", "Settings", "settings"),
                                               ("sparkles", "Wrapped", "wrapped"))):
            self.action_button(Rect(x + i * (third + 8), y, third, 26), ic, label,
                               lambda p=page: self.ctl.open_page(p), key=page, fill=True)

    def header(self, r, f):
        cr = self.cr
        brand_mark(cr, r.x, r.y + (r.h - 18) / 2)
        tx = r.x + 18 + 7
        w, _ = draw_text(cr, tx, r.y, "vibe-rpc", 12, Palette.text, "bold", valign_h=r.h)
        v = (f or {}).get("version")
        if v:
            draw_text(cr, tx + w + 7, r.y + 1, "v" + v, 10, Palette.faint, mono=True, valign_h=r.h)
        self.status_pill(r, f)

    def status_pill(self, r, f):
        cr = self.cr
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
        pw, ph = tw + 9 * 2 + 12, 20
        pr = Rect(r.maxx - pw, r.y + (r.h - ph) / 2, pw, ph)
        capsule(cr, pr)
        cr.set_source_rgba(1, 1, 1, 0.07)
        cr.fill()
        dot = Palette.faint if (f or {}).get("paused") else Palette.status_color(status)
        cr.set_source_rgba(*dot)
        cr.arc(pr.x + 9 + 3, pr.midy, 3, 0, 2 * math.pi)
        cr.fill()
        cr.set_source_rgba(*Palette.soft)
        cr.move_to(pr.x + 9 + 12, pr.y + (ph - th) / 2)
        PangoCairo.show_layout(cr, lo)
        cr.new_path()

    def card(self, r, title):
        fill_rounded(self.cr, r, 14, Palette.card)
        stroke_rounded(self.cr, r, 14, Palette.border)
        draw_text(self.cr, r.x + 11, r.y + 11, title.upper(), 9, Palette.faint, "bold", mono=True, tracking=1.2)
        return r.y + 11 + 12 + 6  # content top

    def discord_card(self, r, f):
        cr = self.cr
        y = self.card(r, "On Discord")
        f = f or {}
        self.status_art(Rect(r.x + 11, y, 58, 58), 12)
        tx = r.x + 11 + 58 + 10
        tw = r.maxx - 11 - tx
        _, h = draw_text(cr, tx, y, f.get("appName") or "vibe-rpc", 13, Palette.text, "bold", width=tw)
        yy = y + h + 2
        _, h = draw_text(cr, tx, yy, f.get("details") or "", 11.5, Palette.soft, width=tw, lines=2)
        yy += h + 2 if f.get("details") else 0
        _, h = draw_text(cr, tx, yy, f.get("state") or "", 10.5, Palette.mute, mono=True, width=tw)
        yy += h + 3
        if f.get("active") and f.get("sessionStart"):
            line = "%s · %s" % (f.get("model") or "", elapsed_label(f.get("sessionStart"), ""))
            draw_text(cr, tx, yy, line.strip(" ·"), 10, Palette.faint, "medium", mono=True, width=tw)

    def today_card(self, r, f):
        cr = self.cr
        y = self.card(r, "Today")
        t = fget(f, "today") or {}
        x, w = r.x + 11, r.w - 22
        tokens = t.get("tokens", "0")
        size = 26.0
        lo = layout(tokens, size, "heavy")
        while text_size(lo)[0] > w and size > 16:
            size -= 1
            lo = layout(tokens, size, "heavy")
        tw, th = text_size(lo)
        g = cairo.LinearGradient(0, y, 0, y + th)
        g.add_color_stop_rgb(0, 1, 1, 1)
        g.add_color_stop_rgb(1, 0.72, 0.72, 0.72)
        cr.move_to(x, y - 2)
        PangoCairo.layout_path(cr, lo)
        cr.set_source(g)
        cr.fill()
        y += th
        _, h = draw_text(cr, x, y, "tokens · %s coding" % t.get("hours", "0h"), 10.5, Palette.mute, mono=True, width=w)
        y += h + 6
        goal = float(t.get("goalPct") or 0)
        if goal > 0 or t.get("goalLabel"):
            track = Rect(x, y + 2, w, 4)
            capsule(cr, track)
            cr.set_source_rgba(1, 1, 1, 0.08)
            cr.fill()
            capsule(cr, Rect(x, y + 2, max(4, w * min(1, goal)), 4))
            cr.set_source_rgba(1, 1, 1, 0.85)
            cr.fill()
        else:
            draw_text(cr, x, y, "%s · %d-day streak" % (t.get("cost", "$0"), int(t.get("streak") or 0)), 10,
                      Palette.faint, mono=True, width=w)

    def usage_card(self, r, f):
        y = self.card(r, "Usage")
        u = fget(f, "usage") or {}
        x, w = r.x + 11, r.w - 22
        c = u.get("claude") or {}
        a = u.get("antigravity") or {}
        pool = "3P" if a.get("pool") == "3p" else "Gemini"
        if c.get("source", "setup") == "statusline":
            self.usage_row(x, y, w, "Claude 5h", c.get("session"), tip=self.reset_tip(c.get("session"), False, "Claude 5h"))
            y += 19
            self.usage_row(x, y, w, "Claude 7d", c.get("week"), tip=self.reset_tip(c.get("week"), True, "Claude 7d"))
            y += 19
        else:
            y += self.hint(x, y, w, c.get("source", "setup"), claude=True) + 6
        tint = gray(0.74)
        if a.get("source", "setup") == "statusline":
            self.usage_row(x, y, w, "Agy 5h", a.get("session"), tint=tint,
                           tip=self.reset_tip(a.get("session"), False, "Antigravity %s 5h" % pool))
            y += 19
            self.usage_row(x, y, w, "Agy 7d", a.get("week"), tint=tint,
                           tip=self.reset_tip(a.get("week"), True, "Antigravity %s 7d" % pool))
        else:
            self.usage_row(x, y, w, "Agy 5h", {"pct": a.get("pct", 0)}, value=a.get("windowHours", "0h"),
                           tint=gray(0.62), tip="Active time in the last 5h")
            y += 19
            self.hint(x, y, w, a.get("source", "setup"), claude=False)

    def reset_tip(self, win, is_week, prefix):
        if not win or not win.get("resetsAt"):
            return prefix
        return resets_label(prefix, win["resetsAt"], is_week)

    def usage_row(self, x, y, w, label, win, value=None, tint=Palette.white, tip=None):
        cr = self.cr
        rh = 13
        draw_text(cr, x, y, label, 9.5, Palette.mute, "semibold", mono=True, width=56, valign_h=rh)
        pct = None if win is None else float(win.get("pct", 0) or 0)
        if value is None:
            value = "—" if pct is None else "%d%%" % int(round(pct * 100))
        bar = Rect(x + 56 + 7, y + (rh - 6) / 2, w - 56 - 34 - 14, 6)
        capsule(cr, bar)
        cr.set_source_rgba(1, 1, 1, 0.08)
        cr.fill()
        if pct is not None:
            fw = max(4 if pct > 0 else 0, bar.w * min(1, pct))
            if fw > 0:
                capsule(cr, Rect(bar.x, bar.y, fw, bar.h))
                if pct >= 0.95:
                    col = (0.97, 0.44, 0.44, 1)
                elif pct >= 0.8:
                    col = Palette.amber
                else:
                    col = with_alpha(tint, 0.9) if tint == Palette.white else tint
                cr.set_source_rgba(*col)
                cr.fill()
        draw_text(cr, x + w - 34, y, value, 10, Palette.text, "semibold", mono=True, width=34, align="right",
                  valign_h=rh)
        if tip:
            self.hit(Rect(x, y, w, rh), None, tip)

    def hint(self, x, y, w, source, claude):
        """ClaudeHint / AgyCompactHint: a nudge towards Settings."""
        cr = self.cr
        if claude:
            text = {"waiting": "Claude limits appear after its next reply",
                    "other": "Custom Claude status line in use"}.get(source, "Turn on Claude limits in Settings")
            size, color, h, lines = 10, Palette.soft, 31, 2
        else:
            text = {"waiting": "Agy limits after next CLI reply",
                    "other": "Custom Agy status line in use"}.get(source, "Turn on Agy limits in Settings")
            size, color, h, lines = 9.5, Palette.mute, 13, 1
        icon(cr, "hourglass" if source == "waiting" else "gauge", x + 5, y + h / 2, size * 0.9, color)
        draw_text(cr, x + 15, y, text, size, color, width=w - 15, lines=lines, valign_h=h)
        if source != "waiting":
            self.hit(Rect(x, y, w, h), lambda: self.ctl.open_page("settings"), None, "hint-%s" % claude)
        return h

    def action_bar(self, r, f):
        paused = bool(fget(f, "paused"))
        x = r.x
        w = self.action_button(Rect(x, r.y, 0, r.h), "play" if paused else "pause", "Resume" if paused else "Pause 30m",
                               self.ctl.pause_toggle, prominent=paused, key="pause")
        x += w + 8
        until = fget(f, "pausedUntil")
        if paused and until:
            draw_text(self.cr, x, r.y, "until " + time.strftime("%H:%M", time.localtime(until / 1000.0)), 10,
                      Palette.faint, mono=True, valign_h=r.h)
        right = r.maxx
        for ic, label, page in reversed((("grid", "Dashboard", "serve"), ("sliders", "Settings", "settings"),
                                         ("sparkles", "Wrapped", "wrapped"))):
            bw = self.button_width(label)
            self.action_button(Rect(right - bw, r.y, bw, r.h), ic, label, lambda p=page: self.ctl.open_page(p),
                               key=page)
            right -= bw + 8

    @staticmethod
    def button_width(label):
        return text_size(layout(label, 11, "semibold"))[0] + 10 + 5 + 22

    def action_button(self, r, ic, label, action, prominent=False, key=None, fill=False):
        cr = self.cr
        lo = layout(label, 11, "semibold")
        tw, th = text_size(lo)
        w = r.w if (fill or r.w > 0) else self.button_width(label)
        br = Rect(r.x, r.y, w, r.h)
        hover = self.hovered(key)
        capsule(cr, br)
        cr.set_source_rgba(*((1, 1, 1, 1) if prominent else (1, 1, 1, 0.14 if hover else 0.07)))
        cr.fill()
        if not prominent:
            capsule(cr, br.inset(0.5, 0.5))
            cr.set_source_rgba(1, 1, 1, 0.1)
            cr.set_line_width(1)
            cr.stroke()
        fg = Palette.black if prominent else Palette.text
        content_w = 10 + 5 + tw
        cx = br.x + (br.w - content_w) / 2
        icon(cr, ic, cx + 5, br.midy, 10, fg)
        cr.set_source_rgba(*fg)
        cr.move_to(cx + 15, br.y + (br.h - th) / 2)
        PangoCairo.show_layout(cr, lo)
        cr.new_path()
        self.hit(br, action, label, key)
        return w

    # -- alerts ------------------------------------------------------------------------

    def rows_area(self, r, n):
        """Where the alert rows go: beside the notch band, nearest first."""
        e = self.edge
        t = NOTCH_THICK
        if e == "top":
            return [Rect(r.x + 16, r.y + t + 4 + i * ALERT_ROW, r.w - 32, ALERT_ROW) for i in range(n)]
        if e == "bottom":
            return [Rect(r.x + 16, r.maxy - t - 4 - (i + 1) * ALERT_ROW, r.w - 32, ALERT_ROW) for i in range(n)]
        x = r.x + t + 4 if e == "left" else r.x + 16
        return [Rect(x, r.y + 10 + i * ALERT_ROW, ALERT_ROWS_W, ALERT_ROW) for i in range(n)]

    def alert_stack(self, r):
        alerts = self.ctl.alerts
        for a, row in zip(alerts, self.rows_area(r, len(alerts))):
            self.alert_row(row, a)

    def alert_row(self, r, a):
        cr = self.cr
        key = "alert-%s" % a.get("id")
        hover = self.hovered(key)
        body = Rect(r.x, r.y + 2, r.w, r.h - 4)
        fill_rounded(cr, body, 12, (1, 1, 1, 0.07 if hover else 0.03))
        x = body.x + 8
        logo = Rect(x, body.midy - 14, 28, 28)
        paint_surface_fit(cr, self.ctl.logos.surface(a.get("source")), logo)
        self.badge_dot(logo.maxx - 4 + 2, logo.y + 4 - 2, Palette.amber)
        x = logo.maxx + 10
        close = Rect(body.maxx - 8 - 20, body.midy - 10, 20, 20)
        has_host = bool(a.get("hostApp")) or (a.get("hostAppPid") or 0) > 0
        text_right = close.x - 10 - (11 + 10 if has_host else 0)
        tw = text_right - x
        _, h1 = draw_text(cr, x, body.y + 5, a.get("text") or "Needs your attention", 12, Palette.text, "semibold",
                          width=tw)
        parts = [agent_name(a.get("source"))]
        if a.get("project"):
            parts.append(a["project"])
        parts.append(since_label(a.get("since", 0)))
        draw_text(cr, x, body.y + 5 + h1 + 1, " · ".join(parts), 10, Palette.mute, mono=True, width=tw)
        if has_host:
            icon(cr, "open", close.x - 10 - 5.5, body.midy, 11, Palette.text if hover else Palette.faint)
        host = a.get("hostApp")
        tip = "Switch to " + os.path.basename(host) if host else a.get("text")
        self.hit(Rect(body.x, body.y, close.x - 5 - body.x, body.h), lambda: self.ctl.focus_alert(a), tip, key)
        ckey = key + "-x"
        cr.arc(close.midx, close.midy, 10, 0, 2 * math.pi)
        cr.set_source_rgba(1, 1, 1, 0.14 if self.hovered(ckey) else 0.07)
        cr.fill()
        icon(cr, "xmark", close.midx, close.midy, 7, Palette.mute)
        self.hit(close, lambda: self.ctl.dismiss_alert(a), "Dismiss", ckey)

    def badge_dot(self, cx, cy, color):
        cr = self.cr
        cr.arc(cx, cy, 4 + 0.75, 0, 2 * math.pi)
        cr.set_source_rgba(0, 0, 0, 1)
        cr.fill()
        cr.arc(cx, cy, 4, 0, 2 * math.pi)
        cr.set_source_rgba(*color)
        cr.fill()

    def banner_stack(self, r):
        banners = self.ctl.banners
        for b, row in zip(banners, self.rows_area(r, len(banners))):
            self.banner_row(row, b)

    def banner_row(self, r, b):
        cr = self.cr
        accent = Palette.green if b.kind in ("finished", "limitReset") else Palette.limit_color(b.threshold)
        body = Rect(r.x, r.y + 2, r.w, r.h - 4)
        cr.save()
        rounded_rect(cr, body, 12)
        cr.clip()
        cr.set_source_rgba(1, 1, 1, 0.04)
        cr.paint()
        content = Rect(body.x, body.y, body.w, body.h - 2)
        x = content.x + 10
        logo = Rect(x, content.midy - 13, 26, 26)
        paint_surface_fit(cr, self.ctl.logos.surface(b.source), logo)
        self.badge_dot(logo.maxx - 4 + 2, logo.y + 4 - 2, accent)
        # Badge: "95%", "2m 14s" or "0%" with an icon.
        label = "%d%%" % b.pct if b.kind == "limit" else b.badge
        lo = layout(label, 11, "bold", mono=True)
        lw, lh = text_size(lo)
        has_icon = b.kind in ("finished", "limitReset")
        bw = lw + 16 + (13 if has_icon else 0)
        badge = Rect(content.maxx - 10 - bw, content.midy - (lh + 6) / 2, bw, lh + 6)
        capsule(cr, badge)
        cr.set_source_rgba(*with_alpha(accent, 0.14))
        cr.fill()
        capsule(cr, badge.inset(0.5, 0.5))
        cr.set_source_rgba(*with_alpha(accent, 0.35))
        cr.set_line_width(1)
        cr.stroke()
        bx = badge.x + 8
        if has_icon:
            icon(cr, "check" if b.kind == "finished" else "reset", bx + 4.5, badge.midy, 9, accent)
            bx += 13
        cr.set_source_rgba(*accent)
        cr.move_to(bx, badge.y + 3)
        PangoCairo.show_layout(cr, lo)
        cr.new_path()
        tx = logo.maxx + 10
        tw = badge.x - 10 - tx
        _, h1 = draw_text(cr, tx, content.y + 5, b.title, 12, Palette.text, "semibold", width=tw)
        draw_text(cr, tx, content.y + 5 + h1 + 1, b.subtitle, 10, Palette.mute, mono=True, width=tw)
        # Countdown bar along the bottom.
        remaining = 1.0 if b.preview else max(0.0, 1 - (time.monotonic() - b.born) / b.lifetime)
        cr.rectangle(body.x, body.maxy - 2, body.w, 2)
        cr.set_source_rgba(1, 1, 1, 0.05)
        cr.fill()
        cr.rectangle(body.x, body.maxy - 2, body.w * remaining, 2)
        cr.set_source_rgba(*with_alpha(accent, 0.65))
        cr.fill()
        cr.restore()
