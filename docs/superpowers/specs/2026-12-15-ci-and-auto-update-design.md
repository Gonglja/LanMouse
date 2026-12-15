# GitHub CI 与自动升级设计

日期：2026-12-15
状态：已确认

## 目标

1. 新增 GitHub Actions 持续集成与发布流程。
2. 桌面 GUI 新增升级功能：支持关闭、仅手动检测、自动检测（每天一次）。
3. 检测到新版本后可下载、校验并自动替换安装目录内的二进制后重启。

## 范围

- 桌面 GUI（`lan-mouse-gui`）及其同目录的 `lan-mouse-core`、`lan-mouse-daemon`、`lan-mouse`。
- 不改动 Android 客户端与核心协议逻辑。

## 1. GitHub CI

### `.github/workflows/ci.yml`

触发：`push` 与 `pull_request`。

- `test` 作业：矩阵 `ubuntu-latest`、`windows-latest`
  - `go vet ./...`
  - `go test ./...`
- `build` 作业：矩阵 6 个平台（`windows/amd64`、`windows/arm64`、`linux/amd64`、`linux/arm64`、`darwin/amd64`、`darwin/arm64`）
  - `make build GOOS=<os> GOARCH=<arch>`
  - 上传 `bin/<os>-<arch>/` 作为构建产物

Go 版本通过 `go-version-file: go.mod` 获取。

### `.github/workflows/release.yml`

触发：推送 `v*` tag。

- 同一矩阵编译 6 个平台。
- 使用新增的 `tools/dist` Go 小工具（跨平台，无外部 zip 依赖）打包：
  - 资产命名：`lan-mouse-<version>-<goos>-<goarch>.zip`（`<version>` 为去掉 `v` 前缀的版本号）
  - 压缩包内为平铺的 4 个可执行文件（Windows 带 `.exe`）
- 生成 `checksums.txt`，每行格式：`<sha256>  <filename>`。
- 使用 `gh release create` 创建 Release 并上传全部资产（`checksums.txt` 一并上传）。
- 版本注入：编译时通过 `-ldflags "-X github.com/lan-mouse/lan-mouse/internal/version.Version=<version>"` 写入 `version.Version`（`Version` 由 `const` 改为 `var`）。

### `Makefile`

- 新增 `dist` 目标：调用 `go run ./tools/dist -version $(VERSION) -goos $(GOOS) -goarch $(GOARCH)`。
- `build` 支持 `LDFLAGS` 注入版本号（仅 release 流程使用）。

## 2. 升级核心 `internal/updater`

不依赖 GUI，纯 Go，便于单元测试。

### 配置键（`settings.yaml`）

- `core/updateMode`：`off` | `manual` | `auto`，默认 `auto`。
- `core/updateLastCheck`：上次检查时间，RFC3339 字符串。

### API

```go
type Options struct {
    APIBase string        // 默认 https://api.github.com，可注入 httptest 地址
    Repo    string        // 默认 Gonglja/LanMouse
    GOOS    string        // 默认 runtime.GOOS
    GOARCH  string        // 默认 runtime.GOARCH
    Now     func() time.Time
}

type Release struct {
    Version     string    // 不带 v，如 1.0.1
    Tag         string
    Notes       string
    PublishedAt time.Time
    Assets      []Asset
}

type Asset struct{ Name, URL string }
```

- `Check(ctx, opts) (*Release, bool, error)`：请求 `/repos/<repo>/releases/latest`，比较 semver 与 `version.Version`，返回是否有更新。`prerelease`/`draft` 跳过。
- `AssetName(version, goos, goarch)` → `lan-mouse-<version>-<goos>-<goarch>.zip`。
- `Download(ctx, release, destDir, opts) (stagedDir, error)`：
  - 下载对应平台 zip 与 `checksums.txt` 到 `<settings 目录>/updates/<version>/`。
  - 解析 `checksums.txt` 中该文件的 sha256；校验失败则删除并返回错误。
  - 解压到同目录 `bin/`，拒绝 `..`/绝对路径等越界条目。
