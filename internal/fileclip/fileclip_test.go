package fileclip

import (
	"os"
	"path/filepath"
	"testing"
	"time"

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
		t.Fatalf("installed top-level entries = %v", files)
	}
	if filepath.Base(files[0]) != "one.txt" || filepath.Base(files[1]) != "dir" {
		t.Fatalf("top-level entries = %v", files)
	}
	one, err := os.ReadFile(filepath.Join(recv.lastDir, "one.txt"))
	if err != nil || string(one) != "hello" {
		t.Fatalf("one.txt = %q err=%v", one, err)
	}
	two, err := os.ReadFile(filepath.Join(recv.lastDir, "dir", "sub", "two.bin"))
	if err != nil || string(two) != "world!" {
		t.Fatalf("two.bin = %q err=%v", two, err)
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

func TestTransferPreservesTopLevelDirectoryAndEmptyDir(t *testing.T) {
	src := t.TempDir()
	writeFile(t, filepath.Join(src, "folder", "sub", "a.txt"), []byte("a"))
	empty := filepath.Join(src, "empty")
	if err := os.MkdirAll(empty, 0o755); err != nil {
		t.Fatal(err)
	}
	snap, err := TakeSnapshot([]string{filepath.Join(src, "folder"), empty})
	if err != nil {
		t.Fatal(err)
	}
	recv := NewReceiver(t.TempDir(), protocol.MaxFileClipboardSize)
	_, events := transfer(t, snap, recv)
	if ev := events[len(events)-1]; !ev.Complete || ev.Err != nil {
		t.Fatalf("transfer failed: %+v", ev)
	}
	files := recv.Files()
	if len(files) != 2 {
		t.Fatalf("top-level entries = %v, want folder and empty dir", files)
	}
	if filepath.Base(files[0]) != "folder" || filepath.Base(files[1]) != "empty" {
		t.Fatalf("top-level entries = %v", files)
	}
	if info, err := os.Stat(files[0]); err != nil || !info.IsDir() {
		t.Fatalf("folder entry is not a directory: %v err=%v", info, err)
	}
	data, err := os.ReadFile(filepath.Join(files[0], "sub", "a.txt"))
	if err != nil || string(data) != "a" {
		t.Fatalf("nested file = %q err=%v", data, err)
	}
	if info, err := os.Stat(files[1]); err != nil || !info.IsDir() {
		t.Fatalf("empty dir entry is not a directory: %v err=%v", info, err)
	}
}

func TestTransferPreservesPreviousFilesUntilNewCompletes(t *testing.T) {
	src := t.TempDir()
	writeFile(t, filepath.Join(src, "first.txt"), []byte("first"))
	firstSnap, err := TakeSnapshot([]string{filepath.Join(src, "first.txt")})
	if err != nil {
		t.Fatal(err)
	}
	recv := NewReceiver(t.TempDir(), protocol.MaxFileClipboardSize)
	_, events := transfer(t, firstSnap, recv)
	if ev := events[len(events)-1]; !ev.Complete {
		t.Fatalf("first transfer failed: %+v", ev)
	}
	oldFiles := recv.Files()
	if len(oldFiles) != 1 {
		t.Fatalf("first files = %v", oldFiles)
	}

	// A rejected start must not delete the clipboard files that are in use.
	bad := protocol.FileStartMessage(99, 3, []protocol.FileEntry{{Path: "../evil.txt", Size: 3}})
	if ev := recv.Handle(bad); !ev.Cancel || ev.Err == nil {
		t.Fatalf("unsafe start accepted: %+v", ev)
	}
	if _, err := os.Stat(oldFiles[0]); err != nil {
		t.Fatalf("previous files removed after rejected start: %v", err)
	}

	// A start that is later canceled must also keep the previous files.
	writeFile(t, filepath.Join(src, "second.txt"), []byte("second"))
	secondSnap, err := TakeSnapshot([]string{filepath.Join(src, "second.txt")})
	if err != nil {
		t.Fatal(err)
	}
	id := NewTransferID()
	var packets [][]byte
	if err := secondSnap.Send(id, func(p []byte) error {
		packets = append(packets, append([]byte(nil), p...))
		return nil
	}, nil); err != nil {
		t.Fatal(err)
	}
	if len(packets) < 2 {
		t.Fatalf("expected start and chunk packets, got %d", len(packets))
	}
	if ev := recv.Handle(packets[0]); ev.Cancel || ev.Err != nil {
		t.Fatalf("second start failed: %+v", ev)
	}
	if _, err := os.Stat(oldFiles[0]); err != nil {
		t.Fatalf("previous files removed at start of new transfer: %v", err)
	}
	_ = recv.Handle(protocol.FileCancelMessage(id))
	if _, err := os.Stat(oldFiles[0]); err != nil {
		t.Fatalf("previous files removed after canceled transfer: %v", err)
	}

	// Completing a new transfer replaces the previous directory.
	_, events2 := transfer(t, secondSnap, recv)
	if ev := events2[len(events2)-1]; !ev.Complete {
		t.Fatalf("second transfer failed: %+v", ev)
	}
	if _, err := os.Stat(oldFiles[0]); !os.IsNotExist(err) {
		t.Fatalf("previous transfer directory was not cleaned: %v", err)
	}
	if _, err := os.Stat(recv.Files()[0]); err != nil {
		t.Fatalf("new transfer file missing: %v", err)
	}
}

func TestNewReceiverKeepsLatestCompleteAndRemovesPartials(t *testing.T) {
	base := t.TempDir()
	older := filepath.Join(base, "1-1")
	newer := filepath.Join(base, "2-2")
	partial := filepath.Join(base, "3-3.partial")
	for _, dir := range []string{older, newer, partial} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeFile(t, filepath.Join(older, "old.txt"), []byte("old"))
	writeFile(t, filepath.Join(newer, "new.txt"), []byte("new"))
	writeFile(t, filepath.Join(partial, "part.txt"), []byte("part"))
	oldTime := time.Now().Add(-time.Hour)
	if err := os.Chtimes(older, oldTime, oldTime); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(newer, oldTime.Add(time.Minute), oldTime.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	recv := NewReceiver(base, protocol.MaxFileClipboardSize)
	if _, err := os.Stat(older); !os.IsNotExist(err) {
		t.Fatalf("older completed dir not removed: %v", err)
	}
	if _, err := os.Stat(partial); !os.IsNotExist(err) {
		t.Fatalf("partial dir not removed: %v", err)
	}
	if _, err := os.Stat(newer); err != nil {
		t.Fatalf("newest completed dir removed: %v", err)
	}
	if got := recv.Files(); len(got) != 1 || filepath.Base(got[0]) != "new.txt" {
		t.Fatalf("restored files = %v", got)
	}
}

func TestSendRejectsTooManyEntries(t *testing.T) {
	snap := &Snapshot{}
	for i := 0; i < 1<<16; i++ {
		snap.Files = append(snap.Files, File{Path: "f", Dir: true})
	}
	if err := snap.Send(1, func([]byte) error { return nil }, nil); err == nil {
		t.Fatal("expected error for more than 65535 manifest entries")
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

func TestReceiverReportsPeerCancel(t *testing.T) {
	recv := NewReceiver(t.TempDir(), protocol.MaxFileClipboardSize)
	ev := recv.Handle(protocol.FileCancelMessage(42))
	if !ev.PeerCancel || ev.TransferID != 42 || ev.Err != nil {
		t.Fatalf("cancel event = %+v", ev)
	}
}

func TestSignatureChangesForNestedDirectoryChanges(t *testing.T) {
	dir := t.TempDir()
	nested := filepath.Join(dir, "sub", "a.txt")
	writeFile(t, nested, []byte("a"))
	s1 := Signature([]string{dir})
	writeFile(t, nested, []byte("changed content"))
	s2 := Signature([]string{dir})
	if s1 == s2 {
		t.Fatal("directory signature did not change after nested file update")
	}
	writeFile(t, filepath.Join(dir, "sub", "b.txt"), []byte("new"))
	s3 := Signature([]string{dir})
	if s2 == s3 {
		t.Fatal("directory signature did not change after adding nested file")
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

func TestSendWithProgressReportsMonotonicProgress(t *testing.T) {
	src := t.TempDir()
	big := make([]byte, protocol.FileChunkSize+1024)
	for i := range big {
		big[i] = byte(i)
	}
	writeFile(t, filepath.Join(src, "big.bin"), big)
	writeFile(t, filepath.Join(src, "zero.txt"), nil)
	snap, err := TakeSnapshot([]string{filepath.Join(src, "big.bin"), filepath.Join(src, "zero.txt")})
	if err != nil {
		t.Fatal(err)
	}
	id := NewTransferID()
	var lastDone uint64
	var calls int
	var currents []string
	err = snap.SendWithProgress(id, func(p []byte) error {
		if len(p) >= 5 && p[4] == protocol.FileTransferCancel {
			t.Fatal("unexpected cancel")
		}
		return nil
	}, nil, func(done, total uint64, current string, fileIndex int) {
		if total != snap.Total {
			t.Fatalf("total = %d, want %d", total, snap.Total)
		}
		if done < lastDone {
			t.Fatalf("progress regressed: %d -> %d", lastDone, done)
		}
		lastDone = done
		calls++
		if fileIndex != 0 {
			t.Fatalf("file index = %d, want 0", fileIndex)
		}
		currents = append(currents, current)
	})
	if err != nil {
		t.Fatal(err)
	}
	if calls != 2 {
		t.Fatalf("progress calls = %d, want 2", calls)
	}
	if lastDone != snap.Total {
		t.Fatalf("final done = %d, want %d", lastDone, snap.Total)
	}
	if len(currents) != 2 || currents[0] != "big.bin" || currents[1] != "big.bin" {
		t.Fatalf("current paths = %v", currents)
	}
}

func TestReceiverProgressAndAbort(t *testing.T) {
	src := t.TempDir()
	writeFile(t, filepath.Join(src, "a.bin"), []byte("aaaa"))
	writeFile(t, filepath.Join(src, "b.bin"), []byte("bbbbbb"))
	snap, err := TakeSnapshot([]string{filepath.Join(src, "a.bin"), filepath.Join(src, "b.bin")})
	if err != nil {
		t.Fatal(err)
	}
	recv := NewReceiver(t.TempDir(), protocol.MaxFileClipboardSize)
	var started bool
	var lastDone uint64
	var progressCalls int
	var lastCurrent string
	recv.OnStart = func(id uint32, total uint64, fileCount int) {
		started = true
		if total != snap.Total || fileCount != 2 {
			t.Fatalf("start = total %d files %d", total, fileCount)
		}
	}
	recv.OnProgress = func(id uint32, done, total uint64, current string, fileIndex int) {
		if done < lastDone {
			t.Fatalf("receive progress regressed: %d -> %d", lastDone, done)
		}
		lastDone = done
		lastCurrent = current
		progressCalls++
	}
	_, events := transfer(t, snap, recv)
	if ev := events[len(events)-1]; !ev.Complete || ev.Err != nil {
		t.Fatalf("transfer failed: %+v", ev)
	}
	if !started || progressCalls != 2 || lastDone != snap.Total {
		t.Fatalf("started=%v calls=%d done=%d total=%d", started, progressCalls, lastDone, snap.Total)
	}
	if lastCurrent != "b.bin" {
		t.Fatalf("last current = %q", lastCurrent)
	}

	// Abort removes an active partial transfer and reports its id.
	recv2 := NewReceiver(t.TempDir(), protocol.MaxFileClipboardSize)
	start := protocol.FileStartMessage(77, 4, []protocol.FileEntry{{Path: "x.bin", Size: 4}})
	if ev := recv2.Handle(start); ev.Cancel || ev.Err != nil {
		t.Fatalf("start failed: %+v", ev)
	}
	if ev := recv2.Handle(protocol.FileChunkMessage(77, 0, 0, []byte("xx"))); ev.Cancel || ev.Err != nil {
		t.Fatalf("chunk failed: %+v", ev)
	}
	if _, ok := recv2.Abort(99); ok {
		t.Fatal("abort with wrong id succeeded")
	}
	aborted, ok := recv2.Abort(77)
	if !ok || aborted != 77 {
		t.Fatalf("abort = %d ok=%v", aborted, ok)
	}
	if entries, _ := os.ReadDir(recv2.BaseDir); len(entries) != 0 {
		t.Fatalf("aborted partial not cleaned: %v", entries)
	}
	if _, ok := recv2.Abort(0); ok {
		t.Fatal("abort with no active transfer succeeded")
	}
}
