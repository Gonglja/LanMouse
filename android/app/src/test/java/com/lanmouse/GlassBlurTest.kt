package com.lanmouse

import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class GlassBlurTest {
    @Test
    fun zeroRadiusLeavesPixelsUnchanged() {
        val pixels = intArrayOf(0xFF112233.toInt(), 0xFF445566.toInt(), 0xFF778899.toInt(), 0xFFAABBCC.toInt())
        val copy = pixels.copyOf()
        GlassBlur.blur(pixels, 2, 2, 0)
        assertArrayEquals(copy, pixels)
    }

    @Test
    fun uniformImageStaysUniform() {
        val pixels = IntArray(25) { 0xFF336699.toInt() }
        GlassBlur.blur(pixels, 5, 5, 2)
        assertTrue(pixels.all { it == 0xFF336699.toInt() })
    }

    @Test
    fun blurSpreadsCenterIntoNeighbors() {
        val w = 9
        val h = 9
        val pixels = IntArray(w * h) { 0xFF000000.toInt() }
        pixels[4 * w + 4] = 0xFFFFFFFF.toInt()
        GlassBlur.blur(pixels, w, h, 1)
        val center = pixels[4 * w + 4]
        val neighbor = pixels[3 * w + 4]
        assertTrue((center and 0xFF) in 1 until 0xFF)
        assertTrue((neighbor and 0xFF) > 0)
        assertEquals(0xFF, (center ushr 24) and 0xFF)
    }

    @Test
    fun outOfRangeRadiusDoesNotCrash() {
        val pixels = IntArray(16) { 0xFF102030.toInt() }
        GlassBlur.blur(pixels, 4, 4, 100)
        assertEquals(16, pixels.size)
    }

    @Test
    fun invalidDimensionsAreNoOp() {
        val pixels = intArrayOf(0xFF010203.toInt())
        GlassBlur.blur(pixels, 0, 0, 2)
        assertEquals(0xFF010203.toInt(), pixels[0])
    }
}
