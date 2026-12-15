# 开机自启动、恢复上次模式与客户端自动重连设计

日期：2026-12-15
状态：已确认

## 目标

1. GUI 支持开机自启动开关（Windows / Linux / macOS）。
2. 记住上次使用的角色模式（server / client），开机自启动后按该模式自动启动核心。
3. 上次为客户端时，核心启动后自动进入重连循环，断线后持续自动重连。

## 行为

- 手动启动 `lan-mouse-gui`：恢复上次角色页签，但不自动启动核心。
- 带 `--autostart` 参数启动（由系统登录项触发）：不显示窗口，静默驻留托盘，并按 `core/coreMode` 自动启动核心。
- 切换角色页签、保存设置或点击 Start 时，立即把当前模式写入 `core/coreMode`。
- 设置页提供「开机自启动」开关，保存设置时写入 `core/autoStart` 并同步系统注册项。
- 客户端核心重连间隔取 `client/dynamicConnectionInterval`（毫秒，默认 1000），指数退避上限为该间隔的 10 倍。

## 实现

- 新增 `internal/autostart` 包：
  - Windows：`HKCU\Software\Microsoft\Windows\CurrentVersion\Run` 的 `LanMouse` 值，数据为 `"<exe>" --autostart`。
  - Linux：`${XDG_CONFIG_HOME:-~/.config}/autostart/lan-mouse.desktop`，`Exec="<exe>" --autostart`。
  - macOS：`~/Library/LaunchAgents/com.lanmouse.app.plist`，`ProgramArguments` 为 `[exe, --autostart]`，`RunAtLoad=true`。
  - 暴露 `Enable/Disable/Enabled`，并允许测试替换以隔离系统副作用。
- `internal/config` 新增 `core/autoStart` 键。
- `internal/gui`：
  - 新增 `autoStart` 信号，加载和保存设置时读写该键。
  - 保存设置后同步系统自启动项。
  - `setRole` 持久化 `core/coreMode`。
  - `Run(autoStart bool)`：`--autostart` 时跳过显示窗口，就绪后调用 `startLastMode()`。
- `app.Start` 将 `client/dynamicConnectionInterval` 传入 `client.Options.ReconnectMin/ReconnectMax`。
- 补充中英文文案与测试（autostart 内容生成、GUI 模式/开关持久化）。
