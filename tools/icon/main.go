// Command icon renders the Lan Mouse application icon and writes every
// platform asset derived from it: the desktop tray/window PNGs, the Windows
// resource objects (.syso) that embed the icon into the GUI executable, and
// the Android launcher icons (legacy densities plus adaptive icon layers).
//
// Run from the repository root:
//
//	go run ./tools/icon
package main

import (
	"bytes"
	"encoding/binary"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
)

// The icon is described in a 512x512 design space: a blue gradient rounded
// square with a white mouse pointer and a white Wi-Fi symbol (a dot with two
// arcs) in the top right corner.
const designSize = 512.0

var (
	bgLight = color.NRGBA{R: 0x4a, G: 0x9b, B: 0xff, A: 0xff}
	bgDark  = color.NRGBA{R: 0x1e, G: 0x63, B: 0xe0, A: 0xff}
	white   = color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}
)

// Pointer polygon (classic mouse arrow), in the 512 design space. Its
// bounding box spans x 96..336, y 104..444 (center 216, 274).
var pointerPts = [][2]float64{
	{96, 104}, {96, 404}, {176, 324}, {236, 444},
	{296, 404}, {236, 304}, {336, 304},
}

// Placement of the glyph inside the unit square: the pointer sits left of
// center, the Wi-Fi dot with its two arcs top right.
const (
	ptrScale  = 0.70
	ptrCX     = 0.35
	ptrCY     = 0.535
	wifiCX    = 0.685
	wifiCY    = 0.43
	dotR      = 0.029
	arcR1     = 0.088
	arcR2     = 0.160
	arcA0     = -142.0
	arcA1     = -38.0
	arcStroke = 0.045
)

// Glyph bounding box center in the icon layout, used to center the glyph in
// Android's adaptive icon safe zone.
const (
	glyphCX = 0.50976
	glyphCY = 0.50746
)

type canvas struct {
	n   int
	img *image.NRGBA
}

func newCanvas(size int) *canvas {
	n := size * 4
	return &canvas{n: n, img: image.NewNRGBA(image.Rect(0, 0, n, n))}
}

func (c *canvas) blend(x, y int, col color.NRGBA, cov float64) {
	if x < 0 || y < 0 || x >= c.n || y >= c.n || cov <= 0 {
		return
	}
	d := c.img.Pix[c.img.PixOffset(x, y):]
	sa := float64(col.A) / 255 * cov
	da := float64(d[3]) / 255
	oa := sa + da*(1-sa)
	if oa <= 0 {
		return
	}
	src := [3]uint8{col.R, col.G, col.B}
	for k := 0; k < 3; k++ {
		sc := float64(src[k])
		dc := float64(d[k])
		d[k] = uint8(math.Round((sc*sa + dc*da*(1-sa)) / oa))
	}
	d[3] = uint8(math.Round(oa * 255))
}

// gradient paints a diagonal gradient over the box (x0,y0)-(x1,y1).
func gradient(x0, y0, x1, y1 float64) func(px, py float64) color.NRGBA {
	span := (x1 - x0) + (y1 - y0)
	return func(px, py float64) color.NRGBA {
		t := ((px - x0) + (py - y0)) / span
		t = math.Max(0, math.Min(1, t))
		return color.NRGBA{
			R: uint8(math.Round(float64(bgLight.R)*(1-t) + float64(bgDark.R)*t)),
			G: uint8(math.Round(float64(bgLight.G)*(1-t) + float64(bgDark.G)*t)),
			B: uint8(math.Round(float64(bgLight.B)*(1-t) + float64(bgDark.B)*t)),
			A: 0xff,
		}
	}
}

