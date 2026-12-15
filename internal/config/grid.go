package config

import (
	"strconv"

	"github.com/lan-mouse/lan-mouse/internal/layout"
	"github.com/lan-mouse/lan-mouse/serverconfig"
)

// InternalScreen is one cell in the GUI grid configuration.
type InternalScreen struct {
	Index    int
	Name     string
	IsServer bool
}

// ReadInternalGrid reads `internalConfig/screens` and returns a row-major grid.
func (v *Values) ReadInternalGrid() ([]InternalScreen, int, int) {
	width := v.IntDefaulted(KeyServerGridWidth)
	height := v.IntDefaulted(KeyServerGridHeight)
	if width <= 0 {
		width = 5
	}
	if height <= 0 {
		height = 3
	}
	cells := make([]InternalScreen, width*height)
	for i := range cells {
		cells[i] = InternalScreen{Index: i}
	}
	for i, entry := range v.ArrayValues("internalConfig/screens") {
		if i >= len(cells) {
			break
		}
		cells[i].Name = entry["name"]
		if cells[i].Name != "" && cells[i].Name == v.GetDefaulted(KeyCoreComputerName) {
			cells[i].IsServer = true
		}
	}
	return cells, width, height
}

// EnsureInternalGrid writes empty screen entries when no internal grid exists.
func (v *Values) EnsureInternalGrid() {
	if len(v.ArrayValues("internalConfig/screens")) > 0 {
		v.ValuesFixServerCell()
		return
	}
	width, height := v.IntDefaulted(KeyServerGridWidth), v.IntDefaulted(KeyServerGridHeight)
	if width <= 0 {
		width = 5
	}
	if height <= 0 {
		height = 3
	}
	v.Set("internalConfig/screens/size", strconv.Itoa(width*height))
	for i := 1; i <= width*height; i++ {
		v.Set("internalConfig/screens/"+strconv.Itoa(i)+"/name", "")
	}
	v.ValuesFixServerCell()
}

// ValuesFixServerCell places the local computer in the default grid position if unset.
func (v *Values) ValuesFixServerCell() {
	name := v.GetDefaulted(KeyCoreComputerName)
	if name == "" {
		return
	}
	cells, _, _ := v.ReadInternalGrid()
	found := false
	for _, c := range cells {
		if c.Name == name {
			found = true
			break
		}
	}
	if found {
		return
	}
	index := 1
	if index >= len(cells) {
		index = len(cells) / 2
	}
	v.Set("internalConfig/screens/"+strconv.Itoa(index+1)+"/name", name)
}

// InternalGridToLinks converts row-major screens into server links.
func (v *Values) InternalGridToLinks() []serverconfig.Link {
	cells, width, _ := v.ReadInternalGrid()
	if width <= 0 || len(cells) == 0 {
		return nil
	}
	full := serverconfig.Interval{Start: 0, End: 1}
	var links []serverconfig.Link
	add := func(src, target string, side serverconfig.Direction) {
		if src == "" || target == "" {
			return
		}
		links = append(links, serverconfig.Link{Computer: src, Side: side, Src: full, Target: target, Dst: full})
	}
	for i, c := range cells {
		if c.Name == "" {
			continue
		}
		if i%width != 0 {
			add(c.Name, cells[i-1].Name, serverconfig.Left)
		}
		if i%width != width-1 && i+1 < len(cells) {
			add(c.Name, cells[i+1].Name, serverconfig.Right)
		}
		if i >= width {
			add(c.Name, cells[i-width].Name, serverconfig.Top)
		}
		if i+width < len(cells) {
			add(c.Name, cells[i+width].Name, serverconfig.Bottom)
		}
	}
	return links
}

// FormatInternalServerConfig builds a YAML server config from the internal grid.
func (v *Values) FormatInternalServerConfig() string {
	c := serverconfig.New()
	monitors := v.ReadMonitors()
	for _, m := range monitors {
		if m.Name == "" || c.IsComputer(m.Name) {
			continue
		}
		_ = c.AddComputer(m.Name)
	}
	c.Links = layout.MonitorsToLinks(monitors)
	for _, entry := range v.ArrayValues("internalConfig/hotkeys") {
		line := entry["hotkey"]
		if line == "" {
			continue
		}
		if h, err := serverconfig.ParseHotkeyRule(line); err == nil {
			c.Hotkeys = append(c.Hotkeys, h)
		}
	}
	return c.Format()
}
