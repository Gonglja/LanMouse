# GitHub CI 与自动升级 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 新增 GitHub Actions CI/Release 流程，并在桌面 GUI 中加入可关闭、可手动检测、可每日自动检测的自动升级功能（下载校验并替换二进制后重启）。

**Architecture:** 新增独立 `internal/updater` 包负责版本检测、资产下载、sha256 校验、解压与二进制替换；`tools/dist` 负责跨平台打包发布资产；GUI 设置页新增「更新」卡片并接入自动检测循环与原生确认对话框；`lan-mouse-gui --apply-update` 作为更新助手完成旧进程退出后的文件替换与重启。

**Tech Stack:** Go 1.27、MyGO UI、GitHub Actions、`gh` CLI、标准库 `archive/zip`/`net/http`/`crypto/sha256`。

**Spec:** `docs/superpowers/specs/2026-12-15-ci-and-auto-update-design.md`

---

### Task 1: 版本变量与打包工具 `tools/dist`

**Files:**
- Modify: `internal/version/version.go`
- Create: `tools/dist/main.go`
- Create: `tools/dist/main_test.go`
- Modify: `Makefile`

- [ ] **Step 1:** 将 `version.Version` 从 `const` 改为 `var Version = "1.0.0"`（`DisplayVersion` 保持为函数或启动时计算，避免 const 引用变量编译失败）。
- [ ] **Step 2:** 实现 `tools/dist`：
  - 参数：`-version`、`-goos`、`-goarch`、`-bin`（默认 `bin/<goos>-<goarch>`）、`-out`（默认 `dist`）。
  - 打包该目录下 4 个二进制为 `lan-mouse-<version>-<goos>-<goarch>.zip`（平铺在 zip 根）。
  - 输出并写入/追加 `checksums.txt` 行 `<sha256>  <filename>`。
  - 提取可测试函数 `Pack(version, goos, goarch, binDir, outDir string) (string, string, error)` 与 `ChecksumFile(path string) (string, error)`。
- [ ] **Step 3:** `Makefile` 新增 `dist` 目标：
  ```make
  VERSION ?= $(shell echo $(shell git describe --tags --always 2>/dev/null) | sed 's/^v//')
  LDFLAGS ?=
  ```
  并在 `build` 规则加入 `-ldflags "$(LDFLAGS)"`（为空时不传）；新增 `dist` 调用 `go run ./tools/dist -version $(VERSION) -goos $(GOOS) -goarch $(GOARCH)`。
- [ ] **Step 4:** 写 `tools/dist/main_test.go`：临时目录放 4 个假二进制，调用 `Pack`，验证 zip 文件名、条目列表与 `checksums.txt` 的 sha256。
- [ ] **Step 5:** `go test ./tools/dist/...`。

---

### Task 2: 升级核心 `internal/updater`（检测/下载/校验/解压）

**Files:**
- Create: `internal/updater/updater.go`
- Create: `internal/updater/updater_test.go`
- Modify: `internal/config/config.go`

- [ ] **Step 1:** 在 `internal/config/config.go` 增加键常量：
  ```go
  KeyCoreUpdateMode      = "core/updateMode"
  KeyCoreUpdateLastCheck = "core/updateLastCheck"
  ```
