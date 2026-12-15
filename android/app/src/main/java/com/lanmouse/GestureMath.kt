package com.lanmouse

import kotlin.math.abs

object GestureMath {
    fun clamp(v: Int, min: Int, max: Int): Int = if (v < min) min else if (v > max) max else v

    fun scrollEndpoints(dx: Int, dy: Int, cx: Int, cy: Int, width: Int, height: Int): FloatArray {
        if (dx == 0 && dy == 0) return floatArrayOf(cx.toFloat(), cy.toFloat(), cx.toFloat(), cy.toFloat())
        if (abs(dy) >= abs(dx)) {
            val dist = abs(dy).coerceIn(40, maxOf(40, height / 2)).toFloat()
            val half = minOf(dist, height * 0.45f) / 2f
            val dir = if (dy > 0) -1f else 1f
            val sy = clamp((cy - dir * half).toInt(), 0, height - 1).toFloat()
            val ey = clamp((cy + dir * half).toInt(), 0, height - 1).toFloat()
            return floatArrayOf(cx.toFloat(), sy, cx.toFloat(), ey)
        }
        val dist = abs(dx).coerceIn(40, maxOf(40, width / 2)).toFloat()
        val half = minOf(dist, width * 0.45f) / 2f
        val dir = if (dx > 0) -1f else 1f
        val sx = clamp((cx - dir * half).toInt(), 0, width - 1).toFloat()
        val ex = clamp((cx + dir * half).toInt(), 0, width - 1).toFloat()
        return floatArrayOf(sx, cy.toFloat(), ex, cy.toFloat())
    }
}
