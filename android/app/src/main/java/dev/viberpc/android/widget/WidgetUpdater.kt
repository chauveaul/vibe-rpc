package dev.viberpc.android.widget

import android.app.PendingIntent
import android.appwidget.AppWidgetManager
import android.appwidget.AppWidgetProvider
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.content.res.ColorStateList
import android.graphics.Color
import android.graphics.Typeface
import android.os.Build
import android.text.SpannableStringBuilder
import android.text.Spanned
import android.text.style.ForegroundColorSpan
import android.text.style.StyleSpan
import android.view.View
import android.widget.RemoteViews
import dev.viberpc.android.MainActivity
import dev.viberpc.android.R
import dev.viberpc.android.data.VibeStore
import dev.viberpc.android.model.QuotaBarView
import dev.viberpc.android.model.agentDisplayName
import kotlin.math.roundToInt

object WidgetUpdater {
    const val ACTION_REFRESH = "dev.viberpc.android.ACTION_WIDGET_REFRESH"

    fun updateAll(context: Context) {
        val mgr = AppWidgetManager.getInstance(context)
        val store = VibeStore(context)
        updateLiveStatus(context, mgr, store)
        updateQuotas(context, mgr, store)
        updateTodayStats(context, mgr, store)
        updateRunningSessions(context, mgr, store)
        updateHeatmap(context, mgr, store)
    }

    internal fun openAppPendingIntent(context: Context): PendingIntent {
        val intent = Intent(context, MainActivity::class.java).apply {
            flags = Intent.FLAG_ACTIVITY_SINGLE_TOP or Intent.FLAG_ACTIVITY_CLEAR_TOP
        }
        return PendingIntent.getActivity(
            context,
            100,
            intent,
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
        )
    }

    internal fun refreshPendingIntent(context: Context, providerClass: Class<out AppWidgetProvider>): PendingIntent {
        val intent = Intent(context, providerClass).apply {
            action = ACTION_REFRESH
        }
        return PendingIntent.getBroadcast(
            context,
            providerClass.simpleName.hashCode(),
            intent,
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
        )
    }

    fun updateLiveStatus(context: Context, mgr: AppWidgetManager, store: VibeStore) {
        val ids = mgr.getAppWidgetIds(ComponentName(context, LiveStatusWidgetProvider::class.java))
        if (ids.isEmpty()) return
        val cfg = store.config.value
        val feed = store.feed.value
        val dash = store.dashboard.value

        val views = RemoteViews(context.packageName, R.layout.widget_live_status)
        views.setOnClickPendingIntent(R.id.widget_root, openAppPendingIntent(context))
        views.setOnClickPendingIntent(R.id.live_refresh, refreshPendingIntent(context, LiveStatusWidgetProvider::class.java))

        if (!cfg.isConfigured) {
            views.setImageViewResource(R.id.live_dot, R.drawable.widget_dot_idle)
            views.setTextViewText(R.id.live_status_pill, "vibe-rpc · Not paired")
            views.setTextViewText(R.id.live_details, "Pair your PC to view live status")
            views.setTextViewText(R.id.live_state, "Run `vibe-rpc mobile pair` on PC")
            views.setTextViewText(R.id.live_meta, "Direct PC link")
            views.setTextViewText(R.id.live_sessions_badge, "—")
        } else if (feed != null) {
            val dotRes = when {
                feed.attention.isNotEmpty() || feed.status == "notification" -> R.drawable.widget_dot_attention
                feed.active -> R.drawable.widget_dot_working
                else -> R.drawable.widget_dot_idle
            }
            views.setImageViewResource(R.id.live_dot, dotRes)
            val agent = agentDisplayName(feed.source)
            views.setTextViewText(R.id.live_status_pill, "${feed.statusLabel} · $agent")
            val details = feed.attention.firstOrNull()?.let { "⚠ ${it.text}" }
                ?: feed.details.ifBlank { feed.project.ifBlank { "Idle" } }
            views.setTextViewText(R.id.live_details, details)
            views.setTextViewText(R.id.live_state, feed.state.ifBlank { feed.model })
            val hostLabel = cfg.pcName.ifBlank { cfg.host }
            views.setTextViewText(R.id.live_meta, "$hostLabel · ${feed.today.hours} today")
            val openCount = feed.running.size
            views.setTextViewText(R.id.live_sessions_badge, "$openCount open")
        } else if (dash != null) {
            views.setImageViewResource(
                R.id.live_dot,
                if (dash.live.active) R.drawable.widget_dot_working else R.drawable.widget_dot_idle,
            )
            views.setTextViewText(R.id.live_status_pill, "${dash.live.statusLabel} · ${dash.live.appName}")
            views.setTextViewText(R.id.live_details, dash.live.details)
            views.setTextViewText(R.id.live_state, dash.live.state)
            views.setTextViewText(R.id.live_meta, "${dash.host.ifBlank { cfg.host }} · ${dash.today.hours} today")
            views.setTextViewText(R.id.live_sessions_badge, "${dash.running.size} open")
        } else {
            views.setImageViewResource(R.id.live_dot, R.drawable.widget_dot_idle)
            views.setTextViewText(R.id.live_status_pill, "Connecting…")
            views.setTextViewText(R.id.live_details, cfg.pcName.ifBlank { cfg.host })
            views.setTextViewText(R.id.live_state, "Tap ↻ to fetch from PC")
            views.setTextViewText(R.id.live_meta, "Port ${cfg.port}")
            views.setTextViewText(R.id.live_sessions_badge, "—")
        }

        mgr.updateAppWidget(ids, views)
    }

