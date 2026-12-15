# Android Settings Sheet Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 为 Android 客户端增加设置底部弹层：右下角悬浮滑块按钮打开，包含连接信息、QUIC、剪贴板同步、滚轮缩放/反转、重置信任与版本信息，持久化并传给会话生效。

**Architecture:** 纯 Android Framework View + Dialog（零新增依赖）。`SettingsModel.kt` 放纯 Kotlin 配置模型与校验（JVM 单测）；`SettingsSheet.kt` 封装底部弹层 Dialog；`MainActivity` 只保留状态展示与连接控制并把设置传给 `ForegroundService`；Go `mobile.Session` 新增 `SetOptions` 把 QUIC/滚轮配置传入 client 的 `config.Values` 与 `client.Options.QUIC`；剪贴板开关在 Kotlin 桥接层生效。

**Tech Stack:** Kotlin、Android SDK（minSdk 26 / compileSdk 35）、XML layout、platform Dialog、shape/vector/anim resources、JUnit 4、Go、gomobile、Gradle。

**Build environment used by commands below:**
- `JAVA_HOME=C:/Users/alex/.jdks/jbr-17.0.14`
- `ANDROID_HOME=C:/Users/alex/AppData/Local/Android/Sdk`
- `PATH` 包含 `/c/Users/alex/go/bin`（gomobile）
- Gradle 命令可加 `--offline`；若报依赖缺失则去掉重试。

---

### Task 1: Go `mobile.Session.SetOptions` 与配置映射

**Files:**
- Modify: `mobile/session.go`
- Test: `mobile/options_test.go`

- [ ] **Step 1: Write the failing test**

创建 `mobile/options_test.go`：

```go
package mobile

import (
	"math"
	"testing"

	"github.com/lan-mouse/lan-mouse/internal/config"
)

func TestApplyClientSettings(t *testing.T) {
	v := config.New()
	applyClientSettings(v, false, 2.5, 0.5, true, false)
	if got := v.Get(config.KeyCoreQuic); got != "false" {
		t.Fatalf("core/quic = %q", got)
	}
	if got := v.Get(config.KeyClientXScrollScale); got != "2.5" {
		t.Fatalf("xScrollScale = %q", got)
	}
	if got := v.Get(config.KeyClientYScrollScale); got != "0.5" {
		t.Fatalf("yScrollScale = %q", got)
	}
	if got := v.Get(config.KeyClientInvertXScroll); got != "true" {
		t.Fatalf("invertXScroll = %q", got)
	}
	if got := v.Get(config.KeyClientInvertYScroll); got != "false" {
		t.Fatalf("invertYScroll = %q", got)
	}
}

func TestClampScrollScale(t *testing.T) {
	cases := []struct {
		in, want float64
	}{
		{1, 1},
		{0.1, 0.1},
		{10, 10},
		{0, 0.1},
		{-5, 0.1},
		{20, 10},
		{math.NaN(), 1},
		{math.Inf(1), 1},
	}
	for _, c := range cases {
		if got := clampScrollScale(c.in); got != c.want {
			t.Fatalf("clampScrollScale(%v) = %v, want %v", c.in, got, c.want)
		}
	}
}

func TestSetOptionsDefaultsAndClamp(t *testing.T) {
	s := NewSession(&recordBridge{})
	if !s.quic || s.scrollX != 1 || s.scrollY != 1 || s.invertX || s.invertY {
		t.Fatalf("unexpected defaults: %+v", s)
	}
	s.SetOptions(false, 0, 50, true, true)
	if s.quic || s.scrollX != 0.1 || s.scrollY != 10 || !s.invertX || !s.invertY {
		t.Fatalf("options not applied: %+v", s)
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run:
```bash
go test ./mobile/... 2>&1 | tail -15
```
Expected: FAIL — `undefined: applyClientSettings`、`undefined: clampScrollScale`、`s.SetOptions undefined`、字段不存在。

- [ ] **Step 3: Implement options in `mobile/session.go`**

修改 imports，加入 `"math"` 与 `"strconv"`（放在 `"path/filepath"`、`"strings"` 之后，按 gofmt 排序）：

```go
import (
	"math"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/lan-mouse/lan-mouse/internal/client"
	"github.com/lan-mouse/lan-mouse/internal/config"
	"github.com/lan-mouse/lan-mouse/internal/input"
	"github.com/lan-mouse/lan-mouse/internal/logging"
)
```

`Session` struct 增加字段：

```go
	quic    bool
	scrollX float64
	scrollY float64
	invertX bool
	invertY bool
```

`NewSession` 替换为：

```go
func NewSession(bridge Bridge) *Session {
	return &Session{
		bridge: bridge, backend: newAndroidBackend(bridge), state: "stopped",
		quic: true, scrollX: 1, scrollY: 1,
	}
}
```

新增函数（放在 `NewSession` 之后）：

```go
// SetOptions configures protocol options for the next Start call.
func (s *Session) SetOptions(quic bool, scrollX, scrollY float64, invertX, invertY bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.quic = quic
	s.scrollX = clampScrollScale(scrollX)
	s.scrollY = clampScrollScale(scrollY)
	s.invertX = invertX
	s.invertY = invertY
}

func clampScrollScale(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 1
	}
	if v < 0.1 {
		return 0.1
	}
	if v > 10 {
		return 10
	}
	return v
}

func applyClientSettings(settings *config.Values, quic bool, scrollX, scrollY float64, invertX, invertY bool) {
	settings.Set(config.KeyCoreQuic, strconv.FormatBool(quic))
	settings.Set(config.KeyClientXScrollScale, strconv.FormatFloat(scrollX, 'f', -1, 64))
	settings.Set(config.KeyClientYScrollScale, strconv.FormatFloat(scrollY, 'f', -1, 64))
	settings.Set(config.KeyClientInvertXScroll, strconv.FormatBool(invertX))
	settings.Set(config.KeyClientInvertYScroll, strconv.FormatBool(invertY))
}
```

`Start` 中更新读锁/配置：

1. 把 `s.mu.Lock()` 块改为同时取出选项：

```go
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return "session already running"
	}
	s.running = true
	s.host = host
	quic := s.quic
	scrollX, scrollY := s.scrollX, s.scrollY
	invertX, invertY := s.invertX, s.invertY
	s.mu.Unlock()
```

2. 移除 `settings.Set(config.KeyCoreQuic, "true")`，在其它 `settings.Set(...)` 之后加：

```go
	applyClientSettings(settings, quic, scrollX, scrollY, invertX, invertY)
```

3. `client.New` 中把 `QUIC: true,` 改为 `QUIC: quic,`。

- [ ] **Step 4: Run tests to verify they pass**

Run:
```bash
go test ./mobile/...
```
Expected: `ok  github.com/lan-mouse/lan-mouse/mobile`。

- [ ] **Step 5: Regenerate mobile AAR**

Run:
```bash
PATH="/c/Users/alex/go/bin:$PATH" make mobile-aar \
  ANDROID_JAVA_HOME="C:/Users/alex/.jdks/jbr-17.0.14" \
  ANDROID_HOME="C:/Users/alex/AppData/Local/Android/Sdk"
```
Expected: 退出码 0，`android/app/libs/mobile.aar` 更新。
（若 gomobile 报找不到 go/javac，用 `PATH="/c/Users/alex/go/bin:/c/Users/alex/.jdks/jbr-17.0.14/bin:$PATH"` 重试。）

- [ ] **Step 6: Commit**

```bash
git add mobile/session.go mobile/options_test.go
git commit -m "feat(mobile): expose client options for Android settings"
```

---

### Task 2: 纯 Kotlin `SettingsModel.kt` 与单元测试

**Files:**
- Create: `android/app/src/main/java/com/lanmouse/SettingsModel.kt`
- Test: `android/app/src/test/java/com/lanmouse/SettingsModelTest.kt`

- [ ] **Step 1: Write the failing test**

创建 `android/app/src/test/java/com/lanmouse/SettingsModelTest.kt`：

```kotlin
package com.lanmouse

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class SettingsModelTest {
    @Test fun validateScrollScaleAcceptsRange() {
        assertEquals(0.1, validateScrollScale("0.1")!!, 0.0)
        assertEquals(1.0, validateScrollScale("1")!!, 0.0)
        assertEquals(2.5, validateScrollScale(" 2.5 ")!!, 0.0)
        assertEquals(10.0, validateScrollScale("10")!!, 0.0)
    }

    @Test fun validateScrollScaleRejectsInvalid() {
        assertNull(validateScrollScale(""))
        assertNull(validateScrollScale("abc"))
        assertNull(validateScrollScale("0"))
        assertNull(validateScrollScale("0.09"))
        assertNull(validateScrollScale("10.01"))
        assertNull(validateScrollScale("-1"))
        assertNull(validateScrollScale("NaN"))
    }

    @Test fun formatScrollScaleKeepsOneDecimalAtLeast() {
        assertEquals("1.0", formatScrollScale(1.0))
        assertEquals("1.5", formatScrollScale(1.5))
        assertEquals("0.25", formatScrollScale(0.25))
        assertEquals("10.0", formatScrollScale(10.0))
        assertEquals("0.1", formatScrollScale(0.1))
    }

    @Test fun clampScrollScaleHandlesOutOfRangeAndNaN() {
        assertEquals(0.1, clampScrollScale(0.0), 0.0)
        assertEquals(0.1, clampScrollScale(-2.0), 0.0)
        assertEquals(10.0, clampScrollScale(99.0), 0.0)
        assertEquals(1.0, clampScrollScale(Double.NaN), 0.0)
        assertEquals(1.0, clampScrollScale(Double.POSITIVE_INFINITY), 0.0)
        assertEquals(2.5, clampScrollScale(2.5), 0.0)
    }
}
```

- [ ] **Step 2: Run test to verify it fails**

Run:
```bash
cd android && JAVA_HOME="C:/Users/alex/.jdks/jbr-17.0.14" ANDROID_HOME="C:/Users/alex/AppData/Local/Android/Sdk" ./gradlew :app:testDebugUnitTest --offline
```
Expected: 编译失败，`Unresolved reference: validateScrollScale` 等。

- [ ] **Step 3: Write implementation**

创建 `android/app/src/main/java/com/lanmouse/SettingsModel.kt`：

```kotlin
package com.lanmouse

