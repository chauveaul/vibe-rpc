import AppKit
import SwiftUI
import VibeNotchCore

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
    static let islandRadius: CGFloat = NotchRadius.island
    /// Buttons and chips: noren's 8px module radius.
    static let controlRadius: CGFloat = NotchRadius.control

    /// The built-in monochrome glass, matching the vibe-rpc dashboard.
    static let mono = NotchTheme(palette: .mono)

    /// Draws a palette parsed in VibeNotchCore. Its font is the first family
    /// of the style sheet's list that is installed here.
    init(palette p: Palette) {
        fg = Color(p.fg)
        fgDim = Color(p.fgDim)
        faint = Color(p.faint)
        edge = Color(p.edge)
        veil = Color(p.veil)
        veil2 = Color(p.veil2)
        accent = Color(p.accent)
        onAccent = Color(p.onAccent)
        green = Color(p.green)
        yellow = Color(p.yellow)
        orange = Color(p.orange)
        red = Color(p.red)
        blue = Color(p.blue)
        magenta = Color(p.magenta)
        pink = Color(p.pink)
        if p.fontFamilies.isEmpty {
            monoFamily = nil
        } else {
            let installed = Set(NSFontManager.shared.availableFontFamilies)
            monoFamily = p.fontFamilies.first(where: installed.contains)
        }
        origin = p.origin
    }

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
        reduce ? .easeInOut(duration: 0.18) : .spring(response: 0.38, dampingFraction: 0.80)
    }
    /// Liquid row-to-row flyout glide along the vertical sidebar.
    static var liquidGlide: Animation {
        reduce ? .easeInOut(duration: 0.14) : .spring(response: 0.32, dampingFraction: 0.82)
    }
    /// Quick crisp spring for button/pill state switches.
    static var micro: Animation {
        reduce ? .easeInOut(duration: 0.12) : .spring(response: 0.24, dampingFraction: 0.84)
    }
}

// MARK: - Coding Tool Brand Colors

extension ModelProvider {
    /// Each coding tool's signature brand color:
    /// - Claude Code: Anthropic terracotta (#D97757)
    /// - Antigravity / Gemini: Google Antigravity blue (#4E8FF7)
    /// - Codex / OpenAI: OpenAI emerald (#10A37F)
    /// - GitHub Copilot: Copilot indigo-violet (#8B5CF6)
    /// - OpenCode: Electric cyan (#38BDF8)
    /// - jcode: Warm amber-gold (#F59E0B)
    var ringColor: Color {
        switch self {
        case .claude: return Color(red: 0.851, green: 0.467, blue: 0.341)  // #D97757 Anthropic terracotta
        case .gemini: return Color(red: 0.306, green: 0.561, blue: 0.969)  // #4E8FF7 Antigravity / Google blue
        case .openai: return Color(red: 0.063, green: 0.639, blue: 0.498)  // #10A37F OpenAI emerald
        case .copilot: return Color(red: 0.545, green: 0.361, blue: 0.965)  // #8B5CF6 GitHub Copilot violet
        case .opencode: return Color(red: 0.220, green: 0.741, blue: 0.973)  // #38BDF8 OpenCode cyan
        case .jcode: return Color(red: 0.961, green: 0.620, blue: 0.043)  // #F59E0B jcode amber-gold
        case .other: return Color(red: 0.631, green: 0.631, blue: 0.667)  // #A1A1AA neutral silver
        }
    }

    /// Signature brand gradient along each coding tool's circular progress ring.
    var ringGradient: LinearGradient {
        let colors: [Color]
        switch self {
        case .claude:
            colors = [Color(red: 0.910, green: 0.545, blue: 0.412), Color(red: 0.851, green: 0.467, blue: 0.341)]
        case .gemini:
            colors = [
                Color(red: 0.376, green: 0.647, blue: 0.980),  // Sky Blue #60A5FA
                Color(red: 0.259, green: 0.522, blue: 0.957),  // Google Blue #4285F4
                Color(red: 0.486, green: 0.435, blue: 0.969),  // Gemini Indigo #7C6FF7
            ]
        case .openai:
            colors = [Color(red: 0.098, green: 0.765, blue: 0.490), Color(red: 0.063, green: 0.639, blue: 0.498)]
        case .copilot:
            colors = [Color(red: 0.655, green: 0.545, blue: 0.980), Color(red: 0.486, green: 0.227, blue: 0.929)]
        case .opencode:
            colors = [Color(red: 0.490, green: 0.827, blue: 0.988), Color(red: 0.055, green: 0.647, blue: 0.914)]
        case .jcode:
            colors = [Color(red: 0.988, green: 0.827, blue: 0.302), Color(red: 0.961, green: 0.620, blue: 0.043)]
        case .other:
            colors = [Color(white: 0.78), Color(white: 0.56)]
        }
        return LinearGradient(colors: colors, startPoint: .topLeading, endPoint: .bottomTrailing)
    }
}

// MARK: - Palette bridge

// The style-sheet parsing itself (PaletteParser, CSSColor) lives in
// VibeNotchCore, which works in plain sRGB values.
extension Color {
    init(_ c: RGBA) {
        self.init(.sRGB, red: c.red, green: c.green, blue: c.blue, opacity: c.alpha)
    }
}
