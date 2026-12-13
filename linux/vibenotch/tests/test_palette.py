"""The palette parser must agree with macOS's (PaletteTests.swift, mirrored
case for case below) and with the dashboard's internal/theme, whose fixture
style sheets are reused here so all three read the same files."""

import os

import pytest

from conftest import APP_DIR
from vibenotch.palette import (BLACK, CLEAR, MONO, WHITE, blend, css_color, font_families, opacity, palette_from_css,
                               parse, strip_media)

FIXTURES = os.path.join(os.path.dirname(os.path.dirname(APP_DIR)), "internal", "theme", "testdata")


def rgb(s):
    c = css_color(s)
    assert c is not None, s
    return c


# -- CSSColorTests ---------------------------------------------------------------


@pytest.mark.parametrize("text,want", [
    ("white", WHITE),
    ("  Black ", BLACK),
    ("transparent", CLEAR),
    ("#fff", (1, 1, 1, 1)),
    ("#f008", (1, 0, 0, 0x88 / 255)),
    ("#336699", (0x33 / 255, 0x66 / 255, 0x99 / 255, 1)),
    ("#33669980", (0x33 / 255, 0x66 / 255, 0x99 / 255, 0x80 / 255)),
    ("#ABCDEF", (0xab / 255, 0xcd / 255, 0xef / 255, 1)),
    ("rgb(255, 0, 51)", (1, 0, 51 / 255, 1)),
    ("rgba(0,0,0,0.5)", (0, 0, 0, 0.5)),
    ("RGBA(255, 255, 255, 25%)", (1, 1, 1, 0.25)),
    ("#12345", None),
    ("#ggg", None),
    ("red", None),
    ("hsl(0, 100%, 50%)", None),
    ("", None),
    ("rgb(1.2.3, 0, 0)", None),  # Swift's Double("1.2.3") is nil
    ("#fff\n", None),  # Swift trims spaces and tabs, not newlines
])
def test_css_color(text, want):
    assert css_color(text) == want


def test_opacity_multiplies_and_blend_is_opaque():
    assert opacity((1, 1, 1, 0.5), 0.5)[3] == 0.25
    assert blend((1, 0, 0, 0.2), (0, 1, 0, 1)) == (0.5, 0.5, 0, 1)


# -- PaletteParserTests ------------------------------------------------------------


def test_define_color_tokens():
    css = """
    @define-color fg #e0e0e0;
    @define-color fg-dim #a0a0a0;
    @define-color accent @blue;
    @define-color blue #89b4fa;
    @define-color edge alpha(@fg, 0.2);
    @define-color RED #f38ba8;
    @define-color yellow #f9e2af;
    * { font-family: "Not A Real Font", 'JetBrains Mono', monospace; }
    """
    p = palette_from_css(css, "/x/style.css")
    assert p.fg == rgb("#e0e0e0")
    assert p.fg_dim == rgb("#a0a0a0")
    assert p.faint == opacity(rgb("#a0a0a0"), 0.7)
    assert p.accent == rgb("#89b4fa")  # @name references resolve
    assert p.blue == rgb("#89b4fa")
    assert p.edge == opacity(rgb("#e0e0e0"), 0.2)  # alpha() over a reference
    assert p.red == rgb("#f38ba8")  # names are case-insensitive
    assert p.orange == blend(rgb("#f9e2af"), rgb("#f38ba8"))  # no orange: yellow/red midpoint
    assert p.green == MONO.green  # missing tokens fall back to mono
    assert p.veil == opacity(rgb("#e0e0e0"), 0.07)
    assert p.veil2 == opacity(rgb("#e0e0e0"), 0.13)
    assert p.on_accent == (0.06, 0.06, 0.06, 1)
    assert p.font_families == ["Not A Real Font", "JetBrains Mono", "monospace"]
    assert p.origin == "/x/style.css"


@pytest.mark.parametrize("alias,field", [
    ("foreground", "fg"), ("text", "fg"), ("fg0", "fg"),
    ("subtext0", "fg_dim"), ("muted", "fg_dim"), ("comment", "fg_dim"),
    ("border", "edge"), ("outline", "edge"),
    ("primary", "accent"), ("lavender", "accent"),
    ("on_accent", "on_accent"),
    ("success", "green"), ("color2", "green"),
    ("warning", "yellow"), ("peach", "yellow"), ("peach", "orange"),
    ("critical", "red"), ("color1", "red"),
    ("info", "blue"), ("sapphire", "blue"),
    ("mauve", "magenta"), ("purple", "magenta"),
    ("flamingo", "pink"), ("rosewater", "pink"),
])
def test_token_aliases(alias, field):
    fg_line = "" if alias in ("foreground", "text", "fg0") else "@define-color fg #ffffff;\n"
    p = palette_from_css(fg_line + "@define-color %s #123456;" % alias, "t")
    assert getattr(p, field) == rgb("#123456")


def test_fallbacks_without_define_color():
    css = """
    window#waybar { background: #000; color: #cdd6f4; }
    #workspaces button.focused { background-color: #f5c2e7; }
    """
    p = palette_from_css(css, "t")
    assert p.fg == rgb("#cdd6f4")  # window#waybar's color, not its background
    assert p.accent == rgb("#f5c2e7")  # the focused workspace button
    assert p.fg_dim == opacity(rgb("#cdd6f4"), 0.62)


