# Server Overview Extended Info Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Show LAN IPv4 addresses, hostname, computer name, listen address/mode, and a one-click copy-address button in the desktop server Overview page.

**Architecture:** Add `internal/gui/netinfo.go` with pure helpers (filter/sort/format/listen display) plus a 5-second cached collector; extend the GUI snapshot and signals, then render new `ui.Form` fields and a copy button in `serverOverviewView`.

**Tech Stack:** Go, `net`, `os`, MyGo `ui` widgets, existing GUI snapshot polling.

---

### Task 1: Network info pure helpers and tests

**Files:**
- Create: `internal/gui/netinfo.go`
- Create: `internal/gui/netinfo_test.go`

- [ ] **Step 1: Write the failing test**

Create `internal/gui/netinfo_test.go`:

```go
package gui

import "testing"

func TestSortLocalAddrs(t *testing.T) {
	in := []localAddr{
		{IFace: "eth0", IP: "8.8.8.8"},
		{IFace: "wlan0", IP: "192.168.1.20"},
		{IFace: "eth1", IP: "10.0.0.5"},
		{IFace: "eth2", IP: "172.16.1.9"},
		{IFace: "eth3", IP: "172.32.1.9"},
	}
	got := sortLocalAddrs(in)
	want := []string{"192.168.1.20", "10.0.0.5", "172.16.1.9", "8.8.8.8", "172.32.1.9"}
	if len(got) != len(want) {
		t.Fatalf("len = %d, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i].IP != want[i] {
			t.Fatalf("got[%d] = %q, want %q", i, got[i].IP, want[i])
		}
	}
	if in[0].IP != "8.8.8.8" {
		t.Fatalf("input slice was mutated: %+v", in)
	}
}

func TestPrimaryIPAndJoinHostPort(t *testing.T) {
	if got := primaryIP(nil); got != "" {
		t.Fatalf("primaryIP(nil) = %q", got)
	}
	if got := primaryIP([]localAddr{{IP: "192.168.1.20"}, {IP: "10.0.0.5"}}); got != "192.168.1.20" {
		t.Fatalf("primaryIP = %q", got)
	}
	if got := joinHostPort("192.168.1.20", "24800"); got != "192.168.1.20:24800" {
		t.Fatalf("joinHostPort = %q", got)
	}
	if got := joinHostPort("192.168.1.20", ""); got != "192.168.1.20" {
		t.Fatalf("joinHostPort empty port = %q", got)
	}
	if got := joinHostPort("", "24800"); got != "" {
		t.Fatalf("joinHostPort empty ip = %q", got)
	}
}

func TestListenDisplay(t *testing.T) {
	cases := []struct {
		name    string
		listen  string
		port    int
		running string
		addr    string
		mode    string
	}{
		{"running specified", "", 24800, "192.168.1.20:24800", "192.168.1.20:24800", listenModeSpecified},
		{"running all ipv4", "", 24800, "0.0.0.0:24800", "0.0.0.0:24800", listenModeAll},
		{"running all ipv6", "", 24800, "[::]:24800", "[::]:24800", listenModeAll},
		{"config empty", "", 24800, "", "0.0.0.0:24800", listenModeAll},
		{"config zero ipv4", "0.0.0.0", 24800, "", "0.0.0.0:24800", listenModeAll},
		{"config zero ipv6", "::", 24800, "", "0.0.0.0:24800", listenModeAll},
		{"config specified", "192.168.1.20", 24800, "", "192.168.1.20:24800", listenModeSpecified},
		{"config specified no port", "192.168.1.20", 0, "", "192.168.1.20", listenModeSpecified},
		{"config empty no port", "", 0, "", "0.0.0.0", listenModeAll},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			addr, mode := listenDisplay(tc.listen, tc.port, tc.running)
			if addr != tc.addr || mode != tc.mode {
				t.Fatalf("listenDisplay = (%q, %q), want (%q, %q)", addr, mode, tc.addr, tc.mode)
			}
		})
	}
}

func TestFormatLocalAddrs(t *testing.T) {
	if got := formatLocalAddrs(nil); got != "" {
		t.Fatalf("formatLocalAddrs(nil) = %q", got)
	}
	got := formatLocalAddrs([]localAddr{{IFace: "eth0", IP: "192.168.1.20"}, {IFace: "wlan0", IP: "10.0.0.5"}})
	if got != "eth0 · 192.168.1.20\nwlan0 · 10.0.0.5" {
		t.Fatalf("formatLocalAddrs = %q", got)
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/gui/ -run 'TestSortLocalAddrs|TestPrimaryIPAndJoinHostPort|TestListenDisplay|TestFormatLocalAddrs' -v`
Expected: FAIL with undefined symbols (`localAddr`, `sortLocalAddrs`, etc.).

