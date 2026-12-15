package com.lanmouse

enum class VisualCategory { NEUTRAL, WARN, OK, DANGER }

data class StatusVisual(
    val category: VisualCategory,
    val title: String,
    val defaultSubtitle: String,
    val active: Boolean,
)

fun statusVisual(state: String): StatusVisual = when (state) {
    "connecting" -> StatusVisual(VisualCategory.WARN, "连接中…", "正在连接 PC 服务端", true)
    "connected" -> StatusVisual(VisualCategory.OK, "已连接", "正在同步键鼠与剪贴板", true)
    "waiting_peer" -> StatusVisual(VisualCategory.WARN, "等待对端", "等待 PC 端接受连接", true)
    "reconnecting" -> StatusVisual(VisualCategory.WARN, "重连中…", "正在尝试重新连接", true)
    "rejected" -> StatusVisual(VisualCategory.DANGER, "连接被拒绝", "对端拒绝了本次连接", true)
    "fingerprint_changed" -> StatusVisual(VisualCategory.DANGER, "安全指纹已变更", "请在确认后重置信任并重新连接", false)
    else -> StatusVisual(VisualCategory.NEUTRAL, "未连接", "输入 PC 地址开始连接", false)
}

data class InputErrors(val host: String? = null, val port: String? = null) {
    val hasErrors: Boolean get() = host != null || port != null
}

fun validateInput(host: String, portText: String): InputErrors {
    val hostError = if (host.trim().isEmpty()) "请输入 PC 地址" else null
    val port = portText.trim().toIntOrNull()
    val portError = if (port == null || port !in 1..65535) "端口需为 1–65535" else null
    return InputErrors(host = hostError, port = portError)
}
