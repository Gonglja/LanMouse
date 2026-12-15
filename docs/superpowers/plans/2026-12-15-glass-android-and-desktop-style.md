# Android Glass & Desktop GUI Style Alignment Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add a translucent glass style with real blur to the Android client and align the MyGO desktop GUI to the same green state-first visual language.

**Architecture:** Android adds a cached off-screen blurred glow backdrop view, glass drawables backed by light/dark color tokens, and a pure-Kotlin separable box blur used both for the main backdrop and for a blurred snapshot behind the settings sheet (with Android 12+ window blur when available). The desktop GUI applies custom light/dark `ui.Theme` palettes derived from MyGO's themes and restyles only the existing style definitions, keeping layout and behavior unchanged.

**Tech Stack:** Go 1.27, MyGO v1.0.0-beta.13 (`ui`, `style`), Android (minSdk 26, compileSdk 35, Kotlin, no AndroidX), JUnit 4.

---

## File Structure

- `android/app/src/main/java/com/lanmouse/GlassBlur.kt` — pure Kotlin ARGB pixel blur (no Android imports).
- `android/app/src/main/java/com/lanmouse/GlassBackdrop.kt` — captures and blurs the activity window for the sheet, plus system blur helper.
- `android/app/src/main/java/com/lanmouse/GlassBackdropView.kt` — custom view drawing the cached blurred glow background.
- `android/app/src/test/java/com/lanmouse/GlassBlurTest.kt` — JVM tests for `GlassBlur`.
- `android/app/src/main/res/values/colors.xml`, `values-night/colors.xml` — glass tokens.
- `android/app/src/main/res/drawable/bg_card.xml`, `bg_sheet.xml`, `bg_status_*.xml`, `bg_gear_button.xml`, `bg_button_reset.xml` — glass surfaces.
- `android/app/src/main/res/layout/activity_main.xml` — backdrop view, elevations, status detail glass card.
- `android/app/src/main/java/com/lanmouse/SettingsSheet.kt` — blurred backdrop behind the sheet.
- `internal/gui/theme.go` — Android-aligned light/dark MyGO themes.
- `internal/gui/theme_test.go` — theme value tests.
- `internal/gui/view.go` — style tokens and status pill.
- `internal/gui/desktop.go` — window background and tray icon accent.
- `internal/gui/layout.go` — inline row/canvas radii.

---

### Task 1: Pure Kotlin GlassBlur with tests

**Files:**
- Create: `android/app/src/main/java/com/lanmouse/GlassBlur.kt`
- Test: `android/app/src/test/java/com/lanmouse/GlassBlurTest.kt`

- [ ] **Step 1: Write the failing test**

Create `android/app/src/test/java/com/lanmouse/GlassBlurTest.kt`:

```kotlin
package com.lanmouse

import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class GlassBlurTest {
    @Test
    fun zeroRadiusLeavesPixelsUnchanged() {
        val pixels = intArrayOf(0xFF112233.toInt(), 0xFF445566.toInt(), 0xFF778899.toInt(), 0xFFAABBCC.toInt())
        val copy = pixels.copyOf()
        GlassBlur.blur(pixels, 2, 2, 0)
        assertArrayEquals(copy, pixels)
    }

    @Test
    fun uniformImageStaysUniform() {
        val pixels = IntArray(25) { 0xFF336699.toInt() }
        GlassBlur.blur(pixels, 5, 5, 2)
        assertTrue(pixels.all { it == 0xFF336699.toInt() })
    }

    @Test
    fun blurSpreadsCenterIntoNeighbors() {
        val w = 9
        val h = 9
        val pixels = IntArray(w * h) { 0xFF000000.toInt() }
        pixels[4 * w + 4] = 0xFFFFFFFF.toInt()
        GlassBlur.blur(pixels, w, h, 1)
        val center = pixels[4 * w + 4]
        val neighbor = pixels[3 * w + 4]
        assertTrue((center and 0xFF) in 1 until 0xFF)
        assertTrue((neighbor and 0xFF) > 0)
        assertEquals(0xFF, (center ushr 24) and 0xFF)
    }

    @Test
    fun outOfRangeRadiusDoesNotCrash() {
        val pixels = IntArray(16) { 0xFF102030.toInt() }
        GlassBlur.blur(pixels, 4, 4, 100)
        assertEquals(16, pixels.size)
    }

    @Test
    fun invalidDimensionsAreNoOp() {
        val pixels = intArrayOf(0xFF010203.toInt())
        GlassBlur.blur(pixels, 0, 0, 2)
        assertEquals(0xFF010203.toInt(), pixels[0])
    }
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `cd android && ./gradlew :app:testDebugUnitTest --tests "com.lanmouse.GlassBlurTest"`
Expected: FAIL — `Unresolved reference: GlassBlur`.

- [ ] **Step 3: Write minimal implementation**

Create `android/app/src/main/java/com/lanmouse/GlassBlur.kt`:

```kotlin
package com.lanmouse

