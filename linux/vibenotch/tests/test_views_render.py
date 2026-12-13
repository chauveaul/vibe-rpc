"""Runs every view on every edge against a fake cairo and Pango, so a typo or
a wrong argument in a drawing path fails here instead of on someone's
desktop. It checks that drawing completes and stays inside the shape, not
how it looks: that still needs a real Linux session."""

import sys
import time
import types

import pytest

from vibenotch.alerts import Banner, finished_banner, limit_reset_banner
from vibenotch.geometry import ALERT, EDGES, EXPANDED, LIMIT, LIVE, mode_size, shape_rect, strip_depth
from vibenotch.palette import css_color
from vibenotch.theme import ThemeWatcher


class Rec:
    """Accepts any call and records the coordinates it was given."""

    def __init__(self, log=None):
        self.log = log if log is not None else []

    def __getattr__(self, name):
        def call(*args, **kw):
            self.log.append((name, args))
            return Rec(self.log)
        return call


class Ctx(Rec):
    """A cairo context that follows save / restore / translate / scale, so
    every move_to is logged in window coordinates ("at"), or not at all
    inside a rotation."""

    def __init__(self):
        super().__init__()
        self.state = [(0.0, 0.0, 1.0, False)]  # dx, dy, scale, rotated

    def save(self):
        self.state.append(self.state[-1])

    def restore(self):
        self.state.pop()

    def translate(self, x, y):
        dx, dy, k, rot = self.state[-1]
        self.state[-1] = (dx + x * k, dy + y * k, k, rot)

    def scale(self, a, b):
        dx, dy, k, rot = self.state[-1]
        self.state[-1] = (dx, dy, k * a, rot)

    def rotate(self, a):
        dx, dy, k, _ = self.state[-1]
        self.state[-1] = (dx, dy, k, True)

    def move_to(self, x, y):
        dx, dy, k, rot = self.state[-1]
        if not rot:
            self.log.append(("at", (dx + x * k, dy + y * k)))


class Layout:
    def __init__(self):
        self.text, self.size = "", 10.0

    @classmethod
    def new(cls, ctx):
        return cls()

    def set_text(self, text, n):
        self.text = text

    def set_font_description(self, d):
        self.size = d.size

    def get_pixel_size(self):
        return int(len(self.text) * self.size * 0.6), int(self.size * 1.3)

    def get_baseline(self):
        return int(self.size * 1024)

    def __getattr__(self, name):
        return lambda *a, **k: None


class FontDescription:
    size = 10.0

    def set_absolute_size(self, s):
        self.size = s / 1024

    def __getattr__(self, name):
        return lambda *a, **k: None


@pytest.fixture
def views(monkeypatch):
    """vibenotch.views imported against a fake vibenotch.gtk."""
    pango = types.SimpleNamespace(
        SCALE=1024, Layout=Layout, FontDescription=FontDescription, AttrList=Rec,
        attr_letter_spacing_new=lambda v: None,
        Weight=types.SimpleNamespace(NORMAL=400, MEDIUM=500, SEMIBOLD=600, BOLD=700, HEAVY=800),
        EllipsizeMode=types.SimpleNamespace(END=3), WrapMode=types.SimpleNamespace(WORD_CHAR=2),
        Alignment=types.SimpleNamespace(LEFT=0, CENTER=1, RIGHT=2))
    pangocairo = types.SimpleNamespace(
        FontMap=types.SimpleNamespace(get_default=lambda: Rec()), context_set_font_options=lambda *a: None,
        show_layout=lambda cr, lo: cr.log.append(("show_layout", (lo.text,))), layout_path=lambda *a: None)
    cairo = types.SimpleNamespace(FontOptions=Rec, LinearGradient=lambda *a: Rec(), RadialGradient=lambda *a: Rec(),
                                  Matrix=lambda *a: a, ANTIALIAS_GRAY=0, HINT_STYLE_SLIGHT=0, HINT_METRICS_OFF=0,
                                  LINE_CAP_ROUND=0, LINE_JOIN_ROUND=0, FILTER_GOOD=0, FILL_RULE_EVEN_ODD=0)
    fake = types.ModuleType("vibenotch.gtk")
    fake.Pango, fake.PangoCairo, fake.cairo = pango, pangocairo, cairo
    monkeypatch.setitem(sys.modules, "vibenotch.gtk", fake)
    for m in ("vibenotch.drawing", "vibenotch.views"):
        monkeypatch.delitem(sys.modules, m, raising=False)
    import vibenotch.views as v
    yield v
    for m in ("vibenotch.drawing", "vibenotch.views"):
        sys.modules.pop(m, None)


