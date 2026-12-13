import AppKit
import SwiftUI
import VibeNotchCore

// VibeNotch's look: a black silhouette that grows out of the hardware notch
// (it has to stay black to melt into it), holding islands drawn like noren's:
// a veil fill, a 1 pt edge, 12 pt continuous corners, mono numbers. Every
// color comes from NotchTheme, so noren's palette recolors the notch.

// MARK: - Shape

/// A notch silhouette: flat top flush with the screen edge, small concave
/// flares at the top corners (so it melts into the menu bar like the hardware
/// notch) and rounded bottom corners. Both radii animate.
struct NotchShape: Shape {
    var topRadius: CGFloat
    var bottomRadius: CGFloat

    var animatableData: AnimatablePair<CGFloat, CGFloat> {
        get { AnimatablePair(topRadius, bottomRadius) }
        set {
            topRadius = newValue.first
            bottomRadius = newValue.second
        }
    }

    func path(in r: CGRect) -> Path {
        let t = min(topRadius, r.width / 4)
        let b = min(bottomRadius, (r.width - 2 * t) / 2, r.height - t)
        var p = Path()
        p.move(to: CGPoint(x: r.minX, y: r.minY))
        p.addQuadCurve(to: CGPoint(x: r.minX + t, y: r.minY + t), control: CGPoint(x: r.minX + t, y: r.minY))
        p.addLine(to: CGPoint(x: r.minX + t, y: r.maxY - b))
        p.addCurve(
            to: CGPoint(x: r.minX + t + b, y: r.maxY),
            control1: CGPoint(x: r.minX + t, y: r.maxY - b * 0.45),
            control2: CGPoint(x: r.minX + t + b * 0.45, y: r.maxY))
        p.addLine(to: CGPoint(x: r.maxX - t - b, y: r.maxY))
        p.addCurve(
            to: CGPoint(x: r.maxX - t, y: r.maxY - b),
            control1: CGPoint(x: r.maxX - t - b * 0.45, y: r.maxY),
            control2: CGPoint(x: r.maxX - t, y: r.maxY - b * 0.45))
        p.addLine(to: CGPoint(x: r.maxX - t, y: r.minY + t))
        p.addQuadCurve(to: CGPoint(x: r.maxX, y: r.minY), control: CGPoint(x: r.maxX - t, y: r.minY))
        p.closeSubpath()
        return p
    }
}

// MARK: - Root

/// What the notch's buttons and rows do. The app wires them to
/// NotchController; `--snapshot` renders with the no-op defaults.
struct NotchActions {
    var open: @MainActor (_ page: String) -> Void = { _ in }
    var pauseToggle: @MainActor () -> Void = {}
    var focus: @MainActor (NotchFeed.Attention) -> Void = { _ in }
    var dismiss: @MainActor (NotchFeed.Attention) -> Void = { _ in }
    var decide: @MainActor (NotchFeed.Attention, _ allow: Bool, _ done: @escaping @MainActor (Bool) -> Void) -> Void = { _, _, done in done(false) }
}

/// Everything a shape draws, as plain values: the controller's state in the
/// app, a fixed demo in `--snapshot`.
struct NotchState {
    var mode: NotchMode
    var geometry: NotchGeometry
    var feed: NotchFeed?
    var problem: String?
    var alerts: [NotchFeed.Attention] = []
    var limitAlerts: [LimitAlert] = []
}

struct NotchRootView: View {
    @ObservedObject var controller: NotchController
    @ObservedObject var feed: FeedClient
    @ObservedObject var noren: NorenBridge

    var body: some View {
        let t = noren.theme
        let mode = controller.mode
        let expanded = mode == .expanded
        VStack(spacing: 0) {
            NotchSilhouette(state: controller.state, actions: controller.actions)
                .shadow(color: .black.opacity(expanded ? 0.55 : (mode.isAlert ? 0.4 : 0)), radius: expanded ? 24 : 16, y: expanded ? 10 : 6)
                .contextMenu {
                    Button("Settings…") { controller.open("settings") }
                    Divider()
                    Button("Turn Off VibeNotch") { controller.turnOff() }
                }
            Spacer(minLength: 0)
        }
        .frame(width: NotchMode.panelSize.width, height: NotchMode.panelSize.height, alignment: .top)
        .environment(\.notchTheme, t)
        .animation(Motion.standard, value: t)
    }
}

extension NotchMode {
    /// A row stack hangs below the notch (attention alerts or banners).
    var isAlert: Bool {
        switch self {
        case .alert, .limitAlert: return true
        default: return false
        }
    }
}

/// The black shape and what it holds, sized to the mode: the panel draws it
/// with a shadow, `--snapshot` renders it to a PNG.
struct NotchSilhouette: View {
    let state: NotchState
    var actions = NotchActions()
    @Environment(\.notchTheme) private var t
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    var body: some View {
        let g = state.geometry
        let mode = state.mode
        let size = mode.size(for: g)
        let expanded = mode == .expanded
        let isAlert = mode.isAlert
        let shape = NotchShape(
            topRadius: expanded ? NotchMode.expandedFlare : (isAlert ? NotchMode.alertFlare : NotchMode.liveFlare),
            bottomRadius: expanded ? NotchMode.expandedRadius : (isAlert ? NotchMode.alertRadius : NotchMode.liveRadius))

        ZStack(alignment: .top) {
            shape.fill(Color.black)

            // An island edge around the grown silhouette, fading in below
            // the menu bar so the top still melts into the hardware notch.
            if expanded || isAlert {
                shape
                    .stroke(t.edge, lineWidth: 2)
                    .mask(
                        LinearGradient(
                            stops: [
                                .init(color: .clear, location: 0),
                                .init(color: .white, location: min(0.9, (g.notchHeight + 6) / max(size.height, 1))),
                            ], startPoint: .top, endPoint: .bottom)
                    )
                    .transition(.opacity)
            }

            Group {
                switch mode {
                case .hidden: EmptyView()
                case .live: LiveEars(feed: state.feed, notchWidth: g.notchWidth, earWidth: g.earWidth, height: g.notchHeight)
                case .expanded:
                    ExpandedPanel(
                        feed: state.feed, problem: state.problem, actions: actions, notchHeight: g.notchHeight, notchWidth: g.notchWidth)
                case .alert: AlertStack(alerts: state.alerts, actions: actions, notchHeight: g.notchHeight)
                case .limitAlert: LimitAlertStack(alerts: state.limitAlerts, notchHeight: g.notchHeight)
                }
            }
            .transition(contentTransition)
        }
        .frame(width: size.width, height: size.height)
        .clipShape(shape)
    }

    private var contentTransition: AnyTransition {
        if reduceMotion { return .opacity }
        return AnyTransition(BlurReplaceTransition(configuration: .downUp))
            .combined(with: .scale(scale: 0.97, anchor: .top))
    }
}

// MARK: - Live activity ears

