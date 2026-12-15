# 屏幕布局：靠近自动吸附 + 禁止叠加

## 目标

- 拖动/放置显示器靠近其它显示器时，边缘贴合与对齐吸附仍然生效。
- 任意时刻不允许两个显示器在虚拟桌面中叠加；发生叠加时自动把被拖动的显示器推开到最近的不重叠贴边位置。

## 设计

### 1. 纯几何函数 `layout.ResolvePosition(m, others, threshold) (x, y)`

替换 GUI 中对 `SnapMonitor` 的直接调用，分两阶段：

**阶段 1 — 吸附（threshold 内）**
- x 候选：`m.X` 以及每个其它显示器的 `o.X`、`o.Right()`、`o.X-m.W`、`o.Right()-m.W` 中距 `m.X` ≤ threshold 的值。
- y 候选：`m.Y` 以及 `o.Y`、`o.Bottom()`、`o.Y-m.H`、`o.Bottom()-m.H` 中距 `m.Y` ≤ threshold 的值。
- 枚举 (x, y) 组合，过滤与任何其它显示器重叠的位置（边贴边不算重叠），取曼哈顿位移最小者。

**阶段 2 — 推开（阶段 1 无解时）**
- 对每个其它显示器 `o` 生成贴边候选：
  - 右侧：`(o.Right(), y)`，y 取 `m.Y`、`o.Y`、`o.Bottom()-m.H`
  - 左侧：`(o.X-m.W, y)`，y 同上
  - 下方：`(x, o.Bottom())`，x 取 `m.X`、`o.X`、`o.Right()-m.W`
  - 上方：`(x, o.Y-m.H)`，x 同上
- 过滤不重叠候选，取距目标位置最近者。
- 兜底：所有贴边候选都被挡住时，放到最右侧显示器的右边，垂直保持 `m.Y`。

重叠判定：`a.X < b.Right() && b.X < a.Right() && a.Y < b.Bottom() && b.Y < a.Bottom()`。

`SnapMonitor` 保留签名，内部委托给不产生重叠的实现，保持既有测试兼容。

### 2. GUI 接线（`internal/gui/layout.go`）

- `commitMonitorMove` 与 `dropComputerOnCanvas` 改用 `layout.ResolvePosition`。
- 阈值统一为 `max(1, ceil(layoutSnapDIP / canvasScale))` 虚拟像素。
- 拖动仍只在松手（`OnSettle`）时结算，不改框架交互模型。

### 3. 测试

- `internal/layout/monitors_test.go` 新增：吸附不重叠、重叠推到最近贴边位、推开候选与第三块屏幕冲突时改选其它候选、贴边合法、兜底最右。
- 既有 `go test ./...` 全部通过。
