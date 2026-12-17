import Foundation

/// What the caption directly beneath each ring shows.
public enum RingDisplayMode: String, Codable, CaseIterable, Equatable, Sendable {
    case percent
    case remaining
    case costAndPercent
    case tokens

    public static let notchOptions: [RingDisplayMode] = [.percent, .remaining, .costAndPercent]

    public func title(currency: CurrencySymbol) -> String {
        switch self {
        case .percent: return "Percent"
        case .remaining: return "% left"
        case .costAndPercent: return "\(currency.symbol) and %"
        case .tokens: return "Tokens"
        }
    }

    public func notchTitle(currency: CurrencySymbol) -> String {
        switch self {
        case .percent: return "% used"
        case .remaining: return "% left"
        case .costAndPercent: return "7d \(currency.symbol)"
        case .tokens: return "Tokens"
        }
    }
}

/// Whether each agent ring renders a single primary arc (5h) or concentric dual
/// arcs (outer = 5h, inner = Weekly).
public enum RingStyleMode: String, Codable, CaseIterable, Equatable, Sendable {
    case single
    case dual

    public var title: String {
        switch self {
        case .single: return "5h only"
        case .dual: return "5h + Weekly"
        }
    }
}

/// Minimum percentage threshold that triggers transient limit-warning banners.
public enum LimitAlertThreshold: String, Codable, CaseIterable, Equatable, Sendable {
    case at80
    case at90
    case off

    public var title: String {
        switch self {
        case .at80: return "80%"
        case .at90: return "90%"
        case .off: return "Off"
        }
    }

    public var minThreshold: Int? {
        switch self {
        case .at80: return 80
        case .at90: return 90
        case .off: return nil
        }
    }
}

/// How the notch rests when no coding agent is actively running.
public enum IdleNotchMode: String, Codable, CaseIterable, Equatable, Sendable {
    case hidden
    case minimal

    public var title: String {
        switch self {
        case .hidden: return "Hidden"
        case .minimal: return "Minimal ear"
        }
    }
}

/// Where the rings and Token costs table pull their numbers from.
public enum UsageDataSource: String, Codable, CaseIterable, Equatable, Sendable {
    case demo
    case manual
    case live

    public var title: String {
        switch self {
        case .demo: return "Demo"
        case .manual: return "Manual"
        case .live: return "Live feed"
        }
    }
}

/// Time window aggregated for each model ring.
public enum UsagePeriod: String, Codable, CaseIterable, Equatable, Sendable {
    case today
    case last7Days
    case last30Days

    public var title: String {
        switch self {
        case .today: return "Today"
        case .last7Days: return "Last 7 days"
        case .last30Days: return "Last 30 days"
        }
    }

    /// Budget multiplier relative to a single day's allowance.
    public var budgetMultiplier: Double {
        switch self {
        case .today: return 1
        case .last7Days: return 7
        case .last30Days: return 30
        }
    }
}

public enum CurrencySymbol: String, Codable, CaseIterable, Equatable, Sendable {
    case usd
    case eur

    public var symbol: String {
        switch self {
        case .usd: return "$"
        case .eur: return "€"
        }
    }

    public var label: String {
        switch self {
        case .usd: return "USD ($)"
        case .eur: return "EUR (€)"
        }
    }
}

public enum ModelProvider: String, Codable, Equatable, Sendable {
    case openai
    case claude
    case gemini
    case copilot
    case opencode
    case jcode
    case other

    public init(raw: String) {
        let low = raw.lowercased()
        if low.contains("claude") || low.contains("anthropic") || low.contains("opus") || low.contains("sonnet")
            || low.contains("haiku") || low.contains("fable")
        {
            self = .claude
        } else if low.contains("openai") || low.contains("gpt") || low.contains("codex") || low.hasPrefix("o1")
            || low.hasPrefix("o3") || low.hasPrefix("o4")
        {
            self = .openai
        } else if low.contains("gemini") || low.contains("antigravity") || low.contains("decider")
            || low.contains("neon") || low.contains("flash")
        {
            self = .gemini
        } else if low.contains("copilot") {
            self = .copilot
        } else if low.contains("opencode") {
            self = .opencode
        } else if low.contains("jcode") {
            self = .jcode
        } else {
            self = .other
        }
    }
}

