import XCTest

@testable import VibeNotchCore

final class CSSColorTests: XCTestCase {
    func testParse() {
        // (input, expected; nil when it isn't a color)
        let cases: [(String, RGBA?)] = [
            ("white", .white),
            ("  Black ", .black),
            ("transparent", .clear),
            ("#fff", RGBA(red: 1, green: 1, blue: 1)),
            ("#f008", RGBA(red: 1, green: 0, blue: 0, alpha: 0x88 / 255.0)),
            ("#336699", RGBA(red: 0x33 / 255.0, green: 0x66 / 255.0, blue: 0x99 / 255.0)),
            ("#33669980", RGBA(red: 0x33 / 255.0, green: 0x66 / 255.0, blue: 0x99 / 255.0, alpha: 0x80 / 255.0)),
            ("#ABCDEF", RGBA(red: 0xab / 255.0, green: 0xcd / 255.0, blue: 0xef / 255.0)),
            ("rgb(255, 0, 51)", RGBA(red: 1, green: 0, blue: 51 / 255.0)),
            ("rgba(0,0,0,0.5)", RGBA(red: 0, green: 0, blue: 0, alpha: 0.5)),
            ("RGBA(255, 255, 255, 25%)", RGBA(red: 1, green: 1, blue: 1, alpha: 0.25)),
            ("#12345", nil),
            ("#ggg", nil),
            ("red", nil),
            ("hsl(0, 100%, 50%)", nil),
            ("", nil),
        ]
        for (input, want) in cases {
            XCTAssertEqual(CSSColor.parse(input), want, input)
        }
    }

    func testOpacityMultipliesAndBlendIsOpaque() {
        XCTAssertEqual(RGBA(white: 1, alpha: 0.5).opacity(0.5).alpha, 0.25)
        XCTAssertEqual(
            RGBA.blend(RGBA(red: 1, green: 0, blue: 0, alpha: 0.2), RGBA(red: 0, green: 1, blue: 0)),
            RGBA(red: 0.5, green: 0.5, blue: 0))
    }
}

final class PaletteParserTests: XCTestCase {
    private func rgb(_ hex: String) -> RGBA { CSSColor.parse(hex)! }

    func testDefineColorTokens() throws {
        let css = """
            @define-color fg #e0e0e0;
            @define-color fg-dim #a0a0a0;
            @define-color accent @blue;
            @define-color blue #89b4fa;
            @define-color edge alpha(@fg, 0.2);
            @define-color RED #f38ba8;
            @define-color yellow #f9e2af;
            * { font-family: "Not A Real Font", 'JetBrains Mono', monospace; }
            """
        let p = try XCTUnwrap(PaletteParser.palette(css: css, origin: "/x/style.css"))
        XCTAssertEqual(p.fg, rgb("#e0e0e0"))
        XCTAssertEqual(p.fgDim, rgb("#a0a0a0"))
        XCTAssertEqual(p.faint, rgb("#a0a0a0").opacity(0.7))
        XCTAssertEqual(p.accent, rgb("#89b4fa"), "@name references resolve")
        XCTAssertEqual(p.blue, rgb("#89b4fa"))
        XCTAssertEqual(p.edge, rgb("#e0e0e0").opacity(0.2), "alpha() over a reference")
        XCTAssertEqual(p.red, rgb("#f38ba8"), "names are case-insensitive")
        XCTAssertEqual(p.orange, RGBA.blend(rgb("#f9e2af"), rgb("#f38ba8")), "no orange: yellow/red midpoint")
        XCTAssertEqual(p.green, Palette.mono.green, "missing tokens fall back to mono")
        XCTAssertEqual(p.veil, rgb("#e0e0e0").opacity(0.07))
        XCTAssertEqual(p.veil2, rgb("#e0e0e0").opacity(0.13))
        XCTAssertEqual(p.onAccent, RGBA(white: 0.06))
        XCTAssertEqual(p.fontFamilies, ["Not A Real Font", "JetBrains Mono", "monospace"])
        XCTAssertEqual(p.origin, "/x/style.css")
    }

    func testTokenAliases() throws {
        // (alias defined, the palette field it should fill)
        let cases: [(String, KeyPath<Palette, RGBA>)] = [
            ("foreground", \.fg), ("text", \.fg), ("fg0", \.fg),
            ("subtext0", \.fgDim), ("muted", \.fgDim), ("comment", \.fgDim),
            ("border", \.edge), ("outline", \.edge),
            ("primary", \.accent), ("lavender", \.accent),
            ("on_accent", \.onAccent),
            ("success", \.green), ("color2", \.green),
            ("warning", \.yellow), ("peach", \.yellow), ("peach", \.orange),
            ("critical", \.red), ("color1", \.red),
            ("info", \.blue), ("sapphire", \.blue),
            ("mauve", \.magenta), ("purple", \.magenta),
            ("flamingo", \.pink), ("rosewater", \.pink),
        ]
        for (alias, field) in cases {
            let fgLine = ["foreground", "text", "fg0"].contains(alias) ? "" : "@define-color fg #ffffff;\n"
            let css = fgLine + "@define-color \(alias) #123456;"
            let p = try XCTUnwrap(PaletteParser.palette(css: css, origin: "t"), alias)
            XCTAssertEqual(p[keyPath: field], rgb("#123456"), alias)
        }
    }