- `Due(lastCheck time.Time, now time.Time) bool`：`now.Sub(lastCheck) >= 24h`；`lastCheck` 为零值视为到期。

### 安装与替换

- 安装目录：当前可执行文件所在目录（`bin/<goos>-<goarch>/`，或用户自行放置的目录）。
- 流程：
  1. 旧 GUI 将 `bin/lan-mouse-gui[.exe]` 复制到临时目录 `<tmp>/lan-mouse-updater-<version>/`。
  2. 以 `--apply-update <stagingBin> --wait-pid <pid>` 启动该副本作为更新助手。
  3. 旧 GUI 立即退出（`mygo.App.Quit()` / Shutdown）。
  4. 助手等待旧 PID 退出（Unix：轮询 `kill(pid,0)`；Windows：`OpenProcess(SYNCHRONIZE)` + `WaitForSingleObject`，带超时上限 60s）。
  5. 助手把安装目录当前二进制备份到 `<installDir>/backup-<当前版本>/`。
  6. 助手把 `--apply-update` 指向目录中的 4 个二进制覆盖到安装目录。
  7. 助手重新启动安装目录中的 `lan-mouse-gui`。
  8. 失败时不覆盖现有二进制（已备份），退出并保持旧版本可运行。
- `cmd/lan-mouse-gui/main.go` 解析 `--apply-update` / `--wait-pid`，优先于 GUI 正常启动执行助手逻辑。

## 3. GUI 集成

### 设置页新增「更新」卡片（服务器与客户端均显示）

- 当前版本：`version.Version`。
- 更新模式选择（`ui.SelectNamed`）：关闭（`off`）/ 仅手动（`manual`）/ 自动检测（`auto`，每天一次）。
- 上次检查时间与状态文本：
  - 状态机：`idle` / `checking` / `up-to-date` / `available` / `downloading` / `error`。
- 操作按钮：
  - 「立即检测」：`off` 模式下禁用；其余模式可用。
  - 「立即升级」：仅存在已下载完成的新版本时可用。
- 检测到新版本：
  - 手动检测与应用启动/定时自动检测均弹出原生对话框（`mygo.Dialog.Message`）：显示新版本号与 Release 说明摘要，按钮「稍后」「立即升级」。
  - 选择「立即升级」：后台下载 → 校验 → 解压 → 启动助手 → 退出应用。
- 更新模式保存：随「保存设置」写入 `core/updateMode`；切换模式立即持久化并重启/停止自动检查循环。
- 自动检测：
  - 应用就绪后启动后台 goroutine：`mode == auto` 时，若 `Due(lastCheck, now)` 则检查；之后每小时轮询一次是否已满 24 小时。
  - 每次检查（无论是否有更新或失败）写入 `core/updateLastCheck`。
  - 自动检测发现新版本时弹窗提示，不静默安装。
- 更新状态并存于 `App` 字段（带互斥锁），通过 UI 信号刷新页面文本。
- i18n：新增文案同时补充 `zh-Hans` 与英文源字符串。

## 4. 测试

- `internal/updater`：
  - semver 比较（含 v 前缀、不同位数）。
  - 资产名生成与平台选择。
  - httptest 模拟 GitHub API：解析 latest release、无更新、错误状态码。
  - `checksums.txt` 解析与 sha256 校验成功/失败。
  - zip 解压与路径越界拒绝。
  - `Due` 每日间隔判断（注入时间）。
  - 临时目录内的备份与替换逻辑（不依赖真实进程）。
- `internal/gui`：`core/updateMode` 读写与默认值；设置页模式归一化。
- `tools/dist`：打包产物命名与 zip 内容测试。
- 最终：`go vet ./...`、`go test ./...`、六平台 `make build` 验证。
