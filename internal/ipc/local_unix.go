//go:build !windows

package ipc

import (
	"net"
	"os"
	"path/filepath"
)

func localPath(name string) string {
	if x := os.Getenv("XDG_RUNTIME_DIR"); x != "" { return filepath.Join(x, name) }
	return filepath.Join(os.TempDir(), name)
}

func listenLocal(name string) (net.Listener, error) {
	path := localPath(name)
	_ = os.Remove(path)
	return net.Listen("unix", path)
}

func dialLocal(name string) (net.Conn, error) { return net.Dial("unix", localPath(name)) }
