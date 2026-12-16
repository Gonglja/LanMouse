//go:build windows

package input

import (
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"io"
	"net"
	"os"
	"sync"
	"time"
	"unsafe"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
)

const (
	helperOpCursorPos    byte = 1
	helperOpSetCursor    byte = 2
	helperOpSendMouse    byte = 3
	helperOpMoveRelative byte = 4
	helperOpSendKey      byte = 5
	helperOpPing         byte = 6
)

func currentSessionID() uint32 {
	var sid uint32
	if err := windows.ProcessIdToSessionId(uint32(os.Getpid()), &sid); err != nil {
		return 0
	}
	return sid
}

func inputHelperPipeName(sessionID uint32) string {
	return fmt.Sprintf(`\\.\pipe\lan-mouse-input-%d`, sessionID)
}

// RunWindowsInputHelper serves synthetic input requests for the active input
// desktop. It is started by the LanMouseInput service as LocalSystem inside the
// active console session, which grants access to the Winlogon secure desktop.
func RunWindowsInputHelper() error {
	pipe := inputHelperPipeName(currentSessionID())
	ln, err := winio.ListenPipe(pipe, &winio.PipeConfig{
		SecurityDescriptor: "D:P(A;;GA;;;SY)(A;;GA;;;BA)(A;;GA;;;IU)",
	})
	if err != nil {
		return fmt.Errorf("create input helper pipe %s: %w", pipe, err)
	}
	defer ln.Close()
	injector := newDesktopInjector()
	defer injector.close()
	for {
		conn, err := ln.Accept()
		if err != nil {
			return err
		}
		go serveHelperConn(conn, injector)
	}
}

func serveHelperConn(conn net.Conn, injector *desktopInjector) {
	defer conn.Close()
	for {
		var hdr [4]byte
		if _, err := io.ReadFull(conn, hdr[:]); err != nil {
			return
		}
		n := binary.LittleEndian.Uint32(hdr[:])
		if n == 0 || n > 64*1024 {
			return
		}
		req := make([]byte, n)
		if _, err := io.ReadFull(conn, req); err != nil {
			return
		}
		payload, err := handleHelperRequest(injector, req[0], req[1:])
		if err := writeHelperReply(conn, payload, err); err != nil {
			return
		}
	}
}

func handleHelperRequest(injector *desktopInjector, op byte, args []byte) ([]byte, error) {
	switch op {
	case helperOpCursorPos:
		var p point
		err := injector.do(func() error {
			procGetCursorPos.Call(uintptr(unsafe.Pointer(&p)))
			return nil
		})
		if err != nil {
			return nil, err
		}
		out := make([]byte, 8)
		binary.LittleEndian.PutUint32(out[0:4], uint32(p.X))
		binary.LittleEndian.PutUint32(out[4:8], uint32(p.Y))
		return out, nil
	case helperOpSetCursor:
		if len(args) < 8 {
			return nil, errors.New("short setCursor payload")
		}
		x := int(int32(binary.LittleEndian.Uint32(args[0:4])))
		y := int(int32(binary.LittleEndian.Uint32(args[4:8])))
		w, _, _ := procGetSystemMetrics.Call(0)
		h, _, _ := procGetSystemMetrics.Call(1)
		in := absoluteMouseInput(x, y, image.Rect(0, 0, int(w), int(h)))
		return nil, injector.do(func() error {
			return sendAbsoluteMouse(in)
		})
	case helperOpSendMouse:
		if len(args) < 8 {
			return nil, errors.New("short sendMouse payload")
		}
		flags := binary.LittleEndian.Uint32(args[0:4])
		data := binary.LittleEndian.Uint32(args[4:8])
		return nil, injector.do(func() error {
			in := winInput{Type: inputMouse}
			in.Mouse.Flags = flags
			in.Mouse.MouseData = data
			r, _, e := procSendInput.Call(1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in))
			if r == 0 {
				return e
			}
			return nil
		})
	case helperOpMoveRelative:
		if len(args) < 8 {
			return nil, errors.New("short moveRelative payload")
		}
		dx := int32(binary.LittleEndian.Uint32(args[0:4]))
		dy := int32(binary.LittleEndian.Uint32(args[4:8]))
		return nil, injector.do(func() error {
			in := winInput{Type: inputMouse}
			in.Mouse.Flags = mouseEventMove
			in.Mouse.DX, in.Mouse.DY = dx, dy
			r, _, e := procSendInput.Call(1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in))
			if r == 0 {
				return e
			}
			return nil
		})
	case helperOpSendKey:
		if len(args) < 5 {
			return nil, errors.New("short sendKey payload")
		}
		vk := binary.LittleEndian.Uint16(args[0:2])
		scan := binary.LittleEndian.Uint16(args[2:4])
		up := args[4] != 0
		return nil, injector.do(func() error {
			in := winInput{Type: inputKeyboard}
			k := (*keyInput)(unsafe.Pointer(&in.Mouse))
			k.Vk, k.Scan = vk, scan
			if up {
				k.Flags = keyEventKeyUp
			}
			r, _, e := procSendInput.Call(1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in))
			if r == 0 {
				return e
			}
			return nil
		})
	case helperOpPing:
		return nil, nil
	}
	return nil, fmt.Errorf("unknown helper op %d", op)
}