/// The resting live activity: status art on the left of the notch; activity
/// bars and the session timer on the right.
struct LiveEars: View {
    let feed: NotchFeed?
    let notchWidth: CGFloat
    let earWidth: CGFloat
    let height: CGFloat
    @Environment(\.notchTheme) private var t

    var body: some View {
        let status = feed?.status ?? ""
        let others = activeCount(feed) - 1
        HStack(spacing: 0) {
            HStack(spacing: 0) {
                StatusArt(feed: feed, size: height - 2 * NotchMode.liveInset, corner: NotchMode.artRadius)
                    .overlay(alignment: .bottomTrailing) {
                        if others > 0 {
                            Text("×\(others + 1)")
                                .font(t.mono(8, .bold))
                                .foregroundStyle(t.onAccent)
                                .padding(.horizontal, 3)
                                .frame(height: 11)
                                .background(Capsule().fill(t.accent))
                                .overlay(Capsule().stroke(Color.black, lineWidth: 1.5))
                                .offset(x: 9, y: 3)
                        }
                    }
                Spacer(minLength: 0)
            }
            .padding(.leading, NotchMode.liveFlare + NotchMode.liveInset)
            .frame(width: earWidth)

            Spacer().frame(width: notchWidth)

            HStack(spacing: 4) {
                Spacer(minLength: 0)
                ActivityBars(color: t.statusColor(status), style: ActivityBars.Style(status: status), height: 10)
                ElapsedText(start: feed?.sessionStart, fallback: feed?.today.hours ?? "", compact: true)
                    .font(t.mono(10.5, .semibold))
                    .foregroundStyle(t.fg)
                    .lineLimit(1)
                    .fixedSize()
            }
            .padding(.trailing, NotchMode.liveFlare + NotchMode.liveInset)
            .frame(width: earWidth)
        }
        .frame(height: height)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(liveLabel)
    }

    private var liveLabel: String {
        guard let f = feed else { return "vibe-rpc" }
        var s = "\(AgentLogo.name(for: f.source)): \(f.statusLabel.isEmpty ? f.status : f.statusLabel)"
        if !f.project.isEmpty { s += " in \(f.project)" }
        return s
    }
}

/// Sessions doing something right now (the badge's count).
func activeCount(_ f: NotchFeed?) -> Int {
    guard let f else { return 0 }
    let live: Set<String> = ["working", "thinking", "compacting", "notification", "dual", "trigger"]
    return max(f.active ? 1 : 0, f.running.filter { live.contains($0.status) }.count)
}

/// Four little bars, like a now-playing indicator: lively while working,
/// slower while thinking, breathing together while waiting on you, still
/// with Reduce Motion.
struct ActivityBars: View {
    enum Style {
        case busy, slow, breathe, still
        init(status: String) {
            switch status {
            case "working", "trigger", "dual", "compacting": self = .busy
            case "thinking": self = .slow
            case "notification": self = .breathe
            default: self = .still
            }
        }
    }

    let color: Color
    let style: Style
    /// Tallest bar; widths and gaps scale with it.
    var height: CGFloat = 12
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @Environment(\.notchStill) private var still
    private static let rest: [Double] = [0.45, 0.85, 0.6, 0.35]

    var body: some View {
        let animate = style != .still && !reduceMotion && !still
        TimelineView(.animation(minimumInterval: 1.0 / 24, paused: !animate)) { ctx in
            let time = ctx.date.timeIntervalSinceReferenceDate
            let k = height / 12
            HStack(alignment: .center, spacing: 2 * k) {
                ForEach(0..<4, id: \.self) { i in
                    Capsule()
                        .fill(color)
                        .frame(width: 2.5 * k, height: max(3, height * level(i, time: time, animate: animate)))
                }
            }
            .frame(width: 16 * k, height: height)
        }
        .shadow(color: color.opacity(style == .still ? 0 : 0.6), radius: 3)
    }

    private func level(_ i: Int, time: Double, animate: Bool) -> Double {
        guard animate else { return Self.rest[i] }
        switch style {
        case .busy:
            let speeds = [6.3, 8.1, 5.4, 7.2]
            return 0.3 + 0.7 * abs(sin(time * speeds[i] + Double(i) * 1.3))
        case .slow:
            let speeds = [2.6, 3.4, 2.2, 3.0]
            return 0.35 + 0.55 * abs(sin(time * speeds[i] + Double(i) * 0.8))
        case .breathe:
            return Self.rest[i] * (0.55 + 0.45 * (0.5 + 0.5 * sin(time * 2.4)))
        case .still:
            return Self.rest[i]
        }
    }
}

/// Ticks every second from the session start; shows the fallback otherwise.
struct ElapsedText: View {
    let start: Int64?
    let fallback: String
    /// Past an hour, "1h23" instead of "1:23:45" (for the narrow live ear).
    var compact: Bool = false
    var body: some View {
        TimelineView(.periodic(from: .now, by: 1)) { ctx in
            Text(label(now: ctx.date))
                .monospacedDigit()
        }
    }
    private func label(now: Date) -> String {
        guard let start, start > 0 else { return fallback }
        let s = max(0, Int(now.timeIntervalSince1970) - Int(start / 1000))
        let h = s / 3600
        let m = (s % 3600) / 60
        let sec = s % 60
        if h > 0 {
            return compact ? String(format: "%dh%02d", h, m) : String(format: "%d:%02d:%02d", h, m, sec)
        }
        return String(format: "%d:%02d", m, sec)
    }
}

// MARK: - Status art (animated GIF)

struct StatusArt: View {
    let feed: NotchFeed?
    let size: CGFloat
    let corner: CGFloat
    @Environment(\.notchTheme) private var t
    @Environment(\.notchStill) private var still

    var body: some View {
        Group {
            if still, let path = feed?.gifPath, let img = NSImage(contentsOfFile: path) {
                // ImageRenderer can't draw an NSImageView: the GIF's first frame.
                Image(nsImage: img).resizable().interpolation(.high).aspectRatio(contentMode: .fit)
            } else if let path = feed?.gifPath {
                AnimatedImage(url: URL(fileURLWithPath: path))
            } else if let s = feed?.gifUrl, let u = URL(string: s) {
                AnimatedImage(url: u)
            } else {
                Image(systemName: "sparkles").foregroundStyle(t.fgDim)
            }
        }
        .frame(width: size, height: size)
        .background(t.veil)
        .clipShape(RoundedRectangle(cornerRadius: corner, style: .continuous))
        .accessibilityHidden(true)
    }
}

/// Set by `--snapshot`: draw still images, since ImageRenderer can't draw
/// AppKit views.
struct NotchStillKey: EnvironmentKey {
    static let defaultValue = false
}

extension EnvironmentValues {
    var notchStill: Bool {
        get { self[NotchStillKey.self] }
        set { self[NotchStillKey.self] = newValue }
    }
}

/// NSImageView animates GIFs natively.
struct AnimatedImage: NSViewRepresentable {
    let url: URL

