# Android 客户端 UI 优化

- [x] 探索项目上下文（现有 Android UI 代码、资源与主题）
- [x] 提供可视化伴侣（Visual Companion）
- [x] 澄清问题（目标、约束、成功标准）
- [x] 提出 2-3 种方案与推荐
- [x] 分段呈现设计并获得批准
- [x] 编写设计文档并提交
- [x] 规格自审
- [x] 用户审阅规格
- [x] 进入实现计划（writing-plans）
- [x] 执行实现计划：Go SetOptions + AAR、SettingsModel、资源、布局、弹层与页面改造
- [x] 最终验证（Go/Android 单测与 assembleDebug）
- [x] 部署到 15 Ultra（versionCode 19）并验证弹层打开/返回关闭
- [x] 合并分支 feat/android-settings-sheet
- [x] 执行实现计划（executing-plans）：Task 1-5 全部完成
- [x] 人工设备检查（安装 app-debug.apk 核对浅/深色与各状态）
- [x] 修复光标悬浮窗偏移（169px 状态栏 insets）并部署 15 Ultra
- [x] 合并分支 feat/android-ui-redesign

# Android 设置页（右下角滑块入口）

- [x] 探索项目上下文（mobile 会话硬编码配置、客户端可配置项）
- [x] 提供可视化伴侣（Visual Companion）
- [x] 澄清问题（需要哪些配置项、设置呈现形式）
- [x] 提出 2-3 种方案与推荐
- [x] 分段呈现设计并获得批准
- [x] 编写设计文档并提交
- [x] 规格自审
- [x] 用户审阅规格
- [x] 进入实现计划（writing-plans）
- [x] 执行实现计划：Go SetOptions + AAR、SettingsModel、资源、布局、弹层与页面改造
- [x] 最终验证（Go/Android 单测与 assembleDebug）
- [x] 部署到 15 Ultra（versionCode 19）并验证弹层打开/返回关闭
- [x] 合并分支 feat/android-settings-sheet

# Android 玻璃质感 + 桌面 GUI 风格对齐

- [x] 探索项目上下文（Android 玻璃/模糊、MyGO 主题与样式）
- [x] 提供可视化伴侣（Visual Companion）
- [x] 澄清问题（玻璃方向、桌面对齐方式、模糊实现）
- [x] 提出方案并获得批准（通透浅玻璃 + 模糊；桌面保留侧边栏对齐视觉语言）
- [x] 编写设计文档并提交
- [x] 规格自审
- [x] 用户审阅规格
- [x] 进入实现计划（writing-plans）
- [x] 执行实现计划：GlassBlur + 资源 + 背景/布局 + 弹层模糊 + 桌面主题与样式
- [x] 最终验证（Go 单测、Android 单测与 assembleDebug）
- [x] 合并分支 feat/android-glass-desktop-style

# 服务器概览显示更多信息（含 IP）

- [x] 探索项目上下文（服务器概览视图、状态快照、配置来源）
- [x] 澄清问题（需要展示哪些信息、交互方式）
- [x] 提出 2-3 种方案与推荐
- [x] 分段呈现设计并获得批准
- [x] 编写设计文档并提交
- [x] 规格自审
- [x] 用户审阅规格
- [x] 进入实现计划（writing-plans）
- [x] 执行计划 Task 1-3（netinfo 辅助、快照采集、概览 UI 与复制按钮、i18n）
- [x] 最终验证（go test ./... 与 go build ./... 通过）

# 设置页精简

- [x] 探索设置页结构（卡片、字段、文案与测试）
- [x] 澄清精简方向（折叠高级项 + 合并卡片/精简文案）
- [x] 编写设计文档与实现计划
- [x] 实现：通用/常用/高级折叠卡片与文案精简、i18n 词条
- [x] 更新角色分离测试并验证 `go test ./...`、`go build ./...` 通过

# 顶栏与服务器概览优化

- [x] 顶部栏移除副标题，启动按钮统一为「启动 / Start」
- [x] 服务器概览拆分为「核心状态」与「网络」卡片
- [x] 主机名、设置文件、服务器配置收进默认收起的「更多信息」
- [x] 更新测试并验证 `go test ./...`、`go build ./...` 通过

# 角色标签切换不断开连接

- [x] 定位根因：`setRole` 切换标签时调用 `stopFromUI` 停止核心
- [x] 修复：切换标签仅切换视图与配置角色，运行中的核心保持原模式
- [x] 热键重启用运行中模式，避免切换标签后按旧配置重启
- [x] 新增 `TestRoleSwitchKeepsRunningCore`，`go test ./...` 与 `go build ./...` 通过
- [x] 重新编译并启动 GUI

# 概览页随角色标签切换状态

- [x] `computeSnapshot` 按当前选中角色过滤核心状态：运行时核心属于另一角色则显示该角色未运行状态
- [x] `setRole` 切换后立即刷新快照并应用，不等待轮询
- [x] 新增 `TestOverviewFollowsSelectedRole`
- [x] 测试与构建通过，重新编译并启动 GUI

# 角色切换相关自查

- [x] 发现后台核心运行时切到另一标签后「停止」按钮被禁用
- [x] 新增 `coreActive` 信号区分「后台核心是否运行」与「当前角色是否运行」
- [x] 顶部栏停止按钮改为依据 `coreActive` 启用，任意标签都能停止后台核心
- [x] 测试与构建通过，重新编译并启动 GUI

# 角色标签切换不再立即持久化模式

- [x] `setRole` 移除 `core/mode` 写入与保存，仅切换视图与当前编辑角色
- [x] 模式仍会在点击「启动」或「保存设置」时持久化
- [x] 更新 `TestRoleSwitchPersistsLastModeOnSave` 并验证通过
- [x] 重新编译并启动 GUI

# 统一 GUI 保存配置按钮

- [x] 探索项目上下文（各配置页保存/应用按钮位置与文案）
- [x] 澄清问题（只统一文案与位置，保留各页保存逻辑）
- [x] 提出方案并获得批准
- [x] 编写设计文档 docs/superpowers/specs/2026-12-16-unified-save-button-design.md
- [x] 实现 saveBar 公共底栏并接入电脑/布局/快捷键/设置页
- [x] 清理不再使用的 i18n 词条并补充测试
- [x] 验证：go build ./... 与 go test ./... 通过
