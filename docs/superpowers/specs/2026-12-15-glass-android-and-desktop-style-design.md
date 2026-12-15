# Android 玻璃质感（含模糊）与桌面 GUI 风格对齐设计

日期：2026-12-15
状态：已确认，待实现

## 背景与目标

Android 客户端当前为「状态优先 · 翠绿」实色卡片风格；桌面端 `lan-mouse-gui`
（`internal/gui`，MyGO）仍使用 MyGO 默认蓝灰主题与侧边栏布局。本次：

- 在 Android 客户端引入「通透浅玻璃」玻璃拟态与模糊效果（API 26+，零新依赖）；
- 桌面 GUI 保留侧边栏与页面结构，视觉语言对齐 Android（配色、圆角、卡片、状态色、分段控件等）；
- 不改变协议、连接、输入合成、前台服务与无障碍服务逻辑，不改桌面端功能与交互路径。

## 范围

包含：

- Android：玻璃背景、玻璃卡片/弹层/悬浮按钮 drawable 与颜色 token，浅/深色两套；
- Android：设置弹层真实背景模糊（模糊快照全版本 + Android 12+ 系统窗口模糊），主页背景光晕离屏模糊；
- Android：纯 Kotlin 模糊工具与 JVM 单测；
- 桌面端：自定义 MyGO 浅/深主题、`view.go`/`desktop.go`（及硬编码配色处）视觉更新；
- 桌面端：托盘图标强调色改为翠绿。

不包含：

- AndroidX/Material 或任何新第三方依赖（保持 `android.useAndroidX=false`）；
- 桌面端布局重构（保留侧边栏、页面与快捷键）；
- 桌面端玻璃/透明窗口效果；
- 新功能、新设置项、i18n 文案变更；
- 启动图标、应用名变更。

## Android 设计

### 颜色 token

在 `values/colors.xml` 与 `values-night/colors.xml` 现有 token 基础上新增：

| Token | 浅色 | 深色 | 用途 |
|---|---|---|---|
| `bg` | `#EEF4F1` | `#0A120F` | 页面底色 |
| `glass_fill_start` | `#99FFFFFF` | `#8C16211D` | 玻璃渐变起点 |
| `glass_fill_end` | `#7AFFFFFF` | `#66111B18` | 玻璃渐变终点 |
| `glass_stroke` | `#E6FFFFFF` | `#1FFFFFFF` | 玻璃高光描边 |
| `glass_shadow` | `#1213201C` | `#4D000000` | 卡片环境阴影 |
| `glass_highlight` | `#E6FFFFFF` | `#14FFFFFF` | 顶部内高光 |
| `glow_primary` | `#8034D399` | `#990E9F6E` | 背景翠绿光晕 1 |
| `glow_secondary` | `#66A7F3D0` | `#800B7A55` | 背景翠绿光晕 2 |
| `sheet_scrim` | `#26000000` | `#4D000000` | 模糊快照之上的轻微压暗 |

卡片/状态等既有 token（`text_primary`、`text_secondary`、`accent_*`、
`state_*`、`danger`、`warn` 等）保持，确保文字对比度。

### 玻璃背景

- 新增 `GlassBackdropView`（自定义 `View`）作为根 `FrameLayout` 的第一个子视图
  （位于 `ScrollView` 之下，宽高 `match_parent`），并移除根布局的纯色背景。
- 绘制流程：按当前资源颜色绘制底色 + 2–3 个径向渐变光晕色块到离屏 `Bitmap`
  （尺寸为视图尺寸的 1/2，节省内存），用 `GlassBlur` 做真实模糊后，在 `onDraw`
  中缩放绘制铺满视图；尺寸变化或配置变化时重建缓存。
- 颜色通过 `resources.getColor(id, theme)`（API 23+，项目 minSdk 26）读取，
  夜间模式通过 `values-night` 自动解析。
- 该背景的模糊结果即主页卡片的「毛玻璃」底图；滚动时不产生额外模糊开销。

### 玻璃卡片与控件

资源改造（保留现有资源名，减少代码改动；颜色全部走 token，夜间自动切换）：

- `bg_card.xml`：改为玻璃矩形——`linear gradient`（角度 315，`glass_fill_start` →
  `glass_fill_end`）+ 1dp `glass_stroke` 描边 + 圆角 18dp。
- 玻璃卡片统一复用 `bg_card`：`activity_main.xml` 中无障碍卡继续使用 `bg_card`，
  状态详情文本外包玻璃小卡并套用 `bg_card`。
