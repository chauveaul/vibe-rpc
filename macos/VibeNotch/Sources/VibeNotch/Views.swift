import AppKit
import SwiftUI
import VibeNotchCore

// VibeNotch: lives natively in the MacBook hardware notch with pure-black
// obsidian bezel morphing, per-agent usage-limit rings for the agents used this
// week (e.g. Claude 5h/Weekly, Antigravity Gemini 5h/Weekly + 3rd Party 5h/Weekly),
// AppKit-tracked instant hover + pin inspector, detached circular gear button,
// and an in-notch 2-tab Settings / Token costs drawer.

// MARK: - Ring Frame Reporting (Deterministic AppKit Hover)

private struct RingFramesPreferenceKey: PreferenceKey {
    static var defaultValue: [String: CGRect] = [:]
    static func reduce(value: inout [String: CGRect], nextValue: () -> [String: CGRect]) {
        value.merge(nextValue()) { _, new in new }
    }
}

// MARK: - Top Hardware Notch Shape

struct TopNotchShape: Shape {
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
        let t = min(topRadius, r.width / 4, r.height)
        let b = min(bottomRadius, (r.width - 2 * t) / 2, max(0, r.height - t))
        let k: CGFloat = 0.44771525

        var p = Path()
        p.move(to: CGPoint(x: r.minX, y: r.minY))
        p.addCurve(
            to: CGPoint(x: r.minX + t, y: r.minY + t),
            control1: CGPoint(x: r.minX + t * (1 - k), y: r.minY),
            control2: CGPoint(x: r.minX + t, y: r.minY + t * k)
        )
        p.addLine(to: CGPoint(x: r.minX + t, y: r.maxY - b))
        p.addCurve(
            to: CGPoint(x: r.minX + t + b, y: r.maxY),
            control1: CGPoint(x: r.minX + t, y: r.maxY - b * k),
            control2: CGPoint(x: r.minX + t + b * k, y: r.maxY)
        )
        p.addLine(to: CGPoint(x: r.maxX - t - b, y: r.maxY))
        p.addCurve(
            to: CGPoint(x: r.maxX - t, y: r.maxY - b),
            control1: CGPoint(x: r.maxX - t - b * k, y: r.maxY),
            control2: CGPoint(x: r.maxX - t, y: r.maxY - b * k)
        )
        p.addLine(to: CGPoint(x: r.maxX - t, y: r.minY + t))
        p.addCurve(
            to: CGPoint(x: r.maxX, y: r.minY),
            control1: CGPoint(x: r.maxX - t, y: r.minY + t * k),
            control2: CGPoint(x: r.maxX - t * (1 - k), y: r.minY)
        )
        p.closeSubpath()
        return p
    }
}

// MARK: - Actions & State

struct NotchActions {
    var hoverAgent: @MainActor (_ id: String) -> Void = { _ in }
    var togglePin: @MainActor (_ id: String) -> Void = { _ in }
    var selectPool: @MainActor (_ agentId: String, _ pool: String) -> Void = { _, _ in }
    var updateRingFrames: @MainActor (_ frames: [String: CGRect]) -> Void = { _ in }
    var toggleSettings: @MainActor () -> Void = {}
    var closeSettings: @MainActor () -> Void = {}
    var selectTab: @MainActor (_ tab: SettingsTab) -> Void = { _ in }
    var updateDraft: @MainActor (_ mutate: @escaping (inout SidebarSettings) -> Void) -> Void = { _ in }
    var saveSettings: @MainActor () -> Void = {}
    var setDisclosureExpanded: @MainActor (_ expanded: Bool) -> Void = { _ in }
    var connectDuet: @MainActor () -> Void = {}
    var refreshDuet: @MainActor () -> Void = {}
    var signOutDuet: @MainActor () -> Void = {}
    var openDuet: @MainActor () -> Void = {}
    var openBanner: @MainActor (LimitAlert) -> Void = { _ in }
    var dismissBanner: @MainActor (_ id: String) -> Void = { _ in }

    var open: @MainActor (_ page: String) -> Void = { _ in }
    var pauseToggle: @MainActor () -> Void = {}
    var focusActiveSession: @MainActor () -> Void = {}
    var focusSession: @MainActor (NotchFeed.Session) -> Void = { _ in }
    var focus: @MainActor (NotchFeed.Attention) -> Void = { _ in }
    var dismiss: @MainActor (NotchFeed.Attention) -> Void = { _ in }
    var decide: @MainActor (NotchFeed.Attention, _ allow: Bool, _ done: @escaping @MainActor (Bool) -> Void) -> Void = { _, _, done in done(false) }
}

struct NotchState {
    var mode: NotchMode
    var geometry: NotchGeometry
    var agents: [AgentRingItem]
    var models: [ModelRingItem] = []
    var inspectedAgentId: String?
    var pinnedAgentId: String?
    var selectedPools: [String: String] = [:]
    var settingsOpen: Bool = false
    var settingsTab: SettingsTab = .sidebar
    var settingsDisclosureExpanded: Bool = false
    var settings: SidebarSettings = SidebarSettings()
    var hasUnsavedSettings: Bool = false
    var feed: NotchFeed?
    var problem: String?
    var alerts: [NotchFeed.Attention] = []
    var limitAlerts: [LimitAlert] = []
    var duetConnected: Bool = false
    var duetStatusLabel: String = "Not connected"
    var duetLastUpdated: Date?

    var inspectedAgent: AgentRingItem? {
        if let id = inspectedAgentId, let found = agents.first(where: { $0.id == id }) { return found }
        return agents.first
    }

    func pool(for agent: AgentRingItem) -> String? {
        if let chosen = selectedPools[agent.id] { return chosen }
        return agent.activePool
    }
}

extension NotchMode {
    var isAlert: Bool {
        switch self {
        case .alert, .limitAlert: return true
        default: return false
        }
    }
}

// MARK: - Root

struct NotchRootView: View {
    @ObservedObject var controller: NotchController
    @ObservedObject var feed: FeedClient
    @ObservedObject var noren: NorenBridge

    var body: some View {
        let t = noren.theme
        NotchSilhouette(state: controller.state, actions: controller.actions)
            .contextMenu {
                Button(controller.settingsOpen ? "Close Notch Settings" : "Notch Settings…") {
                    if controller.mode != .expanded { controller.setMode(.expanded) }
                    controller.toggleSettings()
                }
                if controller.claudeDuet.status.isConnected {
                    Button("Open Claude Duet") { controller.claudeDuet.openInBrowser() }
                    Button("Refresh Claude Duet") { controller.claudeDuet.refreshNow() }
                } else {
                    Button("Connect Claude Duet…") { controller.claudeDuet.openSignInWindow() }
                }
                Button("Web Settings…") { controller.open("settings") }
                Button("Dashboard") { controller.open("serve") }
                Divider()
                Button("Turn Off VibeNotch") { controller.turnOff() }
            }
            .frame(width: TopNotchMetrics.panelSize.width, height: TopNotchMetrics.panelSize.height, alignment: .top)
            .environment(\.notchTheme, t)
            .animation(Motion.standard, value: t)
    }
}

// MARK: - Silhouette

struct NotchSilhouette: View {
    let state: NotchState
    var actions = NotchActions()
    @Environment(\.notchTheme) private var t
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    var body: some View {
        let g = state.geometry
        let mode = state.mode
        let size = TopNotchMetrics.silhouetteSize(
            mode: mode,
            settingsOpen: state.settingsOpen,
            disclosureExpanded: state.settingsDisclosureExpanded,
            geometry: g
        )
        let expanded = mode == .expanded
        let isAlert = mode.isAlert
        let shape = TopNotchShape(
            topRadius: expanded ? TopNotchMetrics.expandedFlare : (isAlert ? TopNotchMetrics.alertFlare : TopNotchMetrics.liveFlare),
            bottomRadius: expanded ? TopNotchMetrics.expandedRadius : (isAlert ? TopNotchMetrics.alertRadius : TopNotchMetrics.liveRadius)
        )
        let pWidth = TopNotchMetrics.panelSize.width
        let xCenter = pWidth / 2

        ZStack(alignment: .topLeading) {
            ZStack(alignment: .top) {
                shape.fill(Color.black)

                Group {
                    switch mode {
                    case .hidden:
                        if !g.hasPhysicalNotch && !g.yieldsToBar {
                            DotIndicator(active: state.feed?.active == true && state.feed?.paused != true)
                                .frame(width: size.width, height: size.height)
                        }
                    case .live:
                        LiveEars(
                            feed: state.feed,
                            agents: state.agents,
                            selectedPools: state.selectedPools,
                            ringDisplay: state.settings.ringDisplay,
                            notchWidth: g.notchWidth,
                            earWidth: g.earWidth,
                            height: g.notchHeight
                        )
                    case .expanded:
                        if state.settingsOpen {
                            InNotchSettingsView(
                                state: state,
                                actions: actions,
                                notchHeight: g.notchHeight
                            )
                        } else {
                            ExpandedNotchPanel(
                                state: state,
                                actions: actions,
                                notchHeight: g.notchHeight,
                                notchWidth: g.notchWidth
                            )
                        }
                    case .alert:
                        TopAlertStack(alerts: state.alerts, actions: actions, notchHeight: g.notchHeight)
                    case .limitAlert:
                        TopBannerStack(alerts: state.limitAlerts, actions: actions, notchHeight: g.notchHeight)
                    }
                }
                .transition(contentTransition)
            }
            .frame(width: size.width, height: size.height)
            .clipShape(shape)
            .shadow(
                color: .black.opacity(expanded ? 0.58 : (isAlert ? 0.45 : 0)),
                radius: expanded ? 24 : 16,
                y: expanded ? 10 : 6
            )
            .position(x: xCenter, y: size.height / 2)

            if expanded {
                FloatingGearButton(
                    isOpen: state.settingsOpen,
                    action: actions.toggleSettings
                )
                .position(
                    x: xCenter + size.width / 2 + TopNotchMetrics.gearGap + TopNotchMetrics.gearSize / 2,
                    y: size.height - TopNotchMetrics.gearSize / 2
                )
                .transition(
                    reduceMotion
                        ? .opacity
                        : .scale(scale: 0.65, anchor: .leading).combined(with: .opacity)
                )
            }
        }
        .coordinateSpace(name: "notchPanel")
        .onPreferenceChange(RingFramesPreferenceKey.self) { frames in
            actions.updateRingFrames(frames)
        }
        .frame(width: pWidth, height: TopNotchMetrics.panelSize.height, alignment: .top)
        .animation(Motion.standard, value: mode)
        .animation(Motion.standard, value: state.settingsOpen)
        .animation(Motion.standard, value: state.settingsDisclosureExpanded)
    }

    private var contentTransition: AnyTransition {
        if reduceMotion { return .opacity }
        return AnyTransition(BlurReplaceTransition(configuration: .downUp))
            .combined(with: .scale(scale: 0.97, anchor: .top))
    }
}

