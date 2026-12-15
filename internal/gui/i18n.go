package gui

import (
	"strings"
	"sync/atomic"
)

// uiLang stores the normalized UI language ("zh-Hans" or "en"). The MyGo
// application locale is the source of truth; this mirrors it for synchronous
// rendering and notification text.
var uiLang atomic.Value

func init() { uiLang.Store("en") }

func normalizeLang(tag string) string {
	lower := strings.ToLower(strings.TrimSpace(tag))
	if strings.HasPrefix(lower, "zh") {
		return "zh-Hans"
	}
	return "en"
}

func currentUILang() string {
	v, _ := uiLang.Load().(string)
	if v == "" {
		return "en"
	}
	return v
}

func setUILang(tag string) { uiLang.Store(normalizeLang(tag)) }

func languageName(tag string) string {
	switch normalizeLang(tag) {
	case "zh-Hans":
		return "简体中文"
	default:
		return "English"
	}
}

// tr returns the current-language text for an English source string.
func tr(s string) string {
	if currentUILang() != "zh-Hans" {
		return s
	}
	if v, ok := zhHans[s]; ok {
		return v
	}
	return s
}

var zhHans = map[string]string{
	// General / navigation
	"Client":            "客户端",
	"Server":            "服务器",
	"(empty)":           "（空）",
	"Overview":          "概览",
	"Computers":         "电脑",
	"Screen layout":     "屏幕布局",
	"Hotkeys":           "快捷键",
	"Settings":          "设置",
	"Security":          "安全",
	"Logs":              "日志",
	"Go + MyGo desktop": "Go + MyGo 桌面端",
	"Core":              "核心",
	"Configuration":     "配置",
	"Pages":             "页面",
	"Native MyGo UI":    "原生 MyGo 界面",
	"Start server":      "启动服务器",
	"Start client":      "启动客户端",
	"Stop":              "停止",
	"Stop core":         "停止核心",

	// Overview
	"Core status":       "核心状态",
	"Connected clients": "已连接客户端",
	"Active computer":   "当前活动电脑",
	"Settings file":     "设置文件",
	"Server config":     "服务器配置",
	"Quick setup":       "快速设置",
	"Mode":              "模式",
	"Computer name":     "电脑名称",
	"Remote server":     "远程服务器",
	"Save settings":     "保存设置",
	"Save & start":      "保存并启动",
	"Wire protocol": "通信协议",
	"Implements wire protocol v1.0–1.8: TLS pinned identities, clipboard chunking, multi-monitor edge links, scroll scaling, option negotiation, keep-alives and native OS input injection.": "实现通信协议 v1.0–1.8：TLS 固定身份认证、剪贴板分块传输、多显示器边缘切换、滚轮缩放、选项协商、保活以及原生系统输入注入。",
	"1.8 protocol":       "1.8 协议",
	"TLS + fingerprints": "TLS + 指纹验证",
	"Clipboard":          "剪贴板",
	"MyGo native UI":     "MyGo 原生界面",

	// Computers
	"Add a computer": "添加电脑",
	"e.g. laptop or workstation.local": "例如 laptop 或 workstation.local",
	"New computer":                     "新电脑",
	"Add computer":                     "添加电脑",
	"Configured computers":             "已配置电脑",
	"The server computer is the one whose name appears in core/computerName. Client computers connect using their own configured name.": "服务器电脑的名称会写入 core/computerName；客户端电脑使用各自配置的名称连接。",
	"No computers configured yet. Add one above.": "尚未配置电脑，请在上方添加。",
	"This is the local server computer":           "这是本机服务器电脑",
	"Remote client computer":                      "远程客户端电脑",
	"SERVER":                                      "服务器",
	"Set as server":                               "设为服务器",
	"Remove":                                      "移除",

	// Layout
	"Screen grid": "屏幕网格",
	"Place each computer in the cell matching its physical position. Adjacent occupied cells become left/right/up/down links.":                                                                       "将每台电脑放入与其物理位置对应的单元格。相邻且非空的单元格会生成左/右/上/下切换链接。",
	"Unplaced computers": "未放置的电脑",
	"Drop a computer here to remove it from the grid.": "将电脑拖到这里可从网格中移除。",
	"All computers are placed on the grid.":            "所有电脑都已放置到网格中。",
	"Drop computer here":                               "拖放电脑到这里",
	"Removed %s from the grid.":                        "已将 %s 从网格中移除。",
	"Moved %s to cell %d.":                             "已将 %s 移动到单元格 %d。",
	"Swapped %s and %s.":                               "已交换 %s 和 %s 的位置。",
	"Columns":                                          "列数",
	"Grid columns":                                     "网格列数",
	"Rows":                                             "行数",
	"Grid rows":                                        "网格行数",
	"Apply grid size":                                  "应用网格尺寸",
	"Place local computer":                             "放置本机",
	"Local computer is already placed.":                "本机已经放置过了。",
	"Placed %s in cell %d.":                            "已将 %s 放入单元格 %d。",
	"No empty cell left; remove a computer from a cell first.": "没有空单元格了，请先移除某个单元格中的电脑。",
	"Apply layout to server config":                            "将布局应用到服务器配置",
	"Cell %d":                                                  "单元格 %d",
	"Computer in cell %d":                                      "单元格 %d 中的电脑",
	"empty":                                                    "空",
	"Server configuration":                     "服务器配置",
	"Validate & save":                          "验证并保存",
	"Server configuration saved.":              "服务器配置已保存。",
	"Reload from disk":                         "从磁盘重新加载",
	"Reloaded server configuration from disk.": "已从磁盘重新加载服务器配置。",
	"Open layout file":                         "打开布局文件",

	// Hotkeys
	"Add input-filter rule": "添加输入过滤规则",
	"Condition":                 "条件",
	"Hotkey condition":          "快捷键条件",
	"Action":                    "动作",
	"Hotkey action":             "快捷键动作",
	"On release":                "释放时",
	"optional release actions":  "可选的释放动作",
	"Release actions":           "释放动作",
	"Add hotkey":                "添加快捷键",
	"Reload from server config": "从服务器配置重新加载",
	"Configured hotkeys":        "已配置快捷键",
	"No hotkey rules yet. Add one above, or edit section: options in the server configuration.": "暂无快捷键规则，可在上方添加，或编辑服务器配置中的 section: options。",
	"Supported conditions and actions": "支持的条件和动作",
	"Conditions: keystroke(...), mousepress(...), and boolean combinations (and, or, not) with active, screen(name), connected, modifiers, etc. Actions include switchToScreen(name), switchInDirection(left|right|up|down), toggleCursor(), lockCursorToScreen(toggle), mousebutton(...), keystroke(...), and screenSaver().": "条件：keystroke(...)、mousepress(...) 以及与 active、screen(name)、connected、modifiers 等的布尔组合（and、or、not）。动作包括 switchToScreen(name)、switchInDirection(left|right|up|down)、toggleCursor()、lockCursorToScreen(toggle)、mousebutton(...)、keystroke(...) 和 screenSaver()。",

	// Settings
	"Core & network":              "核心与网络",
	"Listen interface":            "监听网卡",
	"0.0.0.0 (all interfaces)":    "0.0.0.0（所有网卡）",
	"Port":                        "端口",
	"Reconnect interval":          "重连间隔",
	"Reconnect interval (ms)":     "重连间隔 (毫秒)",
	"Log level":                   "日志级别",
	"Keep-alive interval (ms)":    "保活间隔 (毫秒)",
	"Keep-alive interval ms":      "保活间隔（毫秒）",
	"Prevent sleep while sharing": "共享时阻止休眠",
	"Keep the computer awake while Lan Mouse is running (core/preventSleep).": "Lan Mouse 运行期间保持电脑唤醒（core/preventSleep）。",
	"Server keep-alive": "服务器保活",
	"Send periodic CALV keep-alives and disconnect dead clients.": "定期发送 CALV 保活消息并断开失联客户端。",
	"Win32 keep foreground": "Win32 保持前台",
	"Ask Windows to keep the server process responsive for global hooks.": "请求 Windows 保持服务器进程响应，以确保全局钩子正常工作。",
	"Server options":        "服务器选项",
	"Protocol":              "协议",
	"Clipboard limit (MB)":  "剪贴板上限 (MB)",
	"Clipboard limit MB":    "剪贴板上限 MB",
	"Switch delay (ms)":     "切换延迟 (毫秒)",
	"Switch delay ms":       "切换延迟（毫秒）",
	"Double-tap delay (ms)": "双击延迟 (毫秒)",
	"Double-tap delay ms":   "双击延迟（毫秒）",
	"Enter command":         "进入命令",
	"Exit command":          "退出命令",
	"command run when cursor enters this computer": "光标进入本机时运行的命令",
	"command run when cursor leaves this computer": "光标离开本机时运行的命令",
	"Share clipboard": "共享剪贴板",
	"Synchronize text, HTML and bitmap clipboard data with clients.": "与客户端同步文本、HTML 和位图剪贴板数据。",
	"Relative mouse moves": "相对鼠标移动",
	"Send relative pointer motion instead of absolute coordinates.": "发送相对指针移动，而不是绝对坐标。",
	"Enable switch delay":                                      "启用切换延迟",
	"Wait before switching to an adjacent computer.":           "切换到相邻电脑前先等待片刻。",
	"Enable double-tap switch":                                 "启用双击切换",
	"Require a double tap at a screen edge to switch.":         "需要在屏幕边缘双击才会切换。",
	"Default lock to computer":                                 "默认锁定到当前电脑",
	"Start with the cursor locked to the active screen.":       "启动时将光标锁定在当前活动屏幕。",
	"Disable lock to computer":                                 "禁止锁定到当前电脑",
	"Prevent locking the cursor to a single computer.":         "阻止将光标锁定到单独一台电脑。",
	"Run enter command":                                        "运行进入命令",
	"Run the configured enter command on screen entry.":        "光标进入屏幕时运行配置的进入命令。",
	"Run exit command":                                         "运行退出命令",
	"Run the configured exit command on screen exit.":          "光标离开屏幕时运行配置的退出命令。",
	"Client options":                                           "客户端选项",
	"Horizontal scroll scale":                                  "水平滚轮缩放",
	"Vertical scroll scale":                                    "垂直滚轮缩放",
	"Language synchronization":                                 "语言布局同步",
	"Apply language layout changes sent by the server (LSYN).": "应用服务器发送的键盘语言布局变更（LSYN）。",
	"Invert horizontal scroll":                                 "反转水平滚轮",
	"Reverse horizontal wheel direction.":                      "反转水平滚轮方向。",
	"Invert vertical scroll":                                   "反转垂直滚轮",
	"Reverse vertical wheel direction.":                        "反转垂直滚轮方向。",
	"Save":                                                     "保存",
	"Language":                                                 "语言",
	"Interface language":                                       "界面语言",
	"Apply language":                                           "应用语言",
	"Language changed.":                                        "界面语言已切换。",

	// Security
	"TLS identity":       "TLS 身份",
	"TLS identity error": "TLS 身份错误",
	"Peers are authenticated with self-signed TLS certificates pinned by SHA-256 fingerprint. Trusted peer fingerprints are stored in v2:sha256: format.": "对端使用自签名 TLS 证书，并通过 SHA-256 指纹固定身份。可信对端指纹以 v2:sha256: 格式存储。",
	"Certificate path": "证书路径",
	"Key size":         "密钥长度",
	"Enable TLS":       "启用 TLS",
	"Enable QUIC transport": "启用 QUIC 传输",
	"Serve the wire protocol over QUIC (UDP) on the same port as TCP; requires TLS.": "在 TCP 同一端口上通过 QUIC (UDP) 提供 通信协议；需要启用 TLS。",
	"Try QUIC (UDP) first and fall back to TCP when the server does not support it; requires TLS.": "优先尝试 QUIC (UDP)，服务器不支持时回退到 TCP；需要启用 TLS。",
	"Encrypt all Lan Mouse traffic and require peer certificates.":    "加密所有 Lan Mouse 流量并要求对端提供证书。",
	"Check peer fingerprints":                                        "检查对端指纹",
	"Pin peer certificates and trust new fingerprints on first use.": "固定对端证书，并在首次使用时信任新指纹。",
	"Generate / load identity":                                       "生成 / 加载身份",
	"Copy fingerprint":                                               "复制指纹",
	"Fingerprint copied to the system clipboard.":                    "指纹已复制到系统剪贴板。",
	"Local certificate fingerprint":                                  "本机证书指纹",
	"No certificate has been generated yet.":                         "尚未生成证书。",
	"Random art":                                                     "随机艺术图",
	"Trusted peers":                                                  "可信对端",
	"Review peers recorded by trust-on-first-use. Remove this file when you want to re-verify a peer.": "查看首次使用即信任（TOFU）记录的对端。如需重新验证某个对端，可删除相应文件。",
	"Trusted peer fingerprints": "可信对端指纹",
	"Refresh":                   "刷新",
	"Clear trusted peers":       "清除可信对端",
	"Clear trusted peers?":      "清除可信对端？",
	"Forget all trusted client and server fingerprints?":                             "忘记所有已信任的客户端和服务器指纹？",
	"Peers will be trusted again on first use when fingerprint checking is enabled.": "启用指纹检查时，对端将在首次连接时重新被信任。",
	"Cancel":                          "取消",
	"Clear":                           "清除",
	"Could not clear trusted peers: ": "无法清除可信对端：",
	"Trusted peer databases cleared.": "可信对端数据库已清除。",

	// Logs
	"Core log":         "核心日志",
	"in-memory buffer": "内存缓冲区",
	"Live log output from the in-process core. File: ": "进程内核心的实时日志。文件：",
	"Copy log":                            "复制日志",
	"Log copied to the system clipboard.": "日志已复制到系统剪贴板。",
	"Clear log":                           "清空日志",
	"Log buffer cleared.":                 "日志缓冲区已清空。",

	// Desktop menus / tray / dialogs
	"File":                                  "文件",
	"Start as Server":                       "以服务器启动",
	"Start as Client":                       "以客户端启动",
	"Stop Core":                             "停止核心",
	"Show Lan Mouse":                        "显示 Lan Mouse",
	"Help":                                  "帮助",
	"About Lan Mouse":                       "关于 Lan Mouse",
	"Open Settings Folder":                  "打开设置文件夹",
	"Quit Lan Mouse":                        "退出 Lan Mouse",
	"Desktop shell: github.com/egoist/mygo": "桌面外壳：github.com/egoist/mygo",
	"Show or focus Lan Mouse":               "显示或聚焦 Lan Mouse",
	"Trust this peer?":             "信任这个对端？",
	"A peer presented a new TLS certificate fingerprint.":                      "对端出示了一个新的 TLS 证书指纹。",
	"Compare this fingerprint with the other computer before trusting it:\n\n": "信任前请先与另一台电脑核对以下指纹：\n\n",
	"Reject": "拒绝",
	"Trust":  "信任",

	// Validation / notices / status
	"%s must be a whole number between %d and %d":  "%s 必须是 %d 到 %d 之间的整数",
	"%s must be a number between %g and %g":        "%s 必须是 %g 到 %g 之间的数字",
	"Grid width":                                   "网格宽度",
	"Grid height":                                  "网格高度",
	"Clipboard size":                               "剪贴板大小",
	"Switch delay":                                 "切换延迟",
	"Double-tap delay":                             "双击延迟",
	"TLS key size":                                 "TLS 密钥长度",
	"Keep-alive interval":                          "保活间隔",
	"Settings saved.":                              "设置已保存。",
	"TLS identity ready: ":                         "TLS 身份已就绪：",
	"Trusted clients (server)":                     "可信客户端（服务器）",
	"Trusted servers (client)":                     "可信服务器（客户端）",
	"error: ":                                      "错误：",
	"hotkey rule is empty":                         "快捷键规则为空",
	"not a valid input-filter rule: %q":         "不是有效的输入过滤规则：%q",
	"hotkey needs a condition and an action":       "快捷键需要同时包含条件和动作",
	"fix the server config first: %w":              "请先修正服务器配置：%w",
	"Enter both a hotkey condition and an action.": "请同时填写快捷键条件和动作。",
	"That hotkey already exists.":                  "该快捷键已存在。",
	"Hotkey added.":                                "快捷键已添加。",
	"Hotkey removed.":                              "快捷键已移除。",
	"Server config error: ":                        "服务器配置错误：",
	"Loaded %d hotkey rule(s).":                    "已加载 %d 条快捷键规则。",
	"server config: %w":                            "服务器配置：%w",
	"Grid resized to %d × %d.":                     "网格已调整为 %d × %d。",
	"generated layout is invalid: ":                "生成的布局无效：",
	"Screen layout written to the server configuration. Restart the server to apply it.": "屏幕布局已写入服务器配置，重启服务器后生效。",
	"Enter a computer name first.": "请先输入电脑名称。",
	"Computer names may contain letters, digits, dots, underscores and interior hyphens.": "电脑名称可包含字母、数字、点、下划线和中间的连字符。",
	"That computer already exists.":                                          "该电脑已存在。",
	"The server computer cannot be removed. Change the computer name first.": "无法移除服务器电脑，请先修改电脑名称。",
	"Added computer %s.":                                                     "已添加电脑 %s。",
	"Removed computer %s.":                                                   "已移除电脑 %s。",
	"%s will be the server computer after saving settings.":                  "%s 将在保存设置后成为服务器电脑。",
	"%s started":                     "%s已启动",
	"Invalid settings":               "设置无效",
	"Invalid server configuration":   "服务器配置无效",
	"Starting ":                      "正在启动 ",
	"…":                              "…",
	"Core failed to start: ":         "核心启动失败：",
	"Could not start Lan Mouse core": "无法启动 Lan Mouse 核心",
	"Stopped":                        "已停止",
	"Core is not running.":           "核心未运行。",
	"No clients connected.":          "没有已连接的客户端。",
	"Server running":                 "服务器运行中",
	"Listening on %s · protocol v%d.%d · %s":            "正在监听 %s · 协议 v%d.%d · %s",
	"Client mode — input is forwarded from the server.": "客户端模式 — 输入由服务器转发。",
	"Client connected":                    "客户端已连接",
	"Connected to %s:%s · protocol v1.%d": "已连接到 %s:%s · 协议 v1.%d",
	"Client connecting":                   "客户端正在连接",
	"Trying to reach %s:%s…":              "正在尝试连接 %s:%s…",
	"designed for wire protocol v1.8": "面向协议 v1.8 设计",

	// Role separation / YAML configuration
	"Choose how this computer participates in the share.":                      "选择这台电脑在共享中的角色。",
	"Share this computer's mouse and keyboard with other computers.":           "把这台电脑的鼠标和键盘共享给其他电脑使用。",
	"Control this computer from another computer's shared mouse and keyboard.": "使用另一台电脑共享的鼠标和键盘控制这台电脑。",
	"Enter server mode": "进入服务端",
	"Enter client mode": "进入客户端",
	"Switch role":       "切换角色",
	"Server settings":   "服务端设置",
	"Client settings":   "客户端设置",
	"Server & network":  "服务端与网络",
	"Client & network":  "客户端与网络",
	"Connection status": "连接状态",
	"Connection":        "连接",
	"Configure this server and the clients it shares with. Changes are saved to the YAML settings file.":                                                                                             "配置本服务端及其共享的客户端，修改会保存到 YAML 设置文件。",
	"Choose the server this computer connects to. Changes are saved to the YAML settings file.":                                                                                                      "选择本客户端要连接的服务器，修改会保存到 YAML 设置文件。",
	"Each remote desktop that participates in the share needs a computer entry. Names may contain letters, digits, dots, underscores and interior hyphens.":                                          "每个参与共享的远程桌面都需要一个电脑条目。名称可包含字母、数字、点、下划线和中间的连字符。",
	"The server computer is this computer's configured name. Client computers connect using their own configured name.":                                                                              "服务端电脑即本机配置的电脑名称，客户端电脑使用各自配置的名称连接。",
	"Drag a computer card into a grid cell to place it. Drag between cells to move or swap, or drop it on Unplaced computers to remove it. Adjacent occupied cells become left/right/up/down links.": "将电脑卡片拖入网格单元格即可放置。在单元格之间拖动可移动或交换位置，拖到“未放置的电脑”区域可移除。相邻且非空的单元格会生成左/右/上/下切换链接。",
	"Server configuration (server.yaml)":                                               "服务器配置 (server.yaml)",
	"Advanced link/option/hotkey editor. The file is validated as YAML before saving.": "高级链接/选项/快捷键编辑器。保存前会验证 YAML 文件。",
	"Hotkey rules are stored in server.yaml, such as keystroke(Control+Alt+F9)=toggleCursor(). The optional release part runs when the keys are released.": "快捷键规则保存在 server.yaml 中，例如 keystroke(Control+Alt+F9)=toggleCursor()。可选的释放部分会在按键松开时执行。",
	"No hotkey rules yet. Add one above, or edit hotkeys in the server configuration.":                                                                     "暂无快捷键规则，可在上方添加，或编辑服务器配置中的 hotkeys。",
	"Keep the computer awake while Lan Mouse is running.":                                                                                                  "Lan Mouse 运行期间保持电脑唤醒。",
	"Forget all trusted peer fingerprints?":                                                                                                                "忘记所有已信任的对端指纹？",
	"Not connected.":                                                                                                                                       "未连接。",
	"Updated layout with newly connected clients.":                                                                                                         "已根据新连接的客户端更新布局。",
	"Monitor resolutions refreshed.":                                                                                                                       "已刷新显示器分辨率。",
	"Start the server to detect the local resolution.":                                                                                                     "启动服务端后即可检测本机分辨率。",
	"Monitors arranged in a row.":                                                                                                                          "已将所有显示器横向排列。",
	"Removed %s from the layout.":                                                                                                                          "已将 %s 从布局中移除。",
	"%s is already on the layout.":                                                                                                                         "%s 已在布局中。",
	"Placed %s on the layout.":                                                                                                                             "已将 %s 放入布局。",
	"No monitors are placed on the layout.":                                                                                                                "布局中还没有显示器。",
	"Layout applied and active on the running server.":                                                                                                     "布局已应用并在运行中的服务端立即生效。",
	"Screen layout written to the server configuration.":                                                                                                   "屏幕布局已写入服务器配置。",
	"No monitors placed yet. Add one from the unplaced computers below.":                                                                                   "尚未放置显示器，可从下方未放置的电脑中添加。",
	"Remove from layout":                                                                                                                                   "从布局移除",
	"Drag a card onto the canvas above, or click Place.":                                                                                                   "将卡片拖到上方画布，或点击“放置”。",
	"All computers are placed on the layout.":                                                                                                              "所有电脑都已放入布局。",
	"Place":               "放置",
	"Monitor arrangement": "显示器排列",
	"Drag monitors freely to match their physical arrangement. Screens snap to nearby edges; touching edges with overlap create switch links. Resolutions scale proportionally and update automatically.": "自由拖动显示器以匹配实际摆放位置。靠近其他屏幕边缘时会自动吸附；边缘贴合且有重叠时会生成跨屏切换链接。分辨率按比例显示并自动更新。",
	"Auto arrange":                    "自动排列",
	"Refresh resolutions":             "重新检测分辨率",
	"Apply layout":                    "应用布局",
	"Placed monitors":                 "已放置的显示器",
	"Reset zoom":                      "重置缩放",
	"Scroll over the canvas to zoom.": "在画布上滚动鼠标滚轮可缩放。",
}
