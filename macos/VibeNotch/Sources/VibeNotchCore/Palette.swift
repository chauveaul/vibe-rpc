import Foundation

// MARK: - Colors

/// An sRGB color with straight (not premultiplied) alpha. The app turns it
/// into a SwiftUI Color; keeping it plain here lets the parsing be tested
/// without AppKit.
public struct RGBA: Equatable, Sendable {
    public var red: Double
    public var green: Double
    public var blue: Double
    public var alpha: Double

    public init(red: Double, green: Double, blue: Double, alpha: Double = 1) {
        self.red = red
        self.green = green
        self.blue = blue
        self.alpha = alpha
    }

    public init(white: Double, alpha: Double = 1) {
        self.init(red: white, green: white, blue: white, alpha: alpha)
    }

    public static let white = RGBA(white: 1)
    public static let black = RGBA(white: 0)
    public static let clear = RGBA(white: 0, alpha: 0)

    /// Like SwiftUI's `Color.opacity`: multiplies the alpha it already has.
    public func opacity(_ factor: Double) -> RGBA {
        RGBA(red: red, green: green, blue: blue, alpha: alpha * factor)
    }

    /// The opaque midpoint of two colors (the fallback orange between yellow and red).
    public static func blend(_ a: RGBA, _ b: RGBA) -> RGBA {
        RGBA(red: (a.red + b.red) / 2, green: (a.green + b.green) / 2, blue: (a.blue + b.blue) / 2, alpha: 1)
    }
}

// MARK: - Palette

/// VibeNotch's color tokens. The names follow noren's palette
/// (`@define-color fg`, `fg-dim`, `edge`, `veil`, `accent`…), so a noren style
/// sheet maps onto them one to one. The app wraps it in NotchTheme.
public struct Palette: Equatable, Sendable {
    public var fg: RGBA
    public var fgDim: RGBA
    public var faint: RGBA
    public var edge: RGBA
    public var veil: RGBA
    public var veil2: RGBA
    public var accent: RGBA
    public var onAccent: RGBA
    public var green: RGBA
    public var yellow: RGBA
    public var orange: RGBA
    public var red: RGBA
    public var blue: RGBA
    public var magenta: RGBA
    public var pink: RGBA
    /// The style sheet's first `font-family` list, in order. The app picks
    /// the first one that is installed; empty means SF Mono.
    public var fontFamilies: [String]
    /// Where the palette came from: "mono", or the style sheet's path.
    public var origin: String

    public init(
        fg: RGBA, fgDim: RGBA, faint: RGBA, edge: RGBA, veil: RGBA, veil2: RGBA, accent: RGBA,
        onAccent: RGBA, green: RGBA, yellow: RGBA, orange: RGBA, red: RGBA, blue: RGBA,
        magenta: RGBA, pink: RGBA, fontFamilies: [String] = [], origin: String = "mono"
    ) {
        self.fg = fg
        self.fgDim = fgDim
        self.faint = faint
        self.edge = edge
        self.veil = veil
        self.veil2 = veil2
        self.accent = accent
        self.onAccent = onAccent
        self.green = green
        self.yellow = yellow
        self.orange = orange
        self.red = red
        self.blue = blue
        self.magenta = magenta
        self.pink = pink
        self.fontFamilies = fontFamilies
        self.origin = origin
    }

    /// The built-in monochrome glass, matching the vibe-rpc dashboard.
    public static let mono = Palette(
        fg: RGBA(white: 0.96),
        fgDim: RGBA(white: 0.66),
        faint: RGBA(white: 0.42),
        edge: RGBA.white.opacity(0.12),
        veil: RGBA.white.opacity(0.06),
        veil2: RGBA.white.opacity(0.11),
        accent: RGBA(white: 0.95),
        onAccent: RGBA(white: 0.04),
        green: RGBA(red: 0.29, green: 0.87, blue: 0.50),
        yellow: RGBA(red: 0.98, green: 0.80, blue: 0.08),
        orange: RGBA(red: 0.98, green: 0.57, blue: 0.24),
        red: RGBA(red: 0.97, green: 0.44, blue: 0.44),
        blue: RGBA(red: 0.55, green: 0.68, blue: 1.00),
        magenta: RGBA(red: 0.84, green: 0.58, blue: 0.98),
        pink: RGBA(red: 0.96, green: 0.52, blue: 0.72)
    )
}

