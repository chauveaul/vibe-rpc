import AppKit
import Carbon.HIToolbox
import Combine
import SwiftUI
import VibeNotchCore

/// Lightweight Carbon global hotkey (`⌃⌥N`) so VibeNotch can be toggled from
/// any app without requiring macOS Accessibility permissions.
final class GlobalHotKey {
    private var hotKeyRef: EventHotKeyRef?
    private var handlerRef: EventHandlerRef?
    private let onTrigger: @MainActor () -> Void

    init(keyCode: UInt32, modifiers: UInt32, onTrigger: @escaping @MainActor () -> Void) {
        self.onTrigger = onTrigger
        var spec = EventTypeSpec(
            eventClass: OSType(kEventClassKeyboard),
            eventKind: UInt32(kEventHotKeyPressed)
        )
        let selfPtr = Unmanaged.passUnretained(self).toOpaque()
        InstallEventHandler(
            GetApplicationEventTarget(),
            { _, _, userData in
                guard let userData else { return noErr }
                let me = Unmanaged<GlobalHotKey>.fromOpaque(userData).takeUnretainedValue()
                Task { @MainActor in me.onTrigger() }
                return noErr
            },
            1,
            &spec,
            selfPtr,
            &handlerRef
        )
        let hotKeyID = EventHotKeyID(signature: OSType(0x564E_5443), id: 1)  // 'VNTC'
        RegisterEventHotKey(keyCode, modifiers, hotKeyID, GetApplicationEventTarget(), 0, &hotKeyRef)
    }

    func stop() {
        if let ref = hotKeyRef {
            UnregisterEventHotKey(ref)
            hotKeyRef = nil
        }
        if let h = handlerRef {
            RemoveEventHandler(h)
            handlerRef = nil
        }
    }

    deinit {
        stop()
    }
}

enum SettingsTab: String, CaseIterable, Equatable {
    case sidebar = "Notch"
    case tokenCosts = "Token costs"
}

/// Shared layout geometry for the top-notch panel (resting ears, expanded agent
/// limit rings + inspector, in-notch 2-tab settings drawer, floating gear circle, and alerts).
enum TopNotchMetrics {
    static let expandedWidth: CGFloat = 604
    static let expandedBodyHeight: CGFloat = 264

    static let settingsWidth: CGFloat = 356
    static let settingsBaseBodyHeight: CGFloat = 442
    static let settingsExpandedExtra: CGFloat = 96

    static let alertWidth: CGFloat = 468
    static let limitWidth: CGFloat = 448

    static let gearSize: CGFloat = 38
    static let gearGap: CGFloat = 12

    static let liveFlare: CGFloat = 9
    static let liveRadius: CGFloat = 13
    static let expandedFlare: CGFloat = 18
    static let expandedRadius: CGFloat = 24
    static let alertFlare: CGFloat = 14
    static let alertRadius: CGFloat = 20

    static let panelSize = CGSize(width: expandedWidth + (gearGap + gearSize) * 2 + 56, height: 590)

    static func headerHeight(_ notchHeight: CGFloat) -> CGFloat {
        max(notchHeight, 26)
    }

    static func expandedSize(notchHeight: CGFloat) -> CGSize {
        CGSize(width: expandedWidth, height: headerHeight(notchHeight) + expandedBodyHeight)
    }

    static func settingsSize(notchHeight: CGFloat, disclosureExpanded: Bool) -> CGSize {
        let extra = disclosureExpanded ? settingsExpandedExtra : 0
        return CGSize(width: settingsWidth, height: headerHeight(notchHeight) + settingsBaseBodyHeight + extra)
    }

    static func alertSize(slots: Int, geometry g: NotchGeometry) -> CGSize {
        let w = min(expandedWidth, max(g.notchWidth + 2 * g.earWidth, alertWidth))
        let h = g.notchHeight + 10 + CGFloat(max(1, slots)) * 52 + 8
        return CGSize(width: w, height: h)
    }

    static func limitAlertSize(count: Int, geometry g: NotchGeometry) -> CGSize {
        let w = min(expandedWidth, max(g.notchWidth + 2 * g.earWidth, limitWidth))
        let h = g.notchHeight + 10 + CGFloat(max(1, count)) * 52 + 8
        return CGSize(width: w, height: h)
    }

    static func silhouetteSize(
        mode: NotchMode,
        settingsOpen: Bool,
        disclosureExpanded: Bool,
        geometry g: NotchGeometry
    ) -> CGSize {
        switch mode {
        case .hidden where g.yieldsToBar, .live where g.yieldsToBar:
            return .zero
        case .hidden:
            if g.hasPhysicalNotch {
                return CGSize(width: g.notchWidth, height: g.notchHeight)
            }
            return CGSize(width: 44, height: 14)
        case .live:
            return CGSize(width: g.notchWidth + 2 * g.earWidth, height: g.notchHeight)
        case .expanded:
            if settingsOpen {
                return settingsSize(notchHeight: g.notchHeight, disclosureExpanded: disclosureExpanded)
            }
            return expandedSize(notchHeight: g.notchHeight)
        case .alert(let n):
            return alertSize(slots: n, geometry: g)
        case .limitAlert(let n):
            return limitAlertSize(count: n, geometry: g)
        }
    }
}

/// A borderless, transparent panel pinned over the hardware notch, above the menu bar.
/// `acceptsMouseMovedEvents = true` ensures hover tracking stays crisp even while
/// another application owns keyboard focus.
final class NotchPanel: NSPanel {
    init() {
        super.init(contentRect: .zero, styleMask: [.borderless, .nonactivatingPanel], backing: .buffered, defer: false)
        isOpaque = false
        backgroundColor = .clear
        hasShadow = false
        level = NSWindow.Level(rawValue: NSWindow.Level.mainMenu.rawValue + 3)
        collectionBehavior = [.canJoinAllSpaces, .stationary, .fullScreenAuxiliary, .ignoresCycle]
        isMovable = false
        isReleasedWhenClosed = false
        ignoresMouseEvents = true
        hidesOnDeactivate = false
        acceptsMouseMovedEvents = true
    }

    override var canBecomeKey: Bool { true }
    override var canBecomeMain: Bool { false }
}

