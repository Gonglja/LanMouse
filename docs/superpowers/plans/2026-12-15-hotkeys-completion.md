# Hotkeys Completion Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 按 `docs/superpowers/specs/2026-12-15-hotkeys-completion-design.md` 修复并完善快捷键：布尔条件、全部新动作、精确释放匹配、控制对端时热键生效、严格校验（报错并跳过无效规则）、GUI 录制/结构化编辑/启停/冲突检测。

**Architecture:** `internal/hotkey` 作为唯一解析/校验/求值引擎：条件 AST（`CondKind` + 递归 `Args`）、动作模型（`ActionKind` 增加 switchPrevious/toggleCursor/toggleEnabled/launch/notify/clipboardClear）、`ParseRules` 返回 `([]Rule, []error)`（无效规则跳过）。`serverconfig.Hotkey` 增加 `Enabled *bool`（yaml `enabled,omitempty`，nil 视为启用）。`internal/server` 重写匹配：不再限制 `active.primary`，按触发键/鼠标按钮精确跟踪按下态，多规则可同时处于按下态；新动作通过 `Options.OnNotify`、`Options.OnRestart`、`runConfigured` 和可选后端清空剪贴板实现；`UpdateConfig` 重编译规则。GUI 用 MyGO 内置 `ui.ShortcutRecorder` 录制，结构化动作表单，共用 `hotkey` 校验，保存后热应用。

**Tech Stack:** Go 1.27, MyGO `github.com/egoist/mygo v1.0.0-beta.13`（`ui.ShortcutRecorder`、`ui.Select`），现有 `input`/`serverconfig`/`config`。

---

### Task 1: `internal/hotkey` 引擎重写

**Files:**
- Rewrite: `internal/hotkey/hotkey.go`
- Create: `internal/hotkey/parse.go`（条件/动作解析、校验、格式化、摘要、冲突键）
- Test: `internal/hotkey/hotkey_test.go`（替换/扩充）

**Step 1: 写失败测试**（`internal/hotkey/hotkey_test.go`）

```go
func TestParseRulesReportsInvalidAndSkips(t *testing.T) {
	rules, errs := ParseRules([]serverconfig.Hotkey{
		{Condition: "keystroke(Control+Alt+F9)", Actions: []string{"toggleCursor()"}},
		{Condition: "keystroke(Bogus+Key)", Actions: []string{"notify(x)"}},
		{Condition: "and(active, screen(laptop))", Actions: []string{"switchToScreen(laptop)"}},
		{Condition: "keystroke(F1)", Actions: []string{"bogusAction()"}},
	})
	if len(rules) != 2 || len(errs) != 2 { t.Fatalf("rules=%d errs=%v", len(rules), errs) }
	if rules[0].Press[0].Kind != ActionToggleCursor { t.Fatal("toggleCursor") }
	if rules[1].Condition.Kind != CondAnd || len(rules[1].Condition.Args) != 2 { t.Fatal("bool condition") }
}
func TestKeystrokeWithoutReleaseIsFullStroke(t *testing.T) {
	rules, errs := ParseRules([]serverconfig.Hotkey{{Condition: "keystroke(F1)", Actions: []string{"keystroke(Control+f)"}}})
	if len(errs) != 0 || rules[0].Press[0].Kind != ActionKeystroke { t.Fatalf("%v %#v", errs, rules) }
}
func TestDisabledRuleSkipped(t *testing.T) {
	off := false
	rules, _ := ParseRules([]serverconfig.Hotkey{{Condition: "keystroke(F1)", Actions: []string{"notify(hi)"}, Enabled: &off}})
	if len(rules) != 0 { t.Fatal("disabled rule compiled") }
}
func TestConditionMatch(t *testing.T) {
	r, err := Compile(serverconfig.Hotkey{Condition: "and(active, screen(laptop))", Actions: []string{"switchToScreen(laptop)"}})
	if err != nil { t.Fatal(err) }
	env := Env{Active: true, ActiveComputer: "laptop", Connected: func(string) bool { return true }}
	if !r.MatchEvent(Event{Kind: EventConnect, Computer: "x"}, env) { t.Fatal("active+screen should match non-key events too") }
	env.Active = false
	if r.MatchEvent(Event{}, env) { t.Fatal("inactive should not match") }
}
func TestActionFormattingRoundTrip(t *testing.T) {
	h := serverconfig.Hotkey{Condition: "mousepress(middle)", Actions: []string{"switchToNextScreen()", "launch(notepad.exe)"}, Release: []string{"lockCursorToScreen(off)"}}
	r, err := Compile(h)
	if err != nil { t.Fatal(err) }
	if FormatRule(r) != serverconfig.FormatHotkey(h) { t.Fatalf("format=%q", FormatRule(r)) }
}
```

