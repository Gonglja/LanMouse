# 剪贴板大文件与文件粘贴设计

日期：2026-12-15
状态：已被 2026-12-16-file-transfer-drag-drop-design.md 取代（文件传输与剪贴板分离）

## 目标

1. 内存剪贴板（文本 / HTML / 位图）上限提升到 100 MB，并在协议层、服务端、客户端真正执行限额。
2. 新增剪贴板文件粘贴：在一端复制文件/目录，在另一端直接 Ctrl+V 粘贴为真实文件。
3. 文件走磁盘流式传输，内存占用与文件大小无关；文件上限默认 100 MB，可配置范围 1 MB–16 GB（16384 MB）。
4. 文件粘贴仅在本端与同样支持该扩展的 lan-mouse 对端之间启用；旧版对端继续使用原有文本/HTML/位图剪贴板，不受影响。

约束：

- 不引入新端口，复用现有 TCP/QUIC 连接与 TLS 指纹认证。
- 保持现有文本剪贴板 wire 格式兼容；文件扩展使用 `DSOP` 能力协商，仅协商成功后收发 `DFTR`。
- 文件上限不支持 >16 GB（`server/clipboardFileLimit` 校验上限 16384 MB）。

## 现状问题

- `server/clipboardSize` 与 GUI 默认值为 3 MB，且仅在 `DSOP` 的 `CLSZ` 中通告，服务端/客户端都未执行该限额。
- `ClipboardAssembler` 硬上限为 `MaxMessageLength*64 = 256 MB`，与配置值不一致。
- Windows 后端读取 `CF_UNICODETEXT` 时硬编码 `1<<20` 个 UTF-16 字符（约 2 MB）截断。
- 剪贴板传输存在多次整块拷贝（`Set`/`Marshal`/`Unmarshal`/chunk 转 string）。
- 客户端收到超限/解析失败的剪贴板会直接断连；服务端解析错误后未完整重置组装器。
- 当前无文件剪贴板能力：Windows/Linux/macOS 后端只支持 `FormatText`，协议层没有文件传输状态机。

## 协议扩展

### 常量与限额

- `protocol.MaxClipboardSize = 100 << 20`（100 MB，内存剪贴板硬上限）。
- `protocol.MaxFileClipboardSize = 16 << 30`（16 GB，文件剪贴板硬上限）。
- `protocol.FileChunkSize = 512 << 10`（512 KiB，单包远小于 4 MiB 帧上限）。
- `protocol.ClipboardChunkSize` 保持 512 KiB。

### 选项协商（DSOP）

- 服务端在 `sendOptions` 中继续发送 `OptionClipboardSharing`、`OptionClipboardSharingSize`（KB），并新增：
  - `OptionClipboardFileTransfer = OptionCode("FCLP")`：1 表示支持文件剪贴板，0/缺省表示不支持。
  - `OptionClipboardFileLimit = OptionCode("FLMT")`：服务端接受的单次文件剪贴板总大小上限，单位 KB（默认 `100*1024`，最大 `16*1024*1024`，均在 int32 范围内）。
- 客户端在 `applyOptions` 中记录 `fileTransferEnabled` 与服务端文件上限；`CLSZ <= 0` 仍禁用文本剪贴板。
- 客户端收到服务端 `FCLP=1` 后发送 `CFTR`（`MsgCFileTransfer`，1 字节能力值 `1`）向服务端声明自己支持文件剪贴板；服务端仅在收到 `CFTR=1` 的连接上发送 `DFTR`。旧客户端不发 `CFTR`，服务端只同步文本剪贴板。
- 只要任一端未声明支持，不发送也不解析 `DFTR`。

### DFTR 消息格式

`MsgDFileTransfer = "DFTR"` 已存在于协议常量表。启用扩展后使用如下 payload（大端）：

公共头：`"DFTR"` + `u8 kind` + `u32 transferID`。

- `kind=1` Start：`u64 totalBytes` + `u16 fileCount` + 重复 `fileCount` 次 `[string relativePath, u64 fileSize]`。
  - `relativePath` 为 `/` 分隔的相对路径；接收端先校验 `totalBytes` 与各项大小之和不超过本地上限，再解析/创建文件。
- `kind=2` Chunk：`u16 fileIndex` + `u64 offset` + `u32 length` + `length` 字节数据；`length <= FileChunkSize`。
  - 按文件序号顺序发送；偏移必须等于当前文件已接收字节数。
- `kind=3` End：`u64 totalBytes`；接收端校验每个文件实际大小与清单一致、总字节一致后完成安装。
- `kind=4` Cancel：无附加字段；任意一端在剪贴板变更、超限、路径非法、读写失败、断线时发送并清理。

