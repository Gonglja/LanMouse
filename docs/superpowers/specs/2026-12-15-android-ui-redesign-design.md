# Android 客户端 UI 重设计（状态优先 · 翠绿）

日期：2026-12-15
状态：已确认，待实现

## 背景与目标

当前 Android 客户端（`android/app/src/main/java/com/lanmouse/MainActivity.kt`）是纯代码
堆叠的系统默认控件，无主题、无卡片、无视觉层次，`AndroidManifest` 使用
`Theme.Material.Light`。本次在**不改变连接/协议/前台服务行为**的前提下：

- 按「状态优先 · 翠绿」方向重做单页 UI；
- 默认浅色，系统深色时自动切换深色；
- 做轻度交互体验优化（状态映射、内联校验、无障碍引导、键盘流转）。

## 范围

包含：

- XML 布局 + 主题/样式/颜色资源 + 自定义 shape/selector drawable；
- 状态大卡（渐变背景、圆点、主/副标题、协议 chip、内嵌主按钮）；
- 连接配置卡（PC 地址 / 端口 / 设备名称，带内联错误提示）；
- 无障碍服务引导卡；
- 重置信任按钮（仅 `fingerprint_changed` 显示）；
- 状态详情文本（小字、可选中复制）；
- 状态到视觉的纯 Kotlin 映射与输入校验函数，配 JVM 单元测试；
- 浅色/深色（`values-night`）完整配色。

不包含：

- 启动图标（launcher icon）、应用名变更；
- 日志/状态历史面板等新功能；
- 新增第三方依赖（保持 `android.useAndroidX=false`，零新增依赖）；
- 协议、Go `mobile/` 包、桌面端、前台服务与无障碍服务逻辑变更。

## 页面结构

单页纵向滚动，左右 16dp 边距，顶部处理系统栏/IME insets（保留现有 API 30+ 的
edge-to-edge 处理方式）。自上而下：

1. **标题区**：`Lan Mouse`（20sp 粗体）+ 副标题「把手机变成电脑副屏」（12sp 次要色），
   右侧 36dp 圆角图标块（浅绿底 + 鼠标符号/矢量 drawable）。
2. **状态大卡**（圆角 18dp，按状态切换渐变背景，内边距 16dp）：
   - 第一行：状态圆点 10dp + 主标题（15sp 粗体白色）+ 副标题（12sp 白色 85% 透明）+ 右侧协议 chip「TCP」（白 18% 透明圆角胶囊）；
   - 第二行：主操作按钮（高 44dp、圆角 12dp），未连接类状态为白底深色字「连接」，
     活跃状态为白色描边透明底白字「断开」；
   - 状态为 `fingerprint_changed` 时状态色为红。
3. **「连接配置」小标签**（11sp 次要色）+ **配置卡**（圆角 18dp，白/深色卡片底）：
   - 三个字段行，每行水平排列：左侧标签（13sp 次要色），右侧 `EditText`（14sp 主文字色，
     右对齐、无系统下划线、透明背景）；
   - 行间 1dp 分隔线；
   - 每个字段行下方可展开红色错误小字（12sp，`visibility=gone` 默认）。
4. **无障碍服务卡**（圆角 18dp，可点击，带 ripple 前景）：
   - 左侧 32dp 圆角图标底（已开启：浅绿底 + 对勾；未开启：琥珀底 + 感叹号）；
   - 中间：标题「无障碍服务」+ 副标题（已开启显示「已开启」绿色；未开启显示「未开启，点此去开启」琥珀色）；
   - 右侧「›」；点击跳转 `Settings.ACTION_ACCESSIBILITY_SETTINGS`。
5. **「重置信任」按钮**：仅 `state == "fingerprint_changed"` 显示，白/卡片底 + 1dp 危险色描边 + 危险色文字，圆角 12dp。
6. **状态详情文本**：11sp 次要色、等宽字体、`setTextIsSelectable(true)`，显示
   `状态：<state>` 及 detail（如有）。始终显示。