/**
 * Pure Kotlin box blur used for glass backdrops. Three separable passes
 * approximate a Gaussian blur; pixels are ARGB ints in row-major order.
 */
object GlassBlur {
    fun blur(pixels: IntArray, width: Int, height: Int, radius: Int) {
        if (radius <= 0 || width <= 0 || height <= 0 || pixels.size < width * height) return
        val r = radius.coerceAtMost(maxOf(width, height))
        val tmp = IntArray(width * height)
        repeat(3) {
            blurHorizontal(pixels, tmp, width, height, r)
            blurVertical(tmp, pixels, width, height, r)
        }
    }

    private fun blurHorizontal(src: IntArray, dst: IntArray, w: Int, h: Int, r: Int) {
        val div = 2 * r + 1
        for (y in 0 until h) {
            val row = y * w
            var a = 0
            var cr = 0
            var g = 0
            var b = 0
            for (i in -r..r) {
                val c = src[row + i.coerceIn(0, w - 1)]
                a += (c ushr 24) and 0xFF
                cr += (c ushr 16) and 0xFF
                g += (c ushr 8) and 0xFF
                b += c and 0xFF
            }
            for (x in 0 until w) {
                dst[row + x] = ((a / div) shl 24) or ((cr / div) shl 16) or ((g / div) shl 8) or (b / div)
                val out = src[row + (x - r).coerceIn(0, w - 1)]
                val inn = src[row + (x + r + 1).coerceIn(0, w - 1)]
                a += ((inn ushr 24) and 0xFF) - ((out ushr 24) and 0xFF)
                cr += ((inn ushr 16) and 0xFF) - ((out ushr 16) and 0xFF)
                g += ((inn ushr 8) and 0xFF) - ((out ushr 8) and 0xFF)
                b += (inn and 0xFF) - (out and 0xFF)
            }
        }
    }

