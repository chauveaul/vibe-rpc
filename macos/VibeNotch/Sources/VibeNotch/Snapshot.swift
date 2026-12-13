import AppKit
import SwiftUI
import UniformTypeIdentifiers
import VibeNotchCore

/// `VibeNotch --snapshot <dir> [--theme mono|palette]` renders every shape
/// with a fixed demo feed to PNGs for the README and docs, then exits. It
/// draws the same views the panel does, offscreen with ImageRenderer at 2x,
/// transparent outside the shape. No window, control socket or feed process,
/// and nothing is read from the screen. Run it from the repo (or any folder
/// in it) so it finds the status GIFs and the version.
///
/// Mono writes `notch-<shape>.png`; the palette theme (a fixed noren-style
/// sheet) writes `notch-<shape>-palette.png`. Without `--theme`, both.
@MainActor
enum Snapshot {
    static func run(_ args: [String]) -> Int32 {
        guard let i = args.firstIndex(of: "--snapshot"), i + 1 < args.count, !args[i + 1].hasPrefix("--") else {
            FileHandle.standardError.write(Data("usage: VibeNotch --snapshot <dir> [--theme mono|palette]\n".utf8))
            return 2
        }
        let dir = URL(fileURLWithPath: args[i + 1], isDirectory: true)
        var themes: [(suffix: String, theme: NotchTheme)] = [("", .mono), ("-palette", demoTheme)]
        if let t = args.firstIndex(of: "--theme"), t + 1 < args.count {
            switch args[t + 1] {
            case "mono": themes = [themes[0]]
            case "palette": themes = [themes[1]]
            default:
                FileHandle.standardError.write(Data("--theme: mono or palette\n".utf8))
                return 2
            }
        }
        do {
            try FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
        } catch {
            FileHandle.standardError.write(Data("\(dir.path): \(error.localizedDescription)\n".utf8))
            return 1
        }

        let root = repoRoot()
        for (suffix, theme) in themes {
            let demo = Demo(now: wholeSecond(), root: root)
            for (name, state) in demo.shapes {
                let url = dir.appendingPathComponent("notch-\(name)\(suffix).png")
                guard render(state, theme: theme, to: url) else {
                    FileHandle.standardError.write(Data("couldn't render \(url.path)\n".utf8))
                    return 1
                }
                print(url.path)
            }
        }
        return 0
    }

    /// Draws one shape at 2x into a PNG with an alpha channel.
    private static func render(_ state: NotchState, theme: NotchTheme, to url: URL) -> Bool {
        let view = NotchSilhouette(state: state)
            .environment(\.notchTheme, theme)
            .environment(\.notchStill, true)
            .environment(\.colorScheme, .dark)
        let renderer = ImageRenderer(content: view)
        renderer.scale = 2
        renderer.isOpaque = false
        renderer.colorMode = .nonLinear
        // ImageRenderer may hand back a 16-bit HDR image: flatten it to
        // 8-bit sRGB, which every browser shows the same.
        guard let raw = renderer.cgImage, let srgb = CGColorSpace(name: CGColorSpace.sRGB),
            let ctx = CGContext(
                data: nil, width: raw.width, height: raw.height, bitsPerComponent: 8, bytesPerRow: 0, space: srgb,
                bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue)
        else { return false }
        ctx.draw(raw, in: CGRect(x: 0, y: 0, width: raw.width, height: raw.height))
        guard let image = ctx.makeImage(),
            let dest = CGImageDestinationCreateWithURL(url as CFURL, UTType.png.identifier as CFString, 1, nil)
        else { return false }
        CGImageDestinationAddImage(dest, image, nil)
        return CGImageDestinationFinalize(dest)
    }

    /// Waits for the next whole second and returns it. A set renders well
    /// within a second, so the ticking labels ("46:12", "12s ago") read the
    /// same in every set.
    private static func wholeSecond() -> Date {
        let t = Date().timeIntervalSince1970
        let next = t.rounded(.down) + 1
        Thread.sleep(forTimeInterval: next - t)
        return Date(timeIntervalSince1970: next)
    }