**Step 2: 运行确认失败**

Run: `go test ./internal/hotkey/ -v`
Expected: FAIL（未定义类型/函数）

**Step 3: 实现**（`internal/hotkey/hotkey.go` + `parse.go`）

核心类型与 API：

```go
type CondKind int
const (
	CondKeystroke CondKind = iota; CondMouseButton; CondActive; CondScreen
	CondConnected; CondModifiers; CondConnect; CondAnd; CondOr; CondNot
)
type Condition struct { Kind CondKind; Key uint32; Mask uint16; Button uint8; Computer string; Args []Condition }
type ActionKind int
const (
	ActionKeystroke ActionKind = iota; ActionKeyDown; ActionKeyUp
	ActionMouseButton; ActionMouseDown; ActionMouseUp
	ActionSwitchToComputer; ActionSwitchInDirection; ActionSwitchToNext; ActionSwitchToPrevious
	ActionLockCursor; ActionToggleCursor; ActionToggleEnabled
	ActionLaunch; ActionNotify; ActionClipboardClear; ActionRestartServer
)
type Action struct { Kind ActionKind; Key uint32; Mask uint16; Button uint8; Computer string; Direction serverconfig.Direction; LockMode string; Text string }
type Rule struct { Condition Condition; Press []Action; Release []Action; Enabled bool }
type EventKind int
const ( EventKeyDown EventKind = iota; EventKeyUp; EventMouseDown; EventMouseUp; EventConnect )
type Event struct { Kind EventKind; Key uint32; Mask uint16; Button uint8; Computer string }
type Env struct { Active bool; ActiveComputer string; Modifiers uint16; Connected func(string) bool }

func Compile(h serverconfig.Hotkey) (Rule, error)
func ParseRules(hotkeys []serverconfig.Hotkey) ([]Rule, []error)
func (r Rule) MatchEvent(ev Event, env Env) bool
func FormatCondition(c Condition) string
func FormatAction(a Action) string
func FormatRule(r Rule) string
func RuleSummary(r Rule) string
func TriggerKey(r Rule) string
func CompileLine(line string) (serverconfig.Hotkey, Rule, error)
```

`RuleSummary` 生成可读摘要（如 `Control+Alt+F9 → 切换光标锁定`），`TriggerKey` 返回条件 AST 的规范化字符串用于冲突检测（只比较含 `keystroke`/`mousebutton`/`connect` 的条件）。`Condition.MatchEvent`：`keystroke` 仅 `EventKeyDown` 且 key 相等且 `(ev.Mask&c.Mask)==c.Mask`；`mousebutton` 仅 `EventMouseDown` 且按钮相等；`active` 看 `env.Active`；`screen(name)` 看 `env.ActiveComputer==name`；`connected(name)` 调 `env.Connected(name)`；`modifiers(mask)` 要求 `env.Modifiers==mask`；`connect(name)` 要求 `EventConnect` 且名字匹配；and/or/not 递归。`keystroke` 动作解析：release 为空时为 `ActionKeystroke`（按下+释放），release 非空时 press 解析为 `ActionKeyDown`、release 解析为 `ActionKeyUp`；鼠标同理（`ActionMouseButton` / `ActionMouseDown`/`ActionMouseUp`）。

校验规则：未知函数、缺/多余参数、非法键名（`input.ParseKeystroke` 失败）、非法鼠标按钮、非法方向、非法锁定模式（非 toggle/on/off）、空 `launch`/`notify`/`screen` 参数、未知动作均报错；错误以 `hotkey <1-based>: ...` 返回。

