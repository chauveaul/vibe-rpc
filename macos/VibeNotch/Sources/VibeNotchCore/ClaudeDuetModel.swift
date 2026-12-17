import Foundation

/// A single dollar-denominated Claude usage window (Claude Duet weekly/daily
/// promotional credit, or Claude Extra Usage / Usage Credits spend cap).
public struct DollarUsageWindow: Codable, Equatable, Identifiable, Sendable {
    public enum Kind: String, Codable, Equatable, Sendable {
        case duetWeekly
        case duetDaily
        case extraUsage
        case prepaid
    }

    public var id: String
    public var kind: Kind
    public var label: String
    public var window: String  // "week" | "24h" | "month"
    public var usedDollars: Double
    public var limitDollars: Double?
    public var currency: String  // "USD" | "EUR" | "GBP" | ...
    public var resetsAt: Int64  // unix ms, 0 if unknown
    public var explicitPct: Double?  // 0–1 when API sends utilization directly

    public init(
        id: String,
        kind: Kind,
        label: String,
        window: String,
        usedDollars: Double,
        limitDollars: Double? = nil,
        currency: String = "USD",
        resetsAt: Int64 = 0,
        explicitPct: Double? = nil
    ) {
        self.id = id
        self.kind = kind
        self.label = label
        self.window = window
        self.usedDollars = max(0, usedDollars)
        self.limitDollars = limitDollars.flatMap { $0 > 0 ? $0 : nil }
        self.currency = currency.isEmpty ? "USD" : currency.uppercased()
        self.resetsAt = max(0, resetsAt)
        self.explicitPct = explicitPct.map { min(1, max(0, $0)) }
    }

    public var currencySymbol: String {
        switch currency.uppercased() {
        case "EUR": return "€"
        case "GBP": return "£"
        default: return "$"
        }
    }

    public var hasPct: Bool {
        explicitPct != nil || (limitDollars ?? 0) > 0
    }

    public var pct: Double {
        if let explicitPct { return min(1, max(0, explicitPct)) }
        guard let limit = limitDollars, limit > 0 else { return 0 }
        return min(1, max(0, usedDollars / limit))
    }

    public var formattedValue: String {
        let sym = currencySymbol
        let usedStr = Self.compactAmount(usedDollars)
        if let limit = limitDollars, limit > 0 {
            let limStr = Self.compactAmount(limit)
            return "\(sym)\(usedStr)/\(sym)\(limStr)"
        }
        return "\(sym)\(usedStr)"
    }

    public func toAgentWindow() -> NotchFeed.AgentWindow {
        NotchFeed.AgentWindow(
            id: id,
            window: window,
            label: label,
            pool: nil,
            pct: pct,
            resetsAt: resetsAt,
            value: formattedValue,
            noPct: hasPct ? nil : true
        )
    }

    public func toLimit() -> NotchFeed.Limit {
        NotchFeed.Limit(
            id: id,
            agent: "claude",
            window: window,
            label: label,
            pct: pct,
            resetsAt: resetsAt,
            pool: nil,
            value: formattedValue,
            noPct: hasPct ? nil : true
        )
    }

    public static func compactAmount(_ v: Double) -> String {
        let clamped = max(0, v)
        let roundedInt = clamped.rounded()
        if abs(clamped - roundedInt) < 0.005 || clamped >= 100 {
            return String(format: "%.0f", roundedInt)
        }
        if clamped >= 10 {
            let oneDec = (clamped * 10).rounded() / 10
            if abs(oneDec - oneDec.rounded()) < 0.005 {
                return String(format: "%.0f", oneDec)
            }
            return String(format: "%.1f", oneDec)
        }
        return String(format: "%.2f", clamped)
    }
}

/// A live notification emitted by Claude Duet (background task finished,
/// approval needed, or briefing ready).
public struct ClaudeDuetNotification: Equatable, Identifiable, Sendable {
    public var id: String
    public var title: String
    public var body: String
    public var url: String?
    public var receivedAt: Date

    public init(id: String, title: String, body: String, url: String? = nil, receivedAt: Date = Date()) {
        self.id = id
        self.title = title
        self.body = body
        self.url = url
        self.receivedAt = receivedAt
    }

    public func toBanner() -> LimitAlert {
        let trimmedTitle = title.trimmingCharacters(in: .whitespacesAndNewlines)
        let trimmedBody = body.trimmingCharacters(in: .whitespacesAndNewlines)
        return LimitAlert(
            id: "duet-notif-\(id)",
            source: "claude",
            title: trimmedTitle.isEmpty ? "Claude Duet" : trimmedTitle,
            subtitle: trimmedBody.isEmpty ? "Click to open Claude Duet" : trimmedBody,
            threshold: 0,
            pct: 0,
            isPreview: false,
            kind: .duet,
            badge: "Duet",
            lifetime: 12,
            actionURL: url ?? "https://claude.ai/duet"
        )
    }
}