    fun updateQuotas(context: Context, mgr: AppWidgetManager, store: VibeStore) {
        val ids = mgr.getAppWidgetIds(ComponentName(context, QuotasWidgetProvider::class.java))
        if (ids.isEmpty()) return
        val dash = store.dashboard.value
        val feed = store.feed.value

        val bars = mutableListOf<QuotaBarView>()
        if (dash != null) {
            bars.addAll(dash.quotas.claudeBars)
            bars.addAll(dash.quotas.agyBars)
        } else if (feed != null) {
            feed.usage.claude.session?.let {
                val p = (it.pct * 100).roundToInt().coerceIn(0, 100)
                bars.add(QuotaBarView("Claude 5h", "$p%", "", p))
            }
            feed.usage.claude.week?.let {
                val p = (it.pct * 100).roundToInt().coerceIn(0, 100)
                bars.add(QuotaBarView("Claude 7d", "$p%", "", p))
            }
            feed.usage.antigravity.session?.let {
                val p = (it.pct * 100).roundToInt().coerceIn(0, 100)
                val name = if (feed.usage.antigravity.pool == "3p") "Agy 3P 5h" else "Gemini 5h"
                bars.add(QuotaBarView(name, "$p%", "", p))
            }
            feed.usage.antigravity.week?.let {
                val p = (it.pct * 100).roundToInt().coerceIn(0, 100)
                val name = if (feed.usage.antigravity.pool == "3p") "Agy 3P 7d" else "Gemini 7d"
                bars.add(QuotaBarView(name, "$p%", "", p))
            }
        }

        val views = RemoteViews(context.packageName, R.layout.widget_quotas)
        views.setOnClickPendingIntent(R.id.widget_root, openAppPendingIntent(context))
        views.setOnClickPendingIntent(R.id.quotas_refresh, refreshPendingIntent(context, QuotasWidgetProvider::class.java))

        val rows = listOf(
            Triple(R.id.q_row_1, R.id.q_label_1, Pair(R.id.q_val_1, R.id.q_bar_1)),
            Triple(R.id.q_row_2, R.id.q_label_2, Pair(R.id.q_val_2, R.id.q_bar_2)),
            Triple(R.id.q_row_3, R.id.q_label_3, Pair(R.id.q_val_3, R.id.q_bar_3)),
            Triple(R.id.q_row_4, R.id.q_label_4, Pair(R.id.q_val_4, R.id.q_bar_4)),
        )

        if (bars.isEmpty()) {
            rows.forEachIndexed { idx, (rowId, lblId, valBar) ->
                if (idx == 0) {
                    views.setViewVisibility(rowId, View.VISIBLE)
                    views.setTextViewText(lblId, "No quotas cached yet")
                    views.setTextViewText(valBar.first, "Tap ↻")
                    views.setProgressBar(valBar.second, 100, 0, false)
                } else {
                    views.setViewVisibility(rowId, View.GONE)
                }
            }
        } else {
            rows.forEachIndexed { idx, (rowId, lblId, valBar) ->
                val b = bars.getOrNull(idx)
                if (b == null) {
                    views.setViewVisibility(rowId, View.GONE)
                } else {
                    views.setViewVisibility(rowId, View.VISIBLE)
                    val labelText = if (b.reset.isNotBlank()) "${b.label} · ${b.reset}" else b.label
                    views.setTextViewText(lblId, labelText)
                    views.setTextViewText(valBar.first, b.value)
                    views.setProgressBar(valBar.second, 100, b.pct.coerceIn(0, 100), false)
                    tintMeter(context, views, valBar.second, b.pct, b.level)
                }
            }
        }

        mgr.updateAppWidget(ids, views)
    }

