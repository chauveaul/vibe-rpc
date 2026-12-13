import AppKit
import Combine
import SwiftUI
import VibeNotchCore

/// A borderless, transparent panel pinned over the notch, above the menu bar.
/// It's sized for the expanded state but ignores the mouse unless open, so it
/// never blocks clicks on whatever is underneath.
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
    }

    // Key (but never main, and never activating the app thanks to
    // .nonactivatingPanel) so SwiftUI controls get clicks reliably.
    override var canBecomeKey: Bool { true }
    override var canBecomeMain: Bool { false }
}

/// Delivers the very first click to SwiftUI instead of spending it on
/// focusing the window, and lets clicks outside the currently visible notch /
/// alert silhouette pass straight through the transparent panel to apps below.
final class FirstClickHostingView<Content: View>: NSHostingView<Content> {
    var visibleSize: () -> CGSize = { .zero }

    override func acceptsFirstMouse(for event: NSEvent?) -> Bool { true }

    override func hitTest(_ point: NSPoint) -> NSView? {
        let size = visibleSize()
        guard size.width > 0, size.height > 0 else { return nil }
        let local = convert(point, from: superview)
        let x = (bounds.width - size.width) / 2
        let y = isFlipped ? 0 : (bounds.height - size.height)
        let visible = CGRect(x: x, y: y, width: size.width, height: size.height)
        guard visible.contains(local) else { return nil }
        return super.hitTest(point)
    }
}

/// Owns the panel and turns mouse position into hidden / live / expanded.
@MainActor
final class NotchController: ObservableObject {
    @Published private(set) var mode: NotchMode = .hidden
    @Published private(set) var geometry = NotchGeometry.current()
    /// Alerts worth showing right now: not dismissed, and their app isn't frontmost.
    @Published private(set) var alerts: [NotchFeed.Attention] = []
    /// Active transient usage-limit notifications (auto-dismiss after 10s or on hover).
    /// A mirror of `alertModel.banners`, published for the views.
    @Published private(set) var limitAlerts: [LimitAlert] = []
    /// Alert ids dismissed with ×.
    private var dismissed: Set<String> = []
    /// Decides which banners to show; starts from the thresholds and resets
    /// already notified, so a relaunch doesn't repeat them.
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
    private static let tiersKey = "vibeNotchNotifiedLimitTiers"
    private static let resetsKey = "vibeNotchNotifiedLimitResets"
    private var limitTimers: [String: DispatchWorkItem] = [:]
    /// Track sleep / display sleep / screen lock so overnight or dark-wake
    /// limit resets wait until the user wakes and unlocks their Mac.
    private var presence = UserPresence(screenLocked: NotchController.isScreenCurrentlyLocked())
    private var wakeRefreshWork: DispatchWorkItem?