// MARK: - Idle White Dot (Notch-less Displays)

struct DotIndicator: View {
    let active: Bool
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @Environment(\.notchStill) private var still

    var body: some View {
        let shouldPulse = active && !reduceMotion && !still
        TimelineView(.animation(minimumInterval: 1.0 / 24, paused: !shouldPulse)) { ctx in
            let pulse = shouldPulse ? (0.8 + 0.2 * sin(ctx.date.timeIntervalSinceReferenceDate * 2.4)) : 1.0
            Circle()
                .fill(Color.white.opacity(pulse))
                .frame(width: 3.6, height: 3.6)
                .shadow(color: .white.opacity(active ? 0.6 : 0.25), radius: active ? 2.5 : 1)
        }
        .accessibilityLabel("VibeNotch")
    }
}

// MARK: - Live Activity Ears (Around Hardware Notch)

struct LiveEars: View {
    let feed: NotchFeed?
    let agents: [AgentRingItem]
    let selectedPools: [String: String]
    var ringDisplay: RingDisplayMode = .percent
    let notchWidth: CGFloat
    let earWidth: CGFloat
    let height: CGFloat

    private var isActive: Bool {
        feed?.active == true && feed?.paused != true
    }

    private var headlineAgent: AgentRingItem? {
        if isActive, let src = feed?.source, !src.isEmpty {
            if let match = agents.first(where: { $0.id == src || $0.provider == ModelProvider(raw: src) }) {
                return match
            }
        }
        return agents.max { a, b in
            a.maxFraction(selectedPool: selectedPools[a.id]) < b.maxFraction(selectedPool: selectedPools[b.id])
        } ?? agents.first
    }

    private var activeSource: String {
        if isActive, let src = feed?.source, !src.isEmpty { return src }
        return headlineAgent?.id ?? "claude"
    }

    private var activeProvider: ModelProvider {
        ModelProvider(raw: activeSource)
    }

    private var activeFraction: Double {
        if let match = headlineAgent {
            return match.primaryFraction(selectedPool: selectedPools[match.id])
        }
        if let lim = feed?.allLimits.first(where: { $0.hasPct && $0.agent == activeSource }) {
            return min(1, max(0, lim.pct))
        }
        return 0.35
    }

    private var maxFraction: Double {
        if let match = headlineAgent {
            return match.maxFraction(selectedPool: selectedPools[match.id])
        }
        return activeFraction
    }

    private var ringColor: Color {
        if maxFraction >= 0.95 { return Color(red: 0.98, green: 0.36, blue: 0.42) }
        if maxFraction >= 0.80 { return Color(red: 0.98, green: 0.78, blue: 0.36) }
        return activeProvider.ringColor
    }

    private var ringStrokeStyle: AnyShapeStyle {
        if maxFraction >= 0.80 { return AnyShapeStyle(ringColor) }
        return AnyShapeStyle(activeProvider.ringGradient)
    }

    var body: some View {
        let status = feed?.status ?? ""
        let accent = ringColor
        let others = isActive ? (activeCount(feed) - 1) : 0
        let ringSize = max(18, min(25, height - 10))
        let pctText: String = {
            let pct = Int((activeFraction * 100).rounded())
            return ringDisplay == .remaining ? "\(max(0, 100 - pct))%" : "\(pct)%"
        }()

        HStack(spacing: 0) {
            HStack(spacing: 0) {
                ZStack {
                    Circle()
                        .stroke(Color.white.opacity(isActive ? 0.18 : 0.12), lineWidth: 2.4)
                    Circle()
                        .trim(from: 0, to: max(0.05, activeFraction))
                        .stroke(ringStrokeStyle, style: StrokeStyle(lineWidth: 2.4, lineCap: .round))
                        .rotationEffect(.degrees(-90))
                        .shadow(color: accent.opacity(isActive ? 0.5 : 0.25), radius: isActive ? 2.5 : 1.5)
                    ProviderMark(provider: activeProvider, color: .white.opacity(isActive ? 1.0 : 0.78))
                        .frame(width: ringSize * 0.52, height: ringSize * 0.52)
                }
                .frame(width: ringSize, height: ringSize)
                .overlay(alignment: .bottomTrailing) {
                    if others > 0 {
                        Text("×\(others + 1)")
                            .font(.system(size: 7.5, weight: .bold, design: .monospaced))
                            .foregroundStyle(.black)
                            .padding(.horizontal, 3)
                            .frame(height: 11)
                            .background(Capsule().fill(.white))
                            .overlay(Capsule().stroke(Color.black, lineWidth: 1.5))
                            .offset(x: 9, y: 2)
                    }
                }
                Spacer(minLength: 0)
            }
            .padding(.leading, TopNotchMetrics.liveFlare + 6)
            .frame(width: earWidth)

            Spacer().frame(width: notchWidth)

            HStack(spacing: 4) {
                Spacer(minLength: 0)
                if isActive {
                    ActivityBars(color: accent, style: ActivityBars.Style(status: status), height: 10)
                    ElapsedText(start: feed?.sessionStart, fallback: feed?.today.hours ?? "", compact: true)
                        .font(.system(size: 10.5, weight: .medium, design: .monospaced))
                        .foregroundStyle(.white)
                        .lineLimit(1)
                        .fixedSize()
                } else {
                    Text(pctText)
                        .font(.system(size: 10.5, weight: .medium, design: .monospaced))
                        .foregroundStyle(Color.white.opacity(maxFraction >= 0.80 ? 0.92 : 0.65))
                        .lineLimit(1)
                        .fixedSize()
                }
            }
            .padding(.trailing, TopNotchMetrics.liveFlare + 6)
            .frame(width: earWidth)
        }
        .frame(height: height)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(liveLabel)
    }

    private var liveLabel: String {
        guard let f = feed else { return "vibe-rpc" }
        var s = "\(Agents.name(for: f.source)): \(f.statusLabel.isEmpty ? f.status : f.statusLabel)"
        if !f.project.isEmpty { s += " in \(f.project)" }
        return s
    }
}

func activeCount(_ f: NotchFeed?) -> Int {
    guard let f else { return 0 }
    let live: Set<String> = ["working", "thinking", "compacting", "notification", "dual", "trigger"]
    return max(f.active ? 1 : 0, f.running.filter { live.contains($0.status) }.count)
}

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

struct ElapsedText: View {
    let start: Int64?
    let fallback: String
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

// MARK: - Expanded Top-Notch Panel (Agent Usage-Limit Rings + Hover Inspector)

struct ExpandedNotchPanel: View {
    let state: NotchState
    let actions: NotchActions
    let notchHeight: CGFloat
    let notchWidth: CGFloat

    private var headerPad: CGFloat { TopNotchMetrics.expandedFlare + 12 }
    private var contentPad: CGFloat { TopNotchMetrics.expandedFlare + 10 }

    var body: some View {
        let f = state.feed
        let activeProvider = ModelProvider(raw: f?.source ?? "claude")

        VStack(spacing: 11) {
            // Top strip flanking the hardware notch
            HStack(spacing: 0) {
                HStack(spacing: 7) {
                    ProviderMark(provider: activeProvider, color: f?.active == true ? activeProvider.ringColor : .white.opacity(0.6))
                        .frame(width: 14, height: 14)
                    Text(f?.appName ?? "vibe-rpc")
                        .font(.system(size: 12, weight: .semibold))
                        .foregroundStyle(.white)
                        .lineLimit(1)
                    if let v = f?.version, !v.isEmpty {
                        Text("v\(v)")
                            .font(.system(size: 9.5, design: .monospaced))
                            .foregroundStyle(Color.white.opacity(0.36))
                    }
                    Spacer(minLength: 0)
                }

                Spacer().frame(width: notchWidth)

                HStack(spacing: 6) {
                    Spacer(minLength: 0)
                    NotchStatusPill(feed: f, accent: activeProvider.ringColor)
                }
            }
            .frame(height: TopNotchMetrics.headerHeight(notchHeight))
            .padding(.horizontal, headerPad)

            if let problem = state.problem, f == nil {
                Text(problem)
                    .font(.system(size: 12))
                    .foregroundStyle(Color.white.opacity(0.6))
                    .multilineTextAlignment(.center)
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
                    .padding(.horizontal, contentPad)
            } else {
                // Hero Row: Only the agents used this week (e.g. Claude & Antigravity)
                // on the left, with their full usage-limit windows on the right!
                HStack(alignment: .center, spacing: 14) {
                    if state.agents.isEmpty {
                        VStack(spacing: 6) {
                            Image(systemName: "sparkles")
                                .font(.system(size: 18))
                                .foregroundStyle(Color.white.opacity(0.4))
                            Text("No agents used this week")
                                .font(.system(size: 11.5))
                                .foregroundStyle(Color.white.opacity(0.5))
                        }
                        .frame(maxWidth: .infinity, maxHeight: .infinity)
                    } else {
                        let compactGrid = state.agents.count > 3
                        let ringDiameter: CGFloat = compactGrid ? 36 : (state.agents.count == 3 ? 46 : 54)
                        Group {
                            if compactGrid {
                                LazyVGrid(
                                    columns: Array(repeating: GridItem(.flexible(), spacing: 6), count: 3),
                                    spacing: 6
                                ) {
                                    ForEach(state.agents) { agent in
                                        AgentRingTile(
                                            agent: agent,
                                            selectedPool: state.pool(for: agent),
                                            display: state.settings.ringDisplay,
                                            ringStyle: state.settings.ringStyle,
                                            currency: state.settings.currency,
                                            selected: state.inspectedAgent?.id == agent.id,
                                            pinned: state.pinnedAgentId == agent.id,
                                            ringDiameter: ringDiameter,
                                            compact: true,
                                            onHover: { actions.hoverAgent(agent.id) },
                                            onTap: { actions.togglePin(agent.id) }
                                        )
                                    }
                                }
                            } else {
                                HStack(spacing: state.agents.count <= 2 ? 22 : 10) {
                                    ForEach(state.agents) { agent in
                                        AgentRingTile(
                                            agent: agent,
                                            selectedPool: state.pool(for: agent),
                                            display: state.settings.ringDisplay,
                                            ringStyle: state.settings.ringStyle,
                                            currency: state.settings.currency,
                                            selected: state.inspectedAgent?.id == agent.id,
                                            pinned: state.pinnedAgentId == agent.id,
                                            ringDiameter: ringDiameter,
                                            compact: false,
                                            onHover: { actions.hoverAgent(agent.id) },
                                            onTap: { actions.togglePin(agent.id) }
                                        )
                                    }
                                }
                            }
                        }
                        .frame(maxWidth: .infinity)

                        if let inspected = state.inspectedAgent {
                            AgentLimitsInspectorCard(
                                agent: inspected,
                                selectedPool: state.pool(for: inspected),
                                currency: state.settings.currency,
                                isPinned: state.pinnedAgentId == inspected.id,
                                duetConnected: state.duetConnected,
                                duetLastUpdated: state.duetLastUpdated,
                                onPin: { actions.togglePin(inspected.id) },
                                onSelectPool: { pool in actions.selectPool(inspected.id, pool) },
                                onConnectDuet: actions.connectDuet,
                                onRefreshDuet: actions.refreshDuet,
                                onOpenSettings: { actions.open("settings") }
                            )
                            .frame(width: 288)
                        }
                    }
                }
                .frame(height: 124)
                .padding(.horizontal, contentPad)

                LiveAndTodayStrip(feed: f, actions: actions)
                    .padding(.horizontal, contentPad)

                PillActionBar(
                    actions: actions,
                    paused: f?.paused ?? false,
                    pausedUntil: f?.pausedUntil
                )
                .padding(.horizontal, contentPad)
            }

            Spacer(minLength: 0)
        }
        .padding(.bottom, 12)
    }
}

private struct NotchStatusPill: View {
    let feed: NotchFeed?
    let accent: Color