**Step 4: 测试通过**

Run: `go test ./internal/hotkey/`

**Step 5: 提交** `git commit -m "feat(hotkey): typed condition AST, validation and full action set"`

---

### Task 2: `serverconfig` 规则启停字段

**Files:**
- Modify: `serverconfig/serverconfig.go`
- Test: `serverconfig/serverconfig_test.go`

**Step 1: 失败测试**

```go
func TestHotkeyEnabledFieldRoundTrip(t *testing.T) {
	src := "computers: [a]\nhotkeys:\n  - condition: keystroke(F1)\n    actions: [notify(hi)]\n    enabled: false\n"
	c, err := Parse(strings.NewReader(src))
	if err != nil { t.Fatal(err) }
	if c.Hotkeys[0].Enabled == nil || c.Hotkeys[0].IsEnabled() { t.Fatal("enabled false lost") }
	again, err := Parse(strings.NewReader(c.Format()))
	if err != nil || again.Hotkeys[0].IsEnabled() { t.Fatalf("format lost enabled: %v %#v", err, again.Hotkeys) }
}

func TestHotkeyEnabledDefaultTrue(t *testing.T) {
	h := Hotkey{Condition: "keystroke(F1)", Actions: []string{"notify(hi)"}}
	if !h.IsEnabled() { t.Fatal("nil Enabled must mean enabled") }
}
```

**Step 2: 运行失败** `go test ./serverconfig/ -run TestHotkeyEnabled`

**Step 3: 实现**：`Hotkey` 增加 `Enabled *bool`；`func (h Hotkey) IsEnabled() bool { return h.Enabled == nil || *h.Enabled }`；`yamlHotkey` 增加 `Enabled *bool \`yaml:"enabled,omitempty"\``；Parse/Format 透传。

**Step 4: 测试并通过** `go test ./serverconfig/`

**Step 5: 提交** `git commit -m "feat(serverconfig): per-rule hotkey enabled flag"`

---

### Task 3: 服务端执行模型与新动作

**Files:**
- Modify: `internal/server/server.go`
- Modify: `app/app.go`
- Test: `internal/server/hotkey_test.go`（新建）

**Step 1: 失败测试**（`internal/server/hotkey_test.go`）

```go
func TestHotkeyFiresWhileControllingPeer(t *testing.T) {
	// Server with primary + active secondary client; key event matching rule
	// must run action and not forward key to peer.
}
func TestHotkeyReleaseMatchesTriggerKey(t *testing.T) {
	// Two rules pressed in order; key-up of first key runs only first rule's release actions.
}
func TestToggleEnabledKeepsItselfWorking(t *testing.T) {
	// toggleEnabled(F1) disables other rules but F1 can re-enable.
}
func TestPreviousScreenSwitch(t *testing.T) {
	// jump to first, then next -> second, then switchToPreviousScreen -> first.
}
```

（测试通过构造 `server.New(Options{Input: recordingBackend, Hotkeys: rules, OnNotify: ...})`，调用 `s.handleEvent(input.Event{...})` 或导出的测试辅助方法；`recordingBackend` 若边缘测试已有则复用同包内的 `recordingBackend`。）

**Step 2: 运行失败** `go test ./internal/server/ -run TestHotkey`

**Step 3: 实现**
- `Options` 增加 `OnNotify func(title, body string)`、`OnRestart func()`。
- `Server` 字段：`hotkeysEnabled bool`（New 中置 true）、`pressedRules map[triggerRef][]int`（`triggerRef{kind byte, code uint32}`）、`prevActive string`、`lastComputer string`（next/previous 导航状态）。
- `UpdateConfig`：更新配置后重新编译 `hotkey.ParseRules(cfg.Hotkeys)`（加 `rulesMu`/复用 `configMu` 保护规则），错误用 `log.Warn` 记录并跳过。
- `handleEvent` 重构：
  1. 先调用 `if s.matchHotkey(ev) { return }`（对 `EventKeyDown/KeyUp/EventMouseDown/EventMouseUp`）；
  2. 再判断 `active == nil` 返回；
  3. `active.primary` 分支去掉原 `matchHotkey` 调用；
  4. 其余转发逻辑不变。
