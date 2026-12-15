package com.lanmouse

import kotlin.math.roundToLong

const val SCROLL_MIN = 0.1
const val SCROLL_MAX = 10.0
const val DEFAULT_SCROLL_SCALE = 1.0

data class AppSettings(
    val host: String = "",
    val port: String = "24800",
    val name: String = "Android",
    val quic: Boolean = true,
    val clipboard: Boolean = true,
    val invertX: Boolean = false,
    val invertY: Boolean = false,
    val scrollX: Double = DEFAULT_SCROLL_SCALE,
    val scrollY: Double = DEFAULT_SCROLL_SCALE,
)

fun validateScrollScale(text: String): Double? {
    val value = text.trim().toDoubleOrNull() ?: return null
    if (value.isNaN() || value < SCROLL_MIN || value > SCROLL_MAX) return null
    return value
}

fun clampScrollScale(value: Double): Double {
    if (value.isNaN() || value.isInfinite()) return DEFAULT_SCROLL_SCALE
    if (value < SCROLL_MIN) return SCROLL_MIN
    if (value > SCROLL_MAX) return SCROLL_MAX
    return value
}

fun formatScrollScale(value: Double): String {
    val v = clampScrollScale(value)
    val rounded = (v * 1000.0).roundToLong() / 1000.0
    return if (rounded == rounded.toLong().toDouble()) {
        "${rounded.toLong()}.0"
    } else {
        rounded.toString()
    }
}