/// Persisted preferences controlled from the in-notch Settings drawer.
public struct SidebarSettings: Codable, Equatable, Sendable {
    public var ringDisplay: RingDisplayMode = .percent
    public var ringStyle: RingStyleMode = .dual
    public var limitAlertThreshold: LimitAlertThreshold = .at90
    public var idleMode: IdleNotchMode = .hidden
    /// Whether Claude Duet cloud spend ($500 weekly / $75 24h) is folded into
    /// vibe-rpc's token & cost totals (`~/.vibe-rpc/duet-usage.json`).
    public var includeDuetInTokens: Bool = true
    public var dataSource: UsageDataSource = .live
    public var period: UsagePeriod = .today
    public var currency: CurrencySymbol = .usd
    /// Per-model daily budget (in the selected currency's units).
    public var dailyBudgets: [String: Double] = [:]
    /// Per-model manual spend overrides used when `dataSource == .manual`.
    public var manualSpent: [String: Double] = [:]

    public static let defaultDailyBudget: Double = 5.0

    public init(
        ringDisplay: RingDisplayMode = .percent,
        ringStyle: RingStyleMode = .dual,
        limitAlertThreshold: LimitAlertThreshold = .at90,
        idleMode: IdleNotchMode = .hidden,
        includeDuetInTokens: Bool = true,
        dataSource: UsageDataSource = .live,
        period: UsagePeriod = .today,
        currency: CurrencySymbol = .usd,
        dailyBudgets: [String: Double] = [:],
        manualSpent: [String: Double] = [:]
    ) {
        self.ringDisplay = ringDisplay
        self.ringStyle = ringStyle
        self.limitAlertThreshold = limitAlertThreshold
        self.idleMode = idleMode
        self.includeDuetInTokens = includeDuetInTokens
        self.dataSource = dataSource
        self.period = period
        self.currency = currency
        self.dailyBudgets = dailyBudgets
        self.manualSpent = manualSpent
    }

    private enum CodingKeys: String, CodingKey {
        case ringDisplay, ringStyle, limitAlertThreshold, idleMode, includeDuetInTokens
        case dataSource, period, currency, dailyBudgets, manualSpent
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        ringDisplay = try c.decodeIfPresent(RingDisplayMode.self, forKey: .ringDisplay) ?? .percent
        ringStyle = try c.decodeIfPresent(RingStyleMode.self, forKey: .ringStyle) ?? .dual
        limitAlertThreshold = try c.decodeIfPresent(LimitAlertThreshold.self, forKey: .limitAlertThreshold) ?? .at90
        idleMode = try c.decodeIfPresent(IdleNotchMode.self, forKey: .idleMode) ?? .hidden
        includeDuetInTokens = try c.decodeIfPresent(Bool.self, forKey: .includeDuetInTokens) ?? true
        dataSource = try c.decodeIfPresent(UsageDataSource.self, forKey: .dataSource) ?? .live
        period = try c.decodeIfPresent(UsagePeriod.self, forKey: .period) ?? .today
        currency = try c.decodeIfPresent(CurrencySymbol.self, forKey: .currency) ?? .usd
        dailyBudgets = try c.decodeIfPresent([String: Double].self, forKey: .dailyBudgets) ?? [:]
        manualSpent = try c.decodeIfPresent([String: Double].self, forKey: .manualSpent) ?? [:]
    }

    public func dailyBudget(for id: String, fallback: Double = defaultDailyBudget) -> Double {
        let v = dailyBudgets[id] ?? fallback
        return max(0.5, v)
    }

    public func periodBudget(for id: String, fallbackDaily: Double = defaultDailyBudget) -> Double {
        dailyBudget(for: id, fallback: fallbackDaily) * period.budgetMultiplier
    }
}

/// One model entry rendered as a sidebar ring, flyout card, and Token costs row.
public struct ModelRingItem: Equatable, Identifiable, Sendable {
    public var id: String
    public var name: String
    public var provider: ModelProvider
    public var spent: Double
    public var budget: Double
    public var tokens: Int64
    public var inputRate: Double
    public var outputRate: Double
    /// When set (e.g. plan-limit fallback without token cost), drives the ring arc directly.
    public var explicitFraction: Double?
    public var isActive: Bool

