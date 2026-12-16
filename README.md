# Lan Mouse

一个独立的 Go 实现，实现了鼠标/键盘共享通信协议（v1.0–1.8），并提供基于
[MyGO](https://github.com/egoist/mygo)（`github.com/egoist/mygo`）的原生桌面管理界面。

Lan Mouse 依据公开的协议报文格式和互操作测试实现该协议，因此可以与其他
使用相同协议的对端互通。本项目是独立项目，与任何其他项目均无关联，也未获得
任何其他项目的认可或背书。

## 已实现功能

- 通信协议 **1.0 到 1.8**：分包帧格式、hello 协商、输入消息、各版本专用的
  按键/滚轮格式、剪贴板分块、保活、查询/信息协商以及错误回复。
- 大容量剪贴板支持：仅同步文本/HTML/位图等内存剪贴板数据，默认上限
  **100 MB**（强制生效）。
- 拖曳式文件传输：在桌面端「文件传输」页把文件/文件夹拖到目标电脑即可直连发送，
  接收方收件箱中的文件可拖出保存；基于磁盘流式传输、内存占用恒定，单个文件大小
  上限可配置（默认 16 GB，最大 16 GB），与剪贴板上限相互独立。
  文件传输与系统剪贴板完全独立。
- 桌面设备悬浮窗：可开关的悬浮窗在桌面右下角直接列出已连接设备，把文件拖到
  对应设备上即可发送。
- 可配置的接收策略：自动进入收件箱、手动确认接收（可拒绝）或强制接收并保存到
  指定目录。
- 可选的 QUIC（UDP）传输，与 TCP 共用同一端口，由 `core/quic` 控制
  （默认 `true`），支持 TLS 1.3 对端指纹校验，客户端自动 QUIC→TCP 回退。
- 主控/服务端模式：TCP 监听、按配置名称或别名准入客户端、屏幕边缘路由、
  键鼠/滚轮转发、剪贴板所有权与广播、多客户端跟踪、协议选项负载。
- 从属/客户端模式：自动连接与重试、多主机故障切换、TLS 对端认证、输入合成、
  相对/绝对鼠标移动、滚轮缩放/反转、剪贴板收发、服务端布局同步。
- YAML 设置（`settings.yaml`）：便携模式解析、状态文件（`state.yaml`）、
  电脑命名、TLS 自签名身份生成、SHA-256 指纹与指纹数据库。
- YAML 服务端配置（`server.yaml`）：区间式链接、别名、快捷键、合法性校验、
  重叠拒绝以及格式化输出。
- 按角色分离的桌面界面：入口页询问本机作为服务端还是客户端，每种角色只显示
  自己相关的页面和设置。
- 面向 core 与 daemon 的换行分隔本地 IPC，包括命令处理、日志级别/配置更新
  以及进程监督控制。
- 命令行工具：`lan-mouse-core`、`lan-mouse-daemon`、`lan-mouse-gui`、`lan-mouse`。
- 原生 MyGO 桌面管理界面：托盘集成、全局快捷键、启停控制、电脑/布局管理、
  设置、日志以及对端信任提示。

## 布局辅助

屏幕路由辅助函数（`Neighbor`、`MapEdgePosition`、`MapPosition`、
`ScaleScroll`、`SetScrollScale`、`ClassifyMessage`）位于
`internal/layout/layout.go`，均为纯 Go 代码。

## 构建

构建统一使用 Makefile（Git Bash / WSL / Linux / macOS）：

```bash
make                      # 编译当前平台
make build GOOS=linux GOARCH=arm64   # 交叉编译指定平台
make build-all            # 编译全部平台矩阵并打包 Android APK 到 dist/
make test
make vet
make clean
make dist GOOS=windows GOARCH=amd64 VERSION=1.0.0   # 打包 zip 并写入 dist/checksums.txt
make android-dist VERSION=1.0.0 VERSIONCODE=1       # 构建并打包 Android APK 到 dist/
```

支持平台矩阵：`windows/amd64`、`windows/arm64`、`linux/amd64`、`linux/arm64`、
`darwin/amd64`、`darwin/arm64`。

`make build-all` 会构建上述 6 个桌面平台，并额外执行 `android-dist`，输出
`dist/lan-mouse-<version>-android.apk` 及 `dist/checksums.txt`。Android 部分需要
本机具备 `gomobile`、Android SDK（`ANDROID_HOME`）与 JDK 17（`ANDROID_JAVA_HOME`）；
若只需桌面二进制，可只运行 `make build GOOS=... GOARCH=...`。

产物按平台分目录输出，Windows 自动带 `.exe` 后缀：

```
bin/<goos>-<goarch>/lan-mouse-core[.exe]
bin/<goos>-<goarch>/lan-mouse-daemon[.exe]
bin/<goos>-<goarch>/lan-mouse-gui[.exe]
bin/<goos>-<goarch>/lan-mouse[.exe]
```

Windows 下请在 Git Bash 或 WSL 中执行 `make`，不再提供其他构建脚本。

## 运行

服务端：

```powershell
./bin/lan-mouse-core.exe server --settings C:\path\to\settings.yaml
```

客户端：

```powershell
./bin/lan-mouse-core.exe client --settings C:\path\to\settings.yaml
```

管理界面（原生桌面窗口）：

```powershell
./bin/lan-mouse-gui.exe
```

`lan-mouse-core` 读取 YAML 设置文件。Windows 下的路径为
`%APPDATA%\LanMouse\settings.yaml`，生成的服务器配置 `server.yaml`
与当前生效的设置文件放在同一目录，除非启用了外部配置。
协议默认端口为 **24800**。

### Windows 锁屏密码 / UAC 输入

Windows 在按下回车进入锁屏密码界面（或弹出 UAC 提示）时会切换到
`Winlogon` 安全桌面，普通权限进程只能把键鼠事件发送到自己的桌面。
以管理员身份运行一次以下命令安装并启动输入辅助服务
（服务名为 `LanMouseInput`，以 LocalSystem 运行在活动控制台会话）：

```powershell
.\bin\windows-amd64\lan-mouse-core.exe service install
```

也可以在桌面 GUI 的**设置**页“Windows 锁屏输入”卡片中查看服务状态，
点击“安装并启动服务”“启动服务”或“卸载服务”，操作会弹出 UAC 请求管理员授权。
GUI 与 core 一样内置服务宿主和输入辅助模式，GUI 安装服务不依赖
`lan-mouse-core.exe`。

安装后客户端模式即可在锁屏密码界面移动鼠标、点击密码框并输入密码。
未安装服务时，锁屏时钟界面仍可移动鼠标，但进入密码界面后会失去控制。

其他管理命令：

```powershell
lan-mouse-core.exe service status
lan-mouse-core.exe service stop
lan-mouse-core.exe service start
lan-mouse-core.exe service uninstall
```

如果移动了安装服务的可执行文件位置（CLI 安装时为 `lan-mouse-core.exe`，
GUI 安装时为 `lan-mouse-gui.exe`），请重新执行一次安装操作以更新服务路径。

## 快捷键

服务端可在 `server.yaml` 的 `hotkeys` 中配置输入过滤/热键规则，规则语法为
`条件=动作[,动作];释放动作[,释放动作]`，例如：

```yaml
hotkeys:
  - condition: keystroke(Control+Alt+F9)
    actions: [toggleCursor()]
  - condition: and(active, screen(laptop))
    actions: [switchToScreen(host)]
  - condition: mousebutton(middle)
    actions: [switchToNextScreen()]
    release: [notify(released)]
  - condition: connect(phone)
    actions: [notify(phone connected)]
```

支持的条件：`keystroke(组合键)`、`mousebutton(按键)`（别名 `mousepress`）、
`active`、`screen(电脑名)`、`connected(电脑名)`、`connect(电脑名)`、
`modifiers(Control+Alt)`，以及布尔组合 `and(...)`、`or(...)`、`not(...)`。
`modifiers` 为精确匹配；`keystroke` 要求包含所写修饰键。

支持的动作：`switchToScreen(name)`、`switchInDirection(left|right|up|down)`、
`switchToNextScreen()`、`switchToPreviousScreen()`、
`lockCursorToScreen(toggle|on|off)`、`toggleCursor()`、`toggleEnabled()`、
`keystroke(combo)`、`keydown/keyup`、`mousebutton/mousedown/mouseup`、
`launch(command)`、`notify(text)`、`clipboardClear()`、`restartServer()`。

- 热键由服务端监听，即使当前正在控制对端也生效；命中的触发事件不会转发给对端。
- 释放动作按触发键/鼠标按钮精确匹配，多条规则可同时处于按下状态。
- `toggleEnabled()` 可临时暂停/恢复全部热键（它自身仍可再次触发）。
- 规则按列表顺序优先，首条命中生效；单条规则可设 `enabled: false` 停用。
- 未知函数、非法键名/方向/参数会在加载时报错并跳过该条规则，其余规则正常生效。
- GUI 快捷键页支持按键录制、结构化动作选择、规则编辑/启停/排序以及冲突与
  无效提示；保存后若服务端正运行会热重载 `server.yaml`。

## Android 客户端

`android/` 是 Android 副屏客户端（secondary，minSdk 26）。它通过
`gomobile bind` 复用 Go 客户端协议核心，由无障碍服务注入触摸/文本。

构建（需要 Android SDK、NDK、JDK 17）：

```bash
export ANDROID_HOME="$LOCALAPPDATA/Android/Sdk"
export PATH="$PATH:$(go env GOPATH)/bin"
make android
```

APK 输出：`android/app/build/outputs/apk/debug/app-debug.apk`。

发布版 APK（注入版本号，可选 release 签名）：

```bash
make android-dist VERSION=0.1 VERSIONCODE=1
# 输出 dist/lan-mouse-0.1-android.apk 并写入 dist/checksums.txt
```

如设置环境变量 `ANDROID_KEYSTORE_PATH`、`ANDROID_KEYSTORE_PASSWORD`、
`ANDROID_KEY_ALIAS`、`ANDROID_KEY_PASSWORD`，release APK 使用该密钥签名；
未设置时回退到 debug 签名，保证产物可直接安装。

使用步骤：安装 APK → 开启无障碍服务 → 填写 PC 地址/端口/设备名 → 连接
→ 在 PC 端确认 Android 指纹。已知限制：PC 中文输入法产出的非 ASCII 文本
无法通过按键注入，请在 Android 上使用剪贴板同步后粘贴。

## 自动更新

桌面 GUI 在设置页提供「更新」卡片，支持三种模式（`settings.yaml` 的
`core/updateMode`）：

- `auto`（默认）：启动时及运行中每天自动检测一次，发现新版本弹窗提示。
- `manual`：仅在点击「立即检测」时检查。
- `off`：关闭检测功能。

选择「立即升级」后，程序从 GitHub Releases 下载对应平台压缩包，使用
`checksums.txt` 校验 SHA-256，解压到设置目录的 `updates/<version>/bin/`，
随后以 `--apply-update` 启动更新助手：等待旧进程退出 → 备份当前二进制到
`backup-<旧版本>/` → 替换 4 个可执行文件 → 重启 GUI。
上次检查时间记录在 `core/updateLastCheck`。

## GitHub CI / 发布

- `.github/workflows/ci.yml`：push / PR 时在 Linux 与 Windows 上运行
  `go vet ./...`、`go test ./...`，并交叉编译 6 个平台。
- `.github/workflows/release.yml`：推送 `v*` 标签时编译并打包发布资产：
  `lan-mouse-<version>-<goos>-<goarch>.zip`（含 4 个平铺的可执行文件）、
  Android APK `lan-mouse-<version>-android.apk` 与 `checksums.txt`，
  通过 `gh release create` 发布到 GitHub Releases。
- CI 与 Release 均包含 Android 构建作业（JDK 17 + Android SDK/NDK +
  `gomobile bind`）。

## 平台支持

协议、服务端/客户端核心、配置、IPC、TLS 与界面均为跨平台实现。

- **Windows：** 原生 Win32 键鼠注入、底层输入钩子、随活动输入桌面切换的
  注入线程、可选 `LanMouseInput` 服务（支持锁屏密码与 UAC 安全桌面）、
  大容量 Unicode 剪贴板、DPI 无关的绝对光标定位。
- **Linux (X11)：** 通过 xdotool 进行输入合成，通过 xclip 集成剪贴板。
- **Linux (Wayland)：** 支持 wl-paste/wl-copy 剪贴板。
- **macOS：** 原生光标移动与 pbcopy/pbpaste 剪贴板支持。
- **其他目标：** 提供空操作后端，保证网络/协议核心仍可测试。

所有后端都实现 `internal/input.Backend`，因此可以在不改动协议层的前提下
添加额外的 portal 或原生 API。

## 致谢 / Acknowledgements

- **Deskflow** — 最初的鼠标/键盘共享项目，地址
  <https://github.com/deskflow/deskflow>；Lan Mouse 为了实现互操作而实现了
  其通信协议（v1.0–1.8）。感谢所有的 Deskflow 与 Synergy 贡献者对协议的
  记录与维护。
- **[MyGO](https://github.com/egoist/mygo)** — 桌面管理界面所使用的原生 Go
  UI 工具包。

## 说明

本项目依据公开文档的通信协议和互操作测试独立实现，不包含任何其他项目的
源代码。

第三方依赖的许可文本见 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)。