    var body: some View {
        let active = feed?.active == true && feed?.paused != true
        let label: String = {
            guard let f = feed else { return "Starting…" }
            if f.paused { return "Paused" }
            if !f.daemonUp { return "Offline" }
            if f.status == "dual" { return "Dual" }
            return f.statusLabel.isEmpty ? f.status.capitalized : f.statusLabel
        }()
        let dotColor: Color = active ? accent : Color.white.opacity(0.35)

        HStack(spacing: 6) {
            Circle()
                .fill(dotColor)
                .frame(width: 6, height: 6)
                .shadow(color: active ? dotColor.opacity(0.8) : .clear, radius: 3)
            Text(label)
                .font(.system(size: 11, weight: .medium))
                .foregroundStyle(Color.white.opacity(0.82))
                .lineLimit(1)
            if active, let start = feed?.sessionStart {
                Text("·")
                    .foregroundStyle(Color.white.opacity(0.32))
                ElapsedText(start: start, fallback: "", compact: true)
                    .font(.system(size: 10.5, design: .monospaced))
                    .foregroundStyle(Color.white.opacity(0.65))
            }
        }
        .padding(.horizontal, 9)
        .frame(height: 22)
        .background(Capsule().fill(Color.white.opacity(0.08)))
    }
}

/// One circular usage-limit ring for an agent used this week.
/// Supports concentric dual rings (outer = 5h, inner = Weekly), amber/crimson
/// warning escalation at ≥80%/≥95%, a live active dot, first-click pinning, and
/// panel-local frame reporting via `RingFramesPreferenceKey` for 120Hz hover.
struct AgentRingTile: View {
    let agent: AgentRingItem
    let selectedPool: String?
    let display: RingDisplayMode
    var ringStyle: RingStyleMode = .dual
    let currency: CurrencySymbol
    let selected: Bool
    let pinned: Bool
    var ringDiameter: CGFloat = 54
    var compact: Bool = false
    let onHover: () -> Void
    let onTap: () -> Void

    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @Environment(\.notchStill) private var still

    private static let warnAmber = Color(red: 0.98, green: 0.78, blue: 0.36)
    private static let warnCrimson = Color(red: 0.98, green: 0.36, blue: 0.42)

    private func strokeColor(for fraction: Double, fallback: Color) -> Color {
        if fraction >= 0.95 { return Self.warnCrimson }
        if fraction >= 0.80 { return Self.warnAmber }
        return fallback
    }

    private func outerStrokeStyle(for fraction: Double) -> AnyShapeStyle {
        if fraction >= 0.95 { return AnyShapeStyle(Self.warnCrimson) }
        if fraction >= 0.80 { return AnyShapeStyle(Self.warnAmber) }
        return AnyShapeStyle(agent.provider.ringGradient)
    }

    var body: some View {
        let brandAccent = agent.provider.ringColor
        let frac = agent.primaryFraction(selectedPool: selectedPool)
        let secFrac = (ringStyle == .dual) ? agent.secondaryFraction(selectedPool: selectedPool) : nil
        let maxFrac = agent.maxFraction(selectedPool: selectedPool)
        let glowColor = strokeColor(for: maxFrac, fallback: brandAccent)
        let strokeW: CGFloat = compact ? 3.0 : 3.8
        let innerStrokeW: CGFloat = compact ? 1.9 : 2.3
        let innerDiameter = max(14, ringDiameter - (strokeW + innerStrokeW + 4.0))
        let hasDual = secFrac != nil
        let markSize = ringDiameter * (hasDual ? (compact ? 0.34 : 0.36) : 0.45)

        Button(action: onTap) {
            VStack(spacing: compact ? 3 : 6) {
                ZStack {
                    // Outer ring: primary 5h window
                    Circle()
                        .stroke(Color.white.opacity(selected ? 0.22 : 0.14), lineWidth: strokeW)
                    Circle()
                        .trim(from: 0, to: max(0.02, frac))
                        .stroke(outerStrokeStyle(for: frac), style: StrokeStyle(lineWidth: strokeW, lineCap: .round))
                        .rotationEffect(.degrees(-90))
                        .shadow(
                            color: glowColor.opacity(selected ? 0.65 : (maxFrac >= 0.80 ? 0.50 : 0.25)), radius: selected ? 5.5 : (maxFrac >= 0.80 ? 4.0 : 2.0)
                        )
                        .animation(.easeOut(duration: 0.4), value: frac)

                    // Optional concentric inner ring: Weekly window
                    if let sec = secFrac {
                        let innerColor = strokeColor(for: sec, fallback: brandAccent)
                        Circle()
                            .stroke(Color.white.opacity(selected ? 0.13 : 0.08), lineWidth: innerStrokeW)
                            .frame(width: innerDiameter, height: innerDiameter)
                        Circle()
                            .trim(from: 0, to: max(0.02, sec))
                            .stroke(innerColor.opacity(sec >= 0.80 ? 0.95 : 0.78), style: StrokeStyle(lineWidth: innerStrokeW, lineCap: .round))
                            .rotationEffect(.degrees(-90))
                            .frame(width: innerDiameter, height: innerDiameter)
                            .animation(.easeOut(duration: 0.4), value: sec)
                    }

                    ProviderMark(provider: agent.provider, color: .white)
                        .frame(width: markSize, height: markSize)
                }
                .frame(width: ringDiameter, height: ringDiameter)
                .overlay(alignment: .topTrailing) {
                    if agent.active {
                        LiveRingDot(color: brandAccent, animate: !reduceMotion && !still)
                            .offset(x: compact ? 1 : 2, y: compact ? -1 : -1)
                    }
                }
                .scaleEffect(selected ? 1.05 : 1.0)
                .animation(Motion.micro, value: selected)

                VStack(spacing: 1) {
                    HStack(spacing: 3) {
                        Text(agent.ringCaption(display: display, currency: currency, selectedPool: selectedPool))
                            .font(.system(size: compact ? 9.5 : 12, weight: .medium))
                            .monospacedDigit()
                            .foregroundStyle(
                                maxFrac >= 0.95 ? Self.warnCrimson : (maxFrac >= 0.80 ? Self.warnAmber : Color.white.opacity(selected ? 1.0 : 0.85))
                            )
                            .lineLimit(1)
                            .minimumScaleFactor(0.75)
                        if pinned {
                            Circle()
                                .fill(brandAccent)
                                .frame(width: 4, height: 4)
                        }
                    }
                    if !compact {
                        Text(agent.shortName)
                            .font(.system(size: 10))
                            .foregroundStyle(Color.white.opacity(selected ? 0.65 : 0.42))
                            .lineLimit(1)
                    }
                }
            }
            .padding(.vertical, compact ? 4 : 9)
            .padding(.horizontal, compact ? 6 : 10)
            .background(
                RoundedRectangle(cornerRadius: compact ? 11 : 16, style: .continuous)
                    .fill(Color.white.opacity(selected ? 0.08 : 0.0))
            )
            .contentShape(RoundedRectangle(cornerRadius: compact ? 11 : 16, style: .continuous))
        }
        .buttonStyle(.plain)
        .onHover { hovering in
            if hovering { onHover() }
        }
        .background(
            GeometryReader { geo in
                Color.clear.preference(
                    key: RingFramesPreferenceKey.self,
                    value: [agent.id: geo.frame(in: .named("notchPanel"))]
                )
            }
        )
        .animation(Motion.micro, value: selected)
        .accessibilityLabel("\(agent.name), \(agent.primaryPct(selectedPool: selectedPool)) percent used")
    }
}

private struct LiveRingDot: View {
    let color: Color
    let animate: Bool

    var body: some View {
        TimelineView(.animation(minimumInterval: 1.0 / 20, paused: !animate)) { ctx in
            let pulse = animate ? (0.72 + 0.28 * sin(ctx.date.timeIntervalSinceReferenceDate * 3.0)) : 1.0
            Circle()
                .fill(color)
                .frame(width: 7, height: 7)
                .overlay(Circle().stroke(Color.black, lineWidth: 1.5))
                .shadow(color: color.opacity(0.85 * pulse), radius: 3)
                .opacity(pulse)
        }
    }
}

/// Shows all recorded usage limits for the hovered/pinned agent:
/// - Claude: 5h and Weekly windows with progress bars & reset timers
/// - Antigravity: Gemini (5h & Weekly) AND Third-Party 3P (5h & Weekly) with pool toggle pills
/// - Codex / Copilot / others: all their recorded windows
struct AgentLimitsInspectorCard: View {
    let agent: AgentRingItem
    let selectedPool: String?
    let currency: CurrencySymbol
    let isPinned: Bool
    var duetConnected: Bool = false
    var duetLastUpdated: Date?
    let onPin: () -> Void
    let onSelectPool: (String) -> Void
    var onConnectDuet: () -> Void = {}
    var onRefreshDuet: () -> Void = {}
    let onOpenSettings: () -> Void
    @State private var hoverPin = false
    @State private var hoverConnect = false

    private var activePool: String {
        selectedPool ?? agent.activePool ?? "gemini"
    }

