package com.lanmouse

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class MappingTest {
    @Test fun mapsShiftedLettersAndSymbols() {
        assertEquals("a", KeyMap.map(0x61, 0)?.text)
        assertEquals("A", KeyMap.map(0x61, KeyMap.SHIFT)?.text)
        assertEquals("!", KeyMap.map('1'.code, KeyMap.SHIFT)?.text)
        assertEquals(" ", KeyMap.map(' '.code, 0)?.text)
    }

    @Test fun mapsControlKeys() {
        assertEquals(KeyMap.Control.BACKSPACE, KeyMap.map(0xEF08, 0)?.control)
        assertEquals(KeyMap.Control.ENTER, KeyMap.map(0xEF0D, 0)?.control)
        assertEquals(KeyMap.Control.ESC, KeyMap.map(0xEF1B, 0)?.control)
        assertEquals(KeyMap.Control.LEFT, KeyMap.map(0xEF51, 0)?.control)
        assertNull(KeyMap.map(0xEFBE, 0))
    }

    @Test fun mapsCtrlCombos() {
        assertEquals(KeyMap.CtrlCombo.COPY, KeyMap.map('c'.code, KeyMap.CTRL)?.ctrlCombo)
        assertEquals(KeyMap.CtrlCombo.PASTE, KeyMap.map('v'.code, KeyMap.CTRL)?.ctrlCombo)
        assertEquals(KeyMap.CtrlCombo.SELECT_ALL, KeyMap.map('a'.code, KeyMap.CTRL)?.ctrlCombo)
        assertNull(KeyMap.map('c'.code, KeyMap.CTRL or KeyMap.SHIFT))
    }

    @Test fun textBufferTakesAndClears() {
        val b = TextBuffer()
        b.append("he")
        b.append("llo")
        assertEquals("hello", b.take())
        assertTrue(b.isEmpty())
        assertEquals("", b.take())
        b.append("x")
        b.clear()
        assertTrue(b.isEmpty())
    }

    @Test fun clipboardGuardSuppressesSelfWritesWithinWindow() {
        val g = ClipboardGuard(300)
        g.recordWrite("abc", 1000)
        assertTrue(g.shouldSuppress("abc", 1100))
        assertTrue(g.shouldSuppress("abc", 1300))
        assertFalse(g.shouldSuppress("abc", 1301))
        assertFalse(g.shouldSuppress("other", 1100))
    }

    @Test fun scrollDirectionAndClamp() {
        val down = GestureMath.scrollEndpoints(0, 120, 500, 500, 1000, 2000)
        assertTrue(down[3] < down[1])
        assertEquals(500f, down[0])
        val up = GestureMath.scrollEndpoints(0, -120, 500, 500, 1000, 2000)
        assertTrue(up[3] > up[1])
        val right = GestureMath.scrollEndpoints(120, 0, 500, 500, 1000, 2000)
        assertTrue(right[2] < right[0])
        val edge = GestureMath.scrollEndpoints(0, 120, 0, 0, 1000, 2000)
        assertTrue(edge[1] >= 0f && edge[3] >= 0f)
    }
}
