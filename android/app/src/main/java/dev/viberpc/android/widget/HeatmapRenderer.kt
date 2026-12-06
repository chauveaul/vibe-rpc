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
import kotlin.math.floor
import kotlin.math.max
import kotlin.math.min

/**
 * Renders the monochrome activity heatmap and legend to crisp high-DPI Bitmaps
 * for the Android Home Screen Widget, matching dashboard.css:
 *   l0: rgba(255,255,255,0.06)
 *   l1: rgba(255,255,255,0.20)
 *   l2: rgba(255,255,255,0.42)
 *   l3: rgba(255,255,255,0.68)
 *   l4: #F5F5F7 (+ subtle white glow)
 *
 * Cells automatically size to fill the widget's full height and edge-to-edge
 * width so squares stay large and readable on phone home screens (showing the
 * most recent weeks that fit cleanly, up to all 53 weeks on wide layouts).
 */
object HeatmapRenderer {
    private val levelColors = intArrayOf(
        Color.argb(20, 255, 255, 255),  // 0: empty
        Color.argb(56, 255, 255, 255),  // 1: l1
        Color.argb(114, 255, 255, 255), // 2: l2
        Color.argb(180, 255, 255, 255), // 3: l3
        Color.rgb(245, 245, 247),       // 4: l4 (#F5F5F7)
    )

    data class RenderedHeatmap(
        val bitmap: Bitmap,
        val visibleWeeks: Int,
        val totalWeeks: Int,
    )

    fun renderGrid(
        context: Context,
        heatmap: MobileHeatmapView?,
        widthDp: Int,
        heightDp: Int,
    ): RenderedHeatmap {
        val density = context.resources.displayMetrics.density.coerceIn(2.0f, 3.0f)
        val wPx = (widthDp.coerceIn(240, 640) * density).toInt()
        val hPx = (heightDp.coerceIn(72, 260) * density).toInt()

        val bmp = Bitmap.createBitmap(wPx, hPx, Bitmap.Config.ARGB_8888)
        val canvas = Canvas(bmp)

        val weeks = if (heatmap != null && heatmap.weeks.isNotEmpty()) {
            heatmap.weeks
        } else {
            List(53) { List(7) { 0 } }
        }
        val totalWeeks = weeks.size

        val leftLabelW = 24f * density
        val topLabelH = 16f * density
        val padRight = 2f * density
        val padBottom = 2f * density

        val availW = (wPx - leftLabelW - padRight).coerceAtLeast(120f)
        val availH = (hPx - topLabelH - padBottom).coerceAtLeast(48f)

        // Fill vertical space with crisp, chunky squares (9dp–15dp pitch) and
        // show as many trailing weeks as fit edge-to-edge across availW.
        val heightPitch = (availH / 7f).coerceIn(8.5f * density, 15.5f * density)
        val colsByHeight = max(12, floor(availW / heightPitch).toInt())
        val visibleCount = min(totalWeeks, colsByHeight)
        val startCol = totalWeeks - visibleCount

        // Recompute exact pitch so the visible columns span 100% of availW
        // without exceeding availH.
        val pitch = min(availW / visibleCount, availH / 7f)
        val gap = (pitch * 0.20f).coerceIn(1.8f * density, 3.4f * density)
        val cellSize = (pitch - gap).coerceAtLeast(4f * density)
        val radius = (cellSize * 0.26f).coerceIn(2f * density, 4f * density)

        val gridW = visibleCount * pitch - gap
        val gridH = 7f * pitch - gap
        val originX = leftLabelW + (availW - gridW) / 2f
        val originY = topLabelH + (availH - gridH) / 2f

        // Month labels across top
        val monthPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
            color = Color.rgb(156, 160, 170)
            textSize = (10f * density).coerceAtMost(topLabelH * 0.78f)
            typeface = Typeface.MONOSPACE
        }
        var lastLabelEndX = -100f
        heatmap?.months.orEmpty().forEach { m ->
            if (m.col < startCol) return@forEach
            val relCol = m.col - startCol
            val x = originX + relCol * pitch
            val textW = monthPaint.measureText(m.name)
            if (x > lastLabelEndX + 5f * density && x + textW <= wPx) {
                canvas.drawText(m.name, x, originY - 5f * density, monthPaint)
                lastLabelEndX = x + textW
            }
        }

        // Weekday labels on left (Mon=1, Wed=3, Fri=5)
        val dayPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
            color = Color.rgb(120, 124, 134)
            textSize = (9.5f * density).coerceAtMost(cellSize * 1.05f)
            typeface = Typeface.MONOSPACE
            textAlign = Paint.Align.RIGHT
        }
        val fm = dayPaint.fontMetrics
        val textCenterOffset = -(fm.ascent + fm.descent) / 2f
        listOf(1 to "Mon", 3 to "Wed", 5 to "Fri").forEach { (row, label) ->
            val cy = originY + row * pitch + cellSize / 2f
            canvas.drawText(label, originX - 5f * density, cy + textCenterOffset, dayPaint)
        }

        val cellPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply { style = Paint.Style.FILL }
        val glowPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
            style = Paint.Style.FILL
            color = Color.argb(120, 255, 255, 255)
            maskFilter = BlurMaskFilter(3.5f * density, BlurMaskFilter.Blur.NORMAL)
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

        return RenderedHeatmap(bitmap = bmp, visibleWeeks = visibleCount, totalWeeks = totalWeeks)
    }

    fun renderLegend(context: Context): Bitmap {
        val density = context.resources.displayMetrics.density.coerceIn(2.0f, 3.0f)
        val textPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
            color = Color.rgb(140, 144, 153)
            textSize = 9.5f * density
            typeface = Typeface.MONOSPACE
        }
        val lessW = textPaint.measureText("Less")
        val moreW = textPaint.measureText("More")
        val sq = 8.5f * density
        val gap = 2.5f * density
        val sideGap = 5f * density
        val totalW = (lessW + sideGap + 5 * sq + 4 * gap + sideGap + moreW + 2f * density).toInt()
        val totalH = (13f * density).toInt()

        val bmp = Bitmap.createBitmap(totalW, totalH, Bitmap.Config.ARGB_8888)
        val canvas = Canvas(bmp)
        val fm = textPaint.fontMetrics
        val baseline = totalH / 2f - (fm.ascent + fm.descent) / 2f

        canvas.drawText("Less", 0f, baseline, textPaint)
        var x = lessW + sideGap
        val top = (totalH - sq) / 2f
        val r = 2.2f * density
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