    var body: some View {
        let accent = agent.provider.ringColor

        VStack(alignment: .leading, spacing: 7) {
            // Header: Agent name + Antigravity Gemini/3P pills (when applicable) + Pin button
            HStack(alignment: .center, spacing: 6) {
                Text(agent.name)
                    .font(.system(size: 13.5, weight: .semibold))
                    .foregroundStyle(.white)
                    .lineLimit(1)

                if agent.hasThirdPartyPool {
                    HStack(spacing: 3) {
                        PoolChip(title: "Gemini", selected: activePool == "gemini", accent: accent) {
                            onSelectPool("gemini")
                        }
                        PoolChip(title: "3P", selected: activePool == "3p", accent: accent) {
                            onSelectPool("3p")
                        }
                    }
                }

                Spacer(minLength: 4)

                Button(action: onPin) {
                    Image(systemName: isPinned ? "pin.fill" : "pin")
                        .font(.system(size: 11.5, weight: .regular))
                        .foregroundStyle(isPinned ? accent : Color.white.opacity(hoverPin ? 0.9 : 0.45))
                        .frame(width: 22, height: 22)
                        .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
                .onHover { h in withAnimation(Motion.micro) { hoverPin = h } }
                .help(isPinned ? "Unpin \(agent.name)" : "Pin \(agent.name)")
            }

            if agent.windows.isEmpty {
                VStack(alignment: .leading, spacing: 6) {
                    Text("No live limit telemetry yet")
                        .font(.system(size: 11))
                        .foregroundStyle(Color.white.opacity(0.5))
                    Button(action: onOpenSettings) {
                        Text("Enable \(agent.name) limits in Settings →")
                            .font(.system(size: 10.5, weight: .medium))
                            .foregroundStyle(accent)
                    }
                    .buttonStyle(.plain)
                }
                .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .leading)
            } else if agent.hasThirdPartyPool {
                // Antigravity: show BOTH Gemini (5h, Weekly) and 3rd Party (5h, Weekly) directly on hover!
                let gemWins = agent.windows(forPool: "gemini")
                let tpWins = agent.windows(forPool: "3p")
                VStack(alignment: .leading, spacing: 4) {
                    ForEach(gemWins) { w in
                        LimitMetricRow(
                            label: "Gemini \(w.label)",
                            window: w,
                            accent: accent,
                            emphasized: activePool == "gemini"
                        )
                    }
                    ForEach(tpWins) { w in
                        LimitMetricRow(
                            label: "3P \(w.label)",
                            window: w,
                            accent: ModelProvider.claude.ringColor,
                            emphasized: activePool == "3p"
                        )
                    }
                }
            } else {
                // Claude (5h + Weekly + optional Duet/Extra $ rows) / Codex / Copilot
                let dense = agent.windows.count > 2
                let anyDollarValue = agent.windows.contains { $0.value != nil }
                VStack(alignment: .leading, spacing: dense ? 4 : 8) {
                    ForEach(agent.windows) { w in
                        LimitMetricRow(
                            label: w.label,
                            window: w,
                            accent: accent,
                            emphasized: true,
                            prominent: !dense,
                            labelWidthOverride: dense ? 52 : nil,
                            valueWidthOverride: anyDollarValue ? 62 : nil
                        )
                    }
                }
                .padding(.top, dense ? 0 : 2)
            }

            Spacer(minLength: 0)

            // Subtle weekly spend/token footer + live Duet sync pill or Connect CTA
            let isClaude = agent.id == "claude"
            if agent.weekTokens > 0 || agent.weekCost > 0 || isClaude {
                HStack(spacing: 6) {
                    if agent.weekTokens > 0 || agent.weekCost > 0 {
                        Text("7d:")
                            .foregroundStyle(Color.white.opacity(0.35))
                        Text(ModelRingItem.formatMoney(agent.weekCost, currency: currency))
                            .foregroundStyle(Color.white.opacity(0.72))
                        Text("·")
                            .foregroundStyle(Color.white.opacity(0.28))
                        Text("\(ModelRingItem.formatTokens(agent.weekTokens)) tok")
                            .foregroundStyle(Color.white.opacity(0.55))
                    }
                    Spacer(minLength: 4)
                    if isClaude {
                        if duetConnected {
                            TimelineView(.periodic(from: .now, by: 30)) { ctx in
                                Button(action: onRefreshDuet) {
                                    HStack(spacing: 4) {
                                        Circle()
                                            .fill(Color.green)
                                            .frame(width: 5, height: 5)
                                        Text(duetSyncLabel(now: ctx.date))
                                            .font(.system(size: 9.5, weight: .medium, design: .monospaced))
                                            .foregroundStyle(Color.white.opacity(hoverConnect ? 0.90 : 0.55))
                                    }
                                    .contentShape(Rectangle())
                                }
                                .buttonStyle(.plain)
                                .onHover { h in withAnimation(Motion.micro) { hoverConnect = h } }
                                .help("Claude Duet connected — click to refresh now")
                            }
                        } else {
                            Button(action: onConnectDuet) {
                                Text("Connect Duet →")
                                    .font(.system(size: 9.5, weight: .medium))
                                    .foregroundStyle(accent.opacity(hoverConnect ? 1.0 : 0.85))
                            }
                            .buttonStyle(.plain)
                            .onHover { h in withAnimation(Motion.micro) { hoverConnect = h } }
                            .help("Sign in to claude.ai for Duet dollar usage & notifications")
                        }
                    }
                }
                .font(.system(size: 10, design: .monospaced))
            }
        }
        .padding(.horizontal, 14)
        .padding(.vertical, 11)
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
        .background(
            RoundedRectangle(cornerRadius: 16, style: .continuous)
                .fill(Color.white.opacity(0.06))
        )
        .id(agent.id)
        .animation(.easeOut(duration: 0.14), value: agent.id)
    }

    private func duetSyncLabel(now: Date) -> String {
        guard let updated = duetLastUpdated else { return "Duet" }
        let sec = max(0, Int(now.timeIntervalSince(updated)))
        if sec < 60 { return "Duet · now" }
        let min = sec / 60
        if min < 60 { return "Duet · \(min)m" }
        return "Duet · \(min / 60)h"
    }
}

private struct PoolChip: View {
    let title: String
    let selected: Bool
    let accent: Color
    let action: () -> Void

    var body: some View {
        Button(action: action) {
            Text(title)
                .font(.system(size: 9.5, weight: selected ? .semibold : .regular))
                .foregroundStyle(selected ? Color.black : Color.white.opacity(0.62))
                .padding(.horizontal, 7)
                .frame(height: 17)
                .background(
                    Capsule().fill(selected ? accent : Color.white.opacity(0.10))
                )
                .contentShape(Capsule())
        }
        .buttonStyle(.plain)
    }
}

private struct LimitMetricRow: View {
    let label: String
    let window: NotchFeed.AgentWindow
    let accent: Color
    var emphasized: Bool = true
    var prominent: Bool = false
    var labelWidthOverride: CGFloat?
    var valueWidthOverride: CGFloat?

    var body: some View {
        let pctInt = Int((min(1, max(0, window.pct)) * 100).rounded())
        let barHeight: CGFloat = prominent ? 5.5 : 4.5
        let resolvedLabelWidth = labelWidthOverride ?? (prominent ? 46 : 74)
        let resolvedValueWidth = valueWidthOverride ?? (window.value != nil ? 62 : 32)
        let barColor: Color = {
            if window.pct >= 0.95 { return Color(red: 0.98, green: 0.36, blue: 0.42) }
            if window.pct >= 0.80 { return Color(red: 0.98, green: 0.78, blue: 0.36) }
            return accent
        }()

        TimelineView(.periodic(from: .now, by: 30)) { ctx in
            let pace = AgentLimitBuilder.paceFraction(window: window, now: ctx.date)
            let pacePct = pace.map { Int(($0 * 100).rounded()) }
            let aheadOfPace = pace.map { window.pct > $0 + 0.12 } ?? false

            HStack(spacing: 7) {
                Text(label)
                    .font(.system(size: prominent ? 11 : 10, weight: emphasized ? .medium : .regular))
                    .foregroundStyle(Color.white.opacity(emphasized ? 0.85 : 0.45))
                    .frame(width: resolvedLabelWidth, alignment: .leading)
                    .lineLimit(1)

                if window.hasPct {
                    GeometryReader { g in
                        let fillW = max(window.pct > 0 ? 3 : 0, g.size.width * min(1, max(0, window.pct)))
                        ZStack(alignment: .leading) {
                            Capsule().fill(Color.white.opacity(0.14))
                                .frame(height: barHeight)
                            Capsule()
                                .fill(barColor.opacity(emphasized ? 1.0 : 0.45))
                                .frame(width: fillW, height: barHeight)
                                .animation(.easeOut(duration: 0.35), value: window.pct)

                            // Subtle 1.5pt pace tick showing elapsed fraction of the reset window
                            if let pace {
                                let tickX = max(1, min(g.size.width - 1, g.size.width * pace))
                                Capsule()
                                    .fill(Color.black.opacity(0.75))
                                    .frame(width: 3.0, height: barHeight + 4)
                                    .position(x: tickX, y: g.size.height / 2)
                                Capsule()
                                    .fill(
                                        (aheadOfPace ? Color(red: 0.98, green: 0.82, blue: 0.45) : Color.white)
                                            .opacity(emphasized ? 0.92 : 0.45)
                                    )
                                    .frame(width: 1.5, height: barHeight + 3)
                                    .position(x: tickX, y: g.size.height / 2)
                            }
                        }
                        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .leading)
                    }
                    .frame(height: barHeight + 5)
                } else {
                    Spacer(minLength: 0)
                }

                Text(window.value ?? "\(pctInt)%")
                    .font(.system(size: prominent ? 11.5 : 10.5, weight: .semibold, design: .monospaced))
                    .foregroundStyle(Color.white.opacity(emphasized ? 0.96 : 0.55))
                    .frame(width: resolvedValueWidth, alignment: .trailing)
                    .lineLimit(1)
                    .minimumScaleFactor(0.8)

                Text(AgentLimitBuilder.resetLabel(resetsAt: window.resetsAt, isLong: window.isLong, now: ctx.date))
                    .font(.system(size: 9.5, design: .monospaced))
                    .foregroundStyle(Color.white.opacity(emphasized ? 0.48 : 0.32))
                    .frame(width: 42, alignment: .trailing)
                    .lineLimit(1)
            }
            .frame(height: prominent ? 19 : 15)
            .help(paceHelp(pct: pctInt, pacePct: pacePct))
        }
    }

    private func paceHelp(pct: Int, pacePct: Int?) -> String {
        guard let pacePct else { return "\(label): \(pct)% used" }
        let delta = pct - pacePct
        let verdict = delta > 12 ? "ahead of pace" : (delta < -12 ? "under pace" : "on pace")
        return "\(label): \(pct)% used · \(pacePct)% of window elapsed (\(verdict))"
    }
}

/// Compact borderless strip combining clickable live coding sessions (click to
/// jump straight to that terminal/IDE window) and today's tokens / hours / cost
/// / streak / goal progress.
struct LiveAndTodayStrip: View {
    let feed: NotchFeed?
    var actions = NotchActions()
    @State private var hoverPrimary = false

