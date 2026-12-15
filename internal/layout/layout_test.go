package layout

import "testing"

func TestGridNeighbor(t *testing.T) {
	if n, ok := Neighbor(3, 3, 3, "left"); ok || n != -1 { t.Fatalf("left edge = %d %v", n, ok) }
	if n, ok := Neighbor(4, 3, 3, "right"); !ok || n != 5 { t.Fatalf("right = %d %v", n, ok) }
	if n, ok := Neighbor(4, 3, 3, "up"); !ok || n != 1 { t.Fatalf("up = %d %v", n, ok) }
	if n, ok := Neighbor(4, 3, 3, "down"); !ok || n != 7 { t.Fatalf("down = %d %v", n, ok) }
	if _, ok := Neighbor(8, 3, 3, "down"); ok { t.Fatal("bottom edge should not have down neighbor") }
}

func TestMapEdgePosition(t *testing.T) {
	if got := MapEdgePosition(50, 100, 200); got != 100 { t.Fatalf("mapped = %d", got) }
	if got := MapEdgePosition(999, 100, 200); got != 199 { t.Fatalf("clamped = %d", got) }
	if got := MapEdgePosition(0, 0, 200); got != 0 { t.Fatalf("zero span = %d", got) }
}

func TestScrollScale(t *testing.T) {
	if got := ScaleScroll(120, 1500, 1000, false); got != 180 { t.Fatalf("scaled = %d", got) }
	if got := ScaleScroll(120, 1500, 1000, true); got != -180 { t.Fatalf("inverted = %d", got) }
	if got := ScaleScroll(120, 1500, 0, false); got != 0 { t.Fatalf("zero denom = %d", got) }
}

func TestClassifyMessage(t *testing.T) {
	if ClassifyMessage("CINN") != "command" || ClassifyMessage("DKDL") != "data" || ClassifyMessage("QINF") != "query" || ClassifyMessage("EBAD") != "error" || ClassifyMessage("ZZZZ") != "unknown" { t.Fatal("message classification mismatch") }
}