class Surface:
    def get_width(self):
        return 64

    def get_height(self):
        return 64


def controller(edge, feed, alerts=(), banners=()):
    themes = ThemeWatcher(find=lambda: None)
    themes.refresh(force=True)
    return types.SimpleNamespace(
        feed=types.SimpleNamespace(feed=feed, problem=None), edge=edge, themes=themes, hits=[], hover_key=None,
        win=types.SimpleNamespace(get_scale_factor=lambda: 1), loader=types.SimpleNamespace(get=lambda *a: None),
        logos=types.SimpleNamespace(surface=lambda s: Surface()), reduce_motion=False, alerts=list(alerts),
        banners=list(banners), pause_toggle=lambda: None, open_page=lambda p: None,
        focus_alert=lambda a: None, dismiss_alert=lambda a: None)


NOW = int(time.time() * 1000)
FEED = {
    "version": "2.12.0", "daemonUp": True, "active": True, "status": "working", "statusLabel": "Working",
    "appName": "Claude Code", "details": "Editing views.py", "state": "vibe-rpc", "model": "opus",
    "sessionStart": NOW - 5_000_000, "source": "claude", "project": "vibe-rpc",
    "today": {"tokens": "1.2M", "hours": "3h 10m", "cost": "$4.20", "streak": 6, "goalPct": 0.4},
    "running": [{"source": "claude", "project": "vibe-rpc", "status": "working"},
                {"source": "codex", "project": "makiwm", "status": "thinking", "elapsed": "12m"},
                {"source": "opencode", "project": "noren", "status": "working", "elapsed": "3m"},
                {"source": "jcode", "project": "x", "status": "idle"}],
    "usage": {"claude": {"source": "statusline", "session": {"pct": 0.82, "resetsAt": NOW + 3_600_000},
                         "week": {"pct": 0.3, "resetsAt": NOW + 4 * 86_400_000}},
              "antigravity": {"source": "setup", "pct": 0.2, "windowHours": "1h"}},
}
ALERTS = [{"id": "a1", "source": "codex", "project": "vibe-rpc", "kind": "permission", "text": "Allow go test?",
           "since": NOW - 12000, "hostAppPid": 1},
          {"id": "a2", "source": "claude", "project": "", "kind": "question", "text": "Which one?",
           "since": NOW - 90000, "hostApp": "/usr/bin/foot"}]
BANNERS = [finished_banner("f", "claude", "vibe-rpc", 134000, True),
           limit_reset_banner("r", "claude", None, "5h", 0, True),
           Banner("l", "antigravity", "Antigravity 5h limit at 95%", "Gemini pool", threshold=95, pct=95,
                  preview=True)]


def shape(edge, kind, n):
    along, across = mode_size(kind, n, edge)
    depth = strip_depth(edge)
    return shape_rect(edge, 1000, along, across, 2000, depth)


def text_positions(log):
    """Where every text and path started, in window coordinates."""
    return [args for name, args in log if name == "at"]