/// Delivers the very first click to SwiftUI, maintains an `.activeAlways`
/// tracking area so SwiftUI hover states fire reliably even when another app
/// is frontmost, and ignores clicks outside the visible silhouette. Passing those
/// to the app underneath is `NotchController.updateMouseCapture()`'s job.
final class FirstClickHostingView<Content: View>: NSHostingView<Content> {
    var activeRects: () -> [CGRect] = { [] }
    var onMouseActivity: (() -> Void)?
    private var hoverTrackingArea: NSTrackingArea?

    override func acceptsFirstMouse(for event: NSEvent?) -> Bool { true }

    override func updateTrackingAreas() {
        super.updateTrackingAreas()
        if let existing = hoverTrackingArea {
            removeTrackingArea(existing)
        }
        let area = NSTrackingArea(
            rect: .zero,
            options: [.mouseEnteredAndExited, .mouseMoved, .activeAlways, .inVisibleRect],
            owner: self,
            userInfo: nil
        )
        addTrackingArea(area)
        hoverTrackingArea = area
    }

    override func mouseMoved(with event: NSEvent) {
        super.mouseMoved(with: event)
        onMouseActivity?()
    }

    override func mouseEntered(with event: NSEvent) {
        super.mouseEntered(with: event)
        onMouseActivity?()
    }

    override func mouseExited(with event: NSEvent) {
        super.mouseExited(with: event)
        onMouseActivity?()
    }

    override func hitTest(_ point: NSPoint) -> NSView? {
        let local = convert(point, from: superview)
        let yTop = isFlipped ? local.y : (bounds.height - local.y)
        let swiftUIPoint = CGPoint(x: local.x, y: yTop)
        guard activeRects().contains(where: { $0.contains(swiftUIPoint) }) else { return nil }
        return super.hitTest(point)
    }
}

/// Owns the top-notch panel and drives hidden / live / expanded (+ responsive
/// AppKit-backed ring hover/pin, Antigravity Gemini/3P pool selection, in-notch
/// settings) / alert / limitAlert states.
@MainActor
final class NotchController: ObservableObject {
    @Published private(set) var mode: NotchMode = .hidden
    @Published private(set) var geometry = NotchGeometry.current()
    @Published private(set) var alerts: [NotchFeed.Attention] = []
    @Published private(set) var limitAlerts: [LimitAlert] = []

    /// Active agent ring inspected in the expanded notch panel.
    /// Updated directly from AppKit pointer coordinates (120Hz, works even when
    /// another app is frontmost) and stays sticky while moving to the inspector.
    @Published var hoveredAgentId: String?
    @Published var pinnedAgentId: String?
    /// Per-agent pool choice (e.g. Antigravity "gemini" vs "3p").
    @Published var selectedPools: [String: String] = [:]
    @Published var settingsOpen = false { didSet { updateMouseCapture() } }
    @Published var settingsTab: SettingsTab = .sidebar
    @Published var settingsDisclosureExpanded = false { didSet { updateMouseCapture() } }

    @Published private(set) var settings: SidebarSettings
    @Published var draftSettings: SidebarSettings

    /// Live panel-local frames of each agent ring tile (SwiftUI top-left coords),
    /// used by `mouseMoved()` for instant, zero-flake hover hit-testing.
    var ringFrames: [String: CGRect] = [:]

    private static let settingsKey = "vibeNotchSidebarSettingsV1"
    private static let tiersKey = "vibeNotchNotifiedLimitTiers"
    private static let resetsKey = "vibeNotchNotifiedLimitResets"

    private var dismissed: Set<String> = []
    private var alertModel = AlertModel(
        notifiedTiers: UserDefaults.standard.dictionary(forKey: NotchController.tiersKey) as? [String: Int] ?? [:],
        notifiedLimitResets: {
            let raw = UserDefaults.standard.dictionary(forKey: NotchController.resetsKey) ?? [:]
            var out: [String: Int64] = [:]
            for (k, v) in raw {
                if let n = v as? NSNumber { out[k] = n.int64Value }
            }
            return out
        }()
    )
    private var limitTimers: [String: DispatchWorkItem] = [:]
    private var presence = UserPresence(screenLocked: NotchController.isScreenCurrentlyLocked())
    private var wakeRefreshWork: DispatchWorkItem?

    let feed: FeedClient
    let maki: MakiClient
    let noren: NorenBridge
    let focusWatcher = FocusWatcher()
    let claudeDuet = ClaudeDuetService()

    private var control: ControlServer?
    private var hotKey: GlobalHotKey?
    private var keyOpened = false
    private var layoutPending = false
    private var urgentMarks: [String: UInt64] = [:]
    private var ecosystemObservers: [AnyCancellable] = []
    private let panel = NotchPanel()
    private var monitors: [Any] = []
    private var collapseWork: DispatchWorkItem?
    private var feedObserver: AnyCancellable?

    private static let previewArg: String? = {
        let a = CommandLine.arguments
        guard let i = a.firstIndex(of: "--preview"), i + 1 < a.count else { return nil }
        return a[i + 1]
    }()

    private let pinned: NotchMode? = {
        switch NotchController.previewArg {
        case "live": return .live
        case "expanded", "settings", "costs", "claude", "agy", "antigravity": return .expanded
        case "alert": return .alert(1)
        case "alert2": return .alert(2)
        case "decide": return .alert(2)
        case "limit", "limit90", "limit95", "limit100", "finished", "reset", "limitReset": return .limitAlert(1)
        default: return nil
        }
    }()

    private let previewLimitThreshold: Int? = {
        switch NotchController.previewArg {
        case "limit90": return 90
        case "limit", "limit95": return 95
        case "limit100": return 100
        default: return nil
        }
    }()

    init(feed: FeedClient, maki: MakiClient, noren: NorenBridge) {
        self.feed = feed
        self.maki = maki
        self.noren = noren
        let loaded = Self.loadSettings()
        self.settings = loaded
        self.draftSettings = loaded
    }

    private static func loadSettings() -> SidebarSettings {
        if let data = UserDefaults.standard.data(forKey: settingsKey),
            let decoded = try? JSONDecoder().decode(SidebarSettings.self, from: data)
        {
            return decoded
        }
        return SidebarSettings()
    }

    private func persistSettings(_ s: SidebarSettings) {
        if let data = try? JSONEncoder().encode(s) {
            UserDefaults.standard.set(data, forKey: Self.settingsKey)
        }
    }