- `matchHotkey(ev)`：
  - 若 `!s.hotkeysEnabled`，仅允许 press 中含 `ActionToggleEnabled` 的规则命中。
  - `KeyUp`/`MouseUp`：按 `triggerRef` 取出所有待释放规则，逐个执行 `Release`，删除记录；返回是否消费（释放事件若匹配到记录则消费）。
  - `KeyDown`/`MouseDown`：遍历规则，`Enabled` 且 `MatchEvent(ev, env)` 命中第一条：执行 `Press`；若 `len(Release)>0` 记录 `triggerRef`。返回 true。
  - `env` 构造：`Active = s.active != nil && s.active.primary`（无 active 时视为 false）；`ActiveComputer = s.ActiveName()`；`Modifiers = s.opts.Input.ActiveModifiers()`；`Connected = func(name string) bool { return s.clients[name] != nil || name == s.computerName() }`（别名先通过 `s.opts.Config.Resolve`）。
- 客户端连接成功后（handshake 完成处）触发事件规则：`s.fireConnectHotkeys(name)` 遍历规则，`Event{Kind: EventConnect, Computer: name}` 匹配则执行动作。
- `runHotkeyActions` 新增：
  - `ActionSwitchToPrevious`、`ActionToggleCursor`（= ToggleLock）、`ActionKeystroke`（`sendToActive` KeyDown 后立即 KeyUp，若活动对端为本机则用 Input 合成）、`ActionLaunch`（`go runConfigured(a.Text)`）、`ActionNotify`（`s.opts.OnNotify("Lan Mouse", a.Text)` 或记录日志）、`ActionClipboardClear`（`s.clearLocalClipboard()`）、`ActionRestartServer`（`s.opts.OnRestart()` 否则 `s.log.Info`）、`ActionToggleEnabled`（切换 `s.hotkeysEnabled` 并记录日志/通知）。
  - `switchToPreviousScreen` 维护最近访问栈（切走时记录 `lastComputer`，动作切回上一个）。
- `clearLocalClipboard`：调用 `s.opts.Input.SetClipboard(input.FormatText, []byte{})`；`lastClipboard[input.FormatText] = []byte{}`；`lastFileSig = ""`。
- `nextComputer` 等切换路径同步维护 `prevComputer`。
- `app/app.go`：`hotkey.ParseRules` 返回两值，server 分支把错误逐条 `log.Warn("invalid hotkey rule", "error", err)`；`Options` 增加 `OnNotify`、`OnRestart` 并传入 `server.Options`。`Core` 增加 `ReloadServerConfig() error`（读 `EffectiveServerConfigPath`、`serverconfig.Load`、`srv.UpdateConfig`）。

**Step 4: 测试并通过** `go test ./internal/server/ ./app/`

**Step 5: 提交** `git commit -m "feat(server): hotkey engine integration and new actions"`

---

### Task 4: GUI 快捷键页面

**Files:**
- Modify: `internal/gui/app.go`（信号、热键方法、校验/冲突/编辑/启停/排序、回调）
- Modify: `internal/gui/view.go`（`hotkeysView`）
- Modify: `internal/gui/desktop.go` 或 `app.go`（`startCoreMode` 传入 `OnNotify: a.notify`、`OnRestart` 通过 `go a.restartFromHotkey()` 停止并重启当前模式）
- Test: `internal/gui/hotkey_test.go`（新建，纯函数测试：录制组合键转换、冲突检测、摘要）

**Step 1: 失败测试**

```go
func TestComboFromShortcut(t *testing.T) {
	got := comboFromShortcut(ui.KeyShortcut{Mods: ui.Ctrl | ui.Alt, Key: ui.KeyF9})
	if got != "Control+Alt+F9" { t.Fatalf("got %q", got) }
}
func TestHotkeyConflicts(t *testing.T) {
	lines := []string{"keystroke(Control+Alt+F9)=toggleCursor()", "keystroke(Control+Alt+F9)=notify(hi)"}
	if got := hotkeyConflicts(lines); len(got) != 1 { t.Fatalf("got %v", got) }
}
```

