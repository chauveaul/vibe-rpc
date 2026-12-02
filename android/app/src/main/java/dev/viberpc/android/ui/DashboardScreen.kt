package dev.viberpc.android.ui

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.NotificationsActive
import androidx.compose.material.icons.rounded.Refresh
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import dev.viberpc.android.model.DashboardQuotasView
import dev.viberpc.android.model.MobileDashboard
import dev.viberpc.android.model.MobileDayPoint
import dev.viberpc.android.model.MobileHeatmapView
import dev.viberpc.android.model.MobileRankRow
import dev.viberpc.android.model.NotchAttention
import dev.viberpc.android.model.NotchFeed
import dev.viberpc.android.model.NotchSession
import dev.viberpc.android.model.QuotaBarView
import dev.viberpc.android.model.agentDisplayName
import dev.viberpc.android.ui.theme.GlassCard
import dev.viberpc.android.ui.theme.StatusDot
import dev.viberpc.android.ui.theme.VibeColors
import dev.viberpc.android.ui.theme.quotaColor
import dev.viberpc.android.ui.theme.statusColor

private val RANGES = listOf("7d" to "7D", "30d" to "30D", "90d" to "90D", "1y" to "1Y", "all" to "All")

@Composable
fun DashboardScreen(
    controller: VibeController,
    onOpenConnect: () -> Unit,
) {
    val cfg by controller.config.collectAsState()
    val feed by controller.feed.collectAsState()
    val dash by controller.dashboard.collectAsState()
    val connected by controller.connected.collectAsState()
    val loading by controller.loading.collectAsState()
    val banner by controller.banner.collectAsState()

    if (!cfg.isConfigured) {
        EmptyPairingPrompt(onOpenConnect = onOpenConnect)
        return
    }

    LazyColumn(
        modifier = Modifier.fillMaxSize(),
        contentPadding = PaddingValues(horizontal = 16.dp, vertical = 14.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        // Header + Range Pills
        item {
            DashboardHeader(
                pcName = cfg.pcName.ifBlank { cfg.host },
                connected = connected,
                loading = loading,
                activeRange = cfg.dashboardRange,
                onSelectRange = { controller.selectRange(it) },
                onRefresh = { controller.refreshAll() },
            )
        }

        banner?.let { b ->
            item {
                GlassCard(
                    padding = 12.dp,
                    borderColor = if (b.isError) VibeColors.Coral.copy(alpha = 0.5f) else VibeColors.Green.copy(alpha = 0.5f),
                ) {
                    Text(
                        text = b.message,
                        color = if (b.isError) VibeColors.Coral else VibeColors.Green,
                        fontSize = 12.sp,
                    )
                }
            }
        }

        // High-priority Attention alerts (permissions & questions, matching VibeNotch)
        val attention = feed?.attention ?: dash?.attention.orEmpty()
        if (attention.isNotEmpty()) {
            item {
                AttentionCard(attention)
            }
        }

        // Live Rail (Active agent + Discord card preview)
        item {
            LiveRailCard(feed = feed, dash = dash)
        }

        // Running Sessions
        val running = feed?.running ?: dash?.running.orEmpty()
        item {
            RunningSessionsCard(running = running)
        }

        if (dash != null) {
            // Insights chips
            if (dash!!.insights.isNotEmpty()) {
                item {
                    InsightsStrip(dash!!.insights)
                }
            }

            // Hero Active Coding + Daily Activity Bar Chart
            item {
                HeroActivityCard(dash!!)
            }

            // Last 12 Months Activity Heatmap
            if (dash!!.heatmap.weeks.isNotEmpty()) {
                item {
                    HeatmapCard(dash!!.heatmap)
                }
            }

            // 2x2 Key Stat Cards
            item {
                StatGrid(dash!!)
            }

            // Usage Quotas (Claude + Antigravity 5h/7d)
            item {
                QuotasCard(dash!!.quotas)
            }

            // Goals & Monthly Budget
            item {
                GoalsBudgetCard(dash!!.quotas)
            }

            // Models & Languages
            if (dash!!.models.isNotEmpty() || dash!!.languages.isNotEmpty()) {
                item {
                    ModelsAndLanguagesCard(dash!!)
                }
            }

            // Leaderboards (Projects, Tools, Shell)
            if (dash!!.topProjects.isNotEmpty()) {
                item {
                    RankCard(title = "Top projects", subtitle = "Active", rows = dash!!.topProjects)
                }
            }
            if (dash!!.topTools.isNotEmpty()) {
                item {
                    RankCard(title = "Top tools", subtitle = "Calls", rows = dash!!.topTools)
                }
            }

            // Achievements
            if (dash!!.achievements.items.isNotEmpty()) {
                item {
                    AchievementsCard(dash!!)
                }
            }
        } else {
            item {
                GlassCard {
                    Text(
                        text = "Syncing dashboard from ${cfg.pcName.ifBlank { cfg.host }}…",
                        color = VibeColors.TextSoft,
                        fontSize = 13.sp,
                    )
                    Spacer(Modifier.height(6.dp))
                    Text(
                        text = "Make sure your phone and PC are on the same Wi-Fi, Tailscale, or USB `adb reverse` link.",
                        color = VibeColors.TextMute,
                        fontSize = 12.sp,
                    )
                }
            }
        }

        item { Spacer(Modifier.height(16.dp)) }
    }
}

@Composable
private fun EmptyPairingPrompt(onOpenConnect: () -> Unit) {
    Box(
        modifier = Modifier
            .fillMaxSize()
            .padding(24.dp),
        contentAlignment = Alignment.Center,
    ) {
        GlassCard(modifier = Modifier.fillMaxWidth(), padding = 22.dp) {
            Text(
                text = "vibe-rpc",
                color = VibeColors.Text,
                fontSize = 24.sp,
                fontWeight = FontWeight.Bold,
            )
            Spacer(Modifier.height(6.dp))
            Text(
                text = "Direct PC companion for your AI coding agents — zero cloud servers, live VibeNotch alerts, and home screen widgets.",
                color = VibeColors.TextSoft,
                fontSize = 14.sp,
                lineHeight = 20.sp,
            )
            Spacer(Modifier.height(16.dp))
            Text(
                text = "On your PC, run:\n  vibe-rpc mobile pair",
                color = VibeColors.Silver,
                fontFamily = FontFamily.Monospace,
                fontSize = 13.sp,
            )
            Spacer(Modifier.height(18.dp))
            Button(
                onClick = onOpenConnect,
                colors = ButtonDefaults.buttonColors(
                    containerColor = VibeColors.Text,
                    contentColor = Color(0xFF08090B),
                ),
                modifier = Modifier.fillMaxWidth(),
                shape = RoundedCornerShape(12.dp),
            ) {
                Text("Pair with PC", fontWeight = FontWeight.SemiBold)
            }
        }
    }
}

@Composable
private fun DashboardHeader(
    pcName: String,
    connected: Boolean,
    loading: Boolean,
    activeRange: String,
    onSelectRange: (String) -> Unit,
    onRefresh: () -> Unit,
) {
    Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Column(modifier = Modifier.weight(1f)) {
                Text(
                    text = "vibe-rpc",
                    color = VibeColors.Text,
                    fontSize = 20.sp,
                    fontWeight = FontWeight.Bold,
                )
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                ) {
                    StatusDot(color = if (connected) VibeColors.Green else VibeColors.Amber, size = 7.dp)
                    Text(
                        text = if (connected) "Live · $pcName" else "Offline / cached · $pcName",
                        color = VibeColors.TextMute,
                        fontSize = 12.sp,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                }
            }
            if (loading) {
                CircularProgressIndicator(
                    modifier = Modifier.size(20.dp),
                    strokeWidth = 2.dp,
                    color = VibeColors.Text,
                )
            } else {
                IconButton(onClick = onRefresh) {
                    Icon(
                        imageVector = Icons.Rounded.Refresh,
                        contentDescription = "Refresh",
                        tint = VibeColors.TextSoft,
                    )
                }
            }
        }

        Row(
            modifier = Modifier
                .fillMaxWidth()
                .horizontalScroll(rememberScrollState()),
            horizontalArrangement = Arrangement.spacedBy(6.dp),
        ) {
            RANGES.forEach { (key, label) ->
                val selected = key == activeRange
                Box(
                    modifier = Modifier
                        .clip(RoundedCornerShape(999.dp))
                        .background(if (selected) VibeColors.Text else Color(0x14FFFFFF))
                        .border(
                            1.dp,
                            if (selected) VibeColors.Text else VibeColors.BorderSoft,
                            RoundedCornerShape(999.dp),
                        )
                        .clickable { onSelectRange(key) }
                        .padding(horizontal = 14.dp, vertical = 6.dp),
                ) {
                    Text(
                        text = label,
                        color = if (selected) Color(0xFF08090B) else VibeColors.TextSoft,
                        fontSize = 12.sp,
                        fontWeight = FontWeight.SemiBold,
                    )
                }
            }
        }
    }
}