- [ ] **Step 3: Write minimal implementation**

Create `internal/gui/netinfo.go`:

```go
package gui

import (
	"fmt"
	"net"
	"strings"
)

const (
	listenModeAll       = "All interfaces (0.0.0.0)"
	listenModeSpecified = "Specified address only"
)

// localAddr is one non-loopback IPv4 address bound to a network interface.
type localAddr struct {
	IFace string
	IP    string
}

func isPrivateIPv4(ip net.IP) bool {
	v4 := ip.To4()
	if v4 == nil {
		return false
	}
	switch {
	case v4[0] == 10:
		return true
	case v4[0] == 172 && v4[1] >= 16 && v4[1] <= 31:
		return true
	case v4[0] == 192 && v4[1] == 168:
		return true
	}
	return false
}

func isLoopbackOrLinkLocal(ip net.IP) bool {
	v4 := ip.To4()
	if v4 == nil {
		return true
	}
	return v4.IsLoopback() || v4.IsLinkLocalUnicast() || v4.IsUnspecified()
}

// sortLocalAddrs returns a copy with private IPv4 addresses first, preserving
// the original order within each group.
func sortLocalAddrs(addrs []localAddr) []localAddr {
	out := append([]localAddr(nil), addrs...)
	// Stable partition: move private addresses ahead of public ones.
	priv := make([]localAddr, 0, len(out))
	pub := make([]localAddr, 0, len(out))
	for _, a := range out {
		if isPrivateIPv4(net.ParseIP(a.IP)) {
			priv = append(priv, a)
		} else {
			pub = append(pub, a)
		}
	}
	return append(priv, pub...)
}

func primaryIP(addrs []localAddr) string {
	if len(addrs) == 0 {
		return ""
	}
	return addrs[0].IP
}

func joinHostPort(ip, port string) string {
	ip = strings.TrimSpace(ip)
	if ip == "" {
		return ""
	}
	port = strings.TrimSpace(port)
	if port == "" {
		return ip
	}
	return net.JoinHostPort(ip, port)
}

// listenDisplay resolves the displayed listen address and mode description.
// runningAddr is the actual listener address (empty when not running).
func listenDisplay(listenAddr string, port int, runningAddr string) (string, string) {
	addr := strings.TrimSpace(runningAddr)
	if addr == "" {
		host := strings.TrimSpace(listenAddr)
		if host == "" || host == "0.0.0.0" || host == "::" {
			if port > 0 {
				addr = "0.0.0.0:" + fmt.Sprint(port)
			} else {
				addr = "0.0.0.0"
			}
		} else {
			portStr := ""
			if port > 0 {
				portStr = fmt.Sprint(port)
			}
			addr = joinHostPort(host, portStr)
		}
	}
	host := addr
	if h, _, err := net.SplitHostPort(addr); err == nil {
		host = h
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		return addr, listenModeAll
	}
	return addr, listenModeSpecified
}

func formatLocalAddrs(addrs []localAddr) string {
	if len(addrs) == 0 {
		return ""
	}
	lines := make([]string, 0, len(addrs))
	for _, a := range addrs {
		lines = append(lines, fmt.Sprintf("%s · %s", a.IFace, a.IP))
	}
	return strings.Join(lines, "\n")
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./internal/gui/ -run 'TestSortLocalAddrs|TestPrimaryIPAndJoinHostPort|TestListenDisplay|TestFormatLocalAddrs' -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/gui/netinfo.go internal/gui/netinfo_test.go
git commit -m "feat(gui): add network info helpers for server overview"
```

---

### Task 2: Collect and cache network info in the GUI snapshot

**Files:**
- Modify: `internal/gui/netinfo.go`
- Modify: `internal/gui/app.go` (snapshot struct, App signals, NewApp init, computeSnapshot, applySnapshot, initSignals)

