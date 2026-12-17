import Foundation

/// Display names for the agents vibe-rpc tracks, by feed `source`.
public enum Agents {
    public static func name(for source: String) -> String {
        switch source {
        case "claude": return "Claude Code"
        case "opencode": return "OpenCode"
        case "codex": return "Codex"
        case "copilot": return "Copilot"
        case "jcode": return "jcode"
        default: return "Antigravity"
        }
    }
}

/// A transient banner below the notch: a usage-limit warning when a 5h or
/// weekly window crosses 90%, 95% or 100%, a "limit reset" notice when a used
/// window resets, or a short "finished" notice when an agent ends a turn.
/// Auto-dismisses after `lifetime` seconds or on hover.
public struct LimitAlert: Equatable, Identifiable {
    public enum Kind: Equatable { case limit, finished, limitReset, duet }

    public let id: String
    public let source: String  // "claude" | "antigravity" | "opencode" | "codex" | "copilot" | "jcode"
    public let title: String
    public let subtitle: String
    public let threshold: Int  // 80 | 90 | 95 | 100 (limit only)
    public let pct: Int
    public let isPreview: Bool
    public var kind: Kind = .limit
    public var badge: String = ""  // finished: turn length; limitReset: "0%"; duet: "Duet"
    public var lifetime: Double = 10
    public var actionURL: String?

    public init(
        id: String, source: String, title: String, subtitle: String, threshold: Int, pct: Int,
        isPreview: Bool, kind: Kind = .limit, badge: String = "", lifetime: Double = 10,
        actionURL: String? = nil
    ) {
        self.id = id
        self.source = source
        self.title = title
        self.subtitle = subtitle
        self.threshold = threshold
        self.pct = pct
        self.isPreview = isPreview
        self.kind = kind
        self.badge = badge
        self.lifetime = lifetime
        self.actionURL = actionURL
    }
}

/// Whether the person is at their Mac. Limit-reset banners wait while the
/// Mac sleeps, its displays sleep or the screen is locked, so overnight or
/// dark-wake resets appear once they're back.
public struct UserPresence: Equatable {
    public var systemAsleep = false
    public var screensAsleep = false
    public var screenLocked = false

    public init(systemAsleep: Bool = false, screensAsleep: Bool = false, screenLocked: Bool = false) {
        self.systemAsleep = systemAsleep
        self.screensAsleep = screensAsleep
        self.screenLocked = screenLocked
    }

    public var isAway: Bool { systemAsleep || screensAsleep || screenLocked }
}

/// Decides which transient banners (limit warnings, limit resets, finished
/// turns) VibeNotch shows, given each new feed. It holds no timers, windows
/// or animations: NotchController feeds it the feed, the time, the notch's
/// shape and whether the user is away, mirrors `banners` on screen, and
/// schedules / cancels auto-dismiss timers from the returned `Changes`.
public struct AlertModel {
    /// At most this many banners stack below the notch.
    public static let maxVisibleBanners = 3
    /// Limit-reset timestamps this close (ms) count as the same reset: the
    /// server's estimate of the reset time drifts a little between polls.
    public static let resetDriftMs: Int64 = 120_000
    /// A finished turn older than this (ms) is stale (e.g. from before launch).
    public static let finishedMaxAgeMs: Int64 = 20_000
    /// Past this many remembered finished ids, forget all but the feed's.
    public static let seenFinishedCap = 200

    /// The banners on screen, newest first.
    public private(set) var banners: [LimitAlert] = []
    /// Highest threshold (90/95/100) already notified per window+reset cycle,
    /// keyed "<window>:<resetsAt>" (e.g. "claude-5h:1700000000000").
    public private(set) var notifiedTiers: [String: Int]
    /// Last notified reset timestamp (unix ms) per window key (e.g. "claude-5h").
    public private(set) var notifiedLimitResets: [String: Int64]
    /// Finished-turn ids already shown (or skipped), so each shows once.
    public private(set) var seenFinished: Set<String> = []
    /// Finished turns held back during a Focus, newest first, at most one
    /// per agent and project; they show once the Focus ends.
    public private(set) var heldFinished: [NotchFeed.Finished] = []

    /// What one call changed, for the caller to act on.
    public struct Changes: Equatable {
        /// New banners now on screen: schedule their auto-dismiss.
        public var added: [LimitAlert] = []
        /// Ids of banners no longer on screen: cancel their timers.
        public var removed: [String] = []
        /// `notifiedTiers` changed: persist it.
        public var tiersChanged = false
        /// `notifiedLimitResets` changed: persist it.
        public var resetsChanged = false

        public init() {}

