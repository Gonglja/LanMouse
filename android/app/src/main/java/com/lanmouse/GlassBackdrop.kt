package com.lanmouse

import android.app.Activity
import android.content.Context
import android.graphics.Bitmap
import android.graphics.Canvas
import android.os.Build
import android.view.Window
import android.view.WindowManager

/** Captures and blurs the activity content behind the settings sheet. */
object GlassBackdrop {
    private const val DOWNSCALE = 4
    private const val BLUR_RADIUS = 8

    fun captureBlurredBackground(activity: Activity): Bitmap? {
        val decor = activity.window?.decorView ?: return null
        val w = decor.width
        val h = decor.height
        if (w <= 0 || h <= 0) return null
        val bw = maxOf(1, w / DOWNSCALE)
        val bh = maxOf(1, h / DOWNSCALE)
        return try {
            val bitmap = Bitmap.createBitmap(bw, bh, Bitmap.Config.ARGB_8888)
            val canvas = Canvas(bitmap)
            canvas.scale(bw.toFloat() / w, bh.toFloat() / h)
            decor.draw(canvas)
            val pixels = IntArray(bw * bh)
            bitmap.getPixels(pixels, 0, bw, 0, 0, bw, bh)
            GlassBlur.blur(pixels, bw, bh, BLUR_RADIUS)
            bitmap.setPixels(pixels, 0, bw, 0, 0, bw, bh)
            bitmap
        } catch (_: Exception) {
            null
        }
    }

    /** Tries Android 12+ cross-window blur; returns true when it was enabled. */
    fun enableSystemBlur(activity: Activity, window: Window): Boolean {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.S) return false
        val wm = activity.getSystemService(Context.WINDOW_SERVICE) as WindowManager
        if (!wm.isCrossWindowBlurEnabled) return false
        window.setBackgroundBlurRadius(48)
        return true
    }
}
