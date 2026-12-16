package protocol

import (
	"bytes"
	"encoding/binary"
	"strconv"
	"testing"
)

func TestHelloRoundTrip(t *testing.T) {
	msg := Hello("Barrier", 1, 8)
	if len(msg) != 11 {
		t.Fatalf("hello length = %d, want 11", len(msg))
	}
	name, major, minor, err := ParseHello(msg)
	if err != nil || name != "Barrier" || major != 1 || minor != 8 {
		t.Fatalf("parsed %q %d %d: %v", name, major, minor, err)
	}
	back := HelloBack("Barrier", 1, 8, "client-1")
	name, major, minor, client, err := ParseHelloBack(back)
	if err != nil || name != "Barrier" || major != 1 || minor != 8 || client != "client-1" {
		t.Fatalf("hello-back parse failed: %v %q", err, client)
	}
}

func TestPacketFraming(t *testing.T) {
	var b bytes.Buffer
	want := []byte("DKUP\x00a\x00\x00")
	if err := WritePacket(&b, want); err != nil {
		t.Fatal(err)
	}
	got, err := ReadPacket(&b)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("packet roundtrip: %v", err)
	}
}

func TestClipboardMarshall(t *testing.T) {
	c := &Clipboard{}
	c.Set(ClipboardText, []byte("hello"))
	c.Set(ClipboardHTML, []byte("<b>hello</b>"))
	data := c.Marshal()
	got, err := UnmarshalClipboard(data, 42)
	if err != nil {
		t.Fatal(err)
	}
	if string(got.Get(ClipboardText)) != "hello" || string(got.Get(ClipboardHTML)) != "<b>hello</b>" {
		t.Fatalf("clipboard formats lost")
	}
	if got.Time != 42 {
		t.Fatalf("timestamp = %d", got.Time)
	}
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
		if err != nil {
			t.Fatalf("chunk %d: %v", i, err)
		}
		if i < len(chunks)-1 && complete {
			t.Fatalf("early completion at %d", i)
		}
		if i == len(chunks)-1 && !complete {
			t.Fatalf("final chunk did not complete")
		}
	}
	if !bytes.Equal(a.Data.Bytes(), data) {
		t.Fatalf("assembled data mismatch")
	}
}

func TestVersionedKeyboardMessages(t *testing.T) {
	p := KeyDown(8, 0x61, ModifierShift, 0x1E, "en")
	if string(p[:4]) != "DKDL" {
		t.Fatalf("code = %q", p[:4])
	}
	r := NewReader(p[4:])
	key, _ := r.U16()
	mask, _ := r.U16()
	button, _ := r.U16()
	lang, _ := r.String()
	if key != 0x61 || mask != ModifierShift || button != 0x1E || lang != "en" {
		t.Fatalf("wrong key payload")
	}
	p3 := MouseWheel(2, 12, -120)
	if len(p3) != 6 {
		t.Fatalf("legacy wheel length = %d", len(p3))
	}
	p8 := MouseWheel(3, 12, -120)
	if len(p8) != 8 {
		t.Fatalf("modern wheel length = %d", len(p8))
	}
}

func TestOptionListEncoding(t *testing.T) {
	p := SetOptions([]uint32{OptionClipboardSharing, 1, OptionClipboardSharingSize, 3072})
	r := NewReader(p[4:])
	list, err := r.U32List()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 4 || list[0] != OptionClipboardSharing || list[3] != 3072 {
		t.Fatalf("bad option list: %v", list)
	}
	if binary.BigEndian.Uint32([]byte("CLPS")) != OptionClipboardSharing {
		t.Fatal("option code mismatch")
	}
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
		if string(p[:4]) != tc.code || len(p) != tc.size {
			t.Fatalf("KeyDown(%d) = %q len %d, want %q len %d", tc.minor, p[:4], len(p), tc.code, tc.size)
		}
	}
	if len(KeyUp(0, 0x61, 0, 0x1E)) != 8 {
		t.Fatal("1.0 key-up must omit button")
	}
	if len(KeyUp(1, 0x61, 0, 0x1E)) != 10 {
		t.Fatal("1.1 key-up must include button")
	}
	if p := KeyRepeat(0, 0x61, 0, 3, 0x1E, "en"); string(p[:4]) != "DKRP" || len(p) != 10 {
		t.Fatalf("1.0 repeat %q len %d", p[:4], len(p))
	}
	if p := KeyRepeat(1, 0x61, 0, 3, 0x1E, "en"); len(p) != 12 {
		t.Fatalf("1.1 repeat len %d", len(p))
	}
	if p := KeyRepeat(8, 0x61, 0, 3, 0x1E, "en"); len(p) != 18 {
		t.Fatalf("1.8 repeat len %d", len(p))
	}
	if p := Incompatible(1, 8); string(p[:4]) != "EICV" || len(p) != 8 {
		t.Fatalf("incompatible = %q len %d", p[:4], len(p))
	}
}