    let feed: FeedClient
    let maki: MakiClient
    let noren: NorenBridge
    /// Whether a macOS Focus is on; "finished" and "limit reset" banners wait it out.
    let focusWatcher = FocusWatcher()
    /// Serves `vibe-rpc notch toggle|jump`.
    private var control: ControlServer?
    /// The panel was opened with `vibe-rpc notch toggle`, not by hovering:
    /// keep it open until the pointer has been over it and left, a click
    /// lands elsewhere, or the action runs again.
    private var keyOpened = false
    /// The screen changed while the panel was open; move once it closes.
    private var layoutPending = false
    /// makiwm window ids VibeNotch marked urgent, per attention prompt id.
    private var urgentMarks: [String: UInt64] = [:]
    private var ecosystemObservers: [AnyCancellable] = []
    private let panel = NotchPanel()
    private var monitors: [Any] = []
    private var collapseWork: DispatchWorkItem?
    private var hovering = false
    private var feedObserver: AnyCancellable?
    private static let previewArg: String? = {
        let a = CommandLine.arguments
        guard let i = a.firstIndex(of: "--preview"), i + 1 < a.count else { return nil }
        return a[i + 1]
    }()
    /// `--preview live|expanded|alert|alert2|limit90|limit95|limit100|finished|reset` pins a shape.
    private let pinned: NotchMode? = {
        switch NotchController.previewArg {
        case "live": return .live
        case "expanded": return .expanded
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
    }

    func start() {
        if Self.previewArg == "finished" && pinned != nil {
            showPreview(
                AlertModel.finishedAlert(
                    id: "preview-finished", source: "claude", project: "vibe-rpc",
                    turnMs: 134_000, isPreview: true))
        }
        if (Self.previewArg == "reset" || Self.previewArg == "limitReset") && pinned != nil {
            showPreview(
                AlertModel.limitResetAlert(
                    id: "preview-reset", source: "claude", pool: nil,
                    window: "5h", resetAtMs: 0, isPreview: true))
        }
        if Self.previewArg == "decide" && pinned != nil {
            let now = Int64(Date().timeIntervalSince1970 * 1000)
            alerts = [
                NotchFeed.Attention(
                    id: "preview-d1", source: "claude", project: "vibe-rpc", kind: "permission",
                    text: "Claude needs your permission: Push to origin", since: now - 4_000,
                    decidable: true, requestId: "previewpreviewpreviewprevi", tool: "Bash",
                    detail: "git push origin sweep/backlog", decideBy: now + 26_000)
            ]
        }
        if (Self.previewArg == "alert" || Self.previewArg == "alert2") && pinned != nil {
            let now = Int64(Date().timeIntervalSince1970 * 1000)
            alerts = [
                NotchFeed.Attention(
                    id: "preview-a1", source: "claude", project: "vibe-rpc", kind: "permission",
                    text: "Run go test ./internal/server/", since: now - 12_000),
                NotchFeed.Attention(
                    id: "preview-a2", source: "codex", project: "makiwm", kind: "question",
                    text: "Keep the old seam behaviour?", since: now - 95_000),
            ].prefix(Self.previewArg == "alert" ? 1 : 2).map { $0 }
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
        let root = NotchRootView(controller: self, feed: feed, noren: noren)
        let hosting = FirstClickHostingView(rootView: root)
        hosting.visibleSize = { [weak self] in
            guard let self else { return .zero }
            return self.mode.size(for: self.geometry)
        }
        panel.contentView = hosting
        layoutPanel()
        panel.orderFrontRegardless()

        // A click in another app closes a panel opened from the keyboard.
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

        NotificationCenter.default.addObserver(forName: NSApplication.didChangeScreenParametersNotification, object: nil, queue: .main) { [weak self] _ in
            Task { @MainActor in self?.layoutPanel() }
        }
        // Switching to the agent's terminal/editor counts as having seen the alert.
        NSWorkspace.shared.notificationCenter.addObserver(forName: NSWorkspace.didActivateApplicationNotification, object: nil, queue: .main) { [weak self] _ in
            Task { @MainActor in self?.refreshResting() }
        }
        // Hold limit-reset banners while asleep or locked so overnight resets
        // appear right after the user wakes and unlocks their Mac.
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
                // Turned off in Settings (or `vibe-rpc notch off`): bow out.
                if let f, !f.enabled, self.pinned == nil {
                    NSApp.terminate(nil)
                    return
                }
                self.noren.mode = f?.theme ?? "auto"
                if self.display != self.laidOutFor { self.layoutPanel() }
                self.refreshResting()
            }
        }
        // makiwm: focus moves and window lists change which alerts are "seen"
        // and which windows to flag; Overview collapses the notch.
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
            // notch.display "focused": follow makiwm's focused output.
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
        ]
        let control = ControlServer { [weak self] action in
            self?.perform(action) ?? .failure("VibeNotch is shutting down")
        }
        control.start()
        self.control = control
        focusWatcher.start()
        maki.start()
        noren.start()
        feed.start()
    }

    /// What the views draw right now.
    var state: NotchState {
        NotchState(
            mode: mode, geometry: geometry, feed: feed.feed, problem: feed.problem, alerts: alerts, limitAlerts: limitAlerts)
    }

    /// The views' buttons and rows, wired to this controller.
    var actions: NotchActions {
        NotchActions(
            open: { [weak self] in self?.open($0) },
            pauseToggle: { [weak self] in self?.pauseToggle() },
            focus: { [weak self] in self?.focus($0) },
            dismiss: { [weak self] in self?.dismiss($0) },
            decide: { [weak self] a, allow, done in
                guard let self else { return done(false) }
                self.decide(a, allow: allow, done: done)
            })
    }

    /// Clears every urgency flag VibeNotch set, before quitting.
    func cleanup() {
        control?.stop()
        let path = maki.socketPath
        for id in Set(urgentMarks.values) {
            _ = MakiClient.sendAction(path: path, name: "UnsetWindowUrgent", id: id)
        }
        urgentMarks.removeAll()
    }

    /// vibe-rpc's `notch.display`: which screen VibeNotch uses.
    private var display: NotchDisplay { NotchDisplay(setting: feed.feed?.display) }
    /// The setting the panel was last placed for.
    private var laidOutFor: NotchDisplay = .builtin

    /// Pins the panel to the top center of the chosen screen's notch (or of
    /// its top edge, as a pill, when it has none).
    private func layoutPanel() {
        var g = NotchGeometry.current(display: display, focusedOutput: maki.focusedOutput)
        // Don't yank an open panel to another screen; move once it closes.
        if mode == .expanded, g.displayName != geometry.displayName {
            layoutPending = true
            return
        }
        layoutPending = false
        laidOutFor = display
        noren.displayName = g.displayName
        // noren's margin only ever narrows the ears; it never widens them.
        g.earWidth = min(noren.earWidth ?? NotchMode.defaultEarWidth, NotchMode.defaultEarWidth)
        // Without a notch, noren's bar runs across the top of the screen and
        // carries vibe-rpc's own module, so the resting pill steps aside.
        g.yieldsToBar = !g.hasPhysicalNotch && noren.barOnDisplay
        geometry = g
        let size = NotchMode.panelSize
        let frame = CGRect(
            x: geometry.notch.midX - size.width / 2,
            y: geometry.screenFrame.maxY - size.height,
            width: size.width, height: size.height)
        panel.setFrame(frame, display: true)
    }

    /// The resting (non-hover) shape: interactive alerts first, then transient
    /// usage-limit notifications, then live ears.
    private var restingMode: NotchMode {
        if !alerts.isEmpty { return .alert(NotchMode.alertSlots(alerts)) }
        // makiwm's Overview: step aside, but keep prompts that need you.
        if maki.overviewOpen { return .hidden }
        if !limitAlerts.isEmpty { return .limitAlert(limitAlerts.count) }
        guard let f = feed.feed, f.active, !f.paused else { return .hidden }
        return .live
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
                self.refreshResting()
            }
        }
        wakeRefreshWork = work
        DispatchQueue.main.asyncAfter(deadline: .now() + 1.5, execute: work)
    }

    /// A Focus is on and "Quiet during Focus" is set.
    private var isQuiet: Bool {
        FocusStatus.isQuiet(focusActive: focusWatcher.isActive, setting: feed.feed?.quietDuringFocus)
    }

    private static func isScreenCurrentlyLocked() -> Bool {
        guard let dict = CGSessionCopyCurrentDictionary() as? [String: Any] else { return false }
        return (dict["CGSSessionScreenIsLocked"] as? Bool) ?? false
    }

    /// Runs the banner rules (limit warnings, limit resets, finished turns)
    /// against the current feed. A finished turn whose terminal/editor is
    /// frontmost counts as seen.
    private func updateBanners() {
        guard pinned == nil else { return }
        let front = NSWorkspace.shared.frontmostApplication
        let changes = alertModel.update(
            feed: feed.feed, now: Date(), mode: mode, isUserAway: presence.isAway,
            isQuiet: isQuiet
        ) { f in
            self.isFrontApp(pid: f.hostAppPid, app: f.hostApp, front: front)
        }
        apply(changes)
    }

    /// Persists what the model marked as notified, mirrors its banners with
    /// an animation, and starts / stops their auto-dismiss timers.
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
        // A reset waiting for a free slot can take this one.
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

    /// Hides alerts while their app is frontmost (they come back if you leave
    /// without answering) and ones dismissed with ×.
    private func updateAlerts() {
        if pinned != nil, alerts.contains(where: { $0.id.hasPrefix("preview-") }) { return }
        let incoming = feed.feed?.attention ?? []
        let front = NSWorkspace.shared.frontmostApplication
        dismissed.formIntersection(incoming.map(\.id))  // forget answered prompts
        // A row with Allow / Deny stays up even over the agent's own window:
        // while the hook holds the prompt the terminal may not show one yet.
        let visible = incoming.filter { !dismissed.contains($0.id) && ($0.canDecide || !isFront($0, front)) }
        if visible != alerts {
            withAnimation(Motion.standard) { alerts = visible }
        }
        updateUrgency()
    }

    /// Seen = the agent's own window is focused (with makiwm), else its app is frontmost.
    private func isFront(_ a: NotchFeed.Attention, _ front: NSRunningApplication?) -> Bool {
        if let w = maki.window(pid: a.hostAppPid, project: a.project) {
            return maki.focusedId == w.id
        }
        return isFrontApp(pid: a.hostAppPid, app: a.hostApp, front: front)
    }

    /// Marks each waiting agent's makiwm window urgent once per prompt, so its
    /// workspace lights up in noren, and clears the flag once the prompt is
    /// answered or dismissed. makiwm clears it by itself when you focus the window.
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

    /// Brings the agent's terminal/editor forward; the alert hides while it's
    /// frontmost and disappears for good once the prompt is answered.
    func focus(_ a: NotchFeed.Attention) {
        // makiwm: focus the exact window, which scrolls its column into view
        // and switches workspace; fall back to the app if makiwm refuses.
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
            dismiss(a)  // nowhere to go: treat the click as "got it"
        }
    }

    /// Allow once / Deny from a decision row. The row goes once the hook has
    /// the answer; if the prompt stopped waiting, the next feed turns the row
    /// back into a Jump alert.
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

    private func notchOnlyRect() -> CGRect {
        let w = geometry.notchWidth
        return CGRect(
            x: geometry.notch.midX - w / 2, y: geometry.screenFrame.maxY - geometry.notchHeight,
            width: w, height: geometry.notchHeight)
    }

    /// The visible usage-limit banner hanging directly below the notch.
    private func limitBannerRect() -> CGRect {
        let s = mode.size(for: geometry)
        let h = max(0, s.height - geometry.notchHeight)
        return CGRect(
            x: geometry.notch.midX - s.width / 2,
            y: geometry.screenFrame.maxY - s.height,
            width: s.width, height: h)
    }

    /// Hit area for opening: the notch (or notch + ears) plus a few points
    /// below it, so "hover under the notch" opens it.
    private func triggerRect() -> CGRect {
        // With alerts showing, only the notch itself opens the panel, so
        // the alert rows below stay clickable.
        if case .alert = mode {
            return notchOnlyRect()
        }
        let s = (mode == .live ? NotchMode.live : NotchMode.hidden).size(for: geometry)
        return CGRect(
            x: geometry.notch.midX - s.width / 2 - 6,
            y: geometry.screenFrame.maxY - s.height - 8,
            width: s.width + 12, height: s.height + 8)
    }

    private func expandedRect() -> CGRect {
        let s = NotchMode.expanded.size(for: geometry)
        return CGRect(
            x: geometry.notch.midX - s.width / 2 - 10,
            y: geometry.screenFrame.maxY - s.height - 14,
            width: s.width + 20, height: s.height + 14)
    }

    private func mouseMoved() {
        if pinned != nil { return }
        let p = NSEvent.mouseLocation
        if mode == .expanded {
            if expandedRect().contains(p) {
                keyOpened = false  // from here on it closes like a hovered one
                collapseWork?.cancel()
                collapseWork = nil
            } else if keyOpened {
                return
            } else if collapseWork == nil {
                let work = DispatchWorkItem { [weak self] in
                    Task { @MainActor in
                        guard let self else { return }
                        self.collapseWork = nil
                        if !self.expandedRect().contains(NSEvent.mouseLocation) { self.setMode(self.restingMode) }
                    }
                }
                collapseWork = work
                DispatchQueue.main.asyncAfter(deadline: .now() + 0.22, execute: work)
            }
        } else if case .limitAlert = mode {
            // Hovering the notification dismisses it immediately; hovering the
            // notch itself dismisses it and opens the expanded panel.
            if limitBannerRect().contains(p) {
                dismissAllLimitAlerts()
            } else if notchOnlyRect().contains(p) {
                dismissAllLimitAlerts()
                setMode(.expanded)
            }
        } else if !(geometry.yieldsToBar && mode.size(for: geometry) == .zero), triggerRect().contains(p) {
            // (Nothing to hover while the pill steps aside for noren.)
            setMode(.expanded)
        }
    }

    private func clickedElsewhere() {
        guard keyOpened, mode == .expanded, !expandedRect().contains(NSEvent.mouseLocation) else { return }
        setMode(restingMode)
    }

    func setMode(_ new: NotchMode) {
        guard new != mode else { return }
        if new != .expanded { keyOpened = false }
        withAnimation(Motion.standard) { mode = new }
        if layoutPending && new != .expanded { layoutPanel() }
        if case .alert = new {
            panel.ignoresMouseEvents = false
        } else {
            panel.ignoresMouseEvents = (new != .expanded)
        }
    }

    // MARK: Actions

    /// Runs a `vibe-rpc notch toggle|jump` action.
    func perform(_ action: NotchAction) -> NotchControlReply {
        switch action {
        case .toggle:
            if mode == .expanded {
                collapseWork?.cancel()
                collapseWork = nil
                setMode(restingMode)
                return NotchControlReply(ok: true, message: "Closed the VibeNotch panel.")
            }
            dismissAllLimitAlerts()
            setMode(.expanded)
            keyOpened = !expandedRect().contains(NSEvent.mouseLocation)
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
    func open(_ page: String) { feed.run([page]) }  // serve | settings | wrapped

    /// Persists notch.enabled = false (so the daemon won't relaunch it), then quits.
    func turnOff() {
        feed.run(["notch", "off"])
        DispatchQueue.main.asyncAfter(deadline: .now() + 0.5) { NSApp.terminate(nil) }
    }
}