- [ ] **Step 2:** 实现 `updater.go`：
  - `DefaultOptions()`：APIBase `https://api.github.com`、Repo `Gonglja/LanMouse`、GOOS/GOARCH 取 runtime、Now 取 `time.Now`。
  - `CompareVersions(a, b string) int`：去 `v` 前缀、按 `.` 拆数字（缺位补 0），支持忽略预发布后缀。
  - `AssetName(version, goos, goarch string) string` → `lan-mouse-<version>-<goos>-<goarch>.zip`。
  - `Check(ctx, current string, opts Options) (*Release, bool, error)`：GET `<APIBase>/repos/<Repo>/releases/latest`，带 `User-Agent: lan-mouse-updater` 与 `Accept: application/vnd.github+json`；跳过 draft/prerelease；返回 Release 与是否有更新（`CompareVersions(latest, current) > 0`）。
  - `Due(lastCheck, now time.Time) bool`：`lastCheck.IsZero() || now.Sub(lastCheck) >= 24*time.Hour`。
  - `ParseChecksums(text string) map[string]string`：按行解析 `<sha256>  <filename>`。
  - `Download(ctx, release *Release, destRoot string, opts Options) (string, error)`：
    - 目标目录 `destRoot/updates/<version>/`。
    - 下载 zip 与 `checksums.txt`（从 release.Assets 查找同名字产，缺失时报错）。
    - 校验 sha256 失败返回错误并清理。
    - 解压到目标目录 `bin/`，拒绝 `..`、绝对路径、非普通文件条目。
    - 返回 `bin/` 绝对路径。
  - `CopyDirFiles(srcDir, dstDir string) error`：供替换逻辑复用（仅复制普通文件）。
- [ ] **Step 3:** 写 `updater_test.go`：版本比较、资产名、httptest 模拟 API（有更新/无更新/404）、Due、checksums 解析、下载校验成功与篡改失败、zip 路径越界拒绝。
- [ ] **Step 4:** `go test ./internal/updater/...`。

---

### Task 3: 安装替换与更新助手

**Files:**
- Create: `internal/updater/install.go`
- Create: `internal/updater/install_test.go`
- Create: `internal/updater/wait_unix.go`
- Create: `internal/updater/wait_windows.go`
- Modify: `cmd/lan-mouse-gui/main.go`
- Modify: `internal/gui/desktop.go`（如需要暴露退出前钩子）

- [ ] **Step 1:** `wait_unix.go` / `wait_windows.go` 实现 `waitForProcessExit(pid int, timeout time.Duration) error`：
  - Unix：循环 `syscall.Kill(pid, 0)`，进程不存在（ESRCH）即返回。
  - Windows：`windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))` + `windows.WaitForSingleObject`，超时则返回错误。
- [ ] **Step 2:** `install.go` 实现：
  - `InstallDir() (string, error)`：`os.Executable()` 解析符号链接后取所在目录，可用变量覆盖以便测试。
  - `BackupBinaries(installDir, version string) (string, error)`：复制安装目录内 4 个二进制（按当前平台后缀）到 `<installDir>/backup-<version>/`。
  - `ReplaceBinaries(stagingBinDir, installDir, currentVersion string) error`：先备份，再逐个复制覆盖；任一失败返回错误且保留备份。
  - `LaunchHelper(stagingBinDir string, oldPID int) error`：把 `stagingBinDir/lan-mouse-gui[.exe]` 复制到 `os.TempDir()/lan-mouse-updater-<pid>/`，以 `--apply-update <stagingBinDir> --wait-pid <pid>` 启动（分离进程）。
  - `RunApplyUpdate(stagingBinDir string, waitPID int, installDir string) error`：等待旧进程退出 → 备份 → 替换 → 用 `exec.Command` 启动新的 `lan-mouse-gui[.exe]`。
- [ ] **Step 3:** `cmd/lan-mouse-gui/main.go` 解析 `--apply-update`、`--wait-pid`，命中时调用 `updater.RunApplyUpdate` 后返回，不启动 GUI。
- [ ] **Step 4:** `install_test.go`：临时目录放旧二进制，调用 `ReplaceBinaries`，验证新文件内容与 `backup-<version>/` 中的旧内容；验证缺少目标文件时的行为。
- [ ] **Step 5:** `go test ./internal/updater/...`。

---

### Task 4: GUI 更新设置与自动检测

**Files:**
- Modify: `internal/gui/app.go`
- Modify: `internal/gui/view.go`
- Modify: `internal/gui/i18n.go`
- Create: `internal/gui/update_test.go`
- Modify: `internal/gui/desktop.go`

