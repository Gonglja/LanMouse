# Android UI Redesign Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 按「状态优先 · 翠绿」方向重做 Android 客户端单页 UI，支持浅/深色跟随系统，并加入状态映射、内联校验与无障碍引导。

**Architecture:** 纯 Android Framework View 体系（无 AndroidX / Material 依赖）。纯 Kotlin 的 `UiModel.kt` 负责状态到视觉的映射与输入校验（JVM 可测）；`MainActivity.kt` 只负责视图绑定、渲染与事件；颜色/主题/drawable/布局全部收进 `res/` 资源，`values-night` 负责深色。

**Tech Stack:** Kotlin、Android SDK（minSdk 26 / compileSdk 35）、XML layout、shape/vector drawable、JUnit 4、Gradle。

**Build environment used by commands below:**
- `JAVA_HOME=C:/Users/alex/.jdks/jbr-17.0.14`
- `ANDROID_HOME=C:/Users/alex/AppData/Local/Android/Sdk`
- 若 Gradle 报依赖缺失，去掉 `--offline` 重试。

---

### Task 1: 纯逻辑 `UiModel.kt` 与单元测试

**Files:**
- Create: `android/app/src/main/java/com/lanmouse/UiModel.kt`
- Test: `android/app/src/test/java/com/lanmouse/UiModelTest.kt`

- [ ] **Step 1: Write the failing test**

创建 `android/app/src/test/java/com/lanmouse/UiModelTest.kt`：

```kotlin
package com.lanmouse

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class UiModelTest {
    @Test fun stoppedIsNeutralInactive() {
        val v = statusVisual("stopped")
        assertEquals(VisualCategory.NEUTRAL, v.category)
        assertEquals("未连接", v.title)
        assertEquals("输入 PC 地址开始连接", v.defaultSubtitle)
        assertFalse(v.active)
    }

    @Test fun activeStatesMapToExpectedCategories() {
        assertVisual("connecting", VisualCategory.WARN, "连接中…", true)
        assertVisual("connected", VisualCategory.OK, "已连接", true)
        assertVisual("waiting_peer", VisualCategory.WARN, "等待对端", true)
        assertVisual("reconnecting", VisualCategory.WARN, "重连中…", true)
        assertVisual("rejected", VisualCategory.DANGER, "连接被拒绝", true)
    }

    @Test fun fingerprintChangedIsDangerButNotActive() {
        val v = statusVisual("fingerprint_changed")
        assertEquals(VisualCategory.DANGER, v.category)
        assertEquals("安全指纹已变更", v.title)
        assertFalse(v.active)
    }

    @Test fun unknownStateFallsBackToNeutral() {
        val v = statusVisual("weird")
        assertEquals(VisualCategory.NEUTRAL, v.category)
        assertEquals("未连接", v.title)
        assertFalse(v.active)
    }

    @Test fun blankHostReportsHostError() {
        val errors = validateInput("   ", "24800")
        assertEquals("请输入 PC 地址", errors.host)
        assertNull(errors.port)
        assertTrue(errors.hasErrors)
    }

    @Test fun portBoundaries() {
        assertNull(validateInput("1.2.3.4", "1").port)
        assertNull(validateInput("1.2.3.4", "65535").port)
        assertNull(validateInput("1.2.3.4", " 24800 ").port)
        assertEquals("端口需为 1–65535", validateInput("1.2.3.4", "0").port)
        assertEquals("端口需为 1–65535", validateInput("1.2.3.4", "65536").port)
        assertEquals("端口需为 1–65535", validateInput("1.2.3.4", "abc").port)
        assertEquals("端口需为 1–65535", validateInput("1.2.3.4", "").port)
    }

    @Test fun validInputHasErrorsFalse() {
        val errors = validateInput("192.168.1.10", "24800")
        assertFalse(errors.hasErrors)
        assertNull(errors.host)
        assertNull(errors.port)
    }

    private fun assertVisual(state: String, category: VisualCategory, title: String, active: Boolean) {
        val v = statusVisual(state)
        assertEquals(category, v.category)
        assertEquals(title, v.title)
        assertEquals(active, v.active)
    }
}
```