func writeHelperReply(conn net.Conn, payload []byte, callErr error) error {
	status := byte(0)
	body := payload
	if callErr != nil {
		status = 1
		body = []byte(callErr.Error())
	}
	frame := make([]byte, 5+len(body))
	binary.LittleEndian.PutUint32(frame[0:4], uint32(1+len(body)))
	frame[4] = status
	copy(frame[5:], body)
	for len(frame) > 0 {
		n, err := conn.Write(frame)
		if err != nil {
			return err
		}
		frame = frame[n:]
	}
	return nil
}

type inputHelperClient struct {
	mu   sync.Mutex
	conn net.Conn
}

func dialInputHelper() (*inputHelperClient, error) {
	timeout := 50 * time.Millisecond
	conn, err := winio.DialPipe(inputHelperPipeName(currentSessionID()), &timeout)
	if err != nil {
		return nil, err
	}
	return &inputHelperClient{conn: conn}, nil
}

func (c *inputHelperClient) close() {
	if c.conn != nil {
		_ = c.conn.Close()
	}
}

func (c *inputHelperClient) call(op byte, args []byte) ([]byte, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.conn == nil {
		return nil, errors.New("input helper closed")
	}
	_ = c.conn.SetDeadline(time.Now().Add(2 * time.Second))
	frame := make([]byte, 5+len(args))
	binary.LittleEndian.PutUint32(frame[0:4], uint32(1+len(args)))
	frame[4] = op
	copy(frame[5:], args)
	for len(frame) > 0 {
		n, err := c.conn.Write(frame)
		if err != nil {
			return nil, err
		}
		frame = frame[n:]
	}
	var hdr [4]byte
	if _, err := io.ReadFull(c.conn, hdr[:]); err != nil {
		return nil, err
	}
	n := binary.LittleEndian.Uint32(hdr[:])
	if n == 0 || n > 64*1024 {
		return nil, errors.New("invalid input helper reply")
	}
	body := make([]byte, n)
	if _, err := io.ReadFull(c.conn, body); err != nil {
		return nil, err
	}
	if body[0] != 0 {
		return nil, fmt.Errorf("input helper: %s", string(body[1:]))
	}
	return body[1:], nil
}

func (c *inputHelperClient) cursorPos() (int, int, error) {
	out, err := c.call(helperOpCursorPos, nil)
	if err != nil {
		return 0, 0, err
	}
	if len(out) < 8 {
		return 0, 0, errors.New("short cursorPos reply")
	}
	x := int(int32(binary.LittleEndian.Uint32(out[0:4])))
	y := int(int32(binary.LittleEndian.Uint32(out[4:8])))
	return x, y, nil
}

func (c *inputHelperClient) setCursor(x, y int) error {
	args := make([]byte, 8)
	binary.LittleEndian.PutUint32(args[0:4], uint32(int32(x)))
	binary.LittleEndian.PutUint32(args[4:8], uint32(int32(y)))
	_, err := c.call(helperOpSetCursor, args)
	return err
}

func (c *inputHelperClient) sendMouse(flags, data uint32) error {
	args := make([]byte, 8)
	binary.LittleEndian.PutUint32(args[0:4], flags)
	binary.LittleEndian.PutUint32(args[4:8], data)
	_, err := c.call(helperOpSendMouse, args)
	return err
}

func (c *inputHelperClient) moveRelative(dx, dy int) error {
	args := make([]byte, 8)
	binary.LittleEndian.PutUint32(args[0:4], uint32(int32(dx)))
	binary.LittleEndian.PutUint32(args[4:8], uint32(int32(dy)))
	_, err := c.call(helperOpMoveRelative, args)
	return err
}

func (c *inputHelperClient) sendKey(vk, scan uint16, up bool) error {
	args := make([]byte, 5)
	binary.LittleEndian.PutUint16(args[0:2], vk)
	binary.LittleEndian.PutUint16(args[2:4], scan)
	if up {
		args[4] = 1
	}
	_, err := c.call(helperOpSendKey, args)
	return err
}

func (b *WindowsBackend) inputHelper() *inputHelperClient {
	b.helperMu.Lock()
	defer b.helperMu.Unlock()
	if b.helper != nil {
		return b.helper
	}
	if time.Now().Before(b.helperNextTry) {
		return nil
	}
	b.helperNextTry = time.Now().Add(2 * time.Second)
	h, err := dialInputHelper()
	if err != nil {
		return nil
	}
	b.helper = h
	return h
}

func (b *WindowsBackend) dropInputHelper(h *inputHelperClient) {
	b.helperMu.Lock()
	defer b.helperMu.Unlock()
	if b.helper == h {
		h.close()
		b.helper = nil
		b.helperNextTry = time.Now().Add(time.Second)
	}
}

func (b *WindowsBackend) closeInputHelper() {
	b.helperMu.Lock()
	defer b.helperMu.Unlock()
	if b.helper != nil {
		b.helper.close()
		b.helper = nil
	}
}
