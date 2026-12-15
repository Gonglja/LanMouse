package config

import (
	"strconv"
	"strings"
)

// InternalScreen is one cell in the GUI grid configuration.
type InternalScreen struct {
	Index int
	Name string
	IsServer bool
}

// ReadInternalGrid reads `internalConfig/screens` and returns a row-major grid.
func (v *Values) ReadInternalGrid() ([]InternalScreen, int, int) {
	width := v.IntDefaulted(KeyServerGridWidth)
	height := v.IntDefaulted(KeyServerGridHeight)
	if width <= 0 { width = 5 }
	if height <= 0 { height = 3 }
	cells := make([]InternalScreen, width*height)
	for i := range cells { cells[i] = InternalScreen{Index: i} }
	for i, entry := range v.ArrayValues("internalConfig/screens") {
		if i >= len(cells) { break }
		cells[i].Name = entry["name"]
		if cells[i].Name != "" && cells[i].Name == v.GetDefaulted(KeyCoreComputerName) { cells[i].IsServer = true }
	}
	return cells, width, height
}

// EnsureInternalGrid writes empty screen entries when no internal grid exists.
func (v *Values) EnsureInternalGrid() {
	if len(v.ArrayValues("internalConfig/screens")) > 0 { v.ValuesFixServerCell(); return }
	width, height := v.IntDefaulted(KeyServerGridWidth), v.IntDefaulted(KeyServerGridHeight)
	if width <= 0 { width = 5 }; if height <= 0 { height = 3 }
	v.Set("internalConfig/screens/size", strconv.Itoa(width*height))
	for i := 1; i <= width*height; i++ {
		v.Set("internalConfig/screens/"+strconv.Itoa(i)+"/name", "")
	}
	v.ValuesFixServerCell()
}

// ValuesFixServerCell places the local computer in the default grid position if unset.
func (v *Values) ValuesFixServerCell() {
	name := v.GetDefaulted(KeyCoreComputerName)
	if name == "" { return }
	cells, _, _ := v.ReadInternalGrid()
	found := false
	for _, c := range cells { if c.Name == name { found = true; break } }
	if found { return }
	index := 1
	if index >= len(cells) { index = len(cells)/2 }
	v.Set("internalConfig/screens/"+strconv.Itoa(index+1)+"/name", name)
}

// InternalGridToLinks converts row-major screens into screen links.
func (v *Values) InternalGridToLinks() []string {
	cells, width, height := v.ReadInternalGrid()
	if width <= 0 || height <= 0 { return nil }
	var links []string
	for i, c := range cells {
		if c.Name == "" { continue }
		links = append(links, "	"+c.Name+":")
		if i%width != 0 && cells[i-1].Name != "" { links = append(links, "		left = "+cells[i-1].Name) }
		if i%width != width-1 && cells[i+1].Name != "" { links = append(links, "		right = "+cells[i+1].Name) }
		if i >= width && cells[i-width].Name != "" { links = append(links, "		up = "+cells[i-width].Name) }
		if i+width < len(cells) && cells[i+width].Name != "" { links = append(links, "		down = "+cells[i+width].Name) }
	}
	return links
}

// FormatInternalServerConfig builds a server config from the internal grid.
func (v *Values) FormatInternalServerConfig() string {
	var b strings.Builder
	b.WriteString("section: links\n")
	for _, line := range v.InternalGridToLinks() { b.WriteString(line + "\n") }
	b.WriteString("end\n\nsection: options\n")
	for _, entry := range v.ArrayValues("internalConfig/hotkeys") {
		if entry["hotkey"] != "" { b.WriteString(entry["hotkey"] + "\n") }
	}
	b.WriteString("end\n")
	return b.String()
}