    /**
     * The notch's meter colors: neutral, yellow from 80 %, red from 95 % (or
     * the dashboard's warn/crit level). RemoteViews can only retint on 12+.
     */
    private fun tintMeter(context: Context, views: RemoteViews, barId: Int, pct: Int, level: String) {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.S) return
        val color = when {
            level == "crit" || level == "over" || pct >= 95 -> R.color.vibe_coral
            level == "warn" || pct >= 80 -> R.color.vibe_amber
            else -> R.color.vibe_meter
        }
        views.setColorStateList(barId, "setProgressTintList", ColorStateList.valueOf(context.getColor(color)))
    }

    fun updateTodayStats(context: Context, mgr: AppWidgetManager, store: VibeStore) {
        val ids = mgr.getAppWidgetIds(ComponentName(context, TodayStatsWidgetProvider::class.java))
        if (ids.isEmpty()) return
        val today = store.feed.value?.today ?: store.dashboard.value?.today

        val views = RemoteViews(context.packageName, R.layout.widget_today_stats)
        views.setOnClickPendingIntent(R.id.widget_root, openAppPendingIntent(context))
        views.setOnClickPendingIntent(R.id.today_refresh, refreshPendingIntent(context, TodayStatsWidgetProvider::class.java))

        if (today != null) {
            views.setTextViewText(R.id.today_hours, today.hours.ifBlank { "0h" })
            views.setTextViewText(R.id.today_cost, today.cost.ifBlank { "$0.00" })
            views.setTextViewText(R.id.today_streak, "${today.streak}d streak")
            views.setTextViewText(R.id.today_sub, "${today.prompts} prompts · ${today.tokens} tokens")
            if (today.goalLabel.isNotBlank() || today.goalPct > 0.0) {
                val pct = (today.goalPct * 100).roundToInt().coerceIn(0, 100)
                views.setViewVisibility(R.id.today_goal_wrap, View.VISIBLE)
                views.setTextViewText(R.id.today_goal_label, today.goalLabel.ifBlank { "Daily goal · $pct%" })
                views.setProgressBar(R.id.today_goal_bar, 100, pct, false)
            } else {
                views.setViewVisibility(R.id.today_goal_wrap, View.GONE)
            }
        } else {
            views.setTextViewText(R.id.today_hours, "—")
            views.setTextViewText(R.id.today_cost, "$0.00")
            views.setTextViewText(R.id.today_streak, "0d streak")
            views.setTextViewText(R.id.today_sub, "Tap ↻ to sync with PC")
            views.setViewVisibility(R.id.today_goal_wrap, View.GONE)
        }

        mgr.updateAppWidget(ids, views)
    }

    fun updateRunningSessions(context: Context, mgr: AppWidgetManager, store: VibeStore) {
        val ids = mgr.getAppWidgetIds(ComponentName(context, RunningSessionsWidgetProvider::class.java))
        if (ids.isEmpty()) return
        val running = store.feed.value?.running ?: store.dashboard.value?.running ?: emptyList()

        val views = RemoteViews(context.packageName, R.layout.widget_running_sessions)
        views.setOnClickPendingIntent(R.id.widget_root, openAppPendingIntent(context))
        views.setOnClickPendingIntent(R.id.run_refresh, refreshPendingIntent(context, RunningSessionsWidgetProvider::class.java))

        views.setTextViewText(R.id.run_header, "RUNNING SESSIONS (${running.size})")
        views.setViewVisibility(R.id.run_empty, if (running.isEmpty()) View.VISIBLE else View.GONE)

        val rows = listOf(
            Triple(R.id.run_row_1, R.id.run_name_1, R.id.run_status_1),
            Triple(R.id.run_row_2, R.id.run_name_2, R.id.run_status_2),
            Triple(R.id.run_row_3, R.id.run_name_3, R.id.run_status_3),
            Triple(R.id.run_row_4, R.id.run_name_4, R.id.run_status_4),
        )
        rows.forEachIndexed { idx, (rowId, nameId, statusId) ->
            val s = running.getOrNull(idx)
            if (s == null) {
                views.setViewVisibility(rowId, View.GONE)
            } else {
                views.setViewVisibility(rowId, View.VISIBLE)
                val agent = agentDisplayName(s.source)
                val label = listOf(agent, s.project.ifBlank { null }).filterNotNull().joinToString(" · ")
                views.setTextViewText(nameId, label)
                val right = listOf(s.statusText.ifBlank { s.status }, s.elapsed.ifBlank { null })
                    .filterNotNull()
                    .joinToString(" · ")
                views.setTextViewText(statusId, right)
            }
        }

        mgr.updateAppWidget(ids, views)
    }

    fun updateHeatmap(context: Context, mgr: AppWidgetManager, store: VibeStore) {
        val ids = mgr.getAppWidgetIds(ComponentName(context, HeatmapWidgetProvider::class.java))
        if (ids.isEmpty()) return
        val heatmap = store.dashboard.value?.heatmap
        val legendBmp = HeatmapRenderer.renderLegend(context)

        val summary = SpannableStringBuilder().apply {
            val daysStr = (heatmap?.activeDays ?: 0).toString()
            val hoursStr = heatmap?.totalHours?.ifBlank { "0h" } ?: "0h"
            val s1 = length
            append(daysStr)
            setSpan(ForegroundColorSpan(Color.WHITE), s1, length, Spanned.SPAN_EXCLUSIVE_EXCLUSIVE)
            setSpan(StyleSpan(Typeface.BOLD), s1, length, Spanned.SPAN_EXCLUSIVE_EXCLUSIVE)
            append(" active days · ")
            val s2 = length
            append(hoursStr)
            setSpan(ForegroundColorSpan(Color.WHITE), s2, length, Spanned.SPAN_EXCLUSIVE_EXCLUSIVE)
            setSpan(StyleSpan(Typeface.BOLD), s2, length, Spanned.SPAN_EXCLUSIVE_EXCLUSIVE)
        }

        for (id in ids) {
            val opts = mgr.getAppWidgetOptions(id)
            // On Android phones in portrait: MIN_WIDTH is portrait width, MAX_HEIGHT is portrait height.
            val widthDp = opts.getInt(AppWidgetManager.OPTION_APPWIDGET_MIN_WIDTH, 340)
                .coerceAtLeast(240)
            val portraitH = opts.getInt(
                AppWidgetManager.OPTION_APPWIDGET_MAX_HEIGHT,
                opts.getInt(AppWidgetManager.OPTION_APPWIDGET_MIN_HEIGHT, 145),
            )
            val heightDp = (portraitH - 46).coerceIn(82, 220)

            val rendered = HeatmapRenderer.renderGrid(context, heatmap, widthDp - 20, heightDp)
            val title = if (rendered.visibleWeeks >= rendered.totalWeeks) {
                "Last 12 months"
            } else {
                val approxMonths = ((rendered.visibleWeeks * 7f) / 30.4f).toInt().coerceIn(1, 11)
                "Last $approxMonths months"
            }

            val views = RemoteViews(context.packageName, R.layout.widget_heatmap)
            views.setOnClickPendingIntent(R.id.widget_root, openAppPendingIntent(context))
            views.setOnClickPendingIntent(R.id.heatmap_refresh, refreshPendingIntent(context, HeatmapWidgetProvider::class.java))
            views.setTextViewText(R.id.heatmap_title, title)
            views.setImageViewBitmap(R.id.heatmap_image, rendered.bitmap)
            views.setImageViewBitmap(R.id.heatmap_legend, legendBmp)
            views.setTextViewText(R.id.heatmap_summary, summary)
            mgr.updateAppWidget(id, views)
        }
    }
}