    /// The repo checkout this runs in: the first folder up from the working
    /// directory that holds vibe-rpc's status GIFs.
    private static func repoRoot() -> URL? {
        var dir = URL(fileURLWithPath: FileManager.default.currentDirectoryPath, isDirectory: true)
        for _ in 0..<6 {
            if FileManager.default.fileExists(atPath: dir.appendingPathComponent(Demo.gifs).path) { return dir }
            dir.deleteLastPathComponent()
        }
        return nil
    }

    /// A palette like noren's: the sheet of internal/theme/testdata/noren.
    static let demoCSS = """
        @define-color bg        #11131a;
        @define-color fg        #e6e9ef;
        @define-color fg-dim    #a5adcb;
        @define-color edge      alpha(@fg, 0.2);
        @define-color veil      rgba(230, 233, 239, 0.05);
        @define-color veil2     rgba(230, 233, 239, 10%);
        @define-color accent    #8aadf4;
        @define-color on-accent #0b0d12;
        @define-color green     #a6da95;
        @define-color yellow    #eed49f;
        @define-color orange    #f5a97f;
        @define-color red       #ed8796;
        @define-color blue      #7dc4e4;
        @define-color magenta   #c6a0f6;
        @define-color pink      #f5bde6;
        * { font-family: "JetBrainsMono Nerd Font", monospace; }
        """

    static var demoTheme: NotchTheme {
        NotchTheme(palette: PaletteParser.palette(css: demoCSS, origin: "demo") ?? .mono)
    }
}

/// The demo the snapshots show: three projects (vibe-rpc, makiwm, noren),
/// believable usage, nothing read from the machine's own vibe-rpc.
private struct Demo {
    static let gifs = "internal/server/assets/gifs"

    let now: Date
    let root: URL?

    private var ms: Int64 { Int64(now.timeIntervalSince1970 * 1000) }
    private func ago(_ s: Int64) -> Int64 { ms - s * 1000 }
    private func ahead(_ s: Int64) -> Int64 { ms + s * 1000 }
    /// A reset `s` from now, plus slack so "2h14m" still reads 2h14m once drawn.
    private func resets(_ s: Int64) -> Int64 { ahead(s + 30) }

    /// A notched MacBook Pro: 200 x 38 pt.
    var geometry: NotchGeometry {
        let screen = CGRect(x: 0, y: 0, width: 1512, height: 982)
        let notch = CGRect(x: (screen.width - 200) / 2, y: screen.height - 38, width: 200, height: 38)
        return NotchGeometry(screenFrame: screen, notch: notch, hasPhysicalNotch: true, displayName: "Built-in Retina Display")
    }

    /// The newest release in CHANGELOG.md ("2.11.2"), for the header.
    private var version: String {
        guard let root, let log = try? String(contentsOf: root.appendingPathComponent("CHANGELOG.md"), encoding: .utf8) else {
            return "dev"
        }
        for line in log.split(separator: "\n") where line.hasPrefix("## ") {
            if let v = line.dropFirst(3).split(separator: " ").first, v.first?.isNumber == true { return String(v) }
        }
        return "dev"
    }