func TestClipboardAssemblerLimitDefault100MB(t *testing.T) {
	var a ClipboardAssembler
	over := strconv.FormatUint(MaxClipboardSize+1, 10)
	if complete, err := a.Add(ClipboardChunkMessage(0, 1, ChunkDataStart, []byte(over))); err != nil || complete {
		t.Fatalf("start: complete=%v err=%v", complete, err)
	}
	if !a.Oversize {
		t.Fatal("expected oversize state")
	}
	if _, err := a.Add(ClipboardChunkMessage(0, 1, ChunkData, []byte("ignored"))); err != nil {
		t.Fatalf("chunk while oversize: %v", err)
	}
	if a.Data.Len() != 0 {
		t.Fatalf("oversize payload must not be buffered, got %d bytes", a.Data.Len())
	}
	if _, err := a.Add(ClipboardChunkMessage(0, 1, ChunkDataEnd, nil)); err != ErrLimitExceeded {
		t.Fatalf("end error = %v, want ErrLimitExceeded", err)
	}
	if a.Active || a.Oversize || a.Data.Len() != 0 {
		t.Fatal("assembler must reset after limit error")
	}
	// Reset assembler remains usable.
	data := (&Clipboard{Present: [TotalFormats]bool{true}}).Marshal()
	_ = data
	var b ClipboardAssembler
	clip := &Clipboard{}
	clip.Set(ClipboardText, []byte("ok"))
	blob := clip.Marshal()
	chunks := [][]byte{
		ClipboardChunkMessage(0, 2, ChunkDataStart, []byte(strconv.Itoa(len(blob)))),
		ClipboardChunkMessage(0, 2, ChunkData, blob),
		ClipboardChunkMessage(0, 2, ChunkDataEnd, nil),
	}
	for i, c := range chunks {
		done, err := b.Add(c)
		if err != nil {
			t.Fatalf("chunk %d: %v", i, err)
		}
		if i < len(chunks)-1 && done {
			t.Fatalf("unexpected early completion")
		}
		if i == len(chunks)-1 && !done {
			t.Fatalf("expected completion")
		}
	}
}

func TestClipboardAssemblerCustomLimit(t *testing.T) {
	var a ClipboardAssembler
	a.Limit = 4
	if _, err := a.Add(ClipboardChunkMessage(0, 1, ChunkDataStart, []byte("5"))); err != nil {
		t.Fatal(err)
	}
	if !a.Oversize {
		t.Fatal("limit not applied")
	}
}

func TestDFTRRoundTrip(t *testing.T) {
	files := []FileEntry{{Path: "a.txt", Size: 5}, {Path: "dir/b.bin", Size: 5 << 30}}
	total := uint64(5 + (5 << 30))
	start, err := ParseDFTR(FileStartMessage(42, total, files))
	if err != nil {
		t.Fatal(err)
	}
	if start.Kind != FileTransferStart || start.TransferID != 42 || start.TotalBytes != total || len(start.Files) != 2 {
		t.Fatalf("bad start: %+v", start)
	}
	if start.Files[0].Path != "a.txt" || start.Files[1].Size != 5<<30 {
		t.Fatalf("bad files: %+v", start.Files)
	}
	chunk, err := ParseDFTR(FileChunkMessage(42, 1, 1<<33, []byte("hello")))
	if err != nil {
		t.Fatal(err)
	}
	if chunk.Kind != FileTransferChunk || chunk.FileIndex != 1 || chunk.Offset != 1<<33 || string(chunk.Data) != "hello" {
		t.Fatalf("bad chunk: %+v", chunk)
	}
	end, err := ParseDFTR(FileEndMessage(42, total))
	if err != nil || end.Kind != FileTransferEnd || end.TotalBytes != total {
		t.Fatalf("bad end: %+v err=%v", end, err)
	}
	cancel, err := ParseDFTR(FileCancelMessage(42))
	if err != nil || cancel.Kind != FileTransferCancel {
		t.Fatalf("bad cancel: %+v err=%v", cancel, err)
	}
}

func TestDFTRLimits(t *testing.T) {
	// Exactly 16GB is accepted.
	max := uint64(MaxFileTransferSize)
	if _, err := ParseDFTR(FileStartMessage(1, max, []FileEntry{{Path: "big", Size: max}})); err != nil {
		t.Fatalf("16GB start rejected: %v", err)
	}
	// Over 16GB is rejected.
	if _, err := ParseDFTR(FileStartMessage(1, max+1, []FileEntry{{Path: "big", Size: max + 1}})); err != ErrLimitExceeded {
		t.Fatalf("over limit error = %v, want ErrLimitExceeded", err)
	}
	// Oversized chunk data is rejected.
	big := make([]byte, FileChunkSize+1)
	if _, err := ParseDFTR(FileChunkMessage(1, 0, 0, big)); err != ErrLimitExceeded {
		t.Fatalf("oversize chunk error = %v", err)
	}
	// Manifest mismatch.
	bad := NewWriter(MsgDFileTransfer).U8(FileTransferStart).U32(1).U64(10).U16(1).String("a").U64(9).Bytes()
	if _, err := ParseDFTR(bad); err == nil {
		t.Fatal("manifest mismatch must fail")
	}
}

func TestClipboardAssemblerAcceptsBitmapID(t *testing.T) {
	const bitmap = uint8(ClipboardBitmap)
	clip := &Clipboard{}
	clip.Set(ClipboardBitmap, []byte("png-bytes"))
	blob := clip.Marshal()
	var a ClipboardAssembler
	chunks := [][]byte{
		ClipboardChunkMessage(bitmap, 3, ChunkDataStart, []byte(strconv.Itoa(len(blob)))),
		ClipboardChunkMessage(bitmap, 3, ChunkData, blob),
		ClipboardChunkMessage(bitmap, 3, ChunkDataEnd, nil),
	}
	for i, c := range chunks {
		done, err := a.Add(c)
		if err != nil {
			t.Fatalf("chunk %d: %v", i, err)
		}
		if i == len(chunks)-1 && !done {
			t.Fatal("bitmap clipboard not completed")
		}
	}
	if a.ID != bitmap {
		t.Fatalf("assembler id = %d, want %d", a.ID, bitmap)
	}
	decoded, err := UnmarshalClipboard(a.Data.Bytes(), 0)
	if err != nil || string(decoded.Get(ClipboardBitmap)) != "png-bytes" {
		t.Fatalf("decoded bitmap = %q err=%v", decoded.Get(ClipboardBitmap), err)
	}
}
