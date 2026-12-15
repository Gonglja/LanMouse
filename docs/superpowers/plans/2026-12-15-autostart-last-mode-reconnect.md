# 开机自启动、恢复上次模式与客户端自动重连 实现计划

日期：2026-12-15
对应设计：docs/superpowers/specs/2026-12-15-autostart-last-mode-reconnect-design.md

1. `internal/config`：新增 `KeyCoreAutoStart` 与 `client/dynamicConnectionInterval` 默认值。
2. 新增 `internal/autostart` 包（共享构建函数 + windows / linux / darwin 实现）及单元测试。
3. `app/app.go`：向 `client.Options` 传入重连间隔；补充测试。
4. `internal/gui`：`autoStart` 信号、设置读写与系统同步、`setRole` 持久化模式、`Run(autoStart bool)` 与 `startLastMode`。
5. `cmd/lan-mouse-gui`：解析 `--autostart` 传入 `gui.Run`。
6. GUI 设置页新增开机自启动开关，补齐 i18n 文案与 GUI 测试。
7. 运行 `go test ./...`、`go vet ./...` 与构建验证。
