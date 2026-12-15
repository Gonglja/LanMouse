package com.lanmouse

import android.content.Context
import android.os.Handler
import android.os.Looper
import android.util.Log
import com.lanmouse.mobile.Bridge

class MobileBackendImpl(
    private val context: Context,
    private val clipboardEnabled: Boolean = true,
) : Bridge {
    private val main = Handler(Looper.getMainLooper())
    private val maxClipboard = 1 shl 20

    fun shutdown() {
        main.removeCallbacksAndMessages(null)
    }

    private fun service(): MouseAccessibilityService? = MouseAccessibilityService.instance

    private fun onMain(block: () -> Unit) {
        main.post(block)
    }

    override fun screenWidth(): Long =
        (service()?.resources?.displayMetrics?.widthPixels
            ?: context.resources.displayMetrics.widthPixels).toLong()

    override fun screenHeight(): Long =
        (service()?.resources?.displayMetrics?.heightPixels
            ?: context.resources.displayMetrics.heightPixels).toLong()

    override fun moveCursor(x: Long, y: Long) {
        onMain { service()?.moveCursor(x.toInt(), y.toInt()) }
    }

    override fun mouseDown(button: Long) {
        onMain { service()?.mouseDown(button.toInt()) }
    }

    override fun mouseUp(button: Long) {
        onMain { service()?.mouseUp(button.toInt()) }
    }

    override fun wheel(dx: Long, dy: Long) {
        onMain { service()?.wheel(dx.toInt(), dy.toInt()) }
    }

    override fun synthesizeKey(keyID: Long, mask: Long, keyUp: Boolean, isRepeat: Boolean) {
        onMain { service()?.synthesizeKey(keyID.toInt(), mask.toInt(), keyUp, isRepeat) }
    }

    override fun releaseAllKeys() {
        onMain { service()?.releaseAllKeys() }
    }

    override fun activeModifiers(): Long = 0L

    override fun clipboard(format: Long): ByteArray? {
        if (!clipboardEnabled || format != 0L) return null
        val text = ClipboardBridge.readText() ?: return null
        val data = text.toByteArray(Charsets.UTF_8)
        return if (data.size > maxClipboard) null else data
    }

    override fun setClipboard(format: Long, data: ByteArray?) {
        if (!clipboardEnabled || format != 0L || data == null || data.size > maxClipboard) return
        val text = String(data, Charsets.UTF_8)
        onMain { ClipboardBridge.setText(text) }
    }

    override fun setPointerVisible(visible: Boolean) {
        onMain { service()?.setPointerVisible(visible) }
    }

    override fun log(message: String) {
        Log.i("LanMouse", message)
    }
}
