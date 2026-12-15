# Android 副屏客户端 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 新增 Android 副屏客户端（secondary）：Go `mobile` 包复用现有协议/客户端状态机，Kotlin 壳实现无障碍注入、虚拟光标、剪贴板与单页配置。

**Architecture:** 新增 `mobile/` Go 包，通过 `gomobile bind` 生成 `mobile.aar`；`Session` 封装 `internal/client`、TLS 身份与按主机 pin 的 TOFU 信任；`androidBackend` 实现 `input.Backend` 并把输入转发给 Kotlin `MobileBridge`。`android/` 是 Gradle Kotlin 工程：`ForegroundService` 持有 Go 会话，`MouseAccessibilityService` 执行手势/文本注入，`CursorOverlay` 显示虚拟光标，`ClipboardBridge` 桥接系统剪贴板。

**Tech Stack:** Go 1.27 + `golang.org/x/mobile`（gomobile bind）、Kotlin、Android SDK（compileSdk 35, minSdk 26）、Gradle 8.14.3、AGP 8.13.0、JUnit 4。

**Spec:** `docs/superpowers/specs/2026-12-15-android-client-design.md`

**环境约定（Git Bash）：**
```bash
export ANDROID_HOME="$LOCALAPPDATA/Android/Sdk"
export JAVA_HOME="$LOCALAPPDATA/Programs/Android Studio/jbr"
export PATH="$PATH:$(go env GOPATH)/bin"
```

---

### Task 1: 工具链验证与 gomobile 绑定可行性

**Files:**
- Create: `mobile/version.go`
- Create: `.gitignore`（追加 `android/app/libs/mobile.aar`、`android/.gradle/`、`android/app/build/`、`android/build/`、`android/local.properties`）

- [ ] **Step 1: 写最小导出包并验证 gomobile**

创建 `mobile/version.go`：

```go
// Package mobile exposes the Android client session to Kotlin.
package mobile

// Version returns the mobile client version string.
func Version() string { return "0.1.0" }
```

运行：

```bash
export PATH="$PATH:$(go env GOPATH)/bin"
go install golang.org/x/mobile/cmd/gomobile@latest
go install golang.org/x/mobile/cmd/gobind@latest
gomobile bind -target=android -androidapi 26 -javapkg=com.lanmouse -o /tmp/lanmouse-mobile.aar ./mobile
```

Expected: 生成 `/tmp/lanmouse-mobile.aar`。若 `gomobile` 不支持当前 Go 版本，停止并按 spec 改为 `-buildmode=c-shared` + JNI 方案（另写计划），不要继续 Task 2。

校验生成的 Java 类名：

```bash
unzip -l /tmp/lanmouse-mobile.aar | grep -E "com/lanmouse/mobile"
```

Expected: 包含 `com/lanmouse/mobile/Mobile.class`（包类名 `Mobile`，后续 Kotlin 通过 `com.lanmouse.mobile.Mobile` 访问）。

- [ ] **Step 2: 验证 JDK/Gradle**

```bash
"$JAVA_HOME/bin/java" -version
find "$HOME/.gradle/wrapper/dists" -path '*/gradle-9.6.0/bin/gradle' | head -1
```

Expected: 打印 OpenJDK 版本与 Gradle 路径。若 Android Studio JBR 25 无法运行 Gradle 8.14.3，安装 JDK 17（`winget install EclipseAdoptium.Temurin.17.JDK`）并把 `JAVA_HOME` 指向它，在提交信息中记录实际版本。

- [ ] **Step 3: 更新 `.gitignore` 并提交**

在 `.gitignore` 末尾追加：

```
android/.gradle/
android/build/
android/app/build/
android/local.properties
android/app/libs/mobile.aar
```

```bash
git add mobile/version.go .gitignore
git commit -m "chore: verify gomobile bind for mobile package"
```

---

### Task 2: `client.Options.OnError` 回调

**Files:**
- Modify: `internal/client/client.go`
- Test: `internal/client/client_test.go`

- [ ] **Step 1: 写失败测试**

在 `internal/client/client_test.go` 末尾追加：

```go
func TestOnErrorCalledOnConnectFailure(t *testing.T) {
	errCh := make(chan error, 1)
	c := New(Options{
		Name: "client", ServerHosts: []string{"127.0.0.1"}, Port: 1,
		ReconnectMin: time.Hour, ReconnectMax: time.Hour,
		OnError: func(err error) {
			select {
			case errCh <- err:
			default:
			}
		},
	})
	go c.Run()
	defer c.Stop()
	select {
	case err := <-errCh:
		if err == nil {
			t.Fatal("expected non-nil error")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("OnError was not called")
	}
}
```

- [ ] **Step 2: 运行确认失败**

Run: `go test ./internal/client/ -run TestOnErrorCalledOnConnectFailure -v`
Expected: FAIL — `unknown field OnError in struct literal of type Options`

- [ ] **Step 3: 实现回调**

在 `internal/client/client.go` 的 `Options` 结构体末尾追加字段：

```go
	// OnError optionally reports each failed connection attempt.
	OnError func(error)
```

修改 `Run()` 中的错误分支：

```go
		err := c.connectOnce()
		if err != nil {
			c.log.Warn("connection failed", "error", err)
			if c.opts.OnError != nil {
				c.opts.OnError(err)
			}
		}
```

- [ ] **Step 4: 运行确认通过**

Run: `go test ./internal/client/ -v`
Expected: PASS（全部 client 测试）

- [ ] **Step 5: 提交**

```bash
git add internal/client/client.go internal/client/client_test.go
git commit -m "feat(client): expose optional connection error callback"
```

---

### Task 3: `mobile` 配置、TLS 与 TOFU 信任

**Files:**
- Create: `mobile/bridge.go`
- Create: `mobile/config.go`
- Test: `mobile/config_test.go`

- [ ] **Step 1: 写失败测试**

创建 `mobile/config_test.go`：

```go
package mobile

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func certDER(t *testing.T, seed string) []byte {
	t.Helper()
	sum := sha256.Sum256([]byte(seed))
	return sum[:]
}

func TestTrustStoreTOFUAndChange(t *testing.T) {
	path := filepath.Join(t.TempDir(), "trusted_server.json")
	st, err := loadTrustStore(path)
	if err != nil {
		t.Fatal(err)
	}
	newPins := 0
	st.onNewPin = func(host, fp string) { newPins++ }
	fp1 := strings.ToUpper(hex.EncodeToString(certDER(t, "one")))
	if err := st.verify("10.0.0.2", [][]byte{certDER(t, "one")}); err != nil {
		t.Fatalf("first verify: %v", err)
	}
	if newPins != 1 || st.fingerprint("10.0.0.2") != fp1 {
		t.Fatalf("TOFU not recorded: pins=%d fp=%s", newPins, st.fingerprint("10.0.0.2"))
	}
	if err := st.verify("10.0.0.2", [][]byte{certDER(t, "one")}); err != nil {
		t.Fatalf("same cert must pass: %v", err)
	}
	if err := st.verify("10.0.0.2", [][]byte{certDER(t, "changed")}); err != errFingerprintChanged {
		t.Fatalf("changed cert err = %v", err)
	}
	if !st.fingerprintChanged("10.0.0.2") {
		t.Fatal("fingerprintChanged flag not set")
	}
	if err := st.reset("10.0.0.2"); err != nil {
		t.Fatal(err)
	}
	if st.fingerprintChanged("10.0.0.2") || st.fingerprint("10.0.0.2") != "" {
		t.Fatal("reset did not clear pin")
	}
	// Persisted: reload sees new pin.
	if err := st.verify("10.0.0.2", [][]byte{certDER(t, "two")}); err != nil {
		t.Fatal(err)
	}
	st2, err := loadTrustStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if st2.fingerprint("10.0.0.2") != strings.ToUpper(hex.EncodeToString(certDER(t, "two"))) {
		t.Fatal("pin was not persisted")
	}
}

func TestMobileTLSConfigCreatesIdentity(t *testing.T) {
	dir := t.TempDir()
	st, err := loadTrustStore(filepath.Join(dir, "trusted_server.json"))
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := mobileTLSConfig(dir, "10.0.0.2", st)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.VerifyPeerCertificate == nil || !cfg.InsecureSkipVerify {
		t.Fatal("custom fingerprint verifier not installed")
	}
	if _, err := os.Stat(filepath.Join(dir, "tls", "client.pem")); err != nil {
		t.Fatalf("client identity not created: %v", err)
	}
}
```

- [ ] **Step 2: 运行确认失败**

Run: `go test ./mobile/ -run "TestTrustStore|TestMobileTLS" -v`
Expected: FAIL — `undefined: loadTrustStore` 等

- [ ] **Step 3: 实现 bridge 接口与信任配置**

创建 `mobile/bridge.go`：

```go
package mobile

// Bridge is implemented by the Android Kotlin layer.
type Bridge interface {
	ScreenWidth() int
	ScreenHeight() int
	MoveCursor(x, y int)
	MouseDown(button int)
	MouseUp(button int)
	Wheel(dx, dy int)
	SynthesizeKey(keyID uint32, mask uint16, keyUp, isRepeat bool)
	ReleaseAllKeys()
	ActiveModifiers() uint16
	Clipboard(format uint32) []byte
	SetClipboard(format uint32, data []byte)
	SetPointerVisible(visible bool)
	Log(message string)
}

// StatusListener receives session state transitions.
type StatusListener interface {
	OnStatus(state, detail string)
}

// Config holds the manual connection settings from the Android UI.
type Config struct {
	Host    string
	Port    int
	Name    string
	DataDir string
}
```

创建 `mobile/config.go`：