    var activeSettings: SidebarSettings {
        settingsOpen ? draftSettings : settings
    }

    /// Agent usage-limit rings for ONLY the agents used this week / active now,
    /// enriched with Claude Duet / Extra Usage dollar limits when signed in.
    var agentItems: [AgentRingItem] {
        let base = AgentLimitBuilder.items(feed: feed.feed, settings: activeSettings)
        guard activeSettings.dataSource != .demo else { return base }
        return ClaudeDuetSnapshot.merge(into: base, snapshot: claudeDuet.snapshot)
    }

    /// Per-model cost breakdown for the `Token costs` tab inside Settings.
    var modelItems: [ModelRingItem] {
        SidebarModelBuilder.items(feed: feed.feed, settings: activeSettings)
    }

    /// Which agent's limits show in the inspector:
    /// 1. Most recently hovered ring (sticky while moving into the inspector)
    /// 2. Pinned agent ring
    /// 3. Currently active agent
    /// 4. First agent used this week
    var inspectedAgentId: String? {
        let list = agentItems
        if let h = hoveredAgentId, list.contains(where: { $0.id == h }) { return h }
        if let p = pinnedAgentId, list.contains(where: { $0.id == p }) { return p }
        if let active = list.first(where: \.active) { return active.id }
        return list.first?.id
    }

    var hasUnsavedSettings: Bool {
        draftSettings != settings
    }

    func start() {
        configurePreviewIfNeeded()

        let root = NotchRootView(controller: self, feed: feed, noren: noren)
        let hosting = FirstClickHostingView(rootView: root)
        hosting.activeRects = { [weak self] in
            guard let self else { return [] }
            return self.interactiveSwiftUIRects()
        }
        hosting.onMouseActivity = { [weak self] in
            Task { @MainActor in self?.mouseMoved() }
        }
        panel.contentView = hosting
        layoutPanel()
        panel.orderFrontRegardless()

        if let c = NSEvent.addGlobalMonitorForEvents(
            matching: [.leftMouseDown],
            handler: { [weak self] _ in
                Task { @MainActor in self?.clickedElsewhere() }
            })
        {
            monitors.append(c)
        }

        let mask: NSEvent.EventTypeMask = [.mouseMoved, .leftMouseDragged]
        if let g = NSEvent.addGlobalMonitorForEvents(
            matching: mask,
            handler: { [weak self] _ in
                Task { @MainActor in self?.mouseMoved() }
            })
        {
            monitors.append(g)
        }
        if let l = NSEvent.addLocalMonitorForEvents(
            matching: mask,
            handler: { [weak self] e in
                Task { @MainActor in self?.mouseMoved() }
                return e
            })
        {
            monitors.append(l)
        }
        if let k = NSEvent.addLocalMonitorForEvents(
            matching: [.keyDown],
            handler: { [weak self] event in
                guard let self else { return event }
                return self.handleKeyDown(event) ? nil : event
            })
        {
            monitors.append(k)
        }
        if pinned == nil {
            hotKey = GlobalHotKey(
                keyCode: UInt32(kVK_ANSI_N),
                modifiers: UInt32(controlKey | optionKey)
            ) { [weak self] in
                _ = self?.perform(.toggle)
            }
        }

        NotificationCenter.default.addObserver(forName: NSApplication.didChangeScreenParametersNotification, object: nil, queue: .main) { [weak self] _ in
            Task { @MainActor in self?.layoutPanel() }
        }
        NSWorkspace.shared.notificationCenter.addObserver(forName: NSWorkspace.didActivateApplicationNotification, object: nil, queue: .main) { [weak self] _ in
            Task { @MainActor in self?.refreshResting() }
        }
        let ws = NSWorkspace.shared.notificationCenter
        ws.addObserver(forName: NSWorkspace.willSleepNotification, object: nil, queue: .main) { [weak self] _ in
            Task { @MainActor in
                self?.presence.systemAsleep = true
                self?.wakeRefreshWork?.cancel()
            }
        }
        ws.addObserver(forName: NSWorkspace.didWakeNotification, object: nil, queue: .main) { [weak self] _ in
            Task { @MainActor in
                self?.presence.systemAsleep = false
                self?.scheduleWakeRefresh()
            }
        }
        ws.addObserver(forName: NSWorkspace.screensDidSleepNotification, object: nil, queue: .main) { [weak self] _ in
            Task { @MainActor in
                self?.presence.screensAsleep = true
                self?.wakeRefreshWork?.cancel()
            }
        }
        ws.addObserver(forName: NSWorkspace.screensDidWakeNotification, object: nil, queue: .main) { [weak self] _ in
            Task { @MainActor in
                self?.presence.screensAsleep = false
                self?.scheduleWakeRefresh()
            }
        }
        let dnc = DistributedNotificationCenter.default()
        dnc.addObserver(forName: Notification.Name("com.apple.screenIsLocked"), object: nil, queue: .main) { [weak self] _ in
            Task { @MainActor in
                self?.presence.screenLocked = true
                self?.wakeRefreshWork?.cancel()
            }
        }
        dnc.addObserver(forName: Notification.Name("com.apple.screenIsUnlocked"), object: nil, queue: .main) { [weak self] _ in
            Task { @MainActor in
                self?.presence.screenLocked = false
                self?.scheduleWakeRefresh()
            }
        }
        feedObserver = feed.$feed.sink { [weak self] f in
            Task { @MainActor in
                guard let self else { return }
                if let f, !f.enabled, self.pinned == nil {
                    NSApp.terminate(nil)
                    return
                }
                self.noren.mode = f?.theme ?? "auto"
                if self.display != self.laidOutFor { self.layoutPanel() }
                self.refreshResting()
            }
        }
        ecosystemObservers = [
            maki.$focusedId.removeDuplicates().sink { [weak self] _ in
                Task { @MainActor in self?.refreshResting() }
            },
            maki.$windows.sink { [weak self] _ in
                Task { @MainActor in self?.updateUrgency() }
            },
            maki.$overviewOpen.removeDuplicates().sink { [weak self] open in
                Task { @MainActor in
                    guard let self, self.pinned == nil else { return }
                    if open, self.mode == .expanded { self.setMode(self.restingMode) } else { self.refreshResting() }
                }
            },
            noren.$earWidth.removeDuplicates().sink { [weak self] _ in
                Task { @MainActor in self?.layoutPanel() }
            },
            maki.$focusedOutput.removeDuplicates().sink { [weak self] _ in
                Task { @MainActor in
                    guard let self, self.display == .focused else { return }
                    self.layoutPanel()
                }
            },
            noren.$barOnDisplay.removeDuplicates().sink { [weak self] _ in
                Task { @MainActor in self?.layoutPanel() }
            },
            focusWatcher.$isActive.removeDuplicates().sink { [weak self] _ in
                Task { @MainActor in self?.refreshResting() }
            },
            claudeDuet.$status.removeDuplicates().sink { [weak self] _ in
                Task { @MainActor in self?.objectWillChange.send() }
            },
            claudeDuet.$snapshot.removeDuplicates().sink { [weak self] _ in
                Task { @MainActor in
                    self?.objectWillChange.send()
                    self?.refreshResting()
                }
            },
        ]
        claudeDuet.includeInTokens = settings.includeDuetInTokens
        claudeDuet.onNotification = { [weak self] notif in
            self?.receiveDuetNotification(notif)
        }
        claudeDuet.onLedgerUpdated = { [weak self] in
            self?.feed.run(["scan"])
        }
        let control = ControlServer { [weak self] action in
            self?.perform(action) ?? .failure("VibeNotch is shutting down")
        }
        control.start()
        self.control = control
        focusWatcher.start()
        maki.start()
        noren.start()
        feed.start()
        if pinned == nil {
            claudeDuet.start()
        }
        if let pinned {
            setMode(pinned)
        }
    }

