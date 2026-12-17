import Foundation

// Mirrors server.NotchFeed in the Go code (internal/server/notchfeed.go).
//
// The types are public so the app and the tests (golden JSON fixtures) can
// both decode them. The explicit public initializers exist because Swift only
// synthesizes memberwise initializers at internal access.
public struct NotchFeed: Decodable, Equatable {
    public var version: String = ""
    public var enabled: Bool = true
    public var daemonUp: Bool = false
    public var paused: Bool = false
    public var pausedUntil: Int64?
    /// VibeNotch palette: "auto" (noren's when set up) | "mono". Optional for older vibe-rpc.
    public var theme: String?
    /// The screen to use: "builtin" | "main" | "focused" (makiwm's focused
    /// output). Optional for older vibe-rpc, which means "builtin".
    public var display: String?
    /// Hold "finished" and "limit reset" banners while a macOS Focus is on.
    /// Optional for older vibe-rpc, which means on.
    public var quietDuringFocus: Bool?

    public var status: String = "stale"
    public var statusLabel: String = ""
    public var active: Bool = false
    public var appName: String = "vibe-rpc"
    public var details: String = ""
    public var state: String = ""
    public var source: String = "antigravity"
    public var model: String = ""
    public var project: String = ""
    public var hostApp: String?
    public var hostAppPid: Int32?
    public var sessionStart: Int64?
    public var gifPath: String?
    public var gifUrl: String?
    public var antigravity: Bool = false
    public var claude: Bool = false

    public var today: Today = Today()
    public var running: [Session] = []
    public var usage: Usage = Usage()
    /// Every recorded usage-limit window, one per agent and window (Codex,
    /// Copilot, … as well as Claude and Antigravity). Optional: an older
    /// vibe-rpc only sends `usage`; read `allLimits`, which covers both.
    public var limits: [Limit]?
    /// Per-model token usage and estimated spend across today, 7d and 30d.
    public var models: [ModelUsage]?
    /// Agents used this week (or active now) with all of their recorded limit windows.
    public var agents: [AgentUsage]?
    public var attention: [Attention] = []
    /// Turns an agent just finished (optional so an older vibe-rpc still decodes).
    public var finished: [Finished]?
    /// Usage-limit windows that reset after non-zero usage (optional for backwards compat).
    public var limitResets: [LimitReset]?

    public init() {}

    public struct Attention: Decodable, Equatable, Identifiable {
        public var id: String
        public var source: String
        public var project: String
        public var kind: String  // permission | question
        public var text: String
        public var since: Int64  // unix ms
        public var hostApp: String?
        public var hostAppPid: Int32?
        /// Set when the agent's hook is waiting for an Allow / Deny from the
        /// notch (opt-in). Optional so an older vibe-rpc still decodes.
        public var decidable: Bool?
        public var requestId: String?
        /// Exactly what the agent asked for: the tool, and its command, file
        /// or input.
        public var tool: String?
        public var detail: String?
        public var decideBy: Int64?  // unix ms

        public init(
            id: String, source: String, project: String, kind: String, text: String, since: Int64,
            hostApp: String? = nil, hostAppPid: Int32? = nil,
            decidable: Bool? = nil, requestId: String? = nil, tool: String? = nil,
            detail: String? = nil, decideBy: Int64? = nil
        ) {
            self.id = id
            self.source = source
            self.project = project
            self.kind = kind
            self.text = text
            self.since = since
            self.hostApp = hostApp
            self.hostAppPid = hostAppPid
            self.decidable = decidable
            self.requestId = requestId
            self.tool = tool
            self.detail = detail
            self.decideBy = decideBy
        }

        /// Characters of `detail` per line in the row's monospaced box.
        public static let detailLineChars = 44
        /// The most detail lines a decision row can show in full.
        public static let maxDetailLines = 6

        /// Lines `detail` takes when wrapped in the row.
        public var detailLines: Int {
            guard let detail, !detail.isEmpty else { return 0 }
            return detail.split(separator: "\n", omittingEmptySubsequences: false)
                .map { max(1, ($0.count + Self.detailLineChars - 1) / Self.detailLineChars) }
                .reduce(0, +)
        }

        /// Whether this row shows Allow once / Deny. Only for a well-formed
        /// request whose command fits in the row in full: nobody should
        /// approve text they can't see. Everything else keeps Jump.
        public var canDecide: Bool {
            guard decidable == true, kind == "permission", let id = requestId,
                id.count == 26, id.allSatisfy({ ("a"..."z").contains($0) || ("2"..."7").contains($0) })
            else { return false }
            return detailLines <= Self.maxDetailLines
        }

