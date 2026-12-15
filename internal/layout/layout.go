// Package layout implements screen placement, edge mapping and scroll helpers.
package layout

import "strings"

// Neighbor finds the adjacent cell in a row-major placement grid.
func Neighbor(index, columns, rows int, direction string) (int, bool) {
	if columns <= 0 || rows <= 0 || index < 0 || index >= columns*rows {
		return -1, false
	}
	switch strings.ToLower(direction) {
	case "left":
		if index%columns == 0 { return -1, false }
		return index - 1, true
	case "right":
		if index%columns == columns-1 { return -1, false }
		return index + 1, true
	case "up":
		if index < columns { return -1, false }
		return index - columns, true
	case "down":
		if index >= (rows-1)*columns { return -1, false }
		return index + columns, true
	default:
		return -1, false
	}
}

// MapEdgePosition maps a position on a source edge to a position on a target edge of different length.
func MapEdgePosition(pos, sourceLen, targetLen int) int {
	if sourceLen <= 0 || targetLen <= 0 { return 0 }
	if pos < 0 { pos = 0 }
	if pos > sourceLen { pos = sourceLen }
	p := pos * targetLen / sourceLen
	if p >= targetLen { p = targetLen - 1 }
	if p < 0 { p = 0 }
	return p
}

// MapPosition is an alias for MapEdgePosition using a fractional edge coordinate helper.
func MapPosition(fraction float64, sourceSpan, targetSpan int) int {
	if sourceSpan <= 0 || targetSpan <= 0 { return 0 }
	if fraction < 0 { fraction = 0 }
	if fraction > 1 { fraction = 1 }
	return MapEdgePosition(int(fraction*float64(sourceSpan)), sourceSpan, targetSpan)
}

// ScaleScroll scales a wheel delta by the ratio of active to remote desktop geometry.
func ScaleScroll(delta, remoteSpan, localSpan int, invert bool) int {
	if localSpan <= 0 || remoteSpan <= 0 { return 0 }
	v := delta * remoteSpan / localSpan
	if invert { v = -v }
	return v
}

// SetScrollScale applies a fractional scroll scale and optional inversion.
func SetScrollScale(delta int, scale float64, invert bool) int {
	v := int(float64(delta) * scale)
	if invert { v = -v }
	return v
}

// ClassifyMessage classifies a protocol message code by its first byte.
func ClassifyMessage(code string) string {
	if code == "" { return "unknown" }
	switch code[0] {
	case 'C': return "command"
	case 'D': return "data"
	case 'Q': return "query"
	case 'E': return "error"
	default: return "unknown"
	}
}