import kotlin.math.roundToLong

const val SCROLL_MIN = 0.1
const val SCROLL_MAX = 10.0
const val DEFAULT_SCROLL_SCALE = 1.0

data class AppSettings(
    val host: String = "",
    val port: String = "24800",
    val name: String = "Android",
    val quic: Boolean = true,
    val clipboard: Boolean = true,
    val invertX: Boolean = false,
    val invertY: Boolean = false,
    val scrollX: Double = DEFAULT_SCROLL_SCALE,
    val scrollY: Double = DEFAULT_SCROLL_SCALE,
)

fun validateScrollScale(text: String): Double? {
    val value = text.trim().toDoubleOrNull() ?: return null
    if (value.isNaN() || value < SCROLL_MIN || value > SCROLL_MAX) return null
    return value
}

fun clampScrollScale(value: Double): Double {
    if (value.isNaN() || value.isInfinite()) return DEFAULT_SCROLL_SCALE
    if (value < SCROLL_MIN) return SCROLL_MIN
    if (value > SCROLL_MAX) return SCROLL_MAX
    return value
}

fun formatScrollScale(value: Double): String {
    val v = clampScrollScale(value)
    val rounded = (v * 1000.0).roundToLong() / 1000.0
    return if (rounded == rounded.toLong().toDouble()) {
        "${rounded.toLong()}.0"
    } else {
        rounded.toString()
    }
}
```

- [ ] **Step 4: Run test to verify it passes**

Run:
```bash
cd android && JAVA_HOME="C:/Users/alex/.jdks/jbr-17.0.14" ANDROID_HOME="C:/Users/alex/AppData/Local/Android/Sdk" ./gradlew :app:testDebugUnitTest --offline
```
Expected: `BUILD SUCCESSFUL`，`SettingsModelTest` 通过。

- [ ] **Step 5: Commit**

```bash
git add android/app/src/main/java/com/lanmouse/SettingsModel.kt android/app/src/test/java/com/lanmouse/SettingsModelTest.kt
git commit -m "feat(android): add settings model and scroll scale validation"
```

---

### Task 3: 资源：颜色、主题、字符串、drawable、anim、color selector

**Files:**
- Modify: `android/app/src/main/res/values/colors.xml`
- Modify: `android/app/src/main/res/values-night/colors.xml`
- Modify: `android/app/src/main/res/values/themes.xml`
- Modify: `android/app/src/main/res/values-night/themes.xml`
- Modify: `android/app/src/main/res/values/strings.xml`
- Create: `android/app/src/main/res/drawable/ic_tune.xml`
- Create: `android/app/src/main/res/drawable/bg_gear_button.xml`
- Create: `android/app/src/main/res/drawable/bg_sheet.xml`
- Create: `android/app/src/main/res/drawable/bg_sheet_handle.xml`
- Create: `android/app/src/main/res/color/switch_thumb.xml`
- Create: `android/app/src/main/res/color/switch_track.xml`
- Create: `android/app/src/main/res/anim/sheet_enter.xml`
- Create: `android/app/src/main/res/anim/sheet_exit.xml`

- [ ] **Step 1: Update color resources**

在 `values/colors.xml` 的 `status_bar` 之前加入：

```xml
    <color name="switch_off">#B8C4BF</color>
    <color name="switch_track_off">#D6DFDB</color>
    <color name="switch_track_on">#660E9F6E</color>
    <color name="sheet_handle">#336B7A74</color>
```

在 `values-night/colors.xml` 的 `status_bar` 之前加入：

```xml
    <color name="switch_off">#5B6E66</color>
    <color name="switch_track_off">#33423C</color>
    <color name="switch_track_on">#6634D399</color>
    <color name="sheet_handle">#338EA39B</color>
```

- [ ] **Step 2: Update themes**

`values/themes.xml` 在 `Theme.LanMouse` style 之前或之后加入两个 style（完整文件内容）：

```xml
<?xml version="1.0" encoding="utf-8"?>
<resources>
    <style name="Theme.LanMouse" parent="@android:style/Theme.Material.Light.NoActionBar">
        <item name="android:windowBackground">@color/bg</item>
        <item name="android:statusBarColor">@color/status_bar</item>
        <item name="android:navigationBarColor">@color/status_bar</item>
        <item name="android:windowLightStatusBar">true</item>
        <item name="android:colorAccent">@color/accent_text</item>
        <item name="android:textColorPrimary">@color/text_primary</item>
        <item name="android:textColorSecondary">@color/text_secondary</item>
    </style>

    <style name="Anim.LanMouse.Sheet">
        <item name="android:windowEnterAnimation">@anim/sheet_enter</item>
        <item name="android:windowExitAnimation">@anim/sheet_exit</item>
    </style>

    <style name="Theme.LanMouse.Sheet" parent="@android:style/Theme.Material.Light.NoActionBar">
        <item name="android:windowBackground">@android:color/transparent</item>
        <item name="android:windowIsFloating">false</item>
        <item name="android:windowNoTitle">true</item>
        <item name="android:backgroundDimEnabled">true</item>
        <item name="android:backgroundDimAmount">0.45</item>
        <item name="android:windowAnimationStyle">@style/Anim.LanMouse.Sheet</item>
        <item name="android:colorAccent">@color/accent_text</item>
        <item name="android:textColorPrimary">@color/text_primary</item>
        <item name="android:textColorSecondary">@color/text_secondary</item>
    </style>
</resources>
```

`values-night/themes.xml` 完整文件内容：

```xml
<?xml version="1.0" encoding="utf-8"?>
<resources>
    <style name="Theme.LanMouse" parent="@android:style/Theme.Material.NoActionBar">
        <item name="android:windowBackground">@color/bg</item>
        <item name="android:statusBarColor">@color/status_bar</item>
        <item name="android:navigationBarColor">@color/status_bar</item>
        <item name="android:windowLightStatusBar">false</item>
        <item name="android:colorAccent">@color/accent_text</item>
        <item name="android:textColorPrimary">@color/text_primary</item>
        <item name="android:textColorSecondary">@color/text_secondary</item>
    </style>

    <style name="Anim.LanMouse.Sheet">
        <item name="android:windowEnterAnimation">@anim/sheet_enter</item>
        <item name="android:windowExitAnimation">@anim/sheet_exit</item>
    </style>

    <style name="Theme.LanMouse.Sheet" parent="@android:style/Theme.Material.NoActionBar">
        <item name="android:windowBackground">@android:color/transparent</item>
        <item name="android:windowIsFloating">false</item>
        <item name="android:windowNoTitle">true</item>
        <item name="android:backgroundDimEnabled">true</item>
        <item name="android:backgroundDimAmount">0.45</item>
        <item name="android:windowAnimationStyle">@style/Anim.LanMouse.Sheet</item>
        <item name="android:colorAccent">@color/accent_text</item>
        <item name="android:textColorPrimary">@color/text_primary</item>
        <item name="android:textColorSecondary">@color/text_secondary</item>
    </style>
</resources>
```

- [ ] **Step 3: Update strings**

`values/strings.xml` 完整文件内容：

```xml
<?xml version="1.0" encoding="utf-8"?>
<resources>
    <string name="app_name">Lan Mouse</string>
    <string name="app_tagline">把手机变成电脑副屏</string>
    <string name="label_tcp">TCP</string>
    <string name="section_config">连接配置</string>
    <string name="label_host">PC 地址</string>
    <string name="label_port">端口</string>
    <string name="label_name">设备名称</string>
    <string name="hint_host">192.168.1.100</string>
    <string name="hint_port">24800</string>
    <string name="hint_name">Android</string>
    <string name="action_connect">连接</string>
    <string name="action_disconnect">断开</string>
    <string name="action_reset_trust">重置信任</string>
    <string name="accessibility_title">无障碍服务</string>
    <string name="accessibility_enabled">已开启</string>
    <string name="accessibility_disabled">未开启，点此去开启</string>
    <string name="accessibility_required">请先开启无障碍服务</string>
    <string name="status_detail_format">状态：%1$s</string>
    <string name="settings_title">设置</string>
    <string name="action_done">完成</string>
    <string name="section_connection">连接</string>
    <string name="section_transport_input">传输与输入</string>
    <string name="section_security_about">安全与关于</string>
    <string name="label_quic">QUIC (UDP)</string>
    <string name="label_clipboard_sync">剪贴板同步</string>
    <string name="label_invert_vertical">反转垂直滚轮</string>
    <string name="label_invert_horizontal">反转水平滚轮</string>
    <string name="label_scroll_vertical_scale">垂直滚轮缩放</string>
    <string name="label_scroll_horizontal_scale">水平滚轮缩放</string>
    <string name="scroll_scale_error">请输入 0.1–10 的数字</string>
    <string name="reset_trust_confirm">将清除当前主机的 TLS 指纹信任、断开连接并需要重新配对。确定继续？</string>
    <string name="label_version">版本</string>
    <string name="version_format">版本 %1$s</string>
    <string name="settings_hint">连接与输入设置将在下次连接时生效</string>