    private func configurePreviewIfNeeded() {
        guard let arg = Self.previewArg, pinned != nil else { return }
        if arg == "settings" || arg == "costs" || arg == "claude" || arg == "agy" || arg == "antigravity" || arg == "expanded" {
            var demo = settings
            demo.dataSource = .demo
            settings = demo
            draftSettings = demo
        }
        switch arg {
        case "settings":
            settingsOpen = true
            settingsTab = .sidebar
        case "costs":
            settingsOpen = true
            settingsTab = .tokenCosts
        case "claude":
            hoveredAgentId = "claude"
        case "agy", "antigravity":
            hoveredAgentId = "antigravity"
        default:
            break
        }
        if arg == "finished" {
            showPreview(
                AlertModel.finishedAlert(
                    id: "preview-finished", source: "claude", project: "vibe-rpc",
                    turnMs: 134_000, isPreview: true))
        }
        if arg == "reset" || arg == "limitReset" {
            showPreview(
                AlertModel.limitResetAlert(
                    id: "preview-reset", source: "claude", pool: nil,
                    window: "5h", resetAtMs: 0, isPreview: true))
        }
        if arg == "decide" {
            let now = Int64(Date().timeIntervalSince1970 * 1000)
            alerts = [
                NotchFeed.Attention(
                    id: "preview-d1", source: "claude", project: "vibe-rpc", kind: "permission",
                    text: "Claude needs your permission: Push to origin", since: now - 4_000,
                    decidable: true, requestId: "previewpreviewpreviewprevi", tool: "Bash",
                    detail: "git push origin sweep/backlog", decideBy: now + 26_000)
            ]
        }
        if arg == "alert" || arg == "alert2" {
            let now = Int64(Date().timeIntervalSince1970 * 1000)
            alerts = [
                NotchFeed.Attention(
                    id: "preview-a1", source: "claude", project: "vibe-rpc", kind: "permission",
                    text: "Run go test ./internal/server/", since: now - 12_000),
                NotchFeed.Attention(
                    id: "preview-a2", source: "codex", project: "makiwm", kind: "question",
                    text: "Keep the old seam behaviour?", since: now - 95_000),
            ].prefix(arg == "alert" ? 1 : 2).map { $0 }
        }
        if let t = previewLimitThreshold {
            showPreview(
                LimitAlert(
                    id: "preview-\(t)",
                    source: "antigravity",
                    title: t >= 100 ? "Antigravity 5h limit reached" : "Antigravity 5h limit at \(t)%",
                    subtitle: "Gemini pool · resets in 2h 14m",
                    threshold: t,
                    pct: t,
                    isPreview: true
                ))
        }
    }

    var state: NotchState {
        NotchState(
            mode: mode,
            geometry: geometry,
            agents: agentItems,
            models: modelItems,
            inspectedAgentId: inspectedAgentId,
            pinnedAgentId: pinnedAgentId,
            selectedPools: selectedPools,
            settingsOpen: settingsOpen,
            settingsTab: settingsTab,
            settingsDisclosureExpanded: settingsDisclosureExpanded,
            settings: activeSettings,
            hasUnsavedSettings: hasUnsavedSettings,
            feed: feed.feed,
            problem: feed.problem,
            alerts: alerts,
            limitAlerts: limitAlerts,
            duetConnected: claudeDuet.status.isConnected,
            duetStatusLabel: claudeDuet.status.label,
            duetLastUpdated: claudeDuet.lastUpdated
        )
    }

    var actions: NotchActions {
        NotchActions(
            hoverAgent: { [weak self] id in
                guard let self, self.hoveredAgentId != id else { return }
                withAnimation(Motion.micro) { self.hoveredAgentId = id }
            },
            togglePin: { [weak self] id in
                guard let self else { return }
                withAnimation(Motion.micro) {
                    if self.pinnedAgentId == id {
                        self.pinnedAgentId = nil
                    } else {
                        self.pinnedAgentId = id
                        self.hoveredAgentId = id
                    }
                }
            },
            selectPool: { [weak self] agentId, pool in
                guard let self else { return }
                withAnimation(Motion.micro) {
                    self.selectedPools[agentId] = pool
                }
            },
            updateRingFrames: { [weak self] frames in
                self?.ringFrames = frames
            },
            toggleSettings: { [weak self] in self?.toggleSettings() },
            closeSettings: { [weak self] in self?.closeSettings() },
            selectTab: { [weak self] tab in
                withAnimation(Motion.micro) { self?.settingsTab = tab }
            },
            updateDraft: { [weak self] mutate in
                guard let self else { return }
                withAnimation(Motion.micro) { mutate(&self.draftSettings) }
            },
            saveSettings: { [weak self] in self?.saveSettings() },
            setDisclosureExpanded: { [weak self] expanded in
                withAnimation(Motion.standard) { self?.settingsDisclosureExpanded = expanded }
            },
            connectDuet: { [weak self] in
                self?.closeSettings()
                if self?.mode == .expanded {
                    self?.pinnedAgentId = nil
                    self?.setMode(self?.restingMode ?? .hidden)
                }
                self?.claudeDuet.openSignInWindow()
            },
            refreshDuet: { [weak self] in self?.claudeDuet.refreshNow() },
            signOutDuet: { [weak self] in self?.claudeDuet.signOut() },
            openDuet: { [weak self] in self?.claudeDuet.openInBrowser() },
            openBanner: { [weak self] banner in self?.openBanner(banner) },
            dismissBanner: { [weak self] id in self?.dismissLimitAlert(id: id) },
            open: { [weak self] in self?.open($0) },
            pauseToggle: { [weak self] in self?.pauseToggle() },
            focusActiveSession: { [weak self] in self?.focusActiveSession() },
            focusSession: { [weak self] in self?.focusSession($0) },
            focus: { [weak self] in self?.focus($0) },
            dismiss: { [weak self] in self?.dismiss($0) },
            decide: { [weak self] a, allow, done in
                guard let self else { return done(false) }
                self.decide(a, allow: allow, done: done)
            }
        )
    }

