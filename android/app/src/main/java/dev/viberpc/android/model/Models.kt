package dev.viberpc.android.model

import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json

/**
 * Decoder for the daemon's JSON. Lenient on purpose: newer daemons add
 * fields, and Go encodes empty slices as `null`, which falls back to the
 * Kotlin default instead of failing the whole feed.
 */
val VibeJson = Json {
    ignoreUnknownKeys = true
    coerceInputValues = true
}

@Serializable
data class ConnectionConfig(
    val host: String = "",
    val port: Int = 47476,
    val token: String = "",
    /** SHA-256 of the PC's certificate, 64 lowercase hex digits (see PinnedTls). */
    val certFingerprint: String = "",
    val pcName: String = "",
    val liveMonitoring: Boolean = true,
    val notifyAttention: Boolean = true,
    val notifyFinished: Boolean = true,
    val notifyLimitResets: Boolean = true,
    val dashboardRange: String = "30d",
) {
    val isConfigured: Boolean
        get() = hasAddress && normalizeFingerprint(certFingerprint) == certFingerprint

    /**
     * Paired by a version that used plain HTTP. There's no certificate to check
     * the PC against, so the app doesn't connect until it's paired again.
     */
    val needsNewPairing: Boolean
        get() = hasAddress && !isConfigured

    private val hasAddress: Boolean
        get() = host.isNotBlank() && token.isNotBlank() && port in 1..65535

    val baseUrl: String
        get() {
            val clean = host.trim().removePrefix("http://").removePrefix("https://").trimEnd('/')
            return "https://$clean:$port"
        }
}

@Serializable
data class PingResponse(
    val ok: Boolean = false,
    val host: String = "",
    val version: String = "",
    val serverTime: Long = 0L,
)

// Mirrors internal/server/notchfeed.go NotchFeed 1:1
@Serializable
data class NotchFeed(
    val version: String = "",
    val enabled: Boolean = false,
    val daemonUp: Boolean = false,
    val paused: Boolean = false,
    val pausedUntil: Long = 0L,
    val status: String = "idle",
    val statusLabel: String = "Idle",
    val active: Boolean = false,
    val appName: String = "vibe-rpc",
    val details: String = "",
    val state: String = "",
    val source: String = "antigravity",
    val model: String = "",
    val project: String = "",
    val sessionStart: Long = 0L,
    val antigravity: Boolean = false,
    val claude: Boolean = false,
    val today: NotchToday = NotchToday(),
    val running: List<NotchSession> = emptyList(),
    val usage: NotchUsage = NotchUsage(),
    val attention: List<NotchAttention> = emptyList(),
    val finished: List<NotchFinished> = emptyList(),
    val limitResets: List<NotchLimitReset> = emptyList(),
)

@Serializable
data class NotchAttention(
    val id: String = "",
    val source: String = "",
    val project: String = "",
    val kind: String = "", // permission | question
    val text: String = "",
    val since: Long = 0L,
    val hostApp: String = "",
)

@Serializable
data class NotchFinished(
    val id: String = "",
    val source: String = "",
    val project: String = "",
    val at: Long = 0L,
    val turnMs: Long = 0L,
    val hostApp: String = "",
)

@Serializable
data class NotchLimitReset(
    val id: String = "",
    val source: String = "", // claude | antigravity
    val pool: String = "", // "" | gemini | 3p
    val window: String = "", // 5h | 7d
    val resetAt: Long = 0L,
    val prevPct: Int = 0,
)

@Serializable
data class NotchUsage(
    val claude: ClaudeUsage = ClaudeUsage(),
    val antigravity: AgyUsage = AgyUsage(),
)

@Serializable
data class UsageWindow(
    val pct: Double = 0.0,
    val resetsAt: Long = 0L,
)

@Serializable
data class ClaudeUsage(
    val source: String = "",
    val session: UsageWindow? = null,
    val week: UsageWindow? = null,
    val updatedAt: Long = 0L,
)

@Serializable
data class AgyUsage(
    val source: String = "",
    val pool: String = "",
    val session: UsageWindow? = null,
    val week: UsageWindow? = null,
    val updatedAt: Long = 0L,
    val windowActiveMs: Long = 0L,
    val windowHours: String = "0h",
    val pct: Double = 0.0,
)

@Serializable
data class NotchToday(
    val hours: String = "0h",
    val activeMs: Long = 0L,
    val prompts: Int = 0,
    val tokens: String = "0",
    val cost: String = "$0.00",
    val streak: Int = 0,
    val goalLabel: String = "",
    val goalPct: Double = 0.0,
    val dualHours: String = "0h",
)

@Serializable
data class NotchSession(
    val source: String = "",
    val project: String = "",
    val status: String = "",
    val statusText: String = "",
    val doing: String = "",
    val elapsed: String = "",
    val onDiscord: Boolean = false,
)