    func makeNSView(context: Context) -> NSImageView {
        let v = NSImageView()
        v.animates = true
        v.imageScaling = .scaleProportionallyUpOrDown
        v.setContentCompressionResistancePriority(.defaultLow, for: .horizontal)
        v.setContentCompressionResistancePriority(.defaultLow, for: .vertical)
        load(into: v)
        return v
    }

    func updateNSView(_ v: NSImageView, context: Context) {
        if (v.image?.name() ?? "") != url.absoluteString { load(into: v) }
    }

    private func load(into v: NSImageView) {
        if url.isFileURL {
            let img = NSImage(contentsOf: url)
            img?.setName(url.absoluteString)
            v.image = img
        } else {
            let u = url
            Task.detached {
                guard let data = try? Data(contentsOf: u), let img = NSImage(data: data) else { return }
                await MainActor.run {
                    img.setName(u.absoluteString)
                    v.image = img
                }
            }
        }
    }
}

// MARK: - Islands

/// A noren-style island: veil fill, 1 pt edge, continuous 12 pt corners.
struct Island<Content: View>: View {
    var title: String?
    var padding: CGFloat = 11
    @ViewBuilder var content: Content
    @Environment(\.notchTheme) private var t

    var body: some View {
        VStack(alignment: .leading, spacing: 7) {
            if let title {
                Text(title.uppercased())
                    .font(t.mono(8.5, .bold))
                    .tracking(1.1)
                    .foregroundStyle(t.faint)
                    .accessibilityAddTraits(.isHeader)
            }
            content
            Spacer(minLength: 0)
        }
        .padding(padding)
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
        .background(RoundedRectangle(cornerRadius: NotchTheme.islandRadius, style: .continuous).fill(t.veil))
        .overlay(RoundedRectangle(cornerRadius: NotchTheme.islandRadius, style: .continuous).strokeBorder(t.edge, lineWidth: 1))
    }
}

/// A small rounded label: an icon and mono text on veil2.
struct Chip<Label: View>: View {
    var icon: String?
    var tint: Color?
    @ViewBuilder var label: Label
    @Environment(\.notchTheme) private var t

    var body: some View {
        HStack(spacing: 4) {
            if let icon {
                Image(systemName: icon).font(.system(size: 8.5, weight: .semibold))
            }
            label.lineLimit(1)
        }
        .font(t.mono(9.5, .medium))
        .foregroundStyle(tint ?? t.fgDim)
        .padding(.horizontal, 6)
        .frame(height: 18)
        .background(RoundedRectangle(cornerRadius: 6, style: .continuous).fill((tint ?? t.fg).opacity(tint == nil ? 0.08 : 0.14)))
    }
}

// MARK: - Expanded panel

struct ExpandedPanel: View {
    let feed: NotchFeed?
    let problem: String?
    let actions: NotchActions
    let notchHeight: CGFloat
    let notchWidth: CGFloat
    @Environment(\.notchTheme) private var t

    var body: some View {
        let f = feed
        VStack(spacing: 9) {
            // The header shares the menu-bar strip with the notch: brand on
            // the left of it, status on the right.
            HStack(spacing: 0) {
                HStack(spacing: 7) {
                    BrandMark()
                    Text("vibe-rpc").font(.system(size: 12, weight: .bold)).foregroundStyle(t.fg)
                    if let v = f?.version, !v.isEmpty {
                        Text("v\(v)").font(t.mono(9.5)).foregroundStyle(t.faint)
                    }
                    Spacer(minLength: 0)
                }
                Spacer().frame(width: notchWidth)
                HStack {
                    Spacer(minLength: 0)
                    StatusPill(feed: f)
                }
            }
            .frame(height: NotchMode.headerHeight(notchHeight))
            .padding(.horizontal, NotchMode.expandedPadding)

            if let problem, f == nil {
                Text(problem)
                    .font(.system(size: 12))
                    .foregroundStyle(t.fgDim)
                    .multilineTextAlignment(.center)
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
            } else {
                HStack(alignment: .top, spacing: 9) {
                    NowIsland(feed: f).frame(width: 262)
                    TodayIsland(feed: f).frame(width: 140)
                    LimitsIsland(feed: f) { actions.open("settings") }
                }
                .frame(height: 124)
                .padding(.horizontal, NotchMode.expandedPadding)

                ActionBar(actions: actions, paused: f?.paused ?? false, pausedUntil: f?.pausedUntil)
                    .padding(.horizontal, NotchMode.expandedPadding)
            }
            Spacer(minLength: 0)
        }
        .padding(.top, 2)
    }
}

/// Native vector rendering of the vibe-rpc double-V + presence-dot icon.
struct BrandMark: View {
    var body: some View {
        ZStack {
            RoundedRectangle(cornerRadius: 5, style: .continuous)
                .fill(
                    LinearGradient(
                        colors: [Color(red: 0.11, green: 0.12, blue: 0.15), Color(red: 0.04, green: 0.05, blue: 0.06)],
                        startPoint: .top, endPoint: .bottom
                    )
                )
                .overlay(
                    RoundedRectangle(cornerRadius: 5, style: .continuous)
                        .strokeBorder(Color.white.opacity(0.24), lineWidth: 0.75)
                )
            Canvas { ctx, size in
                let w = size.width
                let h = size.height

                // Inner echo V
                var inner = Path()
                inner.move(to: CGPoint(x: w * 0.398, y: h * 0.295))
                inner.addLine(to: CGPoint(x: w * 0.500, y: h * 0.525))
                inner.addLine(to: CGPoint(x: w * 0.602, y: h * 0.295))
                ctx.stroke(
                    inner,
                    with: .color(Color.white.opacity(0.55)),
                    style: StrokeStyle(lineWidth: w * 0.075, lineCap: .round, lineJoin: .round)
                )

                // Outer platinum V
                var outer = Path()
                outer.move(to: CGPoint(x: w * 0.265, y: h * 0.315))
                outer.addLine(to: CGPoint(x: w * 0.500, y: h * 0.770))
                outer.addLine(to: CGPoint(x: w * 0.735, y: h * 0.315))
                ctx.stroke(
                    outer,
                    with: .linearGradient(
                        Gradient(colors: [.white, Color(white: 0.74)]),
                        startPoint: CGPoint(x: w * 0.3, y: h * 0.3),
                        endPoint: CGPoint(x: w * 0.6, y: h * 0.8)
                    ),
                    style: StrokeStyle(lineWidth: w * 0.125, lineCap: .round, lineJoin: .round)
                )

                // Presence spark dot
                let r = w * 0.072
                let dot = CGRect(x: w * 0.500 - r, y: h * 0.215 - r, width: r * 2, height: r * 2)
                ctx.fill(Path(ellipseIn: dot), with: .color(.white))
            }
        }
        .frame(width: 18, height: 18)
        .accessibilityHidden(true)
    }
}

struct StatusPill: View {
    let feed: NotchFeed?
    @Environment(\.notchTheme) private var t

