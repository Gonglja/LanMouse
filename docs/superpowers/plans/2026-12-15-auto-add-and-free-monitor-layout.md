# 自动添加已连接客户端 + Windows 风格自由屏幕布局 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 客户端两端信任并连上后自动加入电脑列表和布局，屏幕布局改为可自由拖拽的显示器矩形，并按重叠边缘生成比例区间链接。

**Architecture:** `internal/layout` 提供纯几何的显示器矩形 → 链接计算与吸附；`internal/config` 负责新 `layout.monitors` 持久化与旧网格迁移；`internal/server` 改为并发安全动态配置并接受未预配置的合法客户端名；`app` 在客户端连接回调中自动登记电脑、自动放置显示器并热更新运行中的服务器；`internal/gui` 用绝对定位画布实现 Windows 风格拖拽布局。

**Tech Stack:** Go 1.27, MyGo `ui` (absolute positioning, `OnPointer`, signals), yaml.v3, protocol helpers.

---

### Task 1: 显示器几何模型与链接生成

**Files:**
- Create: `internal/layout/monitors.go`
- Test: `internal/layout/monitors_test.go`

- [ ] 写测试覆盖：左右贴合生成双向链接、不同分辨率/垂直偏移的区间比例、部分重叠、上下方向、不贴合无链接、吸附对齐。
- [ ] 实现 `type Monitor struct{ Name string; X, Y, W, H int }`、`MonitorsToLinks([]Monitor) []serverconfig.Link`、`SnapMonitor(m Monitor, others []Monitor, threshold int) (int, int)`、`AutoArrange([]Monitor) []Monitor`。
- [ ] `go test ./internal/layout` 通过并提交。

### Task 2: 配置持久化与旧网格迁移

**Files:**
- Create: `internal/config/monitor.go`
- Test: `internal/config/monitor_test.go`
- Modify: `internal/config/yaml.go`, `internal/config/grid.go`

- [ ] 写测试：`SaveMonitors`/`ReadMonitors` YAML 往返、`layout.cells` 旧格式迁移、`FormatInternalServerConfig` 使用新显示器生成带区间 links。
- [ ] `yaml.go` 支持 `layout.monitors` 序列的读写，保留旧 `layout.cells` 读取兼容。
- [ ] `monitor.go` 实现 `ReadMonitors`、`SaveMonitors`、`EnsureMonitors`；`FormatInternalServerConfig` 改用 `ReadMonitors` + `layout.MonitorsToLinks`。
- [ ] `go test ./internal/config ./internal/layout` 通过并提交。

### Task 3: 服务端动态配置与自动准入

**Files:**
- Modify: `internal/server/server.go`
- Test: `internal/server/dynamic_test.go`

- [ ] 写测试：未知合法客户端名可连接；同名/非法名称被拒绝；`UpdateConfig` 后 `Neighbor` 立刻生效；部分边缘区间映射。
- [ ] 服务端 `Config` 访问加读写锁，新增 `UpdateConfig`；`handleConnection` 对未知名先 `ValidName` 校验并接受，同名拒绝；DINF 后触发 `OnClientConnected`，后续 DINF 触发 `OnClientGeometry`。
- [ ] `go test ./internal/server` 通过并提交。

### Task 4: app 层自动登记与热更新

**Files:**
- Modify: `app/app.go`
- Test: `app/autoadd_test.go`

- [ ] 写测试：调用自动登记函数后，`settings.yaml` 出现电脑与显示器条目、`server.yaml` 生成贴合链接、已有名称不重复添加且不覆盖位置、无布局条目时自动放到最右侧。
- [ ] 实现 `autoAddClient(m, update, localShape, name, shape, log)`：确保本机显示器存在，更新/追加客户端显示器，写设置和 `server.yaml`，调用 `update(cfg)` 热生效。
- [ ] `app.Start` 中服务器 `Options` 接入 `OnClientConnected`/`OnClientGeometry` 回调；启动时用 `EnsureMonitors` 初始化。
- [ ] `go test ./app` 通过并提交。

### Task 5: GUI 自由布局与自动刷新

**Files:**
- Modify: `internal/gui/app.go`, `internal/gui/view.go`, `internal/gui/i18n.go`
- Test: `internal/gui/role_test.go` 保持通过（必要时补充 monitor 转换测试）

- [ ] 新增 `monitors` 信号与加载/保存/自动排列/移除/放置函数，替换布局页网格为绝对定位画布：按真实分辨率比例绘制、`OnPointer` 连续拖动、`SnapMonitor` 吸附、未放置电脑拖入画布、显示分辨率与服务器标记、重叠/拖动高亮。
- [ ] 按钮：自动排列、重新检测分辨率、应用布局（保存并热更新运行中的服务端）；保留 server.yaml 编辑器。
- [ ] 轮询检测连接客户端变化时从核心配置同步新电脑/显示器到界面；补充中英文文案。
- [ ] `go test ./...` 与 `go vet ./...` 通过并提交。