@Composable
private fun AttentionCard(items: List<NotchAttention>) {
    GlassCard(borderColor = VibeColors.Amber.copy(alpha = 0.6f)) {
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            Icon(
                imageVector = Icons.Rounded.NotificationsActive,
                contentDescription = null,
                tint = VibeColors.Amber,
                modifier = Modifier.size(18.dp),
            )
            Text(
                text = "NEEDS ATTENTION",
                color = VibeColors.Amber,
                fontSize = 11.sp,
                fontWeight = FontWeight.Bold,
                letterSpacing = 0.8.sp,
            )
        }
        Spacer(Modifier.height(8.dp))
        items.forEachIndexed { i, item ->
            if (i > 0) Spacer(Modifier.height(8.dp))
            val tag = if (item.kind == "question") "Question" else "Permission"
            Text(
                text = "${agentDisplayName(item.source)} · $tag" +
                    if (item.project.isNotBlank()) " (${item.project})" else "",
                color = VibeColors.Text,
                fontSize = 13.sp,
                fontWeight = FontWeight.SemiBold,
            )
            Text(
                text = item.text,
                color = VibeColors.TextSoft,
                fontSize = 13.sp,
            )
        }
    }
}

@Composable
private fun LiveRailCard(feed: NotchFeed?, dash: MobileDashboard?) {
    val status = feed?.status ?: dash?.live?.status ?: "idle"
    val statusLabel = feed?.statusLabel ?: dash?.live?.statusLabel ?: "Idle"
    val appName = feed?.appName ?: dash?.live?.appName ?: "vibe-rpc"
    val details = feed?.details?.ifBlank { null } ?: dash?.live?.details ?: "Away — no active session"
    val stateText = feed?.state?.ifBlank { null } ?: dash?.live?.state ?: ""
    val model = feed?.model?.ifBlank { null } ?: dash?.live?.model ?: ""
    val source = agentDisplayName(feed?.source ?: dash?.live?.source ?: "antigravity")

    GlassCard {
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            StatusDot(color = statusColor(status), size = 9.dp)
            Spacer(Modifier.width(8.dp))
            Text(
                text = appName,
                color = VibeColors.Text,
                fontSize = 12.sp,
                fontWeight = FontWeight.SemiBold,
                modifier = Modifier.weight(1f),
            )
            Box(
                modifier = Modifier
                    .clip(RoundedCornerShape(999.dp))
                    .background(Color(0x16FFFFFF))
                    .padding(horizontal = 10.dp, vertical = 3.dp),
            ) {
                Text(
                    text = statusLabel,
                    color = statusColor(status),
                    fontSize = 11.sp,
                    fontWeight = FontWeight.SemiBold,
                )
            }
        }
        Spacer(Modifier.height(10.dp))
        Text(
            text = details,
            color = VibeColors.Text,
            fontSize = 16.sp,
            fontWeight = FontWeight.SemiBold,
            maxLines = 2,
            overflow = TextOverflow.Ellipsis,
        )
        if (stateText.isNotBlank()) {
            Spacer(Modifier.height(2.dp))
            Text(
                text = stateText,
                color = VibeColors.TextSoft,
                fontSize = 13.sp,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
            )
        }
        Spacer(Modifier.height(8.dp))
        Text(
            text = listOfNotNull(source, model.takeIf { it.isNotBlank() }).joinToString(" · "),
            color = VibeColors.TextMute,
            fontSize = 12.sp,
        )
    }
}