```go
package mobile

import (
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/lan-mouse/lan-mouse/internal/secure"
)

var errFingerprintChanged = errors.New("server certificate fingerprint changed")

type trustStore struct {
	mu       sync.Mutex
	path     string
	pins     map[string]string
	changed  string
	onNewPin func(host, fp string)
}

func loadTrustStore(path string) (*trustStore, error) {
	t := &trustStore{path: path, pins: map[string]string{}}
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return t, nil
		}
		return nil, err
	}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &t.pins); err != nil {
			return nil, fmt.Errorf("trust store: %w", err)
		}
	}
	return t, nil
}

func (t *trustStore) saveLocked() error {
	if err := os.MkdirAll(filepath.Dir(t.path), 0o700); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(t.pins, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(t.path, raw, 0o600)
}

func (t *trustStore) verify(host string, rawCerts [][]byte) error {
	if len(rawCerts) == 0 {
		return fmt.Errorf("peer did not present a certificate")
	}
	sum := sha256.Sum256(rawCerts[0])
	fp := strings.ToUpper(hex.EncodeToString(sum[:]))
	t.mu.Lock()
	defer t.mu.Unlock()
	if host == "" {
		host = "default"
	}
	stored, ok := t.pins[host]
	if ok && stored != fp {
		t.changed = host
		return errFingerprintChanged
	}
	if !ok {
		t.pins[host] = fp
		if err := t.saveLocked(); err != nil {
			return err
		}
		if t.onNewPin != nil {
			t.onNewPin(host, fp)
		}
	}
	return nil
}

func (t *trustStore) fingerprintChanged(host string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.changed != "" && (host == "" || t.changed == host)
}

func (t *trustStore) reset(host string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if host == "" {
		t.pins = map[string]string{}
	} else {
		delete(t.pins, host)
	}
	t.changed = ""
	return t.saveLocked()
}

func (t *trustStore) fingerprint(host string) string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.pins[host]
}

func mobileTLSConfig(dataDir, host string, store *trustStore) (*tls.Config, error) {
	id, err := secure.LoadOrCreate(filepath.Join(dataDir, "tls", "client.pem"), 2048)
	if err != nil {
		return nil, err
	}
	cfg := secure.ClientConfig(id, true)
	cfg.MinVersion = tls.VersionTLS12
	cfg.InsecureSkipVerify = true
	cfg.VerifyPeerCertificate = func(rawCerts [][]byte, _ [][]*x509.Certificate) error {
		return store.verify(host, rawCerts)
	}
	return cfg, nil
}
```

- [ ] **Step 4: 运行确认通过**

Run: `go test ./mobile/ -v`
Expected: PASS

- [ ] **Step 5: 提交**

```bash
git add mobile/bridge.go mobile/config.go mobile/config_test.go
git commit -m "feat(mobile): add config, TLS identity and TOFU trust store"
```

---

### Task 4: `mobile` Android 输入后端

**Files:**
- Create: `mobile/backend.go`
- Test: `mobile/backend_test.go`

- [ ] **Step 1: 写失败测试**

创建 `mobile/backend_test.go`：

```go
package mobile

import (
	"bytes"
	"errors"
	"image"
	"strings"
	"sync"
	"testing"

	"github.com/lan-mouse/lan-mouse/internal/input"
)

type recordBridge struct {
	mu      sync.Mutex
	moves   [][2]int
	buttons []string
	wheels  [][2]int
	keys    []input.KeyEvent
	visible []bool
	clip    []byte
	setClip []byte
	logs    []string
}

func (b *recordBridge) ScreenWidth() int  { return 100 }
func (b *recordBridge) ScreenHeight() int { return 200 }
func (b *recordBridge) MoveCursor(x, y int) {
	b.mu.Lock()
	b.moves = append(b.moves, [2]int{x, y})
	b.mu.Unlock()
}
func (b *recordBridge) MouseDown(button int) {
	b.mu.Lock()
	b.buttons = append(b.buttons, "down"+string(rune('0'+button)))
	b.mu.Unlock()
}
func (b *recordBridge) MouseUp(button int) {
	b.mu.Lock()
	b.buttons = append(b.buttons, "up"+string(rune('0'+button)))
	b.mu.Unlock()
}
func (b *recordBridge) Wheel(dx, dy int) {
	b.mu.Lock()
	b.wheels = append(b.wheels, [2]int{dx, dy})
	b.mu.Unlock()
}
func (b *recordBridge) SynthesizeKey(keyID uint32, mask uint16, keyUp, isRepeat bool) {
	b.mu.Lock()
	b.keys = append(b.keys, input.KeyEvent{KeyID: keyID, Mask: mask, KeyUp: keyUp, IsRepeat: isRepeat})
	b.mu.Unlock()
}
func (b *recordBridge) ReleaseAllKeys() {
	b.mu.Lock()
	b.buttons = append(b.buttons, "releaseAll")
	b.mu.Unlock()
}
func (b *recordBridge) ActiveModifiers() uint16 { return 0 }
func (b *recordBridge) Clipboard(format uint32) []byte {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]byte(nil), b.clip...)
}
func (b *recordBridge) SetClipboard(format uint32, data []byte) {
	b.mu.Lock()
	b.setClip = append([]byte(nil), data...)
	b.mu.Unlock()
}
func (b *recordBridge) SetPointerVisible(visible bool) {
	b.mu.Lock()
	b.visible = append(b.visible, visible)
	b.mu.Unlock()
}
func (b *recordBridge) Log(message string) {
	b.mu.Lock()
	b.logs = append(b.logs, message)
	b.mu.Unlock()
}

func TestAndroidBackendForwardsInput(t *testing.T) {
	rb := &recordBridge{clip: []byte("hello")}
	be := newAndroidBackend(rb)
	if got := be.Shape(); got != image.Rect(0, 0, 100, 200) {
		t.Fatalf("shape = %v", got)
	}
	if err := be.MoveCursor(150, -5); err != nil {
		t.Fatal(err)
	}
	if rb.moves[0] != [2]int{99, 0} {
		t.Fatalf("clamped move = %v", rb.moves[0])
	}
	_ = be.MoveRelative(-10, 5)
	if rb.moves[1] != [2]int{89, 5} {
		t.Fatalf("relative move = %v", rb.moves[1])
	}
	if x, y := be.CursorPos(); x != 89 || y != 5 {
		t.Fatalf("cursor = %d,%d", x, y)
	}
	_ = be.MouseDown(input.MouseButton(1))
	_ = be.MouseUp(input.MouseButton(1))
	_ = be.Wheel(0, -120)
	_ = be.SynthesizeKey(input.KeyEvent{KeyID: 0x61, Mask: 1})
	if len(rb.keys) != 1 || rb.keys[0].KeyID != 0x61 || rb.keys[0].Mask != 1 {
		t.Fatalf("keys = %+v", rb.keys)
	}
	if be.ActiveModifiers() != 1 {
		t.Fatalf("active modifiers = %d", be.ActiveModifiers())
	}
	_ = be.ReleaseAllKeys()
	if be.ActiveModifiers() != 0 {
		t.Fatal("modifiers not cleared")
	}
	if err := be.Enter(0); err != nil {
		t.Fatal(err)
	}
	_ = be.Leave()
	if len(rb.visible) != 2 || !rb.visible[0] || rb.visible[1] {
		t.Fatalf("pointer visibility = %v", rb.visible)
	}
	if len(rb.buttons) != 3 || rb.buttons[0] != "down1" || rb.buttons[1] != "up1" {
		t.Fatalf("buttons = %v", rb.buttons)
	}
}

func TestAndroidBackendClipboard(t *testing.T) {
	rb := &recordBridge{clip: []byte("hello")}
	be := newAndroidBackend(rb)
	data, err := be.Clipboard(input.FormatText)
	if err != nil || string(data) != "hello" {
		t.Fatalf("clipboard = %q, %v", data, err)
	}
	if _, err := be.Clipboard(input.FormatHTML); !errors.Is(err, input.ErrUnsupported) {
		t.Fatalf("html clipboard err = %v", err)
	}
	if err := be.SetClipboard(input.FormatText, []byte("world")); err != nil {
		t.Fatal(err)
	}
	if string(rb.setClip) != "world" {
		t.Fatalf("set clipboard = %q", rb.setClip)
	}
	big := bytes.Repeat([]byte("x"), maxMobileClipboard+1)
	if err := be.SetClipboard(input.FormatText, big); !errors.Is(err, input.ErrUnsupported) {
		t.Fatalf("oversize set err = %v", err)
	}
	rb.clip = big
	if _, err := be.Clipboard(input.FormatText); !errors.Is(err, input.ErrUnsupported) {
		t.Fatalf("oversize get err = %v", err)
	}
	if len(rb.logs) == 0 || !strings.Contains(rb.logs[0], "clipboard") {
		t.Fatalf("expected clipboard log, got %v", rb.logs)
	}
	ch := be.ClipboardChanged()
	be.notifyClipboard(input.FormatText)
	select {
	case id := <-ch:
		if id != input.FormatText {
			t.Fatalf("clipboard id = %d", id)
		}
	default:
		t.Fatal("clipboard change not delivered")
	}
}
```

- [ ] **Step 2: 运行确认失败**

Run: `go test ./mobile/ -run TestAndroidBackend -v`
Expected: FAIL — `undefined: newAndroidBackend`

- [ ] **Step 3: 实现 backend**

创建 `mobile/backend.go`：