    var body: some View {
        let f = feed
        let d = f?.today ?? NotchFeed.Today()
        let active = f?.active == true && f?.paused != true

        HStack(spacing: 12) {
            VStack(alignment: .leading, spacing: 3) {
                Button {
                    if active { actions.focusActiveSession() }
                } label: {
                    VStack(alignment: .leading, spacing: 2) {
                        HStack(spacing: 6) {
                            Text(active ? (f?.details.isEmpty == false ? f!.details : "Active session") : "Away — no active session")
                                .font(.system(size: 11.5, weight: .medium))
                                .foregroundStyle(Color.white.opacity(active ? 0.95 : 0.55))
                                .lineLimit(1)
                            if let model = f?.model, !model.isEmpty, active {
                                Text(model)
                                    .font(.system(size: 9.5, weight: .medium))
                                    .foregroundStyle(Color.white.opacity(0.65))
                                    .padding(.horizontal, 6)
                                    .frame(height: 16)
                                    .background(Capsule().fill(Color.white.opacity(0.10)))
                                    .lineLimit(1)
                            }
                            if active && hoverPrimary {
                                Image(systemName: "arrow.up.forward")
                                    .font(.system(size: 8.5, weight: .semibold))
                                    .foregroundStyle(Color.white.opacity(0.65))
                                    .transition(.opacity)
                            }
                        }

                        if let st = f?.state, !st.isEmpty {
                            Text(st)
                                .font(.system(size: 10, design: .monospaced))
                                .foregroundStyle(Color.white.opacity(0.45))
                                .lineLimit(1)
                        }
                    }
                    .padding(.horizontal, 5)
                    .padding(.vertical, 2)
                    .background(
                        RoundedRectangle(cornerRadius: 7, style: .continuous)
                            .fill(Color.white.opacity(active && hoverPrimary ? 0.09 : 0))
                    )
                    .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
                .disabled(!active)
                .onHover { h in withAnimation(Motion.micro) { hoverPrimary = h } }
                .help(active ? "Jump to active session" : "")

                let others = otherSessions(f)
                if !others.isEmpty {
                    HStack(spacing: 5) {
                        ForEach(others.prefix(2)) { s in
                            SessionJumpChip(session: s) {
                                actions.focusSession(s)
                            }
                        }
                    }
                    .padding(.leading, 4)
                }
            }
            .frame(maxWidth: .infinity, alignment: .leading)

            Rectangle()
                .fill(Color.white.opacity(0.10))
                .frame(width: 0.5, height: 28)

            VStack(alignment: .trailing, spacing: 4) {
                HStack(spacing: 6) {
                    Text("\(d.tokens) tok")
                        .font(.system(size: 11, weight: .semibold, design: .monospaced))
                        .foregroundStyle(.white)
                    Text("·")
                        .foregroundStyle(Color.white.opacity(0.3))
                    Text("\(d.hours)")
                        .font(.system(size: 10.5, design: .monospaced))
                        .foregroundStyle(Color.white.opacity(0.75))
                    Text("·")
                        .foregroundStyle(Color.white.opacity(0.3))
                    Text(d.cost)
                        .font(.system(size: 10.5, design: .monospaced))
                        .foregroundStyle(Color.white.opacity(0.75))
                }
                .lineLimit(1)

                HStack(spacing: 8) {
                    if d.streak > 0 {
                        HStack(spacing: 3) {
                            Image(systemName: "flame.fill")
                                .font(.system(size: 8.5))
                                .foregroundStyle(Color.orange)
                            Text("\(d.streak)d")
                                .font(.system(size: 9.5, design: .monospaced))
                                .foregroundStyle(Color.white.opacity(0.55))
                        }
                    }
                    if d.goalPct > 0 || d.goalLabel != nil {
                        GeometryReader { g in
                            ZStack(alignment: .leading) {
                                Capsule().fill(Color.white.opacity(0.14))
                                Capsule()
                                    .fill(d.goalPct >= 1 ? ModelProvider.gemini.ringColor : Color.white.opacity(0.85))
                                    .frame(width: max(3, g.size.width * min(1, d.goalPct)))
                            }
                        }
                        .frame(width: 58, height: 3.5)
                        .help(d.goalLabel ?? "Daily goal")
                    }
                }
            }
        }
        .padding(.horizontal, 11)
        .padding(.vertical, 8)
        .background(
            RoundedRectangle(cornerRadius: 14, style: .continuous)
                .fill(Color.white.opacity(0.055))
        )
    }

    private func otherSessions(_ feed: NotchFeed?) -> [NotchFeed.Session] {
        guard let f = feed else { return [] }
        var list = f.running
        if let i = list.firstIndex(where: { $0.source == f.source && $0.project == f.project }) {
            list.remove(at: i)
        }
        return list
    }
}

private struct SessionJumpChip: View {
    let session: NotchFeed.Session
    let action: () -> Void
    @State private var hover = false

    var body: some View {
        let color = ModelProvider(raw: session.source).ringColor
        Button(action: action) {
            HStack(spacing: 4) {
                Circle()
                    .fill(color)
                    .frame(width: 5, height: 5)
                Text(session.project.isEmpty ? Agents.name(for: session.source) : session.project)
                    .foregroundStyle(Color.white.opacity(hover ? 0.92 : 0.60))
                if hover {
                    Image(systemName: "arrow.up.forward")
                        .font(.system(size: 7.5, weight: .semibold))
                        .foregroundStyle(color)
                }
            }
            .font(.system(size: 9.5, design: .monospaced))
            .lineLimit(1)
            .padding(.horizontal, 6)
            .frame(height: 17)
            .background(
                Capsule().fill(Color.white.opacity(hover ? 0.14 : 0.07))
            )
            .contentShape(Capsule())
        }
        .buttonStyle(.plain)
        .onHover { h in withAnimation(Motion.micro) { hover = h } }
        .help("Jump to \(Agents.name(for: session.source))\(session.project.isEmpty ? "" : " (\(session.project))")")
    }
}

struct PillActionBar: View {
    let actions: NotchActions
    let paused: Bool
    let pausedUntil: Int64?

    var body: some View {
        HStack(spacing: 7) {
            NotchPillButton(
                icon: paused ? "play.fill" : "pause.fill",
                label: paused ? "Resume" : "Pause 30m",
                prominent: paused
            ) { actions.pauseToggle() }

            if paused, let until = pausedUntil {
                Text("until \(Date(timeIntervalSince1970: Double(until) / 1000).formatted(date: .omitted, time: .shortened))")
                    .font(.system(size: 9.5, design: .monospaced))
                    .foregroundStyle(Color.white.opacity(0.42))
            }

            Spacer()

            NotchPillButton(icon: "square.grid.2x2", label: "Dashboard") { actions.open("serve") }
        }
    }
}

struct NotchPillButton: View {
    let icon: String
    let label: String
    var prominent = false
    let action: () -> Void
    @State private var hover = false

    var body: some View {
        Button(action: action) {
            HStack(spacing: 5) {
                Image(systemName: icon)
                    .font(.system(size: 9.5, weight: .semibold))
                Text(label)
                    .font(.system(size: 11, weight: .medium))
            }
            .foregroundStyle(prominent ? Color.black : Color.white.opacity(hover ? 0.96 : 0.72))
            .padding(.horizontal, 11)
            .frame(height: 27)
            .background(
                Capsule()
                    .fill(prominent ? Color.white : Color.white.opacity(hover ? 0.14 : 0.08))
            )
            .contentShape(Capsule())
        }
        .buttonStyle(.plain)
        .onHover { h in withAnimation(Motion.micro) { hover = h } }
        .help(label)
    }
}

// MARK: - Detached Floating Circular Gear Button

struct FloatingGearButton: View {
    let isOpen: Bool
    let action: () -> Void
    @State private var hover = false

    var body: some View {
        Button(action: action) {
            ZStack {
                Circle()
                    .fill(Color.black)
                    .shadow(color: .black.opacity(0.55), radius: 12, y: 4)
                Image(systemName: "gearshape")
                    .font(.system(size: 16.5, weight: .regular))
                    .foregroundStyle(Color.white.opacity(isOpen || hover ? 1.0 : 0.88))
                    .rotationEffect(.degrees(isOpen ? 45 : 0))
            }
            .frame(width: TopNotchMetrics.gearSize, height: TopNotchMetrics.gearSize)
            .scaleEffect(hover ? 1.06 : 1.0)
            .contentShape(Circle())
        }
        .buttonStyle(.plain)
        .onHover { h in withAnimation(Motion.micro) { hover = h } }
        .animation(Motion.standard, value: isOpen)
        .help(isOpen ? "Back to limits" : "Notch & token cost settings")
        .accessibilityLabel("Settings")
    }
}

// MARK: - In-Notch Two-Tab Settings View ("Notch" & "Token costs")

struct InNotchSettingsView: View {
    let state: NotchState
    let actions: NotchActions
    let notchHeight: CGFloat

    private var padX: CGFloat { TopNotchMetrics.expandedFlare + 12 }

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            Spacer()
                .frame(height: TopNotchMetrics.headerHeight(notchHeight) - 6)

            HStack(alignment: .center, spacing: 16) {
                ForEach(SettingsTab.allCases, id: \.self) { tab in
                    Button {
                        actions.selectTab(tab)
                    } label: {
                        Text(tab.rawValue)
                            .font(.system(size: 14.5, weight: state.settingsTab == tab ? .semibold : .medium))
                            .foregroundStyle(Color.white.opacity(state.settingsTab == tab ? 0.96 : 0.42))
                    }
                    .buttonStyle(.plain)
                }
                Spacer()
                Button(action: actions.closeSettings) {
                    Image(systemName: "xmark")
                        .font(.system(size: 9.5, weight: .semibold))
                        .foregroundStyle(Color.white.opacity(0.85))
                        .frame(width: 24, height: 24)
                        .background(Circle().fill(Color.white.opacity(0.14)))
                        .contentShape(Circle())
                }
                .buttonStyle(.plain)
                .help("Close")
                .accessibilityLabel("Close settings")
            }

            if state.settingsTab == .sidebar {
                NotchSettingsTab(
                    settings: state.settings,
                    duetConnected: state.duetConnected,
                    duetStatusLabel: state.duetStatusLabel,
                    actions: actions
                )
                .transition(.opacity)
            } else {
                TokenCostsTab(items: state.models, settings: state.settings, actions: actions)
                    .transition(.opacity)
            }

            Spacer(minLength: 0)

            Button(action: actions.saveSettings) {
                Text("Save changes")
                    .font(.system(size: 13, weight: .semibold))
                    .foregroundStyle(Color.black)
                    .frame(maxWidth: .infinity)
                    .frame(height: 36)
                    .background(
                        Capsule()
                            .fill(Color.white.opacity(state.hasUnsavedSettings ? 1.0 : 0.90))
                    )
                    .contentShape(Capsule())
            }
            .buttonStyle(.plain)
        }
        .padding(.horizontal, padX)
        .padding(.bottom, 16)
    }
}

struct NotchSettingsTab: View {
    let settings: SidebarSettings
    var duetConnected: Bool = false
    var duetStatusLabel: String = "Not connected"
    let actions: NotchActions

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            SettingsGroup(label: "Ring label") {
                SegmentedPillControl(
                    options: RingDisplayMode.notchOptions,
                    selection: RingDisplayMode.notchOptions.contains(settings.ringDisplay) ? settings.ringDisplay : .percent,
                    title: { $0.notchTitle(currency: settings.currency) },
                    onSelect: { mode in actions.updateDraft { $0.ringDisplay = mode } }
                )
            }

