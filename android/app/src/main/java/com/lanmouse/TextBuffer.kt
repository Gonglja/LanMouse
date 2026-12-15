package com.lanmouse

class TextBuffer {
    private val sb = StringBuilder()
    fun append(s: String) { sb.append(s) }
    fun take(): String {
        val out = sb.toString()
        sb.setLength(0)
        return out
    }
    fun clear() { sb.setLength(0) }
    fun isEmpty(): Boolean = sb.isEmpty()
}
