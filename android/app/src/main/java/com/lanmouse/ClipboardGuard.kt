package com.lanmouse

class ClipboardGuard(private val windowMillis: Long = 300) {
    private var lastText: String? = null
    private var lastWriteAt: Long = 0

    fun recordWrite(text: String, nowMillis: Long) {
        lastText = text
        lastWriteAt = nowMillis
    }

    fun isRecentWrite(nowMillis: Long): Boolean =
        lastText != null && nowMillis - lastWriteAt in 0..windowMillis

    fun shouldSuppress(text: String, nowMillis: Long): Boolean {
        val t = lastText ?: return false
        val delta = nowMillis - lastWriteAt
        return t == text && delta in 0..windowMillis
    }

    fun clear() {
        lastText = null
        lastWriteAt = 0
    }
}