## 视觉规范

浅色（默认，`values/colors.xml`）：

| Token | 值 |
|---|---|
| bg | `#F3F5F4` |
| card | `#FFFFFF` |
| text_primary | `#13201C` |
| text_secondary | `#6B7A74` |
| divider | `#EEF2F0` |
| accent_start / accent_end | `#0E9F6E` / `#0B7A55` |
| accent_soft | `#E4F5EE` |
| accent_text | `#0E9F6E` |
| danger / danger_soft | `#DC2626` / `#FDECEC` |
| warn / warn_soft | `#D97706` / `#FEF3C7` |
| state_neutral_start / end | `#64748B` / `#475569` |
| state_warn_start / end | `#D97706` / `#B45309` |
| state_ok_start / end | `#0E9F6E` / `#0B7A55` |
| state_danger_start / end | `#EF4444` / `#B91C1C` |

深色（`values-night/colors.xml`）：

| Token | 值 |
|---|---|
| bg | `#0D1512` |
| card | `#16211D` |
| text_primary | `#E8F1ED` |
| text_secondary | `#8EA39B` |
| divider | `#22302B` |
| accent_soft | `#12362A` |
| accent_text | `#34D399` |
| danger / danger_soft | `#F87171` / `#3A1D1D` |
| warn / warn_soft | `#FBBF24` / `#3B2E12` |
| state_neutral | `#475569` / `#334155` |
| state_warn | `#B45309` / `#92400E` |
| state_ok | `#0B7A55` / `#075E42` |
| state_danger | `#B91C1C` / `#991B1B` |

圆角：卡片/状态卡 18dp，输入卡 18dp，按钮与图标底 12dp（图标底另可 10dp）。
字体沿用系统 sans-serif；状态详情用 `monospace`。深色切换通过
`values-night` 实现，无需代码判断：`values/themes.xml` 继承
`@android:style/Theme.Material.Light.NoActionBar`，`values-night/themes.xml` 继承
`@android:style/Theme.Material.NoActionBar`；窗口背景、状态栏/导航栏颜色随主题，
`windowLightStatusBar` 浅色为 true、深色为 false。状态卡片渐变使用按状态动态
`setBackgroundResource`（浅/深各自 drawable 由 `values`/`values-night` 颜色自动解析）。

## 状态映射

纯函数 `statusVisual(state): StatusVisual`，`StatusVisual` 含 `category`
（NEUTRAL / WARN / OK / DANGER）、`title`、`defaultSubtitle`、`active`（是否显示「断开」）：

| state | category | title | defaultSubtitle | active |
|---|---|---|---|---|
| stopped | NEUTRAL | 未连接 | 输入 PC 地址开始连接 | 否 |
| connecting | WARN | 连接中… | 正在连接 PC 服务端 | 是 |
| connected | OK | 已连接 | 正在同步键鼠与剪贴板 | 是 |
| waiting_peer | WARN | 等待对端 | 等待 PC 端接受连接 | 是 |
| reconnecting | WARN | 重连中… | 正在尝试重新连接 | 是 |
| rejected | DANGER | 连接被拒绝 | 对端拒绝了本次连接 | 是 |
| fingerprint_changed | DANGER | 安全指纹已变更 | 请在确认后重置信任并重新连接 | 否 |
| 其他未知值 | NEUTRAL | 未连接 | 输入 PC 地址开始连接 | 否 |

有非空 detail 时，副标题优先显示 detail。状态圆点颜色随 category（`backgroundTintList`）：
NEUTRAL 白 60%、WARN 琥珀、OK 浅绿、DANGER 浅红；渐变背景随 category
切换 `bg_status_<category>` drawable（颜色在浅/深资源中分别解析）。

## 交互与校验

