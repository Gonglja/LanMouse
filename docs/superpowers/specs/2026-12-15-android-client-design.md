# Android 客户端设计（副屏 secondary）

日期：2026-12-15
状态：已确认，待实现

## 目标

新增 Android 客户端，作为 Lan Mouse 协议的**副屏（secondary/client）**：由 PC 服务端控制，接收鼠标、键盘事件并通过 Android 无障碍服务注入触摸、文本，支持文本剪贴板同步和屏幕虚拟光标。

## 范围

v1 包含：

- 单页手动配置：PC 地址、端口、本机名称，连接/断开按钮，状态显示。
- 触控：左键点击、拖拽、滚轮（垂直/水平滑动）、右键长按。
- 文本输入：ASCII 可打印字符及常用控制键。
- 文本剪贴板双向同步（不启用文件剪贴板）。
- 屏幕虚拟光标（Overlay）。
- 前台服务保活与连接通知。
- TLS 身份、TOFU 指纹信任与指纹变化拒绝。
- TCP/QUIC 传输复用桌面端 `internal/transport` 与 `internal/client`。

v1 不包含：

- Android 作为服务端（primary）或输入源。
- 文件剪贴板传输。
- 中键点击（忽略）。
- PC 中文输入法产出的非 ASCII 文本按键注入（见已知限制）。

## 架构

```
┌─────────────── Android App (Kotlin, minSdk 26) ──────────┐
│  MainActivity：地址/端口/名称/连接状态                  │
│  ForegroundService：持有 Go 会话 + 通知                   │
│  MouseAccessibilityService：GestureDescription、文本注入  │
│  CursorOverlay：TYPE_ACCESSIBILITY_OVERLAY 悬浮指针       │
│  ClipboardBridge：ClipboardManager 读写 + 防回环          │
│  MobileBackendImpl：实现 Go 导出的 Bridge 接口            │
└───────────────▲──────────────────────────────────────────┘
                │ gomobile bind AAR（失败则降级 c-shared + JNI）
┌───────────────┴──────────── Go ──────────────────────────┐
│  mobile/ 新包（唯一对外 API 面）                          │
│   ├─ Session：Start / Stop / Status / ResetTrust          │
│   ├─ AndroidBackend：实现 input.Backend                   │
│   └─ 复用 internal/client、protocol、transport、secure、  │
│      layout、config、logging（同 module 可访问）           │
└───────────────────────────────────────────────────────────┘
```

职责边界：

- Android 端只负责执行：触摸/文本注入、剪贴板读写、虚拟光标、配置 UI、前台服务。不含协议逻辑。
- Go `mobile/` 包负责会话：TLS 身份与信任持久化、TOFU、调用 `client.New`/`client.Run`、状态回调、输入后端桥接。
- 不修改桌面端行为；桌面端 `make build-all` 与 `make test` 必须保持通过。

## Go API（mobile 包）

`gomobile bind` 限制跨语言类型为基础类型、`[]byte`、字符串与导出接口，不使用 Go channel 跨边界。

```go
type Bridge interface {
    ScreenWidth() int
    ScreenHeight() int
    MoveCursor(x, y int)
    MouseDown(button int)
    MouseUp(button int)
    Wheel(dx, dy int)
    SynthesizeKey(keyID, mask int, keyUp, isRepeat bool)
    ReleaseAllKeys()
    ActiveModifiers() int
    Clipboard(format int) []byte
    SetClipboard(format int, data []byte)
    SetPointerVisible(visible bool)
    Log(message string)
}

type StatusListener interface {
    OnStatus(state, detail string)
}

func NewSession(bridge Bridge) *Session
func (s *Session) SetStatusListener(l StatusListener)
func (s *Session) Start(host string, port int, name, dataDir string) string // 空字符串表示成功，否则为错误文本
func (s *Session) Stop()
func (s *Session) Status() string
func (s *Session) NotifyClipboardChanged()
func (s *Session) ResetTrust()
```

状态字符串：`connecting`、`connected`、`waiting_peer`、`rejected`、`fingerprint_changed`、`reconnecting`、`stopped`，附带 detail 文本供 UI 展示。

