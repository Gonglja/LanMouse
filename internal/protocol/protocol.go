// Package protocol implements the wire protocol (versions 1.0-1.8).
package protocol

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"strings"
)

// Protocol constants.
const (
	MajorVersion         uint16 = 1
	MinorVersion         uint16 = 8
	DefaultPort                 = 24800
	MaxHelloLength              = 1024
	MaxMessageLength            = 4 * 1024 * 1024
	MaxListLength               = 1024 * 1024
	MaxStringLength             = 1024 * 1024
	KeepAliveRate               = 3.0
	KeepAlivesUntilDeath        = 3.0
	ClipboardChunkSize          = 512 * 1024
	// ClipboardEnd is one past the last in-memory clipboard format
	// (text=0, HTML=1, bitmap=2). Files are never carried by the clipboard.
	ClipboardEnd     = 3
	MaxClipboardSize = 100 << 20
	// MaxFileTransferSize is the hard cap on a single transferred file, not
	// on the total size of a multi-file transfer.
	MaxFileTransferSize = 16 << 30
	FileChunkSize       = 512 << 10
)

// Message codes.
const (
	MsgHello         = "%7s%2i%2i"
	MsgHelloBack     = "%7s%2i%2i%s"
	MsgCNoop         = "CNOP"
	MsgCClose        = "CBYE"
	MsgCEnter        = "CINN"
	MsgCLeave        = "COUT"
	MsgCClipboard    = "CCLP"
	MsgCFileTransfer = "CFTR"
	MsgCScreenSaver  = "CSEC"
	MsgCResetOptions = "CROP"
	MsgCInfoAck      = "CIAK"
	MsgCKeepAlive    = "CALV"

	MsgDKeyDown                 = "DKDL"
	MsgDKeyDown1_1              = "DKDN"
	MsgDKeyDown1_0              = "DKDN"
	MsgDKeyRepeat               = "DKRP"
	MsgDKeyRepeat1_1            = "DKRP"
	MsgDKeyRepeat1_0            = "DKRP"
	MsgDKeyUp                   = "DKUP"
	MsgDKeyUp1_0                = "DKUP"
	MsgDMouseDown               = "DMDN"
	MsgDMouseUp                 = "DMUP"
	MsgDMouseMove               = "DMMV"
	MsgDMouseRelMove            = "DMRM"
	MsgDMouseWheel              = "DMWM"
	MsgDMouseWheel1_0           = "DMWM"
	MsgDClipboard               = "DCLP"
	MsgDInfo                    = "DINF"
	MsgDSetOptions              = "DSOP"
	MsgDFileTransfer            = "DFTR"
	MsgDDragInfo                = "DDRG"
	MsgDSecureInputNotification = "SECN"
	MsgDLanguageSynchronisation = "LSYN"
	MsgQInfo                    = "QINF"
	MsgEIncompatible            = "EICV"
	MsgEBusy                    = "EBSY"
	MsgEUnknown                 = "EUNK"
	MsgEBad                     = "EBAD"
)

// Clipboard formats used by the wire protocol.
const (
	ClipboardText   uint32 = 0
	ClipboardHTML   uint32 = 1
	ClipboardBitmap uint32 = 2
	TotalFormats           = 3
)

// Clipboard chunk marks.
const (
	ChunkDataStart uint8 = 1
	ChunkData      uint8 = 2
	ChunkDataEnd   uint8 = 3
)

// Option IDs are four ASCII bytes packed big-endian.
func OptionCode(s string) uint32 {
	if len(s) != 4 {
		panic("option code must be exactly four bytes")
	}
	return binary.BigEndian.Uint32([]byte(s))
}