```go
package mobile

import (
	"fmt"
	"image"
	"sync"

	"github.com/lan-mouse/lan-mouse/internal/input"
)

const maxMobileClipboard = 1 << 20

type androidBackend struct {
	bridge  Bridge
	mu      sync.Mutex
	x, y    int
	mask    uint16
	changed chan uint32
}

func newAndroidBackend(bridge Bridge) *androidBackend {
	b := &androidBackend{bridge: bridge, changed: make(chan uint32, 4)}
	b.x = b.width() / 2
	b.y = b.height() / 2
	return b
}

func (b *androidBackend) width() int {
	if w := b.bridge.ScreenWidth(); w > 0 {
		return w
	}
	return 1
}

func (b *androidBackend) height() int {
	if h := b.bridge.ScreenHeight(); h > 0 {
		return h
	}
	return 1
}

func (b *androidBackend) Start() error { return nil }
func (b *androidBackend) Stop() error  { return nil }

func (b *androidBackend) Shape() image.Rectangle {
	return image.Rect(0, 0, b.width(), b.height())
}

func (b *androidBackend) CursorPos() (int, int) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.x, b.y
}

func (b *androidBackend) clamp(x, y int) (int, int) {
	w, h := b.width(), b.height()
	if x < 0 {
		x = 0
	} else if x >= w {
		x = w - 1
	}
	if y < 0 {
		y = 0
	} else if y >= h {
		y = h - 1
	}
	return x, y
}

func (b *androidBackend) MoveCursor(x, y int) error {
	x, y = b.clamp(x, y)
	b.mu.Lock()
	b.x, b.y = x, y
	b.mu.Unlock()
	b.bridge.MoveCursor(x, y)
	return nil
}

func (b *androidBackend) MoveRelative(dx, dy int) error {
	b.mu.Lock()
	x, y := b.x+dx, b.y+dy
	b.mu.Unlock()
	return b.MoveCursor(x, y)
}

func (b *androidBackend) MouseDown(button input.MouseButton) error {
	b.bridge.MouseDown(int(button))
	return nil
}

func (b *androidBackend) MouseUp(button input.MouseButton) error {
	b.bridge.MouseUp(int(button))
	return nil
}

func (b *androidBackend) Wheel(dx, dy int) error {
	b.bridge.Wheel(dx, dy)
	return nil
}

func (b *androidBackend) SynthesizeKey(event input.KeyEvent) error {
	if !event.KeyUp {
		b.mu.Lock()
		b.mask = event.Mask
		b.mu.Unlock()
	}
	b.bridge.SynthesizeKey(event.KeyID, event.Mask, event.KeyUp, event.IsRepeat)
	return nil
}

func (b *androidBackend) ReleaseAllKeys() error {
	b.mu.Lock()
	b.mask = 0
	b.mu.Unlock()
	b.bridge.ReleaseAllKeys()
	return nil
}

func (b *androidBackend) ActiveModifiers() uint16 {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.mask
}

func (b *androidBackend) ToggleMask() uint16 { return b.ActiveModifiers() }

func (b *androidBackend) Clipboard(format uint32) ([]byte, error) {
	if format != input.FormatText {
		return nil, input.ErrUnsupported
	}
	data := b.bridge.Clipboard(format)
	if len(data) == 0 {
		return nil, input.ErrUnsupported
	}
	if len(data) > maxMobileClipboard {
		b.bridge.Log(fmt.Sprintf("clipboard text too large: %d bytes", len(data)))
		return nil, input.ErrUnsupported
	}
	return data, nil
}

func (b *androidBackend) SetClipboard(format uint32, data []byte) error {
	if format != input.FormatText {
		return input.ErrUnsupported
	}
	if len(data) == 0 {
		return nil
	}
	if len(data) > maxMobileClipboard {
		b.bridge.Log(fmt.Sprintf("remote clipboard text too large: %d bytes", len(data)))
		return input.ErrUnsupported
	}
	b.bridge.SetClipboard(format, data)
	return nil
}

func (b *androidBackend) ClipboardChanged() <-chan uint32 { return b.changed }

func (b *androidBackend) InputEvents() <-chan input.Event { return nil }

func (b *androidBackend) Enter(mask uint16) error {
	b.mu.Lock()
	b.mask = mask
	b.mu.Unlock()
	b.bridge.SetPointerVisible(true)
	return nil
}

func (b *androidBackend) Leave() error {
	b.bridge.SetPointerVisible(false)
	return nil
}

func (b *androidBackend) notifyClipboard(format uint32) {
	select {
	case b.changed <- format:
	default:
	}
}

func (b *androidBackend) releaseAll() {
	b.mu.Lock()
	b.mask = 0
	b.mu.Unlock()
	b.bridge.ReleaseAllKeys()
}
```

- [ ] **Step 4: 运行确认通过**

Run: `go test ./mobile/ -v`
Expected: PASS

- [ ] **Step 5: 提交**

```bash
git add mobile/backend.go mobile/backend_test.go
git commit -m "feat(mobile): implement Android input backend bridge"
```

---

### Task 5: `mobile` Session 生命周期与状态

**Files:**
- Create: `mobile/session.go`
- Test: `mobile/session_test.go`

- [ ] **Step 1: 写失败测试**

创建 `mobile/session_test.go`：

```go
package mobile

import (
	"path/filepath"
	"sync"
	"testing"
	"time"
)

type statusRecorder struct {
	mu     sync.Mutex
	states []string
	detail []string
}

func (r *statusRecorder) OnStatus(state, detail string) {
	r.mu.Lock()
	r.states = append(r.states, state)
	r.detail = append(r.detail, detail)
	r.mu.Unlock()
}

func (r *statusRecorder) last() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.states) == 0 {
		return ""
	}
	return r.states[len(r.states)-1]
}

func (r *statusRecorder) has(state string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, s := range r.states {
		if s == state {
			return true
		}
	}
	return false
}

func waitFor(t *testing.T, timeout time.Duration, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("condition not met before timeout")
}

func TestSessionValidation(t *testing.T) {
	s := NewSession(&recordBridge{})
	if msg := s.Start(Config{Host: "", DataDir: t.TempDir()}); msg == "" {
		t.Fatal("empty host must fail")
	}
	if msg := s.Start(Config{Host: "10.0.0.2", DataDir: ""}); msg == "" {
		t.Fatal("empty data dir must fail")
	}
	if s.Status() != "stopped" {
		t.Fatalf("status = %s", s.Status())
	}
}

func TestSessionReconnectsAndStops(t *testing.T) {
	dir := t.TempDir()
	s := NewSession(&recordBridge{})
	rec := &statusRecorder{}
	s.SetStatusListener(rec)
	if msg := s.Start(Config{Host: "127.0.0.1", Port: 1, Name: "Android", DataDir: dir}); msg != "" {
		t.Fatalf("start: %s", msg)
	}
	if msg := s.Start(Config{Host: "127.0.0.1", Port: 1, Name: "Android", DataDir: dir}); msg == "" {
		t.Fatal("second start must fail")
	}
	waitFor(t, 5*time.Second, func() bool { return rec.last() == "reconnecting" })
	s.Stop()
	if s.Status() != "stopped" {
		t.Fatalf("status after stop = %s", s.Status())
	}
	if !rec.has("connecting") || !rec.has("stopped") {
		t.Fatalf("states = %v", rec.states)
	}
	if _, err := filepath.Glob(filepath.Join(dir, "tls", "*")); err != nil {
		t.Fatal(err)
	}
}

func TestSessionNotifyClipboard(t *testing.T) {
	rb := &recordBridge{clip: []byte("abc")}
	s := NewSession(rb)
	ch := s.backend.ClipboardChanged()
	s.NotifyClipboardChanged()
	select {
	case id := <-ch:
		if id != 0 {
			t.Fatalf("id = %d", id)
		}
	default:
		t.Fatal("no clipboard notification")
	}
}
```

- [ ] **Step 2: 运行确认失败**

Run: `go test ./mobile/ -run TestSession -v`
Expected: FAIL — `undefined: NewSession`

- [ ] **Step 3: 实现 Session**

创建 `mobile/session.go`：

```go
package mobile

import (
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/lan-mouse/lan-mouse/internal/client"
	"github.com/lan-mouse/lan-mouse/internal/config"
	"github.com/lan-mouse/lan-mouse/internal/input"
	"github.com/lan-mouse/lan-mouse/internal/logging"
)

// Session owns one Android client connection lifecycle.
type Session struct {
	mu       sync.Mutex
	bridge   Bridge
	backend  *androidBackend
	listener StatusListener
	client   *client.Client
	store    *trustStore
	host     string
	state    string
	running  bool
	stopCh   chan struct{}
	done     chan struct{}
}

func NewSession(bridge Bridge) *Session {
	return &Session{bridge: bridge, backend: newAndroidBackend(bridge), state: "stopped"}
}

func (s *Session) SetStatusListener(l StatusListener) {
	s.mu.Lock()
	s.listener = l
	s.mu.Unlock()
}

func (s *Session) Status() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state
}

func (s *Session) setStatus(state, detail string) {
	s.mu.Lock()
	s.state = state
	l := s.listener
	s.mu.Unlock()
	if l != nil {
		l.OnStatus(state, detail)
	}
}

func (s *Session) Start(cfg Config) string {
	host := strings.TrimSpace(cfg.Host)
	if host == "" {
		return "server address is required"
	}
	if cfg.DataDir == "" {
		return "data dir is required"
	}
	if cfg.Port <= 0 {
		cfg.Port = 24800
	}
	if strings.TrimSpace(cfg.Name) == "" {
		cfg.Name = "Android"
	}

	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return "session already running"
	}
	s.running = true
	s.host = host
	s.mu.Unlock()

	fail := func(err error) string {
		s.mu.Lock()
		s.running = false
		s.mu.Unlock()
		s.setStatus("stopped", err.Error())
		return err.Error()
	}

	store, err := loadTrustStore(filepath.Join(cfg.DataDir, "trusted_server.json"))
	if err != nil {
		return fail(err)
	}
	store.onNewPin = func(host, fp string) {
		s.setStatus("waiting_peer", "confirm on PC: "+fp)
	}
	tlsCfg, err := mobileTLSConfig(cfg.DataDir, host, store)
	if err != nil {
		return fail(err)
	}
	log := logging.NewWithBuffer("info", filepath.Join(cfg.DataDir, "lan-mouse.log"), logging.NewBuffer(500))
	settings := config.New()
	settings.Set(config.KeySecurityTLS, "true")
	settings.Set(config.KeySecurityCheckPeers, "true")
	settings.Set(config.KeyServerEnableClipboard, "true")
	settings.Set(config.KeyCoreQuic, "true")

	stopCh := make(chan struct{})
	done := make(chan struct{})
	s.mu.Lock()
	s.store = store
	s.stopCh = stopCh
	s.done = done
	s.mu.Unlock()

	s.setStatus("connecting", host)
	cl := client.New(client.Options{
		Settings: settings, Input: s.backend, Log: log,
		ServerHosts: []string{host}, Port: cfg.Port, TLSConfig: tlsCfg,
		QUIC: true, Name: cfg.Name,
		ReconnectMin: time.Second, ReconnectMax: 10 * time.Second,
		OnError: func(err error) { s.onClientError(host, err) },
	})
	s.mu.Lock()
	s.client = cl
	s.mu.Unlock()

	go func() {
		defer close(done)
		if err := cl.Run(); err != nil {
			s.onClientError(host, err)
		}
	}()
	go s.monitor(cl, host, stopCh)
	return ""
}

func (s *Session) monitor(cl *client.Client, host string, stopCh <-chan struct{}) {
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	connected := false
	for {
		select {
		case <-stopCh:
			return
		case <-ticker.C:
			s.mu.Lock()
			store := s.store
			running := s.running
			s.mu.Unlock()
			if !running {
				return
			}
			if store != nil && store.fingerprintChanged(host) {
				s.setStatus("fingerprint_changed", "server certificate changed; reset trust")
				cl.Stop()
				return
			}
			now := cl.Connected()
			if now && !connected {
				connected = true
				s.setStatus("connected", host)
			} else if !now && connected {
				connected = false
				s.setStatus("reconnecting", host)
			}
		}
	}
}

func (s *Session) onClientError(host string, err error) {
	if err == nil {
		return
	}
	s.mu.Lock()
	store := s.store
	running := s.running
	cl := s.client
	s.mu.Unlock()
	if !running {
		return
	}
	if store != nil && store.fingerprintChanged(host) {
		s.setStatus("fingerprint_changed", "server certificate changed; reset trust")
		if cl != nil {
			cl.Stop()
		}
		return
	}
	lower := strings.ToLower(err.Error())
	if strings.Contains(lower, "server refused") ||
		strings.Contains(lower, "rejected") ||
		strings.Contains(lower, "bad certificate") ||
		strings.Contains(lower, "unknown ca") ||
		strings.Contains(lower, "alert") {
		s.setStatus("rejected", err.Error())
		return
	}
	s.setStatus("reconnecting", err.Error())
}

func (s *Session) Stop() {
	s.mu.Lock()
	if !s.running {
		s.mu.Unlock()
		return
	}
	s.running = false
	cl := s.client
	stopCh := s.stopCh
	done := s.done
	s.client = nil
	s.mu.Unlock()
	if stopCh != nil {
		close(stopCh)
	}
	if cl != nil {
		cl.Stop()
	}
	if done != nil {
		<-done
	}
	s.backend.releaseAll()
	s.setStatus("stopped", "")
}

func (s *Session) ResetTrust() {
	s.mu.Lock()
	store := s.store
	host := s.host
	s.mu.Unlock()
	if store != nil {
		if err := store.reset(host); err != nil {
			s.setStatus("stopped", err.Error())
			return
		}
	}
	s.setStatus("stopped", "trust reset")
}

func (s *Session) NotifyClipboardChanged() {
	s.backend.notifyClipboard(input.FormatText)
}
```