// Mirrors internal/server/mobile.go MobileDashboard 1:1
@Serializable
data class MobileDashboard(
    val version: String = "",
    val host: String = "",
    val generatedAt: Long = 0L,
    val range: String = "30d",
    val rangeTitle: String = "Last 30 days",
    val live: MobileLiveView = MobileLiveView(),
    val today: NotchToday = NotchToday(),
    val running: List<NotchSession> = emptyList(),
    val attention: List<NotchAttention> = emptyList(),
    val insights: List<String> = emptyList(),
    val hero: MobileHeroView = MobileHeroView(),
    val heatmap: MobileHeatmapView = MobileHeatmapView(),
    val stats: MobileStatsView = MobileStatsView(),
    val quotas: DashboardQuotasView = DashboardQuotasView(),
    val models: List<MobileModelRow> = emptyList(),
    val languages: List<MobileLangRow> = emptyList(),
    val topProjects: List<MobileRankRow> = emptyList(),
    val topTools: List<MobileRankRow> = emptyList(),
    val topShell: List<MobileRankRow> = emptyList(),
    val topSubagents: List<MobileRankRow> = emptyList(),
    val achievements: MobileAchievements = MobileAchievements(),
)

@Serializable
data class MobileLiveView(
    val daemonUp: Boolean = false,
    val paused: Boolean = false,
    val pausedUntil: Long = 0L,
    val active: Boolean = false,
    val status: String = "idle",
    val statusLabel: String = "Idle",
    val appName: String = "vibe-rpc",
    val details: String = "",
    val state: String = "",
    val source: String = "antigravity",
    val sourcePretty: String = "",
    val model: String = "",
    val project: String = "",
    val elapsed: String = "",
    val sessionStart: Long = 0L,
    val gifFile: String = "",
)

@Serializable
data class MobileDayPoint(
    val date: String = "",
    val label: String = "",
    val activeMs: Long = 0L,
    val hours: String = "0h",
    val prompts: Int = 0,
    val tokens: Long = 0L,
    val pct: Double = 0.0,
)

@Serializable
data class MobileHeroView(
    val hours: String = "0h",
    val activeMs: Long = 0L,
    val sessions: Int = 0,
    val prompts: Int = 0,
    val toolCalls: Int = 0,
    val tokens: String = "0",
    val caption: String = "",
    val linesAdded: String = "0",
    val linesRemoved: String = "0",
    val linesNet: String = "+0",
    val ships: Int = 0,
    val dailySeries: List<MobileDayPoint> = emptyList(),
)

@Serializable
data class MobileHeatmapMonth(
    val col: Int = 0,
    val name: String = "",
)

@Serializable
data class MobileHeatmapView(
    val activeDays: Int = 0,
    val totalHours: String = "0h",
    val months: List<MobileHeatmapMonth> = emptyList(),
    val weeks: List<List<Int>> = emptyList(),
)

@Serializable
data class MobileStatsView(
    val tokens: String = "0",
    val cachePct: String = "0%",
    val freshTokens: String = "0",
    val cost: String = "$0.00",
    val todayCost: String = "$0.00",
    val allCost: String = "$0.00",
    val allTokens: String = "0",
    val streak: Int = 0,
    val longestStreak: Int = 0,
    val daysSinceFirst: Int = 0,
    val dualHours: String = "0h",
    val dualPct: String = "0%",
)

@Serializable
data class QuotaBarView(
    val label: String = "",
    val value: String = "—",
    val reset: String = "",
    val pct: Int = 0,
    val level: String = "", // "" | "warn" | "crit"
)

@Serializable
data class GoalBarView(
    val label: String = "",
    val detail: String = "",
    val pct: Int = 0,
    val bar: Int = 0,
    val met: Boolean = false,
)

@Serializable
data class DashboardQuotasView(
    val claudeBars: List<QuotaBarView> = emptyList(),
    val claudeHint: String = "",
    val agyBars: List<QuotaBarView> = emptyList(),
    val agyHint: String = "",
    val agyPlan: String = "",
    val goals: List<GoalBarView> = emptyList(),
    val hasBudget: Boolean = false,
    val budgetMtd: String = "$0.00",
    val budgetCap: String = "",
    val budgetPct: Int = 0,
    val budgetBar: Int = 0,
    val budgetLevel: String = "ok",
)

@Serializable
data class MobileModelRow(
    val name: String = "",
    val cost: String = "",
    val pct: Int = 0,
)

@Serializable
data class MobileLangRow(
    val name: String = "",
    val edits: Int = 0,
    val pct: Int = 0,
    val color: String = "#d4d7de",
)

@Serializable
data class MobileRankRow(
    val name: String = "",
    val value: String = "",
)

@Serializable
data class MobileAchItem(
    val icon: String = "",
    val title: String = "",
    val sub: String = "",
    val unlocked: Boolean = false,
)

@Serializable
data class MobileAchievements(
    val unlocked: Int = 0,
    val total: Int = 0,
    val items: List<MobileAchItem> = emptyList(),
)

fun agentDisplayName(source: String): String = when (source.lowercase()) {
    "claude" -> "Claude Code"
    "opencode" -> "OpenCode"
    "codex" -> "Codex"
    "copilot" -> "Copilot"
    "jcode" -> "jcode"
    "antigravity" -> "Antigravity"
    else -> source.ifBlank { "Agent" }
}

fun formatDurationShort(ms: Long): String {
    if (ms <= 0) return ""
    val sec = ms / 1000
    val m = sec / 60
    val s = sec % 60
    return when {
        m >= 60 -> "${m / 60}h ${m % 60}m"
        m > 0 -> "${m}m ${s}s"
        else -> "${s}s"
    }
}