`DFTR` 的 `string` 使用协议现有 `u32 长度 + UTF-8 字节`，路径长度受 `MaxStringLength` 限制；单个 `Chunk` 消息不超过 `4 + 1 + 4 + 2 + 8 + 4 + 512 KiB`。

兼容处理：仅在 `FCLP` 协商成功后接受 `DFTR`；未协商时收到 `DFTR` 忽略（避免与其它同码消息冲突）。

## 内存剪贴板 100 MB

- `ClipboardAssembler` 增加 `Limit uint64`（0 表示 `MaxClipboardSize`）：
  - Start 阶段若声明大小超过 `Limit`，立即进入 `Oversize` 状态且不缓存后续数据；收到 End 时返回 `ErrLimitExceeded` 并 `Reset`。
  - 解析/超限等任何错误由调用方 `Reset`；`Reset` 清空 `bytes.Buffer` 并释放已分配内存。
- 服务端：
  - `MaxClipboardKB` 默认 `100*1024`；`Client.clipboardAssembler.Limit = MaxClipboardKB*1024`。
  - 本地剪贴板读取超过上限时跳过同步并记录 warn；收到超限 DCLP 丢弃本次并 reset，不断开连接。
  - 广播前检查 marshal 后大小不超过上限。
- 客户端：
  - 从 `DSOP` 的 `CLSZ` 换算字节上限（0/缺省使用默认 100 MB；<=0 禁用）；发送前检查 `len(data)`，接收组装器同步设置 `Limit`。
  - 超限时丢弃并记录日志，不断开连接。
- 降低拷贝峰值：
  - `Clipboard.Marshal` 预分配容量；`ClipboardAssembler` 分块解析直接按字节写入 `bytes.Buffer`（不经过 `string` 中转）；`UnmarshalClipboard` 按切片处理并预分配。
- Windows 后端：
  - `Clipboard(FormatText)` 通过 `GlobalSize(h)/2` 计算 UTF-16 长度并处理结尾 NUL，移除 `1<<20` 字符硬上限。
  - `SetClipboard` 支持 100 MB 文本分配与写入。

## 文件剪贴板

### 平台抽象

在 `internal/input` 新增可选接口，不修改现有 `Backend` 接口（`Noop` 默认不实现，自动跳过文件剪贴板）：

```go
const FormatFiles uint32 = 3 // 仅作为 ClipboardChanged 事件 ID，不进入协议格式表

type FileClipboard interface {
    ClipboardFiles() ([]string, error) // 返回剪贴板中的绝对路径列表；无文件时为 nil
    SetClipboardFiles(paths []string) error
}
```

- Windows：`CF_HDROP` 读写 Unicode 文件路径（`DragQueryFileW` / `DROPFILES` 结构 + `GlobalAlloc`）。
- Linux：`text/uri-list`（X11 `xclip -selection clipboard -t text/uri-list`，Wayland `wl-paste --type text/uri-list` / `wl-copy --type text/uri-list`）。
- macOS：`osascript` 读写文件剪贴板（`POSIX file` 列表）。
- 各平台剪贴板监听在文件列表变化时向 `ClipboardChanged` 发送 `input.FormatFiles`；文本变化继续发送 `FormatText=0`。
- 剪贴板同时存在文件与文本时以文件为准，本次变化只处理文件，不同步文本，避免粘贴出异常文本。

### 发送端

- 服务端 `clipboardLoop` 与客户端 `watchClipboard` 收到 `FormatFiles`（或剪贴板变化后检测到文件列表）时：
  1. 对文件列表做快照：目录递归展开（不跟随符号链接，跳过非普通文件），生成 `relativePath` 与 `fileSize` 清单；同名冲突自动追加序号。
  2. 与上次已发送/已安装的文件快照（路径+大小+修改时间摘要）比较，相同则忽略，防止回声循环。
  3. 总大小 = 0 或超过有效上限（本地上限与对端通告上限的较小值）时，记录 warn 并跳过；不发送。
  4. 通过连接发送 `DFTR Start`，随后逐文件按 512 KiB 读取发送 `DFTR Chunk`（发送前校验文件大小未变），最后 `DFTR End`。
- 传输期间剪贴板再次变化、连接关闭或文件读取失败：发送 `DFTR Cancel`（尽力而为）并结束本次发送。
- 发送不复制整文件到内存，使用固定 512 KiB 缓冲；边读磁盘边发送。
- 多客户端广播：服务端对每个支持扩展的客户端连接独立发起一次发送；各连接相互独立，单连接失败不影响其他客户端。
- 写锁策略：`DFTR` 每发送一个包获取一次连接写锁（而不是整次传输持锁），使保活与键鼠消息可穿插发送，避免数 GB 传输导致心跳超时；同一连接同一时刻只允许一个出站文件传输（新传输开始前取消旧的）。

