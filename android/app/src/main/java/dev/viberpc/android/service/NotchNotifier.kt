package dev.viberpc.android.service

import android.Manifest
import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.os.Build
import androidx.core.app.NotificationCompat
import androidx.core.app.NotificationManagerCompat
import androidx.core.content.ContextCompat
import dev.viberpc.android.MainActivity
import dev.viberpc.android.R
import dev.viberpc.android.data.VibeStore
import dev.viberpc.android.model.ConnectionConfig
import dev.viberpc.android.model.NotchAttention
import dev.viberpc.android.model.NotchFeed
import dev.viberpc.android.model.NotchFinished
import dev.viberpc.android.model.NotchLimitReset
import dev.viberpc.android.model.agentDisplayName
import dev.viberpc.android.model.formatDurationShort

/**
 * Mirrors VibeNotch's exact notification behavior on Android:
 *  - Persistent low-priority Live Status banner (like collapsed VibeNotch)
 *  - High-priority Attention alerts (permission prompts & agent questions; auto-cleared when answered)
 *  - Turn Finished alerts (with turn duration)
 *  - Usage Limit Reset alerts (Claude 5h/7d & Antigravity Gemini/3P 5h/7d)
 */
class NotchNotifier(
    private val context: Context,
    private val store: VibeStore,
) {
    private val manager = NotificationManagerCompat.from(context)
    private val activeAttentionNotifIds = mutableMapOf<String, Int>()

    fun ensureChannels() {
        val nm = context.getSystemService(Context.NOTIFICATION_SERVICE) as NotificationManager
        nm.createNotificationChannels(
            listOf(
                NotificationChannel(
                    CHANNEL_LIVE,
                    "Live Status",
                    NotificationManager.IMPORTANCE_LOW,
                ).apply {
                    description = "Persistent status summary from your PC's vibe-rpc daemon"
                    setShowBadge(false)
                },
                NotificationChannel(
                    CHANNEL_ATTENTION,
                    "Needs Attention (Permissions & Questions)",
                    NotificationManager.IMPORTANCE_HIGH,
                ).apply {
                    description = "High-priority alerts when an AI agent asks a question or needs permission"
                    enableVibration(true)
                },
                NotificationChannel(
                    CHANNEL_FINISHED,
                    "Turn Finished",
                    NotificationManager.IMPORTANCE_DEFAULT,
                ).apply {
                    description = "Alerts when an AI agent finishes a turn"
                },
                NotificationChannel(
                    CHANNEL_LIMITS,
                    "Usage Limit Resets",
                    NotificationManager.IMPORTANCE_DEFAULT,
                ).apply {
                    description = "Alerts when a 5-hour or 7-day Claude or Antigravity quota window resets"
                },
            ),
        )
    }

    fun buildLiveNotification(feed: NotchFeed?, connected: Boolean, pcName: String): Notification {
        val title = when {
            !connected -> "Waiting for ${pcName.ifBlank { "PC" }}…"
            feed == null -> "Connected to ${pcName.ifBlank { "PC" }}"
            feed.paused -> "Paused · ${feed.today.hours} today"
            feed.active -> {
                val proj = feed.project.ifBlank { agentDisplayName(feed.source) }
                "${feed.statusLabel} · $proj"
            }
            else -> "Idle · ${feed.today.hours} today"
        }
        val subtitle = when {
            !connected -> "Direct PC connection paused or unreachable"
            feed == null -> "Listening for live agent updates"
            feed.attention.isNotEmpty() -> {
                val a = feed.attention.first()
                "${agentDisplayName(a.source)}: ${a.text}"
            }
            feed.active -> listOfNotNull(
                feed.details.takeIf { it.isNotBlank() },
                feed.model.takeIf { it.isNotBlank() },
            ).joinToString(" · ")
            else -> "${feed.running.size} open session${if (feed.running.size == 1) "" else "s"} · ${feed.today.prompts} prompts today"
        }

        return NotificationCompat.Builder(context, CHANNEL_LIVE)
            .setSmallIcon(R.drawable.ic_notif_vibe)
            .setContentTitle(title)
            .setContentText(subtitle)
            .setOngoing(true)
            .setOnlyAlertOnce(true)
            .setSilent(true)
            .setCategory(NotificationCompat.CATEGORY_STATUS)
            .setContentIntent(openAppIntent())
            .build()
    }

    fun processFeed(feed: NotchFeed, cfg: ConnectionConfig) {
        if (!canPostNotifications()) return

        // 1. Attention alerts (permissions & questions)
        val currentAttentionIds = feed.attention.map { it.id }.toSet()
        // Auto-dismiss any attention notification once the agent has moved on
        val cleared = activeAttentionNotifIds.keys.filter { it !in currentAttentionIds }
        for (id in cleared) {
            activeAttentionNotifIds.remove(id)?.let { notifId ->
                manager.cancel(notifId)
            }
        }
        if (cfg.notifyAttention) {
            for (item in feed.attention) {
                if (item.id.isBlank() || store.hasSeenAlert("att:${item.id}")) continue
                store.markAlertSeen("att:${item.id}")
                postAttention(item)
            }
        }

        // 2. Turn Finished alerts
        if (cfg.notifyFinished) {
            for (item in feed.finished) {
                if (item.id.isBlank() || store.hasSeenAlert("fin:${item.id}")) continue
                store.markAlertSeen("fin:${item.id}")
                postFinished(item)
            }
        }

        // 3. Usage Limit Reset alerts
        if (cfg.notifyLimitResets) {
            for (item in feed.limitResets) {
                if (item.id.isBlank() || store.hasSeenAlert("lim:${item.id}")) continue
                store.markAlertSeen("lim:${item.id}")
                postLimitReset(item)
            }
        }
    }

    private fun postAttention(item: NotchAttention) {
        val notifId = notifIdFor("att:${item.id}", BASE_ATTENTION_ID)
        activeAttentionNotifIds[item.id] = notifId
        val agent = agentDisplayName(item.source)
        val kindLabel = if (item.kind == "question") "Question" else "Permission needed"
        val title = buildString {
            append(agent)
            append(" · ")
            append(kindLabel)
            if (item.project.isNotBlank()) {
                append(" (")
                append(item.project)
                append(")")
            }
        }
        val body = item.text.ifBlank { "Needs your attention on PC" }
        val notif = NotificationCompat.Builder(context, CHANNEL_ATTENTION)
            .setSmallIcon(R.drawable.ic_notif_vibe)
            .setContentTitle(title)
            .setContentText(body)
            .setStyle(NotificationCompat.BigTextStyle().bigText(body))
            .setPriority(NotificationCompat.PRIORITY_HIGH)
            .setCategory(NotificationCompat.CATEGORY_MESSAGE)
            .setAutoCancel(true)
            .setContentIntent(openAppIntent())
            .build()
        notifySafe(notifId, notif)
    }

    private fun postFinished(item: NotchFinished) {
        val notifId = notifIdFor("fin:${item.id}", BASE_FINISHED_ID)
        val agent = agentDisplayName(item.source)
        val title = if (item.project.isNotBlank()) {
            "$agent finished · ${item.project}"
        } else {
            "$agent finished a turn"
        }
        val dur = formatDurationShort(item.turnMs)
        val body = if (dur.isNotBlank()) "Completed in $dur" else "Ready for your next prompt"
        val notif = NotificationCompat.Builder(context, CHANNEL_FINISHED)
            .setSmallIcon(R.drawable.ic_notif_vibe)
            .setContentTitle(title)
            .setContentText(body)
            .setPriority(NotificationCompat.PRIORITY_DEFAULT)
            .setAutoCancel(true)
            .setContentIntent(openAppIntent())
            .build()
        notifySafe(notifId, notif)
    }

    private fun postLimitReset(item: NotchLimitReset) {
        val notifId = notifIdFor("lim:${item.id}", BASE_LIMIT_ID)
        val winLabel = if (item.window == "7d") "weekly" else "5-hour"
        val provider = when {
            item.source == "claude" -> "Claude"
            item.pool == "3p" -> "Antigravity 3P"
            item.pool == "gemini" -> "Antigravity Gemini"
            else -> agentDisplayName(item.source)
        }
        val title = "$provider $winLabel limit reset"
        val body = if (item.prevPct > 0) {
            "Quota refreshed (was ${item.prevPct}% used)"
        } else {
            "Your quota window is fresh again"
        }
        val notif = NotificationCompat.Builder(context, CHANNEL_LIMITS)
            .setSmallIcon(R.drawable.ic_notif_vibe)
            .setContentTitle(title)
            .setContentText(body)
            .setPriority(NotificationCompat.PRIORITY_DEFAULT)
            .setAutoCancel(true)
            .setContentIntent(openAppIntent())
            .build()
        notifySafe(notifId, notif)
    }

    private fun notifySafe(id: Int, notification: Notification) {
        if (!canPostNotifications()) return
        try {
            manager.notify(id, notification)
        } catch (_: SecurityException) {
        }
    }

    private fun canPostNotifications(): Boolean {
        return Build.VERSION.SDK_INT < Build.VERSION_CODES.TIRAMISU ||
            ContextCompat.checkSelfPermission(context, Manifest.permission.POST_NOTIFICATIONS) == PackageManager.PERMISSION_GRANTED
    }

    private fun openAppIntent(): PendingIntent {
        val intent = Intent(context, MainActivity::class.java).apply {
            flags = Intent.FLAG_ACTIVITY_SINGLE_TOP or Intent.FLAG_ACTIVITY_CLEAR_TOP
        }
        return PendingIntent.getActivity(
            context,
            0,
            intent,
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
        )
    }

    private fun notifIdFor(key: String, base: Int): Int =
        base + (key.hashCode() and 0x0FFF)

    companion object {
        const val LIVE_NOTIFICATION_ID = 1001
        private const val BASE_ATTENTION_ID = 2000
        private const val BASE_FINISHED_ID = 7000
        private const val BASE_LIMIT_ID = 12000

        const val CHANNEL_LIVE = "vibe_live"
        const val CHANNEL_ATTENTION = "vibe_attention"
        const val CHANNEL_FINISHED = "vibe_finished"
        const val CHANNEL_LIMITS = "vibe_limits"
    }
}