            SettingsGroup(label: "Ring style") {
                SegmentedPillControl(
                    options: RingStyleMode.allCases,
                    selection: settings.ringStyle,
                    title: { $0.title },
                    onSelect: { style in actions.updateDraft { $0.ringStyle = style } }
                )
            }

            SettingsGroup(label: "Limit alerts") {
                SegmentedPillControl(
                    options: LimitAlertThreshold.allCases,
                    selection: settings.limitAlertThreshold,
                    title: { $0.title },
                    onSelect: { threshold in actions.updateDraft { $0.limitAlertThreshold = threshold } }
                )
            }

            SettingsGroup(label: "When idle") {
                SegmentedPillControl(
                    options: IdleNotchMode.allCases,
                    selection: settings.idleMode,
                    title: { $0.title },
                    onSelect: { idle in actions.updateDraft { $0.idleMode = idle } }
                )
            }

            SettingsGroup(label: "Claude Duet (dollar usage & alerts)") {
                VStack(spacing: 6) {
                    HStack(spacing: 6) {
                        Circle()
                            .fill(duetConnected ? Color.green : ModelProvider.claude.ringColor.opacity(0.65))
                            .frame(width: 6, height: 6)
                        Text(duetStatusLabel)
                            .font(.system(size: 11))
                            .foregroundStyle(Color.white.opacity(duetConnected ? 0.88 : 0.60))
                            .lineLimit(1)
                        Spacer(minLength: 4)
                        if duetConnected {
                            Button(action: actions.refreshDuet) {
                                Text("Refresh")
                                    .font(.system(size: 10, weight: .medium))
                                    .foregroundStyle(.white.opacity(0.85))
                                    .padding(.horizontal, 8)
                                    .frame(height: 22)
                                    .background(Capsule().fill(Color.white.opacity(0.14)))
                            }
                            .buttonStyle(.plain)
                            Button(action: actions.signOutDuet) {
                                Text("Sign out")
                                    .font(.system(size: 10, weight: .medium))
                                    .foregroundStyle(.white.opacity(0.65))
                                    .padding(.horizontal, 8)
                                    .frame(height: 22)
                                    .background(Capsule().fill(Color.white.opacity(0.08)))
                            }
                            .buttonStyle(.plain)
                        } else {
                            Button(action: actions.connectDuet) {
                                Text("Sign in…")
                                    .font(.system(size: 10.5, weight: .semibold))
                                    .foregroundStyle(.black)
                                    .padding(.horizontal, 10)
                                    .frame(height: 22)
                                    .background(Capsule().fill(ModelProvider.claude.ringColor))
                            }
                            .buttonStyle(.plain)
                        }
                    }
                    .padding(.horizontal, 9)
                    .frame(height: 32)
                    .background(
                        RoundedRectangle(cornerRadius: 10, style: .continuous)
                            .fill(Color.white.opacity(0.07))
                    )

                    HStack(spacing: 8) {
                        Text("Count Duet in token totals")
                            .font(.system(size: 11))
                            .foregroundStyle(Color.white.opacity(0.70))
                        Spacer()
                        HStack(spacing: 2) {
                            ForEach([true, false], id: \.self) { on in
                                let selected = settings.includeDuetInTokens == on
                                Button {
                                    actions.updateDraft { $0.includeDuetInTokens = on }
                                } label: {
                                    Text(on ? "On" : "Off")
                                        .font(.system(size: 10, weight: selected ? .semibold : .regular))
                                        .foregroundStyle(Color.white.opacity(selected ? 0.96 : 0.55))
                                        .padding(.horizontal, 9)
                                        .frame(height: 20)
                                        .background(
                                            RoundedRectangle(cornerRadius: 6, style: .continuous)
                                                .fill(selected ? Color.white.opacity(0.22) : Color.clear)
                                        )
                                }
                                .buttonStyle(.plain)
                            }
                        }
                        .padding(2)
                        .background(
                            RoundedRectangle(cornerRadius: 8, style: .continuous)
                                .fill(Color.white.opacity(0.07))
                        )
                    }
                    .padding(.horizontal, 4)
                }
            }

            Text("⌃⌥N toggle · ← → agents · Space pin · Esc close")
                .font(.system(size: 10, design: .monospaced))
                .foregroundStyle(Color.white.opacity(0.40))
                .lineLimit(1)
                .minimumScaleFactor(0.85)
                .padding(.top, 1)
        }
    }
}

struct SettingsGroup<Content: View>: View {
    let label: String
    @ViewBuilder var content: Content

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            Text(label)
                .font(.system(size: 11))
                .foregroundStyle(Color.white.opacity(0.55))
            content
        }
    }
}

struct SegmentedPillControl<Option: Hashable>: View {
    let options: [Option]
    let selection: Option
    let title: (Option) -> String
    let onSelect: (Option) -> Void

    var body: some View {
        HStack(spacing: 3) {
            ForEach(options, id: \.self) { opt in
                let selected = opt == selection
                Button {
                    onSelect(opt)
                } label: {
                    Text(title(opt))
                        .font(.system(size: 11.5, weight: selected ? .medium : .regular))
                        .foregroundStyle(Color.white.opacity(selected ? 0.96 : 0.62))
                        .lineLimit(1)
                        .minimumScaleFactor(0.8)
                        .frame(maxWidth: .infinity)
                        .frame(height: 27)
                        .background(
                            RoundedRectangle(cornerRadius: 8, style: .continuous)
                                .fill(selected ? Color.white.opacity(0.22) : Color.clear)
                        )
                        .contentShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
                }
                .buttonStyle(.plain)
            }
        }
        .padding(3)
        .background(
            RoundedRectangle(cornerRadius: 10.5, style: .continuous)
                .fill(Color.white.opacity(0.07))
        )
    }
}

struct TokenCostsTab: View {
    let items: [ModelRingItem]
    let settings: SidebarSettings
    let actions: NotchActions

    @State private var showUnitPrices = false
    @State private var showEditRates = false

    private var totals: SidebarTotals { SidebarTotals(items: items) }

    var body: some View {
        VStack(alignment: .leading, spacing: 9) {
            HStack(spacing: 6) {
                Text("Model").frame(maxWidth: .infinity, alignment: .leading)
                Text("Used").frame(width: 38, alignment: .trailing)
                Text("Spent").frame(width: 52, alignment: .trailing)
                Text("Left").frame(width: 52, alignment: .trailing)
            }
            .font(.system(size: 10.5))
            .foregroundStyle(Color.white.opacity(0.44))

            VStack(spacing: 8) {
                ForEach(items) { item in
                    HStack(spacing: 6) {
                        HStack(spacing: 7) {
                            ProviderMark(provider: item.provider, color: item.provider.ringColor)
                                .frame(width: 14, height: 14)
                            Text(item.name)
                                .foregroundStyle(Color.white.opacity(0.92))
                                .lineLimit(1)
                                .truncationMode(.tail)
                        }
                        .frame(maxWidth: .infinity, alignment: .leading)

                        Text("\(item.usedPct)%")
                            .foregroundStyle(Color.white.opacity(0.88))
                            .frame(width: 38, alignment: .trailing)
                        Text(item.formattedSpent(currency: settings.currency))
                            .foregroundStyle(Color.white.opacity(0.92))
                            .frame(width: 52, alignment: .trailing)
                        Text(item.formattedLeft(currency: settings.currency))
                            .foregroundStyle(Color.white.opacity(0.92))
                            .frame(width: 52, alignment: .trailing)
                    }
                    .font(.system(size: 11.5))
                    .monospacedDigit()
                }
            }

            Rectangle()
                .fill(Color.white.opacity(0.12))
                .frame(height: 0.5)
                .padding(.vertical, 1)

            HStack(spacing: 6) {
                Text("Total")
                    .font(.system(size: 13, weight: .semibold))
                    .foregroundStyle(.white)
                    .frame(maxWidth: .infinity, alignment: .leading)
                Text("\(totals.usedPct)%")
                    .font(.system(size: 12.5, weight: .medium))
                    .foregroundStyle(.white)
                    .frame(width: 38, alignment: .trailing)
                Text(ModelRingItem.formatMoney(totals.spent, currency: settings.currency))
                    .font(.system(size: 12.5, weight: .semibold))
                    .foregroundStyle(.white)
                    .frame(width: 52, alignment: .trailing)
                Text(ModelRingItem.formatMoney(totals.left, currency: settings.currency))
                    .font(.system(size: 12.5, weight: .semibold))
                    .foregroundStyle(.white)
                    .frame(width: 52, alignment: .trailing)
            }
            .monospacedDigit()

            Text(
                settings.dataSource == .demo
                    ? "Demo estimates use sample rates by default."
                    : "Estimated from local transcripts · \(settings.period.title.lowercased())."
            )
            .font(.system(size: 10))
            .foregroundStyle(Color.white.opacity(0.42))

            Rectangle()
                .fill(Color.white.opacity(0.10))
                .frame(height: 0.5)

            DisclosureRow(
                title: "Token usage and unit prices",
                isExpanded: $showUnitPrices,
                onToggle: { syncExpansion(unit: $0, edit: showEditRates) }
            ) {
                VStack(spacing: 5) {
                    ForEach(items) { item in
                        HStack {
                            Text(item.name)
                                .lineLimit(1)
                                .foregroundStyle(Color.white.opacity(0.75))
                            Spacer()
                            Text(ModelRingItem.formatTokens(item.tokens) + " tok")
                                .foregroundStyle(Color.white.opacity(0.60))
                            if item.inputRate > 0 || item.outputRate > 0 {
                                Text(
                                    String(
                                        format: "%@%.2f/%@%.0f",
                                        settings.currency.symbol, item.inputRate,
                                        settings.currency.symbol, item.outputRate)
                                )
                                .foregroundStyle(Color.white.opacity(0.45))
                            }
                        }
                        .font(.system(size: 10.5))
                        .monospacedDigit()
                    }
                }
                .padding(.top, 4)
            }

            Rectangle()
                .fill(Color.white.opacity(0.10))
                .frame(height: 0.5)

            DisclosureRow(
                title: "Edit rates and token mix",
                isExpanded: $showEditRates,
                onToggle: { syncExpansion(unit: showUnitPrices, edit: $0) }
            ) {
                VStack(alignment: .leading, spacing: 7) {
                    HStack {
                        Text("Currency")
                            .font(.system(size: 10.5))
                            .foregroundStyle(Color.white.opacity(0.55))
                        Spacer()
                        HStack(spacing: 4) {
                            ForEach(CurrencySymbol.allCases, id: \.self) { cur in
                                Button {
                                    actions.updateDraft { $0.currency = cur }
                                } label: {
                                    Text(cur.label)
                                        .font(.system(size: 10, weight: .medium))
                                        .foregroundStyle(settings.currency == cur ? .white : .white.opacity(0.55))
                                        .padding(.horizontal, 8)
                                        .padding(.vertical, 3)
                                        .background(
                                            Capsule().fill(
                                                settings.currency == cur
                                                    ? Color.white.opacity(0.22) : Color.white.opacity(0.07))
                                        )
                                }
                                .buttonStyle(.plain)
                            }
                        }
                    }

                    ForEach(items) { item in
                        HStack(spacing: 6) {
                            Text(item.name)
                                .font(.system(size: 10.5))
                                .foregroundStyle(Color.white.opacity(0.75))
                                .lineLimit(1)
                            Spacer()
                            let daily = settings.dailyBudget(for: item.id)
                            Text("\(ModelRingItem.formatMoney(daily, currency: settings.currency))/d")
                                .font(.system(size: 10.5))
                                .monospacedDigit()
                                .foregroundStyle(Color.white.opacity(0.85))
                            Button {
                                actions.updateDraft { d in d.dailyBudgets[item.id] = max(1, daily - 1) }
                            } label: {
                                Image(systemName: "minus")
                                    .font(.system(size: 8.5, weight: .bold))
                                    .frame(width: 18, height: 18)
                                    .background(Circle().fill(Color.white.opacity(0.12)))
                            }
                            .buttonStyle(.plain)
                            Button {
                                actions.updateDraft { d in d.dailyBudgets[item.id] = daily + 1 }
                            } label: {
                                Image(systemName: "plus")
                                    .font(.system(size: 8.5, weight: .bold))
                                    .frame(width: 18, height: 18)
                                    .background(Circle().fill(Color.white.opacity(0.12)))
                            }
                            .buttonStyle(.plain)
                        }
                        .foregroundStyle(.white)
                    }
                }
                .padding(.top, 4)
            }
        }
    }