/// Snapshot of Claude account usage fetched from an authenticated `claude.ai`
/// session (including Duet promotional dollar credits and Extra Usage).
public struct ClaudeDuetSnapshot: Codable, Equatable, Sendable {
    public var orgId: String?
    public var orgName: String?
    public var fiveHour: NotchFeed.AgentWindow?
    public var sevenDay: NotchFeed.AgentWindow?
    public var dollarWindows: [DollarUsageWindow]
    public var prepaidBalanceDollars: Double?
    public var updatedAt: Date

    public init(
        orgId: String? = nil,
        orgName: String? = nil,
        fiveHour: NotchFeed.AgentWindow? = nil,
        sevenDay: NotchFeed.AgentWindow? = nil,
        dollarWindows: [DollarUsageWindow] = [],
        prepaidBalanceDollars: Double? = nil,
        updatedAt: Date = Date()
    ) {
        self.orgId = orgId
        self.orgName = orgName
        self.fiveHour = fiveHour
        self.sevenDay = sevenDay
        self.dollarWindows = dollarWindows
        self.prepaidBalanceDollars = prepaidBalanceDollars
        self.updatedAt = updatedAt
    }

    public var isEmpty: Bool {
        fiveHour == nil && sevenDay == nil && dollarWindows.isEmpty && prepaidBalanceDollars == nil
    }

    /// Merges a newer/supplementary snapshot (e.g. overage endpoint + usage page
    /// fallback) into `self`, deduplicating dollar windows by id.
    public mutating func merge(with other: ClaudeDuetSnapshot) {
        if let o = other.orgId, !o.isEmpty { orgId = o }
        if let n = other.orgName, !n.isEmpty { orgName = n }
        if let fh = other.fiveHour { fiveHour = fh }
        if let sd = other.sevenDay { sevenDay = sd }
        if let bal = other.prepaidBalanceDollars { prepaidBalanceDollars = bal }
        for w in other.dollarWindows {
            if let idx = dollarWindows.firstIndex(where: { $0.id == w.id }) {
                dollarWindows[idx] = w
            } else {
                dollarWindows.append(w)
            }
        }
        dollarWindows.sort { lhs, rhs in
            Self.kindRank(lhs.kind) < Self.kindRank(rhs.kind)
        }
        if other.updatedAt > updatedAt { updatedAt = other.updatedAt }
    }

    private static func kindRank(_ kind: DollarUsageWindow.Kind) -> Int {
        switch kind {
        case .duetDaily: return 0
        case .duetWeekly: return 1
        case .extraUsage: return 2
        case .prepaid: return 3
        }
    }

    /// Enriches the agent list with Claude Duet dollar usage windows (and 5h/7d
    /// fallback windows if Claude Code's local statusline hasn't populated them).
    public static func merge(into agents: [AgentRingItem], snapshot: ClaudeDuetSnapshot?) -> [AgentRingItem] {
        guard let snapshot, !snapshot.isEmpty else { return agents }
        var out = agents
        let extraWins = snapshot.dollarWindows.map { $0.toAgentWindow() }

        if let idx = out.firstIndex(where: { $0.id == "claude" }) {
            var item = out[idx]
            if let fh = snapshot.fiveHour, !item.windows.contains(where: { $0.window == "5h" }) {
                item.windows.insert(fh, at: 0)
            }
            if let sd = snapshot.sevenDay, !item.windows.contains(where: { $0.window == "week" || $0.window == "7d" }) {
                let pos = min(1, item.windows.count)
                item.windows.insert(sd, at: pos)
            }
            for w in extraWins {
                if let existing = item.windows.firstIndex(where: { $0.id == w.id }) {
                    item.windows[existing] = w
                } else {
                    item.windows.append(w)
                }
            }
            out[idx] = item
            return out
        }

        // User has Claude Duet usage even if Claude Code wasn't run this week.
        var windows: [NotchFeed.AgentWindow] = []
        if let fh = snapshot.fiveHour { windows.append(fh) }
        if let sd = snapshot.sevenDay { windows.append(sd) }
        windows.append(contentsOf: extraWins)
        guard !windows.isEmpty else { return out }
        let claude = AgentRingItem(
            id: "claude",
            name: "Claude",
            shortName: "Claude",
            provider: .claude,
            active: false,
            windows: windows
        )
        out.insert(claude, at: 0)
        return out
    }