    public init(
        id: String, name: String, provider: ModelProvider,
        spent: Double, budget: Double, tokens: Int64,
        inputRate: Double = 0, outputRate: Double = 0,
        explicitFraction: Double? = nil, isActive: Bool = false
    ) {
        self.id = id
        self.name = name
        self.provider = provider
        self.spent = max(0, spent)
        self.budget = max(0.01, budget)
        self.tokens = max(0, tokens)
        self.inputRate = inputRate
        self.outputRate = outputRate
        self.explicitFraction = explicitFraction
        self.isActive = isActive
    }

    public var rawFraction: Double {
        if let explicitFraction { return max(0, explicitFraction) }
        return max(0, spent / max(0.01, budget))
    }

    public var clampedFraction: Double {
        min(1, rawFraction)
    }

    public var usedPct: Int {
        Int((clampedFraction * 100).rounded())
    }

    public var left: Double {
        max(0, budget - spent)
    }

    public func ringCaption(display: RingDisplayMode, currency: CurrencySymbol) -> String {
        switch display {
        case .percent:
            return "\(usedPct)%"
        case .remaining:
            return "\(max(0, 100 - usedPct))%"
        case .costAndPercent:
            return "\(Self.formatCompactMoney(spent, currency: currency))·\(usedPct)%"
        case .tokens:
            return Self.formatTokens(tokens)
        }
    }

    public func formattedSpent(currency: CurrencySymbol) -> String {
        Self.formatMoney(spent, currency: currency)
    }

    public func formattedLeft(currency: CurrencySymbol) -> String {
        Self.formatMoney(left, currency: currency)
    }

    public static func formatMoney(_ amount: Double, currency: CurrencySymbol) -> String {
        let clamped = max(0, amount)
        if clamped >= 1000 {
            return String(format: "%@%.0f", currency.symbol, clamped)
        }
        return String(format: "%@%.2f", currency.symbol, clamped)
    }

    public static func formatCompactMoney(_ amount: Double, currency: CurrencySymbol) -> String {
        let clamped = max(0, amount)
        if clamped >= 100 {
            return String(format: "%@%.0f", currency.symbol, clamped)
        }
        if clamped >= 10 {
            return String(format: "%@%.1f", currency.symbol, clamped)
        }
        return String(format: "%@%.2f", currency.symbol, clamped)
    }

    public static func formatTokens(_ count: Int64) -> String {
        let n = Double(max(0, count))
        if n >= 1_000_000_000 {
            return String(format: "%.1fB", n / 1_000_000_000)
        }
        if n >= 1_000_000 {
            return String(format: "%.1fM", n / 1_000_000)
        }
        if n >= 1_000 {
            return String(format: "%.0fK", n / 1_000)
        }
        return "\(max(0, count))"
    }
}

public struct SidebarTotals: Equatable, Sendable {
    public var spent: Double
    public var left: Double
    public var budget: Double
    public var tokens: Int64
    public var usedPct: Int

    public init(items: [ModelRingItem]) {
        spent = items.reduce(0) { $0 + $1.spent }
        left = items.reduce(0) { $0 + $1.left }
        budget = items.reduce(0) { $0 + $1.budget }
        tokens = items.reduce(0) { $0 + $1.tokens }
        if budget > 0 {
            usedPct = Int((min(1, spent / budget) * 100).rounded())
        } else if !items.isEmpty {
            usedPct = Int((items.reduce(0) { $0 + $1.clampedFraction } / Double(items.count) * 100).rounded())
        } else {
            usedPct = 0
        }
    }
}

/// Builds the ordered list of rings (up to 4, typically 3) for the sidebar.
public enum SidebarModelBuilder {
    public static let maxRings = 4

    public static func items(feed: NotchFeed?, settings: SidebarSettings) -> [ModelRingItem] {
        switch settings.dataSource {
        case .demo:
            return demoItems(settings: settings)
        case .manual:
            return manualItems(feed: feed, settings: settings)
        case .live:
            return liveItems(feed: feed, settings: settings)
        }
    }