    var body: some View {
        let status = feed?.status ?? "stale"
        let label: String = {
            guard let f = feed else { return "Starting…" }
            if f.paused { return "Paused" }
            if !f.daemonUp { return "Daemon stopped" }
            if status == "dual" { return "Dual wielding" }
            return f.statusLabel.isEmpty ? status.capitalized : f.statusLabel
        }()
        let color = feed?.paused == true ? t.faint : t.statusColor(status)
        HStack(spacing: 6) {
            Circle().fill(color).frame(width: 6, height: 6)
                .shadow(color: color.opacity(feed?.active == true ? 0.8 : 0), radius: 3)
            Text(label).font(.system(size: 11, weight: .semibold)).foregroundStyle(t.fgDim).lineLimit(1)
        }
        .padding(.horizontal, 9)
        .frame(height: 20)
        .background(Capsule().fill(t.veil))
        .overlay(Capsule().strokeBorder(t.edge, lineWidth: 1))
        .accessibilityElement(children: .combine)
    }
}

/// The live Discord card and the other running sessions.
struct NowIsland: View {
    let feed: NotchFeed?
    @Environment(\.notchTheme) private var t

    var body: some View {
        let f = feed
        let active = f?.active == true && f?.paused != true
        let color = t.statusColor(f?.status ?? "")
        Island(padding: 10) {
            HStack(alignment: .top, spacing: 10) {
                StatusArt(feed: f, size: 52, corner: 11)
                    .overlay(
                        RoundedRectangle(cornerRadius: 11, style: .continuous)
                            .strokeBorder(color.opacity(active ? 0.9 : 0.2), lineWidth: 1.5)
                    )
                    .shadow(color: color.opacity(active ? 0.45 : 0), radius: 8)
                VStack(alignment: .leading, spacing: 2) {
                    HStack(spacing: 5) {
                        Text(f?.appName ?? "vibe-rpc")
                            .font(.system(size: 13, weight: .semibold)).foregroundStyle(t.fg).lineLimit(1)
                        Spacer(minLength: 0)
                        if active {
                            Image(systemName: "dot.radiowaves.left.and.right")
                                .font(.system(size: 9, weight: .semibold))
                                .foregroundStyle(t.faint)
                                .help("Shown on Discord")
                        }
                    }
                    Text(f?.details ?? "")
                        .font(.system(size: 11.5)).foregroundStyle(t.fgDim).lineLimit(2)
                    Text(f?.state ?? "")
                        .font(t.mono(10)).foregroundStyle(t.faint).lineLimit(1)
                }
            }
            HStack(spacing: 5) {
                if let f, active {
                    if !f.model.isEmpty { Chip(icon: "cpu") { Text(f.model) } }
                    if let start = f.sessionStart {
                        Chip(icon: "timer", tint: color) { ElapsedText(start: start, fallback: "") }
                    }
                } else {
                    Chip(icon: f?.paused == true ? "pause.fill" : "moon.zzz") { Text(f?.paused == true ? "paused" : "idle") }
                }
                Spacer(minLength: 0)
            }
            OtherSessions(feed: f)
        }
        .accessibilityElement(children: .combine)
    }
}

/// "also: [logo] project 12m · [logo] other 3m" for the sessions not on the card.
struct OtherSessions: View {
    let feed: NotchFeed?
    @Environment(\.notchTheme) private var t

    var body: some View {
        let others = otherSessions
        if !others.isEmpty {
            HStack(spacing: 8) {
                ForEach(others.prefix(2)) { s in
                    HStack(spacing: 4) {
                        AgentLogo(source: s.source).frame(width: 12, height: 12)
                        Text(s.project.isEmpty ? AgentLogo.name(for: s.source) : s.project)
                            .foregroundStyle(t.fgDim)
                        if let e = s.elapsed, !e.isEmpty { Text(e).foregroundStyle(t.faint) }
                    }
                    .lineLimit(1)
                }
                if others.count > 2 {
                    Text("+\(others.count - 2)").foregroundStyle(t.faint)
                }
                Spacer(minLength: 0)
            }
            .font(t.mono(9.5))
        }
    }

    private var otherSessions: [NotchFeed.Session] {
        guard let f = feed else { return [] }
        var list = f.running
        if let i = list.firstIndex(where: { $0.source == f.source && $0.project == f.project }) {
            list.remove(at: i)
        }
        return list
    }
}

struct TodayIsland: View {
    let feed: NotchFeed?
    @Environment(\.notchTheme) private var t

    var body: some View {
        let d = feed?.today ?? NotchFeed.Today()
        Island(title: "Today") {
            HStack(alignment: .firstTextBaseline, spacing: 4) {
                Text(d.tokens)
                    .font(t.mono(23, .bold))
                    .foregroundStyle(t.fg)
                    .lineLimit(1)
                    .minimumScaleFactor(0.6)
                Text("tok").font(t.mono(9.5)).foregroundStyle(t.faint)
            }
            VStack(alignment: .leading, spacing: 3) {
                StatLine(icon: "clock", text: "\(d.hours) · \(d.cost)")
                StatLine(icon: "flame", text: "\(d.streak)-day streak", tint: d.streak > 0 ? t.orange : nil)
            }
            if d.goalPct > 0 || d.goalLabel != nil {
                GeometryReader { g in
                    ZStack(alignment: .leading) {
                        Capsule().fill(t.veil2)
                        Capsule().fill(d.goalPct >= 1 ? t.green : t.accent)
                            .frame(width: max(4, g.size.width * min(1, d.goalPct)))
                    }
                }
                .frame(height: 4)
                .help(d.goalLabel ?? "Daily goal")
            }
        }
        .accessibilityElement(children: .combine)
    }
}

struct StatLine: View {
    let icon: String
    let text: String
    var tint: Color?
    @Environment(\.notchTheme) private var t

    var body: some View {
        HStack(spacing: 5) {
            Image(systemName: icon)
                .font(.system(size: 9, weight: .semibold))
                .foregroundStyle(tint ?? t.faint)
                .frame(width: 11)
            Text(text).font(t.mono(10)).foregroundStyle(t.fgDim).lineLimit(1).minimumScaleFactor(0.8)
        }
    }
}

struct ActionBar: View {
    let actions: NotchActions
    let paused: Bool
    let pausedUntil: Int64?
    @Environment(\.notchTheme) private var t

    var body: some View {
        HStack(spacing: 6) {
            ActionButton(
                icon: paused ? "play.fill" : "pause.fill",
                label: paused ? "Resume" : "Pause 30m",
                prominent: paused
            ) { actions.pauseToggle() }
            if paused, let until = pausedUntil {
                Text("until \(Date(timeIntervalSince1970: Double(until) / 1000).formatted(date: .omitted, time: .shortened))")
                    .font(t.mono(9.5)).foregroundStyle(t.faint)
            }
            Spacer()
            ActionButton(icon: "square.grid.2x2", label: "Dashboard") { actions.open("serve") }
            ActionButton(icon: "slider.horizontal.3", label: "Settings") { actions.open("settings") }
            ActionButton(icon: "sparkles", label: "Wrapped") { actions.open("wrapped") }
        }
    }
}

