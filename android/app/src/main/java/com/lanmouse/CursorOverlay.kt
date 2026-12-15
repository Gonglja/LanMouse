package com.lanmouse

import android.accessibilityservice.AccessibilityService
import android.content.Context
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.Paint
import android.graphics.PixelFormat
import android.os.Build
import android.view.Gravity
import android.view.View
import android.view.WindowManager

class CursorOverlay(private val service: AccessibilityService) {
    private val wm = service.getSystemService(WindowManager::class.java)
    private val size = (24 * service.resources.displayMetrics.density).toInt().coerceAtLeast(12)
    private val view = PointerView(service)
    private val params = WindowManager.LayoutParams(
        size, size,
        WindowManager.LayoutParams.TYPE_ACCESSIBILITY_OVERLAY,
        WindowManager.LayoutParams.FLAG_NOT_FOCUSABLE or
            WindowManager.LayoutParams.FLAG_NOT_TOUCHABLE or
            WindowManager.LayoutParams.FLAG_LAYOUT_NO_LIMITS or
            WindowManager.LayoutParams.FLAG_LAYOUT_IN_SCREEN,
        PixelFormat.TRANSLUCENT
    ).apply {
        gravity = Gravity.TOP or Gravity.START
        // The overlay reports coordinates in full-display pixels (matching
        // dispatchGesture). Without this, the window is inset by the status
        // bar/cutout and the drawn pointer sits below the actual tap point.
        if (Build.VERSION.SDK_INT >= 30) {
            fitInsetsTypes = 0
            layoutInDisplayCutoutMode =
                WindowManager.LayoutParams.LAYOUT_IN_DISPLAY_CUTOUT_MODE_ALWAYS
        } else if (Build.VERSION.SDK_INT >= 28) {
            layoutInDisplayCutoutMode =
                WindowManager.LayoutParams.LAYOUT_IN_DISPLAY_CUTOUT_MODE_SHORT_EDGES
        }
    }
    private var visible = false
    private var lastX = 0
    private var lastY = 0

    fun show() {
        if (visible) return
        params.x = lastX - size / 2
        params.y = lastY - size / 2
        runCatching { wm.addView(view, params) }
        visible = true
    }

    fun hide() {
        if (!visible) return
        runCatching { wm.removeView(view) }
        visible = false
    }

    fun move(x: Int, y: Int) {
        lastX = x
        lastY = y
        params.x = x - size / 2
        params.y = y - size / 2
        if (visible) runCatching { wm.updateViewLayout(view, params) }
    }

    private class PointerView(context: Context) : View(context) {
        private val paint = Paint(Paint.ANTI_ALIAS_FLAG).apply { style = Paint.Style.FILL }
        override fun onDraw(canvas: Canvas) {
            super.onDraw(canvas)
            val r = width / 2f
            paint.color = Color.argb(160, 0, 0, 0)
            canvas.drawCircle(r, r, r, paint)
            paint.color = Color.WHITE
            canvas.drawCircle(r, r, r * 0.55f, paint)
        }
    }
}