    private func syncExpansion(unit: Bool, edit: Bool) {
        if unit && edit {
            if !showUnitPrices { showEditRates = false } else { showUnitPrices = false }
        }
        actions.setDisclosureExpanded(unit || edit)
    }
}

struct DisclosureRow<Content: View>: View {
    let title: String
    @Binding var isExpanded: Bool
    let onToggle: (Bool) -> Void
    @ViewBuilder var content: Content

    var body: some View {
        VStack(alignment: .leading, spacing: 2) {
            Button {
                let next = !isExpanded
                withAnimation(Motion.standard) { isExpanded = next }
                onToggle(next)
            } label: {
                HStack(spacing: 7) {
                    Image(systemName: "arrowtriangle.right.fill")
                        .font(.system(size: 7.5))
                        .foregroundStyle(Color.white.opacity(0.8))
                        .rotationEffect(.degrees(isExpanded ? 90 : 0))
                    Text(title)
                        .font(.system(size: 11.5))
                        .foregroundStyle(Color.white.opacity(0.88))
                    Spacer()
                }
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)

            if isExpanded {
                content
                    .transition(.opacity.combined(with: .move(edge: .top)))
            }
        }
    }
}

// MARK: - Top-Notch Attention Alerts & Banners

struct TopAlertStack: View {
    let alerts: [NotchFeed.Attention]
    let actions: NotchActions
    let notchHeight: CGFloat

    var body: some View {
        VStack(spacing: 7) {
            Spacer().frame(height: notchHeight + 4)
            ForEach(alerts) { a in
                if a.canDecide {
                    CompactDecisionRow(
                        alert: a,
                        focus: { actions.focus(a) },
                        dismiss: { actions.dismiss(a) },
                        decide: { allow, done in actions.decide(a, allow, done) }
                    )
                } else {
                    CompactAlertRow(
                        alert: a,
                        focus: { actions.focus(a) },
                        dismiss: { actions.dismiss(a) }
                    )
                }
            }
            Spacer(minLength: 0)
        }
        .padding(.horizontal, TopNotchMetrics.alertFlare + 10)
        .padding(.bottom, 10)
    }
}

struct TopBannerStack: View {
    let alerts: [LimitAlert]
    var actions = NotchActions()
    let notchHeight: CGFloat

    var body: some View {
        VStack(spacing: 7) {
            Spacer().frame(height: notchHeight + 4)
            ForEach(alerts) { item in
                CompactLimitBanner(
                    alert: item,
                    onOpen: item.actionURL != nil ? { actions.openBanner(item) } : nil,
                    onDismiss: item.actionURL != nil ? { actions.dismissBanner(item.id) } : nil
                )
            }
            Spacer(minLength: 0)
        }
        .padding(.horizontal, TopNotchMetrics.alertFlare + 10)
        .padding(.bottom, 10)
    }
}

private struct CompactAlertRow: View {
    let alert: NotchFeed.Attention
    let focus: () -> Void
    let dismiss: () -> Void
    @State private var hover = false

    var body: some View {
        let accent = ModelProvider(raw: alert.source).ringColor
        HStack(spacing: 10) {
            ProviderMark(provider: ModelProvider(raw: alert.source), color: accent)
                .frame(width: 17, height: 17)
            Button(action: focus) {
                VStack(alignment: .leading, spacing: 2) {
                    Text(alert.text)
                        .font(.system(size: 12, weight: .semibold))
                        .foregroundStyle(.white)
                        .lineLimit(1)
                    HStack(spacing: 4) {
                        Text(Agents.name(for: alert.source))
                        if !alert.project.isEmpty {
                            Text("·")
                            Text(alert.project)
                        }
                        Text("·")
                        SinceText(ms: alert.since)
                    }
                    .font(.system(size: 10, design: .monospaced))
                    .foregroundStyle(Color.white.opacity(0.5))
                    .lineLimit(1)
                }
                .frame(maxWidth: .infinity, alignment: .leading)
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)

            Text(alert.kind == "question" ? "Question" : "Permission")
                .font(.system(size: 9.5, weight: .semibold))
                .foregroundStyle(accent)
                .padding(.horizontal, 8)
                .frame(height: 20)
                .background(Capsule().fill(accent.opacity(0.15)))

            Button(action: dismiss) {
                Image(systemName: "xmark")
                    .font(.system(size: 8.5, weight: .bold))
                    .foregroundStyle(Color.white.opacity(0.75))
                    .frame(width: 20, height: 20)
                    .background(Circle().fill(Color.white.opacity(0.12)))
            }
            .buttonStyle(.plain)
        }
        .padding(.horizontal, 12)
        .padding(.vertical, 9)
        .background(
            RoundedRectangle(cornerRadius: 14, style: .continuous)
                .fill(Color.white.opacity(hover ? 0.11 : 0.07))
        )
        .onHover { h in withAnimation(Motion.micro) { hover = h } }
    }
}

private struct CompactDecisionRow: View {
    let alert: NotchFeed.Attention
    let focus: () -> Void
    let dismiss: () -> Void
    let decide: (_ allow: Bool, _ done: @escaping @MainActor (Bool) -> Void) -> Void
    @State private var busy = false
    @State private var missed = false

    var body: some View {
        let accent = ModelProvider(raw: alert.source).ringColor
        VStack(alignment: .leading, spacing: 7) {
            HStack(spacing: 8) {
                ProviderMark(provider: ModelProvider(raw: alert.source), color: accent)
                    .frame(width: 15, height: 15)
                Button(action: focus) {
                    Text("\(Agents.name(for: alert.source)) wants to use \(alert.tool ?? "a tool")")
                        .font(.system(size: 12, weight: .semibold))
                        .foregroundStyle(.white)
                        .lineLimit(1)
                }
                .buttonStyle(.plain)
                Spacer()
                if let by = alert.decideBy, !missed {
                    LeftText(ms: by)
                        .font(.system(size: 10, design: .monospaced))
                        .foregroundStyle(Color.white.opacity(0.45))
                }
                Button(action: dismiss) {
                    Image(systemName: "xmark")
                        .font(.system(size: 8.5, weight: .bold))
                        .foregroundStyle(Color.white.opacity(0.75))
                        .frame(width: 18, height: 18)
                        .background(Circle().fill(Color.white.opacity(0.12)))
                }
                .buttonStyle(.plain)
            }
            if let detail = alert.detail, !detail.isEmpty {
                Text(detail)
                    .font(.system(size: 10.5, design: .monospaced))
                    .foregroundStyle(Color.white.opacity(0.9))
                    .fixedSize(horizontal: false, vertical: true)
                    .textSelection(.enabled)
                    .padding(.horizontal, 8)
                    .padding(.vertical, 5)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .background(
                        RoundedRectangle(cornerRadius: 9, style: .continuous)
                            .fill(Color.white.opacity(0.08))
                    )
            }
            if missed {
                Text("No longer waiting. Answer in the agent.")
                    .font(.system(size: 10.5))
                    .foregroundStyle(Color.yellow)
            } else {
                HStack(spacing: 8) {
                    Button {
                        answer(true)
                    } label: {
                        Text("Allow once")
                            .font(.system(size: 11.5, weight: .semibold))
                            .foregroundStyle(.black)
                            .frame(maxWidth: .infinity, minHeight: 26)
                            .background(Capsule().fill(Color.white))
                    }
                    .buttonStyle(.plain)
                    .disabled(busy)

                    Button {
                        answer(false)
                    } label: {
                        Text("Deny")
                            .font(.system(size: 11.5, weight: .semibold))
                            .foregroundStyle(.white.opacity(0.88))
                            .frame(maxWidth: .infinity, minHeight: 26)
                            .background(Capsule().fill(Color.white.opacity(0.14)))
                    }
                    .buttonStyle(.plain)
                    .disabled(busy)
                }
            }
        }
        .padding(11)
        .background(
            RoundedRectangle(cornerRadius: 14, style: .continuous)
                .fill(Color.white.opacity(0.07))
        )
    }

    private func answer(_ allow: Bool) {
        busy = true
        decide(allow) { ok in
            busy = false
            if !ok { missed = true }
        }
    }
}

private struct CompactLimitBanner: View {
    let alert: LimitAlert
    var onOpen: (() -> Void)?
    var onDismiss: (() -> Void)?
    @State private var remaining: CGFloat = 1
    @Environment(\.notchTheme) private var t

