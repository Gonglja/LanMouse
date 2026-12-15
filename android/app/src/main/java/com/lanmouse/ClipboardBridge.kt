package com.lanmouse

import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import android.os.Handler
import android.os.Looper

object ClipboardBridge {
    private var appContext: Context? = null
    private var cm: ClipboardManager? = null
    private var listener: ClipboardManager.OnPrimaryClipChangedListener? = null
    private var onLocalChange: (() -> Unit)? = null
    private val guard = ClipboardGuard()
    private val main = Handler(Looper.getMainLooper())
    @Volatile private var cachedText: String? = null
    @Volatile private var appForeground = false

    fun setAppForeground(foreground: Boolean) {
        appForeground = foreground
    }

    fun start(context: Context, onLocalChange: () -> Unit) {
        stop()
        appContext = context.applicationContext
        cm = appContext?.getSystemService(Context.CLIPBOARD_SERVICE) as? ClipboardManager
        this.onLocalChange = onLocalChange
        val l = ClipboardManager.OnPrimaryClipChangedListener {
            if (guard.isRecentWrite(System.currentTimeMillis())) return@OnPrimaryClipChangedListener
            val text = readSystemText()
            if (text != null) {
                handleLocalText(text)
            } else {
                // Background clipboard reads are blocked on Android 10+; briefly
                // focus an accessibility overlay to read the new clipboard text.
                MouseAccessibilityService.instance?.withClipboardFocus {
                    readSystemText()?.let { handleLocalText(it) }
                }
            }
        }
        listener = l
        cm?.addPrimaryClipChangedListener(l)
    }

    fun stop() {
        val l = listener
        if (l != null) cm?.removePrimaryClipChangedListener(l)
        listener = null
        onLocalChange = null
    }

    private fun readSystemText(): String? {
        val c = cm ?: return null
        if (!c.hasPrimaryClip()) return null
        val item = c.primaryClip?.getItemAt(0) ?: return null
        val ctx = appContext ?: return item.text?.toString()
        return item.text?.toString() ?: item.coerceToText(ctx)?.toString()
    }

    private fun handleLocalText(text: String) {
        val now = System.currentTimeMillis()
        if (guard.shouldSuppress(text, now)) return
        if (cachedText == text) return
        cachedText = text
        onLocalChange?.invoke()
    }

    fun readText(): String? = cachedText ?: readSystemText()

    fun publishLocalText(text: String) {
        cachedText = text
        guard.recordWrite(text, System.currentTimeMillis())
        onLocalChange?.invoke()
    }

    // Reads the system clipboard, taking temporary focus when the app is in
    // the background (Android 10+ blocks background clipboard access).
    fun syncFromSystem(delayMillis: Long = 0) {
        main.postDelayed({
            val direct = readSystemText()
            if (direct != null) {
                handleLocalText(direct)
                return@postDelayed
            }
            MouseAccessibilityService.instance?.withClipboardFocus {
                readSystemText()?.let { handleLocalText(it) }
            }
        }, delayMillis)
    }

    fun setText(text: String) {
        cachedText = text
        guard.recordWrite(text, System.currentTimeMillis())
        main.post {
            val c = cm ?: return@post
            val write = { c.setPrimaryClip(ClipData.newPlainText("lan-mouse", text)) }
            if (appForeground) {
                write()
            } else {
                val service = MouseAccessibilityService.instance
                if (service != null) {
                    service.withClipboardFocus { write() }
                } else {
                    write()
                }
            }
        }
    }
}
