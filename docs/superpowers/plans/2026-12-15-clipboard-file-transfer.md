# 剪贴板大文件与文件粘贴实现计划

日期：2026-12-15

**Goal:** 内存剪贴板上限提升到 100 MB，并新增基于现有连接的数 GB 级剪贴板文件流式粘贴。

**Architecture:** 协议层新增 `FCLP`/`FLMT` 能力选项与 `DFTR` 分块消息；新增 `internal/fileclip` 负责文件快照、路径安全、流式发送与落盘接收；服务端/客户端在现有连接读写循环中接入 `DFTR`，平台后端通过可选 `input.FileClipboard` 接口读写系统文件剪贴板。

**Tech Stack:** Go，现有 TCP/QUIC 传输、Win32/syscall、xclip/wl-paste、osascript。

---

### Task 1: 协议层限额与 DFTR 编解码

**Files:**
- Modify: `internal/protocol/protocol.go`
- Modify: `internal/protocol/clipboard.go`
- Test: `internal/protocol/protocol_test.go`

- [ ] 新增常量 `MaxClipboardSize = 100<<20`、`MaxFileClipboardSize = 16<<30`、`FileChunkSize = 512<<10`、选项 `OptionClipboardFileTransfer = OptionCode("FCLP")`、`OptionClipboardFileLimit = OptionCode("FLMT")`、消息 `MsgCFileTransfer = "CFTR"`。
- [ ] `ClipboardAssembler` 增加 `Limit uint64`，Start 大小超过上限进入 `Oversize` 不缓存，End 返回 `ErrLimitExceeded` 并复位；`Reset` 释放缓冲；分块解析避免 string 中转。
- [ ] 新增 `FileEntry{Path string; Size uint64}` 及 `FileStartMessage/FileChunkMessage/FileEndMessage/FileCancelMessage` 与 `ParseDFTR` 解码结构（kind 1-4）。
- [ ] 测试：默认 100MB 超限拒绝、自定义 Limit、DFTR 各消息往返、5GB u64 大小、16GB 边界；`go test ./internal/protocol`。
- [ ] Commit。

### Task 2: 平台文件剪贴板与 Windows 文本上限

**Files:**
- Modify: `internal/input/input.go`
- Modify: `internal/input/backend_windows.go`
- Modify: `internal/input/clipboard_linux.go`
- Modify: `internal/input/backend_darwin.go`
- Test: `internal/input/backend_windows_clipboard_test.go` 等

- [ ] 新增 `FormatFiles = 3` 与可选接口 `FileClipboard { ClipboardFiles() ([]string,error); SetClipboardFiles([]string) error }`。
- [ ] Windows：`Clipboard(FormatText)` 用 `GlobalSize` 计算 UTF-16 长度去掉 `1<<20` 截断；实现 `CF_HDROP` 读写（DROPFILES 编解码辅助函数可单测）；文件变化时发送 `FormatFiles` 事件。
- [ ] Linux：`text/uri-list` 读写与轮询；macOS：`osascript` POSIX file 读写与轮询。
- [ ] 测试路径列表编解码与 URI 解析；`go test ./internal/input`。
- [ ] Commit。

### Task 3: fileclip 包

**Files:**
- Create: `internal/fileclip/fileclip.go`
- Create: `internal/fileclip/fileclip_test.go`

- [ ] `Snapshot(paths []string) ([]protocol.FileEntry, error)`：目录递归、跳过符号链接与非普通文件、重名追加序号、`/` 分隔相对路径。
- [ ] `Signature(paths []string) string` 用于回声抑制。
- [ ] `Sender`：`Send(transferID, entries, limit, write func([]byte) error, canceled func() bool) error`，512KiB 分块流式读取，大小变化/取消时发送 Cancel。
- [ ] `Receiver`：构造时清理残留；`Handle(payload []byte) (complete, cancel bool, err error)` 校验总大小/清单/路径安全、写临时目录、End 校验大小；`Files()` 返回完成文件绝对路径；取消/失败清理临时目录；保留最近一次完成目录。
- [ ] 测试：单/多文件、目录树、重名、空目录、路径穿越、超限、取消清理、>4GB 逻辑偏移（模拟流）。
- [ ] Commit。

### Task 4: 配置与 GUI

**Files:**
- Modify: `internal/config/config.go` / `config_test.go`
- Modify: `internal/gui/app.go` / `view.go` / `i18n.go` / 相关测试
- Modify: `app/app.go`

- [ ] `KeyServerClipboardSize` 默认 100（范围 1–100）；新增 `KeyServerClipboardFileLimit = "server/clipboardFileLimit"` 默认 100（范围 1–16384）。
- [ ] GUI 新增 `clipboardFileLimit` 信号、加载/保存/校验、输入框「文件剪贴板上限 (MB)」与中英文文案；占位符/默认值 100。
- [ ] `app.Start` 传递 `MaxClipboardFileKB` 与 `ClipboardFilesDir`、客户端 `ClipboardFileLimitKB`。
- [ ] 更新默认值相关测试；`go test ./internal/config ./internal/gui ./app`。
- [ ] Commit。

### Task 5: 服务端集成

**Files:**
- Modify: `internal/server/server.go`
- Test: `internal/server/*_test.go`

- [ ] `Options.MaxClipboardFileKB` 默认 `100*1024`；`sendOptions` 增加 `FCLP=1`、`FLMT`；组装器 Limit 与本地文本超限跳过。
- [ ] 新增 `CFTR` 能力标记（客户端声明支持文件剪贴板）、`DFTR` 入站处理（每个连接一个 Receiver，出错发 Cancel 不断连）、完成时安装本地文件剪贴板并广播其他支持客户端。
- [ ] 本地 `FormatFiles` 变化快照并广播；每连接出站串行 + 取消旧传输，逐包写锁；超限/重复签名跳过。
- [ ] 测试：超限文本不断连、FCLP/FLMT 选项、本地文件广播、客户端文件上传与安装、取消/清理。
- [ ] Commit。

### Task 6: 客户端集成

**Files:**
- Modify: `internal/client/client.go`
- Test: `internal/client/*_test.go`

- [ ] `Options.ClipboardFilesDir`、`ClipboardFileLimitKB`；解析 `FCLP`/`FLMT`/`CLSZ`，执行文本上限并在 DSOP 后发送 `CFTR`。
- [ ] 接收 `DFTR`：入站 Receiver，完成时 `SetClipboardFiles` 并记录签名抑制回声；错误发 Cancel 不断连。
- [ ] 本地 `FormatFiles` 变化：检查上限与服务端能力，快照后流式发送，剪贴板再变化/断线时取消。
- [ ] 测试：选项解析、本地文件发送、服务端文件接收安装、超限跳过、旧服务端不发送文件。
- [ ] Commit。

### Task 7: 回环集成与收尾

**Files:**
- Modify/Create: `internal/interop/clipboard_test.go`（或新增文件传输测试）
- Modify: `README.md`、`docs/COMPATIBILITY.md`

- [ ] 扩展 mock 后端实现 `FileClipboard`，回环测试 TCP 与 QUIC 文件传输、双向文本/文件不回声、未协商对端不发送 DFTR。
- [ ] 更新文档实现状态。
- [ ] 运行 `go test ./...`、`go vet ./...`、`make build`（当前平台）并修复问题。
- [ ] Commit。