- [ ] **Step 4: 运行确认通过**

Run: `go test ./...`
Expected: PASS（全部测试）

- [ ] **Step 5: 提交**

```bash
git add mobile/session.go mobile/session_test.go
git commit -m "feat(mobile): add session lifecycle and status callbacks"
```

---

### Task 6: Android Gradle 工程骨架与构建目标

**Files:**
- Create: `android/settings.gradle.kts`
- Create: `android/build.gradle.kts`
- Create: `android/gradle.properties`
- Create: `android/app/build.gradle.kts`
- Create: `android/app/src/main/AndroidManifest.xml`
- Create: `android/app/src/main/res/xml/accessibility_service_config.xml`
- Create: `android/app/src/main/java/com/lanmouse/MainActivity.kt`（临时占位，Task 9 替换）
- Create: `android/app/src/main/java/com/lanmouse/ForegroundService.kt`（临时占位，Task 9 替换）
- Create: `android/app/src/main/java/com/lanmouse/MouseAccessibilityService.kt`（临时占位，Task 8 替换）
- Modify: `Makefile`

- [ ] **Step 1: 创建 Gradle 配置**

`android/settings.gradle.kts`：

```kotlin
pluginManagement {
    repositories { google(); mavenCentral(); gradlePluginPortal() }
}
dependencyResolutionManagement {
    repositoriesMode.set(RepositoriesMode.FAIL_ON_PROJECT_REPOS)
    repositories { google(); mavenCentral() }
}
rootProject.name = "lan-mouse-android"
include(":app")
```

`android/build.gradle.kts`：

```kotlin
plugins {
    id("com.android.application") version "8.13.0" apply false
    id("org.jetbrains.kotlin.android") version "2.2.21" apply false
}
```

`android/gradle.properties`：

```
org.gradle.jvmargs=-Xmx2048m
android.useAndroidX=false
```

`android/app/build.gradle.kts`：

```kotlin
plugins {
    id("com.android.application")
    id("org.jetbrains.kotlin.android")
}

android {
    namespace = "com.lanmouse"
    compileSdk = 35
    buildToolsVersion = "36.0.0"

    defaultConfig {
        applicationId = "com.lanmouse"
        minSdk = 26
        targetSdk = 35
        versionCode = 1
        versionName = "0.1.0"
    }
    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
    kotlinOptions { jvmTarget = "17" }
}

dependencies {
    implementation(files("libs/mobile.aar"))
    testImplementation("junit:junit:4.13.2")
}
```

- [ ] **Step 2: 创建 Manifest 与无障碍配置**

`android/app/src/main/AndroidManifest.xml`：

```xml
<?xml version="1.0" encoding="utf-8"?>
<manifest xmlns:android="http://schemas.android.com/apk/res/android">
    <uses-permission android:name="android.permission.INTERNET" />
    <uses-permission android:name="android.permission.ACCESS_NETWORK_STATE" />
    <uses-permission android:name="android.permission.FOREGROUND_SERVICE" />
    <uses-permission android:name="android.permission.FOREGROUND_SERVICE_CONNECTED_DEVICE" />
    <uses-permission android:name="android.permission.POST_NOTIFICATIONS" />
    <application android:label="Lan Mouse" android:theme="@android:style/Theme.Material.Light">
        <activity android:name=".MainActivity" android:exported="true">
            <intent-filter>
                <action android:name="android.intent.action.MAIN" />
                <category android:name="android.intent.category.LAUNCHER" />
            </intent-filter>
        </activity>
        <service
            android:name=".ForegroundService"
            android:exported="false"
            android:foregroundServiceType="connectedDevice" />
        <service
            android:name=".MouseAccessibilityService"
            android:exported="false"
            android:permission="android.permission.BIND_ACCESSIBILITY_SERVICE">
            <intent-filter>
                <action android:name="android.accessibilityservice.AccessibilityService" />
            </intent-filter>
            <meta-data
                android:name="android.accessibilityservice"
                android:resource="@xml/accessibility_service_config" />
        </service>
    </application>
</manifest>
```

`android/app/src/main/res/xml/accessibility_service_config.xml`：

```xml
<?xml version="1.0" encoding="utf-8"?>
<accessibility-service xmlns:android="http://schemas.android.com/apk/res/android"
    android:accessibilityEventTypes="typeWindowStateChanged|typeViewFocused"
    android:accessibilityFeedbackType="feedbackGeneric"
    android:accessibilityFlags="flagDefault|flagRetrieveInteractiveWindows"
    android:canPerformGestures="true"
    android:canRetrieveWindowContent="true"
    android:notificationTimeout="50" />
```

- [ ] **Step 3: 创建占位 Kotlin 类**

`android/app/src/main/java/com/lanmouse/MainActivity.kt`：

```kotlin
package com.lanmouse

import android.app.Activity
import android.os.Bundle

class MainActivity : Activity() {
    override fun onCreate(savedInstanceState: Bundle?) { super.onCreate(savedInstanceState) }
}
```

`android/app/src/main/java/com/lanmouse/ForegroundService.kt`：

```kotlin
package com.lanmouse

import android.app.Service
import android.content.Intent
import android.os.IBinder

class ForegroundService : Service() {
    override fun onBind(intent: Intent?): IBinder? = null
}
```

`android/app/src/main/java/com/lanmouse/MouseAccessibilityService.kt`：

```kotlin
package com.lanmouse

import android.accessibilityservice.AccessibilityService
import android.view.accessibility.AccessibilityEvent

class MouseAccessibilityService : AccessibilityService() {
    override fun onAccessibilityEvent(event: AccessibilityEvent?) {}
    override fun onInterrupt() {}
}
```

- [ ] **Step 4: 生成 Gradle wrapper 并构建**

```bash
cd android
GRADLE=$(find "$HOME/.gradle/wrapper/dists" -path '*/gradle-9.6.0/bin/gradle' | head -1)
JAVA_HOME="$JAVA_HOME" "$GRADLE" wrapper --gradle-version 8.14.3
./gradlew --version
cd ..
```

Expected: 生成 `android/gradlew`、`android/gradle/wrapper/gradle-wrapper.jar` 与 `.properties`，打印 Gradle 8.14.3。若 wrapper 下载失败检查网络或改用本机已有 Gradle 8.14.3。

- [ ] **Step 5: 更新 Makefile**

在 `Makefile` 顶部 `CGO_ENABLED ?= 0` 之后追加：

```make
GOMOBILE ?= gomobile
ANDROID_HOME ?= $(LOCALAPPDATA)/Android/Sdk
ANDROID_JAVA_HOME ?= $(LOCALAPPDATA)/Programs/Android Studio/jbr
JAVAPKG ?= com.lanmouse
```

注意：`gomobile` 必须已在 `PATH` 中（Git Bash 下先执行 `export PATH="$PATH:$(go env GOPATH)/bin"`，或把 `GOMOBILE` 显式传给 make）。

把 `.PHONY` 行改为：

```make
.PHONY: all build build-all test vet clean list-platforms android mobile-aar FORCE
```

在 `list-platforms:` 目标之前追加：

```make
mobile-aar:
	@mkdir -p android/app/libs
	$(GOMOBILE) bind -target=android -androidapi 26 -javapkg=$(JAVAPKG) -o android/app/libs/mobile.aar ./mobile

android: mobile-aar
	cd android && JAVA_HOME="$(ANDROID_JAVA_HOME)" ANDROID_HOME="$(ANDROID_HOME)" ./gradlew assembleDebug
```

- [ ] **Step 6: 构建 APK 并提交**

```bash
export ANDROID_HOME="$LOCALAPPDATA/Android/Sdk"
export JAVA_HOME="$LOCALAPPDATA/Programs/Android Studio/jbr"
export PATH="$PATH:$(go env GOPATH)/bin"
make android
ls android/app/build/outputs/apk/debug/app-debug.apk
```

Expected: 生成 `app-debug.apk`。

```bash
git add Makefile android/settings.gradle.kts android/build.gradle.kts android/gradle.properties \
  android/gradlew android/gradlew.bat android/gradle/wrapper \
  android/app/build.gradle.kts android/app/src/main/AndroidManifest.xml \
  android/app/src/main/res/xml/accessibility_service_config.xml \
  android/app/src/main/java/com/lanmouse/MainActivity.kt \
  android/app/src/main/java/com/lanmouse/ForegroundService.kt \
  android/app/src/main/java/com/lanmouse/MouseAccessibilityService.kt
git commit -m "build(android): add Gradle project scaffold and make target"
```

---

### Task 7: Kotlin 纯逻辑单元（键映射、文本缓冲、剪贴板防回环、滚轮换算）

**Files:**
- Create: `android/app/src/main/java/com/lanmouse/KeyMap.kt`
- Create: `android/app/src/main/java/com/lanmouse/TextBuffer.kt`
- Create: `android/app/src/main/java/com/lanmouse/ClipboardGuard.kt`
- Create: `android/app/src/main/java/com/lanmouse/GestureMath.kt`
- Test: `android/app/src/test/java/com/lanmouse/MappingTest.kt`

- [ ] **Step 1: 写失败测试**

创建 `android/app/src/test/java/com/lanmouse/MappingTest.kt`：