- [ ] **Step 1:** `App` 新增字段与信号：
  - `updateMode *ui.Signal[string]`（`off`/`manual`/`auto`，默认 `auto`）
  - `updateStatus *ui.Signal[string]`（状态文本）
  - 互斥保护的 `updateState`（阶段、可用 Release、stagedBinDir、lastCheck）。
  - `initSignals`/`loadSignals`/`applySettingsFromSignals` 读写 `config.KeyCoreUpdateMode`。
- [ ] **Step 2:** 设置页新增「更新」卡片（`settingsView` 末尾，两角色均显示）：
  - 当前版本文本。
  - `ui.SelectNamed(a.updateMode, []string{"auto", "manual", "off"}, updateModeName)`。
  - 状态文本 `a.updateStatus`。
  - 「立即检测」按钮（`off` 禁用）与「立即升级」按钮（无已下载版本时禁用）。
  - 保存设置时持久化模式并通知更新循环。
- [ ] **Step 3:** 更新业务流程（`app.go` 新文件或函数）：
  - `checkForUpdate(manual bool)`：后台请求 `updater.Check`，写入 `core/updateLastCheck` 并 `Save`，更新状态文本与信号；发现新版本时弹原生对话框（「稍后」「立即升级」），选择升级调用 `installUpdate(release)`。
  - `installUpdate(release)`：后台 `updater.Download` → 状态更新 → `updater.LaunchHelper` → `mygo.App.Quit()`。
  - `updateLoop()`：应用就绪后启动；每小时检查 `mode==auto && Due(lastCheck, now)` 时触发自动检测；失败仅记录日志/状态文本，不弹错误对话框。
  - 对话框通过 `a.runOnUI(...)` 在主线程调用 `mygo.Dialog.Message`。
- [ ] **Step 4:** `desktop.go` 的 `WhenReady` 中启动 `go a.updateLoop()`。
- [ ] **Step 5:** `i18n.go` 增加所有新文案的中文翻译（更新、当前版本、更新模式、关闭/仅手动/自动检测、立即检测、立即升级、已是最新版本、发现新版本等）。
- [ ] **Step 6:** `update_test.go`：默认模式为 `auto`、模式持久化与归一化、`Due` 触发逻辑（注入时钟）。
- [ ] **Step 7:** `go test ./internal/gui/...`。

---

### Task 5: GitHub Actions 工作流

**Files:**
- Create: `.github/workflows/ci.yml`
- Create: `.github/workflows/release.yml`

- [ ] **Step 1:** `ci.yml`：
  - 触发 `push` / `pull_request`。
  - `test` 作业矩阵 `ubuntu-latest`、`windows-latest`：checkout、setup-go（`go-version-file: go.mod`）、`go vet ./...`、`go test ./...`。
  - `build` 作业矩阵 6 平台：`make build GOOS=${{ matrix.goos }} GOARCH=${{ matrix.goarch }}`，上传 `bin/${{ matrix.goos }}-${{ matrix.goarch }}`。
- [ ] **Step 2:** `release.yml`：
  - 触发 `push: tags: ['v*']`，`permissions: contents: write`。
  - 矩阵 6 平台：checkout、setup-go、`make build GOOS=... GOARCH=... LDFLAGS="-X github.com/lan-mouse/lan-mouse/internal/version.Version=${GITHUB_REF_NAME#v}"`、`make dist`、上传 artifact。
  - 汇总作业下载全部 artifact，生成统一 `checksums.txt`，用 `gh release create "$TAG" --title "$TAG" --generate-notes dist/*.zip dist/checksums.txt` 发布。
- [ ] **Step 3:** 用 `actionlint`（若有）或人工检查 YAML 缩进与矩阵变量。

---

### Task 6: 文档与最终验证

**Files:**
- Modify: `README.md`

- [ ] **Step 1:** README 增加「自动更新」与「GitHub CI / 发布」章节（资产命名、checksums.txt、三种更新模式）。
- [ ] **Step 2:** 运行 `go vet ./...`、`go test ./...`、`make build GOOS=windows GOARCH=amd64`、`make build GOOS=linux GOARCH=amd64`、`make build GOOS=darwin GOARCH=arm64`。
- [ ] **Step 3:** 提交所有改动并核对 `git status`。