</resources>
```

- [ ] **Step 4: Create drawables, color selectors, animations**

`drawable/ic_tune.xml`：

```xml
<?xml version="1.0" encoding="utf-8"?>
<vector xmlns:android="http://schemas.android.com/apk/res/android"
    android:width="24dp"
    android:height="24dp"
    android:viewportWidth="24"
    android:viewportHeight="24">
    <path
        android:fillColor="#FF000000"
        android:pathData="M3,17v2h6v-2H3zM3,5v2h10V5H3zM13,21v-2h8v-2h-8v-2h-2v6h2zM7,9v2H3v2h4v2h2V9H7zM21,13v-2H11v2h10zM15,9h2V7h4V5h-4V3h-2v6z" />
</vector>
```

`drawable/bg_gear_button.xml`：

```xml
<?xml version="1.0" encoding="utf-8"?>
<shape xmlns:android="http://schemas.android.com/apk/res/android" android:shape="oval">
    <gradient android:angle="315" android:startColor="@color/accent_start" android:endColor="@color/accent_end" />
</shape>
```

`drawable/bg_sheet.xml`：

```xml
<?xml version="1.0" encoding="utf-8"?>
<shape xmlns:android="http://schemas.android.com/apk/res/android" android:shape="rectangle">
    <solid android:color="@color/card" />
    <corners android:topLeftRadius="20dp" android:topRightRadius="20dp" />
</shape>
```

`drawable/bg_sheet_handle.xml`：

```xml
<?xml version="1.0" encoding="utf-8"?>
<shape xmlns:android="http://schemas.android.com/apk/res/android" android:shape="rectangle">
    <solid android:color="@color/sheet_handle" />
    <corners android:radius="2dp" />
</shape>
```

`color/switch_thumb.xml`：

```xml
<?xml version="1.0" encoding="utf-8"?>
<selector xmlns:android="http://schemas.android.com/apk/res/android">
    <item android:color="@color/accent_text" android:state_checked="true" />
    <item android:color="@color/switch_off" />
</selector>
```

`color/switch_track.xml`：

```xml
<?xml version="1.0" encoding="utf-8"?>
<selector xmlns:android="http://schemas.android.com/apk/res/android">
    <item android:color="@color/switch_track_on" android:state_checked="true" />
    <item android:color="@color/switch_track_off" />
</selector>
```

`anim/sheet_enter.xml`：

```xml
<?xml version="1.0" encoding="utf-8"?>
<set xmlns:android="http://schemas.android.com/apk/res/android"
    android:interpolator="@android:anim/decelerate_interpolator">
    <translate android:fromYDelta="100%p" android:toYDelta="0" android:duration="220" />
    <alpha android:fromAlpha="0.6" android:toAlpha="1.0" android:duration="220" />
</set>
```

`anim/sheet_exit.xml`：

```xml
<?xml version="1.0" encoding="utf-8"?>
<set xmlns:android="http://schemas.android.com/apk/res/android"
    android:interpolator="@android:anim/accelerate_interpolator">
    <translate android:fromYDelta="0" android:toYDelta="100%p" android:duration="180" />
    <alpha android:fromAlpha="1.0" android:toAlpha="0.6" android:duration="180" />