var (
	OptionHalfDuplexCapsLock         = OptionCode("HDCL")
	OptionHalfDuplexNumLock          = OptionCode("HDNL")
	OptionHalfDuplexScrollLock       = OptionCode("HDSL")
	OptionModifierMapForShift        = OptionCode("MMFS")
	OptionModifierMapForControl      = OptionCode("MMFC")
	OptionModifierMapForAlt          = OptionCode("MMFA")
	OptionModifierMapForAltGr        = OptionCode("MMFG")
	OptionModifierMapForMeta         = OptionCode("MMFM")
	OptionModifierMapForSuper        = OptionCode("MMFR")
	OptionHeartbeat                  = OptionCode("HART")
	OptionComputerSwitchCorners      = OptionCode("SSCM")
	OptionComputerSwitchCornerSize   = OptionCode("SSCS")
	OptionComputerSwitchDelay        = OptionCode("SSWT")
	OptionComputerSwitchTwoTap       = OptionCode("SSTT")
	OptionXTestXineramaUnaware       = OptionCode("XTXU")
	OptionComputerX11WeakFocus       = OptionCode("SFOC")
	OptionRelativeMouseMoves         = OptionCode("MDLT")
	OptionWin32KeepForeground        = OptionCode("_KFW")
	OptionDefaultLockToComputerState = OptionCode("LTSS")
	OptionDisableLockToComputer      = OptionCode("DLTS")
	OptionClipboardSharing           = OptionCode("CLPS")
	OptionClipboardSharingSize       = OptionCode("CLSZ")
	OptionFileTransfer               = OptionCode("FCLP")
	OptionFileTransferLimit          = OptionCode("FLMT")
)

// Modifier masks.
const (
	ModifierShift      uint16 = 0x0001
	ModifierControl    uint16 = 0x0002
	ModifierAlt        uint16 = 0x0004
	ModifierMeta       uint16 = 0x0008
	ModifierSuper      uint16 = 0x0010
	ModifierAltGr      uint16 = 0x0020
	ModifierLevel5Lock uint16 = 0x0040
	ModifierCapsLock   uint16 = 0x1000
	ModifierNumLock    uint16 = 0x2000
	ModifierScrollLock uint16 = 0x4000
)

// Key IDs. All values except 0 and 0xE000-0xE0FF equal X11 keysym - 0x1000.
const (
	KeyNone        uint32 = 0x0000
	KeyBackSpace   uint32 = 0xEF08
	KeyTab         uint32 = 0xEF09
	KeyLinefeed    uint32 = 0xEF0A
	KeyClear       uint32 = 0xEF0B
	KeyReturn      uint32 = 0xEF0D
	KeyPause       uint32 = 0xEF13
	KeyScrollLock  uint32 = 0xEF14
	KeySysReq      uint32 = 0xEF15
	KeyEscape      uint32 = 0xEF1B
	KeyDelete      uint32 = 0xEFFF
	KeyHome        uint32 = 0xEF50
	KeyLeft        uint32 = 0xEF51
	KeyUpArrow     uint32 = 0xEF52
	KeyRight       uint32 = 0xEF53
	KeyDownArrow   uint32 = 0xEF54
	KeyPageUp      uint32 = 0xEF55
	KeyPageDown    uint32 = 0xEF56
	KeyEnd         uint32 = 0xEF57
	KeyBegin       uint32 = 0xEF60 - 0x8
	KeySelect      uint32 = 0xEF60
	KeyPrint       uint32 = 0xEF61
	KeyExecute     uint32 = 0xEF62
	KeyInsert      uint32 = 0xEF63
	KeyUndo        uint32 = 0xEF65
	KeyRedo        uint32 = 0xEF66
	KeyMenu        uint32 = 0xEF67
	KeyFind        uint32 = 0xEF68
	KeyCancel      uint32 = 0xEF69
	KeyHelp        uint32 = 0xEF6A
	KeyBreak       uint32 = 0xEF6B
	KeyAltGr       uint32 = 0xEF7E
	KeyNumLock     uint32 = 0xEF7F
	KeyKPEnter     uint32 = 0xEF8D
	KeyKPMultiply  uint32 = 0xEFAA
	KeyKPAdd       uint32 = 0xEFAB
	KeyKPSeparator uint32 = 0xEFAC
	KeyKPSubtract  uint32 = 0xEFAD
	KeyKPDecimal   uint32 = 0xEFAE
	KeyKPDivide    uint32 = 0xEFAF
	KeyKP0         uint32 = 0xEFB0
	KeyKP9         uint32 = 0xEFB9
	KeyF1          uint32 = 0xEFBE
	KeyF12         uint32 = 0xEFC9
	KeyF35         uint32 = 0xEFE0
	KeyShiftL      uint32 = 0xEFE1
	KeyShiftR      uint32 = 0xEFE2
	KeyControlL    uint32 = 0xEFE3
	KeyControlR    uint32 = 0xEFE4
	KeyCapsLock    uint32 = 0xEFE5
	KeyShiftLock   uint32 = 0xEFE6
	KeyMetaL       uint32 = 0xEFE7
	KeyMetaR       uint32 = 0xEFE8
	KeyAltL        uint32 = 0xEFE9
	KeyAltR        uint32 = 0xEFEA
	KeySuperL      uint32 = 0xEFEB
	KeySuperR      uint32 = 0xEFEC
)