    public static func demoItems(settings: SidebarSettings) -> [ModelRingItem] {
        let scale: Double
        let tokenScale: Double
        switch settings.period {
        case .today:
            scale = 1.0
            tokenScale = 1.0
        case .last7Days:
            scale = 5.4
            tokenScale = 5.8
        case .last30Days:
            scale = 21.5
            tokenScale = 23.0
        }
        let specs: [(id: String, name: String, provider: ModelProvider, spent: Double, defaultDaily: Double, tokens: Double, inRate: Double, outRate: Double)] =
            [
                ("gpt-5-3-codex", "GPT-5.3 Codex", .openai, 0.58 * scale, 2.77, 185_000 * tokenScale, 2.00, 12.00),
                ("claude-sonnet-5-5", "Claude Sonnet 5.5", .claude, 2.44 * scale, 3.33, 640_000 * tokenScale, 2.00, 10.00),
                ("gemini-4-neon", "Gemini 4 Neon", .gemini, 2.60 * scale, 4.99, 520_000 * tokenScale, 2.50, 15.00),
            ]
        return specs.map { s in
            let budget = settings.periodBudget(for: s.id, fallbackDaily: s.defaultDaily)
            return ModelRingItem(
                id: s.id,
                name: s.name,
                provider: s.provider,
                spent: s.spent,
                budget: budget,
                tokens: Int64(s.tokens.rounded()),
                inputRate: s.inRate,
                outputRate: s.outRate,
                isActive: s.provider == .claude
            )
        }
    }

    private static func manualItems(feed: NotchFeed?, settings: SidebarSettings) -> [ModelRingItem] {
        let base = liveItems(feed: feed, settings: settings)
        return base.map { item in
            let spent = settings.manualSpent[item.id] ?? item.spent
            let budget = settings.periodBudget(for: item.id, fallbackDaily: settings.dailyBudget(for: item.id))
            return ModelRingItem(
                id: item.id,
                name: item.name,
                provider: item.provider,
                spent: spent,
                budget: budget,
                tokens: item.tokens,
                inputRate: item.inputRate,
                outputRate: item.outputRate,
                explicitFraction: nil,
                isActive: item.isActive
            )
        }
    }

    private static func liveItems(feed: NotchFeed?, settings: SidebarSettings) -> [ModelRingItem] {
        let activeProviders = activeProviderSet(feed: feed)

        if let models = feed?.models, !models.isEmpty {
            let mapped: [ModelRingItem] = models.prefix(maxRings).map { m in
                let prov = ModelProvider(raw: m.provider.isEmpty ? m.id : m.provider)
                let (tokens, cost): (Int64, Double) = {
                    switch settings.period {
                    case .today: return (m.todayTokens, m.todayCost)
                    case .last7Days: return (m.week7dTokens, m.week7dCost)
                    case .last30Days: return (m.month30dTokens, m.month30dCost)
                    }
                }()
                let budget = settings.periodBudget(for: m.id)
                return ModelRingItem(
                    id: m.id,
                    name: m.name.isEmpty ? m.id : m.name,
                    provider: prov,
                    spent: cost,
                    budget: budget,
                    tokens: tokens,
                    inputRate: m.inputRate ?? 0,
                    outputRate: m.outputRate ?? 0,
                    isActive: activeProviders.contains(prov)
                )
            }
            return mapped
        }

        // Fallback when the feed has no per-model transcript breakdown yet:
        // project recorded plan limits (or active/default agents) into rings.
        var out: [ModelRingItem] = []
        var seenProviders: Set<ModelProvider> = []

        if let feed {
            for lim in feed.allLimits where lim.hasPct {
                let prov = ModelProvider(raw: lim.agent)
                if seenProviders.contains(prov) { continue }
                seenProviders.insert(prov)
                let budget = settings.periodBudget(for: lim.id)
                let estimatedSpent = budget * min(1, max(0, lim.pct))
                out.append(
                    ModelRingItem(
                        id: lim.id,
                        name: AlertModel.limitAgentName(lim.agent) + " " + lim.window,
                        provider: prov,
                        spent: estimatedSpent,
                        budget: budget,
                        tokens: 0,
                        explicitFraction: lim.pct,
                        isActive: activeProviders.contains(prov)
                    ))
                if out.count >= maxRings { break }
            }
        }

        // Ensure at least the 3 core agent rings show cleanly when idle/empty.
        let defaults: [(String, String, ModelProvider, Double, Double)] = [
            ("openai-default", "Codex", .openai, 2.00, 12.00),
            ("claude-default", "Claude", .claude, 2.00, 10.00),
            ("gemini-default", "Gemini", .gemini, 2.50, 15.00),
        ]
        for (id, name, prov, inRate, outRate) in defaults where out.count < 3 && !seenProviders.contains(prov) {
            seenProviders.insert(prov)
            out.append(
                ModelRingItem(
                    id: id,
                    name: name,
                    provider: prov,
                    spent: 0,
                    budget: settings.periodBudget(for: id),
                    tokens: 0,
                    inputRate: inRate,
                    outputRate: outRate,
                    isActive: activeProviders.contains(prov)
                ))
        }
        return out
    }