    func testFallbacksWithoutDefineColor() throws {
        let css = """
            window#waybar { background: #000; color: #cdd6f4; }
            #workspaces button.focused { background-color: #f5c2e7; }
            """
        let p = try XCTUnwrap(PaletteParser.palette(css: css, origin: "t"))
        XCTAssertEqual(p.fg, rgb("#cdd6f4"), "window#waybar's color, not its background")
        XCTAssertEqual(p.accent, rgb("#f5c2e7"), "the focused workspace button")
        XCTAssertEqual(p.fgDim, rgb("#cdd6f4").opacity(0.62))
    }

    func testAccentFallsBackToFg() throws {
        let p = try XCTUnwrap(PaletteParser.palette(css: "@define-color fg #abcdef;", origin: "t"))
        XCTAssertEqual(p.accent, rgb("#abcdef"))
        XCTAssertEqual(p.fontFamilies, [])
    }

    func testNoForegroundMeansNoPalette() {
        let cases = [
            "",
            "@define-color accent #fff;",
            "@define-color fg @missing;",
            "@define-color fg @fg;",  // self-reference stops at the depth limit
            "@define-color fg not-a-color;",
        ]
        for css in cases {
            XCTAssertNil(PaletteParser.palette(css: css, origin: "t"), css)
        }
    }

    func testMediaBlocksAreIgnored() throws {
        let css = """
            @define-color fg #ffffff;
            @media (prefers-color-scheme: light) { @define-color fg #000000; * { color: red; } }
            @define-color accent #ff0000;
            """
        XCTAssertFalse(PaletteParser.stripMedia(css).contains("#000000"))
        let p = try XCTUnwrap(PaletteParser.palette(css: css, origin: "t"))
        XCTAssertEqual(p.fg, .white)
        XCTAssertEqual(p.accent, rgb("#ff0000"))
    }

    func testStripMedia() {
        let cases: [(String, String)] = [
            ("a{} @media x { b { c: d; } } e{}", "a{}  e{}"),
            ("@media x { } @media y { z{} }tail", " tail"),
            ("before @media unterminated", "before "),
            ("no media here", "no media here"),
        ]
        for (input, want) in cases {
            XCTAssertEqual(PaletteParser.stripMedia(input), want, input)
        }
    }

    func testParseFollowsImportsAndDropsComments() throws {
        let dir = FileManager.default.temporaryDirectory.appendingPathComponent("vibenotch-tests-\(UUID().uuidString)")
        try FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
        defer { try? FileManager.default.removeItem(at: dir) }
        let colors = dir.appendingPathComponent("colors.css")
        let style = dir.appendingPathComponent("style.css")
        try "@define-color fg #111111;\n@define-color accent #222222;\n".write(to: colors, atomically: true, encoding: .utf8)
        try """
        @import url("colors.css");
        /* @define-color fg #999999; */
        @define-color accent #333333;
        """.write(to: style, atomically: true, encoding: .utf8)

        let r = try XCTUnwrap(PaletteParser.parse(stylePath: style.path))
        XCTAssertEqual(r.files, [style.path, colors.path])
        XCTAssertEqual(r.palette.fg, rgb("#111111"), "imported, and the commented-out rule is ignored")
        XCTAssertEqual(r.palette.accent, rgb("#333333"), "later rules win over imports")
        XCTAssertNil(PaletteParser.parse(stylePath: dir.appendingPathComponent("missing.css").path))
    }
}

final class NorenConfigTests: XCTestCase {
    func testEarWidth() {
        // (notch-margin, spacing, ear width)
        let cases: [(Double?, Double?, CGFloat)] = [
            (nil, nil, 74),  // defaults 80 / 4, spacing floored at 6
            (80, 10, 70),
            (60, 2, 54),
            (40, 4, 48),  // clamped up
            (200, 4, 96),  // clamped down
        ]
        for (margin, spacing, want) in cases {
            XCTAssertEqual(NorenConfig.earWidth(margin: margin, spacing: spacing), want, "\(String(describing: margin))/\(String(describing: spacing))")
        }
    }

    func testNumberInText() {
        let text = """
            {
              // "notch-margin": 10,
              "notch-margin": 64.5,
              "spacing" : 8
            }
            """
        XCTAssertEqual(NorenConfig.number("notch-margin", inText: text), 64.5)
        XCTAssertEqual(NorenConfig.number("spacing", inText: text), 8)
        XCTAssertNil(NorenConfig.number("height", inText: text))
        XCTAssertEqual(NorenConfig.includes(inText: #""include": ["a.jsonc", "~/b.jsonc"]"#), ["a.jsonc", "~/b.jsonc"])
    }

    func testNumberFollowsIncludes() throws {
        let dir = FileManager.default.temporaryDirectory.appendingPathComponent("vibenotch-tests-\(UUID().uuidString)")
        try FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
        defer { try? FileManager.default.removeItem(at: dir) }
        let main = dir.appendingPathComponent("config.jsonc")
        try #"{ "include": ["extra.jsonc"], "spacing": 5 }"#.write(to: main, atomically: true, encoding: .utf8)
        try #"{ "notch-margin": 72 }"#.write(to: dir.appendingPathComponent("extra.jsonc"), atomically: true, encoding: .utf8)
        XCTAssertEqual(NorenConfig.number("spacing", config: main.path), 5)
        XCTAssertEqual(NorenConfig.number("notch-margin", config: main.path), 72)
        XCTAssertNil(NorenConfig.number("height", config: main.path))
    }
}