    var feed: NotchFeed {
        var f = NotchFeed()
        f.version = version
        f.daemonUp = true
        f.status = "working"
        f.statusLabel = "Using Bash"
        f.active = true
        f.appName = "Claude Code"
        f.details = "Vibe coding in vibe-rpc"
        f.state = "Running go test ./..."
        f.source = "claude"
        f.model = "Opus 5.5"
        f.project = "vibe-rpc"
        f.sessionStart = ago(46 * 60 + 12)
        f.claude = true
        if let root {
            let gif = root.appendingPathComponent(Self.gifs).appendingPathComponent("claude-working.gif")
            if FileManager.default.fileExists(atPath: gif.path) { f.gifPath = gif.path }
        }

        f.today.hours = "3.4h"
        f.today.activeMs = 12_240_000
        f.today.prompts = 58
        f.today.tokens = "18.6M"
        f.today.cost = "$12.40"
        f.today.streak = 6
        f.today.goalPct = 0.68
        f.today.goalLabel = "3.4h of 5h"

        f.running = [
            NotchFeed.Session(
                source: "claude", project: "vibe-rpc", status: "working", statusText: "Using Bash", elapsed: "46m", onDiscord: true),
            NotchFeed.Session(source: "codex", project: "makiwm", status: "thinking", statusText: "Thinking", elapsed: "12m", onDiscord: false),
            NotchFeed.Session(
                source: "antigravity", project: "noren", status: "working", statusText: "Editing", elapsed: "3m", onDiscord: false),
        ]

        f.usage.claude.source = "statusline"
        f.usage.antigravity.source = "statusline"
        f.limits = [
            NotchFeed.Limit(id: "claude-5h", agent: "claude", window: "5h", label: "Claude 5h", pct: 0.42, resetsAt: resets(2 * 3600 + 14 * 60)),
            NotchFeed.Limit(id: "claude-7d", agent: "claude", window: "week", label: "Claude 7d", pct: 0.31, resetsAt: resets(3 * 86_400 + 5 * 3600)),
            NotchFeed.Limit(
                id: "agy-gemini-5h", agent: "antigravity", window: "5h", label: "Agy 5h", pct: 0.27, resetsAt: resets(3600 + 38 * 60),
                pool: "gemini"),
            NotchFeed.Limit(id: "codex-week", agent: "codex", window: "week", label: "Codex 7d", pct: 0.18, resetsAt: resets(5 * 86_400)),
            NotchFeed.Limit(
                id: "copilot-month", agent: "copilot", window: "month", label: "Copilot mo", pct: 37.0 / 300, resetsAt: resets(17 * 86_400),
                value: "37/300"),
        ]
        return f
    }

    var shapes: [(String, NotchState)] {
        let g = geometry
        let f = feed
        let alerts = [
            NotchFeed.Attention(
                id: "demo-a1", source: "claude", project: "vibe-rpc", kind: "permission",
                text: "Run go test ./internal/server", since: ago(12), hostApp: "/Applications/Ghostty.app"),
            NotchFeed.Attention(
                id: "demo-a2", source: "codex", project: "makiwm", kind: "question",
                text: "Keep the old seam behaviour?", since: ago(95), hostApp: "/Applications/Ghostty.app"),
        ]
        let decide = [
            NotchFeed.Attention(
                id: "demo-d1", source: "claude", project: "vibe-rpc", kind: "permission",
                text: "Claude needs your permission to use Bash", since: ago(4),
                decidable: true, requestId: "demodemodemodemodemodemode", tool: "Bash",
                detail: "git push origin feature/notch-snapshots", decideBy: ahead(26))
        ]
        let limit = LimitAlert(
            id: "demo-limit", source: "claude", title: "Claude 5h limit at 95%",
            subtitle: AlertModel.limitSubtitle(pool: nil, window: "5h", resetsAt: resets(48 * 60 + 30), now: now),
            threshold: 95, pct: 95, isPreview: true)
        let reset = AlertModel.limitResetAlert(
            id: "demo-reset", source: "antigravity", pool: "gemini", window: "5h", resetAtMs: ago(60), isPreview: true, now: now)
        let finished = AlertModel.finishedAlert(id: "demo-finished", source: "claude", project: "vibe-rpc", turnMs: 134_000, isPreview: true)
        return [
            ("live", NotchState(mode: .live, geometry: g, feed: f)),
            ("expanded", NotchState(mode: .expanded, geometry: g, feed: f)),
            ("alerts", NotchState(mode: .alert(NotchMode.alertSlots(alerts)), geometry: g, feed: f, alerts: alerts)),
            ("decide", NotchState(mode: .alert(NotchMode.alertSlots(decide)), geometry: g, feed: f, alerts: decide)),
            ("limit", NotchState(mode: .limitAlert(1), geometry: g, feed: f, limitAlerts: [limit])),
            ("limit-reset", NotchState(mode: .limitAlert(1), geometry: g, feed: f, limitAlerts: [reset])),
            ("finished", NotchState(mode: .limitAlert(1), geometry: g, feed: f, limitAlerts: [finished])),
        ]
    }
}
