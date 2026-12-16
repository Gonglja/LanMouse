# 文件传输 UI 进度条设计

日期：2026-12-16
状态：已确认

## 目标

1. 桌面 GUI 在**全局顶部状态条**显示文件剪贴板传输进度，任何页面可见。
2. 同时显示本机发送与接收进度：方向、对端、当前文件、已完成/总字节、百分比、速率。
3. 支持取消正在进行的传输；完成/失败/取消后短暂显示结果。
4. 不改动 wire 协议，TCP 与 QUIC 共用同一实现。

约束：

- 仅桌面 GUI（服务端与客户端模式）；Android/CLI 不新增 UI。
- 服务端向多个客户端广播文件时，每个连接独立显示一行进度。
- 复用 GUI 现有 350ms 状态轮询，不新增事件通道。

## 现状

- `fileclip.Snapshot.Send` 与 `fileclip.Receiver.Handle` 流式收发文件，但没有进度回调。
- `server` / `client` 仅在完成/失败时写日志，GUI 无法感知传输过程。
- `app.Status` 只包含运行状态、客户端列表、连接信息；GUI `pollLoop` 每 350ms 拉取一次快照并推送给窗口。
- mygo 提供 `ui.ProgressBar(value)` 组件。

## 方案

采用「回调 + 状态跟踪器 + 现有 GUI 轮询」：

- 不解析日志，不新增协议消息，不新增 GUI 事件通道。
- `fileclip` 负责按块上报进度；`server` / `client` 维护线程安全状态表；`app` 聚合并暴露给 GUI。

### fileclip 进度模型

新增共享状态与跟踪器：

```go
type TransferState string

const (
    TransferActive    TransferState = "active"
    TransferDone      TransferState = "done"
    TransferFailed    TransferState = "failed"
    TransferCanceled  TransferState = "canceled"
)

type Progress struct {
    ID            uint32
    Direction     string // "send" | "receive"
    Peer          string
    Current       string // 当前相对文件名
    FileIndex     int
    FileCount     int
    Done          uint64
    Total         uint64
    BytesPerSec   uint64
    Started       time.Time
    Updated       time.Time
    State         TransferState
    Error         string
}
```

- 新增 `fileclip.Tracker`（互斥锁保护，按 `(direction, id)` 索引，保持启动顺序）：
  - `Start(id, direction, peer, total, fileCount)`：创建活动记录。
  - `Update(id, direction, done, current, fileIndex)`：更新进度并计算速率。
  - `Finish(id, direction, state, errText)`：标记完成/失败/取消，并记录结束时间。
  - `Snapshot() []Progress`：返回副本，供 `Status` 读取。
  - `Prune(before time.Time)`：清理超过保留时间的结束记录。
- 速率计算：更新时基于时间差与字节差做滑动平滑；短于 100ms 的更新沿用上次速率。

### 发送与接收回调

- `Snapshot.SendWithProgress(id, write, canceled, onProgress)`；现有 `Send` 保持签名并转调无回调版本，避免破坏现有调用与测试。
  - 每写完一个 `DFTR Chunk` 后回调 `(done, total, currentPath, fileIndex)`。
  - 目录项与空文件不计入完成字节；发送结束或取消后由调用方调用 `Tracker.Finish`。
- `Receiver` 增加：
  - `OnProgress func(done, total uint64, current string, fileIndex int)` 字段（在 `NewReceiver` 后由 server/client 设置）。
  - `Abort(id uint32) (uint32, bool)`：清理匹配的活动传输（`id == 0` 匹配任意），返回实际传输 ID。
  - 给 `Receiver` 增加互斥锁，保证 `Handle`、`Files`、`Close`、`Abort` 可从不同 goroutine 安全调用；`Start` 与 `Chunk` 时回调进度。
- `Event` 增加 `Done` / `Total` / `Current` / `FileIndex` 进度字段并非必需：进度只走 `OnProgress` 回调，避免改动状态机返回语义。

### 核心层接口

- `Server` / `Client` 各持有一个 `*fileclip.Tracker`。
- 发送路径：
  - `startFileSend` 在 `Tracker.Start(..., "send", peer, ...)`，使用 `SendWithProgress` 更新进度，结束时 `Finish(done/failed/canceled)`。
  - 服务端 `peer` 为客户端名；客户端 `peer` 为服务器地址。
- 接收路径：
  - 收到 `DFTR Start` 创建接收记录（对端为客户端名/服务器地址），`OnProgress` 更新 `Tracker`，`Complete` / `Err` / `PeerCancel` / 连接断开时标记结束状态。
  - 取消接收时 `Abort` 清理临时目录，并通过该连接回发 `DFTR Cancel`。
- 取消接口：
  - `Server.CancelFileTransfer(id uint32) bool`
  - `Client.CancelFileTransfer(id uint32) bool`
  - 发送方向：复用 `cancelOutgoingFile(id)`，发送协程在块边界停止并回发 `DFTR Cancel`。
  - 接收方向：`Receiver.Abort(id)` + 发送 `DFTR Cancel`；连接关闭/断开时清理活动接收记录。
- `app.Status` 新增 `FileTransfers []fileclip.Progress`；`Core.Status()` 聚合服务端/客户端快照，并调用 `Tracker.Prune` 清理过期结束项。

### GUI 展示

- 在 `topBar` 与 `ScrollView` 之间新增全局传输横幅（`a.transfers` 信号，类型 `[]fileclip.Progress`），仅当列表非空时显示。
- 每行布局：
  - 方向与对端：`发送 → laptop` / `接收 ← 192.168.1.10`
  - 当前文件（截断单行）
  - `ui.ProgressBar(value)`：`Done/Total`，Total 为 0 时显示不确定或 100%
  - 文本：`45% · 12.3 MB / 27.0 MB · 8.5 MB/s`
  - 活动行右侧「取消」按钮，调用当前 core 的 `CancelFileTransfer(id)`。
- 多路传输纵向排列；完成/失败/取消行保留约 3 秒后由 `Tracker.Prune` 移除。
- 新增中英文 i18n：`File transfers`、`Sending to %s`、`Receiving from %s`、`Cancel`、`Transfer completed`、`Transfer canceled`、`Transfer failed` 等。

### 测试

- `fileclip`：
  - `SendWithProgress` 进度单调递增，最终 `done == total`，当前文件名正确。
  - `Receiver.OnProgress` 接收侧进度单调递增，完成时等于总字节。
  - `Abort` 清理活动传输目录并阻止后续 Chunk；并发 `Handle`/`Abort` 无数据竞争（`go test -race`）。
  - `Tracker` 并发 Start/Update/Finish/Snapshot，结束后 `Prune` 移除旧记录。
- `server` / `client`：
  - 一次发送/接收完成后状态从 active 变为 done；失败/取消后状态正确并清理。
  - `CancelFileTransfer` 能停止发送并在接收端清理；`FileTransfers` 返回副本不泄漏内部状态。
- `app` / `gui`：
  - `Core.Status()` 包含传输进度快照。
  - i18n 映射包含新增文案键，GUI 代码编译通过（MyGo 组件无法在单测中直接渲染时，用辅助纯函数格式化百分比/速率并单测）。
- 全量 `go test ./...` 与 `GOOS=windows go build ./...` 通过。