</set>
```

- [ ] **Step 5: Verify resources compile**

Run:
```bash
cd android && JAVA_HOME="C:/Users/alex/.jdks/jbr-17.0.14" ANDROID_HOME="C:/Users/alex/AppData/Local/Android/Sdk" ./gradlew :app:processDebugResources --offline
```
Expected: `BUILD SUCCESSFUL`（字符串 `section_config` 暂保留，Task 4 替换布局后即无引用，保留不影响构建）。

- [ ] **Step 6: Commit**

```bash
git add android/app/src/main/res
git commit -m "feat(android): add settings sheet resources and theme"
```

---

### Task 4: 布局文件 `sheet_settings.xml` 与 `activity_main.xml`

**Files:**
- Create: `android/app/src/main/res/layout/sheet_settings.xml`
- Modify: `android/app/src/main/res/layout/activity_main.xml`

- [ ] **Step 1: Create `sheet_settings.xml`**

```xml
<?xml version="1.0" encoding="utf-8"?>
<FrameLayout xmlns:android="http://schemas.android.com/apk/res/android"
    android:id="@+id/sheetRoot"
    android:layout_width="match_parent"
    android:layout_height="match_parent"
    android:background="@android:color/transparent">

    <ScrollView
        android:id="@+id/sheetScroll"
        android:layout_width="match_parent"
        android:layout_height="wrap_content"
        android:layout_gravity="bottom"
        android:layout_marginTop="48dp"
        android:background="@drawable/bg_sheet"
        android:clickable="true"
        android:focusable="true">

        <LinearLayout
            android:layout_width="match_parent"
            android:layout_height="wrap_content"
            android:orientation="vertical"
            android:paddingLeft="16dp"
            android:paddingTop="10dp"
            android:paddingRight="16dp"
            android:paddingBottom="16dp">

            <View
                android:layout_width="36dp"
                android:layout_height="4dp"
                android:layout_gravity="center_horizontal"
                android:background="@drawable/bg_sheet_handle" />

            <LinearLayout
                android:layout_width="match_parent"
                android:layout_height="wrap_content"
                android:gravity="center_vertical"
                android:orientation="horizontal">

                <TextView
                    android:layout_width="0dp"
                    android:layout_height="wrap_content"
                    android:layout_weight="1"
                    android:text="@string/settings_title"
                    android:textColor="@color/text_primary"
                    android:textSize="15sp"
                    android:textStyle="bold" />

                <TextView
                    android:id="@+id/doneButton"
                    android:layout_width="wrap_content"
                    android:layout_height="wrap_content"
                    android:padding="8dp"
                    android:text="@string/action_done"
                    android:textColor="@color/accent_text"
                    android:textSize="13sp"
                    android:textStyle="bold" />
            </LinearLayout>

            <TextView
                android:layout_width="wrap_content"
                android:layout_height="wrap_content"
                android:layout_marginStart="2dp"
                android:layout_marginTop="6dp"
                android:layout_marginBottom="6dp"
                android:text="@string/section_connection"
                android:textColor="@color/text_secondary"
                android:textSize="11sp" />

            <LinearLayout
                android:layout_width="match_parent"
                android:layout_height="wrap_content"
                android:background="@drawable/bg_card"
                android:orientation="vertical">

                <LinearLayout
                    android:layout_width="match_parent"
                    android:layout_height="wrap_content"
                    android:orientation="vertical"
                    android:paddingLeft="14dp"
                    android:paddingTop="10dp"
                    android:paddingRight="14dp"
                    android:paddingBottom="10dp">

                    <LinearLayout
                        android:layout_width="match_parent"
                        android:layout_height="wrap_content"
                        android:gravity="center_vertical"
                        android:orientation="horizontal">

                        <TextView
                            android:layout_width="wrap_content"
                            android:layout_height="wrap_content"
                            android:text="@string/label_host"
                            android:textColor="@color/text_secondary"
                            android:textSize="13sp" />

                        <EditText
                            android:id="@+id/hostField"
                            android:layout_width="0dp"
                            android:layout_height="wrap_content"
                            android:layout_weight="1"
                            android:background="@null"
                            android:gravity="end|center_vertical"
                            android:hint="@string/hint_host"
                            android:imeOptions="actionNext"
                            android:inputType="textUri"
                            android:padding="0dp"
                            android:singleLine="true"
                            android:textColor="@color/text_primary"
                            android:textColorHint="@color/text_secondary"
                            android:textSize="14sp" />
                    </LinearLayout>

                    <TextView
                        android:id="@+id/hostError"
                        android:layout_width="wrap_content"
                        android:layout_height="wrap_content"
                        android:layout_gravity="end"
                        android:layout_marginTop="4dp"
                        android:textColor="@color/danger"
                        android:textSize="12sp"
                        android:visibility="gone" />
                </LinearLayout>

                <View
                    android:layout_width="match_parent"
                    android:layout_height="1dp"
                    android:layout_marginLeft="14dp"
                    android:layout_marginRight="14dp"
                    android:background="@color/divider" />

                <LinearLayout
                    android:layout_width="match_parent"
                    android:layout_height="wrap_content"
                    android:orientation="vertical"
                    android:paddingLeft="14dp"
                    android:paddingTop="10dp"
                    android:paddingRight="14dp"
                    android:paddingBottom="10dp">

                    <LinearLayout
                        android:layout_width="match_parent"
                        android:layout_height="wrap_content"
                        android:gravity="center_vertical"
                        android:orientation="horizontal">

                        <TextView
                            android:layout_width="wrap_content"
                            android:layout_height="wrap_content"
                            android:text="@string/label_port"
                            android:textColor="@color/text_secondary"
                            android:textSize="13sp" />

                        <EditText
                            android:id="@+id/portField"
                            android:layout_width="0dp"
                            android:layout_height="wrap_content"
                            android:layout_weight="1"
                            android:background="@null"
                            android:gravity="end|center_vertical"
                            android:hint="@string/hint_port"
                            android:imeOptions="actionNext"
                            android:inputType="number"
                            android:padding="0dp"
                            android:singleLine="true"
                            android:textColor="@color/text_primary"
                            android:textColorHint="@color/text_secondary"
                            android:textSize="14sp" />
                    </LinearLayout>

                    <TextView
                        android:id="@+id/portError"
                        android:layout_width="wrap_content"
                        android:layout_height="wrap_content"
                        android:layout_gravity="end"
                        android:layout_marginTop="4dp"
                        android:textColor="@color/danger"
                        android:textSize="12sp"
                        android:visibility="gone" />
                </LinearLayout>

                <View
                    android:layout_width="match_parent"
                    android:layout_height="1dp"
                    android:layout_marginLeft="14dp"
                    android:layout_marginRight="14dp"
                    android:background="@color/divider" />

                <LinearLayout
                    android:layout_width="match_parent"
                    android:layout_height="wrap_content"
                    android:gravity="center_vertical"
                    android:orientation="horizontal"
                    android:paddingLeft="14dp"
                    android:paddingTop="10dp"
                    android:paddingRight="14dp"
                    android:paddingBottom="10dp">

                    <TextView
                        android:layout_width="wrap_content"
                        android:layout_height="wrap_content"
                        android:text="@string/label_name"
                        android:textColor="@color/text_secondary"
                        android:textSize="13sp" />

                    <EditText
                        android:id="@+id/nameField"
                        android:layout_width="0dp"
                        android:layout_height="wrap_content"
                        android:layout_weight="1"
                        android:background="@null"
                        android:gravity="end|center_vertical"
                        android:hint="@string/hint_name"
                        android:imeOptions="actionDone"
                        android:inputType="text"
                        android:padding="0dp"
                        android:singleLine="true"
                        android:textColor="@color/text_primary"
                        android:textColorHint="@color/text_secondary"
                        android:textSize="14sp" />
                </LinearLayout>
            </LinearLayout>

            <TextView
                android:layout_width="wrap_content"
                android:layout_height="wrap_content"
                android:layout_marginStart="2dp"
                android:layout_marginTop="14dp"
                android:layout_marginBottom="6dp"
                android:text="@string/section_transport_input"
                android:textColor="@color/text_secondary"
                android:textSize="11sp" />

            <LinearLayout
                android:layout_width="match_parent"
                android:layout_height="wrap_content"
                android:background="@drawable/bg_card"
                android:orientation="vertical">

                <LinearLayout
                    android:layout_width="match_parent"
                    android:layout_height="48dp"
                    android:gravity="center_vertical"
                    android:orientation="horizontal"
                    android:paddingLeft="14dp"
                    android:paddingRight="14dp">

                    <TextView
                        android:layout_width="0dp"
                        android:layout_height="wrap_content"
                        android:layout_weight="1"
                        android:text="@string/label_quic"
                        android:textColor="@color/text_primary"
                        android:textSize="13sp" />

                    <Switch
                        android:id="@+id/quicSwitch"
                        android:layout_width="wrap_content"
                        android:layout_height="wrap_content"
                        android:showText="false"
                        android:thumbTint="@color/switch_thumb"
                        android:trackTint="@color/switch_track" />
                </LinearLayout>

                <View
                    android:layout_width="match_parent"
                    android:layout_height="1dp"
                    android:layout_marginLeft="14dp"
                    android:layout_marginRight="14dp"
                    android:background="@color/divider" />

                <LinearLayout
                    android:layout_width="match_parent"
                    android:layout_height="48dp"
                    android:gravity="center_vertical"
                    android:orientation="horizontal"
                    android:paddingLeft="14dp"
                    android:paddingRight="14dp">

                    <TextView
                        android:layout_width="0dp"
                        android:layout_height="wrap_content"
                        android:layout_weight="1"
                        android:text="@string/label_clipboard_sync"
                        android:textColor="@color/text_primary"
                        android:textSize="13sp" />

                    <Switch
                        android:id="@+id/clipboardSwitch"
                        android:layout_width="wrap_content"
                        android:layout_height="wrap_content"
                        android:showText="false"
                        android:thumbTint="@color/switch_thumb"
                        android:trackTint="@color/switch_track" />
                </LinearLayout>

                <View
                    android:layout_width="match_parent"
                    android:layout_height="1dp"
                    android:layout_marginLeft="14dp"
                    android:layout_marginRight="14dp"
                    android:background="@color/divider" />

                <LinearLayout
                    android:layout_width="match_parent"
                    android:layout_height="48dp"
                    android:gravity="center_vertical"
                    android:orientation="horizontal"
                    android:paddingLeft="14dp"
                    android:paddingRight="14dp">

                    <TextView
                        android:layout_width="0dp"
                        android:layout_height="wrap_content"
                        android:layout_weight="1"
                        android:text="@string/label_invert_vertical"
                        android:textColor="@color/text_primary"
                        android:textSize="13sp" />

                    <Switch
                        android:id="@+id/invertYSwitch"
                        android:layout_width="wrap_content"
                        android:layout_height="wrap_content"
                        android:showText="false"
                        android:thumbTint="@color/switch_thumb"
                        android:trackTint="@color/switch_track" />
                </LinearLayout>

                <View
                    android:layout_width="match_parent"
                    android:layout_height="1dp"
                    android:layout_marginLeft="14dp"
                    android:layout_marginRight="14dp"
                    android:background="@color/divider" />

                <LinearLayout
                    android:layout_width="match_parent"
                    android:layout_height="48dp"
                    android:gravity="center_vertical"
                    android:orientation="horizontal"
                    android:paddingLeft="14dp"
                    android:paddingRight="14dp">

                    <TextView
                        android:layout_width="0dp"
                        android:layout_height="wrap_content"
                        android:layout_weight="1"
                        android:text="@string/label_invert_horizontal"
                        android:textColor="@color/text_primary"
                        android:textSize="13sp" />

                    <Switch
                        android:id="@+id/invertXSwitch"
                        android:layout_width="wrap_content"
                        android:layout_height="wrap_content"
                        android:showText="false"
                        android:thumbTint="@color/switch_thumb"
                        android:trackTint="@color/switch_track" />
                </LinearLayout>

                <View
                    android:layout_width="match_parent"
                    android:layout_height="1dp"
                    android:layout_marginLeft="14dp"
                    android:layout_marginRight="14dp"
                    android:background="@color/divider" />

                <LinearLayout
                    android:layout_width="match_parent"
                    android:layout_height="wrap_content"
                    android:orientation="vertical"
                    android:paddingLeft="14dp"
                    android:paddingTop="8dp"
                    android:paddingRight="14dp"
                    android:paddingBottom="8dp">

                    <LinearLayout
                        android:layout_width="match_parent"
                        android:layout_height="wrap_content"
                        android:gravity="center_vertical"
                        android:orientation="horizontal">

                        <TextView
                            android:layout_width="0dp"
                            android:layout_height="wrap_content"
                            android:layout_weight="1"
                            android:text="@string/label_scroll_vertical_scale"
                            android:textColor="@color/text_primary"
                            android:textSize="13sp" />

                        <EditText
                            android:id="@+id/scrollYField"
                            android:layout_width="72dp"
                            android:layout_height="wrap_content"
                            android:background="@null"
                            android:gravity="end|center_vertical"
                            android:imeOptions="actionNext"
                            android:inputType="numberDecimal"
                            android:padding="0dp"
                            android:singleLine="true"
                            android:textColor="@color/text_primary"
                            android:textColorHint="@color/text_secondary"
                            android:textSize="13sp" />
                    </LinearLayout>

                    <TextView
                        android:id="@+id/scrollYError"
                        android:layout_width="wrap_content"
                        android:layout_height="wrap_content"
                        android:layout_gravity="end"
                        android:layout_marginTop="4dp"
                        android:textColor="@color/danger"
                        android:textSize="12sp"
                        android:visibility="gone" />
                </LinearLayout>

                <View
                    android:layout_width="match_parent"
                    android:layout_height="1dp"
                    android:layout_marginLeft="14dp"
                    android:layout_marginRight="14dp"
                    android:background="@color/divider" />

                <LinearLayout
                    android:layout_width="match_parent"
                    android:layout_height="wrap_content"
                    android:orientation="vertical"
                    android:paddingLeft="14dp"
                    android:paddingTop="8dp"
                    android:paddingRight="14dp"
                    android:paddingBottom="8dp">

                    <LinearLayout
                        android:layout_width="match_parent"
                        android:layout_height="wrap_content"
                        android:gravity="center_vertical"
                        android:orientation="horizontal">

                        <TextView
                            android:layout_width="0dp"
                            android:layout_height="wrap_content"
                            android:layout_weight="1"
                            android:text="@string/label_scroll_horizontal_scale"
                            android:textColor="@color/text_primary"
                            android:textSize="13sp" />

                        <EditText
                            android:id="@+id/scrollXField"
                            android:layout_width="72dp"
                            android:layout_height="wrap_content"
                            android:background="@null"
                            android:gravity="end|center_vertical"
                            android:imeOptions="actionDone"
                            android:inputType="numberDecimal"
                            android:padding="0dp"
                            android:singleLine="true"
                            android:textColor="@color/text_primary"
                            android:textColorHint="@color/text_secondary"
                            android:textSize="13sp" />
                    </LinearLayout>

                    <TextView
                        android:id="@+id/scrollXError"
                        android:layout_width="wrap_content"
                        android:layout_height="wrap_content"
                        android:layout_gravity="end"
                        android:layout_marginTop="4dp"
                        android:textColor="@color/danger"
                        android:textSize="12sp"
                        android:visibility="gone" />
                </LinearLayout>
            </LinearLayout>

            <TextView
                android:layout_width="wrap_content"
                android:layout_height="wrap_content"
                android:layout_marginStart="2dp"
                android:layout_marginTop="14dp"
                android:layout_marginBottom="6dp"
                android:text="@string/section_security_about"
                android:textColor="@color/text_secondary"
                android:textSize="11sp" />

            <LinearLayout
                android:layout_width="match_parent"
                android:layout_height="wrap_content"
                android:background="@drawable/bg_card"
                android:orientation="vertical">

                <LinearLayout
                    android:id="@+id/resetTrustRow"
                    android:layout_width="match_parent"
                    android:layout_height="48dp"
                    android:clickable="true"
                    android:focusable="true"
                    android:foreground="?android:attr/selectableItemBackground"
                    android:gravity="center_vertical"
                    android:orientation="horizontal"
                    android:paddingLeft="14dp"
                    android:paddingRight="14dp">

                    <TextView
                        android:layout_width="0dp"
                        android:layout_height="wrap_content"
                        android:layout_weight="1"
                        android:text="@string/action_reset_trust"
                        android:textColor="@color/danger"
                        android:textSize="13sp" />

                    <TextView
                        android:layout_width="wrap_content"
                        android:layout_height="wrap_content"
                        android:text="›"
                        android:textColor="@color/text_secondary"
                        android:textSize="18sp" />
                </LinearLayout>

                <View
                    android:layout_width="match_parent"
                    android:layout_height="1dp"
                    android:layout_marginLeft="14dp"
                    android:layout_marginRight="14dp"
                    android:background="@color/divider" />

                <LinearLayout
                    android:layout_width="match_parent"
                    android:layout_height="48dp"
                    android:gravity="center_vertical"
                    android:orientation="horizontal"
                    android:paddingLeft="14dp"
                    android:paddingRight="14dp">

                    <TextView
                        android:layout_width="0dp"
                        android:layout_height="wrap_content"
                        android:layout_weight="1"
                        android:text="@string/label_version"
                        android:textColor="@color/text_primary"
                        android:textSize="13sp" />

                    <TextView
                        android:id="@+id/versionText"
                        android:layout_width="wrap_content"
                        android:layout_height="wrap_content"
                        android:textColor="@color/text_secondary"
                        android:textSize="13sp" />
                </LinearLayout>
            </LinearLayout>

            <TextView
                android:layout_width="wrap_content"
                android:layout_height="wrap_content"
                android:layout_marginStart="2dp"
                android:layout_marginTop="12dp"
                android:text="@string/settings_hint"
                android:textColor="@color/text_secondary"
                android:textSize="11sp" />
        </LinearLayout>
    </ScrollView>
