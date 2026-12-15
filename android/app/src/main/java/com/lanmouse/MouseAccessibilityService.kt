package com.lanmouse

import android.accessibilityservice.AccessibilityService
import android.view.accessibility.AccessibilityEvent

class MouseAccessibilityService : AccessibilityService() {
    override fun onAccessibilityEvent(event: AccessibilityEvent?) {}
    override fun onInterrupt() {}
}