    func toggleSettings() {
        if settingsOpen {
            closeSettings()
        } else {
            draftSettings = settings
            settingsDisclosureExpanded = false
            withAnimation(Motion.standard) {
                settingsOpen = true
            }
        }
    }

    func closeSettings() {
        draftSettings = settings
        settingsDisclosureExpanded = false
        withAnimation(Motion.standard) {
            settingsOpen = false
        }
    }

    func saveSettings() {
        settings = draftSettings
        persistSettings(settings)
        claudeDuet.includeInTokens = settings.includeDuetInTokens
        settingsDisclosureExpanded = false
        withAnimation(Motion.standard) {
            settingsOpen = false
        }
        refreshResting()
    }

    func cleanup() {
        claudeDuet.stop()
        hotKey?.stop()
        hotKey = nil
        control?.stop()
        let path = maki.socketPath
        for id in Set(urgentMarks.values) {
            _ = MakiClient.sendAction(path: path, name: "UnsetWindowUrgent", id: id)
        }
        urgentMarks.removeAll()
    }

    private var display: NotchDisplay { NotchDisplay(setting: feed.feed?.display) }
    private var laidOutFor: NotchDisplay = .builtin

    private func layoutPanel() {
        var g = NotchGeometry.current(display: display, focusedOutput: maki.focusedOutput)
        if mode == .expanded, g.displayName != geometry.displayName {
            layoutPending = true
            return
        }
        layoutPending = false
        laidOutFor = display
        noren.displayName = g.displayName
        g.earWidth = min(noren.earWidth ?? NotchMode.defaultEarWidth, NotchMode.defaultEarWidth)
        g.yieldsToBar = !g.hasPhysicalNotch && noren.barOnDisplay
        geometry = g
        let size = TopNotchMetrics.panelSize
        let frame = CGRect(
            x: geometry.notch.midX - size.width / 2,
            y: geometry.screenFrame.maxY - size.height,
            width: size.width,
            height: size.height
        )
        panel.setFrame(frame, display: true)
        updateMouseCapture()
    }

    private var restingMode: NotchMode {
        if !alerts.isEmpty { return .alert(NotchMode.alertSlots(alerts)) }
        if maki.overviewOpen { return .hidden }
        if !limitAlerts.isEmpty { return .limitAlert(limitAlerts.count) }
        guard let f = feed.feed, !f.paused else { return .hidden }
        if f.active { return .live }
        if settings.idleMode == .minimal, !agentItems.isEmpty { return .live }
        return .hidden
    }

    private func refreshResting() {
        updateAlerts()
        updateBanners()
        if let pinned {
            setMode(pinned)
            return
        }
        if mode != .expanded { setMode(restingMode) }
    }

    private func scheduleWakeRefresh() {
        wakeRefreshWork?.cancel()
        let work = DispatchWorkItem { [weak self] in
            Task { @MainActor in
                guard let self else { return }
                self.wakeRefreshWork = nil
                self.presence.screenLocked = Self.isScreenCurrentlyLocked()
                self.claudeDuet.handleWake()
                self.refreshResting()
            }
        }
        wakeRefreshWork = work
        DispatchQueue.main.asyncAfter(deadline: .now() + 1.5, execute: work)
    }

    private var isQuiet: Bool {
        FocusStatus.isQuiet(focusActive: focusWatcher.isActive, setting: feed.feed?.quietDuringFocus)
    }

    private static func isScreenCurrentlyLocked() -> Bool {
        guard let dict = CGSessionCopyCurrentDictionary() as? [String: Any] else { return false }
        return (dict["CGSSessionScreenIsLocked"] as? Bool) ?? false
    }

    private func updateBanners() {
        guard pinned == nil else { return }
        let front = NSWorkspace.shared.frontmostApplication
        let mergedFeed = ClaudeDuetSnapshot.mergeLimits(into: feed.feed, snapshot: claudeDuet.snapshot)
        let changes = alertModel.update(
            feed: mergedFeed, now: Date(), mode: mode, isUserAway: presence.isAway,
            isQuiet: isQuiet,
            minLimitThreshold: settings.limitAlertThreshold.minThreshold
        ) { f in
            self.isFrontApp(pid: f.hostAppPid, app: f.hostApp, front: front)
        }
        apply(changes)
    }

    private func receiveDuetNotification(_ notif: ClaudeDuetNotification) {
        guard pinned == nil else { return }
        let changes = alertModel.pushExternal(notif.toBanner(), isQuiet: isQuiet)
        apply(changes)
        if mode != .expanded {
            setMode(restingMode)
        }
    }

    func openBanner(_ banner: LimitAlert) {
        if let url = banner.actionURL {
            claudeDuet.openInBrowser(urlString: url)
        }
        dismissLimitAlert(id: banner.id)
    }