/// noren's module look: 8 pt corners, veil, veil2 on hover; accent when prominent.
struct ActionButton: View {
    let icon: String
    let label: String
    var prominent = false
    let action: () -> Void
    @State private var hover = false
    @Environment(\.notchTheme) private var t

    var body: some View {
        Button(action: action) {
            HStack(spacing: 5) {
                Image(systemName: icon).font(.system(size: 9.5, weight: .bold))
                Text(label).font(.system(size: 11, weight: .semibold))
            }
            .foregroundStyle(prominent ? t.onAccent : (hover ? t.fg : t.fgDim))
            .padding(.horizontal, 10)
            .frame(height: 26)
            .background(
                RoundedRectangle(cornerRadius: NotchTheme.controlRadius, style: .continuous)
                    .fill(prominent ? t.accent : (hover ? t.veil2 : t.veil))
            )
            .overlay(
                RoundedRectangle(cornerRadius: NotchTheme.controlRadius, style: .continuous)
                    .strokeBorder(prominent ? Color.clear : t.edge.opacity(hover ? 1 : 0.6), lineWidth: 1)
            )
            // The whole button is clickable, not just the glyphs.
            .contentShape(RoundedRectangle(cornerRadius: NotchTheme.controlRadius, style: .continuous))
        }
        .buttonStyle(.plain)
        .onHover { h in withAnimation(.easeOut(duration: 0.15)) { hover = h } }
        .help(label)
        .accessibilityLabel(label)
    }
}

// MARK: - Limits

/// Every agent's plan limits from the feed's limits list: Claude Code and
/// Antigravity CLI (auto-switching between Gemini & 3P pools) first, then
/// any other agent (Codex, Copilot, …) with no code of its own here. Claude
/// and Antigravity keep their setup hints, and Antigravity falls back to
/// rolling 5-hour active time until its status line is enabled.
struct LimitsIsland: View {
    let feed: NotchFeed?
    let openSettings: () -> Void
    @Environment(\.notchTheme) private var t
    @Environment(\.notchStill) private var still

    /// Rows that fit the island without scrolling at the roomier spacing.
    private static let roomyRows = 4

    var body: some View {
        Island(title: "Limits") {
            // ImageRenderer can't draw a ScrollView: plain rows when still.
            if still {
                list
            } else {
                ScrollView(.vertical, showsIndicators: false) { list }
            }
        }
    }

    private var list: some View {
        let u = feed?.usage ?? NotchFeed.Usage()
        let all = feed?.allLimits ?? []
        let claude = all.filter { $0.agent == "claude" }
        let agy = all.filter { $0.agent == "antigravity" }
        let others = all.filter { $0.agent != "claude" && $0.agent != "antigravity" }
        let agyRows = agy.isEmpty ? 2 : agy.count
        let rows = max(1, claude.count) + agyRows + others.count
        return VStack(alignment: .leading, spacing: rows > Self.roomyRows ? 3 : 5) {
            if claude.isEmpty {
                LimitHint(source: u.claude.source, agent: "Claude", openSettings: openSettings)
            }
            ForEach(claude) { LimitRow(limit: $0) }
            if agy.isEmpty {
                UsageRow(
                    label: "Agy 5h", pct: u.antigravity.pct, resetsAt: 0, isLong: false,
                    a11y: "Antigravity active time", value: u.antigravity.windowHours
                )
                .help("Active time in the last 5h")
                LimitHint(source: u.antigravity.source, agent: "Agy", openSettings: openSettings)
            }
            ForEach(agy) { LimitRow(limit: $0) }
            ForEach(others) { LimitRow(limit: $0) }
        }
    }
}

/// One limit from the feed's list as a usage row.
struct LimitRow: View {
    let limit: NotchFeed.Limit

    var body: some View {
        let pool = limit.pool.map { $0 == "3p" ? " 3P" : " Gemini" } ?? ""
        UsageRow(
            label: limit.label, pct: limit.hasPct ? limit.pct : nil, resetsAt: limit.resetsAt,
            isLong: limit.isLong,
            a11y: "\(AlertModel.limitAgentName(limit.agent))\(pool) \(AlertModel.windowWord(limit.window))",
            value: limit.value)
    }
}

struct UsageRow: View {
    let label: String
    /// 0–1, or nil for a count without a known limit (no bar).
    let pct: Double?
    let resetsAt: Int64  // unix ms, 0 when unknown
    /// The window spans days: show the reset's day rather than a countdown.
    let isLong: Bool
    let a11y: String
    var value: String?
    @Environment(\.notchTheme) private var t

    var body: some View {
        HStack(spacing: 6) {
            Text(label)
                .font(t.mono(9.5, .medium))
                .foregroundStyle(t.fgDim)
                .lineLimit(1)
                .minimumScaleFactor(0.8)
                .frame(width: 56, alignment: .leading)
            GeometryReader { g in
                ZStack(alignment: .leading) {
                    Capsule().fill(t.veil2)
                    if let pct {
                        Capsule()
                            .fill(t.meterColor(pct))
                            .frame(width: max(pct > 0 ? 4 : 0, g.size.width * min(1, pct)))
                            .animation(.easeOut(duration: 0.4), value: pct)
                    }
                }
            }
            .frame(height: 5)
            Text(value ?? pctText)
                .font(t.mono(10, .semibold))
                .foregroundStyle(t.fg)
                .lineLimit(1)
                .minimumScaleFactor(0.7)
                .frame(width: 32, alignment: .trailing)
            TimelineView(.periodic(from: .now, by: 30)) { ctx in
                Text(resetText(now: ctx.date))
                    .font(t.mono(9))
                    .foregroundStyle(t.faint)
                    .lineLimit(1)
                    .minimumScaleFactor(0.8)
            }
            .frame(width: 34, alignment: .trailing)
        }
        .frame(height: 14)
        .help(resetHelp)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel("\(a11y) limit")
        .accessibilityValue(value ?? "\(pctText)\(resetHelp.isEmpty ? "" : ", " + resetHelp)")
    }

    private var pctText: String {
        guard let pct else { return "—" }
        return "\(Int((pct * 100).rounded()))%"
    }

    /// "2h14m", "38m", the weekday a weekly window resets, or the date of a
    /// monthly one.
    private func resetText(now: Date) -> String {
        guard resetsAt > 0 else { return "" }
        let d = Date(timeIntervalSince1970: Double(resetsAt) / 1000)
        let ahead = d.timeIntervalSince(now)
        if isLong, ahead > 86_400 {
            let f = DateFormatter()
            f.dateFormat = ahead > 6 * 86_400 ? "MMM d" : "EEE"
            return f.string(from: d)
        }
        let s = max(0, Int(ahead))
        let h = s / 3600
        let m = (s % 3600) / 60
        return h > 0 ? "\(h)h\(m)m" : "\(m)m"
    }