        /// Alert slots (NotchMode.alertRowHeight each) this row needs: one
        /// for a plain alert; a decision row adds room for the command and
        /// the buttons.
        public var slots: Int {
            guard canDecide else { return 1 }
            return detailLines <= 2 ? 2 : 3
        }
    }

    public struct Finished: Decodable, Equatable, Identifiable {
        public var id: String
        public var source: String
        public var project: String
        public var at: Int64  // unix ms
        public var turnMs: Int64  // 0 when unknown
        public var hostApp: String?
        public var hostAppPid: Int32?

        public init(
            id: String, source: String, project: String, at: Int64, turnMs: Int64,
            hostApp: String? = nil, hostAppPid: Int32? = nil
        ) {
            self.id = id
            self.source = source
            self.project = project
            self.at = at
            self.turnMs = turnMs
            self.hostApp = hostApp
            self.hostAppPid = hostAppPid
        }
    }

    public struct LimitReset: Decodable, Equatable, Identifiable {
        public var id: String
        public var source: String  // "claude" | "antigravity"
        public var pool: String?  // "gemini" | "3p" (antigravity only)
        public var window: String  // "5h" | "7d"
        public var resetAt: Int64  // unix ms
        public var prevPct: Int?

        public init(id: String, source: String, pool: String? = nil, window: String, resetAt: Int64, prevPct: Int? = nil) {
            self.id = id
            self.source = source
            self.pool = pool
            self.window = window
            self.resetAt = resetAt
            self.prevPct = prevPct
        }
    }

    /// One usage-limit window of one agent (server.notchLimit in Go).
    public struct Limit: Decodable, Equatable, Identifiable {
        /// Stable per window ("claude-5h", "agy-gemini-7d", "codex-week",
        /// "copilot-month"): alert tiers and resets are keyed on it.
        public var id: String
        public var agent: String
        /// "5h" | "week" | "month", or a length like "30d"
        public var window: String
        /// Short row label, e.g. "Claude 5h", "Copilot mo"
        public var label: String
        public var pct: Double  // 0–1
        public var resetsAt: Int64  // unix ms, 0 when unknown
        public var pool: String?  // Antigravity's "gemini" | "3p"
        /// Replaces the "42%" text when set, e.g. "37/300".
        public var value: String?
        /// A count without a known limit: show `value`, no bar, no alerts.
        public var noPct: Bool?

        public init(
            id: String, agent: String, window: String, label: String, pct: Double, resetsAt: Int64,
            pool: String? = nil, value: String? = nil, noPct: Bool? = nil
        ) {
            self.id = id
            self.agent = agent
            self.window = window
            self.label = label
            self.pct = pct
            self.resetsAt = resetsAt
            self.pool = pool
            self.value = value
            self.noPct = noPct
        }

        public var hasPct: Bool { noPct != true }
        /// Whether the window spans days, so its reset reads as a date.
        public var isLong: Bool { window == "week" || window == "month" || window.hasSuffix("d") }
    }

    /// The feed's limits list, or for an older vibe-rpc without one, the
    /// same entries rebuilt from `usage`.
    public var allLimits: [Limit] {
        if let limits { return limits }
        var out: [Limit] = []
        func add(_ id: String, _ agent: String, _ window: String, _ label: String, _ pool: String?, _ w: Usage.Window?) {
            guard let w else { return }
            out.append(Limit(id: id, agent: agent, window: window, label: label, pct: w.pct, resetsAt: w.resetsAt, pool: pool))
        }
        if usage.claude.source == "statusline" {
            add("claude-5h", "claude", "5h", "Claude 5h", nil, usage.claude.session)
            add("claude-7d", "claude", "week", "Claude 7d", nil, usage.claude.week)
        }
        if usage.antigravity.source == "statusline" {
            let pool = (usage.antigravity.pool?.isEmpty == false) ? usage.antigravity.pool! : "gemini"
            add("agy-\(pool)-5h", "antigravity", "5h", "Agy 5h", pool, usage.antigravity.session)
            add("agy-\(pool)-7d", "antigravity", "week", "Agy 7d", pool, usage.antigravity.week)
        }
        return out
    }

    public struct Usage: Decodable, Equatable {
        public var claude: Claude = Claude()
        public var antigravity: Agy = Agy()

        public init() {}

        public struct Claude: Decodable, Equatable {
            /// statusline | waiting | setup | other
            public var source: String = "setup"
            public var session: Window?
            public var week: Window?
            public var updatedAt: Int64?

            public init() {}
        }
        public struct Window: Decodable, Equatable {
            public var pct: Double
            public var resetsAt: Int64  // unix ms, 0 when unknown

