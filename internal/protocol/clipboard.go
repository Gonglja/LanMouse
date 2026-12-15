package protocol

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"strconv"
)

// Clipboard is an in-memory protocol clipboard snapshot.
type Clipboard struct {
	Data    [TotalFormats][]byte
	Present [TotalFormats]bool
	Time    uint32
}

// Empty clears the clipboard and marks it owned.
func (c *Clipboard) Empty() { for i := range c.Data { c.Data[i] = nil; c.Present[i] = false }; c.Time++ }

// Set replaces data in one format.
func (c *Clipboard) Set(format uint32, data []byte) {
	if format >= TotalFormats { return }
	c.Data[format] = append([]byte(nil), data...)
	c.Present[format] = true
}

// Get returns clipboard data for a format.
func (c *Clipboard) Get(format uint32) []byte {
	if format >= TotalFormats || !c.Present[format] { return nil }
	return c.Data[format]
}

// Has reports whether a format is present.
func (c *Clipboard) Has(format uint32) bool { return format < TotalFormats && c.Present[format] }

// Marshal serializes a clipboard using the wire format:
// u32 format count, then repeated u32 format, u32 length, bytes.
func (c *Clipboard) Marshal() []byte {
	var b bytes.Buffer
	var n uint32
	for i := 0; i < TotalFormats; i++ { if c.Present[i] { n++ } }
	var tmp [4]byte
	binary.BigEndian.PutUint32(tmp[:], n); b.Write(tmp[:])
	for i := 0; i < TotalFormats; i++ {
		if !c.Present[i] { continue }
		binary.BigEndian.PutUint32(tmp[:], uint32(i)); b.Write(tmp[:])
		binary.BigEndian.PutUint32(tmp[:], uint32(len(c.Data[i]))); b.Write(tmp[:])
		b.Write(c.Data[i])
	}
	return b.Bytes()
}

// UnmarshalClipboard parses a protocol clipboard blob.
func UnmarshalClipboard(data []byte, timestamp uint32) (*Clipboard, error) {
	if len(data) < 4 { return nil, errors.New("truncated clipboard header") }
	c := &Clipboard{Time: timestamp}
	n := binary.BigEndian.Uint32(data[:4])
	pos := 4
	for i := uint32(0); i < n; i++ {
		if len(data)-pos < 8 { return nil, errors.New("truncated clipboard format header") }
		format := binary.BigEndian.Uint32(data[pos:]); pos += 4
		size := binary.BigEndian.Uint32(data[pos:]); pos += 4
		if uint64(size) > uint64(len(data)-pos) { return nil, errors.New("clipboard payload exceeds buffer") }
		if format < TotalFormats { c.Data[format] = append([]byte(nil), data[pos:pos+int(size)]...); c.Present[format] = true }
		pos += int(size)
	}
	if pos != len(data) { return nil, errors.New("trailing clipboard bytes") }
	return c, nil
}

// ClipboardChunkMessage builds one chunk of a chunked DCLP clipboard transfer.
func ClipboardChunkMessage(id uint8, seq uint32, mark uint8, data []byte) []byte {
	w := NewWriter("DCLP")
	w.U8(id); w.U32(seq); w.U8(mark); w.U32(uint32(len(data))); w.Write(data)
	return w.Bytes()
}

// ClipboardAssembler incrementally reassembles chunked clipboard messages.
type ClipboardAssembler struct {
	ID       uint8
	Seq      uint32
	Expected uint64
	Active   bool
	Oversize bool
	Data     bytes.Buffer
}

// Reset clears all transfer state.
func (a *ClipboardAssembler) Reset() { a.Expected = 0; a.Active = false; a.Oversize = false; a.Data.Reset() }

// Add processes one DCLP payload and returns true when the transfer is complete.
func (a *ClipboardAssembler) Add(payload []byte) (complete bool, err error) {
	if len(payload) < 4 || string(payload[:4]) != "DCLP" { return false, ErrBadCode }
	id, err := uint8At(payload, 4); if err != nil { return false, err }
	seq, err := u32At(payload, 5); if err != nil { return false, err }
	if id >= ClipboardEnd { return false, errors.New("invalid clipboard id") }
	mark, err := uint8At(payload, 9); if err != nil { return false, err }
	r := NewReader(payload[10:])
	data, err := r.String(); if err != nil { return false, err }
	if err := r.Done(); err != nil { return false, err }
	switch mark {
	case ChunkDataStart:
		size, err := strconv.ParseUint(data, 10, 64)
		if err != nil { return false, errors.New("invalid clipboard size header") }
		a.Reset(); a.ID = id; a.Seq = seq; a.Expected = size; a.Active = true
		if size > MaxMessageLength*64 { a.Oversize = true }
		return false, nil
	case ChunkData:
		if !a.Active { return false, errors.New("clipboard chunk before start") }
		if a.Oversize { return false, nil }
		if uint64(a.Data.Len()+len(data)) > a.Expected { return false, errors.New("clipboard exceeds declared size") }
		a.Data.WriteString(data)
		return false, nil
	case ChunkDataEnd:
		if !a.Active { return false, errors.New("clipboard end before start") }
		if a.Oversize { a.Reset(); return false, ErrLimitExceeded }
		a.Active = false
		if uint64(a.Data.Len()) != a.Expected { return false, fmt.Errorf("clipboard size mismatch: got %d want %d", a.Data.Len(), a.Expected) }
		return true, nil
	default:
		return false, errors.New("unknown clipboard chunk mark")
	}
}

func uint8At(p []byte, i int) (uint8, error) { if i >= len(p) { return 0, ErrShortPacket }; return p[i], nil }
func u32At(p []byte, i int) (uint32, error) { if i+4 > len(p) { return 0, ErrShortPacket }; return binary.BigEndian.Uint32(p[i:i+4]), nil }

// SendChunkedClipboard sends a marshalled clipboard in protocol chunks.
func SendChunkedClipboard(send func([]byte) error, id uint8, seq uint32, data []byte) error {
	if err := send(ClipboardChunkMessage(id, seq, ChunkDataStart, []byte(strconv.Itoa(len(data))))); err != nil { return err }
	for off := 0; off < len(data); {
		n := len(data)-off; if n > ClipboardChunkSize { n = ClipboardChunkSize }
		if err := send(ClipboardChunkMessage(id, seq, ChunkData, data[off:off+n])); err != nil { return err }
		off += n
	}
	return send(ClipboardChunkMessage(id, seq, ChunkDataEnd, nil))
}
