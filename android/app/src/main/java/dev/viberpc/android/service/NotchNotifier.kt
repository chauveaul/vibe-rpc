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
import dev.viberpc.android.model.Banner
import dev.viberpc.android.model.ConnectionConfig
import dev.viberpc.android.model.NotchAttention
import dev.viberpc.android.model.NotchFeed
import dev.viberpc.android.model.NotchFinished
import dev.viberpc.android.model.NotchCopy
import dev.viberpc.android.model.NotchLimitReset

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
                    NotchCopy.CHANNEL_LIVE_NAME,
                    NotificationManager.IMPORTANCE_LOW,
                ).apply {
                    description = NotchCopy.CHANNEL_LIVE_DESC
                    setShowBadge(false)
                },
                NotificationChannel(
                    CHANNEL_ATTENTION,
                    NotchCopy.CHANNEL_ATTENTION_NAME,
                    NotificationManager.IMPORTANCE_HIGH,
                ).apply {
                    description = NotchCopy.CHANNEL_ATTENTION_DESC
                    enableVibration(true)
                },
                NotificationChannel(
                    CHANNEL_FINISHED,
                    NotchCopy.CHANNEL_FINISHED_NAME,
                    NotificationManager.IMPORTANCE_DEFAULT,
                ).apply {
                    description = NotchCopy.CHANNEL_FINISHED_DESC
                },
                NotificationChannel(
                    CHANNEL_LIMITS,
                    NotchCopy.CHANNEL_LIMITS_NAME,
                    NotificationManager.IMPORTANCE_DEFAULT,
                ).apply {
                    description = NotchCopy.CHANNEL_LIMITS_DESC
                },
            ),
        )
    }

    fun buildLiveNotification(feed: NotchFeed?, connected: Boolean, pcName: String): Notification {
        val title = NotchCopy.liveTitle(feed, connected, pcName)
        val subtitle = NotchCopy.liveSubtitle(feed, connected)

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
        val banner = NotchCopy.attention(item)
        // Collapsed it reads like the notch row (the ask, then agent · project);
        // expanded, the agent line becomes the title and the full ask shows.
        val notif = bannerBuilder(CHANNEL_ATTENTION, banner)
            .setStyle(
                NotificationCompat.BigTextStyle()
                    .setBigContentTitle(banner.subtitle)
                    .bigText(banner.title),
            )
            .setPriority(NotificationCompat.PRIORITY_HIGH)
            .setCategory(NotificationCompat.CATEGORY_MESSAGE)
            .build()
        notifySafe(notifId, notif)
    }

    private fun postFinished(item: NotchFinished) {
        val notifId = notifIdFor("fin:${item.id}", BASE_FINISHED_ID)
        val notif = bannerBuilder(CHANNEL_FINISHED, NotchCopy.finished(item))
            .setPriority(NotificationCompat.PRIORITY_DEFAULT)
            .build()
        notifySafe(notifId, notif)
    }

    private fun postLimitReset(item: NotchLimitReset) {
        val notifId = notifIdFor("lim:${item.id}", BASE_LIMIT_ID)
        // The notch's "0%" meter badge says nothing on its own here, so it's left out.
        val notif = bannerBuilder(CHANNEL_LIMITS, NotchCopy.limitReset(item).copy(badge = ""))
            .setPriority(NotificationCompat.PRIORITY_DEFAULT)
            .build()
        notifySafe(notifId, notif)
    }

    /** A banner as a notification: title, subtitle, and the badge in the header. */
    private fun bannerBuilder(channel: String, banner: Banner): NotificationCompat.Builder =
        NotificationCompat.Builder(context, channel)
            .setSmallIcon(R.drawable.ic_notif_vibe)
            .setContentTitle(banner.title)
            .setContentText(banner.subtitle)
            .apply { if (banner.badge.isNotBlank()) setSubText(banner.badge) }
            .setAutoCancel(true)
            .setContentIntent(openAppIntent())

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