- **输入校验**（纯函数 `validateInput(host, portText): InputErrors`，字段可为空）：
  - host 去空白为空 → PC 地址行下显示「请输入 PC 地址」；
  - portText 非整数或不在 1–65535 → 端口行下显示「端口需为 1–65535」；
  - 名称留空按 `Android` 处理，不报错。
  - 错误在点击主按钮时计算显示；任一字段文本改变时清除对应错误。
- **主按钮始终可点击**（不再因无障碍未开启而禁用）：
  - 活跃状态点击 → 发送 `ACTION_STOP`，状态立即置为 `stopped`（保留现有行为）；
  - 非活跃状态点击 → 先校验输入；再检查无障碍服务，未开启时在无障碍卡副标题处
    以危险色显示「请先开启无障碍服务」并滚动到该卡（同时状态详情区提示），不启动服务；
  - 无障碍已开启且输入合法 → 保存偏好并发送 `ACTION_START`（保留现有行为）。
- **键盘流转**：PC 地址 `imeOptions=next` → 端口 `next` → 设备名称 `done`（收起键盘）。
  `windowSoftInputMode=adjustResize` 保留。
- **无障碍卡**：每次 `render()` 根据 `MouseAccessibilityService.isEnabled(this)`
  更新图标底/文字颜色与副标题。
- **保留**：`POST_NOTIFICATIONS`（API 33+）请求、`onStart/onStop` 广播注册注销、
  `ClipboardBridge.setAppForeground`、`onResume` 渲染、活动状态集合
  `connecting/connected/reconnecting/waiting_peer/rejected/fingerprint_changed`
  以及 `resetButton` 仅在 `fingerprint_changed` 可见。

## 代码与资源改动清单

新增：

- `android/app/src/main/java/com/lanmouse/UiModel.kt`：`StatusVisual`、
  `VisualCategory`、`statusVisual(state)`、`InputErrors`、`validateInput(host, portText)`（纯 Kotlin，无 Android 依赖）。
- `android/app/src/main/res/values/colors.xml`、`values-night/colors.xml`
- `android/app/src/main/res/values/themes.xml`、`values-night/themes.xml`（`Theme.LanMouse`）
- `android/app/src/main/res/values/strings.xml`
- `android/app/src/main/res/layout/activity_main.xml`
- `android/app/src/main/res/drawable/`：
  `bg_card.xml`、4 个状态渐变 `bg_status_neutral/warn/ok/danger.xml`、
  `bg_chip.xml`、`bg_button_connect.xml`、`bg_button_disconnect.xml`、
  `bg_button_reset.xml`、`bg_icon_badge.xml`、`bg_icon_block.xml`、`dot_state.xml`、
  `ic_mouse.xml`、`ic_check.xml`、`ic_alert.xml`（矢量）；`dot_state.xml` 为白色圆形，
  由代码按 category 设置 `backgroundTintList`
- `android/app/src/test/java/com/lanmouse/UiModelTest.kt`

修改：

- `android/app/src/main/java/com/lanmouse/MainActivity.kt`：改用 `setContentView(R.layout.activity_main)`，
  绑定视图与渲染状态；保留服务/广播/偏好/权限逻辑。
- `android/app/src/main/AndroidManifest.xml`：`android:theme="@style/Theme.LanMouse"`；
  activity 增加 `android:configChanges` 非必需，保持现状不变（不新增）。

## 测试与验证

- 新增 JVM 单元测试 `UiModelTest`：覆盖 7 个已知状态 + 未知状态映射、
  `validateInput` 的空/非法端口/边界值（1、65535、0、65536、非数字）/合法输入。
- 运行 `./gradlew :app:testDebugUnitTest :app:assembleDebug`（需 Android SDK 与
  `android/app/libs/mobile.aar`，项目既有环境）。
- 人工检查：浅色与深色（系统切换）、各状态卡切换、输入校验错误显示、无障碍卡
  已开启/未开启、重置信任按钮显隐、键盘流转与 IME 不遮挡。
- 不修改 Go 代码，桌面端 `make test` 不受影响（可选回归）。
