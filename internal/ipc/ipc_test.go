package ipc

import (
	"fmt"
	"os"
	"testing"
	"time"
)

func TestLocalIPCRoundTrip(t *testing.T) {
	name := fmt.Sprintf("lan-mouse-ipc-test-%d-%d", os.Getpid(), time.Now().UnixNano())
	srv := NewServer(name, func(command, args string) string {
		if command == "echo" { return "echo=" + args }
		return "error=unknown"
	})
	if err := srv.Listen(); err != nil { t.Fatal(err) }
	defer srv.Close()
	cl, err := Dial(name, "test")
	if err != nil { t.Fatal(err) }
	defer cl.Close()
	if got, err := cl.Send("echo=hello"); err != nil || got != "echo=hello" { t.Fatalf("Send = %q, %v", got, err) }
	srv.Broadcast("connectionState", "connected")
	got, err := cl.Read()
	if err != nil || got != "connectionState=connected" { t.Fatalf("Read = %q, %v", got, err) }
}