</FrameLayout>
```

- [ ] **Step 2: Replace `activity_main.xml`**

```xml
<?xml version="1.0" encoding="utf-8"?>
<FrameLayout xmlns:android="http://schemas.android.com/apk/res/android"
    android:id="@+id/root"
    android:layout_width="match_parent"
    android:layout_height="match_parent"
    android:background="@color/bg">

    <ScrollView
        android:id="@+id/scrollView"
        android:layout_width="match_parent"
        android:layout_height="match_parent"
        android:fillViewport="true">

        <LinearLayout
            android:id="@+id/content"
            android:layout_width="match_parent"
            android:layout_height="wrap_content"
            android:orientation="vertical"
            android:paddingLeft="16dp"
            android:paddingTop="12dp"
            android:paddingRight="16dp"
            android:paddingBottom="88dp">

            <LinearLayout
                android:layout_width="match_parent"
                android:layout_height="wrap_content"
                android:layout_marginBottom="16dp"
                android:gravity="center_vertical"
                android:orientation="horizontal">

                <LinearLayout
                    android:layout_width="0dp"
                    android:layout_height="wrap_content"
                    android:layout_weight="1"
                    android:orientation="vertical">

                    <TextView
                        android:layout_width="wrap_content"
                        android:layout_height="wrap_content"
                        android:text="@string/app_name"
                        android:textColor="@color/text_primary"
                        android:textSize="20sp"
                        android:textStyle="bold" />

                    <TextView
                        android:layout_width="wrap_content"
                        android:layout_height="wrap_content"
                        android:layout_marginTop="2dp"
                        android:text="@string/app_tagline"
                        android:textColor="@color/text_secondary"
                        android:textSize="12sp" />
                </LinearLayout>

                <FrameLayout
                    android:layout_width="36dp"
                    android:layout_height="36dp"
                    android:background="@drawable/bg_icon_block"
                    android:backgroundTint="@color/accent_soft">

                    <ImageView
                        android:layout_width="20dp"
                        android:layout_height="20dp"
                        android:layout_gravity="center"
                        android:contentDescription="@null"
                        android:importantForAccessibility="no"
                        android:src="@drawable/ic_mouse"
                        android:tint="@color/accent_text" />
                </FrameLayout>
            </LinearLayout>

            <LinearLayout
                android:id="@+id/statusCard"
                android:layout_width="match_parent"
                android:layout_height="wrap_content"
                android:layout_marginBottom="16dp"
                android:background="@drawable/bg_status_neutral"
                android:clipToOutline="true"
                android:orientation="vertical"
                android:padding="16dp">

                <LinearLayout
                    android:layout_width="match_parent"
                    android:layout_height="wrap_content"
                    android:layout_marginBottom="12dp"
                    android:gravity="center_vertical"
                    android:orientation="horizontal">

                    <View
                        android:id="@+id/statusDot"
                        android:layout_width="10dp"
                        android:layout_height="10dp"
                        android:background="@drawable/dot_state" />

                    <LinearLayout
                        android:layout_width="0dp"
                        android:layout_height="wrap_content"
                        android:layout_marginStart="8dp"
                        android:layout_weight="1"
                        android:orientation="vertical">

                        <TextView
                            android:id="@+id/statusTitle"
                            android:layout_width="wrap_content"
                            android:layout_height="wrap_content"
                            android:text="@string/action_connect"
                            android:textColor="@color/on_state_primary"
                            android:textSize="15sp"
                            android:textStyle="bold" />

                        <TextView
                            android:id="@+id/statusSubtitle"
                            android:layout_width="wrap_content"
                            android:layout_height="wrap_content"
                            android:layout_marginTop="2dp"
                            android:textColor="@color/on_state_secondary"
                            android:textSize="12sp" />
                    </LinearLayout>

                    <TextView
                        android:layout_width="wrap_content"
                        android:layout_height="wrap_content"
                        android:background="@drawable/bg_chip"
                        android:paddingLeft="8dp"
                        android:paddingTop="3dp"
                        android:paddingRight="8dp"
                        android:paddingBottom="3dp"
                        android:text="@string/label_tcp"
                        android:textColor="@color/on_state_primary"
                        android:textSize="10sp" />
                </LinearLayout>

                <TextView
                    android:id="@+id/connectButton"
                    android:layout_width="match_parent"
                    android:layout_height="44dp"
                    android:background="@drawable/bg_button_connect"
                    android:clickable="true"
                    android:clipToOutline="true"
                    android:focusable="true"
                    android:gravity="center"
                    android:text="@string/action_connect"
                    android:textColor="@color/button_connect_text"
                    android:textSize="14sp"
                    android:textStyle="bold" />
            </LinearLayout>

            <LinearLayout
                android:id="@+id/accessibilityCard"
                android:layout_width="match_parent"
                android:layout_height="wrap_content"
                android:background="@drawable/bg_card"
                android:clickable="true"
                android:clipToOutline="true"
                android:focusable="true"
                android:foreground="?android:attr/selectableItemBackground"
                android:gravity="center_vertical"
                android:orientation="horizontal"
                android:padding="12dp">

                <FrameLayout
                    android:id="@+id/accessibilityBadge"
                    android:layout_width="32dp"
                    android:layout_height="32dp"
                    android:background="@drawable/bg_icon_badge">

                    <ImageView
                        android:id="@+id/accessibilityIcon"
                        android:layout_width="18dp"
                        android:layout_height="18dp"
                        android:layout_gravity="center"
                        android:contentDescription="@null"
                        android:importantForAccessibility="no"
                        android:src="@drawable/ic_check" />
                </FrameLayout>

                <LinearLayout
                    android:layout_width="0dp"
                    android:layout_height="wrap_content"
                    android:layout_marginStart="10dp"
                    android:layout_weight="1"
                    android:orientation="vertical">

                    <TextView
                        android:layout_width="wrap_content"
                        android:layout_height="wrap_content"
                        android:text="@string/accessibility_title"
                        android:textColor="@color/text_primary"
                        android:textSize="13sp"
                        android:textStyle="bold" />

                    <TextView
                        android:id="@+id/accessibilitySubtitle"
                        android:layout_width="wrap_content"
                        android:layout_height="wrap_content"
                        android:layout_marginTop="2dp"
                        android:text="@string/accessibility_disabled"
                        android:textSize="11sp" />
                </LinearLayout>

                <TextView
                    android:layout_width="wrap_content"
                    android:layout_height="wrap_content"
                    android:text="›"
                    android:textColor="@color/text_secondary"
                    android:textSize="18sp" />
            </LinearLayout>

            <TextView
                android:id="@+id/resetButton"
                android:layout_width="match_parent"
                android:layout_height="44dp"
                android:layout_marginTop="14dp"
                android:background="@drawable/bg_button_reset"
                android:clickable="true"
                android:clipToOutline="true"
                android:focusable="true"
                android:gravity="center"
                android:text="@string/action_reset_trust"
                android:textColor="@color/danger"
                android:textSize="13sp"
                android:textStyle="bold"
                android:visibility="gone" />

            <TextView
                android:id="@+id/statusDetail"
                android:layout_width="wrap_content"
                android:layout_height="wrap_content"
                android:layout_marginStart="2dp"
                android:layout_marginTop="14dp"
                android:fontFamily="monospace"
                android:textColor="@color/text_secondary"
                android:textIsSelectable="true"
                android:textSize="11sp" />
        </LinearLayout>
    </ScrollView>

    <ImageButton
        android:id="@+id/settingsButton"
        android:layout_width="48dp"
        android:layout_height="48dp"
        android:layout_gravity="bottom|end"
        android:layout_marginEnd="20dp"
        android:layout_marginBottom="20dp"
        android:background="@drawable/bg_gear_button"
        android:contentDescription="@string/settings_title"
        android:elevation="4dp"
        android:scaleType="centerInside"
        android:src="@drawable/ic_tune"
        android:tint="@color/on_state_primary" />