@Composable
private fun RunningSessionsCard(running: List<NotchSession>) {
    GlassCard {
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text(
                text = "Running now",
                color = VibeColors.Text,
                fontSize = 14.sp,
                fontWeight = FontWeight.SemiBold,
                modifier = Modifier.weight(1f),
            )
            Text(
                text = "${running.size} open",
                color = VibeColors.TextMute,
                fontSize = 12.sp,
            )
        }
        Spacer(Modifier.height(10.dp))
        if (running.isEmpty()) {
            Text(
                text = "No active AI sessions on your PC.",
                color = VibeColors.TextMute,
                fontSize = 13.sp,
            )
        } else {
            running.forEachIndexed { idx, s ->
                if (idx > 0) Spacer(Modifier.height(10.dp))
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    StatusDot(color = statusColor(s.status), size = 8.dp)
                    Spacer(Modifier.width(10.dp))
                    Column(modifier = Modifier.weight(1f)) {
                        Text(
                            text = listOfNotNull(
                                agentDisplayName(s.source),
                                s.project.takeIf { it.isNotBlank() },
                            ).joinToString(" · "),
                            color = VibeColors.Text,
                            fontSize = 13.sp,
                            fontWeight = FontWeight.Medium,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                        )
                        if (s.doing.isNotBlank()) {
                            Text(
                                text = s.doing,
                                color = VibeColors.TextMute,
                                fontSize = 12.sp,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                        }
                    }
                    Column(horizontalAlignment = Alignment.End) {
                        Text(
                            text = s.statusText.ifBlank { s.status },
                            color = statusColor(s.status),
                            fontSize = 11.sp,
                            fontWeight = FontWeight.Medium,
                        )
                        if (s.elapsed.isNotBlank()) {
                            Text(
                                text = s.elapsed,
                                color = VibeColors.TextMute,
                                fontFamily = FontFamily.Monospace,
                                fontSize = 11.sp,
                            )
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun InsightsStrip(insights: List<String>) {
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .horizontalScroll(rememberScrollState()),
        horizontalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        insights.forEach { text ->
            GlassCard(padding = 10.dp) {
                Text(
                    text = text,
                    color = VibeColors.TextSoft,
                    fontSize = 12.sp,
                )
            }
        }
    }
}

@Composable
private fun HeroActivityCard(dash: MobileDashboard) {
    GlassCard {
        Text(
            text = "ACTIVE CODING · ${dash.rangeTitle.uppercase()}",
            color = VibeColors.TextMute,
            fontSize = 10.sp,
            fontWeight = FontWeight.Bold,
            letterSpacing = 0.8.sp,
        )
        Spacer(Modifier.height(4.dp))
        Text(
            text = dash.hero.hours,
            color = VibeColors.Text,
            fontSize = 36.sp,
            fontWeight = FontWeight.Bold,
            fontFamily = FontFamily.Monospace,
        )
        Text(
            text = dash.hero.caption,
            color = VibeColors.TextSoft,
            fontSize = 12.sp,
        )
        if (dash.hero.dailySeries.isNotEmpty()) {
            Spacer(Modifier.height(14.dp))
            DailyActivityChart(series = dash.hero.dailySeries)
        }
        Spacer(Modifier.height(10.dp))
        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.SpaceBetween,
        ) {
            Text(
                text = "${dash.hero.sessions} sessions · ${dash.hero.ships} ships",
                color = VibeColors.TextMute,
                fontSize = 11.sp,
            )
            Text(
                text = "+${dash.hero.linesAdded} / -${dash.hero.linesRemoved} (${dash.hero.linesNet})",
                color = VibeColors.TextSoft,
                fontFamily = FontFamily.Monospace,
                fontSize = 11.sp,
            )
        }
    }
}

@Composable
private fun DailyActivityChart(series: List<MobileDayPoint>) {
    Canvas(
        modifier = Modifier
            .fillMaxWidth()
            .height(84.dp),
    ) {
        if (series.isEmpty()) return@Canvas
        val count = series.size
        val gap = 4.dp.toPx()
        val barWidth = ((size.width - gap * (count - 1)) / count).coerceAtLeast(3f)
        series.forEachIndexed { idx, pt ->
            val pct = pt.pct.toFloat().coerceIn(0f, 1f)
            val barH = (size.height * pct).coerceAtLeast(if (pt.activeMs > 0) 4.dp.toPx() else 2.dp.toPx())
            val x = idx * (barWidth + gap)
            val y = size.height - barH
            drawRoundRect(
                color = if (pt.activeMs > 0) Color(0xD9F5F5F7) else Color(0x1CFFFFFF),
                topLeft = Offset(x, y),
                size = Size(barWidth, barH),
                cornerRadius = CornerRadius(3.dp.toPx(), 3.dp.toPx()),
            )
        }
    }
}

@Composable
private fun HeatmapCard(hm: MobileHeatmapView) {
    val heatColors = listOf(
        Color(0x12FFFFFF),
        Color(0x36FFFFFF),
        Color(0x6EFFFFFF),
        Color(0xB0FFFFFF),
        Color(0xFFF5F5F7),
    )
    val scroll = rememberScrollState(initial = Int.MAX_VALUE)
    val colCount = hm.weeks.size
    val cellDp = 11.dp
    val gapDp = 3.dp
    val pitchDp = cellDp + gapDp
    val gridWidthDp = pitchDp * colCount

    GlassCard {
        Text(
            text = "Last 12 months",
            color = VibeColors.Text,
            fontSize = 14.sp,
            fontWeight = FontWeight.SemiBold,
        )
        Spacer(Modifier.height(10.dp))
        Row(verticalAlignment = Alignment.Bottom) {
            Column(
                modifier = Modifier
                    .width(28.dp)
                    .padding(bottom = 2.dp),
                verticalArrangement = Arrangement.spacedBy(gapDp),
            ) {
                Spacer(Modifier.height(14.dp))
                for (r in 0..6) {
                    Box(modifier = Modifier.height(cellDp), contentAlignment = Alignment.CenterStart) {
                        val lbl = when (r) {
                            1 -> "Mon"
                            3 -> "Wed"
                            5 -> "Fri"
                            else -> ""
                        }
                        if (lbl.isNotEmpty()) {
                            Text(
                                text = lbl,
                                color = VibeColors.TextFaint,
                                fontFamily = FontFamily.Monospace,
                                fontSize = 9.sp,
                            )
                        }
                    }
                }
            }
            Column(modifier = Modifier.horizontalScroll(scroll)) {
                Box(modifier = Modifier.width(gridWidthDp).height(14.dp)) {
                    hm.months.forEach { m ->
                        Text(
                            text = m.name,
                            color = VibeColors.TextMute,
                            fontFamily = FontFamily.Monospace,
                            fontSize = 9.sp,
                            modifier = Modifier.padding(start = pitchDp * m.col),
                        )
                    }
                }
                Spacer(Modifier.height(4.dp))
                Canvas(
                    modifier = Modifier
                        .width(gridWidthDp)
                        .height(pitchDp * 7 - gapDp),
                ) {
                    val cellPx = cellDp.toPx()
                    val pitchPx = pitchDp.toPx()
                    val rad = CornerRadius(2.5.dp.toPx(), 2.5.dp.toPx())
                    hm.weeks.forEachIndexed { wIdx, col ->
                        val x = wIdx * pitchPx
                        col.forEachIndexed { dIdx, lvl ->
                            if (lvl < 0) return@forEachIndexed
                            val y = dIdx * pitchPx
                            drawRoundRect(
                                color = heatColors[lvl.coerceIn(0, 4)],
                                topLeft = Offset(x, y),
                                size = Size(cellPx, cellPx),
                                cornerRadius = rad,
                            )
                        }
                    }
                }
            }
        }
        Spacer(Modifier.height(10.dp))
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween,
        ) {
            Text(
                text = "${hm.activeDays} active days · ${hm.totalHours}",
                color = VibeColors.TextSoft,
                fontFamily = FontFamily.Monospace,
                fontSize = 11.sp,
            )
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(3.dp),
            ) {
                Text("Less", color = VibeColors.TextMute, fontFamily = FontFamily.Monospace, fontSize = 10.sp)
                heatColors.forEach { c ->
                    Box(
                        modifier = Modifier
                            .size(9.dp)
                            .clip(RoundedCornerShape(2.dp))
                            .background(c),
                    )
                }
                Text("More", color = VibeColors.TextMute, fontFamily = FontFamily.Monospace, fontSize = 10.sp)
            }
        }
    }
}

@Composable
private fun StatGrid(dash: MobileDashboard) {
    val s = dash.stats
    Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            MiniStatCard(
                label = "Tokens",
                value = s.tokens,
                meta = "${s.cachePct} cached · ${s.freshTokens} fresh",
                modifier = Modifier.weight(1f),
            )
            MiniStatCard(
                label = "API Equivalent",
                value = s.cost,
                meta = "${s.todayCost} today · ${s.allCost} all",
                modifier = Modifier.weight(1f),
            )
        }
        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            MiniStatCard(
                label = "Streak",
                value = "${s.streak}d",
                meta = "Best ${s.longestStreak}d · Day ${s.daysSinceFirst}",
                modifier = Modifier.weight(1f),
            )
            MiniStatCard(
                label = "Dual Wielding",
                value = s.dualHours,
                meta = "${s.dualPct} of active time",
                modifier = Modifier.weight(1f),
            )
        }
    }
}

