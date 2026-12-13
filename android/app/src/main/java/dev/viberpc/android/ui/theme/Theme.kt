package dev.viberpc.android.ui.theme

import android.os.Build
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.ColorScheme
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.dynamicDarkColorScheme
import androidx.compose.material3.dynamicLightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.ReadOnlyComposable
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp

/**
 * The app's color tokens. The vibe palette is VibeNotch's built-in "mono"
 * glass (macos/VibeNotch/Sources/VibeNotch/Theme.swift, `NotchTheme.mono`):
 * fg / fg-dim / faint text, a white `veil` fill with a thin `edge`, and the
 * same status hues. On Android 12+ the neutrals and the accent come from the
 * wallpaper (Material You) instead; the status hues stay the notch's.
 */
@Immutable
data class VibePalette(
    val bg: Color,
    val bgTop: Color,
    val surface: Color,
    val surfaceElevated: Color,
    val fg: Color,
    val fgSoft: Color,
    val fgDim: Color,
    val faint: Color,
    val edge: Color,
    val edgeSoft: Color,
    val edgeStrong: Color,
    val veil: Color,
    val veil2: Color,
    val accent: Color,
    val onAccent: Color,
    val green: Color,
    val yellow: Color,
    val orange: Color,
    val red: Color,
    val blue: Color,
    val magenta: Color,
    val pink: Color,
)

/** NotchTheme.mono, plus the app's near-black backgrounds. */
val VibeMonoPalette = VibePalette(
    bg = Color(0xFF08090B),
    bgTop = Color(0xFF15171C),
    surface = Color(0xFF111319),
    surfaceElevated = Color(0xFF181B23),
    fg = Color(0xFFF5F5F5),         // white 0.96
    fgSoft = Color(0xFFCCCCCC),     // white 0.80
    fgDim = Color(0xFFA8A8A8),      // white 0.66
    faint = Color(0xFF6B6B6B),      // white 0.42
    edge = Color(0x1FFFFFFF),       // white 12%
    edgeSoft = Color(0x14FFFFFF),
    edgeStrong = Color(0x48FFFFFF),
    veil = Color(0x0FFFFFFF),       // white 6%
    veil2 = Color(0x1CFFFFFF),      // white 11%
    accent = Color(0xFFF2F2F2),     // white 0.95
    onAccent = Color(0xFF0A0A0A),   // white 0.04
    green = Color(0xFF4ADE80),
    yellow = Color(0xFFFACC14),
    orange = Color(0xFFFA913D),
    red = Color(0xFFF77070),
    blue = Color(0xFF8CADFF),
    magenta = Color(0xFFD694FA),
    pink = Color(0xFFF585B8),
)

/** Deeper status hues so they still read on a light Material You surface. */
private val LightStatus = VibeMonoPalette.copy(
    green = Color(0xFF16A34A),
    yellow = Color(0xFFB45309),
    orange = Color(0xFFEA580C),
    red = Color(0xFFDC2626),
    blue = Color(0xFF2563EB),
    magenta = Color(0xFF9333EA),
    pink = Color(0xFFDB2777),
)

/** The notch's glass recipe (veil fill, thin edge) over a Material You scheme. */
private fun dynamicPalette(cs: ColorScheme, dark: Boolean): VibePalette {
    val status = if (dark) VibeMonoPalette else LightStatus
    val ink = cs.onSurface
    return status.copy(
        bg = cs.surface,
        bgTop = cs.surfaceContainer,
        surface = cs.surfaceContainerLow,
        surfaceElevated = cs.surfaceContainerHigh,
        fg = ink,
        fgSoft = cs.onSurfaceVariant,
        fgDim = cs.onSurfaceVariant.copy(alpha = 0.8f),
        faint = cs.outline,
        edge = ink.copy(alpha = 0.12f),
        edgeSoft = ink.copy(alpha = 0.08f),
        edgeStrong = ink.copy(alpha = 0.28f),
        veil = ink.copy(alpha = 0.06f),
        veil2 = ink.copy(alpha = 0.11f),
        accent = cs.primary,
        onAccent = cs.onPrimary,
    )
}

val LocalVibePalette = staticCompositionLocalOf { VibeMonoPalette }

