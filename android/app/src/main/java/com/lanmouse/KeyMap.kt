package com.lanmouse

object KeyMap {
    const val SHIFT = 0x0001
    const val CTRL = 0x0002

    enum class Control { BACKSPACE, ENTER, ESC, LEFT, UP, RIGHT, DOWN, HOME, END, TAB, DELETE }
    enum class CtrlCombo { COPY, PASTE, SELECT_ALL }
    data class Mapping(val text: String? = null, val control: Control? = null, val ctrlCombo: CtrlCombo? = null)

    private val shifted = mapOf(
        '1' to '!', '2' to '@', '3' to '#', '4' to '$', '5' to '%',
        '6' to '^', '7' to '&', '8' to '*', '9' to '(', '0' to ')',
        '-' to '_', '=' to '+', '[' to '{', ']' to '}', '\\' to '|',
        ';' to ':', '\'' to '"', ',' to '<', '.' to '>', '/' to '?', '`' to '~'
    )

    fun map(keyId: Int, mask: Int): Mapping? {
        val ctrl = mask and CTRL != 0
        val shift = mask and SHIFT != 0
        if (ctrl) {
            if (keyId !in 0x20..0x7e) return null
            if (shift) return null
            return when (keyId.toChar().lowercaseChar()) {
                'c' -> Mapping(ctrlCombo = CtrlCombo.COPY)
                'v' -> Mapping(ctrlCombo = CtrlCombo.PASTE)
                'a' -> Mapping(ctrlCombo = CtrlCombo.SELECT_ALL)
                else -> null
            }
        }
        return when (keyId) {
            0xEF08 -> Mapping(control = Control.BACKSPACE)
            0xEF09 -> Mapping(control = Control.TAB)
            0xEF0D -> Mapping(control = Control.ENTER)
            0xEF1B -> Mapping(control = Control.ESC)
            0xEF50 -> Mapping(control = Control.HOME)
            0xEF51 -> Mapping(control = Control.LEFT)
            0xEF52 -> Mapping(control = Control.UP)
            0xEF53 -> Mapping(control = Control.RIGHT)
            0xEF54 -> Mapping(control = Control.DOWN)
            0xEF57 -> Mapping(control = Control.END)
            0xEFFF -> Mapping(control = Control.DELETE)
            else -> if (keyId in 0x20..0x7e) {
                val base = keyId.toChar()
                val ch = when {
                    base == ' ' -> ' '
                    shift && base in 'a'..'z' -> base.uppercaseChar()
                    shift -> shifted[base] ?: base
                    base in 'A'..'Z' -> base.lowercaseChar()
                    else -> base
                }
                Mapping(text = ch.toString())
            } else null
        }
    }
}
