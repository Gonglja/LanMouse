package com.lanmouse

import android.accessibilityservice.AccessibilityService
import android.os.Build
import android.os.Bundle
import android.os.Handler
import android.os.Looper
import android.view.accessibility.AccessibilityNodeInfo

class TextInjector(private val service: MouseAccessibilityService) {
    private val buffer = TextBuffer()
    private val main = Handler(Looper.getMainLooper())
    private val flushRunnable = Runnable { flushText() }

    fun onKey(keyId: Int, mask: Int, keyUp: Boolean, isRepeat: Boolean) {
        if (keyUp) return
        val mapping = KeyMap.map(keyId, mask) ?: return
        when {
            mapping.ctrlCombo != null -> { flushText(); handleCtrl(mapping.ctrlCombo) }
            mapping.control != null -> { flushText(); handleControl(mapping.control) }
            mapping.text != null && !isRepeat -> {
                buffer.append(mapping.text)
                main.removeCallbacks(flushRunnable)
                main.postDelayed(flushRunnable, 50)
            }
        }
    }

    fun clear() {
        main.removeCallbacks(flushRunnable)
        buffer.clear()
    }

    private fun flushText() {
        val s = buffer.take()
        if (s.isEmpty()) return
        val node = service.focusedEditable() ?: return
        insertIntoNode(node, s)
    }

    private fun insertIntoNode(node: AccessibilityNodeInfo, s: String) {
        val existing = node.text?.toString() ?: ""
        val sel = node.textSelectionStart.coerceIn(0, existing.length)
        val end = node.textSelectionEnd.coerceIn(sel, existing.length)
        val updated = existing.substring(0, sel) + s + existing.substring(end)
        if (!setText(node, updated, sel + s.length)) {
            ClipboardBridge.setText(s)
            node.performAction(AccessibilityNodeInfo.ACTION_PASTE)
        }
    }

    private fun setText(node: AccessibilityNodeInfo, text: String, cursor: Int): Boolean {
        val args = Bundle()
        args.putCharSequence(AccessibilityNodeInfo.ACTION_ARGUMENT_SET_TEXT_CHARSEQUENCE, text)
        val ok = node.performAction(AccessibilityNodeInfo.ACTION_SET_TEXT, args)
        if (ok && cursor >= 0) {
            val sel = Bundle()
            sel.putInt(AccessibilityNodeInfo.ACTION_ARGUMENT_SELECTION_START_INT, cursor)
            sel.putInt(AccessibilityNodeInfo.ACTION_ARGUMENT_SELECTION_END_INT, cursor)
            node.performAction(AccessibilityNodeInfo.ACTION_SET_SELECTION, sel)
        }
        return ok
    }

    private fun handleCtrl(combo: KeyMap.CtrlCombo) {
        when (combo) {
            KeyMap.CtrlCombo.COPY -> copyFromFocusedNode()
            KeyMap.CtrlCombo.PASTE -> service.focusedEditable()?.performAction(AccessibilityNodeInfo.ACTION_PASTE)
            KeyMap.CtrlCombo.SELECT_ALL -> selectAll(service.focusedEditable() ?: return)
        }
    }

    private fun copyFromFocusedNode() {
        val editable = service.focusedEditable()
        val node = editable ?: service.focusedInputNode() ?: return
        val selected = selectedText(node)
        val copied = node.performAction(AccessibilityNodeInfo.ACTION_COPY)
        if (selected != null) {
            if (!copied) {
                // Non-editable selections and OEMs that reject ACTION_COPY:
                // install the selected text directly.
                ClipboardBridge.setText(selected)
            }
            ClipboardBridge.publishLocalText(selected)
        } else if (copied) {
            ClipboardBridge.syncFromSystem(80)
        }
    }

    private fun selectedText(node: AccessibilityNodeInfo): String? {
        val existing = node.text?.toString() ?: return null
        val s = node.textSelectionStart
        val e = node.textSelectionEnd
        if (s < 0 || e < 0) return null
        val from = minOf(s, e).coerceIn(0, existing.length)
        val to = maxOf(s, e).coerceIn(0, existing.length)
        if (from == to) return null
        return existing.substring(from, to)
    }

    private fun selectAll(node: AccessibilityNodeInfo) {
        val len = node.text?.length ?: return
        val args = Bundle()
        args.putInt(AccessibilityNodeInfo.ACTION_ARGUMENT_SELECTION_START_INT, 0)
        args.putInt(AccessibilityNodeInfo.ACTION_ARGUMENT_SELECTION_END_INT, len)
        node.performAction(AccessibilityNodeInfo.ACTION_SET_SELECTION, args)
    }

    private fun handleControl(control: KeyMap.Control) {
        when (control) {
            KeyMap.Control.ESC -> service.performGlobalAction(AccessibilityService.GLOBAL_ACTION_BACK)
            KeyMap.Control.ENTER -> {
                val node = service.focusedEditable() ?: return
                if (Build.VERSION.SDK_INT >= 30) {
                    if (node.performAction(AccessibilityNodeInfo.AccessibilityAction.ACTION_IME_ENTER.id)) return
                }
                insertIntoNode(node, "\n")
            }
            KeyMap.Control.BACKSPACE -> deleteAt(service.focusedEditable(), forward = false)
            KeyMap.Control.DELETE -> deleteAt(service.focusedEditable(), forward = true)
            KeyMap.Control.TAB -> service.focusedEditable()?.let { insertIntoNode(it, "\t") }
            KeyMap.Control.LEFT -> moveSelection(service.focusedEditable(), -1)
            KeyMap.Control.RIGHT -> moveSelection(service.focusedEditable(), 1)
            KeyMap.Control.HOME -> moveSelectionTo(service.focusedEditable(), 0)
            KeyMap.Control.END -> {
                val node = service.focusedEditable() ?: return
                moveSelectionTo(node, node.text?.length ?: 0)
            }
            KeyMap.Control.UP, KeyMap.Control.DOWN -> Unit
        }
    }

    private fun deleteAt(node: AccessibilityNodeInfo?, forward: Boolean) {
        node ?: return
        val existing = node.text?.toString() ?: return
        val s = node.textSelectionStart.coerceIn(0, existing.length)
        val e = node.textSelectionEnd.coerceIn(0, existing.length)
        if (s != e) {
            setText(node, existing.removeRange(minOf(s, e), maxOf(s, e)), minOf(s, e))
            return
        }
        val from: Int
        val to: Int
        if (forward) {
            from = s
            to = (s + 1).coerceAtMost(existing.length)
        } else {
            from = (s - 1).coerceAtLeast(0)
            to = s
        }
        if (from == to && !forward) return
        setText(node, existing.removeRange(from, to), from)
    }

    private fun moveSelection(node: AccessibilityNodeInfo?, delta: Int) {
        node ?: return
        val len = node.text?.length ?: return
        moveSelectionTo(node, (node.textSelectionStart + delta).coerceIn(0, len))
    }

    private fun moveSelectionTo(node: AccessibilityNodeInfo?, pos: Int) {
        node ?: return
        val len = node.text?.length ?: 0
        val clamped = pos.coerceIn(0, len)
        val args = Bundle()
        args.putInt(AccessibilityNodeInfo.ACTION_ARGUMENT_SELECTION_START_INT, clamped)
        args.putInt(AccessibilityNodeInfo.ACTION_ARGUMENT_SELECTION_END_INT, clamped)
        node.performAction(AccessibilityNodeInfo.ACTION_SET_SELECTION, args)
    }
}
