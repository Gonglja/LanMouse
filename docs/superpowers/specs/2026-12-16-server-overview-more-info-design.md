# 服务器概览显示更多信息设计

日期：2026-12-16
状态：已确认

## 目标

服务器模式的「概览」页（`serverOverviewView`）在现有核心状态、已连接客户端、当前活动电脑、设置/配置路径之外，补充网络与主机信息：

1. 本机局域网 IPv4 地址（可能多网卡，标注网卡名）。
2. 主机名（`os.Hostname()`）。
3. 配置的电脑名称（`core/computer-name` 默认值）。
4. 监听地址（`地址:端口`）与监听模式说明（所有网卡 / 仅指定地址）。
5. 「复制地址」按钮，一键复制 `<主 IP>:<端口>`，并提供复制成功提示。

约束：

- 仅桌面 GUI 服务器概览改动；客户端概览、Android、CLI 不新增 UI。
- 不改动 wire 协议、核心状态结构或配置格式。
- 复用现有 350ms 快照轮询，不新增事件通道。

## 现状

- `internal/gui/view.go` 的 `serverOverviewView` 用 `ui.Form` 显示已连接客户端、当前活动电脑、设置文件、服务器配置。
- 监听地址仅出现在 `Server running` 下方的状态详情（`Listening on :24800`），且不含局域网 IP。
- `internal/gui/app.go` 的 `computeSnapshot()` 每 350ms 组合 `snapshot`，再通过 `applySnapshot` 写入信号。
- 复制类操作使用 `mygo.Clipboard.WriteText`，并以 `a.notice` 显示结果文案（如安全页复制指纹）。

## 方案

采用「GUI 侧网络信息辅助 + 复用现有快照与表单」：

- 新增 `internal/gui/netinfo.go`，仅依赖标准库；不污染 `app.Status`。
- `snapshot` 增加网络字段，由 `computeSnapshot()` 填充。
- 概览页在现有 `ui.Form` 中追加字段，并在卡片头部增加复制按钮。

### 网络信息收集

```go
type localAddr struct {
    IFace string
    IP    string // IPv4 点分十进制
}
```

- `localAddrs()`：遍历 `net.Interfaces()` 与 `InterfaceAddrs()`，仅保留 `To4() != nil` 的非回环、非链路本地（`169.254.0.0/16`）地址。
- 排序：私网地址（`10/8`、`172.16/12`、`192.168/16`）在前，其余在后；同等条件下按网卡序号与 IP 字符串稳定排序。
- 缓存：结果（地址列表与主机名）缓存 5 秒，由互斥锁保护；避免每 350ms 轮询都调用系统网卡接口。主机名获取失败时显示 `—`。
- 纯函数拆分便于测试：
  - `sortLocalAddrs([]localAddr) []localAddr`
  - `isPrivateIPv4(ip net.IP) bool`
  - `primaryIP([]localAddr) string`
  - `joinHostPort(ip, port string) string`
  - `listenDisplay(listenAddr string, port int, runningAddr string) (addr, mode string)`

### 概览字段与交互

`serverOverviewView` 的 `ui.Form` 在当前字段后追加：

| 字段 | 内容 |
| --- | --- |
| 本机 IP | 每行一个 `网卡 · IP`，`Selectable()`；无地址时显示「未找到局域网 IPv4 地址」 |
| 主机名 | 缓存的主机名，失败时为 `—` |
| 电脑名称 | `core/computer-name` 默认值，空时显示 `—` |
| 监听地址 | `地址:端口`（见下），附带模式说明小字 |

监听地址规则：

- 运行中且 `st.Address` 非空：使用实际监听地址（如 `[::]:24800`、`0.0.0.0:24800`、`192.168.1.20:24800`）。
- 否则由配置推导：配置的 `core/interface` 为空、`0.0.0.0` 或 `::` 时显示 `0.0.0.0:<port>`；否则显示 `<interface>:<port>`。
- 模式说明：上述「所有网卡」情形显示「所有网卡（0.0.0.0）」；指定地址时显示「仅指定地址」。

卡片头部操作区在「服务器设置」旁新增「复制地址」按钮：

- 复制内容为 `主 IP:端口`（`primaryIP` + 配置端口，IPv6 不使用，故无需额外处理）。
- 无可用 IP 时按钮禁用。
- 复制成功写入 `a.notice` 为「已复制到剪贴板。」并在卡片底部以 `smallStyle` 显示 `a.notice`，使反馈在概览页可见。

### 刷新与异常

- `computeSnapshot()` 读取缓存后的 `localAddrs()` 与主机名，写入 `snapshot` 新字段；`applySnapshot` 更新对应信号。
- 无任何可用 IP、主机名获取失败、未运行时均不报错，使用占位文案。
- 监听地址在两个模式之间切换时随快照自然更新，不保留过期状态。

### 测试

新增 `internal/gui/netinfo_test.go`：

- 回环与 `169.254.x.x` 被过滤。
- 私网地址排在公网地址之前，且顺序稳定。
- `primaryIP` 空列表返回空字符串，非空返回首项。
- `joinHostPort` 输出 `ip:port`。
- `listenDisplay` 覆盖运行中实际地址、空接口、`0.0.0.0`、`::`、指定接口与端口为空等情形。

### 文案（i18n）

`internal/gui/i18n.go` 新增：

- `Local IP addresses` → 本机 IP 地址
- `Hostname` → 主机名
- `Computer name` → 电脑名称（如缺失则复用/补充）
- `Listen address` → 监听地址
- `All interfaces (0.0.0.0)` → 所有网卡（0.0.0.0）
- `Specified address only` → 仅指定地址
- `Copy address` → 复制地址
- `Copied address to the clipboard.` → 已复制到剪贴板。
- `No LAN IPv4 address found.` → 未找到局域网 IPv4 地址