```kotlin
package com.lanmouse

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class MappingTest {
    @Test fun mapsShiftedLettersAndSymbols() {
        assertEquals("a", KeyMap.map(0x61, 0)?.text)
        assertEquals("A", KeyMap.map(0x61, KeyMap.SHIFT)?.text)
        assertEquals("!", KeyMap.map('1'.code, KeyMap.SHIFT)?.text)
        assertEquals(" ", KeyMap.map(' '.code, 0)?.text)
    }

    @Test fun mapsControlKeys() {
        assertEquals(KeyMap.Control.BACKSPACE, KeyMap.map(0xEF08, 0)?.control)
        assertEquals(KeyMap.Control.ENTER, KeyMap.map(0xEF0D, 0)?.control)
        assertEquals(KeyMap.Control.ESC, KeyMap.map(0xEF1B, 0)?.control)
        assertEquals(KeyMap.Control.LEFT, KeyMap.map(0xEF51, 0)?.control)
        assertNull(KeyMap.map(0xEFBE, 0))
    }

    @Test fun mapsCtrlCombos() {
        assertEquals(KeyMap.CtrlCombo.COPY, KeyMap.map('c'.code, KeyMap.CTRL)?.ctrlCombo)
        assertEquals(KeyMap.CtrlCombo.PASTE, KeyMap.map('v'.code, KeyMap.CTRL)?.ctrlCombo)
        assertEquals(KeyMap.CtrlCombo.SELECT_ALL, KeyMap.map('a'.code, KeyMap.CTRL)?.ctrlCombo)
        assertNull(KeyMap.map('c'.code, KeyMap.CTRL or KeyMap.SHIFT))
    }

    @Test fun textBufferTakesAndClears() {
        val b = TextBuffer()
        b.append("he")
        b.append("llo")
        assertEquals("hello", b.take())
        assertTrue(b.isEmpty())
        assertEquals("", b.take())
        b.append("x")
        b.clear()
        assertTrue(b.isEmpty())
    }

    @Test fun clipboardGuardSuppressesSelfWritesWithinWindow() {
        val g = ClipboardGuard(300)
        g.recordWrite("abc", 1000)
        assertTrue(g.shouldSuppress("abc", 1100))
        assertTrue(g.shouldSuppress("abc", 1300))
        assertFalse(g.shouldSuppress("abc", 1301))
        assertFalse(g.shouldSuppress("other", 1100))
    }

    @Test fun scrollDirectionAndClamp() {
        val down = GestureMath.scrollEndpoints(0, 120, 500, 500, 1000, 2000)
        assertTrue(down[3] < down[1])
        assertEquals(500f, down[0])
        val up = GestureMath.scrollEndpoints(0, -120, 500, 500, 1000, 2000)
        assertTrue(up[3] > up[1])
        val right = GestureMath.scrollEndpoints(120, 0, 500, 500, 1000, 2000)
        assertTrue(right[2] < right[0])
        val edge = GestureMath.scrollEndpoints(0, 120, 0, 0, 1000, 2000)
        assertTrue(edge[1] >= 0f && edge[3] >= 0f)
    }
}
```

- [ ] **Step 2: 运行确认失败**

Run: `cd android && ./gradlew :app:testDebugUnitTest --tests com.lanmouse.MappingTest`
Expected: FAIL — 未解析的 `KeyMap` 等

- [ ] **Step 3: 实现四个纯 Kotlin 类**

`KeyMap.kt`：

```kotlin
package com.lanmouse

object KeyMap {
    const val SHIFT = 0x0001
    const val CTRL = 0x0002

    enum class Control { BACKSPACE, ENTER, ESC, LEFT, UP, RIGHT, DOWN, HOME, END, TAB, DELETE }
    enum class CtrlCombo { COPY, PASTE, SELECT_ALL }
    data class Mapping(val text: String? = null, val control: Control? = null, val ctrlCombo: CtrlCombo? = null)

    private val shifted = mapOf(
        '1' to '!', '2' to '@', '3' to '#', '4' to '$', '5' to '%',
        '6' to '^', '7' to '&', '8' to '*', '9' to '(', '0' to ')',
        '-' to '_', '=' to '+', '[' to '{', ']' to '}', '\\' to '|',
        ';' to ':', '\'' to '"', ',' to '<', '.' to '>', '/' to '?', '`' to '~'
    )

    fun map(keyId: Int, mask: Int): Mapping? {
        val ctrl = mask and CTRL != 0
        val shift = mask and SHIFT != 0
        if (ctrl) {
            if (keyId !in 0x20..0x7e) return null
            if (shift) return null
            return when (keyId.toChar().lowercaseChar()) {
                'c' -> Mapping(ctrlCombo = CtrlCombo.COPY)
                'v' -> Mapping(ctrlCombo = CtrlCombo.PASTE)
                'a' -> Mapping(ctrlCombo = CtrlCombo.SELECT_ALL)
                else -> null
            }
        }
        return when (keyId) {
            0xEF08 -> Mapping(control = Control.BACKSPACE)
            0xEF09 -> Mapping(control = Control.TAB)
            0xEF0D -> Mapping(control = Control.ENTER)
            0xEF1B -> Mapping(control = Control.ESC)
            0xEF50 -> Mapping(control = Control.HOME)
            0xEF51 -> Mapping(control = Control.LEFT)
            0xEF52 -> Mapping(control = Control.UP)
            0xEF53 -> Mapping(control = Control.RIGHT)
            0xEF54 -> Mapping(control = Control.DOWN)
            0xEF57 -> Mapping(control = Control.END)
            0xEFFF -> Mapping(control = Control.DELETE)
            else -> if (keyId in 0x20..0x7e) {
                val base = keyId.toChar()
                val ch = when {
                    base == ' ' -> ' '
                    shift && base in 'a'..'z' -> base.uppercaseChar()
                    shift -> shifted[base] ?: base
                    base in 'A'..'Z' -> base.lowercaseChar()
                    else -> base
                }
                Mapping(text = ch.toString())
            } else null
        }
    }
}
```

`TextBuffer.kt`：

```kotlin
package com.lanmouse

class TextBuffer {
    private val sb = StringBuilder()
    fun append(s: String) { sb.append(s) }
    fun take(): String {
        val out = sb.toString()
        sb.setLength(0)
        return out
    }
    fun clear() { sb.setLength(0) }
    fun isEmpty(): Boolean = sb.isEmpty()
}
```

`ClipboardGuard.kt`：

```kotlin
package com.lanmouse

class ClipboardGuard(private val windowMillis: Long = 300) {
    private var lastText: String? = null
    private var lastWriteAt: Long = 0

    fun recordWrite(text: String, nowMillis: Long) {
        lastText = text
        lastWriteAt = nowMillis
    }

    fun shouldSuppress(text: String, nowMillis: Long): Boolean {
        val t = lastText ?: return false
        val delta = nowMillis - lastWriteAt
        return t == text && delta in 0..windowMillis
    }

    fun clear() {
        lastText = null
        lastWriteAt = 0
    }
}
```

`GestureMath.kt`：

```kotlin
package com.lanmouse

import kotlin.math.abs

object GestureMath {
    fun clamp(v: Int, min: Int, max: Int): Int = if (v < min) min else if (v > max) max else v

    fun scrollEndpoints(dx: Int, dy: Int, cx: Int, cy: Int, width: Int, height: Int): FloatArray {
        if (dx == 0 && dy == 0) return floatArrayOf(cx.toFloat(), cy.toFloat(), cx.toFloat(), cy.toFloat())
        if (abs(dy) >= abs(dx)) {
            val dist = abs(dy).coerceIn(40, maxOf(40, height / 2)).toFloat()
            val half = minOf(dist, height * 0.45f) / 2f
            val dir = if (dy > 0) -1f else 1f
            val sy = clamp((cy - dir * half).toInt(), 0, height - 1).toFloat()
            val ey = clamp((cy + dir * half).toInt(), 0, height - 1).toFloat()
            return floatArrayOf(cx.toFloat(), sy, cx.toFloat(), ey)
        }
        val dist = abs(dx).coerceIn(40, maxOf(40, width / 2)).toFloat()
        val half = minOf(dist, width * 0.45f) / 2f
        val dir = if (dx > 0) -1f else 1f
        val sx = clamp((cx - dir * half).toInt(), 0, width - 1).toFloat()
        val ex = clamp((cx + dir * half).toInt(), 0, width - 1).toFloat()
        return floatArrayOf(sx, cy.toFloat(), ex, cy.toFloat())
    }
}
```

- [ ] **Step 4: 运行确认通过**

Run: `cd android && ./gradlew :app:testDebugUnitTest`
Expected: PASS

- [ ] **Step 5: 提交**

```bash
git add android/app/src/main/java/com/lanmouse/KeyMap.kt \
  android/app/src/main/java/com/lanmouse/TextBuffer.kt \
  android/app/src/main/java/com/lanmouse/ClipboardGuard.kt \
  android/app/src/main/java/com/lanmouse/GestureMath.kt \
  android/app/src/test/java/com/lanmouse/MappingTest.kt
git commit -m "feat(android): add key mapping, text buffer and gesture math"
```

---

### Task 8: 剪贴板桥、虚拟光标、无障碍手势与文本注入

**Files:**
- Create: `android/app/src/main/java/com/lanmouse/ClipboardBridge.kt`
- Create: `android/app/src/main/java/com/lanmouse/CursorOverlay.kt`
- Create: `android/app/src/main/java/com/lanmouse/TextInjector.kt`
- Rewrite: `android/app/src/main/java/com/lanmouse/MouseAccessibilityService.kt`

- [ ] **Step 1: 实现 ClipboardBridge**

创建 `ClipboardBridge.kt`：

```kotlin
package com.lanmouse

import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import android.os.Handler
import android.os.Looper

object ClipboardBridge {
    private var appContext: Context? = null
    private var cm: ClipboardManager? = null
    private var listener: ClipboardManager.OnPrimaryClipChangedListener? = null
    private var onLocalChange: (() -> Unit)? = null
    private val guard = ClipboardGuard()
    private val main = Handler(Looper.getMainLooper())
    @Volatile private var cachedText: String? = null

    fun start(context: Context, onLocalChange: () -> Unit) {
        stop()
        appContext = context.applicationContext
        cm = appContext?.getSystemService(Context.CLIPBOARD_SERVICE) as? ClipboardManager
        this.onLocalChange = onLocalChange
        val l = ClipboardManager.OnPrimaryClipChangedListener {
            val text = readSystemText() ?: return@OnPrimaryClipChangedListener
            cachedText = text
            if (guard.shouldSuppress(text, System.currentTimeMillis())) return@OnPrimaryClipChangedListener
            this.onLocalChange?.invoke()
        }
        listener = l
        cm?.addPrimaryClipChangedListener(l)
    }

