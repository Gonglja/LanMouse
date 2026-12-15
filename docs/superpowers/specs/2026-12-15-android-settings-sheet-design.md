# Android 设置弹层（右下角滑块入口）设计

日期：2026-12-15
状态：已确认，待实现

## 背景与目标

在现有「状态优先 · 翠绿」Android 客户端基础上增加更多可配置项，入口为右下角悬浮按钮
（用调节滑块图标代替齿轮），点击弹出底部设置弹层。保持零 AndroidX/Material 依赖。

## 范围

包含：

- 主页右下角悬浮按钮（48dp 绿色渐变圆形 + 白色三滑块矢量图标）打开底部设置弹层；
- 连接信息（PC 地址、端口、设备名称）从主页移入设置弹层，主页只留状态大卡、无障碍卡、
  `fingerprint_changed` 时的重置信任按钮、状态详情；
- 设置项：连接信息、QUIC (UDP) 开关、剪贴板同步开关、反转垂直/水平滚轮、
  垂直/水平滚轮缩放（0.1–10）、重置信任（带确认）、版本信息；
- 配置持久化到 `SharedPreferences("lanmouse")`，下次连接生效；
- `mobile.Session` 新增 gomobile 可绑定的 `SetOptions`，把 QUIC 与滚轮配置传入 Go 客户端；
- 纯 Kotlin 设置模型与校验 + JVM 单测；Go 端选项映射测试。

不包含：

- 新增独立 Activity、AndroidX/Material 依赖；
- 自动重连间隔、日志查看等其它配置；
- 桌面端/协议改动；
- 应用图标变更。

## 主页调整

- `activity_main.xml` 根布局改为 `FrameLayout`（`id=root`）：
  - 子 1：现有 `ScrollView`（`id=scrollView`），内容移除「连接配置」小标签与配置卡；
  - 子 2：`ImageButton`（`id=settingsButton`），48dp，右下角，`marginEnd=20dp`、
    `marginBottom=20dp`，背景 `bg_gear_button.xml`（accent_start→accent_end 渐变椭圆），
    图标 `ic_tune.xml`（白色三滑块），`contentDescription="设置"`。
- insets 监听从 `ScrollView` 移到根 `FrameLayout`：对 `systemBars()`（主页无输入框，
  不需要 IME inset）设置 `padding(left, top, right, bottom)`，使齿轮与内容都避开状态栏、
  挖孔与手势导航条；保留 API 30+ 的 `setDecorFitsSystemWindows(false)`。
- 保留：标题区、状态大卡（含主操作按钮）、无障碍服务卡、`resetButton`（仅
  `fingerprint_changed` 显示，行为不变）、状态详情文本。
- 主页不再持有连接输入框；`host/port/name` 保存在内存字段与 SharedPreferences 中，
  每次显示/设置保存后刷新。

## 底部设置弹层

- 新增 `SettingsSheet.kt`：封装 `android.app.Dialog` 生命周期与视图绑定，不继承 Activity。
- 窗口：`Theme.LanMouse.Sheet`（透明窗口背景、无标题、`windowIsFloating=false`、
  背景变暗、底部滑入/滑出动画 `Anim.LanMouse.Sheet`），宽高 `MATCH_PARENT`，
  重力 `BOTTOM`；`SOFT_INPUT_ADJUST_RESIZE` 让键盘弹出时内容上移。
- 布局 `sheet_settings.xml`：
  - 透明根 `FrameLayout`（点击空白处关闭；`onClick` 触发保存并关闭）；
  - `ScrollView`（`layout_gravity=bottom`，`layout_marginTop=48dp`，背景 `bg_sheet.xml`：
    卡片色、顶部圆角 20dp）内部垂直内容：
    - 顶部拖动条（36×4dp 圆角，次要色 30%）；
    - 标题行：左侧「设置」（15sp 粗体），右侧「完成」文字按钮（accent_text，粗体）；
    - 分组「连接」：PC 地址 / 端口 / 设备名称三行，输入框样式复用现有（无下划线、
      右对齐、透明背景），每行下方可展开红色错误小字；
    - 分组「传输与输入」：QUIC (UDP) 开关、剪贴板同步开关、反转垂直滚轮开关、
      反转水平滚轮开关、垂直滚轮缩放、水平滚轮缩放（数字输入框 0.1–10，行下错误提示）；
    - 分组「安全与关于」：重置信任行（危险色文字 + ›，点击弹确认 `AlertDialog`，
      确认后发送 `ACTION_RESET_TRUST` 并关闭弹层）、版本行（"版本 x.y.z" 只读，值取
      `packageManager.getPackageInfo(packageName, 0).versionName`）；
    - 底部提示小字：「连接与输入设置将在下次连接时生效」。