    private static func activeProviderSet(feed: NotchFeed?) -> Set<ModelProvider> {
        guard let feed, !feed.paused else { return [] }
        var out: Set<ModelProvider> = []
        if feed.active {
            out.insert(ModelProvider(raw: feed.model.isEmpty ? feed.source : feed.model))
        }
        for s in feed.running {
            out.insert(ModelProvider(raw: s.source))
        }
        return out
    }
}

// MARK: - Per-Agent Usage Limit Rings (Used This Week)

/// One coding agent ring in the notch (e.g. Claude, Antigravity), carrying all
/// of its recorded usage-limit windows (5h, Weekly, and for Antigravity both
/// Gemini and Third-Party 3P pools).
public struct AgentRingItem: Equatable, Identifiable, Sendable {
    public var id: String  // "claude" | "antigravity" | "codex" | "copilot" | …
    public var name: String  // "Claude" | "Antigravity" | …
    public var shortName: String  // "Claude" | "Agy" | "Codex" | …
    public var provider: ModelProvider
    public var active: Bool
    public var activePool: String?  // Antigravity: "gemini" | "3p"
    public var todayTokens: Int64
    public var todayCost: Double
    public var weekTokens: Int64
    public var weekCost: Double
    public var windows: [NotchFeed.AgentWindow]

    public init(
        id: String, name: String, shortName: String, provider: ModelProvider,
        active: Bool = false, activePool: String? = nil,
        todayTokens: Int64 = 0, todayCost: Double = 0,
        weekTokens: Int64 = 0, weekCost: Double = 0,
        windows: [NotchFeed.AgentWindow] = []
    ) {
        self.id = id
        self.name = name
        self.shortName = shortName
        self.provider = provider
        self.active = active
        self.activePool = activePool
        self.todayTokens = todayTokens
        self.todayCost = todayCost
        self.weekTokens = weekTokens
        self.weekCost = weekCost
        self.windows = windows
    }

    public var hasThirdPartyPool: Bool {
        windows.contains { $0.pool == "3p" }
    }

    /// Windows belonging to a specific pool ("gemini" | "3p"), or all non-pooled windows.
    public func windows(forPool pool: String?) -> [NotchFeed.AgentWindow] {
        guard let pool else { return windows }
        return windows.filter { $0.pool == pool }
    }

    /// Primary fraction (0–1) rendered on the circular ring arc.
    public func primaryFraction(selectedPool: String? = nil) -> Double {
        let pool = selectedPool ?? activePool
        if let pool {
            if let fiveH = windows.first(where: { $0.pool == pool && $0.window == "5h" && $0.hasPct }) {
                return min(1, max(0, fiveH.pct))
            }
            if let anyPool = windows.first(where: { $0.pool == pool && $0.hasPct }) {
                return min(1, max(0, anyPool.pct))
            }
        }
        if let fiveH = windows.first(where: { $0.window == "5h" && $0.hasPct }) {
            return min(1, max(0, fiveH.pct))
        }
        if let first = windows.first(where: \.hasPct) {
            return min(1, max(0, first.pct))
        }
        return 0
    }

    public func primaryPct(selectedPool: String? = nil) -> Int {
        Int((primaryFraction(selectedPool: selectedPool) * 100).rounded())
    }

    public func remainingPct(selectedPool: String? = nil) -> Int {
        max(0, 100 - primaryPct(selectedPool: selectedPool))
    }

