package dev.viberpc.android.ui.theme

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.darkColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp

object VibeColors {
    val Bg = Color(0xFF08090B)
    val BgTop = Color(0xFF15171C)
    val Surface = Color(0xFF111319)
    val SurfaceElevated = Color(0xFF181B23)
    val Border = Color(0x24FFFFFF)
    val BorderSoft = Color(0x14FFFFFF)
    val BorderStrong = Color(0x48FFFFFF)
    val Text = Color(0xFFF5F5F7)
    val TextSoft = Color(0xFFC7CAD1)
    val TextMute = Color(0xFF8C9099)
    val TextFaint = Color(0xFF5E626B)
    val Silver = Color(0xFFD4D7DE)
    val Green = Color(0xFF4ADE80)
    val Amber = Color(0xFFFACC15)
    val Coral = Color(0xFFF87171)
    val AgyBlue = Color(0xFF60A5FA)
    val ClaudeOrange = Color(0xFFFB923C)
}

private val VibeDarkScheme = darkColorScheme(
    primary = VibeColors.Text,
    onPrimary = Color(0xFF0A0B0E),
    secondary = VibeColors.Silver,
    onSecondary = Color(0xFF0A0B0E),
    background = VibeColors.Bg,
    onBackground = VibeColors.Text,
    surface = VibeColors.Surface,
    onSurface = VibeColors.Text,
    surfaceVariant = VibeColors.SurfaceElevated,
    onSurfaceVariant = VibeColors.TextSoft,
    outline = VibeColors.Border,
    error = VibeColors.Coral,
)

@Composable
fun VibeRpcTheme(content: @Composable () -> Unit) {
    MaterialTheme(
        colorScheme = VibeDarkScheme,
        content = content,
    )
}

@Composable
fun GlassCard(
    modifier: Modifier = Modifier,
    padding: Dp = 16.dp,
    borderColor: Color = VibeColors.Border,
    content: @Composable ColumnScope.() -> Unit,
) {
    val shape = RoundedCornerShape(18.dp)
    Surface(
        modifier = modifier,
        shape = shape,
        color = Color.Transparent,
        border = BorderStroke(1.dp, borderColor),
    ) {
        Column(
            modifier = Modifier
                .background(
                    Brush.linearGradient(
                        colors = listOf(
                            Color(0x14FFFFFF),
                            Color(0x07FFFFFF),
                            Color(0x0BFFFFFF),
                        ),
                    ),
                )
                .padding(padding),
            content = content,
        )
    }
}

@Composable
fun StatusDot(color: Color, size: Dp = 8.dp, modifier: Modifier = Modifier) {
    Box(
        modifier = modifier
            .size(size)
            .clip(CircleShape)
            .background(color),
    )
}

fun statusColor(status: String): Color = when (status.lowercase()) {
    "working", "thinking", "shipped", "dual", "trigger" -> VibeColors.Green
    "notification", "compacting" -> VibeColors.Amber
    else -> VibeColors.TextMute
}

fun quotaColor(level: String, isAgy: Boolean = false): Color = when (level) {
    "crit", "over" -> VibeColors.Coral
    "warn" -> VibeColors.Amber
    else -> if (isAgy) VibeColors.AgyBlue else VibeColors.Text
}