- [ ] **Step 2: Run test to verify it fails**

Run:
```bash
cd android && JAVA_HOME="C:/Users/alex/.jdks/jbr-17.0.14" ANDROID_HOME="C:/Users/alex/AppData/Local/Android/Sdk" ./gradlew :app:testDebugUnitTest --offline
```
Expected: 编译失败，报 `Unresolved reference: statusVisual` / `validateInput`。

- [ ] **Step 3: Write minimal implementation**

创建 `android/app/src/main/java/com/lanmouse/UiModel.kt`：

```kotlin
package com.lanmouse

enum class VisualCategory { NEUTRAL, WARN, OK, DANGER }

data class StatusVisual(
    val category: VisualCategory,
    val title: String,
    val defaultSubtitle: String,
    val active: Boolean,
)

fun statusVisual(state: String): StatusVisual = when (state) {
    "connecting" -> StatusVisual(VisualCategory.WARN, "连接中…", "正在连接 PC 服务端", true)
    "connected" -> StatusVisual(VisualCategory.OK, "已连接", "正在同步键鼠与剪贴板", true)
    "waiting_peer" -> StatusVisual(VisualCategory.WARN, "等待对端", "等待 PC 端接受连接", true)
    "reconnecting" -> StatusVisual(VisualCategory.WARN, "重连中…", "正在尝试重新连接", true)
    "rejected" -> StatusVisual(VisualCategory.DANGER, "连接被拒绝", "对端拒绝了本次连接", true)
    "fingerprint_changed" -> StatusVisual(VisualCategory.DANGER, "安全指纹已变更", "请在确认后重置信任并重新连接", false)
    else -> StatusVisual(VisualCategory.NEUTRAL, "未连接", "输入 PC 地址开始连接", false)
}

data class InputErrors(val host: String? = null, val port: String? = null) {
    val hasErrors: Boolean get() = host != null || port != null
}

fun validateInput(host: String, portText: String): InputErrors {
    val hostError = if (host.trim().isEmpty()) "请输入 PC 地址" else null
    val port = portText.trim().toIntOrNull()
    val portError = if (port == null || port !in 1..65535) "端口需为 1–65535" else null
    return InputErrors(host = hostError, port = portError)
}
```

- [ ] **Step 4: Run test to verify it passes**

Run:
```bash
cd android && JAVA_HOME="C:/Users/alex/.jdks/jbr-17.0.14" ANDROID_HOME="C:/Users/alex/AppData/Local/Android/Sdk" ./gradlew :app:testDebugUnitTest --offline
```
Expected: `BUILD SUCCESSFUL`，`UiModelTest` 全部通过。

- [ ] **Step 5: Commit**

```bash
git add android/app/src/main/java/com/lanmouse/UiModel.kt android/app/src/test/java/com/lanmouse/UiModelTest.kt
git commit -m "feat(android): add UI status model and input validation"
```

---

### Task 2: 颜色、主题、字符串与 drawable 资源

**Files:**
- Create: `android/app/src/main/res/values/colors.xml`
- Create: `android/app/src/main/res/values-night/colors.xml`
- Create: `android/app/src/main/res/values/themes.xml`
- Create: `android/app/src/main/res/values-night/themes.xml`
- Create: `android/app/src/main/res/values/strings.xml`
- Create: `android/app/src/main/res/drawable/bg_card.xml`
- Create: `android/app/src/main/res/drawable/bg_status_neutral.xml`
- Create: `android/app/src/main/res/drawable/bg_status_warn.xml`
- Create: `android/app/src/main/res/drawable/bg_status_ok.xml`
- Create: `android/app/src/main/res/drawable/bg_status_danger.xml`
- Create: `android/app/src/main/res/drawable/bg_chip.xml`
- Create: `android/app/src/main/res/drawable/bg_button_connect.xml`
- Create: `android/app/src/main/res/drawable/bg_button_disconnect.xml`
- Create: `android/app/src/main/res/drawable/bg_button_reset.xml`
- Create: `android/app/src/main/res/drawable/bg_icon_badge.xml`
- Create: `android/app/src/main/res/drawable/bg_icon_block.xml`
- Create: `android/app/src/main/res/drawable/dot_state.xml`
- Create: `android/app/src/main/res/drawable/ic_mouse.xml`
- Create: `android/app/src/main/res/drawable/ic_check.xml`
- Create: `android/app/src/main/res/drawable/ic_alert.xml`
- Compare: `docs/superpowers/specs/2026-12-15-android-ui-redesign-design.md` 的「视觉规范」表