    private fun blurVertical(src: IntArray, dst: IntArray, w: Int, h: Int, r: Int) {
        val div = 2 * r + 1
        for (x in 0 until w) {
            var a = 0
            var cr = 0
            var g = 0
            var b = 0
            for (i in -r..r) {
                val c = src[i.coerceIn(0, h - 1) * w + x]
                a += (c ushr 24) and 0xFF
                cr += (c ushr 16) and 0xFF
                g += (c ushr 8) and 0xFF
                b += c and 0xFF
            }
            for (y in 0 until h) {
                dst[y * w + x] = ((a / div) shl 24) or ((cr / div) shl 16) or ((g / div) shl 8) or (b / div)
                val out = src[(y - r).coerceIn(0, h - 1) * w + x]
                val inn = src[(y + r + 1).coerceIn(0, h - 1) * w + x]
                a += ((inn ushr 24) and 0xFF) - ((out ushr 24) and 0xFF)
                cr += ((inn ushr 16) and 0xFF) - ((out ushr 16) and 0xFF)
                g += ((inn ushr 8) and 0xFF) - ((out ushr 8) and 0xFF)
                b += (inn and 0xFF) - (out and 0xFF)
            }
        }
    }
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `cd android && ./gradlew :app:testDebugUnitTest --tests "com.lanmouse.GlassBlurTest"`
Expected: BUILD SUCCESSFUL, 5 tests passed.

- [ ] **Step 5: Commit**

```bash
git add android/app/src/main/java/com/lanmouse/GlassBlur.kt android/app/src/test/java/com/lanmouse/GlassBlurTest.kt
git commit -m "feat(android): add pure Kotlin glass blur utility with tests"
```

---

### Task 2: Android glass color tokens and glass drawables

**Files:**
- Modify: `android/app/src/main/res/values/colors.xml`
- Modify: `android/app/src/main/res/values-night/colors.xml`
- Modify: `android/app/src/main/res/drawable/bg_card.xml`
- Modify: `android/app/src/main/res/drawable/bg_sheet.xml`
- Modify: `android/app/src/main/res/drawable/bg_status_neutral.xml`
- Modify: `android/app/src/main/res/drawable/bg_status_warn.xml`
- Modify: `android/app/src/main/res/drawable/bg_status_ok.xml`
- Modify: `android/app/src/main/res/drawable/bg_status_danger.xml`
- Modify: `android/app/src/main/res/drawable/bg_gear_button.xml`
- Modify: `android/app/src/main/res/drawable/bg_button_reset.xml`

- [ ] **Step 1: Add glass tokens to light colors**

Replace the contents of `android/app/src/main/res/values/colors.xml` with:

```xml
<?xml version="1.0" encoding="utf-8"?>
<resources>
    <color name="bg">#EEF4F1</color>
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
    <color name="switch_off">#B8C4BF</color>
    <color name="switch_track_off">#D6DFDB</color>
    <color name="switch_track_on">#660E9F6E</color>
    <color name="sheet_handle">#336B7A74</color>
    <color name="status_bar">#EEF4F1</color>
    <color name="glass_fill_start">#99FFFFFF</color>
    <color name="glass_fill_end">#7AFFFFFF</color>
    <color name="glass_stroke">#E6FFFFFF</color>
    <color name="glass_shadow">#1213201C</color>
    <color name="glass_highlight">#E6FFFFFF</color>
    <color name="glow_primary">#8034D399</color>
    <color name="glow_secondary">#66A7F3D0</color>
    <color name="sheet_scrim">#26000000</color>
</resources>
```

- [ ] **Step 2: Add glass tokens to night colors**

Replace the contents of `android/app/src/main/res/values-night/colors.xml` with:

```xml
<?xml version="1.0" encoding="utf-8"?>
<resources>
    <color name="bg">#0A120F</color>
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
    <color name="switch_off">#5B6E66</color>
    <color name="switch_track_off">#33423C</color>
    <color name="switch_track_on">#6634D399</color>
    <color name="sheet_handle">#338EA39B</color>
    <color name="status_bar">#0A120F</color>
    <color name="glass_fill_start">#8C16211D</color>
    <color name="glass_fill_end">#66111B18</color>
    <color name="glass_stroke">#1FFFFFFF</color>
    <color name="glass_shadow">#4D000000</color>
    <color name="glass_highlight">#14FFFFFF</color>
    <color name="glow_primary">#990E9F6E</color>
    <color name="glow_secondary">#800B7A55</color>
    <color name="sheet_scrim">#4D000000</color>
</resources>
```

- [ ] **Step 3: Convert card and sheet backgrounds to glass**

Replace `android/app/src/main/res/drawable/bg_card.xml`:

```xml
<?xml version="1.0" encoding="utf-8"?>
<shape xmlns:android="http://schemas.android.com/apk/res/android" android:shape="rectangle">
    <gradient
        android:angle="315"
        android:startColor="@color/glass_fill_start"
        android:endColor="@color/glass_fill_end" />
    <stroke android:width="1dp" android:color="@color/glass_stroke" />
    <corners android:radius="18dp" />
</shape>
```

Replace `android/app/src/main/res/drawable/bg_sheet.xml`:

```xml
<?xml version="1.0" encoding="utf-8"?>
<shape xmlns:android="http://schemas.android.com/apk/res/android" android:shape="rectangle">
    <gradient
        android:angle="90"
        android:startColor="@color/glass_fill_start"
        android:endColor="@color/glass_fill_end" />
    <stroke android:width="1dp" android:color="@color/glass_stroke" />
    <corners android:topLeftRadius="20dp" android:topRightRadius="20dp" />
</shape>
```

- [ ] **Step 4: Add glass rim to status cards**

For each of `bg_status_neutral.xml`, `bg_status_warn.xml`, `bg_status_ok.xml`, `bg_status_danger.xml`, add the stroke line before `<corners ... />`. Each file becomes the same pattern; e.g. `bg_status_ok.xml`:

```xml
<?xml version="1.0" encoding="utf-8"?>
<shape xmlns:android="http://schemas.android.com/apk/res/android" android:shape="rectangle">
    <gradient android:angle="315" android:startColor="@color/state_ok_start" android:endColor="@color/state_ok_end" />
    <stroke android:width="1dp" android:color="@color/glass_stroke" />
    <corners android:radius="18dp" />
</shape>
```

Apply the same `<stroke android:width="1dp" android:color="@color/glass_stroke" />` line to the neutral (`state_neutral_start/end`), warn (`state_warn_start/end`) and danger (`state_danger_start/end`) files.

- [ ] **Step 5: Add glass rim to the floating button and reset button**

Replace `android/app/src/main/res/drawable/bg_gear_button.xml`:

```xml
<?xml version="1.0" encoding="utf-8"?>
<shape xmlns:android="http://schemas.android.com/apk/res/android" android:shape="oval">
    <gradient android:angle="315" android:startColor="@color/accent_start" android:endColor="@color/accent_end" />
    <stroke android:width="1dp" android:color="@color/glass_stroke" />
</shape>
```

Replace `android/app/src/main/res/drawable/bg_button_reset.xml`:

```xml
<?xml version="1.0" encoding="utf-8"?>
<shape xmlns:android="http://schemas.android.com/apk/res/android" android:shape="rectangle">
    <gradient
        android:angle="315"
        android:startColor="@color/glass_fill_start"
        android:endColor="@color/glass_fill_end" />
    <stroke android:width="1dp" android:color="@color/danger" />
    <corners android:radius="12dp" />
</shape>
```

- [ ] **Step 6: Commit**

```bash
git add android/app/src/main/res/values/colors.xml android/app/src/main/res/values-night/colors.xml android/app/src/main/res/drawable/
git commit -m "feat(android): add glass color tokens and glass drawables"
```

---

### Task 3: Android glass backdrop view and main layout

**Files:**
- Create: `android/app/src/main/java/com/lanmouse/GlassBackdropView.kt`
- Modify: `android/app/src/main/res/layout/activity_main.xml`

- [ ] **Step 1: Create the backdrop view**

Create `android/app/src/main/java/com/lanmouse/GlassBackdropView.kt`:

```kotlin
package com.lanmouse

import android.content.Context
import android.graphics.Bitmap
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.Paint
import android.graphics.RadialGradient
import android.graphics.Rect
import android.graphics.Shader
import android.util.AttributeSet
import android.view.View

/** Draws the app background with soft green glows blurred into a cached bitmap. */
class GlassBackdropView @JvmOverloads constructor(
    context: Context,
    attrs: AttributeSet? = null,
) : View(context, attrs) {
    private var cache: Bitmap? = null
    private val paint = Paint(Paint.FILTER_BITMAP_FLAG)
    private val dst = Rect()

    override fun onDraw(canvas: Canvas) {
        val w = width
        val h = height
        if (w <= 0 || h <= 0) return
        val bitmap = cache ?: buildCache(w, h).also { cache = it }
        dst.set(0, 0, w, h)
        canvas.drawBitmap(bitmap, null, dst, paint)
    }

    private fun buildCache(w: Int, h: Int): Bitmap {
        val bw = maxOf(1, w / 2)
        val bh = maxOf(1, h / 2)
        val bitmap = Bitmap.createBitmap(bw, bh, Bitmap.Config.ARGB_8888)
        val canvas = Canvas(bitmap)
        val res = context.resources
        val theme = context.theme
        canvas.drawColor(res.getColor(R.color.bg, theme))
        drawGlow(canvas, res.getColor(R.color.glow_primary, theme), bw * 0.18f, bh * 0.06f, bw * 0.75f)
        drawGlow(canvas, res.getColor(R.color.glow_secondary, theme), bw * 0.88f, bh * 0.72f, bw * 0.70f)
        val pixels = IntArray(bw * bh)
        bitmap.getPixels(pixels, 0, bw, 0, 0, bw, bh)
        GlassBlur.blur(pixels, bw, bh, maxOf(4, minOf(bw, bh) / 16))
        bitmap.setPixels(pixels, 0, bw, 0, 0, bw, bh)
        return bitmap
    }

    private fun drawGlow(canvas: Canvas, color: Int, cx: Float, cy: Float, radius: Float) {
        val glow = Paint(Paint.ANTI_ALIAS_FLAG)
        glow.shader = RadialGradient(cx, cy, radius, color, Color.TRANSPARENT, Shader.TileMode.CLAMP)
        canvas.drawCircle(cx, cy, radius, glow)
    }

    override fun onDetachedFromWindow() {
        super.onDetachedFromWindow()
        cache?.recycle()
        cache = null
    }
}
```

- [ ] **Step 2: Update main layout with backdrop, elevations and glass status detail card**

In `android/app/src/main/res/layout/activity_main.xml`:

Replace the opening root `FrameLayout`:

```xml
<FrameLayout xmlns:android="http://schemas.android.com/apk/res/android"
    android:id="@+id/root"
    android:layout_width="match_parent"
    android:layout_height="match_parent"
    android:background="@color/bg">
```

with:

```xml
<FrameLayout xmlns:android="http://schemas.android.com/apk/res/android"
    android:id="@+id/root"
    android:layout_width="match_parent"
    android:layout_height="match_parent">

    <com.lanmouse.GlassBackdropView
        android:layout_width="match_parent"
        android:layout_height="match_parent" />
```

Add elevation to the status card (`android:id="@+id/statusCard"`), changing:

```xml
                android:background="@drawable/bg_status_neutral"
                android:clipToOutline="true"
                android:orientation="vertical"
```

to:

```xml
                android:background="@drawable/bg_status_neutral"
                android:clipToOutline="true"
                android:elevation="4dp"
                android:outlineSpotShadowColor="@color/glass_shadow"
                android:orientation="vertical"
```

Add elevation to the accessibility card (`android:id="@+id/accessibilityCard"`), changing:

```xml
                android:foreground="?android:attr/selectableItemBackground"
                android:gravity="center_vertical"
```

to:

```xml
                android:elevation="2dp"
                android:foreground="?android:attr/selectableItemBackground"
                android:gravity="center_vertical"
                android:outlineSpotShadowColor="@color/glass_shadow"
```

(`android:outlineSpotShadowColor` requires API 28; aapt accepts it with minSdk 26 and older devices ignore it.)

Raise the settings button elevation from `4dp` to `6dp`:

```xml
        android:elevation="4dp"
```

→

```xml
        android:elevation="6dp"
```

Wrap the status detail text in a glass card. Replace:

```xml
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
```

with:

```xml
            <LinearLayout
                android:layout_width="match_parent"
                android:layout_height="wrap_content"
                android:layout_marginTop="14dp"
                android:background="@drawable/bg_card"
                android:clipToOutline="true"
                android:elevation="2dp"
                android:outlineSpotShadowColor="@color/glass_shadow"
                android:orientation="vertical"
                android:padding="12dp">

                <TextView
                    android:id="@+id/statusDetail"
                    android:layout_width="wrap_content"
                    android:layout_height="wrap_content"
                    android:fontFamily="monospace"
                    android:textColor="@color/text_secondary"
                    android:textIsSelectable="true"
                    android:textSize="11sp" />
            </LinearLayout>
```

- [ ] **Step 3: Build debug APK**

Run: `cd android && ./gradlew :app:assembleDebug`
Expected: BUILD SUCCESSFUL.

- [ ] **Step 4: Commit**

```bash
git add android/app/src/main/java/com/lanmouse/GlassBackdropView.kt android/app/src/main/res/layout/activity_main.xml
git commit -m "feat(android): add blurred glass backdrop and glass main layout"
```

---

### Task 4: Settings sheet blur backdrop

**Files:**
- Create: `android/app/src/main/java/com/lanmouse/GlassBackdrop.kt`
- Modify: `android/app/src/main/java/com/lanmouse/SettingsSheet.kt`

- [ ] **Step 1: Create backdrop blur helper**

Create `android/app/src/main/java/com/lanmouse/GlassBackdrop.kt`:

```kotlin
package com.lanmouse

import android.app.Activity
import android.content.Context
import android.graphics.Bitmap
import android.graphics.Canvas
import android.os.Build
import android.view.Window
import android.view.WindowManager

/** Captures and blurs the activity content behind the settings sheet. */
object GlassBackdrop {
    private const val DOWNSCALE = 4
    private const val BLUR_RADIUS = 8

    fun captureBlurredBackground(activity: Activity): Bitmap? {
        val decor = activity.window?.decorView ?: return null
        val w = decor.width
        val h = decor.height
        if (w <= 0 || h <= 0) return null
        val bw = maxOf(1, w / DOWNSCALE)
        val bh = maxOf(1, h / DOWNSCALE)
        return try {
            val bitmap = Bitmap.createBitmap(bw, bh, Bitmap.Config.ARGB_8888)
            val canvas = Canvas(bitmap)
            canvas.scale(bw.toFloat() / w, bh.toFloat() / h)
            decor.draw(canvas)
            val pixels = IntArray(bw * bh)
            bitmap.getPixels(pixels, 0, bw, 0, 0, bw, bh)
            GlassBlur.blur(pixels, bw, bh, BLUR_RADIUS)
            bitmap.setPixels(pixels, 0, bw, 0, 0, bw, bh)
            bitmap
        } catch (_: Exception) {
            null
        }
    }

    /** Tries Android 12+ cross-window blur; returns true when it was enabled. */
    fun enableSystemBlur(activity: Activity, window: Window): Boolean {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.S) return false
        val wm = activity.getSystemService(Context.WINDOW_SERVICE) as WindowManager
        if (!wm.isCrossWindowBlurEnabled) return false
        window.setBackgroundBlurRadius(48)
        return true
    }
}
```

- [ ] **Step 2: Wire blur into SettingsSheet**

In `android/app/src/main/java/com/lanmouse/SettingsSheet.kt`:

Add imports (keep existing imports; `android.view.Gravity` is already imported):

```kotlin
import android.graphics.Bitmap
import android.graphics.drawable.BitmapDrawable
import android.graphics.drawable.ColorDrawable
import android.graphics.drawable.LayerDrawable
import android.view.Window
```

Add a field next to `private lateinit var dialog: Dialog`:

```kotlin
    private var blurredBackground: Bitmap? = null
```

In `show()`, after the existing `window` configuration block (after the `if (Build.VERSION.SDK_INT >= 30) { ... }` inside `if (window != null)`), add:

```kotlin
            applyBackdropBlur(window)
```

and right after `dialog.show()` (or after the window block), register cleanup:

```kotlin
        dialog.setOnDismissListener {
            blurredBackground?.recycle()
            blurredBackground = null
        }
```

Add the helper methods before `private fun bindViews()`:

```kotlin
    private fun applyBackdropBlur(window: Window) {
        val scrim = activity.getColor(R.color.sheet_scrim)
        if (GlassBackdrop.enableSystemBlur(activity, window)) {
            root.setBackgroundColor(scrim)
            return
        }
        val blurred = GlassBackdrop.captureBlurredBackground(activity)
        if (blurred == null) {
            root.setBackgroundColor(scrim)
            return
        }
        blurredBackground = blurred
        val bg = BitmapDrawable(activity.resources, blurred).apply {
            gravity = Gravity.FILL
            setFilterBitmap(true)
        }
        root.background = LayerDrawable(arrayOf(bg, ColorDrawable(scrim)))
    }
```

- [ ] **Step 3: Run Android unit tests and build**

Run: `cd android && ./gradlew :app:testDebugUnitTest :app:assembleDebug`
Expected: BUILD SUCCESSFUL, all unit tests pass (`GlassBlurTest`, `MappingTest`, `SettingsModelTest`, `UiModelTest`).

- [ ] **Step 4: Commit**

```bash
git add android/app/src/main/java/com/lanmouse/GlassBackdrop.kt android/app/src/main/java/com/lanmouse/SettingsSheet.kt
git commit -m "feat(android): blur the main screen behind the glass settings sheet"
```

---

### Task 5: Desktop Android-aligned MyGO theme with tests

**Files:**
- Create: `internal/gui/theme.go`
- Test: `internal/gui/theme_test.go`

- [ ] **Step 1: Write the failing test**

Create `internal/gui/theme_test.go`:

```go
package gui

import (
	"testing"

	s "github.com/egoist/mygo/style"
)

func TestAndroidLightTheme(t *testing.T) {
	th := androidLightTheme()
	if th.Dark {
		t.Fatal("light theme must not be dark")
	}
	if th.Background != s.Hex("#F3F5F4") {
		t.Errorf("background = %v, want #F3F5F4", th.Background)
	}
	if th.Surface != s.Hex("#FFFFFF") {
		t.Errorf("surface = %v, want #FFFFFF", th.Surface)
	}
	if th.Text != s.Hex("#13201C") {
		t.Errorf("text = %v, want #13201C", th.Text)
	}
	if th.Accent != s.Hex("#0E9F6E") {
		t.Errorf("accent = %v, want #0E9F6E", th.Accent)
	}
	if th.AccentText != s.Hex("#FFFFFF") {
		t.Errorf("accent text = %v, want #FFFFFF", th.AccentText)
	}
	if th.Radius != 10 {
		t.Errorf("radius = %v, want 10", th.Radius)
	}
}

func TestAndroidDarkTheme(t *testing.T) {
	th := androidDarkTheme()
	if !th.Dark {
		t.Fatal("dark theme must be marked dark")
	}
	if th.Background != s.Hex("#0D1512") {
		t.Errorf("background = %v, want #0D1512", th.Background)
	}
	if th.Surface != s.Hex("#16211D") {
		t.Errorf("surface = %v, want #16211D", th.Surface)
	}
	if th.Text != s.Hex("#E8F1ED") {
		t.Errorf("text = %v, want #E8F1ED", th.Text)
	}
	if th.Success != s.Hex("#34D399") {
		t.Errorf("success = %v, want #34D399", th.Success)
	}
	if th.Radius != 10 {
		t.Errorf("radius = %v, want 10", th.Radius)
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/gui -run TestAndroid`
Expected: FAIL — undefined `androidLightTheme` / `androidDarkTheme`.

- [ ] **Step 3: Write the theme implementation**

Create `internal/gui/theme.go`:

```go
package gui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// androidLightTheme mirrors the Android client's light color tokens so the
// desktop window shares the same green state-first visual language.
func androidLightTheme() *ui.Theme {
	t := ui.LightTheme()
	t.Background = s.Hex("#F3F5F4")
	t.Surface = s.Hex("#FFFFFF")
	t.SurfaceHover = s.Hex("#EEF4F1")
	t.SurfacePressed = s.Hex("#E4ECEA")
	t.Border = s.Hex("#E2ECE7")
	t.Text = s.Hex("#13201C")
	t.TextMuted = s.Hex("#6B7A74")
	t.Accent = s.Hex("#0E9F6E")
	t.AccentHover = s.Hex("#0C8B60")
	t.AccentPressed = s.Hex("#0B7A55")
	t.AccentText = s.Hex("#FFFFFF")
	t.InactiveAccent = s.Hex("#8EA39B")
	t.Danger = s.Hex("#DC2626")
	t.Warning = s.Hex("#D97706")
	t.Success = s.Hex("#0E9F6E")
	t.Selection = s.RGBA(14, 159, 110, 0.22)
	t.Focus = s.RGBA(14, 159, 110, 0.55)
	t.Scrollbar = s.RGBA(19, 32, 28, 0.30)
	t.Radius = 10
	t.Spacing = 4
	return t
}

func androidDarkTheme() *ui.Theme {
	t := ui.DarkTheme()
	t.Background = s.Hex("#0D1512")
	t.Surface = s.Hex("#16211D")
	t.SurfaceHover = s.Hex("#1D2C26")
	t.SurfacePressed = s.Hex("#24352E")
	t.Border = s.Hex("#22302B")
	t.Text = s.Hex("#E8F1ED")
	t.TextMuted = s.Hex("#8EA39B")
	t.Accent = s.Hex("#0E9F6E")
	t.AccentHover = s.Hex("#12B37C")
	t.AccentPressed = s.Hex("#0B7A55")
	t.AccentText = s.Hex("#FFFFFF")
	t.InactiveAccent = s.Hex("#6B7A74")
	t.Danger = s.Hex("#F87171")
	t.Warning = s.Hex("#FBBF24")
	t.Success = s.Hex("#34D399")
	t.Selection = s.RGBA(52, 211, 153, 0.30)
	t.Focus = s.RGBA(52, 211, 153, 0.60)
	t.Scrollbar = s.RGBA(232, 241, 237, 0.32)
	t.Radius = 10
	t.Spacing = 4
	return t
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./internal/gui -run TestAndroid -v`
Expected: PASS for both tests.

- [ ] **Step 5: Commit**

```bash
git add internal/gui/theme.go internal/gui/theme_test.go
git commit -m "feat(gui): add Android-aligned light and dark MyGO themes"
```

---

### Task 6: Apply theme and restyle desktop GUI

**Files:**
- Modify: `internal/gui/view.go`
- Modify: `internal/gui/desktop.go`
- Modify: `internal/gui/layout.go`

- [ ] **Step 1: Apply the theme when the window body is built**

In `internal/gui/view.go`, change the start of `func (a *App) view()`:

```go
func (a *App) view() {
	_ = a.langRev.Get()
```

to:

```go
func (a *App) view() {
	ui.Current().SetThemes(androidLightTheme(), androidDarkTheme())
	_ = a.langRev.Get()
```

- [ ] **Step 2: Update the shared style tokens**

Replace the `var (...)` style block at the top of `internal/gui/view.go` (from `var (` through the closing `)` before the `// primaryAction` comment) with:

```go
var (
	softAccentBg  = s.LightDark(s.Hex("#E4F5EE"), s.Hex("#12362A"))
	softAccentInk = s.LightDark(s.Hex("#0B7A55"), s.Hex("#34D399"))
	softAccentRim = s.LightDark(s.Hex("#BCE8D6"), s.Hex("#1E4D3A"))
	cardShadow    = s.LightDark(s.RGBA(19, 32, 28, 0.07), s.RGBA(0, 0, 0, 0.35))

	rootStyle     = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Direction(s.Horizontal))
	sidebarStyle  = s.Of(s.Width(176), s.Height(s.Fill), s.Padding(12), s.Gap(8), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
	mainStyle     = s.Of(s.Grow(1), s.Height(s.Fill), s.Direction(s.Vertical), s.Background(s.Palette.Background))
	topBarStyle   = s.Of(s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Padding(12, 18), s.Gap(10), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
	scrollStyle   = s.Of(s.Width(s.Fill), s.Grow(1), s.Padding(18))
	contentStyle  = s.Of(s.Width(s.Fill), s.Gap(16))
	cardStyle     = s.Of(s.Width(s.Fill), s.Padding(16), s.Gap(12), s.Radius(16), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Shadow(s.BoxShadow{Y: 2, Blur: 10, Color: cardShadow}))
	rowStyle      = s.Of(s.Width(s.Fill), s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center))
	rowWrapStyle  = s.Of(s.Width(s.Fill), s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center), s.Wrap(true))
	stepBtnStyle  = s.Of(s.Width(32), s.Padding(0), s.Justify(s.Center))
	titleStyle    = s.Of(s.FontSize(20), s.FontWeight(s.Bold))
	headingStyle  = s.Of(s.FontSize(15), s.FontWeight(s.Bold))
	mutedStyle    = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	smallStyle    = s.Of(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
	sectionStyle  = s.Of(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(s.Palette.TextMuted))
	statusPillBase = s.Of(s.Direction(s.Horizontal), s.Gap(7), s.Align(s.Center), s.Padding(7, 12), s.Radius(999), s.BorderWidth(1))
	gridCellStyle = s.Of(s.Grow(1), s.Padding(10), s.Gap(6), s.Radius(12), s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
	dragCardStyle = s.Of(s.Width(s.Fill), s.Padding(10), s.Gap(4), s.Radius(12), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Cursor(s.CursorGrab))
	monoStyle     = s.Of(s.Font("monospace"), s.FontSize(12))

	// The role switch is a segmented control: a recessed track holding two
	// equal segments that share its width, so neither can spill past the
	// frame.
	roleSwitchStyle = s.Of(s.Width(s.Fill), s.Direction(s.Horizontal), s.Gap(2), s.Padding(2), s.Radius(10), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Shadow(s.BoxShadow{Y: 1, Blur: 4, Color: cardShadow}))
	roleTabStyle    = s.Of(s.Width(0), s.Grow(1), s.NoShrink(false), s.MaxLines(1), s.Padding(5, 6), s.Radius(8), s.BorderWidth(0), s.Justify(s.Center), s.FontSize(12))
	roleTabActive   = s.Of(roleTabStyle, s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText), s.FontWeight(s.Semibold), s.Hover(s.Background(s.Palette.AccentHover)), s.Pressed(s.Background(s.Palette.AccentPressed)))
	roleTabIdle     = s.Of(roleTabStyle, s.Background(s.Palette.Surface), s.TextColor(s.Palette.TextMuted), s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)), s.Pressed(s.Background(s.Palette.SurfacePressed), s.TextColor(s.Palette.Text)))
)
```

- [ ] **Step 3: Give the status pill running/stopped state colors**

Replace the status pill section inside `func (a *App) topBar()`:

```go
		ui.Row().Style(statusPill).Children(func() {
			ui.Box().Style(s.Of(s.Width(9), s.Height(9), s.Radius(5), s.Background(func() s.Color {
				if a.running.Get() {
					return s.Palette.Success
				}
				return s.Palette.TextMuted
			})))
			ui.Text(a.status).Style(s.Of(s.FontSize(12), s.FontWeight(s.Medium)))
		})
```

with:

```go
		ui.Row().Style(s.Dynamic(func() s.Attr {
			if a.running.Get() {
				return s.Of(statusPillBase, s.Background(softAccentBg), s.BorderColor(softAccentRim))
			}
			return s.Of(statusPillBase, s.Background(s.Palette.Surface), s.BorderColor(s.Palette.Border))
		})).Children(func() {
			ui.Box().Style(s.Of(s.Width(9), s.Height(9), s.Radius(5), s.Background(func() s.Color {
				if a.running.Get() {
					return s.Palette.Success
				}
				return s.Palette.TextMuted
			})))
			ui.Text(a.status).Style(s.Of(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(func() s.Color {
				if a.running.Get() {
					return softAccentInk
				}
				return s.Palette.TextMuted
			})))
		})
```

- [ ] **Step 4: Update list row radii in view.go**

In `internal/gui/view.go`, update both inline row/list styles (computers list row around line 341 and hotkeys list row around line 417):

Replace:

```go
ui.Row().Style(s.Of(s.Width(s.Fill), s.Direction(s.Horizontal), s.Gap(10), s.Align(s.Center), s.Padding(10, 12), s.Radius(8), s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border))).Children(func() {
```

with:

```go
ui.Row().Style(s.Of(s.Width(s.Fill), s.Direction(s.Horizontal), s.Gap(10), s.Align(s.Center), s.Padding(10, 12), s.Radius(12), s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border))).Children(func() {
```

Replace:

```go
ui.Row().Style(s.Of(s.Width(s.Fill), s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center), s.Padding(10, 12), s.Radius(8), s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border))).Children(func() {
```

with:

```go
ui.Row().Style(s.Of(s.Width(s.Fill), s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center), s.Padding(10, 12), s.Radius(12), s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border))).Children(func() {
```

Leave the 28dp icon box `s.Radius(8)` around line 164 unchanged.

- [ ] **Step 5: Update layout canvas radii**

In `internal/gui/layout.go`, replace the four inline `s.Radius(8)` occurrences at the canvas/monitor/row styles (lines around 372, 412, 450, 463) with `s.Radius(12)`.

- [ ] **Step 6: Update window background and tray icon accent**

In `internal/gui/desktop.go`:

Change:

```go
		BackgroundColor: "light-dark(#f5f5f7, #1c1c1e)",
```

to:

```go
		BackgroundColor: "light-dark(#f3f5f4, #0d1512)",
```

Change:

```go
	accent := color.RGBA{R: 0x2f, G: 0x7d, B: 0xf6, A: 0xff}
```

to:

```go
	accent := color.RGBA{R: 0x0e, G: 0x9f, B: 0x6e, A: 0xff}
```

- [ ] **Step 7: Run Go tests and vet**

Run: `go test ./internal/gui/... && go test ./... && go vet ./...`
Expected: all packages pass; no vet errors.

Also run: `go build ./cmd/lan-mouse-gui`
Expected: builds successfully.

- [ ] **Step 8: Commit**

```bash
git add internal/gui/view.go internal/gui/desktop.go internal/gui/layout.go
git commit -m "feat(gui): align desktop interface with Android green glass theme"
```

---

### Task 7: Final verification

**Files:**
- Verify only.

- [ ] **Step 1: Run full Android tests and build**

Run: `cd android && ./gradlew :app:testDebugUnitTest :app:assembleDebug`
Expected: BUILD SUCCESSFUL.

- [ ] **Step 2: Run full Go test and vet**

Run: `go test ./... && go vet ./...`
Expected: PASS, no vet output.

- [ ] **Step 3: Optional device check**

If an Android device is connected (`adb devices`), install with:

Run: `adb install -r android/app/build/outputs/apk/debug/app-debug.apk`
Then manually verify light/dark glass cards, settings sheet blur, and existing connect/settings flows.

- [ ] **Step 4: Update TODO.md checklist**

Add a completed checklist under a new `# Android 玻璃质感 + 桌面 GUI 风格对齐` section recording the tasks done, then commit:

```bash
git add TODO.md
git commit -m "chore: mark glass and desktop style tasks complete"
```