</FrameLayout>
```

- [ ] **Step 3: Verify resources compile**

Run:
```bash
cd android && JAVA_HOME="C:/Users/alex/.jdks/jbr-17.0.14" ANDROID_HOME="C:/Users/alex/AppData/Local/Android/Sdk" ./gradlew :app:processDebugResources --offline
```
Expected: `BUILD SUCCESSFUL`。

- [ ] **Step 4: Commit**

```bash
git add android/app/src/main/res/layout/sheet_settings.xml android/app/src/main/res/layout/activity_main.xml
git commit -m "feat(android): add settings sheet layout and update main layout"
```

---

### Task 5: Kotlin 实现：`SettingsSheet`、`MainActivity`、`ForegroundService`、`MobileBackendImpl`

**Files:**
- Create: `android/app/src/main/java/com/lanmouse/SettingsSheet.kt`
- Modify: `android/app/src/main/java/com/lanmouse/MainActivity.kt`
- Modify: `android/app/src/main/java/com/lanmouse/ForegroundService.kt`
- Modify: `android/app/src/main/java/com/lanmouse/MobileBackendImpl.kt`

- [ ] **Step 1: Create `SettingsSheet.kt`**

```kotlin
package com.lanmouse

import android.app.Activity
import android.app.AlertDialog
import android.app.Dialog
import android.content.Context
import android.os.Build
import android.text.Editable
import android.text.TextWatcher
import android.view.Gravity
import android.view.KeyEvent
import android.view.View
import android.view.WindowInsets
import android.view.WindowManager
import android.view.inputmethod.EditorInfo
import android.view.inputmethod.InputMethodManager
import android.widget.EditText
import android.widget.ScrollView
import android.widget.Switch
import android.widget.TextView

class SettingsSheet(
    private val activity: Activity,
    private val settings: AppSettings,
    private val initialErrors: InputErrors,
    private val onSaved: (AppSettings) -> Unit,
    private val onResetTrust: () -> Unit,
) {
    private lateinit var dialog: Dialog
    private lateinit var root: View
    private lateinit var sheetScroll: ScrollView
    private lateinit var hostField: EditText
    private lateinit var portField: EditText
    private lateinit var nameField: EditText
    private lateinit var hostError: TextView
    private lateinit var portError: TextView
    private lateinit var quicSwitch: Switch
    private lateinit var clipboardSwitch: Switch
    private lateinit var invertYSwitch: Switch
    private lateinit var invertXSwitch: Switch
    private lateinit var scrollYField: EditText
    private lateinit var scrollXField: EditText
    private lateinit var scrollYError: TextView
    private lateinit var scrollXError: TextView

    fun show() {
        dialog = Dialog(activity, R.style.Theme_LanMouse_Sheet)
        dialog.setContentView(R.layout.sheet_settings)
        dialog.setCanceledOnTouchOutside(false)
        bindViews()
        restoreValues()
        bindListeners()
        dialog.show()
        val window = dialog.window
        if (window != null) {
            window.setLayout(
                WindowManager.LayoutParams.MATCH_PARENT,
                WindowManager.LayoutParams.MATCH_PARENT
            )
            window.setGravity(Gravity.BOTTOM)
            window.setSoftInputMode(WindowManager.LayoutParams.SOFT_INPUT_ADJUST_RESIZE)
            if (Build.VERSION.SDK_INT >= 30) {
                window.setDecorFitsSystemWindows(false)
                root.setOnApplyWindowInsetsListener { v, insets ->
                    val bars = insets.getInsets(
                        WindowInsets.Type.systemBars() or WindowInsets.Type.ime()
                    )
                    v.setPadding(bars.left, bars.top, bars.right, bars.bottom)
                    insets
                }
            }
        }
        if (initialErrors.hasErrors) {
            showConnectionErrors(initialErrors)
            sheetScroll.post { sheetScroll.smoothScrollTo(0, 0) }
        }
    }

    private fun bindViews() {
        root = dialog.findViewById(R.id.sheetRoot)
        sheetScroll = dialog.findViewById(R.id.sheetScroll)
        hostField = dialog.findViewById(R.id.hostField)
        portField = dialog.findViewById(R.id.portField)
        nameField = dialog.findViewById(R.id.nameField)
        hostError = dialog.findViewById(R.id.hostError)
        portError = dialog.findViewById(R.id.portError)
        quicSwitch = dialog.findViewById(R.id.quicSwitch)
        clipboardSwitch = dialog.findViewById(R.id.clipboardSwitch)
        invertYSwitch = dialog.findViewById(R.id.invertYSwitch)
        invertXSwitch = dialog.findViewById(R.id.invertXSwitch)
        scrollYField = dialog.findViewById(R.id.scrollYField)
        scrollXField = dialog.findViewById(R.id.scrollXField)
        scrollYError = dialog.findViewById(R.id.scrollYError)
        scrollXError = dialog.findViewById(R.id.scrollXError)
        dialog.findViewById<TextView>(R.id.versionText).text =
            activity.getString(R.string.version_format, versionName())
    }

    private fun restoreValues() {
        hostField.setText(settings.host)
        portField.setText(settings.port)
        nameField.setText(settings.name)
        quicSwitch.isChecked = settings.quic
        clipboardSwitch.isChecked = settings.clipboard
        invertYSwitch.isChecked = settings.invertY
        invertXSwitch.isChecked = settings.invertX
        scrollYField.setText(formatScrollScale(settings.scrollY))
        scrollXField.setText(formatScrollScale(settings.scrollX))
    }

    private fun bindListeners() {
        dialog.findViewById<View>(R.id.doneButton).setOnClickListener { close() }
        root.setOnClickListener { close() }
        dialog.findViewById<View>(R.id.resetTrustRow).setOnClickListener {
            confirmResetTrust()
        }
        dialog.setOnKeyListener { _, keyCode, event ->
            if (keyCode == KeyEvent.KEYCODE_BACK && event.action == KeyEvent.ACTION_UP) {
                close()
                true
            } else {
                false
            }
        }
        hostField.setOnEditorActionListener { _, actionId, _ ->
            if (actionId == EditorInfo.IME_ACTION_NEXT) {
                portField.requestFocus()
                true
            } else {
                false
            }
        }
        portField.setOnEditorActionListener { _, actionId, _ ->
            if (actionId == EditorInfo.IME_ACTION_NEXT) {
                nameField.requestFocus()
                true
            } else {
                false
            }
        }
        nameField.setOnEditorActionListener { _, actionId, _ ->
            if (actionId == EditorInfo.IME_ACTION_DONE) {
                hideKeyboard()
                true
            } else {
                false
            }
        }
        scrollYField.setOnEditorActionListener { _, actionId, _ ->
            if (actionId == EditorInfo.IME_ACTION_NEXT) {
                scrollXField.requestFocus()
                true
            } else {
                false
            }
        }
        scrollXField.setOnEditorActionListener { _, actionId, _ ->
            if (actionId == EditorInfo.IME_ACTION_DONE) {
                hideKeyboard()
                true
            } else {
                false
            }
        }
        hostField.addTextChangedListener(watcher { hostError.visibility = View.GONE })
        portField.addTextChangedListener(watcher { portError.visibility = View.GONE })
        scrollYField.addTextChangedListener(watcher { scrollYError.visibility = View.GONE })
        scrollXField.addTextChangedListener(watcher { scrollXError.visibility = View.GONE })
    }

    private fun watcher(clear: () -> Unit) = object : TextWatcher {
        override fun beforeTextChanged(s: CharSequence?, start: Int, count: Int, after: Int) {}
        override fun onTextChanged(s: CharSequence?, start: Int, before: Int, count: Int) {}
        override fun afterTextChanged(s: Editable?) = clear()
    }

    private fun showConnectionErrors(errors: InputErrors) {
        hostError.text = errors.host ?: ""
        hostError.visibility = if (errors.host != null) View.VISIBLE else View.GONE
        portError.text = errors.port ?: ""
        portError.visibility = if (errors.port != null) View.VISIBLE else View.GONE
    }

    private fun close() {
        val scrollX = validateScrollScale(scrollXField.text.toString())
        val scrollY = validateScrollScale(scrollYField.text.toString())
        val errorText = activity.getString(R.string.scroll_scale_error)
        scrollXError.text = errorText
        scrollYError.text = errorText
        scrollXError.visibility = if (scrollX == null) View.VISIBLE else View.GONE
        scrollYError.visibility = if (scrollY == null) View.VISIBLE else View.GONE
        if (scrollX == null || scrollY == null) return
        val updated = AppSettings(
            host = hostField.text.toString().trim(),
            port = portField.text.toString().trim(),
            name = nameField.text.toString().trim().ifBlank { "Android" },
            quic = quicSwitch.isChecked,
            clipboard = clipboardSwitch.isChecked,
            invertX = invertXSwitch.isChecked,
            invertY = invertYSwitch.isChecked,
            scrollX = scrollX,
            scrollY = scrollY,
        )
        onSaved(updated)
        dialog.dismiss()
    }

    private fun confirmResetTrust() {
        AlertDialog.Builder(activity)
            .setTitle(R.string.action_reset_trust)
            .setMessage(R.string.reset_trust_confirm)
            .setNegativeButton(android.R.string.cancel, null)
            .setPositiveButton(R.string.action_reset_trust) { _, _ ->
                dialog.dismiss()
                onResetTrust()
            }
            .show()
    }

    private fun hideKeyboard() {
        val imm = activity.getSystemService(Context.INPUT_METHOD_SERVICE) as InputMethodManager
        imm.hideSoftInputFromWindow(nameField.windowToken, 0)
    }

    private fun versionName(): String {
        return try {
            val info = activity.packageManager.getPackageInfo(activity.packageName, 0)
            info.versionName ?: "?"
        } catch (e: Exception) {
            "?"
        }
    }
}
```

- [ ] **Step 2: Replace `MainActivity.kt`**

```kotlin
package com.lanmouse