AndroidBackend 实现 `input.Backend`：

- `Shape()` 返回 `image.Rect(0, 0, bridge.ScreenWidth(), bridge.ScreenHeight())`。
- `MoveCursor`、`MoveRelative`（后者换算为绝对坐标后调用 `MoveCursor`）、`MouseDown/Up`、`Wheel`、`SynthesizeKey`、`ReleaseAllKeys`、`ActiveModifiers` 转发到 Bridge。
- `Clipboard(FormatText)` 调用 `bridge.Clipboard`；`SetClipboard` 调用 `bridge.SetClipboard`；`ClipboardChanged()` 返回由 `Session.NotifyClipboardChanged()` 触发的内部 channel 缓冲。
- `Enter(mask)` 调用 `SetPointerVisible(true)`；`Leave()` 调用 `SetPointerVisible(false)`。
- `Start()`/`Stop()` 为空操作；`ToggleMask()` 返回 0；`CursorPos()` 返回虚拟光标当前位置。
- 文件剪贴板与 `InputEvents()` 不启用（返回空 channel / 不支持）。

## 配置与信任

- Kotlin 用 `SharedPreferences` 保存 Host/Port/Name；Go 的 `DataDir` 为应用私有目录，存放 TLS 证书、私钥和信任文件。
- Go 侧用 `secure.LoadOrCreate` 生成/加载客户端 TLS 身份。
- 服务端指纹：`mobile/config.go` 维护 `trusted_server.json`（host → fingerprint，单指纹 pin）：
  - 首次连接：TOFU 记录指纹并允许；
  - 指纹相同：允许；
  - 指纹变化：拒绝连接，状态置为 `fingerprint_changed`，不自动重连，需用户调用 `ResetTrust()` 后重试。
- PC 端确认 Android 指纹沿用现有服务端 `secure.PeerPolicy` 流程；Android 侧通过状态回调展示 `waiting_peer` / `rejected`。
- 移动端 settings 固定：`security/tlsEnabled=true`、`security/checkPeerFingerprints=true`、`server/enableClipboard=true`、`core/quic=true`；文本剪贴板上限 1 MB。

## 输入映射（minSdk 26）

| PC 输入 | Android 行为 |
|---|---|
| `MoveCursor(x,y)` | 移动 Overlay 虚拟光标，坐标钳制在屏幕像素范围内 |
| 左键按下后抬起且未移动 | 在光标位置 `dispatchGesture` 点击 |
| 左键按下、拖动、抬起 | `StrokeDescription(willContinue=true)` + `continueStroke` 连续拖拽，直至抬起 |
| 右键 | 光标处长按（约 600 ms） |
| 中键 | 忽略 |
| 滚轮 dy/dx | 光标处单指垂直/水平快速滑动，方向按“向上滚 = 内容向上”换算 |

键盘与文本：

- Kotlin `KeyMap.kt` 将协议 keyID + mask 转为字符或控制键。
- 可打印 ASCII 字符进入缓冲区，空闲 50 ms 或遇到控制键时 flush：优先对焦点可编辑节点执行 `ACTION_SET_TEXT` 插入，失败回退“写剪贴板 + `ACTION_PASTE`”。
- 控制键：Backspace 删除、Enter 节点 IME 动作/换行、Esc 系统 Back、方向键/Home/End 可编辑节点 `ACTION_SET_SELECTION`（尽力而为）。
- Ctrl+C / Ctrl+V / Ctrl+A 映射复制 / 粘贴 / 全选。
- 已知限制：协议按键事件不含 Unicode 字符，PC 中文输入法产出的文字无法通过按键注入；Android 端获取中文依赖剪贴板文本同步后粘贴。UI 提示并在文档写明。

## 剪贴板

- PC → Android：`client.receiveClipboard` → `SetClipboard(FormatText)` → Kotlin `ClipboardManager.setPrimaryClip`。
- Android → PC：`OnPrimaryClipChangedListener` → `Session.NotifyClipboardChanged()` → Go 从 Bridge 读取 → 客户端上传。
- 防回环：Go 侧复用 `lastClipboard` 去重；Kotlin 对自身写入记录内容与 300 ms 时间窗，窗口内触发的变更不回传。
- 只处理 `FormatText`；文件格式忽略。超过 1 MB 的文本丢弃并写日志。

