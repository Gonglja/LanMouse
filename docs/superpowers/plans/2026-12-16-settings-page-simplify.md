# Settings Page Simplify Implementation Plan

**Goal:** 精简桌面 GUI 设置页：合并卡片、缩短文案，把高级配置收进默认收起的「高级设置」折叠区。

**Architecture:** 在 `internal/gui/view.go` 重写 `settingsView`，复用 MyGo 的 `ui.Collapsible`；`App` 新增 `advancedOpen` 信号；补充 i18n 词条并更新 `role_test.go`。

### Task 1: 状态与词条

- [ ] `internal/gui/app.go`：新增 `advancedOpen *ui.Signal[bool]` 字段与初始化 `ui.NewSignal(false)`。
- [ ] `internal/gui/i18n.go`：补 `General`、`Advanced settings`、`Network`、`Options`、`Commands`。

### Task 2: 重写 settingsView

- [ ] 通用卡片：语言 + 开机启动。
- [ ] 服务端：常用字段/开关 + 分隔线 + Collapsible 高级设置（网络/选项/命令）。
- [ ] 客户端：常用字段/开关 + 分隔线 + Collapsible 高级设置（网络/选项）。
- [ ] 开关说明精简：高级项传空描述，删除剪贴板 100 MB 提示。
- [ ] 更新卡片保留但精简文案。

### Task 3: 测试与验证

- [ ] 更新 `internal/gui/role_test.go`：常用项可见、高级项默认隐藏，展开后内容正确。
- [ ] 运行 `go test ./...` 与 `go build ./...`。

---

### Task 4: 顶栏与服务器概览优化

- [ ] `topBar`：移除副标题；启动按钮统一使用 `Start`。
- [ ] `serverOverviewView`：拆分为「核心状态」+「网络」两张卡片，「更多信息」折叠区收纳主机名/设置文件/服务器配置。
- [ ] i18n：新增 `Start`、`More info`。
- [ ] 更新 `role_test.go` / `i18n_test.go` 并运行全部测试与构建。
