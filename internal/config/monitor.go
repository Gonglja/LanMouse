package config

import (
	"fmt"
	"image"
	"strconv"
	"strings"

	"github.com/lan-mouse/lan-mouse/internal/layout"
)

// Monitor aliases the geometry monitor model for convenience.
type Monitor = layout.Monitor

const (
	defaultMonitorW = 1920
	defaultMonitorH = 1080
)

func atoiDefault(s string, def int) int {
	if s == "" {
		return def
	}
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil {
		return def
	}
	return n
}

// ReadMonitors returns the persisted monitor arrangement. When no monitor
// entries exist it migrates the legacy grid configuration into rectangles.
func (v *Values) ReadMonitors() []layout.Monitor {
	entries := v.ArrayValues("internalConfig/monitors")
	out := make([]layout.Monitor, 0, len(entries))
	for _, e := range entries {
		name := strings.TrimSpace(e["name"])
		if name == "" {
			continue
		}
		w := atoiDefault(e["width"], defaultMonitorW)
		h := atoiDefault(e["height"], defaultMonitorH)
		if w <= 0 {
			w = defaultMonitorW
		}
		if h <= 0 {
			h = defaultMonitorH
		}
		out = append(out, layout.Monitor{
			Name: name,
			X:    atoiDefault(e["x"], 0),
			Y:    atoiDefault(e["y"], 0),
			W:    w,
			H:    h,
		})
	}
	if len(out) > 0 {
		return out
	}
	cells, width, _ := v.ReadInternalGrid()
	if width <= 0 {
		width = 5
	}
	for i, cell := range cells {
		name := strings.TrimSpace(cell.Name)
		if name == "" {
			continue
		}
		col, row := i%width, i/width
		out = append(out, layout.Monitor{
			Name: name,
			X:    col * defaultMonitorW,
			Y:    row * defaultMonitorH,
			W:    defaultMonitorW,
			H:    defaultMonitorH,
		})
	}
	return out
}

// SaveMonitors stores the monitor arrangement and removes legacy grid entries.
func (v *Values) SaveMonitors(monitors []layout.Monitor) {
	for _, k := range v.KeysWithPrefix("internalConfig/monitors/") {
		v.Remove(k)
	}
	for _, k := range v.KeysWithPrefix("internalConfig/screens/") {
		v.Remove(k)
	}
	if len(monitors) == 0 {
		return
	}
	v.Set("internalConfig/monitors/size", strconv.Itoa(len(monitors)))
	for i, m := range monitors {
		prefix := fmt.Sprintf("internalConfig/monitors/%d/", i+1)
		v.Set(prefix+"name", m.Name)
		v.Set(prefix+"x", strconv.Itoa(m.X))
		v.Set(prefix+"y", strconv.Itoa(m.Y))
		v.Set(prefix+"width", strconv.Itoa(m.W))
		v.Set(prefix+"height", strconv.Itoa(m.H))
	}
}

// EnsureMonitors guarantees the local computer has a monitor entry, updating
// its resolution from localShape when valid. The result is written to values.
func (v *Values) EnsureMonitors(localName string, localShape image.Rectangle) []layout.Monitor {
	localName = strings.TrimSpace(localName)
	monitors := v.ReadMonitors()
	w, h := defaultMonitorW, defaultMonitorH
	if localShape.Dx() > 0 && localShape.Dy() > 0 {
		w, h = localShape.Dx(), localShape.Dy()
	}
	if localName != "" {
		found := false
		for i := range monitors {
			if strings.EqualFold(monitors[i].Name, localName) {
				monitors[i].Name = localName
				if localShape.Dx() > 0 && localShape.Dy() > 0 {
					monitors[i].W = w
					monitors[i].H = h
				}
				found = true
				break
			}
		}
		if !found {
			monitors = append([]layout.Monitor{{Name: localName, X: 0, Y: 0, W: w, H: h}}, monitors...)
		}
	}
	v.SaveMonitors(monitors)
	return monitors
}

// ReadMonitorsFromFile loads monitor entries from a settings file without
// modifying the receiver.
func ReadMonitorsFromFile(path string) []layout.Monitor {
	v := New()
	_ = v.Load(path)
	return v.ReadMonitors()
}