- [ ] **Step 1: Add cached collector to `internal/gui/netinfo.go`**

Extend imports to `net`, `os`, `strings`, `sync`, `time` and append:

```go
const netInfoTTL = 5 * time.Second

type netInfo struct {
	addrs    []localAddr
	hostname string
}

var (
	netInfoMu     sync.Mutex
	netInfoCache  netInfo
	netInfoExpiry time.Time
)

// currentNetInfo returns the cached interface/hostname info, refreshing it at
// most once every 5 seconds.
func currentNetInfo() netInfo {
	now := time.Now()
	netInfoMu.Lock()
	defer netInfoMu.Unlock()
	if now.Before(netInfoExpiry) {
		return cloneNetInfo(netInfoCache)
	}
	netInfoCache = collectNetInfo()
	netInfoExpiry = now.Add(netInfoTTL)
	return cloneNetInfo(netInfoCache)
}

func cloneNetInfo(in netInfo) netInfo {
	return netInfo{addrs: append([]localAddr(nil), in.addrs...), hostname: in.hostname}
}

func collectNetInfo() netInfo {
	info := netInfo{hostname: "—"}
	if name, err := os.Hostname(); err == nil && strings.TrimSpace(name) != "" {
		info.hostname = strings.TrimSpace(name)
	}
	ifaces, err := net.Interfaces()
	if err != nil {
		return info
	}
	var addrs []localAddr
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		list, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range list {
			var ip net.IP
			switch v := a.(type) {
			case *net.IPNet:
				ip = v.IP
			case *net.IPAddr:
				ip = v.IP
			}
			if ip == nil || ip.To4() == nil || isLoopbackOrLinkLocal(ip) {
				continue
			}
			addrs = append(addrs, localAddr{IFace: iface.Name, IP: ip.To4().String()})
		}
	}
	info.addrs = sortLocalAddrs(addrs)
	return info
}
```

- [ ] **Step 2: Extend snapshot struct and App signals**

In `internal/gui/app.go`, add fields to `snapshot`:

```go
	localIPs   string
	hostname   string
	connectAddr string
	listenAddr string
	listenMode string
```

Add to `App` signals block:

```go
	localIPsText    *ui.Signal[string]
	hostnameText    *ui.Signal[string]
	connectAddr     *ui.Signal[string]
	listenAddrText  *ui.Signal[string]
	listenModeText  *ui.Signal[string]
```

In `initSignals()` near `activeText`:

```go
	a.localIPsText = ui.NewSignal("")
	a.hostnameText = ui.NewSignal("")
	a.connectAddr = ui.NewSignal("")
	a.listenAddrText = ui.NewSignal("")
	a.listenModeText = ui.NewSignal("")
```

In `NewApp` after `a.activeText.Set(a.snap.active)`:

```go
	a.localIPsText.Set(a.snap.localIPs)
	a.hostnameText.Set(a.snap.hostname)
	a.connectAddr.Set(a.snap.connectAddr)
	a.listenAddrText.Set(a.snap.listenAddr)
	a.listenModeText.Set(a.snap.listenMode)
```

- [ ] **Step 3: Populate snapshot in `computeSnapshot()`**

In `computeSnapshot()`, right after `port := a.manager.Values.GetDefaulted(config.KeyCorePort)`:

```go
	portInt := a.manager.Values.IntDefaulted(config.KeyCorePort)
	info := currentNetInfo()
	s.localIPs = formatLocalAddrs(info.addrs)
	s.hostname = info.hostname
	if ip := primaryIP(info.addrs); ip != "" {
		s.connectAddr = joinHostPort(ip, port)
	}
```

In the `!st.Running` branch before `return s`:

```go
		if !a.isClient() {
			s.listenAddr, s.listenMode = listenDisplay(a.manager.Values.Get(config.KeyCoreInterface), portInt, "")
		}
```

In the server running branch after `s.active` fallback:

```go
		s.listenAddr, s.listenMode = listenDisplay(a.manager.Values.Get(config.KeyCoreInterface), portInt, st.Address)
```

- [ ] **Step 4: Apply snapshot signals**

In `applySnapshot(s snapshot)` add:

```go
	a.localIPsText.Set(s.localIPs)
	a.hostnameText.Set(s.hostname)
	a.connectAddr.Set(s.connectAddr)
	a.listenAddrText.Set(s.listenAddr)
	a.listenModeText.Set(s.listenMode)
```

- [ ] **Step 5: Run GUI tests**

Run: `go test ./internal/gui/...`
Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add internal/gui/netinfo.go internal/gui/app.go
git commit -m "feat(gui): expose local IP, hostname and listen info in snapshots"
```

---

### Task 3: Render extended fields, copy action, and translations

**Files:**
- Modify: `internal/gui/view.go` (`serverOverviewView`)
- Modify: `internal/gui/i18n.go`
- Modify: `internal/gui/i18n_test.go`

- [ ] **Step 1: Add failing translation test**

Append to `internal/gui/i18n_test.go`:

```go
func TestServerOverviewExtendedTranslations(t *testing.T) {
	prev := currentUILang()
	t.Cleanup(func() { setUILang(prev) })
	setUILang("zh-Hans")
	for _, key := range []string{
		"Local IP addresses",
		"Hostname",
		"Listen address",
		"All interfaces (0.0.0.0)",
		"Specified address only",
		"Copy address",
		"Copied address to the clipboard.",
		"No LAN IPv4 address found.",
	} {
		if tr(key) == key {
			t.Fatalf("missing zh-Hans translation for %q", key)
		}
	}
}
```

Run: `go test ./internal/gui/ -run TestServerOverviewExtendedTranslations -v`
Expected: FAIL missing translation.

- [ ] **Step 2: Add translations in `internal/gui/i18n.go`**

Add to `zhHans` near the Overview entries:

```go
	"Local IP addresses":             "本机 IP 地址",
	"Hostname":                       "主机名",
	"Listen address":                 "监听地址",
	"All interfaces (0.0.0.0)":       "所有网卡（0.0.0.0）",
	"Specified address only":         "仅指定地址",
	"Copy address":                   "复制地址",
	"Copied address to the clipboard.": "已复制到剪贴板。",
	"No LAN IPv4 address found.":     "未找到局域网 IPv4 地址",
```

- [ ] **Step 3: Update `serverOverviewView()` in `internal/gui/view.go`**

In the header row, add the copy button before `Server settings`:

```go
			secondaryAction(tr("Copy address"), func() bool { return a.connectAddr.Get() == "" }, func() {
				mygo.Clipboard.WriteText(a.connectAddr.Peek())
				a.notice.Set(tr("Copied address to the clipboard."))
			})
```

In the `ui.Form`, insert the new fields before `Connected clients`:

```go
			ui.Field(tr("Local IP addresses"), func() {
				ui.Text(func() string {
					if ips := a.localIPsText.Get(); ips != "" {
						return ips
					}
					return tr("No LAN IPv4 address found.")
				}).Selectable().Style(smallStyle)
			})
			ui.Field(tr("Hostname"), func() {
				ui.Text(func() string {
					if h := a.hostnameText.Get(); h != "" {
						return h
					}
					return "—"
				}).Selectable()
			})
			ui.Field(tr("Computer name"), func() {
				ui.Text(func() string {
					if n := strings.TrimSpace(a.computerName.Get()); n != "" {
						return n
					}
					return "—"
				}).Selectable()
			})
			ui.Field(tr("Listen address"), func() {
				ui.Column().Style(s.Of(s.Gap(2))).Children(func() {
					ui.Text(a.listenAddrText).Selectable().Style(smallStyle)
					ui.Show(func() bool { return a.listenModeText.Get() != "" }, func() {
						ui.Text(func() string { return tr(a.listenModeText.Get()) }).Style(smallStyle)
					})
				})
			})
```

After the `ui.Form(...)` block in the card, add:

```go
		ui.Show(func() bool { return a.notice.Get() != "" }, func() {
			ui.Text(a.notice).Style(smallStyle)
		})
```

- [ ] **Step 4: Run GUI tests**

Run: `go test ./internal/gui/...`
Expected: PASS.

- [ ] **Step 5: Run full test suite**

Run: `go test ./...`
Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add internal/gui/view.go internal/gui/i18n.go internal/gui/i18n_test.go
git commit -m "feat(gui): show IP, hostname and listen address in server overview"
```