- 关闭方式：点「完成」、点遮罩空白处、按返回键。关闭时尝试保存：
  - 连接三字段允许任意值（空地址/非法端口保持旧行为：连接时校验并再次打开设置弹层显示错误）；
  - 滚轮缩放通过 `validateScrollScale` 校验，非法时在对应行显示
    「请输入 0.1–10 的数字」并**不关闭弹层**，直到修正或改回合法值；
  - 保存合法值到 SharedPreferences 后回调 `onSaved`，主页刷新内存字段与状态区。
- 开关样式：`Switch` 使用 `res/color/switch_thumb.xml` 与 `switch_track.xml`
  颜色选择器（选中 accent_text / 未选灰色），开关本身保持平台 `Switch`。
- 弹层打开时若由主页连接校验失败触发，则在对应行显示已有错误并把焦点/滚动定位到
  连接分组。
- 深色模式：`bg_sheet`/`bg_card`/文字/开关颜色全部走已有 `values`/`values-night` 资源；
  弹层主题在 `values/themes.xml` 与 `values-night/themes.xml` 中各定义一份。

## 配置项与持久化

SharedPreferences 文件仍为 `"lanmouse"`，新增/沿用键：

| 键 | 类型 | 默认值 | 说明 |
|---|---|---|---|
| `host` | String | `""` | PC 地址 |
| `port` | String | `"24800"` | 端口文本（连接时校验 1–65535） |
| `name` | String | `"Android"` | 设备名称 |
| `quic` | Boolean | `true` | QUIC (UDP) 开关 |
| `clipboard` | Boolean | `true` | 剪贴板同步开关 |
| `invert_y` | Boolean | `false` | 反转垂直滚轮 |
| `invert_x` | Boolean | `false` | 反转水平滚轮 |
| `scroll_y` | Float | `1.0` | 垂直滚轮缩放（0.1–10） |
| `scroll_x` | Float | `1.0` | 水平滚轮缩放（0.1–10） |

纯 Kotlin `SettingsModel.kt`（无 Android 依赖，可 JVM 单测）：

- `data class AppSettings(host, port, name, quic, clipboard, invertX, invertY, scrollX, scrollY)`；
- 常量：`SCROLL_MIN = 0.1`、`SCROLL_MAX = 10.0`、`DEFAULT_SCROLL = 1.0`；
- `validateScrollScale(text: String): Double?`：trim 后解析失败或超出 `0.1..10` 返回 null，
  否则返回数值；
- `formatScrollScale(value: Double): String`：输出最短十进制形式，至少保留一位小数
  （`1.0`、`1.5`、`0.25`）；
- `clampScrollScale(value: Double): Double`：`NaN`/无穷大返回 `1.0`；小于 `0.1` 夹到 `0.1`；
  大于 `10` 夹到 `10`；其余原样返回，供读取旧偏好兜底。

## 连接与配置传递

- `MainActivity.startSession()` 从当前 `AppSettings` 读取值构造 `Intent`：
  - `action=ACTION_START`，extras：`host`、`port`、`name`、`quic`、`clipboard`、
    `scroll_x`、`scroll_y`、`invert_x`、`invert_y`。
- `onPrimaryClick()` 逻辑：
  1. 活跃状态点击 → `stopSession()`（不变）；
  2. `validateInput(settings.host, settings.port)` 有错 → 打开设置弹层并显示行内错误；
  3. 无障碍未开启 → 现有滚动定位与提示逻辑（不变）；
  4. `startSession()`。
- `ForegroundService.startSession(intent)`：
  - 读取 extras，缺省时使用上表默认值（兼容旧调用/测试）；
  - `MobileBackendImpl(applicationContext, clipboardEnabled = clipboard)`；
  - `s.setOptions(quic, scrollX, scrollY, invertX, invertY)` 后再 `s.start(...)`。
- `MobileBackendImpl`：
  - 构造函数新增 `clipboardEnabled: Boolean = true`；
  - `clipboard()` 在关闭时返回 `null`，`setClipboard()` 在关闭时直接返回；
  - 其余行为不变。