    private var resetHelp: String {
        guard resetsAt > 0 else { return "" }
        let d = Date(timeIntervalSince1970: Double(resetsAt) / 1000)
        return "resets " + d.formatted(.dateTime.month(.abbreviated).day().weekday(.abbreviated).hour().minute())
    }
}

/// Stands in for an agent's bars until its limits can be read.
struct LimitHint: View {
    let source: String
    let agent: String
    let openSettings: () -> Void
    @Environment(\.notchTheme) private var t

    var body: some View {
        let text: String = {
            switch source {
            case "waiting": return "\(agent) limits after its next reply"
            case "other": return "Custom \(agent) status line in use"
            default: return "Turn on \(agent) limits in Settings"
            }
        }()
        Button(action: openSettings) {
            HStack(spacing: 5) {
                Image(systemName: source == "waiting" ? "hourglass" : "gauge.with.dots.needle.33percent")
                    .font(.system(size: 9))
                Text(text).font(.system(size: 10)).lineLimit(1)
            }
            .foregroundStyle(t.faint)
            .frame(maxWidth: .infinity, minHeight: 14, maxHeight: 14, alignment: .leading)
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .disabled(source == "waiting")
    }
}

// MARK: - Banners (usage limits, resets, finished turns)

/// Transient banners that drop below the notch: a 5-hour or weekly quota
/// crossing 90 / 95 / 100 %, a used window resetting, or an agent finishing a
/// turn. They retract by themselves, or at once when hovered.
struct LimitAlertStack: View {
    let alerts: [LimitAlert]
    let notchHeight: CGFloat

    var body: some View {
        VStack(spacing: 0) {
            Spacer().frame(height: notchHeight + 6)
            ForEach(alerts) { item in
                LimitAlertRow(alert: item)
                    .frame(height: NotchMode.alertRowHeight)
                    .transition(.move(edge: .top).combined(with: .opacity))
            }
            Spacer(minLength: 0)
        }
        .padding(.horizontal, NotchMode.alertPadding)
    }
}

/// A banner island: accent bar, agent logo, title + mono subtitle, a badge,
/// and the remaining lifetime as a thin accent line along the bottom.
struct LimitAlertRow: View {
    let alert: LimitAlert
    @State private var remaining: CGFloat = 1
    @Environment(\.notchTheme) private var t

    var body: some View {
        let accent: Color = {
            switch alert.kind {
            case .finished, .limitReset: return t.green
            case .limit: return t.limitColor(alert.threshold)
            }
        }()
        HStack(spacing: 10) {
            AccentBar(color: accent)
            AgentLogo(source: alert.source)
                .frame(width: 26, height: 26)
            VStack(alignment: .leading, spacing: 1) {
                Text(alert.title)
                    .font(.system(size: 12, weight: .semibold))
                    .foregroundStyle(t.fg)
                    .lineLimit(1)
                    .truncationMode(.tail)
                Text(alert.subtitle)
                    .font(t.mono(9.5))
                    .foregroundStyle(t.fgDim)
                    .lineLimit(1)
            }
            Spacer(minLength: 0)
            HStack(spacing: 4) {
                if alert.kind == .finished {
                    Image(systemName: "checkmark").font(.system(size: 9, weight: .heavy))
                } else if alert.kind == .limitReset {
                    Image(systemName: "arrow.counterclockwise").font(.system(size: 9, weight: .heavy))
                }
                Text(alert.kind == .limit ? "\(alert.pct)%" : alert.badge)
            }
            .font(t.mono(10.5, .bold))
            .foregroundStyle(accent)
            .padding(.horizontal, 8)
            .frame(height: 20)
            .background(RoundedRectangle(cornerRadius: 6, style: .continuous).fill(accent.opacity(0.14)))
            .padding(.trailing, 10)
        }
        .frame(maxHeight: .infinity)
        .background(alignment: .bottomLeading) {
            GeometryReader { g in
                accent.opacity(0.7)
                    .frame(width: max(0, g.size.width * remaining), height: 2)
                    .frame(maxHeight: .infinity, alignment: .bottom)
            }
        }
        .background(t.veil)
        .clipShape(RoundedRectangle(cornerRadius: NotchTheme.islandRadius, style: .continuous))
        .overlay(RoundedRectangle(cornerRadius: NotchTheme.islandRadius, style: .continuous).strokeBorder(t.edge, lineWidth: 1))
        .padding(.vertical, NotchMode.alertRowGap)
        .accessibilityElement(children: .combine)
        .onAppear {
            guard !alert.isPreview else { return }
            withAnimation(.linear(duration: alert.lifetime)) { remaining = 0 }
        }
    }
}

/// The colored bar on a banner's or alert's leading edge.
struct AccentBar: View {
    let color: Color
    var body: some View {
        RoundedRectangle(cornerRadius: 1.5, style: .continuous)
            .fill(color)
            .frame(width: 3)
            .padding(.vertical, 9)
            .padding(.leading, 6)
            .shadow(color: color.opacity(0.6), radius: 3)
    }
}

// MARK: - Attention alerts

/// Rows that drop below the notch when an agent needs a permission or an
/// answer. Clicking a row jumps to the agent's window (through makiwm when it
/// runs); × dismisses it. A prompt the agent's hook is holding for the notch
/// (opt-in) gets Allow once / Deny instead, with exactly what it asked for.
struct AlertStack: View {
    let alerts: [NotchFeed.Attention]
    let actions: NotchActions
    let notchHeight: CGFloat

    var body: some View {
        VStack(spacing: 0) {
            Spacer().frame(height: notchHeight + 6)
            ForEach(alerts) { a in
                Group {
                    if a.canDecide {
                        DecisionRow(
                            alert: a, focus: { actions.focus(a) }, dismiss: { actions.dismiss(a) },
                            decide: { allow, done in actions.decide(a, allow, done) })
                    } else {
                        AlertRow(alert: a, focus: { actions.focus(a) }, dismiss: { actions.dismiss(a) })
                    }
                }
                .frame(height: CGFloat(a.slots) * NotchMode.alertRowHeight)
                .transition(.move(edge: .top).combined(with: .opacity))
            }
            Spacer(minLength: 0)
        }
        .padding(.horizontal, NotchMode.alertPadding)
    }
}

struct AlertRow: View {
    let alert: NotchFeed.Attention
    let focus: () -> Void
    let dismiss: () -> Void
    @State private var hover = false
    @Environment(\.notchTheme) private var t