@Composable
private fun MiniStatCard(label: String, value: String, meta: String, modifier: Modifier = Modifier) {
    GlassCard(modifier = modifier, padding = 14.dp) {
        Text(text = label, color = VibeColors.TextMute, fontSize = 11.sp, fontWeight = FontWeight.Medium)
        Spacer(Modifier.height(4.dp))
        Text(
            text = value,
            color = VibeColors.Text,
            fontSize = 22.sp,
            fontWeight = FontWeight.Bold,
            fontFamily = FontFamily.Monospace,
        )
        Spacer(Modifier.height(2.dp))
        Text(
            text = meta,
            color = VibeColors.TextMute,
            fontSize = 11.sp,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
    }
}

@Composable
private fun QuotasCard(q: DashboardQuotasView) {
    GlassCard {
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text(
                text = "Usage quotas",
                color = VibeColors.Text,
                fontSize = 14.sp,
                fontWeight = FontWeight.SemiBold,
                modifier = Modifier.weight(1f),
            )
            if (q.agyPlan.isNotBlank()) {
                Text(text = q.agyPlan, color = VibeColors.TextMute, fontSize = 11.sp)
            }
        }
        Spacer(Modifier.height(12.dp))

        Text("Claude Code", color = VibeColors.TextSoft, fontSize = 12.sp, fontWeight = FontWeight.SemiBold)
        Spacer(Modifier.height(6.dp))
        if (q.claudeBars.isNotEmpty()) {
            q.claudeBars.forEach { QuotaBarRow(it, isAgy = false) }
        } else if (q.claudeHint.isNotBlank()) {
            Text(q.claudeHint, color = VibeColors.TextMute, fontSize = 12.sp)
        }

        Spacer(Modifier.height(12.dp))
        Text("Antigravity", color = VibeColors.TextSoft, fontSize = 12.sp, fontWeight = FontWeight.SemiBold)
        Spacer(Modifier.height(6.dp))
        if (q.agyBars.isNotEmpty()) {
            q.agyBars.forEach { QuotaBarRow(it, isAgy = true) }
        }
        if (q.agyHint.isNotBlank()) {
            Text(q.agyHint, color = VibeColors.TextMute, fontSize = 12.sp)
        }
    }
}