import android.Manifest
import android.app.Activity
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.content.pm.PackageManager
import android.content.res.ColorStateList
import android.os.Build
import android.os.Bundle
import android.provider.Settings
import android.view.View
import android.view.WindowInsets
import android.widget.FrameLayout
import android.widget.ImageButton
import android.widget.ImageView
import android.widget.LinearLayout
import android.widget.ScrollView
import android.widget.TextView

class MainActivity : Activity() {
    private lateinit var root: FrameLayout
    private lateinit var scrollView: ScrollView
    private lateinit var settingsButton: ImageButton
    private lateinit var statusCard: LinearLayout
    private lateinit var statusDot: View
    private lateinit var statusTitle: TextView
    private lateinit var statusSubtitle: TextView
    private lateinit var connectButton: TextView
    private lateinit var resetButton: TextView
    private lateinit var accessibilityCard: LinearLayout
    private lateinit var accessibilityBadge: View
    private lateinit var accessibilityIcon: ImageView
    private lateinit var accessibilitySubtitle: TextView
    private lateinit var statusDetail: TextView
    private var settings = AppSettings()
    private var state = "stopped"
    private var detail = ""
    private var accessibilityMessage: String? = null

    private val receiver = object : BroadcastReceiver() {
        override fun onReceive(context: Context?, intent: Intent?) {
            state = intent?.getStringExtra("state") ?: "stopped"
            detail = intent?.getStringExtra("detail") ?: ""
            render()
        }
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        setContentView(R.layout.activity_main)
        bindViews()
        if (Build.VERSION.SDK_INT >= 30) {
            window.setDecorFitsSystemWindows(false)
            root.setOnApplyWindowInsetsListener { v, insets ->
                val bars = insets.getInsets(WindowInsets.Type.systemBars())
                v.setPadding(bars.left, bars.top, bars.right, bars.bottom)
                insets
            }
        }
        settings = loadSettings()
        bindListeners()
        if (Build.VERSION.SDK_INT >= 33 &&
            checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED
        ) {
            requestPermissions(arrayOf(Manifest.permission.POST_NOTIFICATIONS), 1)
        }
        render()
    }

    private fun bindViews() {
        root = findViewById(R.id.root)
        scrollView = findViewById(R.id.scrollView)
        settingsButton = findViewById(R.id.settingsButton)
        statusCard = findViewById(R.id.statusCard)
        statusDot = findViewById(R.id.statusDot)
        statusTitle = findViewById(R.id.statusTitle)
        statusSubtitle = findViewById(R.id.statusSubtitle)
        connectButton = findViewById(R.id.connectButton)
        resetButton = findViewById(R.id.resetButton)
        accessibilityCard = findViewById(R.id.accessibilityCard)
        accessibilityBadge = findViewById(R.id.accessibilityBadge)
        accessibilityIcon = findViewById(R.id.accessibilityIcon)
        accessibilitySubtitle = findViewById(R.id.accessibilitySubtitle)
        statusDetail = findViewById(R.id.statusDetail)
    }

    private fun loadSettings(): AppSettings {
        val p = getSharedPreferences("lanmouse", MODE_PRIVATE)
        return AppSettings(
            host = p.getString("host", "") ?: "",
            port = p.getString("port", "24800") ?: "24800",
            name = p.getString("name", "Android") ?: "Android",
            quic = p.getBoolean("quic", true),
            clipboard = p.getBoolean("clipboard", true),
            invertX = p.getBoolean("invert_x", false),
            invertY = p.getBoolean("invert_y", false),
            scrollX = clampScrollScale(p.getFloat("scroll_x", 1f).toDouble()),
            scrollY = clampScrollScale(p.getFloat("scroll_y", 1f).toDouble()),
        )
    }

    private fun saveSettings(updated: AppSettings) {
        settings = updated
        getSharedPreferences("lanmouse", MODE_PRIVATE).edit()
            .putString("host", updated.host)
            .putString("port", updated.port)
            .putString("name", updated.name)
            .putBoolean("quic", updated.quic)
            .putBoolean("clipboard", updated.clipboard)
            .putBoolean("invert_x", updated.invertX)
            .putBoolean("invert_y", updated.invertY)
            .putFloat("scroll_x", updated.scrollX.toFloat())
            .putFloat("scroll_y", updated.scrollY.toFloat())
            .apply()
    }

    private fun bindListeners() {
        connectButton.setOnClickListener { onPrimaryClick() }
        resetButton.setOnClickListener { resetTrust() }
        settingsButton.setOnClickListener { openSettings() }
        accessibilityCard.setOnClickListener {
            startActivity(Intent(Settings.ACTION_ACCESSIBILITY_SETTINGS))
        }
    }

    private fun openSettings(initialErrors: InputErrors = InputErrors()) {
        SettingsSheet(
            activity = this,
            settings = settings,
            initialErrors = initialErrors,
            onSaved = { updated -> saveSettings(updated) },
            onResetTrust = { resetTrust() },
        ).show()
    }

    private fun onPrimaryClick() {
        if (statusVisual(state).active) {
            stopSession()
            return
        }
        val errors = validateInput(settings.host, settings.port)
        if (errors.hasErrors) {
            openSettings(errors)
            return
        }
        if (!MouseAccessibilityService.isEnabled(this)) {
            val message = getString(R.string.accessibility_required)
            accessibilityMessage = message
            detail = message
            render()
            scrollView.post { scrollView.smoothScrollTo(0, accessibilityCard.top) }
            return
        }
        startSession()
    }

    private fun startSession() {
        val host = settings.host
        val port = settings.port.toIntOrNull() ?: 24800
        val name = settings.name.ifBlank { "Android" }
        val i = Intent(this, ForegroundService::class.java).apply {
            action = ForegroundService.ACTION_START
            putExtra("host", host)
            putExtra("port", port)
            putExtra("name", name)
            putExtra("quic", settings.quic)
            putExtra("clipboard", settings.clipboard)
            putExtra("scroll_x", settings.scrollX)
            putExtra("scroll_y", settings.scrollY)
            putExtra("invert_x", settings.invertX)
            putExtra("invert_y", settings.invertY)
        }
        if (Build.VERSION.SDK_INT >= 26) startForegroundService(i) else startService(i)
    }

    private fun stopSession() {
        val i = Intent(this, ForegroundService::class.java).apply {
            action = ForegroundService.ACTION_STOP
        }
        startService(i)
        state = "stopped"
        detail = ""
        render()
    }

    private fun resetTrust() {
        val i = Intent(this, ForegroundService::class.java).apply {
            action = ForegroundService.ACTION_RESET_TRUST
        }
        startService(i)
        state = "stopped"
        detail = "trust reset"
        render()
    }