    fun stop() {
        val l = listener
        if (l != null) cm?.removePrimaryClipChangedListener(l)
        listener = null
        onLocalChange = null
    }

    private fun readSystemText(): String? {
        val c = cm ?: return null
        if (!c.hasPrimaryClip()) return null
        val item = c.primaryClip?.getItemAt(0) ?: return null
        val ctx = appContext ?: return item.text?.toString()
        return item.text?.toString() ?: item.coerceToText(ctx)?.toString()
    }

    fun readText(): String? = cachedText ?: readSystemText()

    fun setText(text: String) {
        cachedText = text
        guard.recordWrite(text, System.currentTimeMillis())
        val c = cm ?: return
        c.setPrimaryClip(ClipData.newPlainText("lan-mouse", text))
    }
}
```

- [ ] **Step 2: 实现 CursorOverlay**

创建 `CursorOverlay.kt`：

```kotlin
package com.lanmouse

import android.accessibilityservice.AccessibilityService
import android.content.Context
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.Paint
import android.graphics.PixelFormat
import android.view.Gravity
import android.view.View
import android.view.WindowManager

class CursorOverlay(private val service: AccessibilityService) {
    private val wm = service.getSystemService(WindowManager::class.java)
    private val size = (24 * service.resources.displayMetrics.density).toInt().coerceAtLeast(12)
    private val view = PointerView(service)
    private val params = WindowManager.LayoutParams(
        size, size,
        WindowManager.LayoutParams.TYPE_ACCESSIBILITY_OVERLAY,
        WindowManager.LayoutParams.FLAG_NOT_FOCUSABLE or
            WindowManager.LayoutParams.FLAG_NOT_TOUCHABLE or
            WindowManager.LayoutParams.FLAG_LAYOUT_NO_LIMITS,
        PixelFormat.TRANSLUCENT
    ).apply { gravity = Gravity.TOP or Gravity.START }
    private var visible = false
    private var lastX = 0
    private var lastY = 0

    fun show() {
        if (visible) return
        params.x = lastX - size / 2
        params.y = lastY - size / 2
        runCatching { wm.addView(view, params) }
        visible = true
    }

    fun hide() {
        if (!visible) return
        runCatching { wm.removeView(view) }
        visible = false
    }

    fun move(x: Int, y: Int) {
        lastX = x
        lastY = y
        params.x = x - size / 2
        params.y = y - size / 2
        if (visible) runCatching { wm.updateViewLayout(view, params) }
    }

    private class PointerView(context: Context) : View(context) {
        private val paint = Paint(Paint.ANTI_ALIAS_FLAG).apply { style = Paint.Style.FILL }
        override fun onDraw(canvas: Canvas) {
            super.onDraw(canvas)
            val r = width / 2f
            paint.color = Color.argb(160, 0, 0, 0)
            canvas.drawCircle(r, r, r, paint)
            paint.color = Color.WHITE
            canvas.drawCircle(r, r, r * 0.55f, paint)
        }
    }
}
```

- [ ] **Step 3: 实现 TextInjector**

创建 `TextInjector.kt`：

```kotlin
package com.lanmouse

import android.os.Build
import android.os.Bundle
import android.os.Handler
import android.os.Looper
import android.view.accessibility.AccessibilityNodeInfo

class TextInjector(private val service: MouseAccessibilityService) {
    private val buffer = TextBuffer()
    private val main = Handler(Looper.getMainLooper())
    private val flushRunnable = Runnable { flushText() }

    fun onKey(keyId: Int, mask: Int, keyUp: Boolean, isRepeat: Boolean) {
        if (keyUp) return
        val mapping = KeyMap.map(keyId, mask) ?: return
        when {
            mapping.ctrlCombo != null -> { flushText(); handleCtrl(mapping.ctrlCombo) }
            mapping.control != null -> { flushText(); handleControl(mapping.control) }
            mapping.text != null && !isRepeat -> {
                buffer.append(mapping.text)
                main.removeCallbacks(flushRunnable)
                main.postDelayed(flushRunnable, 50)
            }
        }
    }

    fun clear() {
        main.removeCallbacks(flushRunnable)
        buffer.clear()
    }

    private fun flushText() {
        val s = buffer.take()
        if (s.isEmpty()) return
        val node = service.focusedEditable() ?: return
        insertIntoNode(node, s)
    }

    private fun insertIntoNode(node: AccessibilityNodeInfo, s: String) {
        val existing = node.text?.toString() ?: ""
        val sel = node.selectionStart.coerceIn(0, existing.length)
        val end = node.selectionEnd.coerceIn(sel, existing.length)
        val updated = existing.substring(0, sel) + s + existing.substring(end)
        if (!setText(node, updated, sel + s.length)) {
            ClipboardBridge.setText(s)
            node.performAction(AccessibilityNodeInfo.ACTION_PASTE)
        }
    }

    private fun setText(node: AccessibilityNodeInfo, text: String, cursor: Int): Boolean {
        val args = Bundle()
        args.putCharSequence(AccessibilityNodeInfo.ACTION_ARGUMENT_SET_TEXT_CHARSEQUENCE, text)
        val ok = node.performAction(AccessibilityNodeInfo.ACTION_SET_TEXT, args)
        if (ok && cursor >= 0) {
            val sel = Bundle()
            sel.putInt(AccessibilityNodeInfo.ACTION_ARGUMENT_SELECTION_START_INT, cursor)
            sel.putInt(AccessibilityNodeInfo.ACTION_ARGUMENT_SELECTION_END_INT, cursor)
            node.performAction(AccessibilityNodeInfo.ACTION_SET_SELECTION, sel)
        }
        return ok
    }

    private fun handleCtrl(combo: KeyMap.CtrlCombo) {
        val node = service.focusedEditable() ?: return
        when (combo) {
            KeyMap.CtrlCombo.COPY -> node.performAction(AccessibilityNodeInfo.ACTION_COPY)
            KeyMap.CtrlCombo.PASTE -> node.performAction(AccessibilityNodeInfo.ACTION_PASTE)
            KeyMap.CtrlCombo.SELECT_ALL -> node.performAction(AccessibilityNodeInfo.ACTION_SELECT_ALL)
        }
    }

    private fun handleControl(control: KeyMap.Control) {
        when (control) {
            KeyMap.Control.ESC -> service.performGlobalAction(MouseAccessibilityService.GLOBAL_ACTION_BACK)
            KeyMap.Control.ENTER -> {
                val node = service.focusedEditable() ?: return
                if (Build.VERSION.SDK_INT >= 30) {
                    if (node.performAction(AccessibilityNodeInfo.AccessibilityAction.ACTION_IME_ENTER.id)) return
                }
                insertIntoNode(node, "\n")
            }
            KeyMap.Control.BACKSPACE -> deleteAt(node = service.focusedEditable(), forward = false)
            KeyMap.Control.DELETE -> deleteAt(node = service.focusedEditable(), forward = true)
            KeyMap.Control.TAB -> service.focusedEditable()?.let { insertIntoNode(it, "\t") }
            KeyMap.Control.LEFT -> moveSelection(service.focusedEditable(), -1)
            KeyMap.Control.RIGHT -> moveSelection(service.focusedEditable(), 1)
            KeyMap.Control.HOME -> moveSelectionTo(service.focusedEditable(), 0)
            KeyMap.Control.END -> {
                val node = service.focusedEditable() ?: return
                moveSelectionTo(node, node.text?.length ?: 0)
            }
            KeyMap.Control.UP, KeyMap.Control.DOWN -> Unit
        }
    }

    private fun deleteAt(node: AccessibilityNodeInfo?, forward: Boolean) {
        node ?: return
        val existing = node.text?.toString() ?: return
        val s = node.selectionStart.coerceIn(0, existing.length)
        val e = node.selectionEnd.coerceIn(0, existing.length)
        if (s != e) {
            setText(node, existing.removeRange(minOf(s, e), maxOf(s, e)), minOf(s, e))
            return
        }
        val from: Int
        val to: Int
        if (forward) {
            from = s
            to = (s + 1).coerceAtMost(existing.length)
        } else {
            from = (s - 1).coerceAtLeast(0)
            to = s
        }
        if (from == to && !forward) return
        setText(node, existing.removeRange(from, to), from)
    }

    private fun moveSelection(node: AccessibilityNodeInfo?, delta: Int) {
        node ?: return
        val len = node.text?.length ?: return
        moveSelectionTo(node, (node.selectionStart + delta).coerceIn(0, len))
    }

    private fun moveSelectionTo(node: AccessibilityNodeInfo?, pos: Int) {
        node ?: return
        val len = node.text?.length ?: 0
        val clamped = pos.coerceIn(0, len)
        val args = Bundle()
        args.putInt(AccessibilityNodeInfo.ACTION_ARGUMENT_SELECTION_START_INT, clamped)
        args.putInt(AccessibilityNodeInfo.ACTION_ARGUMENT_SELECTION_END_INT, clamped)
        node.performAction(AccessibilityNodeInfo.ACTION_SET_SELECTION, args)
    }
}
```

- [ ] **Step 4: 重写 MouseAccessibilityService**

`MouseAccessibilityService.kt`：

```kotlin
package com.lanmouse

import android.accessibilityservice.AccessibilityService
import android.accessibilityservice.GestureDescription
import android.content.Context
import android.graphics.Path
import android.os.Handler
import android.os.Looper
import android.provider.Settings
import android.view.accessibility.AccessibilityEvent
import android.view.accessibility.AccessibilityNodeInfo

class MouseAccessibilityService : AccessibilityService() {
    companion object {
        @Volatile var instance: MouseAccessibilityService? = null

        fun isEnabled(context: Context): Boolean {
            val expected = context.packageName + "/" + MouseAccessibilityService::class.java.name
            val enabled = Settings.Secure.getString(
                context.contentResolver, Settings.Secure.ENABLED_ACCESSIBILITY_SERVICES
            ) ?: return false
            return enabled.split(':').any {
                it.equals(expected, ignoreCase = true) ||
                    it.endsWith("/" + MouseAccessibilityService::class.java.name, ignoreCase = true)
            }
        }
    }

    private val main = Handler(Looper.getMainLooper())
    private lateinit var overlay: CursorOverlay
    private lateinit var text: TextInjector
    private var x = 0
    private var y = 0
    private var leftDown = false
    private var dragStroke: GestureDescription.StrokeDescription? = null
    private var gestureInFlight = false
    private var pendingPoint: Pair<Int, Int>? = null
    private var pendingEnd = false
    private var strokeStartX = 0
    private var strokeStartY = 0
    private var strokeEndX = 0
    private var strokeEndY = 0