// Errors returned by protocol decoding.
var (
	ErrShortPacket   = errors.New("short protocol packet")
	ErrBadCode       = errors.New("unknown protocol message")
	ErrLimitExceeded = errors.New("protocol limit exceeded")
)

// Code returns the first four bytes of a payload as a message code.
func Code(payload []byte) string {
	if len(payload) < 4 {
		return ""
	}
	return string(payload[:4])
}

// Writer builds one protocol message.
type Writer struct{ bytes.Buffer }

// NewWriter starts a message with a four byte code.
func NewWriter(code string) *Writer {
	w := &Writer{}
	if len(code) > 4 {
		code = code[:4]
	}
	w.WriteString(code)
	return w
}

// U8 writes one byte.
func (w *Writer) U8(v uint8) *Writer { w.WriteByte(v); return w }

// U16 writes a big-endian 16-bit integer.
func (w *Writer) U16(v uint16) *Writer {
	var b [2]byte
	binary.BigEndian.PutUint16(b[:], v)
	w.Write(b[:])
	return w
}

// U32 writes a big-endian 32-bit integer.
func (w *Writer) U32(v uint32) *Writer {
	var b [4]byte
	binary.BigEndian.PutUint32(b[:], v)
	w.Write(b[:])
	return w
}

// U64 writes a big-endian 64-bit integer.
func (w *Writer) U64(v uint64) *Writer {
	var b [8]byte
	binary.BigEndian.PutUint64(b[:], v)
	w.Write(b[:])
	return w
}

// String writes a length-prefixed UTF-8/opaque byte string.
func (w *Writer) String(s string) *Writer { w.U32(uint32(len(s))); w.WriteString(s); return w }

// U32List writes a count-prefixed list of 32-bit integers.
func (w *Writer) U32List(values []uint32) *Writer {
	w.U32(uint32(len(values)))
	for _, v := range values {
		w.U32(v)
	}
	return w
}

// Bytes returns the complete message.
func (w *Writer) Bytes() []byte { return w.Buffer.Bytes() }

// Reader decodes one protocol message payload.
type Reader struct{ *bytes.Reader }

// NewReader creates a payload reader.
func NewReader(payload []byte) *Reader { return &Reader{bytes.NewReader(payload)} }

// U8 reads one byte.
func (r *Reader) U8() (uint8, error) { return r.ReadByte() }

// U16 reads a big-endian 16-bit integer.
func (r *Reader) U16() (uint16, error) {
	var b [2]byte
	if _, err := io.ReadFull(r, b[:]); err != nil {
		return 0, err
	}
	return binary.BigEndian.Uint16(b[:]), nil
}

// U32 reads a big-endian 32-bit integer.
func (r *Reader) U32() (uint32, error) {
	var b [4]byte
	if _, err := io.ReadFull(r, b[:]); err != nil {
		return 0, err
	}
	return binary.BigEndian.Uint32(b[:]), nil
}

// U64 reads a big-endian 64-bit integer.
func (r *Reader) U64() (uint64, error) {
	var b [8]byte
	if _, err := io.ReadFull(r, b[:]); err != nil {
		return 0, err
	}
	return binary.BigEndian.Uint64(b[:]), nil
}