    var body: some View {
        HStack(spacing: 8) {
            Button(action: focus) {
                HStack(spacing: 10) {
                    AccentBar(color: t.yellow)
                    AgentLogo(source: alert.source)
                        .frame(width: 26, height: 26)
                    VStack(alignment: .leading, spacing: 1) {
                        Text(alert.text)
                            .font(.system(size: 12, weight: .semibold))
                            .foregroundStyle(t.fg)
                            .lineLimit(1)
                            .truncationMode(.tail)
                        HStack(spacing: 4) {
                            Text(AgentLogo.name(for: alert.source))
                            if !alert.project.isEmpty {
                                Text("·")
                                Text(alert.project)
                            }
                            Text("·")
                            SinceText(ms: alert.since)
                        }
                        .font(t.mono(9.5))
                        .foregroundStyle(t.fgDim)
                        .lineLimit(1)
                    }
                    Spacer(minLength: 0)
                    Text(alert.kind == "question" ? "Question" : "Permission")
                        .font(t.mono(9, .bold))
                        .foregroundStyle(t.yellow)
                        .padding(.horizontal, 6)
                        .frame(height: 18)
                        .background(RoundedRectangle(cornerRadius: 6, style: .continuous).fill(t.yellow.opacity(0.14)))
                    if alert.hostApp != nil || (alert.hostAppPid ?? 0) > 0 {
                        Image(systemName: "arrow.up.forward")
                            .font(.system(size: 10, weight: .bold))
                            .foregroundStyle(hover ? t.fg : t.faint)
                    }
                }
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .onHover { h in withAnimation(.easeOut(duration: 0.15)) { hover = h } }
            .help(alert.hostApp.map { "Switch to " + URL(fileURLWithPath: $0).deletingPathExtension().lastPathComponent } ?? alert.text)
            .accessibilityLabel("\(AgentLogo.name(for: alert.source)) \(alert.kind == "question" ? "asks" : "wants permission"): \(alert.text)")
            .accessibilityHint("Switches to the agent's window")

            Button(action: dismiss) {
                Image(systemName: "xmark")
                    .font(.system(size: 8.5, weight: .bold))
                    .foregroundStyle(t.fgDim)
                    .frame(width: 20, height: 20)
                    .background(Circle().fill(t.veil2))
                    .contentShape(Circle())
            }
            .buttonStyle(.plain)
            .help("Dismiss")
            .accessibilityLabel("Dismiss")
            .padding(.trailing, 8)
        }
        .frame(maxHeight: .infinity)
        .background(RoundedRectangle(cornerRadius: NotchTheme.islandRadius, style: .continuous).fill(hover ? t.veil2 : t.veil))
        .overlay(RoundedRectangle(cornerRadius: NotchTheme.islandRadius, style: .continuous).strokeBorder(t.edge, lineWidth: 1))
        .padding(.vertical, NotchMode.alertRowGap)
    }
}

/// A permission prompt the notch can answer: who asks, the exact tool and
/// command or file, and Allow once / Deny. Clicking the title still jumps to
/// the agent; × only hides the row (the agent's own prompt follows when the
/// wait ends).
struct DecisionRow: View {
    let alert: NotchFeed.Attention
    let focus: () -> Void
    let dismiss: () -> Void
    let decide: (_ allow: Bool, _ done: @escaping @MainActor (Bool) -> Void) -> Void
    @State private var busy = false
    @State private var missed = false
    @Environment(\.notchTheme) private var t

    private var agent: String { AgentLogo.name(for: alert.source) }
    private var tool: String { alert.tool ?? "a tool" }

    var body: some View {
        HStack(alignment: .top, spacing: 10) {
            AccentBar(color: t.yellow)
            AgentLogo(source: alert.source)
                .frame(width: 26, height: 26)
                .padding(.top, 9)
            VStack(alignment: .leading, spacing: 3) {
                Button(action: focus) {
                    Text("\(agent) wants to use \(tool)")
                        .font(.system(size: 12, weight: .semibold))
                        .foregroundStyle(t.fg)
                        .lineLimit(1)
                        .truncationMode(.middle)
                }
                .buttonStyle(.plain)
                .help("Switch to the agent")
                HStack(spacing: 4) {
                    if missed {
                        Text("No longer waiting. Answer in the agent.").foregroundStyle(t.yellow)
                    } else {
                        if !alert.project.isEmpty {
                            Text(alert.project)
                            Text("·")
                        }
                        SinceText(ms: alert.since)
                        if let by = alert.decideBy {
                            Text("·")
                            LeftText(ms: by)
                        }
                    }
                }
                .font(t.mono(9.5))
                .foregroundStyle(t.fgDim)
                .lineLimit(1)
                if let detail = alert.detail, !detail.isEmpty {
                    // In full, never truncated: canDecide only allows text that fits.
                    Text(detail)
                        .font(t.mono(9.5))
                        .foregroundStyle(t.fg)
                        .fixedSize(horizontal: false, vertical: true)
                        .textSelection(.enabled)
                        .padding(.horizontal, 6)
                        .padding(.vertical, 3)
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .background(RoundedRectangle(cornerRadius: NotchTheme.controlRadius, style: .continuous).fill(t.veil2))
                        .accessibilityLabel("\(tool): \(detail)")
                }
            }
            .padding(.vertical, 8)
            VStack(spacing: 5) {
                DecisionButton(label: "Allow once", color: t.green, disabled: busy || missed) { answer(true) }
                DecisionButton(label: "Deny", color: t.red, disabled: busy || missed) { answer(false) }
                Spacer(minLength: 0)
            }
            .padding(.top, 8)
            Button(action: dismiss) {
                Image(systemName: "xmark")
                    .font(.system(size: 8.5, weight: .bold))
                    .foregroundStyle(t.fgDim)
                    .frame(width: 20, height: 20)
                    .background(Circle().fill(t.veil2))
                    .contentShape(Circle())
            }
            .buttonStyle(.plain)
            .help("Hide (the agent will ask again in its own window)")
            .accessibilityLabel("Hide")
            .padding(.top, 8)
            .padding(.trailing, 8)
        }
        .frame(maxHeight: .infinity, alignment: .top)
        .background(RoundedRectangle(cornerRadius: NotchTheme.islandRadius, style: .continuous).fill(t.veil))
        .overlay(RoundedRectangle(cornerRadius: NotchTheme.islandRadius, style: .continuous).strokeBorder(t.edge, lineWidth: 1))
        .padding(.vertical, NotchMode.alertRowGap)
        .accessibilityElement(children: .contain)
        .accessibilityLabel("\(agent) wants permission to use \(tool)")
    }

    private func answer(_ allow: Bool) {
        busy = true
        decide(allow) { ok in
            busy = false
            if !ok { missed = true }
        }
    }
}

/// Allow once / Deny: tinted with the answer's color, filled on hover.
struct DecisionButton: View {
    let label: String
    let color: Color
    let disabled: Bool
    let action: () -> Void
    @State private var hover = false
    @Environment(\.notchTheme) private var t