        public var bannersChanged: Bool { !added.isEmpty || !removed.isEmpty }
    }

    /// Starts from the persisted de-duplication state.
    public init(notifiedTiers: [String: Int] = [:], notifiedLimitResets: [String: Int64] = [:]) {
        self.notifiedTiers = notifiedTiers
        self.notifiedLimitResets = notifiedLimitResets
    }

    // MARK: Inputs

    /// Runs every rule against a new feed, in the order the notch has always
    /// used: limit warnings, then limit resets, then finished turns.
    /// `isHostFrontmost` says whether a finished turn's terminal/editor is
    /// the frontmost app (then the user already sees it). `isQuiet` (a macOS
    /// Focus is on) holds "finished" and "limit reset" banners until it ends;
    /// limit warnings still show.
    public mutating func update(
        feed: NotchFeed?, now: Date, mode: NotchMode, isUserAway: Bool,
        isQuiet: Bool = false,
        minLimitThreshold: Int? = 90,
        isHostFrontmost: (NotchFeed.Finished) -> Bool
    ) -> Changes {
        let before = banners
        var changes = Changes()
        if let minLimitThreshold {
            checkUsageLimits(feed: feed, now: now, mode: mode, minThreshold: minLimitThreshold, changes: &changes)
        }
        checkLimitResets(feed: feed, now: now, mode: mode, isUserAway: isUserAway || isQuiet, changes: &changes)
        checkFinished(
            feed: feed, now: now, mode: mode, hold: isUserAway || isQuiet, quiet: isQuiet,
            isHostFrontmost: isHostFrontmost, changes: &changes)
        diffBanners(from: before, into: &changes)
        return changes
    }

    /// Only the limit-reset rule: after a banner goes away, a reset that was
    /// waiting for a free slot can take it.
    public mutating func checkLimitResets(
        feed: NotchFeed?, now: Date, mode: NotchMode, isUserAway: Bool,
        isQuiet: Bool = false
    ) -> Changes {
        let before = banners
        var changes = Changes()
        checkLimitResets(feed: feed, now: now, mode: mode, isUserAway: isUserAway || isQuiet, changes: &changes)
        diffBanners(from: before, into: &changes)
        return changes
    }

    /// Removes one banner; false when it wasn't showing.
    @discardableResult
    public mutating func dismiss(id: String) -> Bool {
        guard banners.contains(where: { $0.id == id }) else { return false }
        banners.removeAll { $0.id == id }
        return true
    }

    /// Removes every banner, returning their ids.
    @discardableResult
    public mutating func dismissAll() -> [String] {
        let ids = banners.map(\.id)
        banners.removeAll()
        return ids
    }

    /// Shows exactly these banners (for `--preview`), bypassing the rules.
    public mutating func showPreview(_ alerts: [LimitAlert]) {
        banners = alerts
    }

    /// Inserts an external notification banner (e.g. a live Claude Duet task or
    /// approval notification), respecting `maxVisibleBanners` and returning the
    /// exact `Changes` so `NotchController` schedules its auto-dismiss timer.
    public mutating func pushExternal(_ alert: LimitAlert, isQuiet: Bool = false) -> Changes {
        guard !isQuiet else { return Changes() }
        let before = banners
        var changes = Changes()
        banners.removeAll { $0.id == alert.id }
        banners.insert(alert, at: 0)
        if banners.count > Self.maxVisibleBanners {
            banners = Array(banners.prefix(Self.maxVisibleBanners))
        }
        changes.added.append(alert)
        diffBanners(from: before, into: &changes)
        return changes
    }

    // MARK: Rules

    /// The rules collect every banner they insert in `changes.added`; this
    /// keeps the ones still on screen and lists the ids that went away since
    /// `before`. A banner inserted and pushed out again within one call never
    /// shows, so it is in neither list. One re-inserted under the same id is
    /// in `added` (its timer restarts) but not in `removed`.
    private func diffBanners(from before: [LimitAlert], into changes: inout Changes) {
        let insertedIds = Set(changes.added.map(\.id))
        let afterIds = Set(banners.map(\.id))
        changes.added = banners.filter { insertedIds.contains($0.id) }
        changes.removed = before.map(\.id).filter { !afterIds.contains($0) }
    }