### 接收端

- 接收状态机挂在每条连接上（服务端 `Client`、客户端 `Client` 各一个入站状态），同一时刻仅一个入站传输；收到新 `Start` 时清理未完成的上一个传输。
- 临时目录：`<settings 所在目录>/clipboard-files/<transferID>/`（由 `app` 传入 `Options.ClipboardFilesDir`，测试可注入）。首次使用前清理残留的未完成目录和除最近一次外的旧完成目录。
- `Start` 校验：
  - `totalBytes` 与各文件大小之和一致且不超过本地上限；
  - 相对路径安全：拒绝绝对路径、盘符、`..` 段、非法字符；统一 `/` 分隔并在本地转换为平台分隔符；
  - 校验失败：发送 `DFTR Cancel`，记录 warn，保持连接。
- `Chunk`：写入对应临时文件（`offset` 必须连续且不越界），磁盘写失败则发送 `DFTR Cancel` 并清理。
- `End`：校验所有文件大小后完成：
  - 记录安装快照（防止本端文件剪贴板变化被再次发回）；
  - 调用 `SetClipboardFiles` 把临时路径列表写入系统剪贴板，用户可直接 Ctrl+V 粘贴；
  - 保留该目录供粘贴；记录日志（文件数、总字节数、耗时）。
- 任意失败/取消/连接断开：删除本次未完成的临时目录；不影响已完成的剪贴板内容。
- `DFTR Cancel` 双向有效：接收端中止并清理，发送端停止发送。

### 状态与超时

- 接收端每次读取协议包刷新读超时（沿用现有 per-packet 逻辑），慢速大文件传输不会误判超时。
- 文件传输块与普通消息共用连接，顺序由每包写锁保证；`DCLP` 仍保持整次传输原子写锁以兼容其它对端。
- 发送/接收进度状态仅保留 transferID、文件清单、当前偏移、总字节数与已用时间；不缓存文件内容。

## 配置与 UI

- `server/clipboardSize`（文本/HTML/位图，MB）：默认由 `3` 改为 `100`，GUI 默认值与占位符 100，校验范围 1–100。
- 新增 `server/clipboardFileLimit`（文件剪贴板单次总大小，MB）：默认 `100`，校验范围 1–16384（16 GB）。
- `server.Options` 新增 `MaxClipboardFileKB int`（默认 `100*1024`），`app.Start` 从配置换算传入。
- `client.Options` 新增 `ClipboardFilesDir string`、`ClipboardFileLimitKB int`（默认 `100*1024`），用于接收校验与出站限制。
- GUI 服务器设置页新增「文件剪贴板上限 (MB)」输入框（占位符 100），补充中英文文案；保存时写入 `server/clipboardFileLimit`。
- 日志：记录文件传输开始/完成/取消/超限/失败原因（文件数、总字节、对端、耗时），不含文件内容。

## 测试

- 协议：
  - `DFTR` Start/Chunk/End/Cancel 编解码往返；u64 大文件尺寸（如 5 GB 声明）解析正确。
  - 超过 `Limit` 的剪贴板声明被 `ClipboardAssembler` 拒绝且不缓存；重置后可继续使用。
  - 16 GB 上限边界与超过 16 GB 的配置校验。
- 服务端/客户端：
  - `CLSZ`/`FLMT` 解析；默认 100 MB；超限本地剪贴板跳过同步、超限入站丢弃且不断连。
  - 默认配置与 GUI 字段默认值/校验范围更新（现有依赖默认 3 的测试同步更新）。
- 文件传输：
  - 单文件、多文件、目录树（含重名、空目录）写入磁盘往返一致。
  - 路径穿越/绝对路径拒绝、超限拒绝、磁盘错误与取消后临时目录清理。
  - 大尺寸逻辑测试：用模拟流验证 >4 GB 的偏移/长度使用 u64 且不发生 32 位截断（不实际写数 GB）。
  - 回环集成：server/client 通过 TCP 与 QUIC 各完成一次文件剪贴板传输，接收端系统剪贴板被写入临时路径（测试后端断言）；旧对端未协商 `FCLP` 时不发送 `DFTR`，文本剪贴板回归通过。
- 平台后端：
  - Windows `CF_HDROP` 读写封装单测（可注入内存缓冲验证路径列表编解码）；Windows 文本读取不再有 2 MB 截断。
  - Linux/macOS 命令参数与输出解析单测。