    /// Secondary (Weekly / long-horizon) fraction (0–1) for the concentric inner ring.
    public func secondaryFraction(selectedPool: String? = nil) -> Double? {
        let pool = selectedPool ?? activePool
        let scoped: [NotchFeed.AgentWindow] = {
            if let pool {
                let matching = windows.filter { $0.pool == pool && $0.hasPct }
                if !matching.isEmpty { return matching }
            }
            return windows.filter(\.hasPct)
        }()
        guard scoped.count >= 2 else { return nil }
        if let longWin = scoped.first(where: { $0.window == "week" || $0.window == "7d" || $0.isLong }) {
            return min(1, max(0, longWin.pct))
        }
        return min(1, max(0, scoped[1].pct))
    }

    /// Highest usage fraction across this agent's active-pool (or all) windows,
    /// used to escalate ring warning glow when either 5h or Weekly crosses 80%/95%.
    public func maxFraction(selectedPool: String? = nil) -> Double {
        let pool = selectedPool ?? activePool
        let scoped: [NotchFeed.AgentWindow] = {
            if let pool {
                let matching = windows.filter { $0.pool == pool && $0.hasPct }
                if !matching.isEmpty { return matching }
            }
            return windows.filter(\.hasPct)
        }()
        return scoped.map { min(1, max(0, $0.pct)) }.max() ?? 0
    }

    public func ringCaption(display: RingDisplayMode, currency: CurrencySymbol, selectedPool: String? = nil) -> String {
        let pct = primaryPct(selectedPool: selectedPool)
        let cost = weekCost > 0 ? weekCost : todayCost
        let tokens = weekTokens > 0 ? weekTokens : todayTokens
        switch display {
        case .percent:
            if windows.isEmpty { return shortName }
            if let v = windows.first?.value, windows.first?.hasPct == false { return v }
            return "\(pct)%"
        case .remaining:
            if windows.isEmpty { return shortName }
            if let v = windows.first?.value, windows.first?.hasPct == false { return v }
            return "\(remainingPct(selectedPool: selectedPool))%"
        case .costAndPercent:
            if cost > 0 {
                return ModelRingItem.formatCompactMoney(cost, currency: currency)
            }
            if windows.isEmpty { return shortName }
            return "\(pct)%"
        case .tokens:
            return ModelRingItem.formatTokens(tokens)
        }
    }
}

/// Builds the list of agent limit rings for ONLY the agents actually used this
/// week (or currently active), with full limit windows per agent.
public enum AgentLimitBuilder {
    public static func shortName(for agent: String) -> String {
        switch agent {
        case "claude": return "Claude"
        case "antigravity": return "Agy"
        case "codex": return "Codex"
        case "copilot": return "Copilot"
        case "opencode": return "OpenCode"
        case "jcode": return "jcode"
        default: return agent.capitalized
        }
    }

    public static func items(feed: NotchFeed?, settings: SidebarSettings, now: Date = Date()) -> [AgentRingItem] {
        if settings.dataSource == .demo {
            return demoItems(now: now)
        }
        guard let feed else { return [] }

        if let agents = feed.agents, !agents.isEmpty {
            return agents.map { a in
                AgentRingItem(
                    id: a.agent,
                    name: a.name.isEmpty ? AlertModel.limitAgentName(a.agent) : a.name,
                    shortName: shortName(for: a.agent),
                    provider: ModelProvider(raw: a.agent),
                    active: a.active,
                    activePool: a.activePool,
                    todayTokens: a.todayTokens,
                    todayCost: a.todayCost,
                    weekTokens: a.weekTokens,
                    weekCost: a.weekCost,
                    windows: a.windows
                )
            }
        }

        // Backwards-compatible fallback for older daemons that don't emit `agents`:
        // group `allLimits` and active sessions by agent — never invent unused agents.
        var byAgent: [String: AgentRingItem] = [:]
        var order: [String] = []
        func ensure(_ agent: String) {
            guard byAgent[agent] == nil else { return }
            order.append(agent)
            byAgent[agent] = AgentRingItem(
                id: agent,
                name: AlertModel.limitAgentName(agent),
                shortName: shortName(for: agent),
                provider: ModelProvider(raw: agent),
                active: (feed.active && feed.source == agent) || feed.running.contains { $0.source == agent },
                activePool: agent == "antigravity" ? (feed.usage.antigravity.pool ?? "gemini") : nil
            )
        }

        for lim in feed.allLimits {
            ensure(lim.agent)
            let lbl: String = {
                switch lim.window {
                case "week", "7d": return "Weekly"
                case "month": return "Monthly"
                default: return lim.window
                }
            }()
            byAgent[lim.agent]?.windows.append(
                NotchFeed.AgentWindow(
                    id: lim.id, window: lim.window, label: lbl, pool: lim.pool,
                    pct: lim.pct, resetsAt: lim.resetsAt, value: lim.value, noPct: lim.noPct
                ))
        }
        for s in feed.running {
            ensure(s.source)
            byAgent[s.source]?.active = true
        }
        if feed.active, !feed.source.isEmpty {
            ensure(feed.source)
            byAgent[feed.source]?.active = true
        }
        return order.compactMap { byAgent[$0] }
    }

