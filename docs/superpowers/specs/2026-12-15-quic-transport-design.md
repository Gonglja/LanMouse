# QUIC Transport Design

日期：2026-12-15
状态：已确认

## 目标

为 lan-mouse 增加可选的 QUIC 传输层，与现有 TCP 传输并存：

- **性能**：避免 TCP 队头阻塞，降低延迟。
- **连接稳定性**：利用 QUIC 原生路径迁移与 1-RTT 握手，提升网络切换/重连体验。
- **技术储备**：先落地可用的 QUIC 传输层，NAT 穿透/打洞不在本次范围。

约束：现有实现只支持 TCP，因此 TCP 保持默认可用，QUIC 作为 lan-mouse 扩展，两端都支持时自动启用。

## 架构

### 新增包 `internal/transport`

统一的监听/拨号抽象：

```go
type Listener interface {
    Accept() (net.Conn, error)
    Addr() net.Addr
    Close() error
}

func ListenTCP(addr string, tlsCfg *tls.Config) (Listener, error)
func ListenQUIC(addr string, tlsCfg *tls.Config) (Listener, error)
func DialTCP(ctx context.Context, addr string, tlsCfg *tls.Config) (net.Conn, error)
func DialQUIC(ctx context.Context, addr string, tlsCfg *tls.Config) (net.Conn, error)
```

- `StreamConn` 将 `quic.Conn + quic.Stream` 适配为标准 `net.Conn`：
  - `Read` / `Write` / `SetReadDeadline` / `SetWriteDeadline` / `SetDeadline` 委托给 `quic.Stream`（quic-go v0.60 全支持）。
  - `Close` 同时关闭 stream 与 QUIC 连接。
  - `LocalAddr` / `RemoteAddr` 取自 `quic.Conn`。
- 服务端 QUIC：`quic.ListenAddr` 监听 UDP，对每个连接 `AcceptStream` 取第一条双向流，包装成 `net.Conn` 交给现有 `server.handleConnection`。
- 客户端 QUIC：`quic.DialAddr` + `OpenStreamSync` 取第一条双向流，包装成 `net.Conn` 交给现有 `client.serve`。
- 传输承载：单条双向 QUIC stream 直接承载现有 4 字节长度前缀 framing；`internal/server` 与 `internal/client` 协议状态机不做改动，只把 `net.Listen` / `net.Dialer` 替换为 `transport` 抽象。
- 依赖：`github.com/quic-go/quic-go v0.60.0`（要求 Go >= 1.25，本仓库 Go 1.27.3 满足）。

### 端口

- QUIC 与 TCP 共用同一端口号（默认 24800）：服务端同时监听 TCP 与 UDP。

### 配置

- `core/quic`（bool，默认 `true`）：
  - 服务端：`true` 时同端口同时监听 TCP 与 UDP(QUIC)；`false` 时仅 TCP。
  - 客户端：`true` 时启用 auto 策略（先 QUIC，失败回退 TCP）；`false` 时仅 TCP。
- `security/tlsEnabled=false` 时 QUIC 自动禁用，仅保留 TCP，并在日志中提示（QUIC 强制 TLS 1.3，无明文模式）。
- GUI 设置页新增对应开关，并补中英文文案。

### 安全

- QUIC 使用从现有 `secure` 配置克隆的 TLS 配置：`MinVersion = TLS1.3`，`NextProtos = ["lan-mouse/1"]`。
- TCP 的 TLS 配置保持 TLS 1.2+ 以兼容旧版对端。
- 复用同一套自签身份、`VerifyPeerCertificate` 指纹校验、`TrustedDatabase` 与 GUI 指纹确认弹窗，指纹数据库不区分传输方式。
- 对端证书被拒绝/指纹不受信任时**不回退 TCP**，直接失败并按重连循环重试，避免自动降级绕过安全确认。

### 客户端 auto 回退策略（`core/quic=true`）

1. 对每个主机先尝试 QUIC，握手超时 2 秒（`HandshakeIdleTimeout`）。
2. 超时或无响应（服务端未启用 QUIC）时立即回退 TCP，并将该主机标记为“QUIC 不可用”，缓存 10 分钟，避免每次重连都等待超时。
3. 日志记录本次选择的传输（`transport=tcp|quic`）。
4. `core/quic=false` 时直接 TCP，不探测 QUIC。

### 连接稳定性 / 迁移

- `quic.Config`：`KeepAlivePeriod` 与现有心跳对齐，`MaxIdleTimeout = 30s`（匹配客户端读超时），`EnableDatagrams = false`。
- 服务端由 quic-go 原生支持路径迁移：客户端 IP/端口变化后收到的包自动迁移到新路径，连接不中断。
- 客户端网络切换后由现有重连循环快速重连（QUIC 1-RTT 握手）；客户端主动 `Conn.AddPath` 迁移留作后续扩展，本次不实现。

### 错误处理

- 服务端 TCP 监听成功但 UDP 绑定失败：记录错误日志，按 TCP-only 继续运行，不因 QUIC 失败导致服务不可用。
- TCP 监听失败：与现有行为一致，启动失败。
- `Server.Stop` 同时关闭 QUIC listener 和连接。
- 流/连接关闭错误映射到现有断线处理；auto 探测失败低级别记录日志，避免刷屏。

## 测试

- `internal/transport` 单元测试：StreamConn 读写/deadline/关闭；QUIC listener accept/close（回环，使用 `secure` 生成的自签身份）。
- 集成测试：
  - server 与 client 通过 QUIC 完成完整握手并收发输入消息；
  - 仅 TCP 的服务端触发 auto 回退；
  - 证书被拒绝时不回退 TCP；
  - `core/quic=false` 时只使用 TCP。
- 现有 TCP 测试全部保持不变并通过。