// String reads a length-prefixed byte string with a hard limit.
func (r *Reader) String() (string, error) {
	n, err := r.U32()
	if err != nil {
		return "", err
	}
	if n > MaxStringLength {
		return "", ErrLimitExceeded
	}
	b := make([]byte, n)
	if _, err := io.ReadFull(r, b); err != nil {
		return "", err
	}
	return string(b), nil
}

// U32List reads a count-prefixed list of 32-bit integers.
func (r *Reader) U32List() ([]uint32, error) {
	n, err := r.U32()
	if err != nil {
		return nil, err
	}
	if n > MaxListLength {
		return nil, ErrLimitExceeded
	}
	values := make([]uint32, n)
	for i := range values {
		values[i], err = r.U32()
		if err != nil {
			return nil, err
		}
	}
	return values, nil
}

// Done returns an error unless the whole payload was consumed.
func (r *Reader) Done() error {
	if r.Len() != 0 {
		return fmt.Errorf("protocol message has %d trailing bytes", r.Len())
	}
	return nil
}

// Hello builds a hello or hello-back message.
func Hello(name string, major, minor uint16) []byte {
	w := &Writer{}
	w.WriteString(fmt.Sprintf("%-7s", name)[:7])
	w.U16(major)
	w.U16(minor)
	return w.Bytes()
}

// HelloBack builds a client hello response.
func HelloBack(name string, major, minor uint16, clientName string) []byte {
	w := &Writer{}
	w.WriteString(fmt.Sprintf("%-7s", name)[:7])
	w.U16(major)
	w.U16(minor)
	w.String(clientName)
	return w.Bytes()
}

// ParseHello parses a server hello.
func ParseHello(p []byte) (name string, major, minor uint16, err error) {
	if len(p) < 11 {
		return "", 0, 0, ErrShortPacket
	}
	name = strings.TrimRight(string(p[:7]), "\x00 ")
	major = binary.BigEndian.Uint16(p[7:9])
	minor = binary.BigEndian.Uint16(p[9:11])
	return name, major, minor, nil
}

// ParseHelloBack parses a client hello response.
func ParseHelloBack(p []byte) (name string, major, minor uint16, client string, err error) {
	name, major, minor, err = ParseHello(p)
	if err != nil {
		return
	}
	r := NewReader(p[11:])
	client, err = r.String()
	return
}

// FrameWriter writes length-prefixed protocol packets.
func WritePacket(w io.Writer, payload []byte) error {
	if len(payload) > MaxMessageLength {
		return ErrLimitExceeded
	}
	var h [4]byte
	binary.BigEndian.PutUint32(h[:], uint32(len(payload)))
	if _, err := w.Write(h[:]); err != nil {
		return err
	}
	_, err := w.Write(payload)
	return err
}

// ReadPacket reads one length-prefixed protocol packet.
func ReadPacket(r io.Reader) ([]byte, error) {
	var h [4]byte
	if _, err := io.ReadFull(r, h[:]); err != nil {
		return nil, err
	}
	n := binary.BigEndian.Uint32(h[:])
	if n > MaxMessageLength {
		return nil, ErrLimitExceeded
	}
	p := make([]byte, n)
	if _, err := io.ReadFull(r, p); err != nil {
		return nil, err
	}
	return p, nil
}

// KeyDown builds a key-down message for the negotiated minor version.
// Protocol 1.0 uses DKDN with key and mask; 1.1-1.7 add the button; 1.8
// switches to DKDL and appends the language string.
func KeyDown(minor uint16, key uint32, mask, button uint16, lang string) []byte {
	if minor >= 8 {
		w := NewWriter("DKDL")
		w.U16(uint16(key & 0xffff))
		w.U16(mask)
		w.U16(button)
		w.String(lang)
		return w.Bytes()
	}
	w := NewWriter("DKDN")
	w.U16(uint16(key & 0xffff))
	w.U16(mask)
	if minor >= 1 {
		w.U16(button)
	}
	return w.Bytes()
}

