# Makefile 多平台编译设计

## 目标

让 `Makefile` 支持按目标平台（GOOS/GOARCH）编译，并能一键交叉编译全部受支持平台。

## 变量

- `GOOS`：默认 `go env GOOS`
- `GOARCH`：默认 `go env GOARCH`
- `CGO_ENABLED`：默认 `0`（保证纯 Go 交叉编译）
- `BINDIR`：默认 `bin`
- `OUTDIR`：`$(BINDIR)/$(GOOS)-$(GOARCH)`

Windows 目标自动追加 `.exe` 后缀；`lan-mouse-gui` 在 `GOOS=windows` 时追加
`-ldflags=-H=windowsgui`（GUI 子系统，不弹控制台）。

## 目标

- `make` / `make build`：编译当前平台，可用 `make build GOOS=linux GOARCH=arm64` 覆盖
- `make build-all`：矩阵编译
  `windows/amd64`、`windows/arm64`、`linux/amd64`、`linux/arm64`、
  `darwin/amd64`、`darwin/arm64`，并追加 `android-dist` 产出 Android APK
- `make test`、`make vet`
- `make clean`：删除 `bin/`
- `make list-platforms`：打印矩阵

## 产物布局

每个平台输出到独立目录，避免互相覆盖：

```
bin/<goos>-<goarch>/lan-mouse-core[.exe]
bin/<goos>-<goarch>/lan-mouse-daemon[.exe]
bin/<goos>-<goarch>/lan-mouse-gui[.exe]
bin/<goos>-<goarch>/lan-mouse[.exe]
```

## 实现要点

- 用 make 模式规则构建，不依赖 shell 循环，兼容 Git Bash / WSL / Linux / macOS。
- `build-all` 通过递归 `$(MAKE)` 传入 `GOOS/GOARCH`，最后调用
  `$(MAKE) android-dist` 构建并打包 Android APK（依赖 gomobile、Android SDK、JDK）。
- `build.ps1` 同步支持 `-GOOS`/`-GOARCH` 参数，输出到同一目录布局。
- 不产出压缩包（YAGNI）。

## 验证

- 宿主 `make build` 成功。
- `make build GOOS=linux GOARCH=arm64` 等交叉编译成功。
- `make build-all` 生成 6 个平台目录，每个目录 4 个二进制（Windows 带 `.exe`），
  并产出 `dist/lan-mouse-<version>-android.apk`。
- `make test`、`make vet` 通过。