    private fun render() {
        val enabled = MouseAccessibilityService.isEnabled(this)
        val visual = statusVisual(state)

        statusCard.setBackgroundResource(statusBackground(visual.category))
        statusDot.backgroundTintList =
            ColorStateList.valueOf(getColor(dotColor(visual.category)))
        statusTitle.text = visual.title
        statusSubtitle.text = if (detail.isNotBlank()) detail else visual.defaultSubtitle

        connectButton.text = getString(
            if (visual.active) R.string.action_disconnect else R.string.action_connect
        )
        connectButton.setBackgroundResource(
            if (visual.active) R.drawable.bg_button_disconnect else R.drawable.bg_button_connect
        )
        connectButton.setTextColor(
            getColor(
                if (visual.active) R.color.button_disconnect_text else R.color.button_connect_text
            )
        )
        resetButton.visibility =
            if (state == "fingerprint_changed") View.VISIBLE else View.GONE

        if (enabled) {
            accessibilityMessage = null
            accessibilityBadge.backgroundTintList =
                ColorStateList.valueOf(getColor(R.color.accent_soft))
            accessibilityIcon.setImageResource(R.drawable.ic_check)
            accessibilityIcon.imageTintList =
                ColorStateList.valueOf(getColor(R.color.accent_text))
            accessibilitySubtitle.text = getString(R.string.accessibility_enabled)
            accessibilitySubtitle.setTextColor(getColor(R.color.accent_text))
        } else {
            val message = accessibilityMessage
            accessibilityBadge.backgroundTintList =
                ColorStateList.valueOf(getColor(R.color.warn_soft))
            accessibilityIcon.setImageResource(R.drawable.ic_alert)
            accessibilityIcon.imageTintList =
                ColorStateList.valueOf(getColor(if (message != null) R.color.danger else R.color.warn))
            accessibilitySubtitle.text = message ?: getString(R.string.accessibility_disabled)
            accessibilitySubtitle.setTextColor(
                getColor(if (message != null) R.color.danger else R.color.warn)
            )
        }

        statusDetail.text = buildString {
            append(getString(R.string.status_detail_format, state))
            if (detail.isNotBlank()) append(" · ").append(detail)
        }
    }

    private fun statusBackground(category: VisualCategory): Int = when (category) {
        VisualCategory.NEUTRAL -> R.drawable.bg_status_neutral
        VisualCategory.WARN -> R.drawable.bg_status_warn
        VisualCategory.OK -> R.drawable.bg_status_ok
        VisualCategory.DANGER -> R.drawable.bg_status_danger
    }

    private fun dotColor(category: VisualCategory): Int = when (category) {
        VisualCategory.NEUTRAL -> R.color.dot_neutral
        VisualCategory.WARN -> R.color.dot_warn
        VisualCategory.OK -> R.color.dot_ok
        VisualCategory.DANGER -> R.color.dot_danger
    }

    override fun onResume() {
        super.onResume()
        ClipboardBridge.setAppForeground(true)
        if (MouseAccessibilityService.isEnabled(this) &&
            detail == getString(R.string.accessibility_required)
        ) {
            detail = ""
        }
        render()
    }

    override fun onPause() {
        ClipboardBridge.setAppForeground(false)
        super.onPause()
    }

    override fun onStart() {
        super.onStart()
        val filter = IntentFilter(ForegroundService.ACTION_STATUS)
        if (Build.VERSION.SDK_INT >= 33) {
            registerReceiver(receiver, filter, Context.RECEIVER_NOT_EXPORTED)
        } else {
            registerReceiver(receiver, filter)
        }
        val (currentState, currentDetail) = ForegroundService.currentStatus()
        state = currentState
        detail = currentDetail
        render()
    }

    override fun onStop() {
        super.onStop()
        unregisterReceiver(receiver)
    }
}
```

- [ ] **Step 3: Update `ForegroundService.kt`**

把 `startSession` 替换为：

```kotlin
    private fun startSession(intent: Intent) {
        stopSession()
        val host = intent.getStringExtra("host") ?: return
        val port = intent.getIntExtra("port", 24800)
        val name = intent.getStringExtra("name") ?: "Android"
        val quic = intent.getBooleanExtra("quic", true)
        val clipboard = intent.getBooleanExtra("clipboard", true)
        val scrollX = intent.getDoubleExtra("scroll_x", 1.0)
        val scrollY = intent.getDoubleExtra("scroll_y", 1.0)
        val invertX = intent.getBooleanExtra("invert_x", false)
        val invertY = intent.getBooleanExtra("invert_y", false)
        val b = MobileBackendImpl(applicationContext, clipboard)
        val s = Mobile.newSession(b)
        s.setOptions(quic, scrollX, scrollY, invertX, invertY)
        s.setStatusListener(this)
        session = s
        bridge = b
        Thread {
            val err = s.start(host, port.toLong(), name, filesDir.absolutePath)
            if (err.isNotEmpty()) onStatus("stopped", err)
        }.start()
    }
```

- [ ] **Step 4: Update `MobileBackendImpl.kt`**

类声明改为：

```kotlin
class MobileBackendImpl(
    private val context: Context,
    private val clipboardEnabled: Boolean = true,
) : Bridge {
```

`clipboard` 方法改为：

```kotlin
    override fun clipboard(format: Long): ByteArray? {
        if (!clipboardEnabled || format != 0L) return null
        val text = ClipboardBridge.readText() ?: return null
        val data = text.toByteArray(Charsets.UTF_8)
        return if (data.size > maxClipboard) null else data
    }
```

`setClipboard` 方法改为：

```kotlin
    override fun setClipboard(format: Long, data: ByteArray?) {
        if (!clipboardEnabled || format != 0L || data == null || data.size > maxClipboard) return
        val text = String(data, Charsets.UTF_8)
        onMain { ClipboardBridge.setText(text) }
    }
```

- [ ] **Step 5: Run unit tests and build debug APK**

Run:
```bash
cd android && JAVA_HOME="C:/Users/alex/.jdks/jbr-17.0.14" ANDROID_HOME="C:/Users/alex/AppData/Local/Android/Sdk" ./gradlew :app:testDebugUnitTest :app:assembleDebug --offline
```
Expected: `BUILD SUCCESSFUL`，生成 `android/app/build/outputs/apk/debug/app-debug.apk`。

若出现 `SettingsSheet` 或 `setOptions` 编译错误，检查 `mobile.aar` 是否已在 Task 1 重新生成以及视图 ID 是否与布局一致。

- [ ] **Step 6: Commit**

```bash
git add android/app/src/main/java/com/lanmouse/SettingsSheet.kt \
        android/app/src/main/java/com/lanmouse/MainActivity.kt \
        android/app/src/main/java/com/lanmouse/ForegroundService.kt \
        android/app/src/main/java/com/lanmouse/MobileBackendImpl.kt
git commit -m "feat(android): add settings sheet with connection, input and clipboard options"
```

---

### Task 6: 最终验证、部署到 15 Ultra 与记录

**Files:**
- Verify: `android/app/build/outputs/apk/debug/app-debug.apk`
- Modify: `TODO.md`

- [ ] **Step 1: Run full verification**

```bash
go test ./...
cd android && JAVA_HOME="C:/Users/alex/.jdks/jbr-17.0.14" ANDROID_HOME="C:/Users/alex/AppData/Local/Android/Sdk" ./gradlew :app:testDebugUnitTest :app:assembleDebug --offline
```
Expected: Go 与 Android 测试全部通过，APK 生成。

- [ ] **Step 2: Install on 15 Ultra**

```bash
ADB="/c/Users/alex/AppData/Local/Android/Sdk/platform-tools/adb.exe"
"$ADB" -s f1e3bd9b install -r android/app/build/outputs/apk/debug/app-debug.apk
```
注意：当前设备已安装 versionCode 18；若 debug APK 默认 versionCode 为 1 导致降级失败，则先按 `-PlanmouseVersionCode=19` 重新打包再安装。

- [ ] **Step 3: 人工检查清单（真机）**

1. 主页右下角滑块按钮显示正常、避开手势条，深浅色协调；
2. 点开设置弹层：滑入动画、圆角顶部、遮罩正常；点「完成」/遮罩/返回可关闭；
3. 滚轮缩放填 `0` 或 `99` 点「完成」：行下显示错误且弹层不关闭；改回合法值后可关闭；
4. 修改地址/端口/名称后关闭弹层，主页点「连接」使用新值；地址为空点连接自动打开弹层并显示错误；
5. 关闭 QUIC 后连接正常（走 TCP）；滚轮缩放/反转在连接后生效；关闭剪贴板同步后双向不同步；
6. 重置信任弹确认框，确认后停止会话并清除指纹；
7. 版本行显示 versionName；系统切换深色后主页与弹层配色一致。

- [ ] **Step 4: Update TODO and commit**

在 `TODO.md` 更新设置页任务勾选状态，提交：

```bash
git add TODO.md
git commit -m "chore: mark android settings sheet tasks complete"
```

---

## Self-Review

- **Spec coverage:** 入口与主页调整（Task 4/5）、底部弹层与配置项（Task 3/4/5）、持久化与模型校验（Task 2/5）、Go SetOptions 与 QUIC/滚轮传递（Task 1）、剪贴板开关（Task 5）、重置信任与版本（Task 4/5）、测试与部署（Task 6）均有对应任务。
- **Placeholder scan:** 无 TBD/TODO/未给出代码的步骤；所有文件内容、XML、Kotlin、Go、命令完整。
- **Type consistency:** `AppSettings`、`validateScrollScale`、`clampScrollScale`、`formatScrollScale` 在 Task 2 定义并在 Task 5 使用；`SetOptions` 参数顺序 `(quic, scrollX, scrollY, invertX, invertY)` 在 Go 定义、Kotlin `ForegroundService` 调用、Intent extra 保持一致；布局 ID 与 `SettingsSheet.bindViews()`、`MainActivity.bindViews()` 一致；资源名称与引用一致。
