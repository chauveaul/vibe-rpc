import AppKit
import SwiftUI
import UniformTypeIdentifiers
import VibeNotchCore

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

    private static func render(_ state: NotchState, theme: NotchTheme, to url: URL) -> Bool {
        let view = NotchSilhouette(state: state)
            .environment(\.notchTheme, theme)
            .environment(\.notchStill, true)
            .environment(\.colorScheme, .dark)
        let renderer = ImageRenderer(content: view)
        renderer.scale = 2
        renderer.isOpaque = false
        renderer.colorMode = .nonLinear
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

    private static func wholeSecond() -> Date {
        let t = Date().timeIntervalSince1970
        let next = t.rounded(.down) + 1
        Thread.sleep(forTimeInterval: next - t)
        return Date(timeIntervalSince1970: next)
    }

    private static func repoRoot() -> URL? {
        var dir = URL(fileURLWithPath: FileManager.default.currentDirectoryPath, isDirectory: true)
        for _ in 0..<6 {
            if FileManager.default.fileExists(atPath: dir.appendingPathComponent("CHANGELOG.md").path) { return dir }
            dir.deleteLastPathComponent()
        }
        return nil
    }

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

private struct Demo {
    let now: Date
    let root: URL?

    private var ms: Int64 { Int64(now.timeIntervalSince1970 * 1000) }
    private func ago(_ s: Int64) -> Int64 { ms - s * 1000 }
    private func ahead(_ s: Int64) -> Int64 { ms + s * 1000 }
    private func resets(_ s: Int64) -> Int64 { ahead(s + 30) }

    var geometry: NotchGeometry {
        let screen = CGRect(x: 0, y: 0, width: 1512, height: 982)
        let notch = CGRect(x: (screen.width - 200) / 2, y: screen.height - 38, width: 200, height: 38)
        return NotchGeometry(screenFrame: screen, notch: notch, hasPhysicalNotch: true, displayName: "Built-in Retina Display")
    }

    var settings: SidebarSettings {
        SidebarSettings(ringDisplay: .percent, dataSource: .demo, period: .today, currency: .usd)
    }

    var agents: [AgentRingItem] {
        AgentLimitBuilder.demoItems(now: now)
    }

    var models: [ModelRingItem] {
        SidebarModelBuilder.demoItems(settings: settings)
    }

    var feed: NotchFeed {
        var f = NotchFeed()
        f.version = "2.11.2"
        f.daemonUp = true
        f.status = "working"
        f.statusLabel = "Using Bash"
        f.active = true
        f.appName = "Claude Code"
        f.details = "Vibe coding in vibe-rpc"
        f.state = "Running go test ./..."
        f.source = "claude"
        f.model = "Sonnet 5.5"
        f.project = "vibe-rpc"
        f.sessionStart = ago(46 * 60 + 12)
        f.claude = true
        f.today.hours = "3.4h"
        f.today.tokens = "18.6M"
        f.today.cost = "$12.40"
        f.today.streak = 6
        f.today.goalPct = 0.68
        f.today.goalLabel = "3.4h of 5h"
        f.running = [
            NotchFeed.Session(source: "claude", project: "vibe-rpc", status: "working", statusText: "Using Bash", elapsed: "46m", onDiscord: true),
            NotchFeed.Session(source: "antigravity", project: "noren", status: "working", statusText: "Editing", elapsed: "3m", onDiscord: false),
        ]
        return f
    }

    var shapes: [(String, NotchState)] {
        let g = geometry
        let f = feed
        let s = settings
        let ag = agents
        let mo = models
        let alerts = [
            NotchFeed.Attention(
                id: "demo-a1", source: "claude", project: "vibe-rpc", kind: "permission",
                text: "Run go test ./internal/server", since: ago(12), hostApp: "/Applications/Ghostty.app")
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

        let allSix: [AgentRingItem] =
            ag + [
                AgentRingItem(
                    id: "codex", name: "Codex", shortName: "Codex", provider: .openai,
                    windows: [NotchFeed.AgentWindow(id: "codex-5h", window: "5h", label: "5h", pct: 0.64, resetsAt: resets(5400))]),
                AgentRingItem(
                    id: "copilot", name: "Copilot", shortName: "Copilot", provider: .copilot,
                    windows: [
                        NotchFeed.AgentWindow(id: "copilot-mo", window: "month", label: "Monthly", pct: 0.37, resetsAt: resets(12 * 86_400), value: "111/300")
                    ]),
                AgentRingItem(
                    id: "opencode", name: "OpenCode", shortName: "OpenCode", provider: .opencode,
                    windows: [NotchFeed.AgentWindow(id: "oc-5h", window: "5h", label: "5h", pct: 0.51, resetsAt: 0)]),
                AgentRingItem(
                    id: "jcode", name: "jcode", shortName: "jcode", provider: .jcode,
                    windows: [NotchFeed.AgentWindow(id: "jc-5h", window: "5h", label: "5h", pct: 0.78, resetsAt: 0)]),
            ]

        let claudeDuetSnap = ClaudeDuetSnapshot(
            orgName: "Personal",
            dollarWindows: [
                DollarUsageWindow(
                    id: "claude-duet-7d", kind: .duetWeekly, label: "Duet 7d", window: "week",
                    usedDollars: 142.5, limitDollars: 500, resetsAt: resets(3 * 86_400 + 5 * 3600)),
                DollarUsageWindow(
                    id: "claude-duet-24h", kind: .duetDaily, label: "Duet 24h", window: "24h",
                    usedDollars: 18.2, limitDollars: 75, resetsAt: resets(11 * 3600 + 20 * 60)),
            ],
            updatedAt: now
        )
        let agWithDuet = ClaudeDuetSnapshot.merge(into: ag, snapshot: claudeDuetSnap)
        let duetBanner = ClaudeDuetNotification(
            id: "demo-duet",
            title: "Morning brief ready",
            body: "3 PRs reviewed · 1 item needs your approval",
            url: "https://claude.ai/duet",
            receivedAt: now
        ).toBanner()

        return [
            ("live", NotchState(mode: .live, geometry: g, agents: ag, models: mo, settings: s, feed: f)),
            (
                "expanded-claude",
                NotchState(
                    mode: .expanded, geometry: g, agents: agWithDuet, models: mo,
                    inspectedAgentId: "claude", pinnedAgentId: "claude", settings: s, feed: f,
                    duetConnected: true, duetStatusLabel: "Connected · Personal")
            ),
            (
                "expanded-agy",
                NotchState(
                    mode: .expanded, geometry: g, agents: ag, models: mo,
                    inspectedAgentId: "antigravity", selectedPools: ["antigravity": "gemini"], settings: s, feed: f)
            ),
            (
                "expanded-all6",
                NotchState(
                    mode: .expanded, geometry: g, agents: allSix, models: mo,
                    inspectedAgentId: "antigravity", selectedPools: ["antigravity": "gemini"], settings: s, feed: f)
            ),
            (
                "settings",
                NotchState(
                    mode: .expanded, geometry: g, agents: ag, models: mo,
                    settingsOpen: true, settingsTab: .sidebar, settings: s, hasUnsavedSettings: true, feed: f)
            ),
            ("alerts", NotchState(mode: .alert(NotchMode.alertSlots(alerts)), geometry: g, agents: ag, models: mo, settings: s, feed: f, alerts: alerts)),
            ("decide", NotchState(mode: .alert(NotchMode.alertSlots(decide)), geometry: g, agents: ag, models: mo, settings: s, feed: f, alerts: decide)),
            ("limit", NotchState(mode: .limitAlert(1), geometry: g, agents: ag, models: mo, settings: s, feed: f, limitAlerts: [limit])),
            ("duet-notif", NotchState(mode: .limitAlert(1), geometry: g, agents: agWithDuet, models: mo, settings: s, feed: f, limitAlerts: [duetBanner])),
        ]
    }
}