    /// Appends Claude Duet dollar limits to a feed's limits array so `AlertModel`
    /// raises threshold warnings (80%/90%/95%/100%) and reset banners natively.
    public static func mergeLimits(into feed: NotchFeed?, snapshot: ClaudeDuetSnapshot?) -> NotchFeed? {
        guard let snapshot, !snapshot.dollarWindows.isEmpty else { return feed }
        var copy = feed ?? NotchFeed()
        var merged = copy.allLimits
        for w in snapshot.dollarWindows {
            let lim = w.toLimit()
            if let idx = merged.firstIndex(where: { $0.id == lim.id }) {
                merged[idx] = lim
            } else {
                merged.append(lim)
            }
        }
        copy.limits = merged
        return copy
    }
}

/// Daily Claude Duet USD spend ledger shared with `vibe-rpc` via
/// `~/.vibe-rpc/duet-usage.json`. Tracks monotonic per-day USD deltas across
/// polls and rollovers so Duet cloud usage folds cleanly into `vibe-rpc`'s
/// token and cost totals without double counting.
public struct ClaudeDuetLedger: Codable, Equatable, Sendable {
    public struct DayUsage: Codable, Equatable, Sendable {
        public var costUsd: Double
        public init(costUsd: Double) { self.costUsd = max(0, costUsd) }
    }

    public var version: Int = 1
    public var includeInTokens: Bool = true
    public var updatedAt: Int64 = 0  // unix ms
    public var lastWeeklyUsed: Double = 0
    public var lastWeeklyResetsAt: Int64 = 0
    public var lastDailyUsed: Double = 0
    public var lastDailyResetsAt: Int64 = 0
    public var byDay: [String: DayUsage] = [:]

    public init(
        version: Int = 1,
        includeInTokens: Bool = true,
        updatedAt: Int64 = 0,
        lastWeeklyUsed: Double = 0,
        lastWeeklyResetsAt: Int64 = 0,
        lastDailyUsed: Double = 0,
        lastDailyResetsAt: Int64 = 0,
        byDay: [String: DayUsage] = [:]
    ) {
        self.version = version
        self.includeInTokens = includeInTokens
        self.updatedAt = updatedAt
        self.lastWeeklyUsed = lastWeeklyUsed
        self.lastWeeklyResetsAt = lastWeeklyResetsAt
        self.lastDailyUsed = lastDailyUsed
        self.lastDailyResetsAt = lastDailyResetsAt
        self.byDay = byDay
    }

    /// Applies a fresh `ClaudeDuetSnapshot` to the ledger, returning `true` when
    /// any stored value changed (and the file should be written).
    @discardableResult
    public mutating func record(
        snapshot: ClaudeDuetSnapshot,
        includeInTokens: Bool,
        now: Date = Date(),
        calendar: Calendar = .current
    ) -> Bool {
        var changed = false
        if self.includeInTokens != includeInTokens {
            self.includeInTokens = includeInTokens
            changed = true
        }

        let weekly = snapshot.dollarWindows.first { $0.kind == .duetWeekly }
        let daily = snapshot.dollarWindows.first { $0.kind == .duetDaily }
        let extra = snapshot.dollarWindows.first { $0.kind == .extraUsage }

        let primary = weekly ?? daily ?? extra
        guard let primary else {
            if changed { updatedAt = Int64(now.timeIntervalSince1970 * 1000) }
            return changed
        }

        let dayKey = Self.dayKey(for: now, calendar: calendar)
        let driftMs: Int64 = 120_000
        var delta: Double = 0

        if let weekly {
            let newUsed = max(0, weekly.usedDollars)
            let newReset = weekly.resetsAt
            if byDay.isEmpty && lastWeeklyUsed == 0 && lastDailyUsed == 0 {
                // First observation: seed today with daily spend if available, else weekly spend.
                delta = max(0, daily?.usedDollars ?? newUsed)
            } else {
                let rolledByReset =
                    lastWeeklyResetsAt > 0 && newReset > 0 && (newReset - lastWeeklyResetsAt) > driftMs
                if rolledByReset || newUsed + 0.005 < lastWeeklyUsed {
                    delta = newUsed
                } else if newUsed > lastWeeklyUsed + 0.005 {
                    delta = newUsed - lastWeeklyUsed
                }
            }
            if abs(newUsed - lastWeeklyUsed) > 0.004 || abs(newReset - lastWeeklyResetsAt) > driftMs {
                lastWeeklyUsed = newUsed
                lastWeeklyResetsAt = newReset
                changed = true
            }
            if let daily {
                lastDailyUsed = max(0, daily.usedDollars)
                lastDailyResetsAt = daily.resetsAt
            }
        } else {
            let newUsed = max(0, primary.usedDollars)
            let newReset = primary.resetsAt
            if byDay.isEmpty && lastDailyUsed == 0 {
                delta = newUsed
            } else {
                let rolledByReset =
                    lastDailyResetsAt > 0 && newReset > 0 && (newReset - lastDailyResetsAt) > driftMs
                if rolledByReset || newUsed + 0.005 < lastDailyUsed {
                    delta = newUsed
                } else if newUsed > lastDailyUsed + 0.005 {
                    delta = newUsed - lastDailyUsed
                }
            }
            if abs(newUsed - lastDailyUsed) > 0.004 || abs(newReset - lastDailyResetsAt) > driftMs {
                lastDailyUsed = newUsed
                lastDailyResetsAt = newReset
                changed = true
            }
        }

        if delta > 0.004 {
            let prev = byDay[dayKey]?.costUsd ?? 0
            let next = ((prev + delta) * 100).rounded() / 100
            byDay[dayKey] = DayUsage(costUsd: next)
            changed = true
        }

        if changed {
            updatedAt = Int64(now.timeIntervalSince1970 * 1000)
        }
        return changed
    }

