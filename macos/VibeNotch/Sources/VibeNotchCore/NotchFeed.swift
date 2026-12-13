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
    public var sessionStart: Int64?
    public var gifPath: String?
    public var gifUrl: String?
    public var antigravity: Bool = false
    public var claude: Bool = false

    public var today: Today = Today()
    public var running: [Session] = []
    public var usage: Usage = Usage()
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

        public init(id: String, source: String, project: String, kind: String, text: String, since: Int64,
                    hostApp: String? = nil, hostAppPid: Int32? = nil) {
            self.id = id
            self.source = source
            self.project = project
            self.kind = kind
            self.text = text
            self.since = since
            self.hostApp = hostApp
            self.hostAppPid = hostAppPid
        }
    }

    public struct Finished: Decodable, Equatable, Identifiable {
        public var id: String
        public var source: String
        public var project: String
        public var at: Int64      // unix ms
        public var turnMs: Int64  // 0 when unknown
        public var hostApp: String?
        public var hostAppPid: Int32?

        public init(id: String, source: String, project: String, at: Int64, turnMs: Int64,
                    hostApp: String? = nil, hostAppPid: Int32? = nil) {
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
        public var source: String   // "claude" | "antigravity"
        public var pool: String?    // "gemini" | "3p" (antigravity only)
        public var window: String   // "5h" | "7d"
        public var resetAt: Int64   // unix ms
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
        public var id: String { source + "|" + project + "|" + (elapsed ?? "") }

        public init(source: String, project: String, status: String, statusText: String,
                    doing: String? = nil, elapsed: String? = nil, onDiscord: Bool) {
            self.source = source
            self.project = project
            self.status = status
            self.statusText = statusText
            self.doing = doing
            self.elapsed = elapsed
            self.onDiscord = onDiscord
        }
    }
}