@Composable
private fun QuotaBarRow(bar: QuotaBarView, isAgy: Boolean) {
    Column(modifier = Modifier.padding(bottom = 8.dp)) {
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text(bar.label, color = VibeColors.TextSoft, fontSize = 12.sp, modifier = Modifier.weight(1f))
            Text(
                text = bar.value,
                color = VibeColors.Text,
                fontFamily = FontFamily.Monospace,
                fontSize = 12.sp,
                fontWeight = FontWeight.SemiBold,
            )
            if (bar.reset.isNotBlank()) {
                Spacer(Modifier.width(8.dp))
                Text(bar.reset, color = VibeColors.TextMute, fontSize = 11.sp)
            }
        }
        Spacer(Modifier.height(4.dp))
        LinearProgressIndicator(
            progress = { (bar.pct / 100f).coerceIn(0f, 1f) },
            modifier = Modifier
                .fillMaxWidth()
                .height(6.dp)
                .clip(RoundedCornerShape(4.dp)),
            color = quotaColor(bar.level, isAgy = isAgy),
            trackColor = Color(0x1EFFFFFF),
        )
    }
}

@Composable
private fun GoalsBudgetCard(q: DashboardQuotasView) {
    GlassCard {
        Text("Goals & monthly budget", color = VibeColors.Text, fontSize = 14.sp, fontWeight = FontWeight.SemiBold)
        Spacer(Modifier.height(10.dp))
        if (q.goals.isEmpty()) {
            Text("No daily or weekly coding goals configured yet.", color = VibeColors.TextMute, fontSize = 12.sp)
        } else {
            q.goals.forEach { g ->
                Column(modifier = Modifier.padding(bottom = 8.dp)) {
                    Row(modifier = Modifier.fillMaxWidth()) {
                        Text(g.label, color = VibeColors.TextSoft, fontSize = 12.sp, modifier = Modifier.weight(1f))
                        Text(
                            text = "${g.detail} · ${g.pct}%" + if (g.met) " ✓" else "",
                            color = if (g.met) VibeColors.Green else VibeColors.Text,
                            fontFamily = FontFamily.Monospace,
                            fontSize = 12.sp,
                        )
                    }
                    Spacer(Modifier.height(4.dp))
                    LinearProgressIndicator(
                        progress = { (g.bar / 100f).coerceIn(0f, 1f) },
                        modifier = Modifier
                            .fillMaxWidth()
                            .height(6.dp)
                            .clip(RoundedCornerShape(4.dp)),
                        color = if (g.met) VibeColors.Green else VibeColors.Text,
                        trackColor = Color(0x1EFFFFFF),
                    )
                }
            }
        }
        Spacer(Modifier.height(6.dp))
        Row(modifier = Modifier.fillMaxWidth()) {
            Text("Monthly spend", color = VibeColors.TextSoft, fontSize = 12.sp, modifier = Modifier.weight(1f))
            Text(
                text = if (q.hasBudget) "${q.budgetMtd} / ${q.budgetCap} · ${q.budgetPct}%" else "${q.budgetMtd} this month",
                color = if (q.hasBudget) quotaColor(q.budgetLevel) else VibeColors.Text,
                fontFamily = FontFamily.Monospace,
                fontSize = 12.sp,
            )
        }
        if (q.hasBudget) {
            Spacer(Modifier.height(4.dp))
            LinearProgressIndicator(
                progress = { (q.budgetBar / 100f).coerceIn(0f, 1f) },
                modifier = Modifier
                    .fillMaxWidth()
                    .height(6.dp)
                    .clip(RoundedCornerShape(4.dp)),
                color = quotaColor(q.budgetLevel),
                trackColor = Color(0x1EFFFFFF),
            )
        }
    }
}