    public static func dayKey(for date: Date, calendar: Calendar = .current) -> String {
        let comps = calendar.dateComponents([.year, .month, .day], from: date)
        return String(format: "%04d-%02d-%02d", comps.year ?? 1970, comps.month ?? 1, comps.day ?? 1)
    }
}

/// Pure parsers for `claude.ai` authenticated JSON responses and rendered usage
/// page fallbacks. Extracts only numeric quota/spend metrics — never prompts or
/// conversation content.
public enum ClaudeDuetParser {
    /// Parses `GET /api/organizations/{orgId}/usage` (and compatible `/api/oauth/usage`).
    public static func parseUsageJSON(_ data: Data, now: Date = Date()) -> ClaudeDuetSnapshot? {
        guard let obj = try? JSONSerialization.jsonObject(with: data) as? [String: Any] else {
            return nil
        }
        var snap = ClaudeDuetSnapshot(updatedAt: now)

        if let fh = obj["five_hour"] as? [String: Any], let util = doubleVal(fh["utilization"]) {
            snap.fiveHour = NotchFeed.AgentWindow(
                id: "claude-5h",
                window: "5h",
                label: "5h",
                pct: normalizedPct(util),
                resetsAt: parseISO8601Ms(fh["resets_at"])
            )
        }
        if let sd = obj["seven_day"] as? [String: Any], let util = doubleVal(sd["utilization"]) {
            snap.sevenDay = NotchFeed.AgentWindow(
                id: "claude-7d",
                window: "week",
                label: "Weekly",
                pct: normalizedPct(util),
                resetsAt: parseISO8601Ms(sd["resets_at"])
            )
        }

        // Extra usage / Usage credits (cents in Anthropic API)
        if let extra = obj["extra_usage"] as? [String: Any] {
            if let win = parseDollarDict(
                extra,
                id: "claude-extra-usage",
                kind: .extraUsage,
                label: "Extra",
                window: "month",
                requireEnabled: true
            ) {
                snap.dollarWindows.append(win)
            }
        }

        // Dynamic scan (top-level & 1-level nested) for any Duet / promotional / spend credit objects
        collectDollarObjects(from: obj, prefix: "", into: &snap.dollarWindows)

        return snap.isEmpty ? nil : snap
    }

    private static func collectDollarObjects(
        from dict: [String: Any],
        prefix: String,
        into out: inout [DollarUsageWindow]
    ) {
        for (rawKey, rawVal) in dict {
            let key = rawKey.lowercased()
            if key == "five_hour" || key == "seven_day" || key == "seven_day_opus" || key == "seven_day_sonnet"
                || key == "extra_usage"
            {
                continue
            }
            let fullKey = prefix.isEmpty ? key : "\(prefix)_\(key)"
            if let arr = rawVal as? [[String: Any]],
                fullKey.contains("duet") || fullKey.contains("promo") || fullKey.contains("credit")
                    || fullKey.contains("spend") || fullKey.contains("limit")
            {
                for item in arr {
                    let subName = ((item["name"] as? String) ?? (item["type"] as? String) ?? (item["id"] as? String) ?? "").lowercased()
                    let combined = "\(fullKey)_\(subName)"
                    let isDaily = combined.contains("day") || combined.contains("daily") || combined.contains("24h")
                    let kind: DollarUsageWindow.Kind = isDaily ? .duetDaily : .duetWeekly
                    let id = isDaily ? "claude-duet-24h" : "claude-duet-7d"
                    let label = isDaily ? "Duet 24h" : "Duet 7d"
                    let window = isDaily ? "24h" : "week"
                    if let win = parseDollarDict(item, id: id, kind: kind, label: label, window: window, requireEnabled: false) {
                        if let idx = out.firstIndex(where: { $0.id == win.id }) {
                            out[idx] = win
                        } else {
                            out.append(win)
                        }
                    }
                }
                continue
            }
            if let sub = rawVal as? [String: Any] {
                if fullKey.contains("duet") || fullKey.contains("promo") || fullKey.contains("credit")
                    || fullKey.contains("overage") || fullKey.contains("spend")
                {
                    let isDaily = fullKey.contains("day") || fullKey.contains("daily") || fullKey.contains("24h")
                    let isExtra = !fullKey.contains("duet") && (fullKey.contains("overage") || fullKey.contains("extra"))
                    let kind: DollarUsageWindow.Kind = isExtra ? .extraUsage : (isDaily ? .duetDaily : .duetWeekly)
                    let id = isExtra ? "claude-extra-usage" : (isDaily ? "claude-duet-24h" : "claude-duet-7d")
                    let label = isExtra ? "Extra" : (isDaily ? "Duet 24h" : "Duet 7d")
                    let window = isExtra ? "month" : (isDaily ? "24h" : "week")
                    if let win = parseDollarDict(
                        sub, id: id, kind: kind, label: label, window: window, requireEnabled: isExtra)
                    {
                        if let idx = out.firstIndex(where: { $0.id == win.id }) {
                            out[idx] = win
                        } else {
                            out.append(win)
                        }
                        continue
                    }
                }
                if prefix.isEmpty {
                    collectDollarObjects(from: sub, prefix: fullKey, into: &out)
                }
            }
        }
    }

