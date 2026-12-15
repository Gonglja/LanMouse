package com.lanmouse

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class UiModelTest {
    @Test fun stoppedIsNeutralInactive() {
        val v = statusVisual("stopped")
        assertEquals(VisualCategory.NEUTRAL, v.category)
        assertEquals("未连接", v.title)
        assertEquals("输入 PC 地址开始连接", v.defaultSubtitle)
        assertFalse(v.active)
    }

    @Test fun activeStatesMapToExpectedCategories() {
        assertVisual("connecting", VisualCategory.WARN, "连接中…", true)
        assertVisual("connected", VisualCategory.OK, "已连接", true)
        assertVisual("waiting_peer", VisualCategory.WARN, "等待对端", true)
        assertVisual("reconnecting", VisualCategory.WARN, "重连中…", true)
        assertVisual("rejected", VisualCategory.DANGER, "连接被拒绝", true)
    }

    @Test fun fingerprintChangedIsDangerButNotActive() {
        val v = statusVisual("fingerprint_changed")
        assertEquals(VisualCategory.DANGER, v.category)
        assertEquals("安全指纹已变更", v.title)
        assertFalse(v.active)
    }

    @Test fun unknownStateFallsBackToNeutral() {
        val v = statusVisual("weird")
        assertEquals(VisualCategory.NEUTRAL, v.category)
        assertEquals("未连接", v.title)
        assertFalse(v.active)
    }

    @Test fun blankHostReportsHostError() {
        val errors = validateInput("   ", "24800")
        assertEquals("请输入 PC 地址", errors.host)
        assertNull(errors.port)
        assertTrue(errors.hasErrors)
    }

    @Test fun portBoundaries() {
        assertNull(validateInput("1.2.3.4", "1").port)
        assertNull(validateInput("1.2.3.4", "65535").port)
        assertNull(validateInput("1.2.3.4", " 24800 ").port)
        assertEquals("端口需为 1–65535", validateInput("1.2.3.4", "0").port)
        assertEquals("端口需为 1–65535", validateInput("1.2.3.4", "65536").port)
        assertEquals("端口需为 1–65535", validateInput("1.2.3.4", "abc").port)
        assertEquals("端口需为 1–65535", validateInput("1.2.3.4", "").port)
    }

    @Test fun validInputHasErrorsFalse() {
        val errors = validateInput("192.168.1.10", "24800")
        assertFalse(errors.hasErrors)
        assertNull(errors.host)
        assertNull(errors.port)
    }

    private fun assertVisual(state: String, category: VisualCategory, title: String, active: Boolean) {
        val v = statusVisual(state)
        assertEquals(category, v.category)
        assertEquals(title, v.title)
        assertEquals(active, v.active)
    }
}