    var body: some View {
        Button(action: action) {
            Text(label)
                .font(.system(size: 10.5, weight: .semibold))
                .foregroundStyle(hover && !disabled ? t.onAccent : color)
                .frame(width: 76, height: 22)
                .background(
                    RoundedRectangle(cornerRadius: NotchTheme.controlRadius, style: .continuous)
                        .fill(hover && !disabled ? color : color.opacity(0.14))
                )
                .contentShape(RoundedRectangle(cornerRadius: NotchTheme.controlRadius, style: .continuous))
        }
        .buttonStyle(.plain)
        .disabled(disabled)
        .opacity(disabled ? 0.5 : 1)
        .onHover { h in withAnimation(.easeOut(duration: 0.15)) { hover = h } }
        .help(label)
        .accessibilityLabel(label)
    }
}

/// "25s left" until a held prompt goes back to the agent, ticking.
struct LeftText: View {
    let ms: Int64
    var body: some View {
        TimelineView(.periodic(from: .now, by: 1)) { ctx in
            let s = max(0, Int(ms / 1000) - Int(ctx.date.timeIntervalSince1970))
            Text("\(s)s left").monospacedDigit()
        }
    }
}

/// "12s ago", ticking.
struct SinceText: View {
    let ms: Int64
    var body: some View {
        TimelineView(.periodic(from: .now, by: 1)) { ctx in
            let s = max(0, Int(ctx.date.timeIntervalSince1970) - Int(ms / 1000))
            Text(s < 60 ? "\(s)s ago" : s < 3600 ? "\(s / 60)m ago" : "\(s / 3600)h ago")
                .monospacedDigit()
        }
    }
}

// MARK: - Agent logos

/// The agent's real logo: the icon of the installed Claude / Antigravity app,
/// falling back to vibe-rpc's own art for that agent.
struct AgentLogo: View {
    let source: String

    var body: some View {
        Image(nsImage: AgentLogo.image(for: source))
            .resizable()
            .interpolation(.high)
            .aspectRatio(contentMode: .fit)
    }

    private static var cache: [String: NSImage] = [:]

    static func name(for source: String) -> String { Agents.name(for: source) }

    static func image(for source: String) -> NSImage {
        if let img = cache[source] { return img }
        if source == "codex" {
            let result = codexImage()
            cache[source] = result
            return result
        }
        if source == "copilot" {
            let result = copilotImage()
            cache[source] = result
            return result
        }
        if source == "jcode" {
            let result = jcodeImage()
            cache[source] = result
            return result
        }
        if source == "opencode" {
            let result = openCodeImage()
            cache[source] = result
            return result
        }
        let bundleID = source == "claude" ? "com.anthropic.claudefordesktop" : "com.google.antigravity"
        var img: NSImage?
        if let url = NSWorkspace.shared.urlForApplication(withBundleIdentifier: bundleID) {
            img = NSWorkspace.shared.icon(forFile: url.path)
        }
        if img == nil {
            let gif = FileManager.default.homeDirectoryForCurrentUser
                .appendingPathComponent(".vibe-rpc/gifs/\(source == "claude" ? "claude" : "agy")-idle.gif")
            img = NSImage(contentsOf: gif)
        }
        let result = img ?? NSImage(systemSymbolName: "sparkles", accessibilityDescription: nil) ?? NSImage()
        cache[source] = result
        return result
    }
}

extension AgentLogo {
    /// OpenCode is a CLI: use its desktop app's icon if installed, otherwise a
    /// neutral code tile.
    static func openCodeImage() -> NSImage {
        if let url = NSWorkspace.shared.urlForApplication(withBundleIdentifier: "ai.opencode.desktop") {
            return NSWorkspace.shared.icon(forFile: url.path)
        }
        let size = NSSize(width: 64, height: 64)
        return NSImage(size: size, flipped: false) { rect in
            NSColor(white: 0.16, alpha: 1).setFill()
            NSBezierPath(roundedRect: rect, xRadius: 14, yRadius: 14).fill()
            if let sym = NSImage(systemSymbolName: "chevron.left.forwardslash.chevron.right", accessibilityDescription: "OpenCode"),
                let tinted = sym.withSymbolConfiguration(.init(pointSize: 26, weight: .bold).applying(.init(paletteColors: [.white])))
            {
                let s = tinted.size
                tinted.draw(in: NSRect(x: (rect.width - s.width) / 2, y: (rect.height - s.height) / 2, width: s.width, height: s.height))
            }
            return true
        }
    }
}

extension AgentLogo {
    /// jcode runs in a terminal: a warm rust-slate tile with a lightning bolt.
    static func jcodeImage() -> NSImage {
        let size = NSSize(width: 64, height: 64)
        return NSImage(size: size, flipped: false) { rect in
            NSColor(red: 0.21, green: 0.13, blue: 0.10, alpha: 1).setFill()
            NSBezierPath(roundedRect: rect, xRadius: 14, yRadius: 14).fill()
            if let sym = NSImage(systemSymbolName: "bolt.fill", accessibilityDescription: "jcode"),
                let tinted = sym.withSymbolConfiguration(
                    .init(pointSize: 28, weight: .bold).applying(.init(paletteColors: [NSColor(red: 0.98, green: 0.75, blue: 0.14, alpha: 1)])))
            {
                let sz = tinted.size
                tinted.draw(in: NSRect(x: (rect.width - sz.width) / 2, y: (rect.height - sz.height) / 2, width: sz.width, height: sz.height))
            }
            return true
        }
    }

    /// Copilot CLI runs in a terminal, so there's no app icon: a slate tile
    /// with an airplane (original art, not GitHub's mark).
    static func copilotImage() -> NSImage {
        let size = NSSize(width: 64, height: 64)
        return NSImage(size: size, flipped: false) { rect in
            NSColor(red: 0.13, green: 0.16, blue: 0.21, alpha: 1).setFill()
            NSBezierPath(roundedRect: rect, xRadius: 14, yRadius: 14).fill()
            if let sym = NSImage(systemSymbolName: "airplane", accessibilityDescription: "Copilot"),
                let tinted = sym.withSymbolConfiguration(.init(pointSize: 26, weight: .bold).applying(.init(paletteColors: [.white])))
            {
                let sz = tinted.size
                tinted.draw(in: NSRect(x: (rect.width - sz.width) / 2, y: (rect.height - sz.height) / 2, width: sz.width, height: sz.height))
            }
            return true
        }
    }

    /// Codex: the desktop app's icon if installed, otherwise a "{ }" tile.
    static func codexImage() -> NSImage {
        for id in ["com.openai.codex", "com.openai.chatgpt.codex"] {
            if let url = NSWorkspace.shared.urlForApplication(withBundleIdentifier: id) {
                return NSWorkspace.shared.icon(forFile: url.path)
            }
        }
        let size = NSSize(width: 64, height: 64)
        return NSImage(size: size, flipped: false) { rect in
            NSColor(red: 0.16, green: 0.13, blue: 0.24, alpha: 1).setFill()
            NSBezierPath(roundedRect: rect, xRadius: 14, yRadius: 14).fill()
            if let sym = NSImage(systemSymbolName: "curlybraces", accessibilityDescription: "Codex"),
                let tinted = sym.withSymbolConfiguration(.init(pointSize: 28, weight: .bold).applying(.init(paletteColors: [.white])))
            {
                let sz = tinted.size
                tinted.draw(in: NSRect(x: (rect.width - sz.width) / 2, y: (rect.height - sz.height) / 2, width: sz.width, height: sz.height))
            }
            return true
        }
    }
}