    /// Parses `GET /api/organizations/{orgId}/overage_spend_limit`.
    public static func parseOverageJSON(_ data: Data, now: Date = Date()) -> DollarUsageWindow? {
        guard let obj = try? JSONSerialization.jsonObject(with: data) as? [String: Any] else {
            return nil
        }
        return parseDollarDict(
            obj,
            id: "claude-extra-usage",
            kind: .extraUsage,
            label: "Extra",
            window: "month",
            requireEnabled: true
        )
    }

    /// Parses `GET /api/organizations/{orgId}/prepaid/credits`.
    public static func parsePrepaidJSON(_ data: Data) -> Double? {
        guard let obj = try? JSONSerialization.jsonObject(with: data) as? [String: Any] else {
            return nil
        }
        if let cents = doubleVal(obj["amount"]) ?? doubleVal(obj["balance"]) ?? doubleVal(obj["remaining_credits"]) {
            return max(0, cents / 100.0)
        }
        return nil
    }

    /// Fallback parser for rendered text on `https://claude.ai/settings/usage`.
    /// Captures dollar-denominated Duet ($500/wk, $75/day) and Extra Usage lines
    /// even when rendered via React Server Components or new internal routes.
    public static func parseRenderedUsageText(_ text: String, now: Date = Date()) -> [DollarUsageWindow] {
        let lines =
            text
            .components(separatedBy: .newlines)
            .map { $0.trimmingCharacters(in: .whitespacesAndNewlines) }
            .filter { !$0.isEmpty }

        var found: [DollarUsageWindow] = []
        var section: DollarUsageWindow.Kind?

        for (idx, line) in lines.enumerated() {
            let low = line.lowercased()
            if low.contains("duet") {
                if low.contains("daily") || low.contains("24") || low.contains("today") {
                    section = .duetDaily
                } else {
                    section = .duetWeekly
                }
            } else if low.contains("extra usage") || low.contains("usage credits") || low.contains("overage") {
                section = .extraUsage
            } else if low.contains("daily") && section == .duetWeekly {
                section = .duetDaily
            } else if low.contains("weekly") && section == .duetDaily {
                section = .duetWeekly
            }

            // Only inspect lines that actually contain a currency symbol so a
            // preceding line never reaches forward into the next section.
            guard line.contains("$") || line.contains("€") || line.contains("£") else { continue }
            // Try same-line pair first ("$42.50 / $500"), then 2-3 line split ("$42.50 spent\n$500 limit" or "$42.50\n/\n$500")
            let pair: (used: Double, limit: Double, currency: String)? = {
                if let p = extractDollarPair(from: line) { return p }
                let joined2 = lines[idx...min(lines.count - 1, idx + 2)].joined(separator: " ")
                if let p = extractDollarPair(from: joined2) { return p }
                return extractSplitDollarAmounts(from: lines, startingAt: idx)
            }()
            guard let pair else { continue }
            let headingContext = lines[max(0, idx - 2)...idx].joined(separator: " ").lowercased()
            let resetContext = lines[max(0, idx - 2)...min(lines.count - 1, idx + 1)].joined(separator: " ")
            let kind: DollarUsageWindow.Kind = {
                if abs(pair.limit - 500.0) < 0.01 { return .duetWeekly }
                if abs(pair.limit - 75.0) < 0.01 { return .duetDaily }
                if headingContext.contains("24-hour") || headingContext.contains("24h") || headingContext.contains("daily") {
                    return .duetDaily
                }
                if headingContext.contains("duet") || headingContext.contains("promotional")
                    || section == .duetWeekly || section == .duetDaily
                {
                    return section == .duetDaily ? .duetDaily : .duetWeekly
                }
                if let section { return section }
                return .extraUsage
            }()

            let (id, label, window): (String, String, String) = {
                switch kind {
                case .duetDaily: return ("claude-duet-24h", "Duet 24h", "24h")
                case .duetWeekly: return ("claude-duet-7d", "Duet 7d", "week")
                case .extraUsage: return ("claude-extra-usage", "Extra", "month")
                case .prepaid: return ("claude-prepaid", "Credits", "month")
                }
            }()

            let resetsAt = extractResetTimestampMs(from: resetContext, now: now)
            let item = DollarUsageWindow(
                id: id,
                kind: kind,
                label: label,
                window: window,
                usedDollars: pair.used,
                limitDollars: pair.limit,
                currency: pair.currency,
                resetsAt: resetsAt
            )
            if let existing = found.firstIndex(where: { $0.id == id }) {
                found[existing] = item
            } else {
                found.append(item)
            }
        }
        return found
    }