            public init(pct: Double, resetsAt: Int64) {
                self.pct = pct
                self.resetsAt = resetsAt
            }
        }
        public struct Agy: Decodable, Equatable {
            /// statusline | waiting | setup | other
            public var source: String = "setup"
            public var pool: String?
            public var session: Window?
            public var week: Window?
            public var updatedAt: Int64?
            public var windowActiveMs: Int64 = 0
            public var windowHours: String = "0h"
            public var pct: Double = 0

            public init() {}
        }
    }

    public struct Today: Decodable, Equatable {
        public var hours: String = "0h"
        public var activeMs: Int64 = 0
        public var prompts: Int = 0
        public var tokens: String = "0"
        public var cost: String = "$0"
        public var streak: Int = 0
        public var goalLabel: String?
        public var goalPct: Double = 0
        public var dualHours: String = "0h"

        public init() {}
    }

    public struct Session: Decodable, Equatable, Identifiable {
        public var source: String
        public var project: String
        public var status: String
        public var statusText: String
        public var doing: String?
        public var elapsed: String?
        public var onDiscord: Bool
        public var hostApp: String?
        public var hostAppPid: Int32?
        public var id: String { source + "|" + project + "|" + (elapsed ?? "") }

        public init(
            source: String, project: String, status: String, statusText: String,
            doing: String? = nil, elapsed: String? = nil, onDiscord: Bool,
            hostApp: String? = nil, hostAppPid: Int32? = nil
        ) {
            self.source = source
            self.project = project
            self.status = status
            self.statusText = statusText
            self.doing = doing
            self.elapsed = elapsed
            self.onDiscord = onDiscord
            self.hostApp = hostApp
            self.hostAppPid = hostAppPid
        }
    }

    public struct ModelUsage: Decodable, Equatable, Identifiable {
        public var id: String
        public var name: String
        public var provider: String  // openai | claude | gemini | copilot | other
        public var todayTokens: Int64
        public var todayCost: Double
        public var week7dTokens: Int64
        public var week7dCost: Double
        public var month30dTokens: Int64
        public var month30dCost: Double
        public var inputRate: Double?
        public var outputRate: Double?

        public init(
            id: String, name: String, provider: String,
            todayTokens: Int64, todayCost: Double,
            week7dTokens: Int64, week7dCost: Double,
            month30dTokens: Int64, month30dCost: Double,
            inputRate: Double? = nil, outputRate: Double? = nil
        ) {
            self.id = id
            self.name = name
            self.provider = provider
            self.todayTokens = todayTokens
            self.todayCost = todayCost
            self.week7dTokens = week7dTokens
            self.week7dCost = week7dCost
            self.month30dTokens = month30dTokens
            self.month30dCost = month30dCost
            self.inputRate = inputRate
            self.outputRate = outputRate
        }
    }

    public struct AgentWindow: Decodable, Equatable, Identifiable, Sendable {
        public var id: String
        public var window: String  // "5h" | "week" | "month" | …
        public var label: String
        public var pool: String?  // Antigravity: "gemini" | "3p"
        public var pct: Double  // 0–1
        public var resetsAt: Int64  // unix ms, 0 when unknown
        public var value: String?
        public var noPct: Bool?

        public init(
            id: String, window: String, label: String, pool: String? = nil,
            pct: Double, resetsAt: Int64, value: String? = nil, noPct: Bool? = nil
        ) {
            self.id = id
            self.window = window
            self.label = label
            self.pool = pool
            self.pct = pct
            self.resetsAt = resetsAt
            self.value = value
            self.noPct = noPct
        }

        public var hasPct: Bool { noPct != true }
        public var isLong: Bool { window == "week" || window == "month" || window.hasSuffix("d") }
    }

    public struct AgentUsage: Decodable, Equatable, Identifiable, Sendable {
        public var agent: String
        public var name: String
        public var active: Bool
        public var primaryPct: Double
        public var activePool: String?
        public var todayTokens: Int64
        public var todayCost: Double
        public var weekTokens: Int64
        public var weekCost: Double
        public var windows: [AgentWindow]

        public var id: String { agent }

        public init(
            agent: String, name: String, active: Bool = false, primaryPct: Double = 0,
            activePool: String? = nil, todayTokens: Int64 = 0, todayCost: Double = 0,
            weekTokens: Int64 = 0, weekCost: Double = 0, windows: [AgentWindow] = []
        ) {
            self.agent = agent
            self.name = name
            self.active = active
            self.primaryPct = primaryPct
            self.activePool = activePool
            self.todayTokens = todayTokens
            self.todayCost = todayCost
            self.weekTokens = weekTokens
            self.weekCost = weekCost
            self.windows = windows
        }
    }
}
