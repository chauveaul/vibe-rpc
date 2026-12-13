import AppKit
import SwiftUI

// MARK: - Tokens

/// VibeNotch's design tokens. The names follow noren's palette
/// (`@define-color fg`, `fg-dim`, `edge`, `veil`, `accent`…), so a noren style
/// sheet maps onto them one to one. The notch silhouette itself always stays
/// black: it has to melt into the hardware notch.
struct NotchTheme: Equatable {
    var fg: Color
    var fgDim: Color
    var faint: Color
    var edge: Color
    var veil: Color
    var veil2: Color
    var accent: Color
    var onAccent: Color
    var green: Color
    var yellow: Color
    var orange: Color
    var red: Color
    var blue: Color
    var magenta: Color
    var pink: Color
    /// Font family for numbers and monospaced text; nil means SF Mono.
    var monoFamily: String?
    /// Where the palette came from: "mono", or the style sheet's path.
    var origin: String = "mono"

    /// Island corner radius: makiwm's `geometry-corner-radius 12`, noren's 12px islands.
    static let islandRadius: CGFloat = 12
    /// Buttons and chips: noren's 8px module radius.
    static let controlRadius: CGFloat = 8

    /// The built-in monochrome glass, matching the vibe-rpc dashboard.
    static let mono = NotchTheme(
        fg: Color(white: 0.96),
        fgDim: Color(white: 0.66),
        faint: Color(white: 0.42),
        edge: Color.white.opacity(0.12),
        veil: Color.white.opacity(0.06),
        veil2: Color.white.opacity(0.11),
        accent: Color(white: 0.95),
        onAccent: Color(white: 0.04),
        green: Color(red: 0.29, green: 0.87, blue: 0.50),
        yellow: Color(red: 0.98, green: 0.80, blue: 0.08),
        orange: Color(red: 0.98, green: 0.57, blue: 0.24),
        red: Color(red: 0.97, green: 0.44, blue: 0.44),
        blue: Color(red: 0.55, green: 0.68, blue: 1.00),
        magenta: Color(red: 0.84, green: 0.58, blue: 0.98),
        pink: Color(red: 0.96, green: 0.52, blue: 0.72),
        monoFamily: nil
    )

    // MARK: Semantic colors

    /// Live-activity color per status.
    func statusColor(_ s: String) -> Color {
        switch s {
        case "working", "trigger": return green
        case "thinking": return blue
        case "compacting": return magenta
        case "dual": return pink
        case "notification": return yellow
        case "shipped": return accent
        default: return faint
        }
    }

    /// Banner accent for a 90 / 95 / 100 % usage-limit crossing.
    func limitColor(_ threshold: Int) -> Color {
        if threshold >= 100 { return red }
        if threshold >= 95 { return orange }
        return yellow
    }

    /// Meter fill: neutral until 80 %, then yellow, then red from 95 %.
    func meterColor(_ pct: Double) -> Color {
        if pct >= 0.95 { return red }
        if pct >= 0.8 { return yellow }
        return fg.opacity(0.85)
    }

    /// Stronger edges and dim text for Increase Contrast.
    func increasedContrast() -> NotchTheme {
        var t = self
        t.fgDim = fg.opacity(0.85)
        t.faint = fg.opacity(0.7)
        t.edge = fg.opacity(0.45)
        t.veil = fg.opacity(0.1)
        t.veil2 = fg.opacity(0.18)
        return t
    }

    // MARK: Fonts

    func mono(_ size: CGFloat, _ weight: Font.Weight = .regular) -> Font {
        if let family = monoFamily, let font = FontCache.font(family: family, size: size, weight: weight) {
            return Font(font as CTFont)
        }
        return .system(size: size, weight: weight, design: .monospaced)
    }
}

private enum FontCache {
    nonisolated(unsafe) private static var cache: [String: NSFont] = [:]
    private static let lock = NSLock()

    static func font(family: String, size: CGFloat, weight: Font.Weight) -> NSFont? {
        let key = "\(family)|\(size)|\(weight)"
        lock.lock()
        defer { lock.unlock() }
        if let f = cache[key] { return f }
        // NSFontManager weights run 0–15: 5 regular, 6 medium, 8 semibold, 9 bold.
        let w: Int
        switch weight {
        case .medium: w = 6
        case .semibold: w = 8
        case .bold: w = 9
        case .heavy, .black: w = 11
        default: w = 5
        }
        guard let f = NSFontManager.shared.font(withFamily: family, traits: [], weight: w, size: size) else { return nil }
        cache[key] = f
        return f
    }
}

struct NotchThemeKey: EnvironmentKey {
    static let defaultValue = NotchTheme.mono
}

extension EnvironmentValues {
    var notchTheme: NotchTheme {
        get { self[NotchThemeKey.self] }
        set { self[NotchThemeKey.self] = newValue }
    }
}

// MARK: - Motion

enum Motion {
    static var reduce: Bool { NSWorkspace.shared.accessibilityDisplayShouldReduceMotion }
    /// The shape morph and banner springs; a short fade with Reduce Motion.
    static var standard: Animation {
        reduce ? .easeInOut(duration: 0.18) : .spring(response: 0.38, dampingFraction: 0.82)
    }
}

// MARK: - noren style sheets

/// Reads a waybar / noren style sheet into a NotchTheme: `@define-color`
/// tokens first (following `@import`s, skipping `@media` light variants), then
/// what themes without them still say: `window#waybar { color }`, the focused
/// workspace button's background and the `font-family`.
enum PaletteParser {
    struct Result {
        var theme: NotchTheme
        var files: [String]
    }

