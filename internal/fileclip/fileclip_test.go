package fileclip

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/lan-mouse/lan-mouse/internal/protocol"
)

func writeFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func transfer(t *testing.T, snapshot *Snapshot, recv *Receiver) ([]protocol.DFTRMessage, []Event) {
	t.Helper()
	var packets [][]byte
	id := NewTransferID()
	if err := snapshot.Send(id, func(p []byte) error {
		packets = append(packets, append([]byte(nil), p...))
		return nil
	}, nil); err != nil {
		t.Fatalf("send: %v", err)
	}
	var msgs []protocol.DFTRMessage
	var events []Event
	for _, p := range packets {
		m, err := protocol.ParseDFTR(p)
		if err != nil {
			t.Fatalf("parse: %v", err)
		}
		msgs = append(msgs, *m)
		events = append(events, recv.Handle(p))
	}
	return msgs, events
}

func TestTakeSnapshotAndRoundTrip(t *testing.T) {
	src := t.TempDir()
	writeFile(t, filepath.Join(src, "one.txt"), []byte("hello"))
	writeFile(t, filepath.Join(src, "dir", "sub", "two.bin"), []byte("world!"))
	if err := os.MkdirAll(filepath.Join(src, "dir", "empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	snap, err := TakeSnapshot([]string{filepath.Join(src, "one.txt"), filepath.Join(src, "dir")})
	if err != nil {
		t.Fatal(err)
	}
	if snap.Total != uint64(len("hello")+len("world!")) {
		t.Fatalf("total = %d", snap.Total)
	}
	// Confirm empty directory marker exists.
	foundEmpty := false
	for _, f := range snap.Files {
		if f.Path == "dir/empty/" && f.Dir {
			foundEmpty = true
		}
	}
	if !foundEmpty {
		t.Fatalf("empty directory marker missing: %+v", snap.Files)
	}
	recv := NewReceiver(t.TempDir(), protocol.MaxFileClipboardSize)
	msgs, events := transfer(t, snap, recv)
	if len(msgs) == 0 || msgs[0].Kind != protocol.FileTransferStart {
		t.Fatalf("first message is not Start: %+v", msgs)
	}
	last := events[len(events)-1]
	if !last.Complete || last.Err != nil {
		t.Fatalf("transfer did not complete: %+v", last)
	}
	files := recv.Files()
	if len(files) != 2 {
		t.Fatalf("installed files = %v", files)
	}
	got := map[string]string{}
	for _, p := range files {
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		rel, _ := filepath.Rel(recv.lastDir, p)
		got[filepath.ToSlash(rel)] = string(data)
	}
	if got["one.txt"] != "hello" || got["dir/sub/two.bin"] != "world!" {
		t.Fatalf("roundtrip content mismatch: %v", got)
	}
	if _, err := os.Stat(filepath.Join(recv.lastDir, "dir", "empty")); err != nil {
		t.Fatalf("empty directory not restored: %v", err)
	}
	// Starting a new transfer replaces the previous directory.
	oldDir := recv.lastDir
	snap2, _ := TakeSnapshot([]string{filepath.Join(src, "one.txt")})
	_, events2 := transfer(t, snap2, recv)
	if !events2[len(events2)-1].Complete {
		t.Fatal("second transfer failed")
	}
	if _, err := os.Stat(oldDir); !os.IsNotExist(err) {
		t.Fatalf("previous transfer directory was not cleaned: %v", err)
	}
}

func TestSnapshotDuplicateBaseNames(t *testing.T) {
	a := t.TempDir()
	b := t.TempDir()
	writeFile(t, filepath.Join(a, "same.txt"), []byte("a"))
	writeFile(t, filepath.Join(b, "same.txt"), []byte("b"))
	snap, err := TakeSnapshot([]string{filepath.Join(a, "same.txt"), filepath.Join(b, "same.txt")})
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Files) != 2 || snap.Files[0].Path != "same.txt" || snap.Files[1].Path != "same (2).txt" {
		t.Fatalf("duplicate names not renamed: %+v", snap.Files)
	}
}

func TestReceiverRejectsUnsafePathsAndOversize(t *testing.T) {
	base := t.TempDir()
	for _, bad := range []string{"../evil.txt", "/abs.txt", "a/../../b", `a\b`, "C:/x", "dir//x", "a:b"} {
		recv := NewReceiver(base, protocol.MaxFileClipboardSize)
		msg := protocol.FileStartMessage(1, 3, []protocol.FileEntry{{Path: bad, Size: 3}})
		ev := recv.Handle(msg)
		if !ev.Cancel || ev.Err == nil {
			t.Fatalf("unsafe path %q accepted: %+v", bad, ev)
		}
		if _, err := os.Stat(filepath.Join(base, "evil.txt")); !os.IsNotExist(err) {
			t.Fatalf("unsafe path %q escaped transfer dir", bad)
		}
	}
	recv := NewReceiver(t.TempDir(), 4)
	msg := protocol.FileStartMessage(2, 5, []protocol.FileEntry{{Path: "a.txt", Size: 5}})
	ev := recv.Handle(msg)
	if !ev.Cancel || ev.Err != protocol.ErrLimitExceeded {
		t.Fatalf("oversize start = %+v", ev)
	}
}

func TestReceiverChunkErrorsCancelAndCleanup(t *testing.T) {
	base := t.TempDir()
	recv := NewReceiver(base, 1024)
	start := protocol.FileStartMessage(7, 6, []protocol.FileEntry{{Path: "a.txt", Size: 6}})
	if ev := recv.Handle(start); ev.Cancel || ev.Err != nil {
		t.Fatalf("start failed: %+v", ev)
	}
	if ev := recv.Handle(protocol.FileChunkMessage(7, 0, 0, []byte("abc"))); ev.Cancel || ev.Err != nil {
		t.Fatalf("chunk failed: %+v", ev)
	}
	// Wrong offset must cancel and clean partial file.
	ev := recv.Handle(protocol.FileChunkMessage(7, 0, 5, []byte("x")))
	if !ev.Cancel || ev.Err == nil {
		t.Fatalf("bad offset accepted: %+v", ev)
	}
	if entries, _ := os.ReadDir(base); len(entries) != 0 {
		t.Fatalf("partial transfer not cleaned: %v", entries)
	}
	// Cancel message cleans an active transfer.
	if ev := recv.Handle(start); ev.Cancel || ev.Err != nil {
		t.Fatalf("restart failed: %+v", ev)
	}
	_ = recv.Handle(protocol.FileChunkMessage(7, 0, 0, []byte("abc")))
	if ev := recv.Handle(protocol.FileCancelMessage(7)); ev.Err != nil {
		t.Fatalf("cancel message failed: %+v", ev)
	}
	if recv.Files() != nil {
		t.Fatal("canceled transfer must not expose files")
	}
	if entries, _ := os.ReadDir(base); len(entries) != 0 {
		t.Fatalf("canceled transfer not cleaned: %v", entries)
	}
	// Zero-size file roundtrip.
	recv2 := NewReceiver(t.TempDir(), 1024)
	snap, err := TakeSnapshot(nil)
	if err != nil {
		t.Fatal(err)
	}
	_ = snap
	msgStart := protocol.FileStartMessage(8, 0, []protocol.FileEntry{{Path: "empty.txt", Size: 0}})
	if ev := recv2.Handle(msgStart); ev.Cancel || ev.Err != nil {
		t.Fatalf("zero start: %+v", ev)
	}
	if ev := recv2.Handle(protocol.FileEndMessage(8, 0)); !ev.Complete || ev.Err != nil {
		t.Fatalf("zero end: %+v", ev)
	}
	if files := recv2.Files(); len(files) != 1 {
		t.Fatalf("zero-size files = %v", files)
	}
}

func TestSnapshotSkipsSymlinks(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target.txt")
	writeFile(t, target, []byte("x"))
	link := filepath.Join(dir, "link.txt")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	snap, err := TakeSnapshot([]string{dir})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range snap.Files {
		if filepath.Base(f.Path) == "link.txt" {
			t.Fatalf("symlink included in snapshot: %+v", snap.Files)
		}
	}
}

func TestSignatureChangesWithContent(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "a.txt")
	writeFile(t, p, []byte("a"))
	s1 := Signature([]string{p})
	writeFile(t, p, []byte("ab"))
	s2 := Signature([]string{p})
	if s1 == s2 {
		t.Fatal("signature did not change after file update")
	}
}