- [ ] **Step 1: Write `values/colors.xml`**

```xml
<?xml version="1.0" encoding="utf-8"?>
<resources>
    <color name="bg">#F3F5F4</color>
    <color name="card">#FFFFFF</color>
    <color name="text_primary">#13201C</color>
    <color name="text_secondary">#6B7A74</color>
    <color name="divider">#EEF2F0</color>
    <color name="accent_start">#0E9F6E</color>
    <color name="accent_end">#0B7A55</color>
    <color name="accent_soft">#E4F5EE</color>
    <color name="accent_text">#0E9F6E</color>
    <color name="danger">#DC2626</color>
    <color name="danger_soft">#FDECEC</color>
    <color name="warn">#D97706</color>
    <color name="warn_soft">#FEF3C7</color>
    <color name="state_neutral_start">#64748B</color>
    <color name="state_neutral_end">#475569</color>
    <color name="state_warn_start">#D97706</color>
    <color name="state_warn_end">#B45309</color>
    <color name="state_ok_start">#0E9F6E</color>
    <color name="state_ok_end">#0B7A55</color>
    <color name="state_danger_start">#EF4444</color>
    <color name="state_danger_end">#B91C1C</color>
    <color name="dot_neutral">#99FFFFFF</color>
    <color name="dot_warn">#FDE68A</color>
    <color name="dot_ok">#A7F3D0</color>
    <color name="dot_danger">#FECACA</color>
    <color name="chip_bg">#2EFFFFFF</color>
    <color name="on_state_primary">#FFFFFF</color>
    <color name="on_state_secondary">#D9FFFFFF</color>
    <color name="button_connect_bg">#FFFFFF</color>
    <color name="button_connect_text">#13201C</color>
    <color name="button_disconnect_stroke">#CCFFFFFF</color>
    <color name="button_disconnect_text">#FFFFFF</color>
    <color name="status_bar">#F3F5F4</color>
</resources>
```

- [ ] **Step 2: Write `values-night/colors.xml`**

```xml
<?xml version="1.0" encoding="utf-8"?>
<resources>
    <color name="bg">#0D1512</color>
    <color name="card">#16211D</color>
    <color name="text_primary">#E8F1ED</color>
    <color name="text_secondary">#8EA39B</color>
    <color name="divider">#22302B</color>
    <color name="accent_soft">#12362A</color>
    <color name="accent_text">#34D399</color>
    <color name="danger">#F87171</color>
    <color name="danger_soft">#3A1D1D</color>
    <color name="warn">#FBBF24</color>
    <color name="warn_soft">#3B2E12</color>
    <color name="state_neutral_start">#475569</color>
    <color name="state_neutral_end">#334155</color>
    <color name="state_warn_start">#B45309</color>
    <color name="state_warn_end">#92400E</color>
    <color name="state_ok_start">#0B7A55</color>
    <color name="state_ok_end">#075E42</color>
    <color name="state_danger_start">#B91C1C</color>
    <color name="state_danger_end">#991B1B</color>
    <color name="status_bar">#0D1512</color>
</resources>
```

其余颜色（`accent_start/end`、`dot_*`、`chip_bg`、`on_state_*`、`button_*`）在深色下沿用浅色值。

- [ ] **Step 3: Write `values/themes.xml` and `values-night/themes.xml`**

`values/themes.xml`：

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
</resources>
```

`values-night/themes.xml`：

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
</resources>
```

- [ ] **Step 4: Write `values/strings.xml`**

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
</resources>
```

- [ ] **Step 5: Write drawable resources**

`bg_card.xml`：
```xml
<?xml version="1.0" encoding="utf-8"?>
<shape xmlns:android="http://schemas.android.com/apk/res/android" android:shape="rectangle">
    <solid android:color="@color/card" />
    <corners android:radius="18dp" />