    /// Checks every agent's usage-limit windows for threshold crossings
    /// (80% when enabled, plus 90%, 95%, and 100%), raising a banner at most
    /// once per threshold per reset cycle.
    private mutating func checkUsageLimits(
        feed: NotchFeed?, now: Date, mode: NotchMode, minThreshold: Int = 90, changes: inout Changes
    ) {
        guard let feed else { return }
        let nowMs = Int64(now.timeIntervalSince1970 * 1000)

        // Prune expired cycle keys so UserDefaults stays tiny.
        for key in Array(notifiedTiers.keys) {
            if let last = key.split(separator: ":").last, let resetMs = Int64(last), resetMs > 0, resetMs <= nowMs {
                notifiedTiers.removeValue(forKey: key)
                changes.tiersChanged = true
            }
        }

        let resetDropFloor = max(0, minThreshold - 5)
        var newlyAdded: [LimitAlert] = []
        for c in feed.allLimits where c.hasPct {
            let pctInt = Int((c.pct * 100).rounded())
            let cycleKey = "\(c.id):\(c.resetsAt)"
            // A window with no known reset time never expires by date: once
            // usage drops well below the minimum threshold treat it as a new cycle.
            if pctInt < resetDropFloor && c.resetsAt == 0 && notifiedTiers[cycleKey] != nil {
                notifiedTiers.removeValue(forKey: cycleKey)
                changes.tiersChanged = true
            }
            let threshold: Int
            if pctInt >= 100 {
                threshold = 100
            } else if pctInt >= 95 {
                threshold = 95
            } else if pctInt >= 90 {
                threshold = 90
            } else if minThreshold <= 80 && pctInt >= 80 {
                threshold = 80
            } else {
                continue
            }
            guard threshold >= minThreshold else { continue }

            let prev = notifiedTiers[cycleKey] ?? 0
            guard threshold > prev else { continue }
            notifiedTiers[cycleKey] = threshold
            changes.tiersChanged = true

            // If the user is already looking at the expanded Usage card, mark
            // the threshold seen without interrupting the open panel.
            if mode == .expanded { continue }

            let agent = Self.limitAgentName(c.agent)
            let isDollarLimit = (c.value?.contains("$") == true || c.value?.contains("€") == true || c.value?.contains("£") == true)
            let winLabel = isDollarLimit ? c.label : Self.windowWord(c.window)
            let title: String = {
                if isDollarLimit, let v = c.value {
                    return threshold >= 100 ? "\(agent) \(winLabel) reached (\(v))" : "\(agent) \(winLabel) at \(v)"
                }
                return threshold >= 100
                    ? "\(agent) \(winLabel) limit reached"
                    : "\(agent) \(winLabel) limit at \(pctInt)%"
            }()
            let subtitle = Self.limitSubtitle(pool: c.pool, window: c.window, resetsAt: c.resetsAt, now: now)
            newlyAdded.append(
                LimitAlert(
                    id: "\(cycleKey):\(threshold)",
                    source: c.agent,
                    title: title,
                    subtitle: subtitle,
                    threshold: threshold,
                    pct: pctInt,
                    isPreview: false,
                    actionURL: isDollarLimit ? "https://claude.ai/settings/usage" : nil
                ))
        }

        for item in newlyAdded {
            // Replace any lower-tier active banner for the same window.
            let prefix = item.id.split(separator: ":").dropLast().joined(separator: ":") + ":"
            banners.removeAll { $0.id.hasPrefix(prefix) }
            banners.insert(item, at: 0)
            changes.added.append(item)
        }
        trimToVisible()
    }

    /// Shows a short banner when a 5-hour or weekly usage limit resets after
    /// non-zero usage, once per reset cycle. Waits while the user is away so
    /// overnight resets appear when they wake and unlock their Mac.
    private mutating func checkLimitResets(
        feed: NotchFeed?, now: Date, mode: NotchMode, isUserAway: Bool,
        changes: inout Changes
    ) {
        guard !isUserAway, let list = feed?.limitResets, !list.isEmpty else { return }
        var added: [(windowKey: String, alert: LimitAlert)] = []

        // Count how many banners will remain after any active warnings for
        // resetting windows are cleared, so overflow resets wait for a free
        // slot instead of being dropped and marked seen.
        var slotsAvailable = max(0, Self.maxVisibleBanners - banners.count)

        for r in list {
            let windowKey = Self.limitWindowKey(source: r.source, pool: r.pool, window: r.window)
            let prevResetAt = notifiedLimitResets[windowKey] ?? 0
            // Same cycle (allowing minor server-side timestamp drift) or older: skip.
            if r.resetAt <= prevResetAt || abs(r.resetAt - prevResetAt) <= Self.resetDriftMs {
                continue
            }
            // If the user is already looking at the expanded Usage card, mark
            // the reset seen without interrupting the open panel.
            if mode == .expanded {
                notifiedLimitResets[windowKey] = r.resetAt
                changes.resetsChanged = true
                continue
            }

            let warnPrefix = "\(windowKey):"
            let replacesWarning = banners.contains { $0.kind == .limit && $0.id.hasPrefix(warnPrefix) }
            if !replacesWarning && slotsAvailable <= 0 {
                continue
            }
            if !replacesWarning {
                slotsAvailable -= 1
            }

            notifiedLimitResets[windowKey] = r.resetAt
            changes.resetsChanged = true
            added.append(
                (
                    windowKey: windowKey,
                    alert: Self.limitResetAlert(
                        id: "reset-\(r.id)",
                        source: r.source,
                        pool: r.pool,
                        window: r.window,
                        resetAtMs: r.resetAt,
                        isPreview: false,
                        now: now
                    )
                ))
        }

        guard !added.isEmpty else { return }
        for entry in added {
            // The reset supersedes that window's limit warning.
            let warnPrefix = "\(entry.windowKey):"
            banners.removeAll { $0.kind == .limit && $0.id.hasPrefix(warnPrefix) }
            banners.insert(entry.alert, at: 0)
            changes.added.append(entry.alert)
        }
        trimToVisible()
    }