func (c *canvas) fillRRect(x0, y0, x1, y1, r float64, paint func(px, py float64) color.NRGBA) {
	n := float64(c.n)
	ax, ay, bx, by, rr := x0*n, y0*n, x1*n, y1*n, r*n
	cx, cy := (ax+bx)/2, (ay+by)/2
	hw, hh := (bx-ax)/2, (by-ay)/2
	for y := int(ay) - 1; y <= int(by)+1; y++ {
		for x := int(ax) - 1; x <= int(bx)+1; x++ {
			px, py := float64(x)+0.5, float64(y)+0.5
			dx := math.Abs(px-cx) - (hw - rr)
			dy := math.Abs(py-cy) - (hh - rr)
			if dx < 0 {
				dx = 0
			}
			if dy < 0 {
				dy = 0
			}
			if dx*dx+dy*dy <= rr*rr {
				col := paint((px)/n, (py)/n)
				c.blend(x, y, col, float64(col.A)/255)
			}
		}
	}
}

func (c *canvas) fillCirclePaint(cx, cy, r float64, paint func(px, py float64) color.NRGBA) {
	n := float64(c.n)
	ocx, ocy, or := cx*n, cy*n, r*n
	for y := int(ocy-or) - 1; y <= int(ocy+or)+1; y++ {
		for x := int(ocx-or) - 1; x <= int(ocx+or)+1; x++ {
			dx, dy := float64(x)+0.5-ocx, float64(y)+0.5-ocy
			if dx*dx+dy*dy <= or*or {
				col := paint((float64(x)+0.5)/n, (float64(y)+0.5)/n)
				c.blend(x, y, col, float64(col.A)/255)
			}
		}
	}
}

func (c *canvas) fillCircle(cx, cy, r float64, col color.NRGBA) {
	c.fillCirclePaint(cx, cy, r, func(float64, float64) color.NRGBA { return col })
}

func (c *canvas) fillPoly(pts [][2]float64, col color.NRGBA) {
	n := float64(c.n)
	hi := make([][2]float64, len(pts))
	minX, minY, maxX, maxY := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for i, p := range pts {
		x, y := p[0]*n, p[1]*n
		hi[i] = [2]float64{x, y}
		minX, maxX = math.Min(minX, x), math.Max(maxX, x)
		minY, maxY = math.Min(minY, y), math.Max(maxY, y)
	}
	for y := int(minY) - 1; y <= int(maxY)+1; y++ {
		for x := int(minX) - 1; x <= int(maxX)+1; x++ {
			px, py := float64(x)+0.5, float64(y)+0.5
			in := false
			for i, j := 0, len(hi)-1; i < len(hi); j, i = i, i+1 {
				xi, yi := hi[i][0], hi[i][1]
				xj, yj := hi[j][0], hi[j][1]
				if (yi > py) != (yj > py) && px < (xj-xi)*(py-yi)/(yj-yi)+xi {
					in = !in
				}
			}
			if in {
				c.blend(x, y, col, 1)
			}
		}
	}
}

func (c *canvas) strokeArc(cx, cy, r, a0, a1, w float64, col color.NRGBA) {
	n := float64(c.n)
	ocx, ocy, or, ow := cx*n, cy*n, r*n, w*n
	A0, A1 := a0*math.Pi/180, a1*math.Pi/180
	capR := ow / 2
	ex0, ey0 := ocx+or*math.Cos(A0), ocy+or*math.Sin(A0)
	ex1, ey1 := ocx+or*math.Cos(A1), ocy+or*math.Sin(A1)
	pad := or + capR
	for y := int(ocy-pad) - 1; y <= int(ocy+pad)+1; y++ {
		for x := int(ocx-pad) - 1; x <= int(ocx+pad)+1; x++ {
			px, py := float64(x)+0.5, float64(y)+0.5
			dx, dy := px-ocx, py-ocy
			d := math.Hypot(dx, dy)
			ang := math.Atan2(dy, dx)
			onArc := false
			if math.Abs(d-or) <= capR {
				for k := -2; k <= 2; k++ {
					a := ang + 2*math.Pi*float64(k)
					if a >= A0 && a <= A1 {
						onArc = true
						break
					}
				}
			}
			if !onArc {
				if (px-ex0)*(px-ex0)+(py-ey0)*(py-ey0) <= capR*capR {
					onArc = true
				} else if (px-ex1)*(px-ex1)+(py-ey1)*(py-ey1) <= capR*capR {
					onArc = true
				}
			}
			if onArc {
				c.blend(x, y, col, 1)
			}
		}
	}
}

