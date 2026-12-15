package com.lanmouse

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class SettingsModelTest {
    @Test fun validateScrollScaleAcceptsRange() {
        assertEquals(0.1, validateScrollScale("0.1")!!, 0.0)
        assertEquals(1.0, validateScrollScale("1")!!, 0.0)
        assertEquals(2.5, validateScrollScale(" 2.5 ")!!, 0.0)
        assertEquals(10.0, validateScrollScale("10")!!, 0.0)
    }

    @Test fun validateScrollScaleRejectsInvalid() {
        assertNull(validateScrollScale(""))
        assertNull(validateScrollScale("abc"))
        assertNull(validateScrollScale("0"))
        assertNull(validateScrollScale("0.09"))
        assertNull(validateScrollScale("10.01"))
        assertNull(validateScrollScale("-1"))
        assertNull(validateScrollScale("NaN"))
    }

    @Test fun formatScrollScaleKeepsOneDecimalAtLeast() {
        assertEquals("1.0", formatScrollScale(1.0))
        assertEquals("1.5", formatScrollScale(1.5))
        assertEquals("0.25", formatScrollScale(0.25))
        assertEquals("10.0", formatScrollScale(10.0))
        assertEquals("0.1", formatScrollScale(0.1))
    }

    @Test fun clampScrollScaleHandlesOutOfRangeAndNaN() {
        assertEquals(0.1, clampScrollScale(0.0), 0.0)
        assertEquals(0.1, clampScrollScale(-2.0), 0.0)
        assertEquals(10.0, clampScrollScale(99.0), 0.0)
        assertEquals(1.0, clampScrollScale(Double.NaN), 0.0)
        assertEquals(1.0, clampScrollScale(Double.POSITIVE_INFINITY), 0.0)
        assertEquals(2.5, clampScrollScale(2.5), 0.0)
    }
}