- `bg_status_*.xml`：保留原状态渐变与 18dp 圆角，增加 1dp `glass_stroke` 高光描边。
- `bg_sheet.xml`：改为玻璃顶圆角矩形（上 20dp）——半透明渐变 + 1dp 顶/侧高光描边
  （通过 `layer-list` 或 `shape` 描边实现）。
- `bg_gear_button.xml`：保留翠绿渐变圆形，加 1dp 白色高光描边（`glass_stroke`）。
- `bg_chip.xml`、`bg_icon_badge.xml`、`bg_icon_block.xml`、`bg_button_reset.xml`、
  `bg_sheet_handle.xml` 等保持兼容，颜色随新 token 微调。
- 阴影：通过 `android:elevation`（卡片 2–4dp、悬浮按钮 6dp）呈现柔和环境阴影；
  API 28+ 可设置 `outlineSpotShadowColor` 为 `glass_shadow`（在代码或 style 中）。

### 玻璃弹层与模糊

- `SettingsSheet.show()` 在 `dialog.show()` 之前调用模糊背景准备：
  1. 捕获 `activity.window.decorView` 为 `Bitmap`（宽高缩至 1/4，ARGB_8888）；
  2. 调用 `GlassBlur.blur(source, radiusPx)`（纯 Kotlin 堆叠/盒式模糊，多次迭代
     近似高斯；radius 随缩放比例折算）；
  3. 将模糊后的位图放大绘制为弹层根 `sheetRoot` 的背景（`ImageView` 或自定义
     drawable，居中铺满），叠加 `sheet_scrim` 轻微压暗；
  4. Android 12+（API 31+）且 `windowManager.isCrossWindowBlurEnabled == true` 时，
     额外调用 `window.setBackgroundBlurRadius(...)` 使用系统跨窗口模糊；系统模糊
     不可用或低版本时仍使用第 3 步的模糊快照，保证视觉一致。
- `sheetRoot` 背景改为透明的模糊底图容器；`sheetScroll` 的 `bg_sheet` 为半透明
  玻璃面板，使模糊背景透出。
- 捕获失败（如视图未布局）时静默回退为 `sheet_scrim` 纯色半透明遮罩，不阻断弹层。
- 关闭/销毁弹层时释放位图引用，避免内存泄漏。

### 模糊工具

新增 `android/app/src/main/java/com/lanmouse/GlassBlur.kt`（纯 Kotlin，无 Android
依赖，可 JVM 单测）：

- `fun blur(pixels: IntArray, width: Int, height: Int, radius: Int)`：对 ARGB 像素
  做可分离盒式模糊（水平 + 垂直，重复 3 次近似高斯），边界按夹取处理，
  保留 alpha；`radius <= 0` 为无操作；
- `fun blurBitmap(source: Bitmap, scale: Int, radius: Int): Bitmap`（Android 依赖，
  单独文件 `GlassBackdrop.kt` 或放在 Android 侧工具中），负责缩放、像素往返与
  背景捕获；
- JVM 单测 `GlassBlurTest.kt`：尺寸不变、半径 0 无操作、纯色图保持纯色、中心
  像素向邻域扩散、边界不越界。

### 布局调整（最小改动）

- `activity_main.xml`：根 `FrameLayout` 首个孩子加 `GlassBackdropView`；
  状态详情文本外包一层玻璃小卡容器；其余结构、id、交互保持不变。
- `sheet_settings.xml`：`sheetRoot` 背景透明；`sheetScroll` 使用玻璃 `bg_sheet`；
  分组内容不变。
- `MainActivity.kt`：绑定背景视图、卡片样式所需的着色（如状态圆点/无障碍徽标保持
  现有逻辑）；不改状态机、广播、权限、启动逻辑。
- `SettingsSheet.kt`：增加背景模糊准备与清理；不改校验、保存、重置信任逻辑。

## 桌面 GUI 设计

### 自定义主题

新增 `internal/gui/theme.go`：

- `androidLightTheme() *ui.Theme`、`androidDarkTheme() *ui.Theme`：以
  `ui.LightTheme()` / `ui.DarkTheme()` 为基础克隆并覆盖颜色/圆角/间距：