// drawGlyph draws the pointer and Wi-Fi symbol. Full icons keep the canonical
// layout; adaptive foregrounds recenter and shrink the whole glyph into
// Android's 66dp safe zone.
func drawGlyph(c *canvas, adaptive bool) {
	const safeScale = 0.70
	scale := 1.0
	var recenter func(x, y float64) (float64, float64) = func(x, y float64) (float64, float64) { return x, y }
	if adaptive {
		scale = safeScale
		recenter = func(x, y float64) (float64, float64) {
			return (x-glyphCX)*safeScale + 0.5, (y-glyphCY)*safeScale + 0.5
		}
	}
	ptr := func(p [2]float64) (float64, float64) {
		x := ((p[0]-216)*ptrScale)/designSize + ptrCX
		y := ((p[1]-274)*ptrScale)/designSize + ptrCY
		return recenter(x, y)
	}
	pts := make([][2]float64, len(pointerPts))
	for i, p := range pointerPts {
		pts[i][0], pts[i][1] = ptr(p)
	}
	c.fillPoly(pts, white)

	wx, wy := recenter(wifiCX, wifiCY)
	c.fillCircle(wx, wy, dotR*scale, white)
	c.strokeArc(wx, wy, arcR1*scale, arcA0, arcA1, arcStroke*scale, white)
	c.strokeArc(wx, wy, arcR2*scale, arcA0, arcA1, arcStroke*scale, white)
}

type variant int

const (
	varRounded variant = iota
	varCircle
	varForeground
)

func renderIcon(size int, v variant) *image.NRGBA {
	c := newCanvas(size)
	bg := gradient(0.04, 0.04, 0.96, 0.96)
	switch v {
	case varRounded:
		c.fillRRect(0.04, 0.04, 0.96, 0.96, 0.22, bg)
		drawGlyph(c, false)
	case varCircle:
		c.fillCirclePaint(0.5, 0.5, 0.46, bg)
		drawGlyph(c, false)
	case varForeground:
		drawGlyph(c, true)
	}
	return c.downsample(size)
}

func (c *canvas) downsample(size int) *image.NRGBA {
	out := image.NewNRGBA(image.Rect(0, 0, size, size))
	f := c.n / size
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			var r, g, b, a float64
			for sy := 0; sy < f; sy++ {
				for sx := 0; sx < f; sx++ {
					p := c.img.Pix[c.img.PixOffset(x*f+sx, y*f+sy):]
					pa := float64(p[3]) / 255
					r += float64(p[0]) * pa
					g += float64(p[1]) * pa
					b += float64(p[2]) * pa
					a += pa
				}
			}
			if a > 0 {
				d := out.Pix[out.PixOffset(x, y):]
				d[0] = uint8(math.Round(r / a))
				d[1] = uint8(math.Round(g / a))
				d[2] = uint8(math.Round(b / a))
				d[3] = uint8(math.Round(a / float64(f*f) * 255))
			}
		}
	}
	return out
}

var pngCache = map[[2]int][]byte{}

func iconPNG(size int, v variant) []byte {
	key := [2]int{size, int(v)}
	if b, ok := pngCache[key]; ok {
		return b
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, renderIcon(size, v)); err != nil {
		panic(err)
	}
	pngCache[key] = buf.Bytes()
	return buf.Bytes()
}

func writeFile(path string, data []byte) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Printf("wrote %s (%d bytes)\n", path, len(data))
}

// icoSizes are the sizes embedded in the Windows executables.
var icoSizes = []int{16, 24, 32, 48, 64, 128, 256}