</shape>
```

`bg_status_neutral.xml`：
```xml
<?xml version="1.0" encoding="utf-8"?>
<shape xmlns:android="http://schemas.android.com/apk/res/android" android:shape="rectangle">
    <gradient android:angle="315" android:startColor="@color/state_neutral_start" android:endColor="@color/state_neutral_end" />
    <corners android:radius="18dp" />
</shape>
```

`bg_status_warn.xml`：
```xml
<?xml version="1.0" encoding="utf-8"?>
<shape xmlns:android="http://schemas.android.com/apk/res/android" android:shape="rectangle">
    <gradient android:angle="315" android:startColor="@color/state_warn_start" android:endColor="@color/state_warn_end" />
    <corners android:radius="18dp" />
</shape>
```

`bg_status_ok.xml`：
```xml
<?xml version="1.0" encoding="utf-8"?>
<shape xmlns:android="http://schemas.android.com/apk/res/android" android:shape="rectangle">
    <gradient android:angle="315" android:startColor="@color/state_ok_start" android:endColor="@color/state_ok_end" />
    <corners android:radius="18dp" />
</shape>
```

`bg_status_danger.xml`：
```xml
<?xml version="1.0" encoding="utf-8"?>
<shape xmlns:android="http://schemas.android.com/apk/res/android" android:shape="rectangle">
    <gradient android:angle="315" android:startColor="@color/state_danger_start" android:endColor="@color/state_danger_end" />
    <corners android:radius="18dp" />
</shape>
```

`bg_chip.xml`：
```xml
<?xml version="1.0" encoding="utf-8"?>
<shape xmlns:android="http://schemas.android.com/apk/res/android" android:shape="rectangle">
    <solid android:color="@color/chip_bg" />
    <corners android:radius="99dp" />
</shape>
```

`bg_button_connect.xml`：
```xml
<?xml version="1.0" encoding="utf-8"?>
<shape xmlns:android="http://schemas.android.com/apk/res/android" android:shape="rectangle">
    <solid android:color="@color/button_connect_bg" />
    <corners android:radius="12dp" />
</shape>
```

`bg_button_disconnect.xml`：
```xml
<?xml version="1.0" encoding="utf-8"?>
<shape xmlns:android="http://schemas.android.com/apk/res/android" android:shape="rectangle">
    <solid android:color="@android:color/transparent" />
    <stroke android:width="1dp" android:color="@color/button_disconnect_stroke" />
    <corners android:radius="12dp" />
</shape>
```

`bg_button_reset.xml`：
```xml
<?xml version="1.0" encoding="utf-8"?>
<shape xmlns:android="http://schemas.android.com/apk/res/android" android:shape="rectangle">
    <solid android:color="@color/card" />
    <stroke android:width="1dp" android:color="@color/danger" />
    <corners android:radius="12dp" />
</shape>
```

`bg_icon_badge.xml`（代码中用 `backgroundTintList` 着色）：
```xml
<?xml version="1.0" encoding="utf-8"?>
<shape xmlns:android="http://schemas.android.com/apk/res/android" android:shape="rectangle">
    <solid android:color="#FFFFFFFF" />
    <corners android:radius="10dp" />
</shape>
```

`bg_icon_block.xml`（布局中用 `android:backgroundTint="@color/accent_soft"`）：
```xml
<?xml version="1.0" encoding="utf-8"?>
<shape xmlns:android="http://schemas.android.com/apk/res/android" android:shape="rectangle">
    <solid android:color="#FFFFFFFF" />
    <corners android:radius="12dp" />
</shape>
```

`dot_state.xml`（代码中用 `backgroundTintList` 着色）：
```xml
<?xml version="1.0" encoding="utf-8"?>
<shape xmlns:android="http://schemas.android.com/apk/res/android" android:shape="oval">
    <solid android:color="#FFFFFFFF" />
