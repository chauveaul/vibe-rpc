package dev.viberpc.android.widget

import android.content.Context
import android.graphics.Bitmap
import android.graphics.BlurMaskFilter
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.Paint
import android.graphics.RectF
import android.graphics.Typeface
import dev.viberpc.android.model.MobileHeatmapView
import kotlin.math.max
import kotlin.math.min

/**
 * Renders the monochrome Last-12-Months activity heatmap and legend to crisp
 * high-DPI Bitmaps for the Android Home Screen Widget, matching dashboard.css:
 *   l0: rgba(255,255,255,0.06)
 *   l1: rgba(255,255,255,0.20)
 *   l2: rgba(255,255,255,0.42)
 *   l3: rgba(255,255,255,0.68)
 *   l4: #F5F5F7 (+ subtle white glow)
 */
object HeatmapRenderer {
    private val levelColors = intArrayOf(
        Color.argb(18, 255, 255, 255),  // 0: empty
        Color.argb(54, 255, 255, 255),  // 1: l1
        Color.argb(110, 255, 255, 255), // 2: l2
        Color.argb(176, 255, 255, 255), // 3: l3
        Color.rgb(245, 245, 247),       // 4: l4 (#F5F5F7)
    )

    fun renderGrid(
        context: Context,
        heatmap: MobileHeatmapView?,
        widthDp: Int,
        heightDp: Int,
    ): Bitmap {
        val density = context.resources.displayMetrics.density.coerceIn(1.5f, 3.0f)
        val wPx = (widthDp.coerceIn(220, 560) * density).toInt()
        val hPx = (heightDp.coerceIn(66, 220) * density).toInt()

        val bmp = Bitmap.createBitmap(wPx, hPx, Bitmap.Config.ARGB_8888)
        val canvas = Canvas(bmp)

        val totalWeeks = heatmap?.weeks?.size ?: 53
        val weeks = if (heatmap != null && heatmap.weeks.isNotEmpty()) {
            heatmap.weeks
        } else {
            List(53) { List(7) { 0 } }
        }

        val leftLabelW = 24f * density
        val topLabelH = 14f * density
        val padRight = 3f * density
        val padBottom = 2f * density

        val availW = (wPx - leftLabelW - padRight).coerceAtLeast(100f)
        val availH = (hPx - topLabelH - padBottom).coerceAtLeast(42f)

        // Fit all 53 weeks cleanly when width allows; if the widget is narrow,
        // keep cells crisp (>= 4.5dp) and show the most recent trailing weeks.
        val minPitch = 4.6f * density
        val maxVisibleCols = max(16, (availW / minPitch).toInt())
        val visibleCount = min(totalWeeks, maxVisibleCols)
        val startCol = totalWeeks - visibleCount

        val pitchX = availW / visibleCount
        val pitchY = availH / 7f
        val pitch = min(pitchX, pitchY)
        val gap = (pitch * 0.22f).coerceIn(1.2f * density, 3.2f * density)
        val cellSize = (pitch - gap).coerceAtLeast(2.5f * density)
        val radius = (cellSize * 0.25f).coerceIn(1.5f * density, 3.5f * density)

        val gridW = visibleCount * pitch - gap
        val gridH = 7f * pitch - gap
        val originX = leftLabelW + (availW - gridW) / 2f
        val originY = topLabelH + (availH - gridH) / 2f

        // Month labels across top
        val monthPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
            color = Color.rgb(140, 144, 153) // #8C9099
            textSize = (8.5f * density).coerceAtMost(topLabelH * 0.78f)
            typeface = Typeface.MONOSPACE
        }
        var lastLabelEndX = -100f
        heatmap?.months.orEmpty().forEach { m ->
            if (m.col < startCol) return@forEach
            val relCol = m.col - startCol
            val x = originX + relCol * pitch
            val textW = monthPaint.measureText(m.name)
            if (x > lastLabelEndX + 4f * density && x + textW <= wPx) {
                canvas.drawText(m.name, x, originY - 4f * density, monthPaint)
                lastLabelEndX = x + textW
            }
        }

        // Weekday labels on left (Mon=1, Wed=3, Fri=5)
        val dayPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
            color = Color.rgb(104, 108, 118)
            textSize = (8f * density).coerceAtMost(cellSize * 1.15f)
            typeface = Typeface.MONOSPACE
            textAlign = Paint.Align.RIGHT
        }
        val fm = dayPaint.fontMetrics
        val textCenterOffset = -(fm.ascent + fm.descent) / 2f
        listOf(1 to "Mon", 3 to "Wed", 5 to "Fri").forEach { (row, label) ->
            val cy = originY + row * pitch + cellSize / 2f
            canvas.drawText(label, originX - 4f * density, cy + textCenterOffset, dayPaint)
        }

        val cellPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply { style = Paint.Style.FILL }
        val glowPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
            style = Paint.Style.FILL
            color = Color.argb(110, 255, 255, 255)
            maskFilter = BlurMaskFilter(3f * density, BlurMaskFilter.Blur.NORMAL)
        }
        val rect = RectF()

        for (i in 0 until visibleCount) {
            val col = weeks[startCol + i]
            val x = originX + i * pitch
            for (d in 0 until min(7, col.size)) {
                val lvl = col[d]
                if (lvl < 0) continue // future placeholder
                val y = originY + d * pitch
                rect.set(x, y, x + cellSize, y + cellSize)
                val clamped = lvl.coerceIn(0, 4)
                if (clamped == 4) {
                    canvas.drawRoundRect(rect, radius, radius, glowPaint)
                }
                cellPaint.color = levelColors[clamped]
                canvas.drawRoundRect(rect, radius, radius, cellPaint)
            }
        }

        return bmp
    }

    fun renderLegend(context: Context): Bitmap {
        val density = context.resources.displayMetrics.density.coerceIn(1.5f, 3.0f)
        val textPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
            color = Color.rgb(140, 144, 153)
            textSize = 9f * density
            typeface = Typeface.MONOSPACE
        }
        val lessW = textPaint.measureText("Less")
        val moreW = textPaint.measureText("More")
        val sq = 7.5f * density
        val gap = 2.5f * density
        val sideGap = 4.5f * density
        val totalW = (lessW + sideGap + 5 * sq + 4 * gap + sideGap + moreW + 2f * density).toInt()
        val totalH = (12f * density).toInt()

        val bmp = Bitmap.createBitmap(totalW, totalH, Bitmap.Config.ARGB_8888)
        val canvas = Canvas(bmp)
        val fm = textPaint.fontMetrics
        val baseline = totalH / 2f - (fm.ascent + fm.descent) / 2f

        canvas.drawText("Less", 0f, baseline, textPaint)
        var x = lessW + sideGap
        val top = (totalH - sq) / 2f
        val r = 2f * density
        val paint = Paint(Paint.ANTI_ALIAS_FLAG).apply { style = Paint.Style.FILL }
        val rect = RectF()
        for (lvl in 0..4) {
            paint.color = levelColors[lvl]
            rect.set(x, top, x + sq, top + sq)
            canvas.drawRoundRect(rect, r, r, paint)
            x += sq + gap
        }
        canvas.drawText("More", x - gap + sideGap, baseline, textPaint)
        return bmp
    }
}