// KeyRepeat builds a key-repeat message for the negotiated minor version.
func KeyRepeat(minor uint16, key uint32, mask, count, button uint16, lang string) []byte {
	w := NewWriter("DKRP")
	w.U16(uint16(key & 0xffff))
	w.U16(mask)
	w.U16(count)
	if minor >= 1 {
		w.U16(button)
	}
	if minor >= 8 {
		w.String(lang)
	}
	return w.Bytes()
}

// KeyUp builds a key-up message.
func KeyUp(minor uint16, key uint32, mask, button uint16) []byte {
	w := NewWriter("DKUP")
	w.U16(uint16(key & 0xffff))
	w.U16(mask)
	if minor >= 1 {
		w.U16(button)
	}
	return w.Bytes()
}

// MouseDown builds a mouse-button-down message.
func MouseDown(button uint8) []byte { return NewWriter("DMDN").U8(button).Bytes() }

// MouseUp builds a mouse-button-up message.
func MouseUp(button uint8) []byte { return NewWriter("DMUP").U8(button).Bytes() }

// MouseMove builds an absolute mouse-move message.
func MouseMove(x, y int32) []byte {
	return NewWriter("DMMV").U16(uint16(int16(x))).U16(uint16(int16(y))).Bytes()
}

// MouseRelativeMove builds a relative mouse-move message.
func MouseRelativeMove(dx, dy int32) []byte {
	return NewWriter("DMRM").U16(uint16(int16(dx))).U16(uint16(int16(dy))).Bytes()
}

// MouseWheel builds a wheel message compatible with the negotiated version.
func MouseWheel(minor uint16, dx, dy int32) []byte {
	w := NewWriter("DMWM")
	if minor >= 3 {
		w.U16(uint16(int16(dx)))
		w.U16(uint16(int16(dy)))
	} else {
		w.U16(uint16(int16(dy)))
	}
	return w.Bytes()
}

// Enter builds a CINN message.
func Enter(x, y int32, seq uint32, mask uint16) []byte {
	return NewWriter("CINN").U16(uint16(int16(x))).U16(uint16(int16(y))).U32(seq).U16(mask).Bytes()
}

// ClipboardGrab builds a CCLP message.
func ClipboardGrab(id uint8, seq uint32) []byte { return NewWriter("CCLP").U8(id).U32(seq).Bytes() }

// Info builds a DINF message.
func Info(x, y, w, h, dummy, mx, my int32) []byte {
	return NewWriter("DINF").U16(uint16(int16(x))).U16(uint16(int16(y))).U16(uint16(int16(w))).U16(uint16(int16(h))).U16(uint16(int16(dummy))).U16(uint16(int16(mx))).U16(uint16(int16(my))).Bytes()
}

// SetOptions builds a DSOP message.
func SetOptions(options []uint32) []byte { return NewWriter("DSOP").U32List(options).Bytes() }

// Incompatible builds an EICV refusal with the server protocol version.
func Incompatible(major, minor uint16) []byte { return NewWriter("EICV").U16(major).U16(minor).Bytes() }

// Simple builds a no-payload message from a constant code.
func Simple(code string) []byte { return NewWriter(code).Bytes() }

// ParseOptions parses a DSOP payload into option/value pairs.
func ParseOptions(p []byte) (map[uint32]int32, error) {
	r := NewReader(p[4:])
	list, err := r.U32List()
	if err != nil {
		return nil, err
	}
	if err := r.Done(); err != nil {
		return nil, err
	}
	if len(list)%2 != 0 {
		return nil, errors.New("option list has odd length")
	}
	m := make(map[uint32]int32, len(list)/2)
	for i := 0; i < len(list); i += 2 {
		m[list[i]] = int32(list[i+1])
	}
	return m, nil
}

// OptionList flattens option/value pairs in deterministic order.
func OptionList(pairs [][2]int32) []uint32 {
	out := make([]uint32, 0, len(pairs)*2)
	for _, p := range pairs {
		out = append(out, uint32(p[0]), uint32(p[1]))
	}
	return out
}

// Float32 bits helper retained for config conversions.
func f32(v float32) uint32 { return math.Float32bits(v) }