    override fun onServiceConnected() {
        super.onServiceConnected()
        instance = this
        overlay = CursorOverlay(this)
        text = TextInjector(this)
        val dm = resources.displayMetrics
        x = dm.widthPixels / 2
        y = dm.heightPixels / 2
        overlay.move(x, y)
    }

    override fun onDestroy() {
        if (instance === this) instance = null
        if (::overlay.isInitialized) overlay.hide()
        if (::text.isInitialized) text.clear()
        super.onDestroy()
    }

    override fun onAccessibilityEvent(event: AccessibilityEvent?) {}
    override fun onInterrupt() {}

    fun setPointerVisible(visible: Boolean) {
        if (!::overlay.isInitialized) return
        if (visible) overlay.show() else overlay.hide()
    }

    fun moveCursor(nx: Int, ny: Int) {
        val dm = resources.displayMetrics
        x = GestureMath.clamp(nx, 0, dm.widthPixels - 1)
        y = GestureMath.clamp(ny, 0, dm.heightPixels - 1)
        if (::overlay.isInitialized) overlay.move(x, y)
        if (leftDown) {
            pendingPoint = x to y
            processPending()
        }
    }

    fun mouseDown(button: Int) {
        when (button) {
            1 -> beginLeftDown()
            3 -> longPress()
        }
    }

    fun mouseUp(button: Int) {
        if (button == 1) endLeftDown()
    }

    fun wheel(dx: Int, dy: Int) {
        val dm = resources.displayMetrics
        val pts = GestureMath.scrollEndpoints(dx, dy, x, y, dm.widthPixels, dm.heightPixels)
        val path = Path().apply {
            moveTo(pts[0], pts[1])
            lineTo(pts[2], pts[3])
        }
        val stroke = GestureDescription.StrokeDescription(path, 0, 150)
        dispatchGesture(GestureDescription.Builder().addStroke(stroke).build(), null, null)
    }

    fun synthesizeKey(keyId: Int, mask: Int, keyUp: Boolean, isRepeat: Boolean) {
        if (::text.isInitialized) text.onKey(keyId, mask, keyUp, isRepeat)
    }

    fun releaseAllKeys() {
        if (::text.isInitialized) text.clear()
    }

    fun focusedEditable(): AccessibilityNodeInfo? {
        val node = findFocus(AccessibilityNodeInfo.FOCUS_INPUT) ?: rootInActiveWindow
        return findEditable(node)
    }

    private fun findEditable(node: AccessibilityNodeInfo?): AccessibilityNodeInfo? {
        node ?: return null
        if (node.isEditable && node.isEnabled) return node
        for (i in 0 until node.childCount) {
            val found = findEditable(node.getChild(i))
            if (found != null) return found
        }
        return null
    }

    private fun longPress() {
        val path = Path().apply { moveTo(x.toFloat(), y.toFloat()) }
        val stroke = GestureDescription.StrokeDescription(path, 0, 600)
        dispatchGesture(GestureDescription.Builder().addStroke(stroke).build(), null, null)
    }

    private fun beginLeftDown() {
        if (leftDown) return
        leftDown = true
        pendingPoint = null
        pendingEnd = false
        gestureInFlight = false
        strokeStartX = x
        strokeStartY = y
        strokeEndX = x
        strokeEndY = y
        val path = Path().apply { moveTo(x.toFloat(), y.toFloat()) }
        val stroke = GestureDescription.StrokeDescription(path, 0, 50, true)
        dragStroke = stroke
        dispatchStroke(stroke)
    }

    private fun endLeftDown() {
        if (!leftDown) return
        pendingPoint = x to y
        pendingEnd = true
        processPending()
    }

    private fun dispatchStroke(stroke: GestureDescription.StrokeDescription) {
        gestureInFlight = true
        val ok = dispatchGesture(
            GestureDescription.Builder().addStroke(stroke).build(),
            object : GestureResultCallback() {
                override fun onCompleted(gestureDescription: GestureDescription?) {
                    gestureInFlight = false
                    processPending()
                }

                override fun onCancelled(gestureDescription: GestureDescription?) {
                    gestureInFlight = false
                    dragStroke = null
                    leftDown = false
                    pendingPoint = null
                    pendingEnd = false
                }
            },
            null
        )
        if (!ok) {
            gestureInFlight = false
            dragStroke = null
            leftDown = false
            pendingPoint = null
            pendingEnd = false
        }
    }

    private fun processPending() {
        if (!leftDown || gestureInFlight) return
        val stroke = dragStroke
        val end = pendingEnd
        val point = pendingPoint
        if (stroke == null) {
            if (end) {
                leftDown = false
                pendingEnd = false
                pendingPoint = null
                val path = Path().apply { moveTo(x.toFloat(), y.toFloat()) }
                val tap = GestureDescription.StrokeDescription(path, 0, 50)
                dispatchGesture(GestureDescription.Builder().addStroke(tap).build(), null, null)
            }
            return
        }
        if (point == null && !end) return
        val tx = point?.first ?: strokeEndX
        val ty = point?.second ?: strokeEndY
        if (!end && tx == strokeEndX && ty == strokeEndY) {
            pendingPoint = null
            return
        }
        val path = Path().apply {
            moveTo(strokeEndX.toFloat(), strokeEndY.toFloat())
            lineTo(tx.toFloat(), ty.toFloat())
        }
        val next = stroke.continueStroke(path, 0, 50, !end)
        strokeEndX = tx
        strokeEndY = ty
        pendingPoint = null
        if (end) {
            pendingEnd = false
            leftDown = false
            dragStroke = null
        } else {
            dragStroke = next
        }
        dispatchStroke(next)
    }
}
```

- [ ] **Step 5: 编译并提交**

Run: `make android`
Expected: `BUILD SUCCESSFUL`，生成 APK。

```bash
git add android/app/src/main/java/com/lanmouse/ClipboardBridge.kt \
  android/app/src/main/java/com/lanmouse/CursorOverlay.kt \
  android/app/src/main/java/com/lanmouse/TextInjector.kt \
  android/app/src/main/java/com/lanmouse/MouseAccessibilityService.kt
git commit -m "feat(android): add accessibility gestures, text injection and cursor overlay"
```

---

### Task 9: Bridge 实现、前台服务与单页配置 UI

**Files:**
- Create: `android/app/src/main/java/com/lanmouse/MobileBackendImpl.kt`
- Rewrite: `android/app/src/main/java/com/lanmouse/ForegroundService.kt`
- Rewrite: `android/app/src/main/java/com/lanmouse/MainActivity.kt`

- [ ] **Step 1: 实现 MobileBackendImpl**

创建 `MobileBackendImpl.kt`：

```kotlin
package com.lanmouse

import android.content.Context
import android.os.Handler
import android.os.Looper
import android.util.Log
import com.lanmouse.mobile.MobileBridge

class MobileBackendImpl(private val context: Context) : MobileBridge {
    private val main = Handler(Looper.getMainLooper())
    private val maxClipboard = 1 shl 20

    fun shutdown() {
        main.removeCallbacksAndMessages(null)
    }

    private fun service(): MouseAccessibilityService? = MouseAccessibilityService.instance

    private fun onMain(block: () -> Unit) {
        main.post(block)
    }

    override fun screenWidth(): Int =
        service()?.resources?.displayMetrics?.widthPixels
            ?: context.resources.displayMetrics.widthPixels

    override fun screenHeight(): Int =
        service()?.resources?.displayMetrics?.heightPixels
            ?: context.resources.displayMetrics.heightPixels

    override fun moveCursor(x: Int, y: Int) {
        onMain { service()?.moveCursor(x, y) }
    }

    override fun mouseDown(button: Int) {
        onMain { service()?.mouseDown(button) }
    }

    override fun mouseUp(button: Int) {
        onMain { service()?.mouseUp(button) }
    }

    override fun wheel(dx: Int, dy: Int) {
        onMain { service()?.wheel(dx, dy) }
    }

    override fun synthesizeKey(keyID: Int, mask: Int, keyUp: Boolean, isRepeat: Boolean) {
        onMain { service()?.synthesizeKey(keyID, mask, keyUp, isRepeat) }
    }

    override fun releaseAllKeys() {
        onMain { service()?.releaseAllKeys() }
    }

    override fun activeModifiers(): Int = 0

    override fun clipboard(format: Int): ByteArray? {
        if (format != 0) return null
        val text = ClipboardBridge.readText() ?: return null
        val data = text.toByteArray(Charsets.UTF_8)
        return if (data.size > maxClipboard) null else data
    }

    override fun setClipboard(format: Int, data: ByteArray?) {
        if (format != 0 || data == null || data.size > maxClipboard) return
        val text = String(data, Charsets.UTF_8)
        onMain { ClipboardBridge.setText(text) }
    }

    override fun setPointerVisible(visible: Boolean) {
        onMain { service()?.setPointerVisible(visible) }
    }

    override fun log(message: String) {
        Log.i("LanMouse", message)
    }
}
```

- [ ] **Step 2: 重写 ForegroundService**

`ForegroundService.kt`：

```kotlin
package com.lanmouse

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.Intent
import android.content.pm.ServiceInfo
import android.os.Build
import android.os.IBinder
import com.lanmouse.mobile.Mobile
import com.lanmouse.mobile.MobileConfig
import com.lanmouse.mobile.MobileSession
import com.lanmouse.mobile.MobileStatusListener

class ForegroundService : Service(), MobileStatusListener {
    companion object {
        const val ACTION_START = "com.lanmouse.START"
        const val ACTION_STOP = "com.lanmouse.STOP"
        const val ACTION_RESET_TRUST = "com.lanmouse.RESET_TRUST"
        const val ACTION_STATUS = "com.lanmouse.STATUS"
        private const val CHANNEL_ID = "lanmouse"
        private const val NOTIFICATION_ID = 1
    }

    private var session: MobileSession? = null
    private var bridge: MobileBackendImpl? = null

    override fun onBind(intent: Intent?): IBinder? = null

    override fun onCreate() {
        super.onCreate()
        createChannel()
        ClipboardBridge.start(applicationContext) {
            session?.notifyClipboardChanged()
        }
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        when (intent?.action) {
            ACTION_STOP -> {
                stopSession()
                stopSelf()
            }
            ACTION_RESET_TRUST -> {
                val s = session
                stopSession()
                s?.resetTrust()
                stopSelf()
            }
            ACTION_START -> {
                startForegroundCompat()
                startSession(intent)
            }
        }
        return START_NOT_STICKY
    }

