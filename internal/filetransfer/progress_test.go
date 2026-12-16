package filetransfer

import (
	"sync"
	"testing"
	"time"
)

func TestTrackerLifecycleAndSnapshotOrder(t *testing.T) {
	tr := NewTracker()
	now := time.Unix(1000, 0)
	tr.now = func() time.Time { return now }
	tr.Start(1, DirectionSend, "peer", 1000, 2)
	tr.Start(2, DirectionReceive, "host", 500, 1)
	if got := tr.Snapshot(); len(got) != 2 || got[0].ID != 1 || got[1].ID != 2 {
		t.Fatalf("snapshot order = %+v", got)
	}
	now = now.Add(time.Second)
	tr.Update(1, DirectionSend, 400, "a.bin", 0)
	p, ok := tr.Lookup(1)
	if !ok || p.Done != 400 || p.Current != "a.bin" || p.BytesPerSec != 400 {
		t.Fatalf("updated progress = %+v ok=%v", p, ok)
	}
	// Progress never goes backwards, even if a caller reports an older value.
	tr.Update(1, DirectionSend, 100, "a.bin", 0)
	if p, _ := tr.Lookup(1); p.Done != 400 {
		t.Fatalf("done regressed: %d", p.Done)
	}
	tr.Finish(1, DirectionSend, TransferDone, "")
	if p, _ := tr.Lookup(1); p.State != TransferDone || p.Done != 1000 {
		t.Fatalf("finished progress = %+v", p)
	}
	// Unknown updates are ignored.
	tr.Update(99, DirectionSend, 10, "x", 0)
	tr.Finish(99, DirectionSend, TransferFailed, "err")
}

func TestTrackerPrune(t *testing.T) {
	tr := NewTracker()
	now := time.Unix(2000, 0)
	tr.now = func() time.Time { return now }
	tr.Start(1, DirectionSend, "peer", 10, 1)
	tr.Start(2, DirectionReceive, "peer", 10, 1)
	now = now.Add(time.Second)
	tr.Finish(1, DirectionSend, TransferDone, "")
	now = now.Add(5 * time.Second)
	tr.Prune(3 * time.Second)
	got := tr.Snapshot()
	if len(got) != 1 || got[0].ID != 2 || got[0].State != TransferActive {
		t.Fatalf("pruned snapshot = %+v", got)
	}
	tr.FinishActive(DirectionReceive, "peer", TransferCanceled, "disconnected")
	if p, _ := tr.Lookup(2); p.State != TransferCanceled || p.Error != "disconnected" {
		t.Fatalf("finish active = %+v", p)
	}
}

func TestTrackerConcurrentAccess(t *testing.T) {
	tr := NewTracker()
	var wg sync.WaitGroup
	for i := uint32(0); i < 8; i++ {
		wg.Add(1)
		go func(id uint32) {
			defer wg.Done()
			tr.Start(id, DirectionSend, "peer", 100, 1)
			for n := uint64(1); n <= 100; n++ {
				tr.Update(id, DirectionSend, n, "f", 0)
				_ = tr.Snapshot()
			}
			tr.Finish(id, DirectionSend, TransferDone, "")
		}(i)
	}
	wg.Wait()
	if got := tr.Snapshot(); len(got) != 8 {
		t.Fatalf("snapshot count = %d", len(got))
	}
}
