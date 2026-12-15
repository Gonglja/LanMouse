package protocol

import (
	"bytes"
	"encoding/binary"
	"strconv"
	"testing"
)

func TestHelloRoundTrip(t *testing.T) {
	msg := Hello("Barrier", 1, 8)
	if len(msg) != 11 { t.Fatalf("hello length = %d, want 11", len(msg)) }
	name, major, minor, err := ParseHello(msg)
	if err != nil || name != "Barrier" || major != 1 || minor != 8 { t.Fatalf("parsed %q %d %d: %v", name, major, minor, err) }
	back := HelloBack("Barrier", 1, 8, "client-1")
	name, major, minor, client, err := ParseHelloBack(back)
	if err != nil || name != "Barrier" || major != 1 || minor != 8 || client != "client-1" { t.Fatalf("hello-back parse failed: %v %q", err, client) }
}

func TestPacketFraming(t *testing.T) {
	var b bytes.Buffer
	want := []byte("DKUP\x00a\x00\x00")
	if err := WritePacket(&b, want); err != nil { t.Fatal(err) }
	got, err := ReadPacket(&b)
	if err != nil || !bytes.Equal(got, want) { t.Fatalf("packet roundtrip: %v", err) }
}

func TestClipboardMarshall(t *testing.T) {
	c := &Clipboard{}
	c.Set(ClipboardText, []byte("hello"))
	c.Set(ClipboardHTML, []byte("<b>hello</b>"))
	data := c.Marshal()
	got, err := UnmarshalClipboard(data, 42)
	if err != nil { t.Fatal(err) }
	if string(got.Get(ClipboardText)) != "hello" || string(got.Get(ClipboardHTML)) != "<b>hello</b>" { t.Fatalf("clipboard formats lost") }
	if got.Time != 42 { t.Fatalf("timestamp = %d", got.Time) }
}

func TestClipboardChunkAssembly(t *testing.T) {
	c := &Clipboard{}
	c.Set(ClipboardText, []byte("abcdef"))
	data := c.Marshal()
	var a ClipboardAssembler
	chunks := [][]byte{
		ClipboardChunkMessage(0, 7, ChunkDataStart, []byte(strconv.Itoa(len(data)))),
		ClipboardChunkMessage(0, 7, ChunkData, data[:2]),
		ClipboardChunkMessage(0, 7, ChunkData, data[2:]),
		ClipboardChunkMessage(0, 7, ChunkDataEnd, nil),
	}
	for i, chunk := range chunks {
		complete, err := a.Add(chunk)
		if err != nil { t.Fatalf("chunk %d: %v", i, err) }
		if i < len(chunks)-1 && complete { t.Fatalf("early completion at %d", i) }
		if i == len(chunks)-1 && !complete { t.Fatalf("final chunk did not complete") }
	}
	if !bytes.Equal(a.Data.Bytes(), data) { t.Fatalf("assembled data mismatch") }
}

func TestVersionedKeyboardMessages(t *testing.T) {
	p := KeyDown(8, 0x61, ModifierShift, 0x1E, "en")
	if string(p[:4]) != "DKDL" { t.Fatalf("code = %q", p[:4]) }
	r := NewReader(p[4:]); key, _ := r.U16(); mask, _ := r.U16(); button, _ := r.U16(); lang, _ := r.String()
	if key != 0x61 || mask != ModifierShift || button != 0x1E || lang != "en" { t.Fatalf("wrong key payload") }
	p3 := MouseWheel(2, 12, -120)
	if len(p3) != 6 { t.Fatalf("legacy wheel length = %d", len(p3)) }
	p8 := MouseWheel(3, 12, -120)
	if len(p8) != 8 { t.Fatalf("modern wheel length = %d", len(p8)) }
}

func TestOptionListEncoding(t *testing.T) {
	p := SetOptions([]uint32{OptionClipboardSharing, 1, OptionClipboardSharingSize, 3072})
	r := NewReader(p[4:]); list, err := r.U32List()
	if err != nil { t.Fatal(err) }
	if len(list) != 4 || list[0] != OptionClipboardSharing || list[3] != 3072 { t.Fatalf("bad option list: %v", list) }
	if binary.BigEndian.Uint32([]byte("CLPS")) != OptionClipboardSharing { t.Fatal("option code mismatch") }
}

func TestKeyMessageCompatibility(t *testing.T) {
	// Wire format details for protocol versions 1.0 / 1.1 / 1.8.
	cases := []struct {
		minor uint16
		code  string
		size  int
	}{
		{0, "DKDN", 8}, {1, "DKDN", 10}, {6, "DKDN", 10}, {7, "DKDN", 10}, {8, "DKDL", 16},
	}
	for _, tc := range cases {
		p := KeyDown(tc.minor, 0x61, ModifierShift, 0x1E, "en")
		if string(p[:4]) != tc.code || len(p) != tc.size { t.Fatalf("KeyDown(%d) = %q len %d, want %q len %d", tc.minor, p[:4], len(p), tc.code, tc.size) }
	}
	if len(KeyUp(0, 0x61, 0, 0x1E)) != 8 { t.Fatal("1.0 key-up must omit button") }
	if len(KeyUp(1, 0x61, 0, 0x1E)) != 10 { t.Fatal("1.1 key-up must include button") }
	if p := KeyRepeat(0, 0x61, 0, 3, 0x1E, "en"); string(p[:4]) != "DKRP" || len(p) != 10 { t.Fatalf("1.0 repeat %q len %d", p[:4], len(p)) }
	if p := KeyRepeat(1, 0x61, 0, 3, 0x1E, "en"); len(p) != 12 { t.Fatalf("1.1 repeat len %d", len(p)) }
	if p := KeyRepeat(8, 0x61, 0, 3, 0x1E, "en"); len(p) != 18 { t.Fatalf("1.8 repeat len %d", len(p)) }
	if p := Incompatible(1, 8); string(p[:4]) != "EICV" || len(p) != 8 { t.Fatalf("incompatible = %q len %d", p[:4], len(p)) }
}