// buildSyso builds a COFF object containing RT_ICON/RT_GROUP_ICON resources
// with PNG payloads, which the Go linker links into the Windows executable.
func buildSyso(goarch string) ([]byte, error) {
	arch, ok := map[string]struct{ machine, relocation uint16 }{
		"amd64": {0x8664, 0x0003}, // IMAGE_REL_AMD64_ADDR32NB
		"arm64": {0xAA64, 0x0002}, // IMAGE_REL_ARM64_ADDR32NB
	}[goarch]
	if !ok {
		return nil, fmt.Errorf("no Windows resources for %s", goarch)
	}
	const (
		rtIcon      = 3
		rtGroupIcon = 14
	)
	images := make([][]byte, len(icoSizes))
	for i, s := range icoSizes {
		images[i] = iconPNG(s, varRounded)
	}
	res := map[uint16]map[uint16][]byte{rtIcon: {}}
	var group bytes.Buffer
	_ = binary.Write(&group, binary.LittleEndian, [3]uint16{0, 1, uint16(len(images))})
	for i, img := range images {
		id := uint16(i + 1)
		res[rtIcon][id] = img
		dim := byte(icoSizes[i])
		if icoSizes[i] >= 256 {
			dim = 0
		}
		group.Write([]byte{dim, dim, 0, 0})
		_ = binary.Write(&group, binary.LittleEndian, [2]uint16{1, 32})
		_ = binary.Write(&group, binary.LittleEndian, uint32(len(img)))
		_ = binary.Write(&group, binary.LittleEndian, id)
	}
	res[rtGroupIcon] = map[uint16][]byte{1: group.Bytes()}

	types := []uint16{rtIcon, rtGroupIcon}
	dirSize := func(n int) int { return 16 + 8*n }
	size := dirSize(len(types))
	for _, t := range types {
		size += dirSize(len(res[t])) + len(res[t])*dirSize(1)
	}
	entriesAt := size
	count := 0
	for _, t := range types {
		count += len(res[t])
	}
	dataAt := entriesAt + 16*count

	raw := make([]byte, dataAt)
	le := binary.LittleEndian
	dir := func(at, n int) {
		le.PutUint16(raw[at+14:], uint16(n)) // NumberOfIdEntries
	}
	var relocs []uint32
	var data bytes.Buffer
	dir(0, len(types))
	next := dirSize(len(types))
	entry := entriesAt
	for i, t := range types {
		le.PutUint32(raw[16+8*i:], uint32(t))
		le.PutUint32(raw[16+8*i+4:], uint32(next)|0x80000000)
		var ids []uint16
		for id := range res[t] {
			ids = append(ids, id)
		}
		for a := 0; a < len(ids); a++ {
			for b := a + 1; b < len(ids); b++ {
				if ids[b] < ids[a] {
					ids[a], ids[b] = ids[b], ids[a]
				}
			}
		}
		idDir := next
		dir(idDir, len(ids))
		next += dirSize(len(ids))
		for j, id := range ids {
			le.PutUint32(raw[idDir+16+8*j:], uint32(id))
			le.PutUint32(raw[idDir+16+8*j+4:], uint32(next)|0x80000000)
			dir(next, 1)
			le.PutUint32(raw[next+16:], 1033) // en-US
			le.PutUint32(raw[next+20:], uint32(entry))
			next += dirSize(1)

			for data.Len()%8 != 0 {
				data.WriteByte(0)
			}
			le.PutUint32(raw[entry:], uint32(dataAt+data.Len())) // OffsetToData
			le.PutUint32(raw[entry+4:], uint32(len(res[t][id])))
			relocs = append(relocs, uint32(entry))
			entry += 16
			data.Write(res[t][id])
		}
	}
	raw = append(raw, data.Bytes()...)
	for len(raw)%4 != 0 {
		raw = append(raw, 0)
	}

	var out bytes.Buffer
	const headerSize, sectionHeaderSize = 20, 40
	rawAt := headerSize + sectionHeaderSize
	relocAt := rawAt + len(raw)
	symbolsAt := relocAt + 10*len(relocs)
	_ = binary.Write(&out, le, struct {
		Machine, Sections                   uint16
		Time, Symbols, SymbolCount          uint32
		OptionalHeaderSize, Characteristics uint16
	}{arch.machine, 1, 0, uint32(symbolsAt), 1, 0, 0})
	_ = binary.Write(&out, le, struct {
		Name                                        [8]byte
		VirtualSize, VirtualAddress, RawSize, RawAt uint32
		RelocAt, LineNumbersAt                      uint32
		Relocs, LineNumbers                         uint16
		Characteristics                             uint32
	}{[8]byte{'.', 'r', 's', 'r', 'c'}, 0, 0, uint32(len(raw)), uint32(rawAt), uint32(relocAt), 0, uint16(len(relocs)), 0, 0x40000040})
	out.Write(raw)
	for _, r := range relocs {
		_ = binary.Write(&out, le, r)              // VirtualAddress
		_ = binary.Write(&out, le, uint32(0))      // symbol 0: the section
		_ = binary.Write(&out, le, arch.relocation)
	}
	// The section symbol, then an empty string table.
	out.Write([]byte{'.', 'r', 's', 'r', 'c', 0, 0, 0})
	_ = binary.Write(&out, le, uint32(0)) // Value
	_ = binary.Write(&out, le, uint16(1)) // SectionNumber
	_ = binary.Write(&out, le, uint16(0)) // Type
	out.Write([]byte{3, 0})               // IMAGE_SYM_CLASS_STATIC, no aux symbols
	_ = binary.Write(&out, le, uint32(4))
	return out.Bytes(), nil
}