@Composable
private fun ModelsAndLanguagesCard(dash: MobileDashboard) {
    GlassCard {
        if (dash.models.isNotEmpty()) {
            Text("Models", color = VibeColors.Text, fontSize = 14.sp, fontWeight = FontWeight.SemiBold)
            Spacer(Modifier.height(8.dp))
            dash.models.forEach { m ->
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(vertical = 3.dp),
                ) {
                    Text(m.name, color = VibeColors.TextSoft, fontSize = 12.sp, modifier = Modifier.weight(1f))
                    Text(
                        text = "${m.cost} · ${m.pct}%",
                        color = VibeColors.Text,
                        fontFamily = FontFamily.Monospace,
                        fontSize = 12.sp,
                    )
                }
            }
        }
        if (dash.models.isNotEmpty() && dash.languages.isNotEmpty()) {
            Spacer(Modifier.height(14.dp))
        }
        if (dash.languages.isNotEmpty()) {
            Text("Languages", color = VibeColors.Text, fontSize = 14.sp, fontWeight = FontWeight.SemiBold)
            Spacer(Modifier.height(8.dp))
            dash.languages.forEach { l ->
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(vertical = 3.dp),
                ) {
                    Text(l.name, color = VibeColors.TextSoft, fontSize = 12.sp, modifier = Modifier.weight(1f))
                    Text(
                        text = "${l.edits} edits · ${l.pct}%",
                        color = VibeColors.Text,
                        fontFamily = FontFamily.Monospace,
                        fontSize = 12.sp,
                    )
                }
            }
        }
    }
}

