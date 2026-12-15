//go:build windows

package ipc

import (
	"net"

	"github.com/Microsoft/go-winio"
)

func pipePath(name string) string { return "\\\\.\\pipe\\" + name }

// listenLocal creates a byte-mode named pipe with explicit buffers. Windows
// named pipe instances created with zero-sized buffers only complete a write
// while a reader is already pending, which would make a synchronous Broadcast
// deadlock against a client that reads after Broadcast returns.
func listenLocal(name string) (net.Listener, error) {
	return winio.ListenPipe(pipePath(name), &winio.PipeConfig{
		InputBufferSize:  64 * 1024,
		OutputBufferSize: 64 * 1024,
	})
}

func dialLocal(name string) (net.Conn, error) { return winio.DialPipe(pipePath(name), nil) }