    var body: some View {
        let accent: Color = {
            switch alert.kind {
            case .finished, .limitReset: return ModelProvider.gemini.ringColor
            case .duet: return ModelProvider.claude.ringColor
            case .limit: return t.limitColor(alert.threshold)
            }
        }()
        HStack(spacing: 10) {
            Button {
                onOpen?()
            } label: {
                HStack(spacing: 10) {
                    ProviderMark(provider: ModelProvider(raw: alert.source), color: accent)
                        .frame(width: 18, height: 18)
                    VStack(alignment: .leading, spacing: 2) {
                        Text(alert.title)
                            .font(.system(size: 12, weight: .semibold))
                            .foregroundStyle(.white)
                            .lineLimit(1)
                        Text(alert.subtitle)
                            .font(.system(size: 10, design: .monospaced))
                            .foregroundStyle(Color.white.opacity(0.5))
                            .lineLimit(1)
                    }
                    Spacer(minLength: 4)
                    Text(alert.kind == .limit ? "\(alert.pct)%" : alert.badge)
                        .font(.system(size: 11, weight: .semibold, design: .monospaced))
                        .foregroundStyle(accent)
                        .padding(.horizontal, 9)
                        .frame(height: 22)
                        .background(Capsule().fill(accent.opacity(0.16)))
                }
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .disabled(onOpen == nil)

            if let onDismiss {
                Button(action: onDismiss) {
                    Image(systemName: "xmark")
                        .font(.system(size: 8.5, weight: .bold))
                        .foregroundStyle(Color.white.opacity(0.75))
                        .frame(width: 18, height: 18)
                        .background(Circle().fill(Color.white.opacity(0.12)))
                }
                .buttonStyle(.plain)
            }
        }
        .padding(.horizontal, 12)
        .padding(.vertical, 10)
        .background(alignment: .bottomLeading) {
            GeometryReader { g in
                accent.opacity(0.75)
                    .frame(width: max(0, g.size.width * remaining), height: 2)
                    .frame(maxHeight: .infinity, alignment: .bottom)
            }
        }
        .background(Color.white.opacity(0.07))
        .clipShape(RoundedRectangle(cornerRadius: 14, style: .continuous))
        .onAppear {
            guard !alert.isPreview else { return }
            withAnimation(.linear(duration: alert.lifetime)) { remaining = 0 }
        }
    }
}

// MARK: - Crisp Vector Coding Tool Logos

struct ProviderMark: View {
    let provider: ModelProvider
    var color: Color = .white

    var body: some View {
        switch provider {
        case .openai:
            OpenAIMark(color: color)
        case .claude:
            ClaudeStarburstMark(color: color)
        case .gemini:
            AntigravityArchMark(color: color)
        case .copilot:
            CopilotVisorMark(color: color)
        case .opencode:
            OpenCodeSquareMark(color: color)
        case .jcode:
            JcodeBoltMark(color: color)
        case .other:
            Image(systemName: "sparkles")
                .resizable()
                .aspectRatio(contentMode: .fit)
                .foregroundStyle(color)
                .padding(2)
        }
    }
}

private struct OpenAIMark: View {
    let color: Color

    var body: some View {
        Canvas { ctx, size in
            let cx = size.width / 2
            let cy = size.height / 2
            let r = min(size.width, size.height) * 0.44
            let lw = max(1.1, min(size.width, size.height) * 0.085)
            let petalR = r * 0.48
            let offset = r * 0.40
            for i in 0..<6 {
                let angle = Double(i) * (.pi / 3.0) - .pi / 2.0
                var sub = ctx
                sub.translateBy(x: cx, y: cy)
                sub.rotate(by: .radians(angle))
                var path = Path()
                let arcCenter = CGPoint(x: 0, y: -offset)
                path.addArc(
                    center: arcCenter, radius: petalR,
                    startAngle: .degrees(-150), endAngle: .degrees(35), clockwise: false)
                path.addLine(to: CGPoint(x: -petalR * 0.15, y: offset * 0.48))
                sub.stroke(path, with: .color(color), style: StrokeStyle(lineWidth: lw, lineCap: .round, lineJoin: .round))
            }
        }
        .accessibilityHidden(true)
    }
}

/// Anthropic Claude 12-spoke organic starburst mark.
private struct ClaudeStarburstMark: View {
    let color: Color

    var body: some View {
        Canvas { ctx, size in
            let cx = size.width / 2
            let cy = size.height / 2
            let rOuter = min(size.width, size.height) * 0.47
            let rInner = rOuter * 0.14
            let rays = 12
            let lw = max(1.2, min(size.width, size.height) * 0.095)
            for i in 0..<rays {
                let angle = (Double(i) / Double(rays)) * 2.0 * .pi - .pi / 2.0
                let len = (i % 2 == 0) ? rOuter : rOuter * 0.80
                var ray = Path()
                ray.move(to: CGPoint(x: cx + CGFloat(cos(angle)) * rInner, y: cy + CGFloat(sin(angle)) * rInner))
                ray.addLine(to: CGPoint(x: cx + CGFloat(cos(angle)) * len, y: cy + CGFloat(sin(angle)) * len))
                ctx.stroke(ray, with: .color(color), style: StrokeStyle(lineWidth: lw, lineCap: .round))
            }
            let core = CGRect(x: cx - rInner * 1.2, y: cy - rInner * 1.2, width: rInner * 2.4, height: rInner * 2.4)
            ctx.fill(Path(ellipseIn: core), with: .color(color))
        }
        .accessibilityHidden(true)
    }
}

/// Google Antigravity's sculpted floating A-arch mark.
private struct AntigravityArchMark: View {
    let color: Color

    var body: some View {
        Canvas { ctx, size in
            let w = size.width
            let h = size.height

            // Sculpted rounded A-arch ribbon sweeping up to a smooth apex and flaring outward
            var arch = Path()
            arch.move(to: CGPoint(x: w * 0.14, y: h * 0.86))
            arch.addCurve(
                to: CGPoint(x: w * 0.50, y: h * 0.12),
                control1: CGPoint(x: w * 0.24, y: h * 0.58),
                control2: CGPoint(x: w * 0.37, y: h * 0.12)
            )
            arch.addCurve(
                to: CGPoint(x: w * 0.86, y: h * 0.86),
                control1: CGPoint(x: w * 0.63, y: h * 0.12),
                control2: CGPoint(x: w * 0.76, y: h * 0.58)
            )
            arch.addCurve(
                to: CGPoint(x: w * 0.71, y: h * 0.86),
                control1: CGPoint(x: w * 0.83, y: h * 0.90),
                control2: CGPoint(x: w * 0.74, y: h * 0.90)
            )
            arch.addCurve(
                to: CGPoint(x: w * 0.50, y: h * 0.44),
                control1: CGPoint(x: w * 0.64, y: h * 0.66),
                control2: CGPoint(x: w * 0.58, y: h * 0.44)
            )
            arch.addCurve(
                to: CGPoint(x: w * 0.29, y: h * 0.86),
                control1: CGPoint(x: w * 0.42, y: h * 0.44),
                control2: CGPoint(x: w * 0.36, y: h * 0.66)
            )
            arch.addCurve(
                to: CGPoint(x: w * 0.14, y: h * 0.86),
                control1: CGPoint(x: w * 0.26, y: h * 0.90),
                control2: CGPoint(x: w * 0.17, y: h * 0.90)
            )
            arch.closeSubpath()

            ctx.fill(arch, with: .color(color))
        }
        .accessibilityHidden(true)
    }
}

/// GitHub Copilot aviator visor silhouette with twin vertical eyes.
private struct CopilotVisorMark: View {
    let color: Color

    var body: some View {
        Canvas { ctx, size in
            let w = size.width
            let h = size.height
            let lw = max(1.2, min(w, h) * 0.095)

            // Upper brow arc (aviator helmet brim)
            var brow = Path()
            brow.move(to: CGPoint(x: w * 0.14, y: h * 0.48))
            brow.addCurve(
                to: CGPoint(x: w * 0.50, y: h * 0.20),
                control1: CGPoint(x: w * 0.18, y: h * 0.26),
                control2: CGPoint(x: w * 0.34, y: h * 0.20)
            )
            brow.addCurve(
                to: CGPoint(x: w * 0.86, y: h * 0.48),
                control1: CGPoint(x: w * 0.66, y: h * 0.20),
                control2: CGPoint(x: w * 0.82, y: h * 0.26)
            )
            ctx.stroke(brow, with: .color(color), style: StrokeStyle(lineWidth: lw, lineCap: .round))

            // Rounded visor frame
            let visorRect = CGRect(x: w * 0.12, y: h * 0.38, width: w * 0.76, height: h * 0.44)
            let visor = Path(roundedRect: visorRect, cornerRadius: h * 0.19)
            ctx.stroke(visor, with: .color(color), style: StrokeStyle(lineWidth: lw, lineCap: .round, lineJoin: .round))

            // Twin vertical pill eyes
            let eyeW = w * 0.105
            let eyeH = h * 0.20
            let eyeY = h * 0.50
            let leftEye = Path(roundedRect: CGRect(x: w * 0.35 - eyeW / 2, y: eyeY, width: eyeW, height: eyeH), cornerRadius: eyeW / 2)
            let rightEye = Path(roundedRect: CGRect(x: w * 0.65 - eyeW / 2, y: eyeY, width: eyeW, height: eyeH), cornerRadius: eyeW / 2)
            ctx.fill(leftEye, with: .color(color))
            ctx.fill(rightEye, with: .color(color))
        }
        .accessibilityHidden(true)
    }
}

/// OpenCode's nested geometric square monogram.
private struct OpenCodeSquareMark: View {
    let color: Color

    var body: some View {
        Canvas { ctx, size in
            let w = size.width
            let h = size.height
            let lw = max(1.4, min(w, h) * 0.13)
            let outer = CGRect(x: w * 0.16, y: h * 0.16, width: w * 0.68, height: h * 0.68)
            ctx.stroke(
                Path(roundedRect: outer, cornerRadius: w * 0.12),
                with: .color(color),
                style: StrokeStyle(lineWidth: lw, lineJoin: .round)
            )
            let inner = CGRect(x: w * 0.36, y: h * 0.40, width: w * 0.28, height: h * 0.28)
            ctx.fill(Path(roundedRect: inner, cornerRadius: w * 0.05), with: .color(color.opacity(0.65)))
        }
        .accessibilityHidden(true)
    }
}

/// jcode's crisp lightning bolt mark.
private struct JcodeBoltMark: View {
    let color: Color

    var body: some View {
        Canvas { ctx, size in
            let w = size.width
            let h = size.height
            var bolt = Path()
            bolt.move(to: CGPoint(x: w * 0.58, y: h * 0.10))
            bolt.addLine(to: CGPoint(x: w * 0.22, y: h * 0.54))
            bolt.addLine(to: CGPoint(x: w * 0.49, y: h * 0.54))
            bolt.addLine(to: CGPoint(x: w * 0.40, y: h * 0.90))
            bolt.addLine(to: CGPoint(x: w * 0.78, y: h * 0.44))
            bolt.addLine(to: CGPoint(x: w * 0.51, y: h * 0.44))
            bolt.closeSubpath()
            ctx.fill(bolt, with: .color(color))
        }
        .accessibilityHidden(true)
    }
}

// MARK: - Helpers & Environment Keys

struct NotchStillKey: EnvironmentKey {
    static let defaultValue = false
}

extension EnvironmentValues {
    var notchStill: Bool {
        get { self[NotchStillKey.self] }
        set { self[NotchStillKey.self] = newValue }
    }
}

struct LeftText: View {
    let ms: Int64
    var body: some View {
        TimelineView(.periodic(from: .now, by: 1)) { ctx in
            let s = max(0, Int(ms / 1000) - Int(ctx.date.timeIntervalSince1970))
            Text("\(s)s left").monospacedDigit()
        }
    }
}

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