    /// Shows a short banner for each turn an agent just finished, once. Skips
    /// stale ones (e.g. from before launch), and ones the user is already
    /// looking at: the panel is open, or the agent's terminal/editor is frontmost.
    ///
    /// During a Focus (`quiet`) new ones are held instead, one per agent and
    /// project; they show when it ends (`hold` false: the Focus is off and the
    /// user is at their Mac), unless the user has looked by then.
    private mutating func checkFinished(
        feed: NotchFeed?, now: Date, mode: NotchMode, hold: Bool, quiet: Bool,
        isHostFrontmost: (NotchFeed.Finished) -> Bool, changes: inout Changes
    ) {
        let nowMs = Int64(now.timeIntervalSince1970 * 1000)
        var added: [LimitAlert] = []
        if !hold, !heldFinished.isEmpty {
            for f in heldFinished where mode != .expanded && !isHostFrontmost(f) {
                added.append(
                    Self.finishedAlert(
                        id: "finished-\(f.id)", source: f.source, project: f.project,
                        turnMs: f.turnMs, isPreview: false))
            }
            heldFinished.removeAll()
        }
        for f in feed?.finished ?? [] where !seenFinished.contains(f.id) {
            seenFinished.insert(f.id)
            guard nowMs - f.at < Self.finishedMaxAgeMs, mode != .expanded, !isHostFrontmost(f) else { continue }
            if quiet {
                // Keep only the newest turn per agent and project: after a
                // long Focus one "finished" each is enough.
                heldFinished.removeAll { $0.source == f.source && $0.project == f.project }
                heldFinished.insert(f, at: 0)
                if heldFinished.count > Self.maxVisibleBanners { heldFinished.removeLast() }
                continue
            }
            added.append(
                Self.finishedAlert(
                    id: "finished-\(f.id)", source: f.source, project: f.project,
                    turnMs: f.turnMs, isPreview: false))
        }
        if let list = feed?.finished, seenFinished.count > Self.seenFinishedCap { seenFinished = Set(list.map(\.id)) }
        guard !added.isEmpty else { return }
        banners.insert(contentsOf: added, at: 0)
        changes.added += added
        trimToVisible()
    }

    /// Newest first, so overflow drops the oldest.
    private mutating func trimToVisible() {
        if banners.count > Self.maxVisibleBanners {
            banners = Array(banners.prefix(Self.maxVisibleBanners))
        }
    }

    // MARK: Banner text

    /// "claude-5h", "agy-gemini-7d", "agy-3p-5h", "codex-week": the key limit
    /// warnings and resets share for one usage window (a limit's `id`).
    public static func limitWindowKey(source: String, pool: String?, window: String) -> String {
        switch source {
        case "claude": return "claude-\(window)"
        case "antigravity":
            let p = (pool?.isEmpty == false) ? pool! : "gemini"
            return "agy-\(p)-\(window)"
        default: return "\(source)-\(window)"
        }
    }

    public static func limitResetAlert(
        id: String, source: String, pool: String?, window: String, resetAtMs: Int64,
        isPreview: Bool, now: Date = Date()
    ) -> LimitAlert {
        let agent = limitAgentName(source)
        let winLabel = windowWord(window)
        let subtitle = limitResetSubtitle(source: source, pool: pool, window: window, resetAtMs: resetAtMs, now: now)
        return LimitAlert(
            id: id,
            source: source,
            title: "\(agent) \(winLabel) limit reset",
            subtitle: subtitle,
            threshold: 0,
            pct: 0,
            isPreview: isPreview,
            kind: .limitReset,
            badge: "0%",
            lifetime: 10
        )
    }