**Step 2: 运行失败** `go test ./internal/gui/ -run 'TestComboFromShortcut|TestHotkeyConflicts'`

**Step 3: 实现**
- `App` 新增信号：`hotkeyEnabled *ui.Signal[bool]`（当前编辑规则启用）、`hotkeyRecorder *ui.Signal[ui.KeyShortcut]`、`hotkeyMouseButton *ui.Signal[string]`、`hotkeyActionKind *ui.Signal[string]`、`hotkeyActionParam *ui.Signal[string]`、`hotkeyConflict *ui.Signal[[]string]`、`hotkeyRulesState *ui.Signal[[]hotkeyRow]`（或沿用 `hotkeyLines` + 派生状态）、`hotkeyEditing *ui.Signal[int]`。
- `syncHotkeySignalFromText`：解析 `serverconfig`，对每条规则 `hotkey.Compile`，无效规则单独显示为错误行（不丢弃展示），有效规则生成 `hotkeyRow{Line, Summary, Enabled, Error}`；计算 `hotkeyConflicts`（同 `TriggerKey` 出现多次即冲突）与引用不存在电脑的提示。
- 录制：`ui.ShortcutRecorder(a.hotkeyRecorder)` 在 `OnChange`（用 `ui.Derived` 或按钮「使用此快捷键」）把 `KeyShortcut` 转为 `keystroke(...)` 写入 `hotkeyCondition`；`comboFromShortcut`：`Mods` 映射 Ctrl→Control、Alt→Alt、Shift→Shift、Super→Super，`Key` 用 `ui.KeyShortcut.Accelerator()` 拆出键名并规范化（`Comma`→`comma`、`Space`→`space`、`Enter`→`Return` 等），返回如 `"Control+Alt+F9"`。
- 结构化动作区：`ui.Select` 选择动作种类（切换电脑/方向/下一台/上一台/锁定光标/切换光标/暂停热键/发送按键/启动程序/通知/清空剪贴板/重启服务端），参数输入框按种类切换（目标电脑下拉从 `a.manager.Values.KnownComputers()` 或 server config `Computers` 获取；方向下拉 left/right/up/down）；构造动作字符串并调用 `hotkey.CompileLine`/`Compile` 校验。
- 规则列表每行：启用开关（`ui.Switch` 或按钮）写回 `Enabled`、编辑（载入编辑表单与当前录制值）、上移/下移/删除、摘要、错误/冲突提示；应用后调用 `a.syncHotkeysToConfig(rows)` 并调用 `core.ReloadServerConfig()`（若 core 运行中）显示「已生效」，否则显示「需重启服务端生效」。
- 编辑弹窗使用简单内联卡片（`ui.Show(a.hotkeyEditing)`）替代独立 modal，避免依赖未使用的弹层 API。
- 删除 GUI 中旧的 `parseHotkeyRule` 重复解析，统一用 `hotkey.CompileLine`；`i18n.go` 更新/新增文案，移除虚假语法描述。
- `app` 热键回调：`startCoreMode` 的 `app.Options` 传 `OnNotify: a.notify`、`OnRestart: func() { go a.restartCoreFromHotkey() }`；`restartCoreFromHotkey` 记录当前 mode 后 `stopCore` + `startCoreMode`。

**Step 4: 测试并通过** `go test ./internal/gui/`

**Step 5: 提交** `git commit -m "feat(gui): hotkey recorder, structured editor, enable/reorder and conflict checks"`

---

### Task 5: 文档与整体验证

**Files:**
- Modify: `README.md`（补充快捷键用法示例：条件/动作/录制）
- 可选：`internal/gui/i18n.go` 补充中文翻译

- [ ] **Step 1:** 更新 README 快捷键小节（语法、支持条件/动作表、GUI 录制说明）。
- [ ] **Step 2:** Run: `go vet ./...`，Expected: 无输出。
- [ ] **Step 3:** Run: `go test ./...`，Expected: 全部 PASS。
- [ ] **Step 4:** 若有 Go 构建目标：`go build ./cmd/...` 验证 4 个命令可编译。
- [ ] **Step 5:** 提交 `git commit -m "docs: document complete hotkey syntax and GUI editor"`。