    public static func demoItems(now: Date = Date()) -> [AgentRingItem] {
        let ms = Int64(now.timeIntervalSince1970 * 1000)
        func ahead(_ s: Int64) -> Int64 { ms + s * 1000 }
        return [
            AgentRingItem(
                id: "claude", name: "Claude", shortName: "Claude", provider: .claude,
                active: true, todayTokens: 640_000, todayCost: 2.44, weekTokens: 3_480_000, weekCost: 13.90,
                windows: [
                    NotchFeed.AgentWindow(id: "claude-5h", window: "5h", label: "5h", pct: 0.42, resetsAt: ahead(2 * 3600 + 14 * 60)),
                    NotchFeed.AgentWindow(id: "claude-7d", window: "week", label: "Weekly", pct: 0.31, resetsAt: ahead(3 * 86_400 + 5 * 3600)),
                ]
            ),
            AgentRingItem(
                id: "antigravity", name: "Antigravity", shortName: "Agy", provider: .gemini,
                active: false, activePool: "gemini", todayTokens: 520_000, todayCost: 2.60, weekTokens: 2_900_000, weekCost: 14.10,
                windows: [
                    NotchFeed.AgentWindow(id: "agy-gemini-5h", window: "5h", label: "5h", pool: "gemini", pct: 0.27, resetsAt: ahead(3600 + 38 * 60)),
                    NotchFeed.AgentWindow(id: "agy-gemini-7d", window: "week", label: "Weekly", pool: "gemini", pct: 0.19, resetsAt: ahead(4 * 86_400)),
                    NotchFeed.AgentWindow(id: "agy-3p-5h", window: "5h", label: "5h", pool: "3p", pct: 0.58, resetsAt: ahead(2 * 3600 + 5 * 60)),
                    NotchFeed.AgentWindow(id: "agy-3p-7d", window: "week", label: "Weekly", pool: "3p", pct: 0.34, resetsAt: ahead(4 * 86_400)),
                ]
            ),
        ]
    }

    /// Known total duration of a usage-limit window, used to compute pace ticks.
    public static func windowDuration(for window: String) -> TimeInterval? {
        let w = window.lowercased()
        switch w {
        case "5h": return 5 * 3600
        case "week", "7d": return 7 * 86_400
        case "month", "30d": return 30 * 86_400
        default:
            if w.hasSuffix("h"), let n = Double(w.dropLast()), n > 0 { return n * 3600 }
            if w.hasSuffix("d"), let n = Double(w.dropLast()), n > 0 { return n * 86_400 }
            if w.hasSuffix("m"), let n = Double(w.dropLast()), n > 0 { return n * 60 }
            return nil
        }
    }

    /// Fraction (0–1) of the window's time that has already elapsed before `resetsAt`.
    /// Compare against `window.pct` to see if usage is ahead of or behind pace.
    public static func paceFraction(window: NotchFeed.AgentWindow, now: Date = Date()) -> Double? {
        guard window.hasPct, window.resetsAt > 0, let duration = windowDuration(for: window.window), duration > 0 else {
            return nil
        }
        let resetDate = Date(timeIntervalSince1970: Double(window.resetsAt) / 1000)
        let remaining = resetDate.timeIntervalSince(now)
        guard remaining > 0, remaining < duration else { return nil }
        let elapsed = 1.0 - (remaining / duration)
        return min(0.98, max(0.02, elapsed))
    }

    /// Formats a window's reset timestamp: "2h 14m", "38m", "Fri", or "MMM d".
    public static func resetLabel(resetsAt: Int64, isLong: Bool, now: Date = Date()) -> String {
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
        return h > 0 ? "\(h)h \(m)m" : "\(m)m"
    }
}
