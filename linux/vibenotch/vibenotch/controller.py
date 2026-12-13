"""The controller: owns the window, follows the feed, and turns the pointer
position into hidden / live / expanded (NotchController.swift)."""

import math
import time

from .alerts import (Banner, finished_banner, finished_banners, limit_reset_banner, limit_reset_banners,
                     usage_limit_banners, visible_alerts)
from .compositor import Desktop, UrgencyMarks
from .drawing import edge_matrix, notch_path, set_mono_family
from .feed import all_limits, fget, locate_binary
from .feedclient import FeedClient
from .geometry import (ALERT, ALERT_TOP_GAP, EDGES, EXPANDED, HIDDEN, LIMIT, LIVE, NOTCH_LEN, NOTCH_THICK, SHADOW_PAD,
                       Rect, from_edge_frame, grow_inward, mode_size, radii, shape_rect, to_edge_frame, vertical)
from .gtk import Gdk, GLib, GObject, Gtk, cairo
from .images import AgentLogos, ArtLoader
from .presence import Presence
from .spring import Spring
from .system import Store, pid_alive
from .theme import ThemeWatcher
from .views import UI
from .window import Notch, layer_supported


class Controller:
    """Owns the window and turns pointer position into hidden / live /
    expanded (NotchController.swift)."""

    MAX_BANNERS = 3

    def __init__(self, args):
        self.args = args
        self.store = Store()
        self.preview = args.get("preview")
        self.pinned = {"live": (LIVE, 0), "expanded": (EXPANDED, 0), "alert": (ALERT, 1), "alert2": (ALERT, 2),
                       "limit": (LIMIT, 1), "limit90": (LIMIT, 1), "limit95": (LIMIT, 1), "limit100": (LIMIT, 1),
                       "finished": (LIMIT, 1), "reset": (LIMIT, 1), "limitReset": (LIMIT, 1)}.get(self.preview)
        self.kind, self.count = HIDDEN, 0
        self.alerts = []  # attention prompts worth showing
        self.banners = []  # transient limit / reset / finished banners
        self.dismissed = set()
        self.notified_tiers = dict(self.store.get("notifiedLimitTiers", {}) or {})
        self.notified_resets = {k: int(v) for k, v in (self.store.get("notifiedLimitResets", {}) or {}).items()
                                if isinstance(v, (int, float))}
        self.banner_timers = {}
        self.seen_finished = set()
        self.collapse_timer = None
        self.wake_timer = None

        self.edge = args.get("edge") or "top"
        self.offset = args.get("offset") if args.get("offset") is not None else 0.5
        self.feed_position = None  # last (edge, offset) the feed reported
        self.drag = None  # {"x", "y", "active", ...} while the left button is down
        self.hover_key = None
        self.hits = []
        self.pressed_hit = None

        self.size_along, self.size_across = Spring(NOTCH_LEN), Spring(NOTCH_THICK)
        self.center = Spring(0)
        self.top_r, self.bot_r = (Spring(v) for v in radii(HIDDEN))
        self.shadow = Spring(0)
        self.fade = Spring(1)
        self.prev_content = None  # (kind, rect) fading out
        self.last_tick = None
        self.tick_id = None
        self.anim_timer = None
        self.last_area = None
        self.strip = (0.0, 0.0)  # window (w, h)

        self.feed = FeedClient(locate_binary(self.store, args.get("vibe_rpc")), self.on_feed)
        self.loader = ArtLoader(self.redraw)
        self.logos = AgentLogos()

        display = Gdk.Display.get_default()
        self.x11 = GObject.type_name(display.__gtype__) == "GdkX11Display"
        use_layer = not self.x11 and layer_supported()
        self.desktop = Desktop(self.x11)
        self.urgent = UrgencyMarks()  # niri windows flagged for waiting agents
        self.themes = ThemeWatcher()
        settings = Gtk.Settings.get_default()
        # GTK's "animations off" stands in for macOS's Reduce Motion: the
        # activity bars hold still.
        self.reduce_motion = settings is not None and not settings.get_property("gtk-enable-animations")
        self.win = Notch(self, use_layer)
        self.presence = Presence(self.on_presence)

        if self.preview:
            self._seed_preview()

    # -- lifecycle ---------------------------------------------------------

    def start(self):
        self.win.place(self.edge)
        self.win.show_all()
        self.win.get_screen().connect("monitors-changed", lambda *a: self.relayout())
        self.relayout()
        self.refresh_theme(force=True)
        self.refresh_resting()
        self.feed.start()
        GLib.timeout_add(1000, self._second)
        GLib.timeout_add_seconds(3, lambda: (self.refresh_theme(), True)[1])

    def refresh_theme(self, force=False):
        """Picks up edits to waybar's style sheet (and its imports)."""
        if self.themes.refresh(force) or force:
            self.apply_theme()

    def apply_theme(self):
        set_mono_family(self.themes.theme.mono_family)
        self.redraw(full=True)

    def _second(self):
        # Clocks, "12s ago" labels and limit subtitles tick once a second.
        if self.kind != HIDDEN:
            self.redraw()
        return True

    def quit(self):
        # Don't leave windows flagged for prompts nobody will clear now.
        for wid in self.urgent.clear():
            self.desktop.set_urgent(wid, False)
        self.feed.stop()
        Gtk.main_quit()

    def _seed_preview(self):
        now = int(time.time() * 1000)
        p = self.preview
        if p in ("alert", "alert2"):
            self.alerts = [{"id": "preview-1", "source": "codex", "project": "vibe-rpc", "kind": "permission",
                            "text": "Allow running `go test ./...`?", "since": now - 12000, "hostAppPid": 1}]
            if p == "alert2":
                self.alerts.append({"id": "preview-2", "source": "claude", "project": "vibe-rpc",
                                    "kind": "permission", "text": "Allow editing internal/notch/linux.go?",
                                    "since": now - 48000, "hostAppPid": 1})
        elif p == "finished":
            self.banners = [finished_banner("preview-finished", "claude", "vibe-rpc", 134000, True)]
        elif p in ("reset", "limitReset"):
            self.banners = [limit_reset_banner("preview-reset", "claude", None, "5h", 0, True)]
        elif p in ("limit", "limit90", "limit95", "limit100"):
            t = {"limit90": 90, "limit100": 100}.get(p, 95)
            title = "Antigravity 5h limit reached" if t >= 100 else "Antigravity 5h limit at %d%%" % t
            self.banners = [Banner("preview-%d" % t, "antigravity", title, "Gemini pool · resets in 2h 14m",
                                   threshold=t, pct=t, preview=True)]

    # -- position ------------------------------------------------------------

    def strip_len(self):
        w, h = self.strip
        return h if vertical(self.edge) else w

    def notch_center(self):
        return self.offset * self.strip_len()

    def target_rect(self, kind=None, count=None):
        kind = self.kind if kind is None else kind
        count = self.count if count is None else count
        along, across = mode_size(kind, count, self.edge)
        w, h = self.strip
        return shape_rect(self.edge, self.notch_center(), along, across, self.strip_len(),
                          w if vertical(self.edge) else h)

    def relayout(self):
        self.win.place(self.edge)
        self.on_resized()

    def on_resized(self):
        w, h = self.win.get_allocated_width(), self.win.get_allocated_height()
        if (w, h) == self.strip or w <= 1 or h <= 1:
            return
        self.strip = (float(w), float(h))
        self.apply_target(animate=False)
        self.redraw(full=True)

    def move_to(self, edge, offset, persist=True, animate=True):
        offset = min(1.0, max(0.0, float(offset)))
        changed_edge = edge != self.edge
        self.edge, self.offset = edge, offset
        if changed_edge:
            self.strip = (0.0, 0.0)
            self.prev_content = None
            self.relayout()
        else:
            self.apply_target(animate=animate)
        if persist:
            self.feed.run(["notch", "move", edge, "%.4f" % offset])

    # -- feed ---------------------------------------------------------------------

    def on_feed(self, f):
        if not f.get("enabled", True) and self.pinned is None:
            self.quit()  # turned off in Settings or with `vibe-rpc notch off`
            return
        if self.themes.set_mode(f.get("theme") or "auto"):
            self.apply_theme()
        pos = (f.get("edge") or "top", float(f.get("offset", 0.5)))
        if pos[0] not in EDGES:
            pos = ("top", pos[1])
        if pos != self.feed_position:
            first = self.feed_position is None
            self.feed_position = pos
            explicit = self.args.get("edge") is not None or self.args.get("offset") is not None
            if not self.drag and not (first and explicit) and (pos[0] != self.edge or abs(pos[1] - self.offset) > 1e-4):
                self.move_to(pos[0], pos[1], persist=False)
        self.refresh_resting()
        self.redraw()

    def on_presence(self, back):
        if self.wake_timer:
            GLib.source_remove(self.wake_timer)
            self.wake_timer = None
        if back:
            def wake():
                self.wake_timer = None
                self.refresh_resting()
                return False
            self.wake_timer = GLib.timeout_add(1500, wake)

    # -- modes ----------------------------------------------------------------------

    def resting_mode(self):
        if self.alerts:
            return ALERT, len(self.alerts)
        if self.banners:
            return LIMIT, len(self.banners)
        f = self.feed.feed
        if f and f.get("active") and not f.get("paused"):
            return LIVE, 0
        return HIDDEN, 0

    def refresh_resting(self):
        if self.pinned is None:
            self.update_alerts()
            self.check_usage_limits()
            self.check_limit_resets()
            self.check_finished()
            if self.kind != EXPANDED and not (self.drag and self.drag.get("active")):
                self.set_mode(*self.resting_mode())
        else:
            self.set_mode(*self.pinned)

    def set_mode(self, kind, count=0):
        if (kind, count) == (self.kind, self.count):
            return
        if kind != self.kind and self.strip[0] > 0:
            self.prev_content = (self.kind, self.target_rect(), self.count)
            self.fade.set(0, animate=False)
            self.fade.set(1)
        self.kind, self.count = kind, count
        self.apply_target()

    def apply_target(self, animate=True):
        if self.strip[0] <= 0:
            return
        animate = animate and self.win.composited
        along, across = mode_size(self.kind, self.count, self.edge)
        r = self.target_rect()
        er = to_edge_frame(self.edge, r, *self.strip)
        expanded = self.kind == EXPANDED
        is_alert = self.kind in (ALERT, LIMIT)
        self.size_along.set(along, animate)
        self.size_across.set(across, animate)
        dragging = bool(self.drag and self.drag.get("active"))
        self.center.set(er.x + er.w / 2, animate and not dragging)
        flare, radius = radii(self.kind)
        self.top_r.set(flare, animate)
        self.bot_r.set(radius, animate)
        self.shadow.set(0.55 if expanded else (0.4 if is_alert else 0), animate)
        if not animate:
            self.fade.set(1, animate=False)
            self.prev_content = None
        self.update_input_region()
        self.start_ticking()
        self.redraw()

    def update_input_region(self):
        if self.strip[0] <= 0:
            return
        r = self.target_rect()
        if self.drag and self.drag.get("active"):
            region_rect = Rect(0, 0, *self.strip)
        elif self.kind == EXPANDED:
            region_rect = self.expanded_rect()
        elif self.kind in (ALERT, LIMIT):
            region_rect = r
        else:
            region_rect = self.trigger_rect()
        x0, y0 = max(0, math.floor(region_rect.x)), max(0, math.floor(region_rect.y))
        x1 = min(int(self.strip[0]), math.ceil(region_rect.maxx))
        y1 = min(int(self.strip[1]), math.ceil(region_rect.maxy))
        region = cairo.Region(cairo.RectangleInt(x0, y0, max(1, x1 - x0), max(1, y1 - y0)))
        self.win.input_shape_combine_region(region)
        if not self.win.composited:
            self.update_window_shape()

    def update_window_shape(self):
        """Without a compositor transparency doesn't work, so cut the window
        to the silhouette instead."""
        w, h = int(self.strip[0]), int(self.strip[1])
        if w <= 0 or h <= 0:
            return
        mask = cairo.ImageSurface(cairo.FORMAT_A1, w, h)
        cr = cairo.Context(mask)
        cr.set_matrix(edge_matrix(self.edge, w, h))
        er = to_edge_frame(self.edge, self.target_rect(), w, h)
        notch_path(cr, er, *radii(self.kind))
        cr.fill()
        region = Gdk.cairo_region_create_from_surface(mask)
        self.win.shape_combine_region(region)

    # -- rects in window coordinates (NotchController.swift) ----------------------

    def notch_only_rect(self):
        return self.target_rect(HIDDEN, 0)

    def banner_rect(self):
        r = self.target_rect()
        e = self.edge
        t = NOTCH_THICK
        if e == "top":
            return Rect(r.x, r.y + t, r.w, r.h - t)
        if e == "bottom":
            return Rect(r.x, r.y, r.w, r.h - t)
        if e == "left":
            return Rect(r.x + t, r.y, r.w - t, r.h)
        return Rect(r.x, r.y, r.w - t, r.h)

    def trigger_rect(self):
        if self.kind == ALERT:
            return self.notch_only_rect()
        kind = LIVE if self.kind == LIVE else HIDDEN
        return grow_inward(self.edge, self.target_rect(kind, 0), 6, 8)

    def expanded_rect(self):
        return grow_inward(self.edge, self.target_rect(EXPANDED, 0), 10, 14)

    # -- pointer --------------------------------------------------------------------

    def on_motion(self, win, ev):
        x, y = ev.x, ev.y
        if self.drag is not None:
            self.drag_motion(ev)
            return True
        self.update_hover(x, y)
        self.pointer_at(x, y)
        return False

    def pointer_at(self, x, y):
        if self.pinned is not None:
            return
        if self.kind == EXPANDED:
            if self.expanded_rect().contains(x, y):
                self.cancel_collapse()
            else:
                self.schedule_collapse()
        elif self.kind == LIMIT:
            # Hovering the banner dismisses it; hovering the notch also opens the panel.
            if self.banner_rect().contains(x, y):
                self.dismiss_all_banners()
            elif self.notch_only_rect().contains(x, y):
                self.dismiss_all_banners()
                self.set_mode(EXPANDED)
        elif self.trigger_rect().contains(x, y):
            self.set_mode(EXPANDED)

    def on_enter(self, win, ev):
        if self.drag is None:
            self.update_hover(ev.x, ev.y)
            self.pointer_at(ev.x, ev.y)
        return False

    def on_leave(self, win, ev):
        if self.drag is not None:
            return False
        if ev.detail == Gdk.NotifyType.INFERIOR:
            return False
        self.set_hover(None)
        if self.kind == EXPANDED and self.pinned is None:
            self.schedule_collapse()
        return False

    def cancel_collapse(self):
        if self.collapse_timer:
            GLib.source_remove(self.collapse_timer)
            self.collapse_timer = None

    def schedule_collapse(self):
        if self.collapse_timer:
            return

        def collapse():
            self.collapse_timer = None
            if self.kind == EXPANDED:
                self.set_mode(*self.resting_mode())
                self.set_hover(None)
            return False

        self.collapse_timer = GLib.timeout_add(220, collapse)

    def hit_at(self, x, y):
        for h in reversed(self.hits):
            if h.rect.contains(x, y):
                return h
        return None

    def update_hover(self, x, y):
        h = self.hit_at(x, y)
        self.set_hover(h.key if h else None)

    def set_hover(self, key):
        if key != self.hover_key:
            self.hover_key = key
            self.redraw()

    def on_press(self, win, ev):
        if ev.type != Gdk.EventType.BUTTON_PRESS:
            return True
        if ev.button == 3:
            self.context_menu(ev)
            return True
        if ev.button != 1:
            return False
        h = self.hit_at(ev.x, ev.y)
        self.pressed_hit = h
        if h is None and self.pinned is None:
            # Pressing on the silhouette itself can start a drag.
            self.drag = {"x": ev.x, "y": ev.y, "active": False, "switched": 0.0}
        return True

    def on_release(self, win, ev):
        if ev.button != 1:
            return False
        drag, self.drag = self.drag, None
        if drag is not None and drag["active"]:
            self.finish_drag(ev)
            return True
        h = self.pressed_hit
        self.pressed_hit = None
        if h is not None and h.rect.contains(ev.x, ev.y) and h.action:
            h.action()
        return True

    # -- dragging ------------------------------------------------------------------

    def screen_point(self, x, y):
        """Window coords -> monitor coords (the strip's origin is known)."""
        w, h = self.strip
        mon = self.win.monitor()
        geo = mon.get_geometry() if mon is not None else None
        mw = geo.width if geo else w
        mh = geo.height if geo else h
        if self.edge == "bottom":
            return x, mh - h + y, mw, mh
        if self.edge == "right":
            return mw - w + x, y, mw, mh
        return x, y, mw, mh

    def drag_motion(self, ev):
        d = self.drag
        if not d["active"]:
            if math.hypot(ev.x - d["x"], ev.y - d["y"]) < 5:
                return
            d["active"] = True
            self.cancel_collapse()
            self.set_mode(*self.resting_mode())
            self.update_input_region()
            self.win.get_window().set_cursor(Gdk.Cursor.new_from_name(self.win.get_display(), "grabbing"))
        px, py, mw, mh = self.screen_point(ev.x, ev.y)
        dist = {"top": py, "bottom": mh - py, "left": px, "right": mw - px}
        nearest = min(dist, key=dist.get)
        now = time.monotonic()
        if nearest != self.edge and dist[nearest] + 24 < dist[self.edge] and now - d["switched"] > 0.25:
            d["switched"] = now
            along = py / mh if vertical(nearest) else px / mw
            self.move_to(nearest, along, persist=False)
            self.update_input_region()
            return
        along = (py if vertical(self.edge) else px) / float(mh if vertical(self.edge) else mw)
        self.offset = min(1.0, max(0.0, along))
        self.apply_target()

    def finish_drag(self, ev):
        gw = self.win.get_window()
        if gw is not None:
            gw.set_cursor(None)
        self.offset = min(1.0, max(0.0, self.offset))
        self.feed.run(["notch", "move", self.edge, "%.4f" % self.offset])
        self.apply_target()
        self.refresh_resting()

    # -- context menu --------------------------------------------------------------

    def context_menu(self, ev):
        menu = Gtk.Menu()

        def item(label, cb, checked=None):
            if checked is None:
                mi = Gtk.MenuItem.new_with_label(label)
            else:
                mi = Gtk.CheckMenuItem.new_with_label(label)
                mi.set_draw_as_radio(True)
                mi.set_active(checked)
            mi.connect("activate", lambda *a: cb())
            menu.append(mi)

        item("Settings…", lambda: self.feed.run(["settings"]))
        menu.append(Gtk.SeparatorMenuItem())
        for e in EDGES:
            item("%s edge" % e.capitalize(), lambda e=e: self.move_to(e, self.offset if e == self.edge else 0.5),
                 checked=e == self.edge)
        item("Centre on edge", lambda: self.move_to(self.edge, 0.5))
        menu.append(Gtk.SeparatorMenuItem())
        item("Turn Off VibeNotch", self.turn_off)
        menu.show_all()
        menu.attach_to_widget(self.win, None)
        menu.popup_at_pointer(ev)
        self._menu = menu  # keep a reference while it's open

    # -- alerts (NotchController.swift) ---------------------------------------------

    def is_front_app(self, pid, app):
        return self.desktop.is_front_app(pid, app)

    def update_alerts(self):
        visible = visible_alerts(self.feed.feed, self.dismissed, self.is_front_app)
        if [a["id"] for a in visible] != [a["id"] for a in self.alerts] or visible != self.alerts:
            self.alerts = visible
        self.update_urgency()

    def update_urgency(self):
        """On niri, flags each waiting agent's window urgent, so waybar's
        niri/workspaces module lights its workspace up (`.urgent`), and
        clears the flag once the prompt is answered or dismissed."""
        if self.pinned is not None or self.desktop.kind != "niri":
            return
        waiting = [a for a in (fget(self.feed.feed, "attention") or [])
                   if isinstance(a, dict) and a.get("id") and a["id"] not in self.dismissed]
        if not waiting and not self.urgent.marks:
            return
        wins = self.desktop.niri_windows() if waiting else []
        focused = next((w["id"] for w in wins if w.get("is_focused")), None)
        to_set, to_unset = self.urgent.plan(waiting, wins, focused)
        for wid in to_unset:
            self.desktop.set_urgent(wid, False)
        for wid in to_set:
            self.desktop.set_urgent(wid, True)

    def check_usage_limits(self):
        f = self.feed.feed
        if not f:
            return
        # The feed's `limits` list covers every agent; an older vibe-rpc only sends `usage`.
        added, changed = usage_limit_banners(fget(f, "usage") or {}, self.notified_tiers, int(time.time() * 1000),
                                             self.kind == EXPANDED, limits=all_limits(f))
        if changed:
            self.store.set("notifiedLimitTiers", self.notified_tiers)
        for b in added:
            prefix = b.id.rsplit(":", 1)[0] + ":"
            for old in [x for x in self.banners if x.id.startswith(prefix)]:
                self.cancel_banner_timer(old.id)
            self.banners = [x for x in self.banners if not x.id.startswith(prefix)]
            self.banners.insert(0, b)
        self.trim_banners()
        for b in added:
            self.schedule_banner_dismiss(b)

    def check_limit_resets(self):
        lst = fget(self.feed.feed, "limitResets") or []
        if self.presence.away or not lst:
            return
        added, changed = limit_reset_banners(lst, self.notified_resets, self.banners, self.kind == EXPANDED,
                                             self.MAX_BANNERS)
        if changed:
            self.store.set("notifiedLimitResets", self.notified_resets)
        for key, b in added:
            for old in [x for x in self.banners if x.kind == "limit" and x.id.startswith(key + ":")]:
                self.cancel_banner_timer(old.id)
            self.banners = [x for x in self.banners if not (x.kind == "limit" and x.id.startswith(key + ":"))]
            self.banners.insert(0, b)
        self.trim_banners()
        for _, b in added:
            self.schedule_banner_dismiss(b)

    def check_finished(self):
        lst = fget(self.feed.feed, "finished") or []
        if not lst:
            return
        added, self.seen_finished = finished_banners(lst, self.seen_finished, int(time.time() * 1000),
                                                     self.kind == EXPANDED, self.is_front_app)
        if not added:
            return
        self.banners = added + self.banners
        self.trim_banners()
        for b in added:
            self.schedule_banner_dismiss(b)

    def trim_banners(self):
        for dropped in self.banners[self.MAX_BANNERS:]:
            self.cancel_banner_timer(dropped.id)
        self.banners = self.banners[:self.MAX_BANNERS]

    def cancel_banner_timer(self, bid):
        t = self.banner_timers.pop(bid, None)
        if t:
            GLib.source_remove(t)

    def schedule_banner_dismiss(self, b):
        self.cancel_banner_timer(b.id)
        b.born = time.monotonic()

        def fire():
            self.banner_timers.pop(b.id, None)
            self.dismiss_banner(b.id)
            return False

        self.banner_timers[b.id] = GLib.timeout_add(int(b.lifetime * 1000), fire)

    def dismiss_banner(self, bid):
        self.cancel_banner_timer(bid)
        if not any(b.id == bid for b in self.banners):
            return
        self.banners = [b for b in self.banners if b.id != bid]
        self.check_limit_resets()
        if self.kind != EXPANDED and self.pinned is None:
            self.set_mode(*self.resting_mode())

    def dismiss_all_banners(self):
        for bid in list(self.banner_timers):
            self.cancel_banner_timer(bid)
        if not self.banners:
            return
        self.banners = []
        if self.kind != EXPANDED and self.pinned is None:
            self.set_mode(*self.resting_mode())

    def focus_alert(self, a):
        """Brings the agent's terminal/editor forward; the alert hides while
        it's in front and disappears once the prompt is answered."""
        pid = a.get("hostAppPid") or 0
        if pid > 0 and pid_alive(pid) and self.desktop.focus(pid, a.get("project") or ""):
            GLib.timeout_add(400, lambda: (self.refresh_resting(), False)[1])
            return
        self.dismiss_alert(a)  # nowhere to go: treat the click as "got it"

    def dismiss_alert(self, a):
        self.dismissed.add(a["id"])
        if self.preview:
            self.alerts = [x for x in self.alerts if x["id"] != a["id"]]
        self.refresh_resting()

    # -- actions ----------------------------------------------------------------------

    def pause_toggle(self):
        paused = bool(fget(self.feed.feed, "paused"))
        self.feed.run(["pause", "off"] if paused else ["pause", "30m"])

    def open_page(self, page):
        self.feed.run([page])  # serve | settings | wrapped

    def turn_off(self):
        """Persists notch.enabled = false (so the daemon won't relaunch it), then quits."""
        self.feed.run(["notch", "off"])
        GLib.timeout_add(500, lambda: (self.quit(), False)[1])

    # -- animation ------------------------------------------------------------------

    def needs_frames(self):
        if self.kind == LIVE or self.kind == LIMIT:
            return True  # pulse dot, GIF, banner countdown
        if self.kind == EXPANDED:  # noqa: SIM103 - a branch per reason
            return True  # GIF
        return False

    def start_ticking(self):
        if self.tick_id is None:
            self.last_tick = None
            self.tick_id = self.win.add_tick_callback(self.tick)

    def tick(self, widget, clock):
        t = clock.get_frame_time() / 1e6
        dt = 1 / 60.0 if self.last_tick is None else min(0.05, max(0.0, t - self.last_tick))
        self.last_tick = t
        moving = False
        for s in (self.size_along, self.size_across, self.center, self.top_r, self.bot_r, self.shadow, self.fade):
            moving = s.step(dt) or moving
        if self.fade.value >= 0.999 and not moving:
            self.prev_content = None
        self.redraw()
        if moving:
            return True
        self.tick_id = None
        self.ensure_anim_timer()
        return False

    def ensure_anim_timer(self):
        """Slow frames (20 fps) for the pulse dot, GIFs and countdown bars."""
        if self.needs_frames() and self.anim_timer is None:
            def frame():
                if not self.needs_frames():
                    self.anim_timer = None
                    return False
                if self.tick_id is None:
                    self.redraw()
                return True
            self.anim_timer = GLib.timeout_add(50, frame)

    def anim_rect(self):
        along, across = self.size_along.value, self.size_across.value
        er = Rect(self.center.value - along / 2, 0, along, across)
        return from_edge_frame(self.edge, er, *self.strip)

    def redraw(self, full=False):
        """Repaints around the silhouette only; the strip is mostly empty."""
        w, h = self.strip
        if full or w <= 0:
            self.last_area = None
            self.win.queue_draw()
        else:
            cur = self.anim_rect().union(self.target_rect()).grow(SHADOW_PAD)
            area = cur if self.last_area is None else cur.union(self.last_area)
            self.last_area = cur
            x0, y0 = max(0, int(area.x)), max(0, int(area.y))
            x1, y1 = min(int(w), math.ceil(area.maxx)), min(int(h), math.ceil(area.maxy))
            if x1 > x0 and y1 > y0:
                self.win.queue_draw_area(x0, y0, x1 - x0, y1 - y0)
        self.ensure_anim_timer()

    # -- tooltips ---------------------------------------------------------------------

    def on_tooltip(self, win, x, y, keyboard, tooltip):
        h = self.hit_at(x, y)
        if h is None or not h.tip:
            return False
        tooltip.set_text(h.tip)
        r = Gdk.Rectangle()
        r.x, r.y, r.width, r.height = int(h.rect.x), int(h.rect.y), int(h.rect.w), int(h.rect.h)
        tooltip.set_tip_area(r)
        return True

    # -- drawing ------------------------------------------------------------------------

    def draw(self, win, cr):
        cr.set_operator(cairo.OPERATOR_SOURCE)
        cr.set_source_rgba(0, 0, 0, 0)
        cr.paint()
        cr.set_operator(cairo.OPERATOR_OVER)
        w, h = self.strip
        if w <= 0:
            return False
        along, across = self.size_along.value, self.size_across.value
        er = Rect(self.center.value - along / 2, 0, along, across)
        m = edge_matrix(self.edge, w, h)

        # Shadow (a stack of soft fills stands in for SwiftUI's blur).
        sh = self.shadow.value if self.win.composited else 0
        if sh > 0.01:
            cr.save()
            cr.set_matrix(m)
            for i in range(8, 0, -1):
                k = i / 8.0
                spread = 18 * k
                cr.save()
                cr.translate(0, 8 * k)
                notch_path(cr, Rect(er.x - spread, er.y, er.w + 2 * spread, er.h + spread),
                           self.top_r.value + spread, self.bot_r.value + spread)
                cr.set_source_rgba(0, 0, 0, sh * 0.09 * (1 - k * 0.6))
                cr.fill()
                cr.restore()
            cr.restore()

        cr.save()
        cr.set_matrix(m)
        notch_path(cr, er, self.top_r.value, self.bot_r.value)
        cr.restore()
        cr.set_source_rgba(0, 0, 0, 1)
        cr.fill_preserve()
        cr.clip()

        # The grown shapes get an island edge, fading in past the notch band
        # so the part at the screen edge still reads as one with it. The
        # stroke is 2 px wide and clipped to the shape, so 1 px shows.
        strength = min(1.0, self.shadow.value / 0.4) if self.shadow.value > 0.01 else 0.0
        if strength > 0:
            e = self.themes.theme.edge
            k = min(0.9, (NOTCH_THICK + ALERT_TOP_GAP) / max(er.h, 1.0))
            cr.save()
            cr.set_matrix(m)
            notch_path(cr, er, self.top_r.value, self.bot_r.value)
            g = cairo.LinearGradient(0, er.y, 0, er.maxy)
            g.add_color_stop_rgba(0, e[0], e[1], e[2], 0)
            g.add_color_stop_rgba(k, e[0], e[1], e[2], e[3] * strength)
            g.add_color_stop_rgba(1, e[0], e[1], e[2], e[3] * strength)
            cr.set_source(g)
            cr.set_line_width(2)
            cr.stroke()
            cr.restore()

        self.hits = []
        fade = max(0.0, min(1.0, self.fade.value))
        if self.prev_content is not None and fade < 1:
            kind, rect, count = self.prev_content
            self.draw_content(cr, kind, rect, count, 1 - fade, 1 - 0.04 * fade, interactive=False)
        self.draw_content(cr, self.kind, self.target_rect(), self.count, fade, 0.96 + 0.04 * fade, interactive=True)
        cr.reset_clip()
        return False

    def draw_content(self, cr, kind, r, count, alpha, scale, interactive):
        if kind == HIDDEN or alpha <= 0.01:
            return
        cr.save()
        ax, ay = {"top": (r.midx, r.y), "bottom": (r.midx, r.maxy), "left": (r.x, r.midy),
                  "right": (r.maxx, r.midy)}[self.edge]
        cr.translate(ax, ay)
        cr.scale(scale, scale)
        cr.translate(-ax, -ay)
        cr.push_group()
        ui = UI(self, cr, interactive)
        if kind == LIVE:
            ui.live(r)
        elif kind == EXPANDED:
            ui.expanded(r)
        elif kind == ALERT:
            ui.alert_stack(r)
        elif kind == LIMIT:
            ui.banner_stack(r)
        cr.pop_group_to_source()
        cr.paint_with_alpha(alpha)
        cr.restore()
