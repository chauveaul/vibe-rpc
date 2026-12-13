import os

from vibenotch.palette import MONO, css_color, opacity, palette_from_css
from vibenotch.theme import MONO_FONTS, Theme, ThemeWatcher, find_style, style_candidates


def test_semantic_colours_follow_macos():
    t = Theme(MONO)
    # (status, token) as in NotchTheme.statusColor
    for status, want in (("working", t.green), ("trigger", t.green), ("thinking", t.blue),
                         ("compacting", t.magenta), ("dual", t.pink), ("notification", t.yellow),
                         ("shipped", t.accent), ("idle", t.faint), ("", t.faint)):
        assert t.status_color(status) == want, status
    assert [t.limit_color(x) for x in (90, 95, 100)] == [t.yellow, t.orange, t.red]
    assert t.meter_color(0.5) == opacity(t.fg, 0.85)
    assert t.meter_color(0.8) == t.yellow
    assert t.meter_color(0.95) == t.red


def test_mono_family_puts_the_sheets_fonts_first():
    assert Theme(MONO).mono_family == MONO_FONTS
    p = palette_from_css("@define-color fg #fff; * { font-family: 'Iosevka Term', monospace; }", "t")
    assert Theme(p).mono_family == "Iosevka Term, monospace, " + MONO_FONTS


def test_style_candidates_follow_waybars_search_order():
    env = {"XDG_CONFIG_HOME": "/cfg", "XDG_CONFIG_DIRS": "/a:relative:/b"}
    assert style_candidates(env, "/home/me") == ["/cfg/waybar/style.css", "/home/me/.config/waybar/style.css",
                                                  "/a/waybar/style.css", "/b/waybar/style.css"]
    assert style_candidates({}, "/home/me") == ["/home/me/.config/waybar/style.css", "/etc/xdg/waybar/style.css"]
    # A relative XDG_CONFIG_HOME is ignored, as the spec says.
    assert style_candidates({"XDG_CONFIG_HOME": "cfg"}, "/h")[0] == "/h/.config/waybar/style.css"


def test_find_style_takes_the_first_that_exists():
    have = {"/etc/xdg/waybar/style.css"}
    assert find_style({}, "/h", exists=have.__contains__) == "/etc/xdg/waybar/style.css"
    assert find_style({}, "/h", exists=lambda p: False) is None


def write(path, text, bump=0):
    path.write_text(text)
    # Make sure the edit is visible even on filesystems with coarse mtimes.
    st = os.stat(path)
    os.utime(path, ns=(st.st_atime_ns, st.st_mtime_ns + bump * 1_000_000_000))


def test_watcher_reads_the_sheet_and_follows_edits(tmp_path):
    colors, style = tmp_path / "colors.css", tmp_path / "style.css"
    write(colors, "@define-color fg #111111;")
    write(style, '@import "colors.css";\n@define-color accent #222222;')
    w = ThemeWatcher(find=lambda: str(style))
    assert w.refresh() is True
    assert w.theme.fg == css_color("#111111") and w.theme.origin == str(style)
    assert w.refresh() is False  # nothing changed

    write(colors, "@define-color fg #333333;", bump=5)  # an imported file counts too
    assert w.refresh() is True
    assert w.theme.fg == css_color("#333333")

    write(style, "@define-color nothing #000;", bump=10)  # no foreground: back to mono
    assert w.refresh() is True
    assert w.theme.palette == MONO


def test_watcher_mode_mono_wins_and_auto_comes_back(tmp_path):
    style = tmp_path / "style.css"
    write(style, "@define-color fg #abcdef;")
    w = ThemeWatcher(find=lambda: str(style))
    w.refresh()
    assert w.set_mode("mono") is True and w.theme.palette == MONO
    assert w.set_mode("mono") is False
    assert w.set_mode("auto") is True and w.theme.fg == css_color("#abcdef")
    assert w.set_mode("bogus") is False  # unknown values count as auto


def test_watcher_notices_the_sheet_appearing_and_going(tmp_path):
    style = tmp_path / "style.css"
    found = []
    w = ThemeWatcher(find=lambda: found[0] if found else None)
    assert w.refresh() is False and w.theme.palette == MONO  # first look, nothing there
    write(style, "@define-color fg #abcdef;")
    found.append(str(style))
    assert w.refresh() is True and w.theme.fg == css_color("#abcdef")
    found.clear()
    assert w.refresh() is True and w.theme.palette == MONO
