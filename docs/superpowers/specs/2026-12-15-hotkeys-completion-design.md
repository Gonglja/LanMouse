# 快捷键功能完善设计

日期：2026-12-15
状态：已确认

## 目标

1. 修复现有热键实现的缺陷（`toggleCursor()` 不存在、`keystroke` 动作卡键、释放动作全局单槽、控制对端时热键失效、非法规则被静默忽略、文案与实现不符）。
2. 扩展条件表达式（布尔组合与状态条件）与动作集合（切换、锁定、启停、命令、通知、剪贴板、重启）。
3. 完善 GUI：按键录制、结构化动作表单、规则编辑/启停/排序、冲突与状态提示。
4. 仅服务端监听本地热键，被控端（客户端）不改动。

## 范围

- `internal/hotkey`、`serverconfig`、`internal/server`、`internal/gui`、`app`。
- 不改动协议与 Android 客户端。

## 1. 规则语法与条件

规则保持一行文本格式，兼容现有配置：

```
condition = action1, action2 ; release1, release2
```

- 关键字大小写不敏感；键名沿用 `input.ParseKeystroke` 的命名（`Control+Alt+F9`、`F1`、`a` 等）。
- 条件为布尔 AST：
  - 叶子条件：
    - `keystroke(combo)`：组合键按下
    - `mousebutton(button)`，`mousepress(...)` 作为别名
    - `active`：本机当前持有输入
    - `screen(name)`：当前输入位于指定电脑（本机名或已连接对端名）
    - `connected(name)`：指定对端已连接
    - `modifiers(Control+Alt)`：当前修饰键集合与指定集合一致（不多不少）
    - `connect(name)`：指定对端连接事件触发（事件求值）
  - 组合：`and(a,b,...)`、`or(a,b,...)`、`not(a)`
  - 未知函数/参数错误/非法键名/非法方向均为校验错误，报错包含规则序号与出错位置。
- `internal/hotkey` 成为唯一权威解析/校验/格式化实现，`serverconfig` 与 GUI 共用，删除 GUI 的重复解析。
- 单条规则新增可选 `enabled` 字段（`yaml:"enabled,omitempty"`，默认 `true`）；`enabled: false` 的规则保存但不参与匹配，旧配置无该字段时保持原行为。
- 加载 `server.yaml` 时校验规则：**报错并跳过无效规则，其余规则正常加载，服务正常启动**；错误写入日志并在 GUI 规则页显示。

## 2. 动作语义

| 动作 | 行为 |
|---|---|
| `switchToScreen(name)`、`switchInDirection(dir)`、`switchToNextScreen()`、`switchToPreviousScreen()` | 服务端切换目标电脑；目标未连接时记录日志/通知，不报错 |
| `lockCursorToScreen(toggle\|on\|off)`、`toggleCursor()` | 锁定/解锁光标到本机；`toggleCursor()` 等价于 `lockCursorToScreen(toggle)` |
| `toggleEnabled()` | 运行时暂停/恢复全部热键，GUI 显示状态；不持久化 |
| `keystroke(combo)` | 完整按下并释放；release 已手工配置时以手工为准，避免卡键 |
| `keydown`/`keyup`、`mousebutton`/`mousedown`/`mouseup` | 发送到当前活动对端；本机持有输入时本地合成；无对端则忽略 |
| `launch(command)` | 本机异步执行（Windows `cmd /C`，其他 `sh -c`），同 enter/exit 命令方式；参数非空校验 |
| `notify(text)` | GUI 运行时发系统通知，CLI/core 写日志 |
| `clipboardClear()` | 清空本机剪贴板并抑制本次变更广播；后端无清空能力时回退为复制空文本 |
| `restartServer()` | 真正重启服务端：通过 app 层 Restart 回调重载 `server.yaml` 并重建/重监听服务端 |

动作目标：切换/锁定/通知/启动/清空剪贴板/重启为服务端本机动作；输入注入类发给当前活动对端。

## 3. 执行模型

- 服务端始终监听热键，不限制当前是否持有输入（控制对端期间热键仍生效）。
- 释放动作按触发键/鼠标按钮精确匹配，支持多条规则同时处于按下态，取代全局单一 `releaseRule`。
- 规则按列表顺序优先，首条命中生效；命中的触发事件不转发给对端。
- `toggleEnabled` 状态由服务端维护，GUI 展示。

## 4. GUI 设计

- 规则列表：可读摘要、启用开关（写回该规则的 `enabled` 字段）、编辑、删除、排序（拖动或上下移动），修改即保存到 `server.yaml`；显示冲突/无效提示与生效状态。
- 规则编辑弹窗：
  - 条件区：「录制快捷键」通过窗口内 `ui.OnKey` 捕获按键自动转为 `keystroke(...)`；支持录制鼠标按键；高级模式可直接编辑表达式并实时校验报错。
  - 动作区：下拉选择动作类型 + 参数控件；切换目标使用电脑下拉，方向使用固定下拉，`launch`/`notify` 使用输入框；支持一条规则多个动作。
  - 释放动作区：可选，同样结构化。
- 冲突与状态：重复触发条件冲突警告；引用不存在的电脑名提示；应用后显示「已生效」或「需重启服务端生效」。
- 文案与帮助按实际支持语法重写。

## 5. 测试与兼容

- `hotkey`：解析、格式化往返、校验报错、条件求值、动作生成、释放匹配单测。
- `server`：热键执行、多规则按下/松开、控制对端期间热键生效、`toggleEnabled` 测试。
- `gui`：配置转换、冲突检测、录制转换测试。
- 验证：`go vet ./...`、`go test ./...`。
- 兼容：旧行格式与合法配置继续有效；旧文案中的 `toggleCursor()`、`mousepress(...)` 得到真正支持；无效规则报错并跳过。

## 6. 落地顺序

1. 完善 `internal/hotkey`（AST、解析、校验、格式化、求值、动作模型）并补测试。
2. 接入 `serverconfig` 校验与 `server` 执行模型、新动作实现（`launch`、`notify`、`clipboardClear`、`restartServer`、`switchToPreviousScreen`、`toggleEnabled`）。
3. GUI 规则管理与录制、结构化表单、冲突检测、文案修正。
4. 整体验证与集成测试。
