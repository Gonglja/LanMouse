package filetransfer

import (
	"sync"
	"time"
)

// TransferState describes the lifecycle of one file transfer.
type TransferState string

const (
	TransferActive   TransferState = "active"
	TransferDone     TransferState = "done"
	TransferFailed   TransferState = "failed"
	TransferCanceled TransferState = "canceled"
)

const (
	DirectionSend    = "send"
	DirectionReceive = "receive"
)

// Progress is a point-in-time view of one file transfer for UI display.
type Progress struct {
	ID          uint32
	Direction   string
	Peer        string
	Current     string
	FileIndex   int
	FileCount   int
	Done        uint64
	Total       uint64
	BytesPerSec uint64
	Started     time.Time
	Updated     time.Time
	State       TransferState
	Error       string
}

type transferKey struct {
	direction string
	id        uint32
}

type progressItem struct {
	progress Progress
	lastDone uint64
	lastTime time.Time
}

// Tracker keeps the progress of active and recently finished transfers.
type Tracker struct {
	mu    sync.Mutex
	items map[transferKey]*progressItem
	order []transferKey
	now   func() time.Time
}

// NewTracker creates an empty tracker.
func NewTracker() *Tracker {
	return &Tracker{items: map[transferKey]*progressItem{}, now: time.Now}
}

func (t *Tracker) key(id uint32, direction string) transferKey {
	return transferKey{direction: direction, id: id}
}

// Start registers a new active transfer. A transfer with the same key is
// replaced.
func (t *Tracker) Start(id uint32, direction, peer string, total uint64, fileCount int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	now := t.now()
	k := t.key(id, direction)
	if _, exists := t.items[k]; !exists {
		t.order = append(t.order, k)
	}
	t.items[k] = &progressItem{
		progress: Progress{
			ID:        id,
			Direction: direction,
			Peer:      peer,
			FileCount: fileCount,
			Total:     total,
			Started:   now,
			Updated:   now,
			State:     TransferActive,
		},
		lastTime: now,
	}
}

// Update records transfer progress. Unknown transfers are ignored.
func (t *Tracker) Update(id uint32, direction string, done uint64, current string, fileIndex int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	item, ok := t.items[t.key(id, direction)]
	if !ok {
		return
	}
	now := t.now()
	if done < item.lastDone {
		done = item.lastDone
	}
	item.progress.Done = done
	item.progress.Current = current
	item.progress.FileIndex = fileIndex
	item.progress.Updated = now
	if elapsed := now.Sub(item.lastTime); elapsed >= 100*time.Millisecond {
		delta := done - item.lastDone
		rate := uint64(float64(delta) / elapsed.Seconds())
		if item.progress.BytesPerSec == 0 {
			item.progress.BytesPerSec = rate
		} else {
			item.progress.BytesPerSec = (item.progress.BytesPerSec*3 + rate) / 4
		}
		item.lastDone = done
		item.lastTime = now
	}
}

// Finish moves a transfer to a terminal state.
func (t *Tracker) Finish(id uint32, direction string, state TransferState, errText string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	item, ok := t.items[t.key(id, direction)]
	if !ok {
		return
	}
	now := t.now()
	item.progress.State = state
	item.progress.Error = errText
	item.progress.Updated = now
	if state == TransferDone && item.progress.Total > 0 {
		item.progress.Done = item.progress.Total
	}
}

// FinishActive transitions active transfers matching direction (and peer when
// non-empty) to a terminal state, e.g. after a connection closes.
func (t *Tracker) FinishActive(direction, peer string, state TransferState, errText string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	now := t.now()
	for _, item := range t.items {
		if item.progress.Direction != direction || item.progress.State != TransferActive {
			continue
		}
		if peer != "" && item.progress.Peer != peer {
			continue
		}
		item.progress.State = state
		item.progress.Error = errText
		item.progress.Updated = now
	}
}

// Lookup returns a copy of one transfer's progress.
func (t *Tracker) Lookup(id uint32) (Progress, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for k, item := range t.items {
		if k.id == id {
			return item.progress, true
		}
	}
	return Progress{}, false
}

// Snapshot returns copies of all tracked transfers in start order.
func (t *Tracker) Snapshot() []Progress {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := make([]Progress, 0, len(t.items))
	for _, k := range t.order {
		if item, ok := t.items[k]; ok {
			out = append(out, item.progress)
		}
	}
	return out
}

// Prune removes finished transfers whose last update is older than retain.
func (t *Tracker) Prune(retain time.Duration) {
	t.mu.Lock()
	defer t.mu.Unlock()
	cutoff := t.now().Add(-retain)
	kept := t.order[:0]
	for _, k := range t.order {
		item, ok := t.items[k]
		if !ok {
			continue
		}
		if item.progress.State != TransferActive && item.progress.Updated.Before(cutoff) {
			delete(t.items, k)
			continue
		}
		kept = append(kept, k)
	}
	t.order = kept
}