func main() {
	root := flag.String("root", ".", "repository root")
	flag.Parse()
	abs, err := filepath.Abs(*root)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	at := func(parts ...string) string {
		return filepath.Join(append([]string{abs}, parts...)...)
	}

	// Desktop: embedded PNGs for the tray, window, taskbar and Dock icons.
	writeFile(at("internal", "gui", "assets", "icon.png"), iconPNG(256, varRounded))
	writeFile(at("internal", "gui", "assets", "tray.png"), iconPNG(32, varRounded))

	// Windows executables: the icon resource lives in arch-specific .syso
	// objects picked up by the Go linker for GOOS=windows builds.
	for _, arch := range []string{"amd64", "arm64"} {
		syso, err := buildSyso(arch)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		writeFile(at("cmd", "lan-mouse-gui", "rsrc_windows_"+arch+".syso"), syso)
	}

	// Android launcher icons: legacy PNG densities plus the adaptive icon
	// layers (vector-ish gradient background drawable + foreground PNGs).
	res := func(parts ...string) string {
		return at(append([]string{"android", "app", "src", "main", "res"}, parts...)...)
	}
	legacy := []struct {
		dir  string
		size int
	}{
		{"mdpi", 48}, {"hdpi", 72}, {"xhdpi", 96}, {"xxhdpi", 144}, {"xxxhdpi", 192},
	}
	for _, d := range legacy {
		writeFile(res("mipmap-"+d.dir, "ic_launcher.png"), iconPNG(d.size, varRounded))
		writeFile(res("mipmap-"+d.dir, "ic_launcher_round.png"), iconPNG(d.size, varCircle))
	}
	foreground := []struct {
		dir  string
		size int
	}{
		{"mdpi", 108}, {"hdpi", 162}, {"xhdpi", 216}, {"xxhdpi", 324}, {"xxxhdpi", 432},
	}
	for _, d := range foreground {
		writeFile(res("drawable-"+d.dir, "ic_launcher_foreground.png"), iconPNG(d.size, varForeground))
	}
	writeFile(res("drawable", "ic_launcher_background.xml"), []byte(`<?xml version="1.0" encoding="utf-8"?>
<shape xmlns:android="http://schemas.android.com/apk/res/android"
    android:shape="rectangle">
    <gradient
        android:angle="315"
        android:startColor="#FF4A9BFF"
        android:endColor="#FF1E63E0"
        android:type="linear" />
</shape>
`))
	adaptive := []byte(`<?xml version="1.0" encoding="utf-8"?>
<adaptive-icon xmlns:android="http://schemas.android.com/apk/res/android">
    <background android:drawable="@drawable/ic_launcher_background" />
    <foreground android:drawable="@drawable/ic_launcher_foreground" />
</adaptive-icon>
`)
	writeFile(res("mipmap-anydpi-v26", "ic_launcher.xml"), adaptive)
	writeFile(res("mipmap-anydpi-v26", "ic_launcher_round.xml"), adaptive)
}