    /// Sanitizes an incoming browser Notification from `claude.ai`.
    public static func sanitizeNotification(
        title: String,
        body: String,
        url: String?,
        now: Date = Date()
    ) -> ClaudeDuetNotification? {
        let t = String(title.trimmingCharacters(in: .whitespacesAndNewlines).prefix(80))
        let b = String(body.trimmingCharacters(in: .whitespacesAndNewlines).prefix(140))
        guard !t.isEmpty || !b.isEmpty else { return nil }
        let safeURL: String? = {
            guard let url, let parsed = URL(string: url),
                let host = parsed.host?.lowercased(),
                host == "claude.ai" || host.hasSuffix(".claude.ai")
            else { return nil }
            return url
        }()
        let bucket = Int64(now.timeIntervalSince1970) / 5
        let id = "\(t.lowercased())|\(b.lowercased())|\(bucket)"
        return ClaudeDuetNotification(id: id, title: t, body: b, url: safeURL, receivedAt: now)
    }

    // MARK: Helpers

    private static func parseDollarDict(
        _ dict: [String: Any],
        id: String,
        kind: DollarUsageWindow.Kind,
        label: String,
        window: String,
        requireEnabled: Bool
    ) -> DollarUsageWindow? {
        if requireEnabled, let enabled = dict["is_enabled"] as? Bool, !enabled {
            return nil
        }
        let usedCents =
            doubleVal(dict["used_credits"])
            ?? doubleVal(dict["used_cents"])
            ?? doubleVal(dict["spent_cents"])
            ?? doubleVal(dict["used"])
        let limitCents =
            doubleVal(dict["monthly_limit"])
            ?? doubleVal(dict["monthly_credit_limit"])
            ?? doubleVal(dict["weekly_limit"])
            ?? doubleVal(dict["daily_limit"])
            ?? doubleVal(dict["credit_limit"])
            ?? doubleVal(dict["limit_cents"])
            ?? doubleVal(dict["limit"])
        let utilRaw = doubleVal(dict["utilization"])

        guard usedCents != nil || limitCents != nil || utilRaw != nil else { return nil }

        // Anthropic's usage/overage APIs return minor currency units (cents).
        // If a dollar-named key (e.g. `used_dollars`) appears, keep as dollars.
        let usedDollars: Double = {
            if let d = doubleVal(dict["used_dollars"]) { return d }
            return (usedCents ?? 0) / 100.0
        }()
        let limitDollars: Double? = {
            if let d = doubleVal(dict["limit_dollars"]) { return d > 0 ? d : nil }
            guard let lc = limitCents, lc > 0 else { return nil }
            return lc / 100.0
        }()
        let currency = (dict["currency"] as? String) ?? "USD"
        let resetsAt =
            parseISO8601Ms(dict["resets_at"])
                != 0
            ? parseISO8601Ms(dict["resets_at"])
            : parseISO8601Ms(dict["reset_at"] ?? dict["period_end"])

        return DollarUsageWindow(
            id: id,
            kind: kind,
            label: label,
            window: window,
            usedDollars: usedDollars,
            limitDollars: limitDollars,
            currency: currency,
            resetsAt: resetsAt,
            explicitPct: utilRaw.map { normalizedPct($0) }
        )
    }

    private static func normalizedPct(_ raw: Double) -> Double {
        let frac = raw > 1.0 ? (raw / 100.0) : raw
        return min(1, max(0, frac))
    }