    /// "5-hour window · ready to use" for a fresh reset, "· reset 07:00"
    /// (or "Mon 07:00" on another day) once it's a couple of minutes old.
    public static func limitResetSubtitle(
        source: String, pool: String?, window: String, resetAtMs: Int64,
        now: Date = Date()
    ) -> String {
        let isWeek = window == "7d" || window == "week"
        let prefix: String = {
            if source == "antigravity", let pool, !pool.isEmpty {
                let name = pool == "3p" ? "3P" : "Gemini"
                return isWeek ? "\(name) weekly" : "\(name) pool"
            }
            switch window {
            case "5h": return "5-hour window"
            case "month": return "Monthly window"
            default: return isWeek ? "Weekly window" : "\(window) window"
            }
        }()
        guard resetAtMs > 0 else { return "\(prefix) · ready to use" }
        let age = now.timeIntervalSince1970 - Double(resetAtMs) / 1000
        if age < 120 {
            return "\(prefix) · ready to use"
        }
        let d = Date(timeIntervalSince1970: Double(resetAtMs) / 1000)
        let f = DateFormatter()
        f.dateFormat = Calendar.current.isDateInToday(d) ? "HH:mm" : "EEE HH:mm"
        return "\(prefix) · reset \(f.string(from: d))"
    }

    public static func finishedAlert(id: String, source: String, project: String, turnMs: Int64, isPreview: Bool) -> LimitAlert {
        let subtitle = project.isEmpty ? "Ready for your next prompt" : "\(project) · ready for your next prompt"
        return LimitAlert(
            id: id, source: source, title: "\(Agents.name(for: source)) finished",
            subtitle: subtitle, threshold: 0, pct: 0, isPreview: isPreview,
            kind: .finished, badge: turnLength(ms: turnMs), lifetime: 6)
    }

    /// "45s", "2m 14s", "1h 3m"; "done" when the length is unknown.
    public static func turnLength(ms: Int64) -> String {
        let s = Int(ms / 1000)
        if s <= 0 { return "done" }
        if s < 60 { return "\(s)s" }
        if s < 3600 { return "\(s / 60)m \(s % 60)s" }
        return "\(s / 3600)h \((s % 3600) / 60)m"
    }

    /// An agent's name in limit banners: "Claude" (its limits are the
    /// plan's, not just Claude Code's), "Antigravity", "Codex", "Copilot".
    public static func limitAgentName(_ agent: String) -> String {
        agent == "claude" ? "Claude" : Agents.name(for: agent)
    }

    /// A window in banner titles: "5h", "weekly", "monthly", or as sent ("30d").
    public static func windowWord(_ window: String) -> String {
        switch window {
        case "week", "7d": return "weekly"
        case "month": return "monthly"
        default: return window
        }
    }

    /// "5-hour window · resets in 2h 14m", "Gemini weekly · resets Fri".
    public static func limitSubtitle(pool: String?, isWeek: Bool, resetsAt: Int64, now: Date = Date()) -> String {
        limitSubtitle(pool: pool, window: isWeek ? "week" : "5h", resetsAt: resetsAt, now: now)
    }

    /// The subtitle for any window: windows spanning days give the reset's
    /// day ("Monthly · resets Thu"), shorter ones a countdown.
    public static func limitSubtitle(pool: String?, window: String, resetsAt: Int64, now: Date = Date()) -> String {
        let isLong = window == "week" || window == "7d" || window == "month" || window.hasSuffix("d")
        let prefix: String = {
            if let pool {
                let name = pool == "3p" ? "3P" : "Gemini"
                return isLong ? "\(name) weekly" : "\(name) pool"
            }
            switch window {
            case "5h": return "5-hour window"
            case "week", "7d": return "Weekly"
            case "month": return "Monthly"
            default: return "\(window) window"
            }
        }()
        guard resetsAt > 0 else { return prefix }
        if isLong {
            let d = Date(timeIntervalSince1970: Double(resetsAt) / 1000)
            let f = DateFormatter()
            // A weekday is ambiguous past a week out (monthly windows): use the date.
            f.dateFormat =
                Calendar.current.isDateInToday(d)
                ? "HH:mm"
                : d.timeIntervalSince(now) > 6 * 86_400 ? "MMM d" : "EEE"
            return "\(prefix) · resets \(f.string(from: d))"
        }
        let s = max(0, Int(Double(resetsAt) / 1000 - now.timeIntervalSince1970))
        let h = s / 3600
        let m = (s % 3600) / 60
        let rel = h > 0 ? "\(h)h \(m)m" : "\(m)m"
        return "\(prefix) · resets in \(rel)"
    }
}