// MARK: - noren style sheets

/// Reads a waybar / noren style sheet into a Palette: `@define-color` tokens
/// first (following `@import`s, skipping `@media` light variants), then what
/// themes without them still say: `window#waybar { color }`, the focused
/// workspace button's background and the `font-family`.
public enum PaletteParser {
    public struct Result {
        public var palette: Palette
        /// The style sheet and every file it imports, to watch for edits.
        public var files: [String]
    }

    public static func parse(stylePath: String) -> Result? {
        var files: [String] = []
        let css = load(path: stylePath, depth: 0, files: &files)
        guard !css.isEmpty, let palette = palette(css: css, origin: stylePath) else { return nil }
        return Result(palette: palette, files: files)
    }

    /// The palette in already-loaded CSS (imports inlined, comments removed);
    /// nil when it names no foreground color.
    public static func palette(css: String, origin: String) -> Palette? {
        let flat = stripMedia(css)

        var defs: [String: String] = [:]
        for m in matches(#"@define-color\s+([A-Za-z0-9_-]+)\s+([^;]+);"#, in: flat) {
            defs[m[1].lowercased()] = m[2].trimmingCharacters(in: .whitespaces)
        }
        func color(_ raw: String?, depth: Int = 0) -> RGBA? {
            guard var v = raw?.trimmingCharacters(in: .whitespaces), depth < 8 else { return nil }
            if v.hasPrefix("@") {
                v.removeFirst()
                return color(defs[v.lowercased()], depth: depth + 1)
            }
            if let m = matches(#"^alpha\(\s*([^,]+?)\s*,\s*([0-9.]+)\s*\)$"#, in: v).first,
                let base = color(m[1], depth: depth + 1), let a = Double(m[2])
            {
                return base.opacity(a)
            }
            return CSSColor.parse(v)
        }
        func token(_ names: [String]) -> RGBA? {
            for n in names { if let c = color(defs[n]) { return c } }
            return nil
        }
        let waybarColor = matches(#"window#waybar\s*\{([^}]*)\}"#, in: flat)
            .compactMap { decl("color", in: $0[1]) }.first.flatMap { color($0) }
        let activeButton = matches(#"#workspaces\s+button\.(?:focused|active)[^{]*\{([^}]*)\}"#, in: flat)
            .compactMap { decl("background-color", in: $0[1]) ?? decl("background", in: $0[1]) }
            .first.flatMap { color($0) }

        // Without a foreground there is no palette to speak of.
        guard let fg = token(["fg", "foreground", "text", "fg0"]) ?? waybarColor else { return nil }
        let m = Palette.mono
        let yellow = token(["yellow", "warning", "peach", "color3"]) ?? m.yellow
        let red = token(["red", "critical", "error", "color1"]) ?? m.red
        let fgDim = token(["fg-dim", "fg_dim", "subtext0", "subtext", "muted", "comment"]) ?? fg.opacity(0.62)
        return Palette(
            fg: fg,
            fgDim: fgDim,
            faint: fgDim.opacity(0.7),
            edge: token(["edge", "border", "outline"]) ?? fg.opacity(0.14),
            veil: token(["veil"]) ?? fg.opacity(0.07),
            veil2: token(["veil2"]) ?? fg.opacity(0.13),
            accent: token(["accent", "primary", "active", "lavender"]) ?? activeButton ?? fg,
            onAccent: token(["on-accent", "on_accent"]) ?? RGBA(white: 0.06),
            green: token(["green", "success", "color2"]) ?? m.green,
            yellow: yellow,
            orange: token(["orange", "peach"]) ?? RGBA.blend(yellow, red),
            red: red,
            blue: token(["blue", "info", "sapphire", "color4"]) ?? m.blue,
            magenta: token(["magenta", "purple", "mauve", "color5"]) ?? m.magenta,
            pink: token(["pink", "flamingo", "rosewater"]) ?? m.pink,
            fontFamilies: fontFamilies(in: flat),
            origin: origin
        )
    }

    /// The file plus its `@import`s, imports first so later rules win.
    private static func load(path: String, depth: Int, files: inout [String]) -> String {
        guard depth < 5, !files.contains(path),
            let text = try? String(contentsOfFile: path, encoding: .utf8)
        else { return "" }
        files.append(path)
        let clean = text.replacingOccurrences(of: #"/\*[\s\S]*?\*/"#, with: "", options: .regularExpression)
        let dir = (path as NSString).deletingLastPathComponent
        var out = ""
        for m in matches(#"@import\s+(?:url\()?\s*["']?([^"')]+)["']?\s*\)?\s*;"#, in: clean) {
            let target = m[1].hasPrefix("/") ? m[1] : (dir as NSString).appendingPathComponent(m[1])
            out += load(path: (target as NSString).expandingTildeInPath, depth: depth + 1, files: &files) + "\n"
        }
        return out + clean
    }

    /// Drops `@media { … }` blocks: the notch is always dark, so light variants don't apply.
    public static func stripMedia(_ css: String) -> String {
        var s = css
        while let r = s.range(of: "@media") {
            guard let open = s[r.upperBound...].firstIndex(of: "{") else {
                s.removeSubrange(r.lowerBound...)
                break
            }
            var depth = 0
            var end = s.endIndex
            var i = open
            while i < s.endIndex {
                if s[i] == "{" { depth += 1 }
                if s[i] == "}" {
                    depth -= 1
                    if depth == 0 {
                        end = s.index(after: i)
                        break
                    }
                }
                i = s.index(after: i)
            }
            s.removeSubrange(r.lowerBound..<end)
        }
        return s
    }

    /// The names in the first `font-family` list, unquoted, in order.
    public static func fontFamilies(in css: String) -> [String] {
        guard let list = matches(#"font-family\s*:\s*([^;]+);"#, in: css).first?[1] else { return [] }
        return list.split(separator: ",").map {
            $0.trimmingCharacters(in: .whitespaces).trimmingCharacters(in: CharacterSet(charactersIn: "\"'"))
        }
    }

    private static func decl(_ prop: String, in block: String) -> String? {
        matches(#"(?:^|[;\s])"# + NSRegularExpression.escapedPattern(for: prop) + #"\s*:\s*([^;]+);"#, in: block).first?[1]
    }

    /// Every match of `pattern` (case-insensitive) in `s`, each as its capture
    /// groups with the whole match first; a group that didn't take part is "".
    public static func matches(_ pattern: String, in s: String) -> [[String]] {
        guard let re = try? NSRegularExpression(pattern: pattern, options: [.caseInsensitive]) else { return [] }
        let ns = s as NSString
        return re.matches(in: s, range: NSRange(location: 0, length: ns.length)).map { m in
            (0..<m.numberOfRanges).map { i in
                let r = m.range(at: i)
                return r.location == NSNotFound ? "" : ns.substring(with: r)
            }
        }
    }
}

/// The CSS color syntaxes GTK style sheets use: `#rgb[a]`, `#rrggbb[aa]`,
/// `rgb()` / `rgba()` and a few names.
public enum CSSColor {
    public static func parse(_ raw: String) -> RGBA? {
        let v = raw.trimmingCharacters(in: .whitespaces).lowercased()
        switch v {
        case "white": return .white
        case "black": return .black
        case "transparent": return .clear
        default: break
        }
        if v.hasPrefix("#") {
            let hex = String(v.dropFirst())
            guard hex.allSatisfy(\.isHexDigit) else { return nil }
            let full: String
            switch hex.count {
            case 3, 4: full = hex.map { "\($0)\($0)" }.joined()
            case 6, 8: full = hex
            default: return nil
            }
            guard let n = UInt64(full, radix: 16) else { return nil }
            let has = full.count == 8
            let r = Double((n >> (has ? 24 : 16)) & 0xff) / 255
            let g = Double((n >> (has ? 16 : 8)) & 0xff) / 255
            let b = Double((n >> (has ? 8 : 0)) & 0xff) / 255
            let a = has ? Double(n & 0xff) / 255 : 1
            return RGBA(red: r, green: g, blue: b, alpha: a)
        }
        if let m = PaletteParser.matches(#"^rgba?\(\s*([0-9.]+)\s*,\s*([0-9.]+)\s*,\s*([0-9.]+)\s*(?:,\s*([0-9.]+%?)\s*)?\)$"#, in: v).first,
            let r = Double(m[1]), let g = Double(m[2]), let b = Double(m[3])
        {
            var a = 1.0
            if !m[4].isEmpty {
                a = m[4].hasSuffix("%") ? (Double(m[4].dropLast()) ?? 100) / 100 : (Double(m[4]) ?? 1)
            }
            return RGBA(red: r / 255, green: g / 255, blue: b / 255, alpha: a)
        }
        return nil
    }
}

// MARK: - noren config

/// The two numbers VibeNotch reads from noren's JSONC config to size its ears.
public enum NorenConfig {
    /// Ears end one `spacing` (at least 6 pt) before noren's islands, which
    /// start `notch-margin` from the notch; clamped so they stay usable.
    public static func earWidth(margin: Double?, spacing: Double?) -> CGFloat {
        let margin = CGFloat(margin ?? 80)
        let spacing = CGFloat(spacing ?? 4)
        return max(48, min(96, margin - max(spacing, 6)))
    }

    /// First `"key": <number>` in the config file or its `include`s (comments skipped).
    public static func number(_ key: String, config: String) -> Double? {
        var files = [config]
        var i = 0
        while i < files.count, i < 8 {
            guard let text = try? String(contentsOfFile: files[i], encoding: .utf8) else {
                i += 1
                continue
            }
            if let n = number(key, inText: text) { return n }
            let dir = (files[i] as NSString).deletingLastPathComponent
            for p in includes(inText: text) {
                var p = (p as NSString).expandingTildeInPath
                if !p.hasPrefix("/") { p = (dir as NSString).appendingPathComponent(p) }
                if !files.contains(p) { files.append(p) }
            }
            i += 1
        }
        return nil
    }

    /// First `"key": <number>` in one file's text, ignoring `//` comment lines.
    public static func number(_ key: String, inText text: String) -> Double? {
        let lines = uncommented(text)
        guard let m = PaletteParser.matches("\"" + NSRegularExpression.escapedPattern(for: key) + #""\s*:\s*([0-9.]+)"#, in: lines).first else {
            return nil
        }
        return Double(m[1])
    }

    /// The paths in one file's `"include": [ … ]` lists, as written.
    public static func includes(inText text: String) -> [String] {
        let lines = uncommented(text)
        return PaletteParser.matches(#""include"\s*:\s*\[([^\]]*)\]"#, in: lines).flatMap { inc in
            PaletteParser.matches(#""([^"]+)""#, in: inc[1]).map { $0[1] }
        }
    }

    private static func uncommented(_ text: String) -> String {
        text.split(separator: "\n", omittingEmptySubsequences: false)
            .filter { !$0.trimmingCharacters(in: .whitespaces).hasPrefix("//") }
            .joined(separator: "\n")
    }
}
