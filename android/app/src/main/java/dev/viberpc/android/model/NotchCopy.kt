package dev.viberpc.android.model

import java.time.Instant
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.util.Locale

/**
 * One alert as VibeNotch shows it: a bold title, a dim subtitle and a small
 * badge on the right ("2m 14s", "Permission").
 */
data class Banner(
    val title: String,
    val subtitle: String,
    val badge: String = "",
)

/**
 * Every user-facing string the app's notifications use, worded like
 * VibeNotch's banners (macos/VibeNotch/Sources/VibeNotch/NotchController.swift
 * and Views.swift) so an alert reads the same on the Mac and on the phone.
 * Change the copy here, and in the notch, together.
 */
object NotchCopy {

    // Notification channels

    const val CHANNEL_LIVE_NAME = "Live status"
    const val CHANNEL_LIVE_DESC = "Persistent status summary from your PC's vibe-rpc daemon"
    const val CHANNEL_ATTENTION_NAME = "Needs attention"
    const val CHANNEL_ATTENTION_DESC = "When an agent asks a question or needs permission"
    const val CHANNEL_FINISHED_NAME = "Turn finished"
    const val CHANNEL_FINISHED_DESC = "When an agent finishes a turn"
    const val CHANNEL_LIMITS_NAME = "Limit resets"
    const val CHANNEL_LIMITS_DESC = "When a 5-hour or weekly Claude or Antigravity limit resets"

    // Attention (AlertRow in Views.swift)

    /** "Permission" or "Question", the yellow badge on an alert row. */
    fun attentionBadge(kind: String): String = if (kind == "question") "Question" else "Permission"

    /** Title: what the agent asks. Subtitle: "Claude Code · vibe-rpc". */
    fun attention(item: NotchAttention): Banner = Banner(
        title = item.text.ifBlank { "Needs your attention" },
        subtitle = joinDot(agentDisplayName(item.source), item.project),
        badge = attentionBadge(item.kind),
    )

    // Turn finished (NotchController.finishedAlert)

    /** "Claude Code finished" / "vibe-rpc · ready for your next prompt" / "2m 14s". */
    fun finished(source: String, project: String, turnMs: Long): Banner = Banner(
        title = "${agentDisplayName(source)} finished",
        subtitle = if (project.isBlank()) "Ready for your next prompt" else "$project · ready for your next prompt",
        badge = turnLength(turnMs),
    )

    fun finished(item: NotchFinished): Banner = finished(item.source, item.project, item.turnMs)

    /** "45s", "2m 14s", "1h 3m"; "done" when the length is unknown (NotchController.turnLength). */
    fun turnLength(ms: Long): String {
        val s = ms / 1000
        return when {
            s <= 0 -> "done"
            s < 60 -> "${s}s"
            s < 3600 -> "${s / 60}m ${s % 60}s"
            else -> "${s / 3600}h ${(s % 3600) / 60}m"
        }
    }

    // Limit reset (NotchController.limitResetAlert)

    /** "Claude 5h limit reset" / "5-hour window · ready to use". */
    fun limitReset(
        item: NotchLimitReset,
        nowMs: Long = System.currentTimeMillis(),
        zone: ZoneId = ZoneId.systemDefault(),
        locale: Locale = Locale.getDefault(),
    ): Banner {
        val agent = if (item.source == "claude") "Claude" else "Antigravity"
        val winLabel = if (item.window == "7d") "weekly" else "5h"
        return Banner(
            title = "$agent $winLabel limit reset",
            subtitle = limitResetSubtitle(item, nowMs, zone, locale),
            badge = "0%",
        )
    }

    private fun limitResetSubtitle(item: NotchLimitReset, nowMs: Long, zone: ZoneId, locale: Locale): String {
        val isWeek = item.window == "7d"
        val prefix = if (item.source != "claude" && item.pool.isNotBlank()) {
            val name = if (item.pool == "3p") "3P" else "Gemini"
            if (isWeek) "$name weekly" else "$name pool"
        } else {
            if (isWeek) "Weekly window" else "5-hour window"
        }
        if (item.resetAt <= 0 || nowMs - item.resetAt < 120_000) return "$prefix · ready to use"
        val at = Instant.ofEpochMilli(item.resetAt).atZone(zone)
        val pattern = if (at.toLocalDate() == Instant.ofEpochMilli(nowMs).atZone(zone).toLocalDate()) "HH:mm" else "EEE HH:mm"
        return "$prefix · reset ${at.format(DateTimeFormatter.ofPattern(pattern, locale))}"
    }

    // Live status (the persistent notification, like the collapsed notch)

    fun liveTitle(feed: NotchFeed?, connected: Boolean, pcName: String): String {
        val pc = pcName.ifBlank { "PC" }
        return when {
            !connected -> "Waiting for $pc…"
            feed == null -> "Connected to $pc"
            feed.paused -> "Paused · ${feed.today.hours} today"
            feed.active -> "${feed.statusLabel} · ${feed.project.ifBlank { agentDisplayName(feed.source) }}"
            else -> "Idle · ${feed.today.hours} today"
        }
    }

    fun liveSubtitle(feed: NotchFeed?, connected: Boolean): String = when {
        !connected -> "Direct PC connection paused or unreachable"

        feed == null -> "Listening for live agent updates"

        feed.attention.isNotEmpty() -> feed.attention.first().let { "${agentDisplayName(it.source)}: ${it.text}" }

        feed.active -> joinDot(feed.details, feed.model)

        else -> {
            val n = feed.running.size
            "$n open session${if (n == 1) "" else "s"} · ${feed.today.prompts} prompts today"
        }
    }

    private fun joinDot(vararg parts: String): String = parts.filter { it.isNotBlank() }.joinToString(" · ")
}