@Composable
private fun RankCard(title: String, subtitle: String, rows: List<MobileRankRow>) {
    GlassCard {
        Row(modifier = Modifier.fillMaxWidth()) {
            Text(title, color = VibeColors.Text, fontSize = 14.sp, fontWeight = FontWeight.SemiBold, modifier = Modifier.weight(1f))
            Text(subtitle, color = VibeColors.TextMute, fontSize = 11.sp)
        }
        Spacer(Modifier.height(8.dp))
        rows.forEach { r ->
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(vertical = 3.dp),
            ) {
                Text(
                    text = r.name,
                    color = VibeColors.TextSoft,
                    fontSize = 12.sp,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f),
                )
                Text(
                    text = r.value,
                    color = VibeColors.Text,
                    fontFamily = FontFamily.Monospace,
                    fontSize = 12.sp,
                )
            }
        }
    }
}

@Composable
private fun AchievementsCard(dash: MobileDashboard) {
    GlassCard {
        Row(modifier = Modifier.fillMaxWidth()) {
            Text("Achievements", color = VibeColors.Text, fontSize = 14.sp, fontWeight = FontWeight.SemiBold, modifier = Modifier.weight(1f))
            Text(
                text = "${dash.achievements.unlocked} / ${dash.achievements.total}",
                color = VibeColors.TextMute,
                fontFamily = FontFamily.Monospace,
                fontSize = 12.sp,
            )
        }
        Spacer(Modifier.height(10.dp))
        dash.achievements.items.forEach { a ->
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(vertical = 4.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Text(a.icon, fontSize = 16.sp)
                Spacer(Modifier.width(10.dp))
                Column(modifier = Modifier.weight(1f)) {
                    Text(
                        text = a.title,
                        color = if (a.unlocked) VibeColors.Text else VibeColors.TextMute,
                        fontSize = 13.sp,
                        fontWeight = FontWeight.Medium,
                    )
                    Text(text = a.sub, color = VibeColors.TextMute, fontSize = 11.sp)
                }
                Text(
                    text = if (a.unlocked) "Unlocked" else "Locked",
                    color = if (a.unlocked) VibeColors.Green else VibeColors.TextFaint,
                    fontSize = 11.sp,
                )
            }
        }
    }
}