- 生效时机：所有设置下次连接生效；重置信任立即停止会话并清除该主机指纹（沿用现有
  `ACTION_RESET_TRUST` 行为）。

## Go 端（mobile 包）

`mobile/session.go`：

- `Session` 增加字段：`quic bool`（默认 true）、`scrollX, scrollY float64`（默认 1）、
  `invertX, invertY bool`（默认 false）。
- 新增导出方法（gomobile 可绑定）：

```go
// SetOptions configures protocol options for the next Start call.
func (s *Session) SetOptions(quic bool, scrollX, scrollY float64, invertX, invertY bool)
```

  - 对缩放值做范围夹取：`NaN`/无穷大 → 1.0，小于 0.1 → 0.1，大于 10 → 10；
  - 加锁保存，只影响下一次 `Start`。
- 纯函数 `applyClientSettings(settings *config.Values, quic bool, scrollX, scrollY float64, invertX, invertY bool)`
  写入：`core/quic`、`client/xScrollScale`、`client/yScrollScale`、`client/invertXScroll`、
  `client/invertYScroll`；`Start` 中调用它，并把 `client.Options.QUIC` 设为 `s.quic`
  （关闭 QUIC 后只走 TCP，不再尝试 UDP）。
- `Start` 保持现有签名，旧调用（不调用 `SetOptions`）行为与之前一致。
- 重新生成 `android/app/libs/mobile.aar`（`make mobile-aar`）。

## 文件改动清单

新增：

- `android/app/src/main/java/com/lanmouse/SettingsModel.kt`
- `android/app/src/main/java/com/lanmouse/SettingsSheet.kt`
- `android/app/src/test/java/com/lanmouse/SettingsModelTest.kt`
- `android/app/src/main/res/layout/sheet_settings.xml`
- `android/app/src/main/res/drawable/ic_tune.xml`
- `android/app/src/main/res/drawable/bg_gear_button.xml`
- `android/app/src/main/res/drawable/bg_sheet.xml`
- `android/app/src/main/res/color/switch_thumb.xml`
- `android/app/src/main/res/color/switch_track.xml`
- `android/app/src/main/res/anim/sheet_enter.xml`
- `android/app/src/main/res/anim/sheet_exit.xml`
- `mobile/options_test.go`

修改：

- `android/app/src/main/res/layout/activity_main.xml`（根布局、齿轮/滑块按钮、移除配置卡）
- `android/app/src/main/java/com/lanmouse/MainActivity.kt`
- `android/app/src/main/java/com/lanmouse/ForegroundService.kt`
- `android/app/src/main/java/com/lanmouse/MobileBackendImpl.kt`
- `android/app/src/main/res/values/strings.xml`、`values/themes.xml`、`values-night/themes.xml`
- `mobile/session.go`
- `android/app/libs/mobile.aar`（重新生成，构建产物在 .gitignore 中，按现有流程本地生成）

## 测试与验证

- `SettingsModelTest`：`validateScrollScale` 覆盖合法/边界（0.1、10）/越界（0、0.09、10.01）/
  非数字/空串/前后空格；`formatScrollScale` 覆盖 1.0、1.5、0.25；`clampScrollScale` 覆盖越界与 NaN。
- Go `mobile` 包测试：`applyClientSettings` 写入预期配置键值；`SetOptions` 越界夹取；
  `go test ./mobile/...` 与 `make test` 通过。
- Android：`:app:testDebugUnitTest :app:assembleDebug` 通过；产物安装到 15 Ultra。
- 真机人工检查：
  1. 主页右下角滑块按钮显示正常，深浅色与状态卡/无障碍卡协调，不遮挡内容；
  2. 打开弹层可见全部配置项，滑入动画与遮罩正常，点「完成」/遮罩/返回均可关闭（缩放非法时阻止关闭并提示）；
  3. 修改地址/端口/名称后主页连接使用新值；空地址点连接自动打开弹层并显示错误；
  4. 关闭 QUIC 后连接走 TCP（日志/连接状态正常）；开启时 QUIC 正常；
  5. 滚轮缩放与反转在连接后生效；剪贴板关闭时双向不同步；
  6. 重置信任弹出确认，确认后停止会话并清除指纹；
  7. 版本行显示当前 versionName；系统切深色后弹层与主页配色一致。