def test_accent_falls_back_to_fg():
    p = palette_from_css("@define-color fg #abcdef;", "t")
    assert p.accent == rgb("#abcdef")
    assert p.font_families == []


@pytest.mark.parametrize("css", [
    "",
    "@define-color accent #fff;",
    "@define-color fg @missing;",
    "@define-color fg @fg;",  # self-reference stops at the depth limit
    "@define-color fg not-a-color;",
])
def test_no_foreground_means_no_palette(css):
    assert palette_from_css(css, "t") is None


def test_media_blocks_are_ignored():
    css = """
    @define-color fg #ffffff;
    @media (prefers-color-scheme: light) { @define-color fg #000000; * { color: red; } }
    @define-color accent #ff0000;
    """
    assert "#000000" not in strip_media(css)
    p = palette_from_css(css, "t")
    assert p.fg == WHITE
    assert p.accent == rgb("#ff0000")


@pytest.mark.parametrize("text,want", [
    ("a{} @media x { b { c: d; } } e{}", "a{}  e{}"),
    ("@media x { } @media y { z{} }tail", " tail"),
    ("before @media unterminated", "before "),
    ("no media here", "no media here"),
])
def test_strip_media(text, want):
    assert strip_media(text) == want


def test_font_families_keep_blank_entries_like_swift():
    assert font_families("* { font-family: a,, 'b' , ; }") == ["a", "b", ""]
    assert font_families("no fonts") == []


def test_parse_follows_imports_and_drops_comments(tmp_path):
    colors, style = tmp_path / "colors.css", tmp_path / "style.css"
    colors.write_text("@define-color fg #111111;\n@define-color accent #222222;\n")
    style.write_text('@import url("colors.css");\n/* @define-color fg #999999; */\n@define-color accent #333333;\n')
    p, files = parse(str(style))
    assert files == [str(style), str(colors)]
    assert p.fg == rgb("#111111")  # imported, and the commented-out rule is ignored
    assert p.accent == rgb("#333333")  # later rules win over imports
    assert parse(str(tmp_path / "missing.css")) is None


# -- internal/theme's fixtures -------------------------------------------------------


def fixture(*name):
    path = os.path.join(FIXTURES, *name)
    if not os.path.isfile(path):
        pytest.skip("internal/theme/testdata isn't in this checkout")
    return path


def test_noren_fixture_maps_one_to_one():
    path = fixture("noren", "style.css")
    p, files = parse(path)
    fg = rgb("#e6e9ef")
    assert p.fg == fg  # not the commented-out #ff0000, nor the @media #101010
    assert p.fg_dim == rgb("#a5adcb")
    assert p.faint == opacity(rgb("#a5adcb"), 0.7)
    assert p.edge == opacity(fg, 0.2)
    assert p.veil == rgb("rgba(230, 233, 239, 0.05)")
    assert p.veil2 == rgb("rgba(230, 233, 239, 10%)")
    assert (p.accent, p.on_accent) == (rgb("#8aadf4"), rgb("#0b0d12"))
    assert (p.green, p.yellow, p.orange, p.red) == (rgb("#a6da95"), rgb("#eed49f"), rgb("#f5a97f"), rgb("#ed8796"))
    assert (p.blue, p.magenta, p.pink) == (rgb("#7dc4e4"), rgb("#c6a0f6"), rgb("#f5bde6"))
    assert p.font_families == ["JetBrainsMono Nerd Font", "monospace"]
    assert files == [path, os.path.join(os.path.dirname(path), "palette.css")]


def test_catppuccin_fixture_uses_aliases():
    p, _ = parse(fixture("catppuccin.css"))
    fg = rgb("#cdd6f4")
    assert p.fg == fg
    assert p.fg_dim == rgb("#a6adc8")
    assert (p.edge, p.veil, p.veil2) == (opacity(fg, 0.14), opacity(fg, 0.07), opacity(fg, 0.13))
    assert p.accent == rgb("#b4befe")
    assert p.on_accent == (0.06, 0.06, 0.06, 1)
    assert (p.yellow, p.orange) == (rgb("#f9e2af"), rgb("#fab387"))
    assert (p.blue, p.magenta, p.pink) == (rgb("#74c7ec"), rgb("#cba6f7"), rgb("#f2cdcd"))


def test_stock_waybar_fixture_without_define_color():
    p, _ = parse(fixture("waybar.css"))
    assert p.fg == WHITE
    assert p.fg_dim == opacity(WHITE, 0.62)
    assert p.accent == rgb("#64727d")
    assert (p.green, p.red) == (MONO.green, MONO.red)
    assert p.orange == blend(MONO.yellow, MONO.red)
    assert p.font_families == ["FontAwesome", "Roboto", "Helvetica", "Arial", "sans-serif"]


def test_light_fixture_aliases():
    p, _ = parse(fixture("light.css"))
    assert p.fg == rgb("#2e3440")
    assert (p.yellow, p.red) == (rgb("#d08770"), rgb("#bf616a"))
    assert p.orange == blend(p.yellow, p.red)


def test_fixture_without_foreground_gives_no_palette():
    assert parse(fixture("nofg.css")) is None


def test_circular_imports_and_references_give_up_cleanly():
    p, files = parse(fixture("cycle", "a.css"))
    assert p.fg == rgb("#fafafa")  # via @text
    assert p.green == rgb("#00aa00")  # from the import
    assert p.accent == rgb("#fafafa")  # @loop never resolves, so accent falls back to fg
    assert len(files) == 2