    static func parse(stylePath: String) -> Result? {
        var files: [String] = []
        let css = load(path: stylePath, depth: 0, files: &files)
        guard !css.isEmpty else { return nil }
        let flat = stripMedia(css)

        var defs: [String: String] = [:]
        for m in matches(#"@define-color\s+([A-Za-z0-9_-]+)\s+([^;]+);"#, in: flat) {
            defs[m[1].lowercased()] = m[2].trimmingCharacters(in: .whitespaces)
        }
        func color(_ raw: String?, depth: Int = 0) -> Color? {
            guard var v = raw?.trimmingCharacters(in: .whitespaces), depth < 8 else { return nil }
            if v.hasPrefix("@") {
                v.removeFirst()
                return color(defs[v.lowercased()], depth: depth + 1)
            }
            if let m = matches(#"^alpha\(\s*([^,]+?)\s*,\s*([0-9.]+)\s*\)$"#, in: v).first,
               let base = color(m[1], depth: depth + 1), let a = Double(m[2]) {
                return base.opacity(a)
            }
            return CSSColor.parse(v)
        }
        func token(_ names: [String]) -> Color? {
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
        let m = NotchTheme.mono
        let yellow = token(["yellow", "warning", "peach", "color3"]) ?? m.yellow
        let red = token(["red", "critical", "error", "color1"]) ?? m.red
        let fgDim = token(["fg-dim", "fg_dim", "subtext0", "subtext", "muted", "comment"]) ?? fg.opacity(0.62)
        let theme = NotchTheme(
            fg: fg,
            fgDim: fgDim,
            faint: fgDim.opacity(0.7),
            edge: token(["edge", "border", "outline"]) ?? fg.opacity(0.14),
            veil: token(["veil"]) ?? fg.opacity(0.07),
            veil2: token(["veil2"]) ?? fg.opacity(0.13),
            accent: token(["accent", "primary", "active", "lavender"]) ?? activeButton ?? fg,
            onAccent: token(["on-accent", "on_accent"]) ?? Color(white: 0.06),
            green: token(["green", "success", "color2"]) ?? m.green,
            yellow: yellow,
            orange: token(["orange", "peach"]) ?? Color.blend(yellow, red),
            red: red,
            blue: token(["blue", "info", "sapphire", "color4"]) ?? m.blue,
            magenta: token(["magenta", "purple", "mauve", "color5"]) ?? m.magenta,
            pink: token(["pink", "flamingo", "rosewater"]) ?? m.pink,
            monoFamily: fontFamily(in: flat),
            origin: stylePath
        )
        return Result(theme: theme, files: files)
    }

    /// The file plus its `@import`s, imports first so later rules win.
    private static func load(path: String, depth: Int, files: inout [String]) -> String {
        guard depth < 5, !files.contains(path),
              let text = try? String(contentsOfFile: path, encoding: .utf8) else { return "" }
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
    static func stripMedia(_ css: String) -> String {
        var s = css
        while let r = s.range(of: "@media") {
            guard let open = s[r.upperBound...].firstIndex(of: "{") else { s.removeSubrange(r.lowerBound...); break }
            var depth = 0
            var end = s.endIndex
            var i = open
            while i < s.endIndex {
                if s[i] == "{" { depth += 1 }
                if s[i] == "}" { depth -= 1; if depth == 0 { end = s.index(after: i); break } }
                i = s.index(after: i)
            }
            s.removeSubrange(r.lowerBound..<end)
        }
        return s
    }

    /// The first installed family in the first `font-family` list.
    private static func fontFamily(in css: String) -> String? {
        guard let list = matches(#"font-family\s*:\s*([^;]+);"#, in: css).first?[1] else { return nil }
        let installed = Set(NSFontManager.shared.availableFontFamilies)
        for raw in list.split(separator: ",") {
            let name = raw.trimmingCharacters(in: .whitespaces).trimmingCharacters(in: CharacterSet(charactersIn: "\"'"))
            if installed.contains(name) { return name }
        }
        return nil
    }

    private static func decl(_ prop: String, in block: String) -> String? {
        matches(#"(?:^|[;\s])"# + NSRegularExpression.escapedPattern(for: prop) + #"\s*:\s*([^;]+);"#, in: block).first?[1]
    }

    static func matches(_ pattern: String, in s: String) -> [[String]] {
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

enum CSSColor {
    static func parse(_ raw: String) -> Color? {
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
            return Color(.sRGB, red: r, green: g, blue: b, opacity: a)
        }
        if let m = PaletteParser.matches(#"^rgba?\(\s*([0-9.]+)\s*,\s*([0-9.]+)\s*,\s*([0-9.]+)\s*(?:,\s*([0-9.]+%?)\s*)?\)$"#, in: v).first,
           let r = Double(m[1]), let g = Double(m[2]), let b = Double(m[3]) {
            var a = 1.0
            if !m[4].isEmpty {
                a = m[4].hasSuffix("%") ? (Double(m[4].dropLast()) ?? 100) / 100 : (Double(m[4]) ?? 1)
            }
            return Color(.sRGB, red: r / 255, green: g / 255, blue: b / 255, opacity: a)
        }
        return nil
    }
}

extension Color {
    static func blend(_ a: Color, _ b: Color) -> Color {
        let x = NSColor(a).usingColorSpace(.sRGB) ?? .white
        let y = NSColor(b).usingColorSpace(.sRGB) ?? .white
        return Color(.sRGB, red: (x.redComponent + y.redComponent) / 2,
                     green: (x.greenComponent + y.greenComponent) / 2,
                     blue: (x.blueComponent + y.blueComponent) / 2, opacity: 1)
    }
}