    private func apply(_ changes: AlertModel.Changes) {
        if changes.tiersChanged {
            UserDefaults.standard.set(alertModel.notifiedTiers, forKey: Self.tiersKey)
        }
        if changes.resetsChanged {
            UserDefaults.standard.set(alertModel.notifiedLimitResets, forKey: Self.resetsKey)
        }
        guard changes.bannersChanged else { return }
        for id in changes.removed {
            limitTimers.removeValue(forKey: id)?.cancel()
        }
        withAnimation(Motion.standard) { limitAlerts = alertModel.banners }
        for item in changes.added {
            scheduleLimitDismiss(id: item.id, after: item.lifetime)
        }
    }

    private func showPreview(_ alert: LimitAlert) {
        alertModel.showPreview([alert])
        limitAlerts = alertModel.banners
    }

    private func scheduleLimitDismiss(id: String, after seconds: Double = 10) {
        limitTimers[id]?.cancel()
        let work = DispatchWorkItem { [weak self] in
            Task { @MainActor in self?.dismissLimitAlert(id: id) }
        }
        limitTimers[id] = work
        DispatchQueue.main.asyncAfter(deadline: .now() + seconds, execute: work)
    }

    func dismissLimitAlert(id: String) {
        limitTimers.removeValue(forKey: id)?.cancel()
        guard alertModel.dismiss(id: id) else { return }
        withAnimation(Motion.standard) {
            limitAlerts = alertModel.banners
        }
        if pinned == nil {
            apply(
                alertModel.checkLimitResets(
                    feed: feed.feed, now: Date(), mode: mode, isUserAway: presence.isAway,
                    isQuiet: isQuiet))
        }
        if mode != .expanded && pinned == nil {
            setMode(restingMode)
        }
    }

    func dismissAllLimitAlerts() {
        for (_, work) in limitTimers { work.cancel() }
        limitTimers.removeAll()
        guard !alertModel.dismissAll().isEmpty else { return }
        withAnimation(Motion.standard) {
            limitAlerts = alertModel.banners
        }
        if mode != .expanded && pinned == nil {
            setMode(restingMode)
        }
    }

    private func updateAlerts() {
        if pinned != nil, alerts.contains(where: { $0.id.hasPrefix("preview-") }) { return }
        let incoming = feed.feed?.attention ?? []
        let front = NSWorkspace.shared.frontmostApplication
        dismissed.formIntersection(incoming.map(\.id))
        let visible = incoming.filter { !dismissed.contains($0.id) && ($0.canDecide || !isFront($0, front)) }
        if visible != alerts {
            withAnimation(Motion.standard) { alerts = visible }
        }
        updateUrgency()
    }

    private func isFront(_ a: NotchFeed.Attention, _ front: NSRunningApplication?) -> Bool {
        if let w = maki.window(pid: a.hostAppPid, project: a.project) {
            return maki.focusedId == w.id
        }
        return isFrontApp(pid: a.hostAppPid, app: a.hostApp, front: front)
    }

    private func updateUrgency() {
        guard pinned == nil else { return }
        let waiting = (feed.feed?.attention ?? []).filter { !dismissed.contains($0.id) }
        let live = Set(waiting.map(\.id))
        for (id, window) in urgentMarks where !live.contains(id) {
            urgentMarks.removeValue(forKey: id)
            if !urgentMarks.values.contains(window) {
                maki.action("UnsetWindowUrgent", id: window)
            }
        }
        for a in waiting where urgentMarks[a.id] == nil {
            guard let w = maki.window(pid: a.hostAppPid, project: a.project) else { continue }
            urgentMarks[a.id] = w.id
            if maki.focusedId != w.id && !w.isUrgent {
                maki.action("SetWindowUrgent", id: w.id)
            }
        }
    }

    private func isFrontApp(pid: Int32?, app: String?, front: NSRunningApplication?) -> Bool {
        guard let front else { return false }
        if let pid, pid > 0, front.processIdentifier == pid { return true }
        if let app, let url = front.bundleURL, url.path == app { return true }
        return false
    }

    func focus(_ a: NotchFeed.Attention) {
        if let w = maki.window(pid: a.hostAppPid, project: a.project) {
            let pid = a.hostAppPid
            maki.action("FocusWindow", id: w.id) { ok in
                guard !ok, let pid else { return }
                Task { @MainActor in NSRunningApplication(processIdentifier: pid)?.activate() }
            }
            return
        }
        if let pid = a.hostAppPid, pid > 0, let app = NSRunningApplication(processIdentifier: pid) {
            app.activate()
        } else if let host = a.hostApp {
            NSWorkspace.shared.openApplication(at: URL(fileURLWithPath: host), configuration: .init())
        } else {
            dismiss(a)
        }
    }

    /// Jumps straight to the active coding session's terminal/IDE window.
    func focusActiveSession() {
        guard let f = feed.feed else { return }
        if let matching = f.running.first(where: { $0.onDiscord })
            ?? f.running.first(where: { $0.source == f.source && $0.project == f.project })
        {
            focusWindow(
                pid: matching.hostAppPid ?? f.hostAppPid,
                hostApp: matching.hostApp ?? f.hostApp,
                project: matching.project.isEmpty ? f.project : matching.project,
                source: matching.source
            )
            return
        }
        focusWindow(pid: f.hostAppPid, hostApp: f.hostApp, project: f.project, source: f.source)
    }

    /// Jumps straight to a specific running session's terminal/IDE window.
    func focusSession(_ s: NotchFeed.Session) {
        focusWindow(pid: s.hostAppPid, hostApp: s.hostApp, project: s.project, source: s.source)
    }

    private func focusWindow(pid: Int32?, hostApp: String?, project: String, source: String) {
        if mode == .expanded {
            pinnedAgentId = nil
            setMode(restingMode)
        }
        if let w = maki.window(pid: pid, project: project) {
            maki.action("FocusWindow", id: w.id) { ok in
                guard !ok, let pid, pid > 0 else { return }
                Task { @MainActor in NSRunningApplication(processIdentifier: pid)?.activate() }
            }
            return
        }
        if let pid, pid > 0, let app = NSRunningApplication(processIdentifier: pid) {
            app.activate()
            return
        }
        if let hostApp, !hostApp.isEmpty {
            NSWorkspace.shared.openApplication(at: URL(fileURLWithPath: hostApp), configuration: .init())
            return
        }
        // Fallback: match a running app by project or known IDE/terminal name
        let preferredNames: [String] = {
            switch source {
            case "antigravity": return ["Antigravity", "Cursor", "Code", "Windsurf", "Ghostty", "iTerm2", "Terminal"]
            default: return ["Ghostty", "iTerm2", "WezTerm", "Warp", "Kitty", "Alacritty", "Terminal", "Cursor", "Code", "Zed"]
            }
        }()
        let runningApps = NSWorkspace.shared.runningApplications
        for name in preferredNames {
            if let app = runningApps.first(where: { $0.localizedName == name || $0.bundleURL?.deletingPathExtension().lastPathComponent == name }) {
                app.activate()
                return
            }
        }
    }