/** Shorthand for the current [VibePalette], named like the app's older constants. */
object VibeColors {
    val Bg: Color @Composable @ReadOnlyComposable get() = LocalVibePalette.current.bg
    val BgTop: Color @Composable @ReadOnlyComposable get() = LocalVibePalette.current.bgTop
    val Surface: Color @Composable @ReadOnlyComposable get() = LocalVibePalette.current.surface
    val SurfaceElevated: Color @Composable @ReadOnlyComposable get() = LocalVibePalette.current.surfaceElevated
    val Border: Color @Composable @ReadOnlyComposable get() = LocalVibePalette.current.edge
    val BorderSoft: Color @Composable @ReadOnlyComposable get() = LocalVibePalette.current.edgeSoft
    val BorderStrong: Color @Composable @ReadOnlyComposable get() = LocalVibePalette.current.edgeStrong
    val Veil: Color @Composable @ReadOnlyComposable get() = LocalVibePalette.current.veil
    val Veil2: Color @Composable @ReadOnlyComposable get() = LocalVibePalette.current.veil2
    val Text: Color @Composable @ReadOnlyComposable get() = LocalVibePalette.current.fg
    val TextSoft: Color @Composable @ReadOnlyComposable get() = LocalVibePalette.current.fgSoft
    val TextMute: Color @Composable @ReadOnlyComposable get() = LocalVibePalette.current.fgDim
    val TextFaint: Color @Composable @ReadOnlyComposable get() = LocalVibePalette.current.faint
    val Silver: Color @Composable @ReadOnlyComposable get() = LocalVibePalette.current.fgSoft
    val Accent: Color @Composable @ReadOnlyComposable get() = LocalVibePalette.current.accent
    val OnAccent: Color @Composable @ReadOnlyComposable get() = LocalVibePalette.current.onAccent
    val Green: Color @Composable @ReadOnlyComposable get() = LocalVibePalette.current.green
    val Amber: Color @Composable @ReadOnlyComposable get() = LocalVibePalette.current.yellow
    val Coral: Color @Composable @ReadOnlyComposable get() = LocalVibePalette.current.red
    val AgyBlue: Color @Composable @ReadOnlyComposable get() = LocalVibePalette.current.blue
    val ClaudeOrange: Color @Composable @ReadOnlyComposable get() = LocalVibePalette.current.orange
}

private val VibeDarkScheme = darkColorScheme(
    primary = VibeMonoPalette.accent,
    onPrimary = VibeMonoPalette.onAccent,
    secondary = VibeMonoPalette.fgSoft,
    onSecondary = VibeMonoPalette.onAccent,
    background = VibeMonoPalette.bg,
    onBackground = VibeMonoPalette.fg,
    surface = VibeMonoPalette.surface,
    onSurface = VibeMonoPalette.fg,
    surfaceVariant = VibeMonoPalette.surfaceElevated,
    onSurfaceVariant = VibeMonoPalette.fgSoft,
    outline = VibeMonoPalette.edge,
    error = VibeMonoPalette.red,
)

/**
 * Material You on Android 12+ (following the system's light or dark mode),
 * the notch's mono glass below that or with [dynamicColor] off.
 */
@Composable
fun VibeRpcTheme(
    darkTheme: Boolean = isSystemInDarkTheme(),
    dynamicColor: Boolean = true,
    content: @Composable () -> Unit,
) {
    val useDynamic = dynamicColor && Build.VERSION.SDK_INT >= Build.VERSION_CODES.S
    val scheme: ColorScheme
    val palette: VibePalette
    if (useDynamic) {
        val context = LocalContext.current
        scheme = if (darkTheme) dynamicDarkColorScheme(context) else dynamicLightColorScheme(context)
        palette = dynamicPalette(scheme, darkTheme)
    } else {
        scheme = VibeDarkScheme
        palette = VibeMonoPalette
    }
    CompositionLocalProvider(LocalVibePalette provides palette) {
        MaterialTheme(
            colorScheme = scheme,
            content = content,
        )
    }
}

/** Numbers and labels in the notch's monospaced face. */
val VibeMono: FontFamily = FontFamily.Monospace

@Composable
fun GlassCard(
    modifier: Modifier = Modifier,
    padding: Dp = 16.dp,
    borderColor: Color = VibeColors.Border,
    content: @Composable ColumnScope.() -> Unit,
) {
    val shape = RoundedCornerShape(IslandRadius)
    Surface(
        modifier = modifier,
        shape = shape,
        color = Color.Transparent,
        border = BorderStroke(1.dp, borderColor),
    ) {
        Column(
            modifier = Modifier
                .background(VibeColors.Veil)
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

/** Island corner radius: the notch's 12 pt islands. */
val IslandRadius: Dp = 12.dp

/** Buttons and chips: the notch's 8 pt control radius. */
val ControlRadius: Dp = 8.dp

/** Live-activity color per status, as NotchTheme.statusColor. */
@Composable
@ReadOnlyComposable
fun statusColor(status: String): Color {
    val p = LocalVibePalette.current
    return when (status.lowercase()) {
        "working", "trigger" -> p.green
        "thinking" -> p.blue
        "compacting" -> p.magenta
        "dual" -> p.pink
        "notification" -> p.yellow
        "shipped" -> p.accent
        else -> p.faint
    }
}

@Composable
@ReadOnlyComposable
fun quotaColor(level: String, isAgy: Boolean = false): Color {
    val p = LocalVibePalette.current
    return when (level) {
        "crit", "over" -> p.red
        "warn" -> p.yellow
        else -> if (isAgy) p.blue else p.fg.copy(alpha = 0.85f)
    }
}