| 字段 | 浅色 | 深色 |
|---|---|---|
| Background | `#F3F5F4` | `#0D1512` |
| Surface | `#FFFFFF` | `#16211D` |
| SurfaceHover | `#EEF4F1` | `#1D2C26` |
| SurfacePressed | `#E4ECEA` | `#24352E` |
| Border | `#E2ECE7` | `#22302B` |
| Text | `#13201C` | `#E8F1ED` |
| TextMuted | `#6B7A74` | `#8EA39B` |
| Accent | `#0E9F6E` | `#0E9F6E` |
| AccentHover | `#0C8B60` | `#12B37C` |
| AccentPressed | `#0B7A55` | `#0B7A55` |
| AccentText | `#FFFFFF` | `#FFFFFF` |
| Danger | `#DC2626` | `#F87171` |
| Warning | `#D97706` | `#FBBF24` |
| Success | `#0E9F6E` | `#34D399` |
| Selection | `rgba(14,159,110,0.22)` | `rgba(52,211,153,0.30)` |
| Focus | `rgba(14,159,110,0.55)` | `rgba(52,211,153,0.60)` |
| Scrollbar | `rgba(19,32,28,0.30)` | `rgba(232,241,237,0.32)` |

圆角 `Radius` 设为 10，`Spacing` 保持 4；`ui.Current().SetThemes(light, dark)`
在 `Run()`/`ShowWindow()` 初始化视图前调用，使窗口跟随系统浅/深色。

### 窗口与样式

- `desktop.go`：`WindowOptions.BackgroundColor` 改为
  `light-dark(#f3f5f4, #0d1512)`；托盘图标圆底色由 `#2f7df6` 改为 `#0E9F6E`。
- `view.go`：
  - `sidebarStyle`：宽 176、背景 `Surface`、1dp `Border`；
  - `mainStyle`：背景 `Background`；
  - `topBarStyle`：底部分隔线用 `Border`，内边距 12/18；
  - `cardStyle`：圆角 16、内边距 16、间距 12、`Surface` 底 + `Border` 描边 +
    `s.Shadow(s.BoxShadow{Y: 2, Blur: 10, Color: ...})`（浅/深用 `light-dark` 或
    `s.Dynamic` 适配；如 shadow 颜色 API 不支持动态色则使用 `s.Palette` 派生或
    轻量边框替代，以实际 API 为准）；
  - `statusPill`：改为状态着色胶囊——运行中为浅绿底（`accent_soft` 对应
    `s.LightDark(Hex("#E4F5EE"), Hex("#12362A"))`）+ `accent_text` 文字与圆点；
    未运行保持中性 `Surface` + `TextMuted`；
  - `roleSwitchStyle` / `roleTabActive`：白色/卡片色轨道 + 翠绿激活段（沿用现有
    分段结构）；
  - 标题/小标签/等宽样式沿用并微调字号（标题 20 bold）；
  - 列表行、布局格子、拖拽卡、画布等内联样式中的硬编码颜色改为当前主题 token，
    圆角统一 10–14；
  - `layout.go` 中若存在硬编码颜色，一并替换为主题色或 `light-dark` 配对。
- 保持 `i18n.go` 文案与所有按钮/页面行为不变。

## 测试与验证

- Go：新增 `internal/gui/theme_test.go` 验证浅/深主题色值与圆角/间距；运行
  `go test ./...`、`go vet ./...`。
- Android：新增 `GlassBlurTest.kt`；运行
  `./gradlew :app:testDebugUnitTest :app:assembleDebug`。
- 真机人工检查（如设备可用）：
  1. 浅色/深色主页显示玻璃卡片与背景翠绿光晕，文字清晰可读；
  2. 打开设置弹层可见主界面模糊背景，弹层为半透明玻璃，低版本与 Android 12+
     行为一致；
  3. 各状态卡颜色与按钮交互、重置信任、设置保存/校验不回归。
- 桌面端人工检查：浅/深色切换后侧边栏、卡片、状态胶囊、分段控件、按钮与 Android
  风格一致，各页面功能与快捷键正常。

## 文件改动清单

新增：

- `android/app/src/main/java/com/lanmouse/GlassBlur.kt`
- `android/app/src/main/java/com/lanmouse/GlassBackdrop.kt`（背景捕获与位图缩放/模糊辅助）
- `android/app/src/main/java/com/lanmouse/GlassBackdropView.kt`
- `android/app/src/test/java/com/lanmouse/GlassBlurTest.kt`
- `internal/gui/theme.go`
- `internal/gui/theme_test.go`

修改：

- `android/app/src/main/res/values/colors.xml`、`values-night/colors.xml`
- `android/app/src/main/res/drawable/bg_card.xml`、`bg_sheet.xml`、`bg_status_*.xml`、
  `bg_gear_button.xml`（及必要的小幅颜色调整）
- `android/app/src/main/res/layout/activity_main.xml`、`sheet_settings.xml`
- `android/app/src/main/java/com/lanmouse/SettingsSheet.kt`（`MainActivity.kt` 视图 id 与逻辑保持不变，无需修改）
- `internal/gui/desktop.go`、`internal/gui/view.go`、`internal/gui/layout.go`（硬编码配色处）