    // MARK: Keyboard Navigation (Expanded Notch)

    private func handleKeyDown(_ event: NSEvent) -> Bool {
        guard mode == .expanded else { return false }
        let isEditingText = panel.firstResponder is NSTextView

        // Esc always works: exits text editing / closes settings / closes notch
        if event.keyCode == 53 {
            if isEditingText {
                panel.makeFirstResponder(nil)
                return true
            }
            if settingsOpen {
                closeSettings()
                return true
            }
            pinnedAgentId = nil
            setMode(restingMode)
            return true
        }

        // Let normal typing pass through when editing budgets in Token costs
        if isEditingText { return false }

        // ⌘, or plain , toggles the in-notch settings drawer
        if event.keyCode == 43,
            event.modifierFlags.contains(.command) || (!settingsOpen && event.modifierFlags.intersection([.command, .option, .control]).isEmpty)
        {
            toggleSettings()
            return true
        }

        guard !settingsOpen else { return false }

        switch event.keyCode {
        case 123:  // Left arrow: previous agent ring
            stepInspectedAgent(delta: -1)
            return true
        case 124:  // Right arrow: next agent ring
            stepInspectedAgent(delta: 1)
            return true
        case 49, 36:  // Space / Return: toggle pin on inspected agent
            if let id = inspectedAgentId {
                withAnimation(Motion.micro) {
                    if pinnedAgentId == id {
                        pinnedAgentId = nil
                    } else {
                        pinnedAgentId = id
                        hoveredAgentId = id
                    }
                }
            }
            return true
        case 48:  // Tab: switch Gemini / 3P pool when inspecting Antigravity
            if let id = inspectedAgentId, let agent = agentItems.first(where: { $0.id == id }), agent.hasThirdPartyPool {
                let current = selectedPools[id] ?? agent.activePool ?? "gemini"
                let next = (current == "gemini") ? "3p" : "gemini"
                withAnimation(Motion.micro) { selectedPools[id] = next }
                return true
            }
            return false
        default:
            return false
        }
    }

    private func stepInspectedAgent(delta: Int) {
        let list = agentItems
        guard !list.isEmpty else { return }
        let currentIdx = inspectedAgentId.flatMap { id in list.firstIndex { $0.id == id } } ?? 0
        let nextIdx = (currentIdx + delta + list.count) % list.count
        let nextId = list[nextIdx].id
        withAnimation(Motion.micro) {
            hoveredAgentId = nextId
            if pinnedAgentId != nil {
                pinnedAgentId = nextId
            }
        }
    }

    func decide(_ a: NotchFeed.Attention, allow: Bool, done: @escaping @MainActor (Bool) -> Void) {
        guard a.canDecide, let id = a.requestId else {
            done(false)
            return
        }
        if a.id.hasPrefix("preview-") {
            done(true)
            dismiss(a)
            return
        }
        feed.decide(id, allow: allow) { [weak self] ok in
            if ok { self?.dismiss(a) }
            done(ok)
        }
    }

    func dismiss(_ a: NotchFeed.Attention) {
        dismissed.insert(a.id)
        refreshResting()
    }

    // MARK: Hit-Testing & Deterministic AppKit Hover Tracking

    private func interactiveSwiftUIRects() -> [CGRect] {
        let pSize = TopNotchMetrics.panelSize
        let size = TopNotchMetrics.silhouetteSize(
            mode: mode, settingsOpen: settingsOpen,
            disclosureExpanded: settingsDisclosureExpanded, geometry: geometry)
        guard size.width > 0, size.height > 0 else { return [] }
        let x = (pSize.width - size.width) / 2
        var rects = [CGRect(x: x, y: 0, width: size.width, height: size.height)]
        if mode == .expanded {
            let gearX = x + size.width + TopNotchMetrics.gearGap
            let gearY = size.height - TopNotchMetrics.gearSize
            rects.append(
                CGRect(
                    x: gearX - 8, y: gearY - 8,
                    width: TopNotchMetrics.gearSize + 16,
                    height: TopNotchMetrics.gearSize + 16))
        }
        return rects
    }

    private func notchOnlyRect() -> CGRect {
        let w = geometry.hasPhysicalNotch ? geometry.notchWidth : 64
        let h = geometry.hasPhysicalNotch ? geometry.notchHeight : max(20, geometry.notchHeight)
        return CGRect(
            x: geometry.notch.midX - w / 2,
            y: geometry.screenFrame.maxY - h,
            width: w, height: h)
    }

    private func limitBannerRect() -> CGRect {
        let s = TopNotchMetrics.silhouetteSize(
            mode: mode, settingsOpen: false, disclosureExpanded: false, geometry: geometry)
        let h = max(0, s.height - geometry.notchHeight)
        return CGRect(
            x: geometry.notch.midX - s.width / 2,
            y: geometry.screenFrame.maxY - s.height,
            width: s.width, height: h)
    }

    private func triggerRect() -> CGRect {
        if case .alert = mode { return notchOnlyRect() }
        let resting = (mode == .live) ? NotchMode.live : NotchMode.hidden
        let s = TopNotchMetrics.silhouetteSize(
            mode: resting, settingsOpen: false, disclosureExpanded: false, geometry: geometry)
        let w = max(s.width, 72)
        let h = max(s.height, 20)
        return CGRect(
            x: geometry.notch.midX - w / 2 - 6,
            y: geometry.screenFrame.maxY - h - 8,
            width: w + 12, height: h + 8)
    }

    private func expandedScreenRect() -> CGRect {
        let s = TopNotchMetrics.silhouetteSize(
            mode: .expanded, settingsOpen: settingsOpen,
            disclosureExpanded: settingsDisclosureExpanded, geometry: geometry)
        let gearExtra = TopNotchMetrics.gearGap + TopNotchMetrics.gearSize + 18
        return CGRect(
            x: geometry.notch.midX - s.width / 2 - 14,
            y: geometry.screenFrame.maxY - s.height - 18,
            width: s.width + 14 + gearExtra,
            height: s.height + 18)
    }