@pytest.mark.parametrize("edge", EDGES)
@pytest.mark.parametrize("kind,n", [(LIVE, 0), (EXPANDED, 0), (ALERT, 2), (LIMIT, 3)])
def test_views_draw_inside_the_shape(views, edge, kind, n):
    ctl = controller(edge, FEED, ALERTS[:n] if kind == ALERT else (), BANNERS[:n] if kind == LIMIT else ())
    cr = Ctx()
    ui = views.UI(ctl, cr, True)
    r = shape(edge, kind, n)
    {LIVE: ui.live, EXPANDED: ui.expanded, ALERT: ui.alert_stack, LIMIT: ui.banner_stack}[kind](r)
    assert any(name == "show_layout" for name, _ in cr.log)
    assert text_positions(cr.log)
    for x, y in text_positions(cr.log):
        assert r.grow(1).contains(x, y), (x, y, r)
    for h in ctl.hits:
        assert r.grow(1).contains(h.rect.x, h.rect.y) and r.grow(1).contains(h.rect.maxx, h.rect.maxy)


def test_live_ear_uses_the_compact_timer(views):
    ctl = controller("top", FEED)
    cr = Ctx()
    views.UI(ctl, cr, True).live(shape("top", LIVE, 0))
    shown = [args[0] for name, args in cr.log if name == "show_layout"]
    assert "1h23" in shown  # 5,000 s into the session
    assert "×3" in shown  # three sessions busy


def test_views_take_their_colours_from_the_theme(views, tmp_path):
    style = tmp_path / "style.css"
    style.write_text("@define-color fg #123456; @define-color veil #abcdef;")
    ctl = controller("top", FEED)
    ctl.themes = ThemeWatcher(find=lambda: str(style))
    ctl.themes.refresh(force=True)
    cr = Ctx()
    views.UI(ctl, cr, True).expanded(shape("top", EXPANDED, 0))
    colours = [args for name, args in cr.log if name == "set_source_rgba"]
    assert css_color("#abcdef") in colours  # island fill
    assert css_color("#123456") in colours  # text


def test_expanded_without_a_feed_shows_the_problem(views):
    ctl = controller("left", None)
    ctl.feed.problem = "vibe-rpc not found"
    cr = Ctx()
    views.UI(ctl, cr, True).expanded(shape("left", EXPANDED, 0))
    assert ("show_layout", ("vibe-rpc not found",)) in cr.log


def test_limits_island_draws_the_feeds_list_and_folds_the_rest(views):
    lims = [{"id": "claude-5h", "agent": "claude", "window": "5h", "label": "Claude 5h", "pct": 0.42,
             "resetsAt": NOW + 3_600_000},
            {"id": "codex-week", "agent": "codex", "window": "week", "label": "Codex 7d", "pct": 0.2,
             "resetsAt": NOW + 3 * 86_400_000},
            {"id": "copilot-month", "agent": "copilot", "window": "month", "label": "Copilot mo", "pct": 0,
             "noPct": True, "value": "37 req"}]
    feed = dict(FEED, limits=lims)
    ctl = controller("top", feed)
    cr = Ctx()
    ui = views.UI(ctl, cr, True)
    r = views.expanded_layout("top", shape("top", EXPANDED, 0))["limits"]
    ui.limits_island(r, feed)
    shown = [args[0] for name, args in cr.log if name == "show_layout"]
    # No Antigravity entries: its active-time row and hint stand in.
    assert "Claude 5h" in shown and "Agy 5h" in shown and "Codex 7d" in shown and "37 req" in shown
    assert "42%" in shown and ("59m" in shown or "1h0m" in shown)  # the reset column

    feed = dict(FEED, limits=lims * 3)
    cr = Ctx()
    views.UI(controller("top", feed), cr, True).limits_island(r, feed)
    shown = [args[0] for name, args in cr.log if name == "show_layout"]
    assert any(s.startswith("+") and s.endswith("more · Dashboard") for s in shown)
    for x, y in text_positions(cr.log):
        assert r.contains(x, y)
