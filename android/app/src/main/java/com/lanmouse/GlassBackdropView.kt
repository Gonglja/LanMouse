package com.lanmouse

import android.content.Context
import android.graphics.Bitmap
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.Paint
import android.graphics.RadialGradient
import android.graphics.Rect
import android.graphics.Shader
import android.util.AttributeSet
import android.view.View

/** Draws the app background with soft green glows blurred into a cached bitmap. */
class GlassBackdropView @JvmOverloads constructor(
    context: Context,
    attrs: AttributeSet? = null,
) : View(context, attrs) {
    private var cache: Bitmap? = null
    private val paint = Paint(Paint.FILTER_BITMAP_FLAG)
    private val dst = Rect()

    override fun onDraw(canvas: Canvas) {
        val w = width
        val h = height
        if (w <= 0 || h <= 0) return
        val bitmap = cache ?: buildCache(w, h).also { cache = it }
        dst.set(0, 0, w, h)
        canvas.drawBitmap(bitmap, null, dst, paint)
    }

    private fun buildCache(w: Int, h: Int): Bitmap {
        val bw = maxOf(1, w / 2)
        val bh = maxOf(1, h / 2)
        val bitmap = Bitmap.createBitmap(bw, bh, Bitmap.Config.ARGB_8888)
        val canvas = Canvas(bitmap)
        val res = context.resources
        val theme = context.theme
        canvas.drawColor(res.getColor(R.color.bg, theme))
        drawGlow(canvas, res.getColor(R.color.glow_primary, theme), bw * 0.18f, bh * 0.06f, bw * 0.75f)
        drawGlow(canvas, res.getColor(R.color.glow_secondary, theme), bw * 0.88f, bh * 0.72f, bw * 0.70f)
        val pixels = IntArray(bw * bh)
        bitmap.getPixels(pixels, 0, bw, 0, 0, bw, bh)
        GlassBlur.blur(pixels, bw, bh, maxOf(4, minOf(bw, bh) / 16))
        bitmap.setPixels(pixels, 0, bw, 0, 0, bw, bh)
        return bitmap
    }

    private fun drawGlow(canvas: Canvas, color: Int, cx: Float, cy: Float, radius: Float) {
        val glow = Paint(Paint.ANTI_ALIAS_FLAG)
        glow.shader = RadialGradient(cx, cy, radius, color, Color.TRANSPARENT, Shader.TileMode.CLAMP)
        canvas.drawCircle(cx, cy, radius, glow)
    }

    override fun onDetachedFromWindow() {
        super.onDetachedFromWindow()
        cache?.recycle()
        cache = null
    }
}