</shape>
```

`ic_mouse.xml`：
```xml
<?xml version="1.0" encoding="utf-8"?>
<vector xmlns:android="http://schemas.android.com/apk/res/android"
    android:width="24dp"
    android:height="24dp"
    android:viewportWidth="24"
    android:viewportHeight="24">
    <path
        android:fillColor="#FF000000"
        android:pathData="M12,2C8.69,2 6,4.69 6,8v8c0,3.31 2.69,6 6,6s6,-2.69 6,-6V8c0,-3.31 -2.69,-6 -6,-6zM11,4.07V11H8V8c0,-2.05 1.3,-3.78 3,-4.93zM13,4.07c1.7,1.15 3,2.88 3,4.93v3h-3V4.07z" />
</vector>
```

`ic_check.xml`：
```xml
<?xml version="1.0" encoding="utf-8"?>
<vector xmlns:android="http://schemas.android.com/apk/res/android"
    android:width="24dp"
    android:height="24dp"
    android:viewportWidth="24"
    android:viewportHeight="24">
    <path
        android:fillColor="#FF000000"
        android:pathData="M9,16.17L4.83,12l-1.42,1.41L9,19 21,7l-1.41,-1.41z" />
</vector>
```

`ic_alert.xml`：
```xml
<?xml version="1.0" encoding="utf-8"?>
<vector xmlns:android="http://schemas.android.com/apk/res/android"
    android:width="24dp"
    android:height="24dp"
    android:viewportWidth="24"
    android:viewportHeight="24">
    <path
        android:fillColor="#FF000000"
        android:pathData="M1,21h22L12,2 1,21zM13,18h-2v-2h2v2zM13,14h-2v-4h2v4z" />
</vector>
```

- [ ] **Step 6: Verify resources compile**

Run:
```bash
cd android && JAVA_HOME="C:/Users/alex/.jdks/jbr-17.0.14" ANDROID_HOME="C:/Users/alex/AppData/Local/Android/Sdk" ./gradlew :app:processDebugResources --offline
```
Expected: `BUILD SUCCESSFUL`。

- [ ] **Step 7: Commit**

```bash
git add android/app/src/main/res
git commit -m "feat(android): add light/dark theme and UI drawable resources"
```

---

### Task 3: `activity_main.xml` 布局与 Manifest 主题

**Files:**
- Create: `android/app/src/main/res/layout/activity_main.xml`
- Modify: `android/app/src/main/AndroidManifest.xml:7`

- [ ] **Step 1: Write `activity_main.xml`**

```xml
<?xml version="1.0" encoding="utf-8"?>
<ScrollView xmlns:android="http://schemas.android.com/apk/res/android"
    android:id="@+id/scrollView"
    android:layout_width="match_parent"
    android:layout_height="match_parent"
    android:background="@color/bg"
    android:fillViewport="true">

    <LinearLayout
        android:id="@+id/content"
        android:layout_width="match_parent"
        android:layout_height="wrap_content"
        android:orientation="vertical"
        android:paddingLeft="16dp"
        android:paddingTop="12dp"
        android:paddingRight="16dp"
        android:paddingBottom="24dp">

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

        <TextView
            android:layout_width="wrap_content"
            android:layout_height="wrap_content"
            android:layout_marginStart="2dp"
            android:layout_marginBottom="6dp"
            android:text="@string/section_config"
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

        <LinearLayout
            android:id="@+id/accessibilityCard"
            android:layout_width="match_parent"
            android:layout_height="wrap_content"
            android:layout_marginTop="14dp"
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
```

- [ ] **Step 2: Update Manifest theme**

修改 `android/app/src/main/AndroidManifest.xml` 第 7 行：

Before:
```xml
    <application android:label="Lan Mouse" android:theme="@android:style/Theme.Material.Light">
```
After:
```xml
    <application android:label="Lan Mouse" android:theme="@style/Theme.LanMouse">
