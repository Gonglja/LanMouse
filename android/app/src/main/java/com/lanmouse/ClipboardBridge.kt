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

    fun start(context: Context, onLocalChange: () -> Unit) {
        stop()
        appContext = context.applicationContext
        cm = appContext?.getSystemService(Context.CLIPBOARD_SERVICE) as? ClipboardManager
        this.onLocalChange = onLocalChange
        val l = ClipboardManager.OnPrimaryClipChangedListener {
            val text = readSystemText() ?: return@OnPrimaryClipChangedListener
            cachedText = text
            if (guard.shouldSuppress(text, System.currentTimeMillis())) return@OnPrimaryClipChangedListener
            this.onLocalChange?.invoke()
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

    fun readText(): String? = cachedText ?: readSystemText()

    fun setText(text: String) {
        cachedText = text
        guard.recordWrite(text, System.currentTimeMillis())
        main.post {
            val c = cm ?: return@post
            c.setPrimaryClip(ClipData.newPlainText("lan-mouse", text))
        }
    }
}