    private static func doubleVal(_ raw: Any?) -> Double? {
        if let n = raw as? Double { return n }
        if let n = raw as? Int { return Double(n) }
        if let n = raw as? NSNumber { return n.doubleValue }
        if let s = raw as? String, let d = Double(s) { return d }
        return nil
    }

    private static func parseISO8601Ms(_ raw: Any?) -> Int64 {
        if let n = raw as? Int64 { return n > 10_000_000_000 ? n : n * 1000 }
        if let n = raw as? Double { return Int64(n > 10_000_000_000 ? n : n * 1000) }
        guard let s = raw as? String, !s.isEmpty else { return 0 }
        let f1 = ISO8601DateFormatter()
        f1.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
        if let d = f1.date(from: s) { return Int64(d.timeIntervalSince1970 * 1000) }
        let f2 = ISO8601DateFormatter()
        f2.formatOptions = [.withInternetDateTime]
        if let d = f2.date(from: s) { return Int64(d.timeIntervalSince1970 * 1000) }
        return 0
    }

    private static func extractDollarPair(from line: String) -> (used: Double, limit: Double, currency: String)? {
        // Matches "$42.50 / $500", "$18.20 of $75.00", "$457.50 left of $500", "€12 / €100"
        let pattern =
            #"([$€£])\s*([0-9,]+(?:\.[0-9]{1,2})?)\s*(?:(spent|used|remaining|left)\s*)?(?:/|of|out of)\s*([$€£])?\s*([0-9,]+(?:\.[0-9]{1,2})?)"#
        guard let regex = try? NSRegularExpression(pattern: pattern, options: [.caseInsensitive]) else { return nil }
        let range = NSRange(line.startIndex..., in: line)
        guard let m = regex.firstMatch(in: line, range: range),
            let rSym = Range(m.range(at: 1), in: line),
            let rFirst = Range(m.range(at: 2), in: line),
            let rLimit = Range(m.range(at: 5), in: line)
        else { return nil }
        let firstStr = line[rFirst].replacingOccurrences(of: ",", with: "")
        let limStr = line[rLimit].replacingOccurrences(of: ",", with: "")
        guard let first = Double(firstStr), let limit = Double(limStr), limit > 0 else { return nil }
        let qualifier = Range(m.range(at: 3), in: line).map { line[$0].lowercased() } ?? ""
        let used = (qualifier == "remaining" || qualifier == "left") ? max(0, limit - first) : first
        let sym = String(line[rSym])
        let currency = sym == "€" ? "EUR" : (sym == "£" ? "GBP" : "USD")
        return (used, limit, currency)
    }

    /// Handles UI cards where spend and cap render on adjacent lines, e.g.:
    /// "$42.50 spent" / "$500.00 weekly limit" or "$457.50 remaining" / "$500 limit".
    private static func extractSplitDollarAmounts(
        from lines: [String], startingAt idx: Int
    ) -> (used: Double, limit: Double, currency: String)? {
        let singlePat = #"([$€£])\s*([0-9,]+(?:\.[0-9]{1,2})?)"#
        guard let regex = try? NSRegularExpression(pattern: singlePat) else { return nil }
        let firstLine = lines[idx]
        let low1 = firstLine.lowercased()
        guard low1.contains("spent") || low1.contains("used") || low1.contains("remaining") || low1.contains("left") else {
            return nil
        }
        guard let m1 = regex.firstMatch(in: firstLine, range: NSRange(firstLine.startIndex..., in: firstLine)),
            let rSym = Range(m1.range(at: 1), in: firstLine),
            let rAmt1 = Range(m1.range(at: 2), in: firstLine),
            let amt1 = Double(firstLine[rAmt1].replacingOccurrences(of: ",", with: ""))
        else { return nil }

        for j in (idx + 1)...min(lines.count - 1, idx + 3) {
            let l2 = lines[j]
            let low2 = l2.lowercased()
            guard
                low2.contains("limit") || low2.contains("cap") || low2.contains("budget") || low2.contains("weekly")
                    || low2.contains("daily") || low2.contains("monthly")
            else { continue }
            guard let m2 = regex.firstMatch(in: l2, range: NSRange(l2.startIndex..., in: l2)),
                let rAmt2 = Range(m2.range(at: 2), in: l2),
                let limit = Double(l2[rAmt2].replacingOccurrences(of: ",", with: "")),
                limit > 0
            else { continue }
            let isRemaining = low1.contains("remaining") || low1.contains("left")
            let used = isRemaining ? max(0, limit - amt1) : amt1
            let sym = String(firstLine[rSym])
            let currency = sym == "€" ? "EUR" : (sym == "£" ? "GBP" : "USD")
            return (used, limit, currency)
        }
        return nil
    }