    private fun startSession(intent: Intent) {
        stopSession()
        val host = intent.getStringExtra("host") ?: return
        val port = intent.getIntExtra("port", 24800)
        val name = intent.getStringExtra("name") ?: "Android"
        val b = MobileBackendImpl(applicationContext)
        val s = Mobile.newSession(b)
        s.setStatusListener(this)
        session = s
        bridge = b
        val cfg = MobileConfig()
        cfg.host = host
        cfg.port = port
        cfg.name = name
        cfg.dataDir = filesDir.absolutePath
        Thread {
            val err = s.start(cfg)
            if (err.isNotEmpty()) onStatus("stopped", err)
        }.start()
    }

    private fun stopSession() {
        val s = session
        session = null
        if (s != null) {
            s.stop()
        }
        bridge?.shutdown()
        bridge = null
    }

    override fun onStatus(state: String, detail: String) {
        updateNotification(state, detail)
        val i = Intent(ACTION_STATUS).setPackage(packageName)
        i.putExtra("state", state)
        i.putExtra("detail", detail)
        sendBroadcast(i)
    }

    private fun updateNotification(state: String, detail: String) {
        val nm = getSystemService(NotificationManager::class.java)
        nm.notify(NOTIFICATION_ID, buildNotification(state, detail))
    }

    private fun buildNotification(state: String, detail: String): Notification {
        val open = PendingIntent.getActivity(
            this, 0, Intent(this, MainActivity::class.java),
            PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT
        )
        val stop = PendingIntent.getService(
            this, 1,
            Intent(this, ForegroundService::class.java).apply { action = ACTION_STOP },
            PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT
        )
        val text = if (detail.isBlank()) state else "$state · $detail"
        return Notification.Builder(this, CHANNEL_ID)
            .setSmallIcon(android.R.drawable.stat_sys_data_bluetooth)
            .setContentTitle("Lan Mouse")
            .setContentText(text)
            .setContentIntent(open)
            .addAction(Notification.Action.Builder(null, "断开", stop).build())
            .setOngoing(true)
            .build()
    }

    private fun startForegroundCompat() {
        val n = buildNotification("connecting", "")
        if (Build.VERSION.SDK_INT >= 29) {
            startForeground(NOTIFICATION_ID, n, ServiceInfo.FOREGROUND_SERVICE_TYPE_CONNECTED_DEVICE)
        } else {
            startForeground(NOTIFICATION_ID, n)
        }
    }

    private fun createChannel() {
        val nm = getSystemService(NotificationManager::class.java)
        nm.createNotificationChannel(
            NotificationChannel(CHANNEL_ID, "Lan Mouse", NotificationManager.IMPORTANCE_LOW)
        )
    }

    override fun onDestroy() {
        stopSession()
        ClipboardBridge.stop()
        super.onDestroy()
    }
}
```

- [ ] **Step 3: 重写 MainActivity**

`MainActivity.kt`：

```kotlin
package com.lanmouse

import android.Manifest
import android.app.Activity
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.content.pm.PackageManager
import android.os.Build
import android.os.Bundle
import android.provider.Settings
import android.text.InputType
import android.view.View
import android.widget.Button
import android.widget.EditText
import android.widget.LinearLayout
import android.widget.TextView

class MainActivity : Activity() {
    private lateinit var hostField: EditText
    private lateinit var portField: EditText
    private lateinit var nameField: EditText
    private lateinit var statusView: TextView
    private lateinit var connectButton: Button
    private lateinit var resetButton: Button
    private lateinit var accessibilityButton: Button
    private var state = "stopped"
    private var detail = ""

    private val receiver = object : BroadcastReceiver() {
        override fun onReceive(context: Context?, intent: Intent?) {
            state = intent?.getStringExtra("state") ?: "stopped"
            detail = intent?.getStringExtra("detail") ?: ""
            render()
        }
    }

    private val activeStates = setOf("connecting", "connected", "reconnecting", "waiting_peer", "rejected")

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        val prefs = getSharedPreferences("lanmouse", MODE_PRIVATE)
        val root = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            setPadding(48, 96, 48, 48)
        }
        hostField = EditText(this).apply {
            hint = "PC IP"
            setText(prefs.getString("host", ""))
        }
        portField = EditText(this).apply {
            hint = "Port"
            inputType = InputType.TYPE_CLASS_NUMBER
            setText(prefs.getString("port", "24800"))
        }
        nameField = EditText(this).apply {
            hint = "Device name"
            setText(prefs.getString("name", "Android"))
        }
        connectButton = Button(this).apply {
            setOnClickListener {
                if (state in activeStates) stopSession() else startSession()
            }
        }
        resetButton = Button(this).apply {
            text = "重置信任"
            setOnClickListener {
                val i = Intent(this@MainActivity, ForegroundService::class.java).apply {
                    action = ForegroundService.ACTION_RESET_TRUST
                }
                startService(i)
                state = "stopped"
                detail = "trust reset"
                render()
            }
        }
        accessibilityButton = Button(this).apply {
            setOnClickListener {
                startActivity(Intent(Settings.ACTION_ACCESSIBILITY_SETTINGS))
            }
        }
        statusView = TextView(this)
        listOf(hostField, portField, nameField, connectButton, resetButton, accessibilityButton, statusView)
            .forEach { root.addView(it) }
        setContentView(root)
        if (Build.VERSION.SDK_INT >= 33 &&
            checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED
        ) {
            requestPermissions(arrayOf(Manifest.permission.POST_NOTIFICATIONS), 1)
        }
        render()
    }

    private fun startSession() {
        if (!MouseAccessibilityService.isEnabled(this)) {
            detail = "请先开启无障碍服务"
            render()
            return
        }
        val host = hostField.text.toString().trim()
        if (host.isEmpty()) {
            detail = "请输入 PC 地址"
            render()
            return
        }
        getSharedPreferences("lanmouse", MODE_PRIVATE).edit()
            .putString("host", host)
            .putString("port", portField.text.toString())
            .putString("name", nameField.text.toString())
            .apply()
        val i = Intent(this, ForegroundService::class.java).apply {
            action = ForegroundService.ACTION_START
            putExtra("host", host)
            putExtra("port", portField.text.toString().toIntOrNull() ?: 24800)
            putExtra("name", nameField.text.toString().ifBlank { "Android" })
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

    private fun render() {
        val enabled = MouseAccessibilityService.isEnabled(this)
        connectButton.isEnabled = enabled
        connectButton.text = if (state in activeStates) "断开" else "连接"
        resetButton.visibility = if (state == "fingerprint_changed") View.VISIBLE else View.GONE
        accessibilityButton.text = if (enabled) "无障碍服务已开启" else "开启无障碍服务"
        statusView.text = buildString {
            append("状态: ").append(state)
            if (detail.isNotBlank()) append("\n").append(detail)
        }
    }

    override fun onResume() {
        super.onResume()
        render()
    }

    override fun onStart() {
        super.onStart()
        val filter = IntentFilter(ForegroundService.ACTION_STATUS)
        if (Build.VERSION.SDK_INT >= 33) {
            registerReceiver(receiver, filter, Context.RECEIVER_NOT_EXPORTED)
        } else {
            registerReceiver(receiver, filter)
        }
    }

    override fun onStop() {
        super.onStop()
        unregisterReceiver(receiver)
    }
}
```

- [ ] **Step 4: 编译并提交**

Run: `make android`
Expected: `BUILD SUCCESSFUL`。

```bash
git add android/app/src/main/java/com/lanmouse/MobileBackendImpl.kt \
  android/app/src/main/java/com/lanmouse/ForegroundService.kt \
  android/app/src/main/java/com/lanmouse/MainActivity.kt
git commit -m "feat(android): wire session service, bridge and single-page UI"
```

---

### Task 10: 文档与最终验证

**Files:**
- Modify: `README.md`
- Modify: `docs/ARCHITECTURE.md`
- Modify: `TODO.md`

- [ ] **Step 1: 更新 README 与架构文档**

在 `README.md` 的 "## Platform status" 前插入：

```markdown
## Android client

`android/` 是 Android 副屏客户端（secondary，minSdk 26）。它通过
`gomobile bind` 复用 Go 客户端协议核心，由无障碍服务注入触摸/文本。

构建（需要 Android SDK、NDK、JDK）：

```bash
make android
```

APK 输出：`android/app/build/outputs/apk/debug/app-debug.apk`。

使用步骤：安装 APK → 开启无障碍服务 → 填写 PC 地址/端口/设备名 → 连接
→ 在 PC 端确认 Android 指纹。已知限制：PC 中文输入法产出的非 ASCII 文本
无法通过按键注入，请在 Android 上使用剪贴板同步后粘贴。
```

在 `docs/ARCHITECTURE.md` 的 "## Extension points" 之后追加：

```markdown
## Android client

`mobile/` 通过 `gomobile bind` 暴露 `Session`/`Config`/`Bridge`/`StatusListener`
给 `android/` Kotlin 工程。Kotlin 的 `MouseAccessibilityService` 实现
`Bridge` 的触摸、文本与剪贴板回调；`internal/client` 与协议代码保持不变。
```

- [ ] **Step 2: 全量验证**

```bash
go test ./...
make vet
cd android && ./gradlew :app:testDebugUnitTest assembleDebug
cd ..
git status --short
```

Expected: Go 测试与 vet 通过；Kotlin 单测通过；APK 生成；`git status` 无未跟踪构建产物（被 `.gitignore` 忽略）。

- [ ] **Step 3: 手动端到端验证（记录结果到提交信息）**

PC 运行 `lan-mouse-core.exe server --settings <settings.yaml>`，Android 安装 APK：

1. 开启无障碍服务；
2. 填写 PC IP/端口 24800/名称 `Android`，点连接，PC 端确认指纹；
3. 移动 PC 鼠标到 Android 屏幕：虚拟光标跟随；
4. 左键点击、按住拖动、滚轮上下/左右、右键长按生效；
5. Android 打开输入框聚焦，PC 输入 ASCII、退格、回车生效；
6. PC 复制文本 → Android 剪贴板；Android 复制文本 → PC 剪贴板；
7. 断开 Wi-Fi 再恢复：自动重连；
8. 手动替换 PC 证书后重连：提示 `fingerprint_changed`，点“重置信任”后可重新配对。

- [ ] **Step 4: 提交**

```bash
git add README.md docs/ARCHITECTURE.md TODO.md
git commit -m "docs: document Android secondary client build and usage"
```