```

- [ ] **Step 3: Verify resources compile**

Run:
```bash
cd android && JAVA_HOME="C:/Users/alex/.jdks/jbr-17.0.14" ANDROID_HOME="C:/Users/alex/AppData/Local/Android/Sdk" ./gradlew :app:processDebugResources --offline
```
Expected: `BUILD SUCCESSFUL`。

- [ ] **Step 4: Commit**

```bash
git add android/app/src/main/res/layout/activity_main.xml android/app/src/main/AndroidManifest.xml
git commit -m "feat(android): add redesigned main layout and theme"
```

---

### Task 4: 重写 `MainActivity.kt`

**Files:**
- Modify: `android/app/src/main/java/com/lanmouse/MainActivity.kt`（整文件替换）

- [ ] **Step 1: Replace `MainActivity.kt` with the following content**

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
import android.text.Editable
import android.text.TextWatcher
import android.view.View
import android.view.WindowInsets
import android.view.WindowManager
import android.view.inputmethod.EditorInfo
import android.view.inputmethod.InputMethodManager
import android.widget.EditText
import android.widget.ImageView
import android.widget.LinearLayout
import android.widget.ScrollView
import android.widget.TextView

class MainActivity : Activity() {
    private lateinit var scrollView: ScrollView
    private lateinit var hostField: EditText
    private lateinit var portField: EditText
    private lateinit var nameField: EditText
    private lateinit var hostError: TextView
    private lateinit var portError: TextView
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
        window.setSoftInputMode(WindowManager.LayoutParams.SOFT_INPUT_ADJUST_RESIZE)
        setContentView(R.layout.activity_main)
        bindViews()
        if (Build.VERSION.SDK_INT >= 30) {
            window.setDecorFitsSystemWindows(false)
            scrollView.setOnApplyWindowInsetsListener { v, insets ->
                val bars = insets.getInsets(
                    WindowInsets.Type.systemBars() or WindowInsets.Type.ime()
                )
                v.setPadding(bars.left, bars.top, bars.right, bars.bottom)
                insets
            }
        }
        restorePrefs()
        bindListeners()
        if (Build.VERSION.SDK_INT >= 33 &&
            checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED
        ) {
            requestPermissions(arrayOf(Manifest.permission.POST_NOTIFICATIONS), 1)
        }
        render()
    }

    private fun bindViews() {
        scrollView = findViewById(R.id.scrollView)
        hostField = findViewById(R.id.hostField)
        portField = findViewById(R.id.portField)
        nameField = findViewById(R.id.nameField)
        hostError = findViewById(R.id.hostError)
        portError = findViewById(R.id.portError)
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

    private fun restorePrefs() {
        val prefs = getSharedPreferences("lanmouse", MODE_PRIVATE)
        hostField.setText(prefs.getString("host", ""))
        portField.setText(prefs.getString("port", "24800"))
        nameField.setText(prefs.getString("name", "Android"))
    }

    private fun bindListeners() {
        connectButton.setOnClickListener { onPrimaryClick() }
        resetButton.setOnClickListener { resetTrust() }
        accessibilityCard.setOnClickListener {
            startActivity(Intent(Settings.ACTION_ACCESSIBILITY_SETTINGS))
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
        hostField.addTextChangedListener(clearErrorWatcher { hostError.visibility = View.GONE })
        portField.addTextChangedListener(clearErrorWatcher { portError.visibility = View.GONE })
    }

    private fun clearErrorWatcher(clear: () -> Unit) = object : TextWatcher {
        override fun beforeTextChanged(s: CharSequence?, start: Int, count: Int, after: Int) {}
        override fun onTextChanged(s: CharSequence?, start: Int, before: Int, count: Int) {}
        override fun afterTextChanged(s: Editable?) = clear()
    }

    private fun hideKeyboard() {
        val imm = getSystemService(Context.INPUT_METHOD_SERVICE) as InputMethodManager
        imm.hideSoftInputFromWindow(nameField.windowToken, 0)
    }

    private fun onPrimaryClick() {
        if (statusVisual(state).active) {
            stopSession()
            return
        }
        val errors = validateInput(hostField.text.toString(), portField.text.toString())
        showErrors(errors)
        if (errors.hasErrors) {
            if (errors.host != null) hostField.requestFocus() else portField.requestFocus()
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

    private fun showErrors(errors: InputErrors) {
        hostError.text = errors.host ?: ""
        hostError.visibility = if (errors.host != null) View.VISIBLE else View.GONE
        portError.text = errors.port ?: ""
        portError.visibility = if (errors.port != null) View.VISIBLE else View.GONE
    }

    private fun startSession() {
        val host = hostField.text.toString().trim()
        val portText = portField.text.toString().trim()
        val port = portText.toIntOrNull() ?: 24800
        val name = nameField.text.toString().trim().ifBlank { "Android" }
        getSharedPreferences("lanmouse", MODE_PRIVATE).edit()
            .putString("host", host)
            .putString("port", portText)
            .putString("name", nameField.text.toString())
            .apply()
        val i = Intent(this, ForegroundService::class.java).apply {
            action = ForegroundService.ACTION_START
            putExtra("host", host)
            putExtra("port", port)
            putExtra("name", name)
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

- [ ] **Step 2: Run unit tests and build debug APK**

Run:
```bash
cd android && JAVA_HOME="C:/Users/alex/.jdks/jbr-17.0.14" ANDROID_HOME="C:/Users/alex/AppData/Local/Android/Sdk" ./gradlew :app:testDebugUnitTest :app:assembleDebug --offline
```
Expected: `BUILD SUCCESSFUL`，生成 `android/app/build/outputs/apk/debug/app-debug.apk`。

- [ ] **Step 3: Commit**

```bash
git add android/app/src/main/java/com/lanmouse/MainActivity.kt
git commit -m "feat(android): redesign main screen with status-first UI"
```

---

### Task 5: 最终验证与人工检查清单

**Files:**
- Verify: `android/app/build/outputs/apk/debug/app-debug.apk`

- [ ] **Step 1: Run full Android unit tests + debug build (non-offline fallback if needed)**

```bash
cd android && JAVA_HOME="C:/Users/alex/.jdks/jbr-17.0.14" ANDROID_HOME="C:/Users/alex/AppData/Local/Android/Sdk" ./gradlew :app:testDebugUnitTest :app:assembleDebug --offline
```
Expected: `BUILD SUCCESSFUL`；tests 全部通过，APK 存在。

- [ ] **Step 2: 人工检查（安装 `app-debug.apk` 到设备后）**

1. 浅色主题下：标题区图标块浅绿、状态卡灰色渐变、配置卡白色圆角、无障碍卡绿色/琥珀色、主按钮白底深色字。
2. 系统切到深色后重进/重建 Activity：背景/卡片/文字变为深色配色，状态栏图标变亮。
3. 空 PC 地址点「连接」：PC 地址行下方出现「请输入 PC 地址」；修改输入后错误消失。
4. 端口填 `0` / `70000` / `abc` 点「连接」：端口行下方出现「端口需为 1–65535」。
5. 未开启无障碍点「连接」（输入合法）：页面滚动到无障碍卡，副标题变红显示「请先开启无障碍服务」，服务未启动。
6. 开启无障碍返回应用：无障碍卡变绿「已开启」；点「连接」后状态卡变琥珀「连接中…」，按钮变「断开」描边样式。
7. 连接成功：状态卡变绿「已连接」；点「断开」恢复灰色「未连接」。
8. 状态详情文本可长按复制；键盘「下一步」在三个输入框间流转、完成后收起。
9. 若出现 `fingerprint_changed`：状态卡红色「安全指纹已变更」，出现「重置信任」描边按钮，点击后恢复未连接。

- [ ] **Step 3: Update TODO and commit any doc updates**

更新 `TODO.md` 勾选完成项；如无其他改动则无需提交计划文件以外的内容（计划与规格已提交）。

---

## Self-Review

- **Spec coverage:** 页面结构（Task 3/4）、视觉规范与深浅色（Task 2）、状态映射与校验（Task 1）、交互与无障碍引导（Task 4）、测试与验证（Task 1/4/5）均有对应任务。
- **Placeholder scan:** 无 TBD/TODO/未给出的代码；所有 XML/Kotlin/命令均为可直接粘贴的完整内容。
- **Type consistency:** `VisualCategory`、`StatusVisual`、`InputErrors`、`statusVisual`、`validateInput` 在 Task 1 定义，Task 4 使用一致；布局 ID 与 `MainActivity.bindViews()` 一一对应；颜色/drawable/string 名称与 Task 2/3/4 引用一致。