    private static func extractResetTimestampMs(from text: String, now: Date) -> Int64 {
        // 1) Relative format: "Resets in 2h 14m", "Resets in 4d 5h", "Resets in 38m"
        let rel = extractRelativeResetMs(from: text.lowercased(), now: now)
        if rel > 0 { return rel }

        // 2) Weekday + clock format from claude.ai/settings/usage:
        //    "Resets Mon 1:00 AM", "Resets Fri 1:58 AM", "Resets Monday 1:00 AM"
        let wdPattern =
            #"resets?\s+(?:on\s+)?(sun(?:day)?|mon(?:day)?|tue(?:s(?:day)?)?|wed(?:nesday)?|thu(?:r(?:s(?:day)?)?)?|fri(?:day)?|sat(?:urday)?)\s+(?:at\s+)?(\d{1,2})(?::(\d{2}))?\s*(am|pm)?"#
        if let regex = try? NSRegularExpression(pattern: wdPattern, options: [.caseInsensitive]),
            let m = regex.firstMatch(in: text, range: NSRange(text.startIndex..., in: text)),
            let rDay = Range(m.range(at: 1), in: text),
            let rHour = Range(m.range(at: 2), in: text),
            let weekday = weekdayNumber(String(text[rDay])),
            let rawHour = Int(text[rHour])
        {
            let minute = Range(m.range(at: 3), in: text).flatMap { Int(text[$0]) } ?? 0
            let ampm = Range(m.range(at: 4), in: text).map { text[$0].lowercased() }
            let hour24 = to24Hour(rawHour, ampm: ampm)
            if let nextDate = nextOccurrence(weekday: weekday, hour: hour24, minute: minute, after: now) {
                return Int64(nextDate.timeIntervalSince1970 * 1000)
            }
        }

        // 3) Clock-only format: "Resets at 8:40 AM"
        let clockPattern = #"resets?\s+at\s+(\d{1,2})(?::(\d{2}))?\s*(am|pm)?"#
        if let regex = try? NSRegularExpression(pattern: clockPattern, options: [.caseInsensitive]),
            let m = regex.firstMatch(in: text, range: NSRange(text.startIndex..., in: text)),
            let rHour = Range(m.range(at: 1), in: text),
            let rawHour = Int(text[rHour])
        {
            let minute = Range(m.range(at: 2), in: text).flatMap { Int(text[$0]) } ?? 0
            let ampm = Range(m.range(at: 3), in: text).map { text[$0].lowercased() }
            let hour24 = to24Hour(rawHour, ampm: ampm)
            if let nextDate = nextOccurrence(weekday: nil, hour: hour24, minute: minute, after: now) {
                return Int64(nextDate.timeIntervalSince1970 * 1000)
            }
        }

        return 0
    }

    private static func weekdayNumber(_ raw: String) -> Int? {
        switch raw.lowercased().prefix(3) {
        case "sun": return 1
        case "mon": return 2
        case "tue": return 3
        case "wed": return 4
        case "thu": return 5
        case "fri": return 6
        case "sat": return 7
        default: return nil
        }
    }

    private static func to24Hour(_ hour: Int, ampm: String?) -> Int {
        guard let ampm else { return max(0, min(23, hour)) }
        if ampm == "am" { return hour == 12 ? 0 : hour }
        return hour == 12 ? 12 : min(23, hour + 12)
    }

    private static func nextOccurrence(weekday: Int?, hour: Int, minute: Int, after now: Date) -> Date? {
        let cal = Calendar.current
        var comps = DateComponents()
        comps.hour = hour
        comps.minute = minute
        comps.second = 0
        if let weekday { comps.weekday = weekday }
        return cal.nextDate(after: now, matching: comps, matchingPolicy: .nextTime)
    }

    private static func extractRelativeResetMs(from text: String, now: Date) -> Int64 {
        // Matches "resets in 2h 14m", "resets in 4d 5h", "resets in 38m"
        let pattern = #"resets?\s+in\s+(?:(\d+)\s*d(?:ays?)?\s*)?(?:(\d+)\s*h(?:r|rs|ours?)?\s*)?(?:(\d+)\s*m(?:in|ins|inutes?)?)?"#
        guard let regex = try? NSRegularExpression(pattern: pattern, options: [.caseInsensitive]) else { return 0 }
        let range = NSRange(text.startIndex..., in: text)
        guard let m = regex.firstMatch(in: text, range: range) else { return 0 }
        func intGroup(_ i: Int) -> Int {
            guard let r = Range(m.range(at: i), in: text) else { return 0 }
            return Int(text[r]) ?? 0
        }
        let secs = intGroup(1) * 86_400 + intGroup(2) * 3600 + intGroup(3) * 60
        guard secs > 0 else { return 0 }
        return Int64((now.timeIntervalSince1970 + Double(secs)) * 1000)
    }
}