    /// Converts AppKit screen point to SwiftUI top-left coordinates inside `panel`
    /// and updates `hoveredAgentId` immediately when the pointer is over any ring.
    private func updateRingHoverFromPointer(_ screenPoint: NSPoint) {
        guard mode == .expanded, !settingsOpen, !ringFrames.isEmpty else { return }
        let local = panelPoint(screenPoint)
        for (agentId, rect) in ringFrames {
            if rect.insetBy(dx: -6, dy: -6).contains(local) {
                if hoveredAgentId != agentId {
                    withAnimation(Motion.micro) {
                        hoveredAgentId = agentId
                    }
                }
                return
            }
        }
        // Keep `hoveredAgentId` sticky while the pointer moves over to the inspector
        // card so you can effortlessly click Pin or Gemini/3P pool buttons.
    }

    private func mouseMoved() {
        updateMouseCapture()
        let p = NSEvent.mouseLocation
        if mode == .expanded {
            updateRingHoverFromPointer(p)
        }
        if pinned != nil { return }
        if mode == .expanded {
            if expandedScreenRect().contains(p) {
                keyOpened = false
                collapseWork?.cancel()
                collapseWork = nil
            } else if keyOpened || settingsOpen || pinnedAgentId != nil {
                return
            } else if collapseWork == nil {
                let work = DispatchWorkItem { [weak self] in
                    Task { @MainActor in
                        guard let self else { return }
                        self.collapseWork = nil
                        guard !self.settingsOpen, self.pinnedAgentId == nil, !self.keyOpened else { return }
                        if !self.expandedScreenRect().contains(NSEvent.mouseLocation) {
                            self.setMode(self.restingMode)
                        }
                    }
                }
                collapseWork = work
                DispatchQueue.main.asyncAfter(deadline: .now() + 0.24, execute: work)
            }
        } else if case .limitAlert = mode {
            let hasClickable = limitAlerts.contains { $0.actionURL != nil }
            if limitBannerRect().contains(p) {
                if !hasClickable {
                    dismissAllLimitAlerts()
                }
            } else if notchOnlyRect().contains(p) {
                dismissAllLimitAlerts()
                setMode(.expanded)
            }
        } else if !(geometry.yieldsToBar
            && TopNotchMetrics.silhouetteSize(mode: mode, settingsOpen: false, disclosureExpanded: false, geometry: geometry) == .zero),
            triggerRect().contains(p)
        {
            setMode(.expanded)
        }
    }

    private func clickedElsewhere() {
        guard mode == .expanded, !expandedScreenRect().contains(NSEvent.mouseLocation) else { return }
        if settingsOpen || keyOpened || pinnedAgentId != nil {
            settingsOpen = false
            settingsDisclosureExpanded = false
            pinnedAgentId = nil
            setMode(restingMode)
        }
    }

    func setMode(_ new: NotchMode) {
        guard new != mode else { return }
        if new != .expanded {
            keyOpened = false
            hoveredAgentId = nil
            settingsOpen = false
            settingsDisclosureExpanded = false
            if panel.isKeyWindow {
                panel.resignKey()
            }
        }
        withAnimation(Motion.standard) { mode = new }
        if layoutPending && new != .expanded { layoutPanel() }
        if acceptsClicks { panel.orderFrontRegardless() }
        updateMouseCapture()
    }

    /// Whether the current shape has anything to click.
    private var acceptsClicks: Bool {
        switch mode {
        case .alert, .expanded: return true
        case .limitAlert: return limitAlerts.contains { $0.actionURL != nil }
        case .hidden, .live: return false
        }
    }

    /// Lets the panel take mouse events only while the pointer is over the visible shape.
    /// The panel is much larger than the shape, and a window that takes mouse events takes
    /// them for its whole frame: a nil `hitTest` drops the click, it doesn't pass it to the
    /// app underneath.
    private func updateMouseCapture() {
        guard acceptsClicks else {
            panel.ignoresMouseEvents = true
            return
        }
        // Don't switch windows mid-drag; the next move after the release catches up.
        guard NSEvent.pressedMouseButtons == 0 else { return }
        let p = panelPoint(NSEvent.mouseLocation)
        let ignores = !interactiveSwiftUIRects().contains { $0.contains(p) }
        if panel.ignoresMouseEvents != ignores { panel.ignoresMouseEvents = ignores }
    }

    /// An AppKit screen point in the panel's SwiftUI (top-left) coordinates.
    private func panelPoint(_ screenPoint: NSPoint) -> CGPoint {
        CGPoint(x: screenPoint.x - panel.frame.minX, y: panel.frame.maxY - screenPoint.y)
    }

    // MARK: Actions

    func perform(_ action: NotchAction) -> NotchControlReply {
        switch action {
        case .toggle:
            if mode == .expanded {
                collapseWork?.cancel()
                collapseWork = nil
                pinnedAgentId = nil
                settingsOpen = false
                setMode(restingMode)
                return NotchControlReply(ok: true, message: "Closed the VibeNotch panel.")
            }
            dismissAllLimitAlerts()
            setMode(.expanded)
            keyOpened = !expandedScreenRect().contains(NSEvent.mouseLocation)
            panel.makeKey()
            return NotchControlReply(ok: true, message: "Opened the VibeNotch panel.")
        case .jump:
            guard let a = Waiting.oldest(attention: feed.feed?.attention ?? [], showing: alerts, dismissed: dismissed) else {
                return NotchControlReply(ok: true, message: "No agent is waiting.")
            }
            if mode == .expanded { setMode(restingMode) }
            focus(a)
            return NotchControlReply(ok: true, message: "Focused \(Agents.name(for: a.source))\(a.project.isEmpty ? "" : " in \(a.project)").")
        }
    }

    func pauseToggle() {
        if feed.feed?.paused == true { feed.run(["pause", "off"]) } else { feed.run(["pause", "30m"]) }
    }
    func open(_ page: String) { feed.run([page]) }

    func turnOff() {
        feed.run(["notch", "off"])
        DispatchQueue.main.asyncAfter(deadline: .now() + 0.5) { NSApp.terminate(nil) }
    }
}