## 生命周期与前后台

- Go 会话由 `ForegroundService` 持有（前台服务类型 `connectedDevice`；Android 14+ 适配前台服务权限声明）。
- 服务端 `Enter` 时显示虚拟光标与通知，`Leave` 时隐藏光标但保持连接。
- 断网/切换网络由 `client.Run()` 的 1s→10s 退避重连处理，通知栏显示“重连中”。
- 用户断开、通知栏停止或服务销毁：`Session.Stop()`、移除 Overlay、清空按键文本缓冲。
- 虚拟光标使用无障碍服务的 `TYPE_ACCESSIBILITY_OVERLAY`，不需要额外悬浮窗权限。

## 错误处理

| 场景 | 行为 |
|---|---|
| 未开启无障碍服务 | 连接按钮置灰并提示去开启，不启动会话 |
| PC 未确认/拒绝 Android 指纹 | 状态 `waiting_peer` / `rejected`，按退避重连 |
| 服务端指纹首次出现 | TOFU 记录后连接 |
| 服务端指纹变化 | 终止会话，状态 `fingerprint_changed`，不自动重试 |
| 网络断开 | 由 `client.Run()` 重连，状态 `reconnecting` |
| 手势注入失败（锁屏/息屏/OEM 限制） | 忽略事件并写日志，不断开连接 |
| 无焦点可编辑节点时注入文本 | 忽略并写日志，剪贴板仍写入系统剪贴板 |
| 剪贴板超 1 MB | 丢弃并写日志 |
| 服务销毁 | 停止会话、移除 Overlay、清空缓冲 |

## 代码布局

```
mobile/
  session.go         Session 生命周期、状态回调
  backend.go         AndroidBackend 实现 input.Backend
  config.go          移动端配置、TLS 身份、TOFU 信任文件
  session_test.go
android/
  settings.gradle.kts / build.gradle.kts / gradle.properties
  app/build.gradle.kts
  app/src/main/AndroidManifest.xml
  app/src/main/java/.../
    MainActivity.kt
    ForegroundService.kt
    MouseAccessibilityService.kt
    CursorOverlay.kt
    ClipboardBridge.kt
    MobileBackendImpl.kt
    KeyMap.kt
  app/src/test/java/.../
    KeyMapTest.kt
    TextBufferTest.kt
    ClipboardBridgeTest.kt
Makefile            新增 android 目标
```

## 构建

- 新增 `Makefile` 目标 `android`：调用 gomobile bind 生成 AAR 并执行 Gradle 构建 APK。
- 第一步先验证 `gomobile bind` 与 Go 1.27 的兼容性；失败则按同等 API 语义降级为 `-buildmode=c-shared` 生成 `.so` + JNI 封装。
- 需要 Android SDK、NDK 与 JDK 17（Gradle 8.14.3 不支持 JDK 25）与 Gradle；构建命令：
  `ANDROID_HOME=... PATH="$PATH:$(go env GOPATH)/bin" make android`。

## 测试与验收

1. Go 单测（桌面可跑）：`mobile` 包用 recording Bridge 验证输入转发、状态迁移、TOFU 与指纹变化拒绝；`make test` 全绿，桌面构建不受影响。
2. Kotlin 单测：键码映射、文本缓冲 flush、滚轮方向换算、剪贴板防回环时间窗。
3. 真机/模拟器端到端（PC 服务端 + Android 设备）：
   - 填地址/端口/名称可连接，PC 端确认指纹成功；
   - 虚拟光标随 PC 鼠标移动；点击、拖拽、滚轮、右键长按生效；
   - 输入框聚焦时 PC 键入 ASCII、退格、回车生效；
   - 双向文本剪贴板同步且不回环；
   - Wi-Fi 断开后自动重连；服务端指纹变化时拒绝并提示。
