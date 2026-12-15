package com.lanmouse

import android.accessibilityservice.AccessibilityService
import android.accessibilityservice.GestureDescription
import android.content.Context
import android.graphics.Path
import android.provider.Settings
import android.view.accessibility.AccessibilityEvent
import android.view.accessibility.AccessibilityNodeInfo

class MouseAccessibilityService : AccessibilityService() {
    companion object {
        @Volatile var instance: MouseAccessibilityService? = null

        fun isEnabled(context: Context): Boolean {
            val expected = context.packageName + "/" + MouseAccessibilityService::class.java.name
            val enabled = Settings.Secure.getString(
                context.contentResolver, Settings.Secure.ENABLED_ACCESSIBILITY_SERVICES
            ) ?: return false
            return enabled.split(':').any {
                it.equals(expected, ignoreCase = true) ||
                    it.endsWith("/" + MouseAccessibilityService::class.java.name, ignoreCase = true)
            }
        }
    }

    private lateinit var overlay: CursorOverlay
    private lateinit var text: TextInjector
    private var x = 0
    private var y = 0
    private var leftDown = false
    private var dragStroke: GestureDescription.StrokeDescription? = null
    private var gestureInFlight = false
    private var pendingPoint: Pair<Int, Int>? = null
    private var pendingEnd = false
    private var strokeEndX = 0
    private var strokeEndY = 0

    override fun onServiceConnected() {
        super.onServiceConnected()
        instance = this
        overlay = CursorOverlay(this)
        text = TextInjector(this)
        val dm = resources.displayMetrics
        x = dm.widthPixels / 2
        y = dm.heightPixels / 2
        overlay.move(x, y)
    }

    override fun onDestroy() {
        if (instance === this) instance = null
        if (::overlay.isInitialized) overlay.hide()
        if (::text.isInitialized) text.clear()
        super.onDestroy()
    }

    override fun onAccessibilityEvent(event: AccessibilityEvent?) {}
    override fun onInterrupt() {}

    fun setPointerVisible(visible: Boolean) {
        if (!::overlay.isInitialized) return
        if (visible) overlay.show() else overlay.hide()
    }

    fun moveCursor(nx: Int, ny: Int) {
        val dm = resources.displayMetrics
        x = GestureMath.clamp(nx, 0, dm.widthPixels - 1)
        y = GestureMath.clamp(ny, 0, dm.heightPixels - 1)
        if (::overlay.isInitialized) overlay.move(x, y)
        if (leftDown) {
            pendingPoint = x to y
            processPending()
        }
    }

    fun mouseDown(button: Int) {
        when (button) {
            1 -> beginLeftDown()
            3 -> longPress()
        }
    }

    fun mouseUp(button: Int) {
        if (button == 1) endLeftDown()
    }

    fun wheel(dx: Int, dy: Int) {
        val dm = resources.displayMetrics
        val pts = GestureMath.scrollEndpoints(dx, dy, x, y, dm.widthPixels, dm.heightPixels)
        val path = Path().apply {
            moveTo(pts[0], pts[1])
            lineTo(pts[2], pts[3])
        }
        val stroke = GestureDescription.StrokeDescription(path, 0, 150)
        dispatchGesture(GestureDescription.Builder().addStroke(stroke).build(), null, null)
    }

    fun synthesizeKey(keyId: Int, mask: Int, keyUp: Boolean, isRepeat: Boolean) {
        if (::text.isInitialized) text.onKey(keyId, mask, keyUp, isRepeat)
    }

    fun releaseAllKeys() {
        if (::text.isInitialized) text.clear()
    }

    fun focusedEditable(): AccessibilityNodeInfo? {
        val node = findFocus(AccessibilityNodeInfo.FOCUS_INPUT) ?: rootInActiveWindow
        return findEditable(node)
    }

    private fun findEditable(node: AccessibilityNodeInfo?): AccessibilityNodeInfo? {
        node ?: return null
        if (node.isEditable && node.isEnabled) return node
        for (i in 0 until node.childCount) {
            val found = findEditable(node.getChild(i))
            if (found != null) return found
        }
        return null
    }

    private fun longPress() {
        val path = Path().apply { moveTo(x.toFloat(), y.toFloat()) }
        val stroke = GestureDescription.StrokeDescription(path, 0, 600)
        dispatchGesture(GestureDescription.Builder().addStroke(stroke).build(), null, null)
    }

    private fun beginLeftDown() {
        if (leftDown) return
        leftDown = true
        pendingPoint = null
        pendingEnd = false
        gestureInFlight = false
        strokeEndX = x
        strokeEndY = y
        val path = Path().apply { moveTo(x.toFloat(), y.toFloat()) }
        val stroke = GestureDescription.StrokeDescription(path, 0, 50, true)
        dragStroke = stroke
        dispatchStroke(stroke)
    }

    private fun endLeftDown() {
        if (!leftDown) return
        pendingPoint = x to y
        pendingEnd = true
        processPending()
    }

    private fun dispatchStroke(stroke: GestureDescription.StrokeDescription) {
        gestureInFlight = true
        val ok = dispatchGesture(
            GestureDescription.Builder().addStroke(stroke).build(),
            object : GestureResultCallback() {
                override fun onCompleted(gestureDescription: GestureDescription?) {
                    gestureInFlight = false
                    processPending()
                }

                override fun onCancelled(gestureDescription: GestureDescription?) {
                    gestureInFlight = false
                    dragStroke = null
                    leftDown = false
                    pendingPoint = null
                    pendingEnd = false
                }
            },
            null
        )
        if (!ok) {
            gestureInFlight = false
            dragStroke = null
            leftDown = false
            pendingPoint = null
            pendingEnd = false
        }
    }

    private fun processPending() {
        if (!leftDown || gestureInFlight) return
        val stroke = dragStroke
        val end = pendingEnd
        val point = pendingPoint
        if (stroke == null) {
            if (end) {
                leftDown = false
                pendingEnd = false
                pendingPoint = null
                val path = Path().apply { moveTo(x.toFloat(), y.toFloat()) }
                val tap = GestureDescription.StrokeDescription(path, 0, 50)
                dispatchGesture(GestureDescription.Builder().addStroke(tap).build(), null, null)
            }
            return
        }
        if (point == null && !end) return
        val tx = point?.first ?: strokeEndX
        val ty = point?.second ?: strokeEndY
        if (!end && tx == strokeEndX && ty == strokeEndY) {
            pendingPoint = null
            return
        }
        val path = Path().apply {
            moveTo(strokeEndX.toFloat(), strokeEndY.toFloat())
            lineTo(tx.toFloat(), ty.toFloat())
        }
        val next = stroke.continueStroke(path, 0, 50, !end)
        strokeEndX = tx
        strokeEndY = ty
        pendingPoint = null
        if (end) {
            pendingEnd = false
            leftDown = false
            dragStroke = null
        } else {
            dragStroke = next
        }
        dispatchStroke(next)
    }
}
