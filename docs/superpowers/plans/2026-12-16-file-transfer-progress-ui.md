# File Transfer Progress UI Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Show live file-clipboard transfer progress (send/receive, peer, file, bytes, speed, cancel) in a global desktop GUI bar.

**Architecture:** `internal/fileclip` emits per-chunk progress through callbacks and keeps a thread-safe `Tracker` of active/finished transfers. Server and client own trackers, expose `FileTransfers()` / `CancelFileTransfer(id)`, and `app.Core.Status()` aggregates them. The existing 350ms GUI poll pushes a `[]fileclip.Progress` snapshot to a new top-bar panel rendered with mygo `ui.ProgressBar`.

**Tech Stack:** Go 1.27, mygo UI (`ui.ProgressBar`, `ui.Signal`), existing fileclip/server/client/app/gui packages.

---

## File Structure

- Create: `internal/fileclip/progress.go` — `Progress`, `TransferState`, `Tracker`.
- Create: `internal/fileclip/progress_test.go` — tracker concurrency/retention tests.
- Modify: `internal/fileclip/fileclip.go` — `SendWithProgress`, `Receiver.OnProgress`, `Receiver.Abort`, receiver mutex.
- Modify: `internal/fileclip/fileclip_test.go` — progress/cancel tests.
- Modify: `internal/server/server.go` — tracker wiring, progress callbacks, `FileTransfers`, `CancelFileTransfer`.
- Modify: `internal/server/server_test.go` — server tracker/cancel tests.
- Modify: `internal/client/client.go` — tracker wiring, progress callbacks, `FileTransfers`, `CancelFileTransfer`.
- Modify: `internal/client/client_test.go` — client tracker/cancel tests.
- Modify: `app/app.go` — `Status.FileTransfers`, aggregate in `Core.Status()`.
- Modify: `app/app_test.go` — status aggregation test.
- Modify: `internal/gui/app.go` — snapshot transfers, signals, cancel action, formatting helpers.
- Modify: `internal/gui/view.go` — global transfer bar under `topBar`.
- Modify: `internal/gui/i18n.go` — zh-Hans strings.
- Modify: `internal/gui/i18n_test.go` — translation/format tests.

---

### Task 1: fileclip progress tracker

**Files:**
- Create: `internal/fileclip/progress.go`
- Test: `internal/fileclip/progress_test.go`

- [ ] **Step 1: Write failing tracker tests**

Test `Tracker` Start/Update/Finish/Snapshot ordering and rate, `Prune` removes finished records older than cutoff while keeping active, and concurrent updates under `-race`.

- [ ] **Step 2: Run tests to verify failure**

Run: `go test ./internal/fileclip -run TestTracker -v`
Expected: FAIL with undefined `Tracker`.

- [ ] **Step 3: Implement `progress.go`**

```go
type TransferState string

const (
	TransferActive   TransferState = "active"
	TransferDone     TransferState = "done"
	TransferFailed   TransferState = "failed"
	TransferCanceled TransferState = "canceled"
)

type Progress struct { ID uint32; Direction, Peer, Current string; FileIndex, FileCount int; Done, Total, BytesPerSec uint64; Started, Updated time.Time; State TransferState; Error string }

type Tracker struct { mu sync.Mutex; items map[transferKey]*progressItem; order []transferKey }
func NewTracker() *Tracker
func (t *Tracker) Start(id uint32, direction, peer string, total uint64, fileCount int)
func (t *Tracker) Update(id uint32, direction string, done uint64, current string, fileIndex int)
func (t *Tracker) Finish(id uint32, direction string, state TransferState, errText string)
func (t *Tracker) Snapshot() []Progress
func (t *Tracker) Prune(retain time.Duration)
func (t *Tracker) Has(id uint32) bool
```

- [ ] **Step 4: Run tests to verify pass**

Run: `go test ./internal/fileclip -run TestTracker -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/fileclip/progress.go internal/fileclip/progress_test.go
git commit -m "feat(fileclip): add transfer progress tracker"
```

---

### Task 2: sender progress callback

**Files:**
- Modify: `internal/fileclip/fileclip.go`
- Test: `internal/fileclip/fileclip_test.go`

- [ ] **Step 1: Write failing test**

`TestSendWithProgressReportsMonotonicProgress`: transfer a file > 2 chunks plus a zero-byte file; assert callback sequence ends at `done == total`, current path matches file paths, and done never decreases.

- [ ] **Step 2: Run test to verify failure**

Run: `go test ./internal/fileclip -run TestSendWithProgress -v`
Expected: FAIL with undefined `SendWithProgress`.

- [ ] **Step 3: Implement**

Keep `Send(id, write, canceled)` calling `SendWithProgress(id, write, canceled, nil)`. Add callback `onProgress func(done, total uint64, current string, fileIndex int)` invoked after each chunk write with the entry path and file index.

- [ ] **Step 4: Run test to verify pass**

Run: `go test ./internal/fileclip -run TestSendWithProgress -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/fileclip/fileclip.go internal/fileclip/fileclip_test.go
git commit -m "feat(fileclip): report sender progress per chunk"
```

---

### Task 3: receiver progress, abort, mutex

**Files:**
- Modify: `internal/fileclip/fileclip.go`
- Test: `internal/fileclip/fileclip_test.go`

- [ ] **Step 1: Write failing tests**

- `TestReceiverProgressMonotonic`: set `recv.OnProgress`, transfer multiple files, assert monotonic `done`, final `done == total`, current file paths.
- `TestReceiverAbortCleansPartial`: start a transfer, call `Abort(id)`, assert true and `.partial` dir removed and `Files()` unchanged; `Abort(0)` aborts any active transfer.
- Concurrent `go test -race` test calling `Handle` and `Abort` concurrently.

- [ ] **Step 2: Run tests to verify failure**

Run: `go test ./internal/fileclip -run "TestReceiverProgress|TestReceiverAbort" -v`
Expected: FAIL (`OnProgress`/`Abort` undefined).

- [ ] **Step 3: Implement**

Add `mu sync.Mutex` to `Receiver`; lock `Handle`, `Files`, `Close`, `Abort`. Add:
```go
OnProgress func(done, total uint64, current string, fileIndex int)
func (r *Receiver) Abort(id uint32) (uint32, bool)
```
In `handleStart` call `OnProgress(0, total, "", -1)` after validation. In `handleChunk` after successful write call `OnProgress(st.received, st.total, entry.Path, idx)`. Call callbacks while holding no receiver lock if easy; otherwise document lock order (callback must not call back into Receiver). `Abort` closes active file, removes `.partial` dir, clears `active`, returns id.

- [ ] **Step 4: Run tests and race check**

Run: `go test -race ./internal/fileclip -run "TestReceiver" -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/fileclip/fileclip.go internal/fileclip/fileclip_test.go
git commit -m "feat(fileclip): receiver progress callbacks and abort"
```

---

### Task 4: server integration

**Files:**
- Modify: `internal/server/server.go`
- Test: `internal/server/server_test.go`

- [ ] **Step 1: Write failing tests**

- `TestServerFileTransferProgressAndCancel`: with fake file backend and connected client, copy file; observe `s.FileTransfers()` contains send entry; after completion state becomes done; cancel test aborts active transfer and clears within retention.
- `TestServerCancelReceiveSendsCancel`: feed DFTR start/chunk from raw client, call `s.CancelFileTransfer(id)`, assert client receives `DFTR Cancel` and partial dir removed.

- [ ] **Step 2: Run tests to verify failure**

Run: `go test ./internal/server -run "TestServerFileTransferProgress|TestServerCancelReceive" -v`
Expected: FAIL undefined methods/fields.

- [ ] **Step 3: Implement**

- `Server` gets `fileTracker *fileclip.Tracker` initialized `fileclip.NewTracker()` in `New`.
- `Client` gets `filePeer` name already `Name`; receiver `OnProgress` set when created in accept loop: capture `client := ...`, callback updates `s.fileTracker.Update(id?)`. Need active receive transfer id: `Receiver` progress callback lacks id; add id field? Simpler set `OnProgress` signature includes transfer id: `func(transferID uint32, done, total uint64, current string, fileIndex int)`. Use that in Tasks 2/3. Update plan types accordingly: `OnProgress func(id uint32, done, total uint64, current string, fileIndex int)` and `SendWithProgress` callback also `(id uint32?` no sender knows id) — receiver callback needs id; make receiver's `OnProgress(id uint32, done, total uint64, current string, fileIndex int)`.
- On `handleStart`/`handleChunk` call `fileTracker.Start/Update` from `OnProgress` (fileCount from start event? Receiver callback can include fileCount in Start callback: `OnStart func(id uint32, total uint64, fileCount int)` separate callback; or OnProgress gets fileIndex -1 at start with fileCount arg). Keep design simpler: add Receiver `OnStart func(id uint32, total uint64, fileCount int)` and `OnProgress func(id uint32, done, total uint64, current string, fileIndex int)`. Set both when receiver created.
- Handle DFTR events: on `ev.Complete`, finish done; on `ev.Err`, finish failed; on `ev.PeerCancel` finish canceled; on connection close finish any remaining receive sends as canceled.
- `startFileSend`: `s.fileTracker.Start(id, "send", c.Name, snap.Total, len(snap.Files))`, use `SendWithProgress`, finish with state based on error: canceled→TransferCanceled, else failed/done.
- `Server.FileTransfers() []fileclip.Progress` calls `Prune(3*time.Second)` then `Snapshot`.
- `Server.CancelFileTransfer(id uint32) bool`: check tracker `Has(id)`; iterate clients (under clientsMu copy slice): if client.fileOutID matches → `cancelOutgoingFile(id)` return true; if receiver active matches → `client.fileReceiver.Abort(id)` and if ok `client.send(protocol.FileCancelMessage(id))` finish canceled return true. Also local? server has no own receiver; sending from server tracked in client startFileSend. Return false if none.
- When connection closes and `fileReceiver.Close()`, finish active receive record for that client (track a pending receive id? simplest `fileReceiver.ActiveID()` method; or mark any active tracker receive for peer canceled via tracker method `FinishReceiveForPeer(peer)`). Add `Tracker.FinishActiveFor(direction, peer, state, err)` helper? Simpler in server defer: `s.fileTracker.FinishActiveFor("receive", client.Name, fileclip.TransferCanceled, "disconnected")`.

- [ ] **Step 4: Run tests**

Run: `go test ./internal/server -run "TestServerFileTransferProgress|TestServerCancelReceive" -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/server/server.go internal/server/server_test.go
git commit -m "feat(server): track and cancel file transfers"
```

---

### Task 5: client integration

**Files:**
- Modify: `internal/client/client.go`
- Test: `internal/client/client_test.go`

- [ ] **Step 1: Write failing tests**

- `TestClientFileTransferProgress`: feed DFTR Start/Chunk/End via `handle`, backend installs file; assert `c.FileTransfers()` has receive done entry.
- `TestClientCancelFileTransferSend`: set outgoing fileOutID active, call `CancelFileTransfer(id)`, assert `fileGen` advanced and tracker finished canceled.
- `TestClientCancelReceive`: start DFTR receive, call `CancelFileTransfer(id)`, assert partial removed and cancel frame written to recordingConn (need `recordingConn` already defined in client_test.go).

- [ ] **Step 2: Run tests to verify failure**

Run: `go test ./internal/client -run "TestClientFileTransferProgress|TestClientCancel" -v`
Expected: FAIL.

- [ ] **Step 3: Implement**

Mirror Task 4:
- Client gets `fileTracker *fileclip.Tracker` initialized in `New`.
- Receiver `OnStart`/`OnProgress` callbacks update tracker with peer from `c.remoteAddrLabel()` (last dialed server string; store in `c.peerName` when connectOnce successful).
- DFTR receive completion/error/cancel finishes tracker.
- `startFileSend` starts/updates/finishes tracker with direction "send", peer `c.peerName`.
- `Client.FileTransfers()` prunes+snapshots.
- `Client.CancelFileTransfer(id) bool`: active send id match → cancelOutgoingFile(id), finish canceled; active receive abort + write `FileCancelMessage(id)` under c.writeMu/conn if available → finish canceled.
- On serve exit/connection close finish active receive/send records canceled.

- [ ] **Step 4: Run tests**

Run: `go test ./internal/client -run "TestClientFileTransferProgress|TestClientCancel" -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/client/client.go internal/client/client_test.go
git commit -m "feat(client): track and cancel file transfers"
```

---

### Task 6: app status aggregation

**Files:**
- Modify: `app/app.go`
- Test: `app/app_test.go`

- [ ] **Step 1: Write failing test**

`TestStatusIncludesFileTransfers`: construct `Core{Mode: ModeServer, Server: server.New(...)}`? Server tracker is internal; better expose `Server.FileTransfers` and test via a real server in app test or simply test `Core.Status()` fields compile and empty slice when no server. Add test verifying `fileclip.Status` type wiring using a client/server with injected tracker? Keep simple: `TestStatusHasFileTransfersField` creates `Core{Mode: ModeClient, Client: nil}`? Not meaningful. Add test in server/client already. app test: create server with temp options, call `Core{Server: srv}.Status()`, assert `FileTransfers` non-nil empty slice and types. Also test aggregation from server via exported helper? Enough compile-time + field check.

- [ ] **Step 2: Run test to verify failure**

Run: `go test ./app -run TestStatusIncludesFileTransfers -v`
Expected: FAIL undefined field.

- [ ] **Step 3: Implement**

Add `FileTransfers []fileclip.Progress` to `app.Status`; in `Core.Status()` set from `c.Server.FileTransfers()` or `c.Client.FileTransfers()`.

- [ ] **Step 4: Run test**

Run: `go test ./app -run TestStatusIncludesFileTransfers -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add app/app.go app/app_test.go
git commit -m "feat(app): expose file transfer progress in core status"
```

---

### Task 7: GUI global transfer bar and i18n

**Files:**
- Modify: `internal/gui/app.go`
- Modify: `internal/gui/view.go`
- Modify: `internal/gui/i18n.go`
- Test: `internal/gui/i18n_test.go`

- [ ] **Step 1: Write failing tests**

- Add `TestFileTransferFormatting`: test pure helpers `formatBytes(uint64) string`, `formatRate(uint64) string`, `transferPercent(fileclip.Progress) float64`, e.g. 1536→"1.5 KB", 0 total→1, half→0.5.
- Add `TestFileTransferTranslations`: assert zh-Hans mappings exist for `"File transfers"`, `"Cancel"`, `"Sending to %s"`, `"Receiving from %s"`.

- [ ] **Step 2: Run tests to verify failure**

Run: `go test ./internal/gui -run "TestFileTransfer" -v`
Expected: FAIL undefined helpers/translations.

- [ ] **Step 3: Implement**

- `internal/gui/app.go`:
  - `snapshot` add `transfers []fileclip.Progress`.
  - `App` add `transfers *ui.Signal[[]fileclip.Progress]` initialized `ui.NewSignal([]fileclip.Progress(nil))`.
  - `computeSnapshot` sets `s.transfers = append([]fileclip.Progress(nil), st.FileTransfers...)`.
  - `applySnapshot` calls `a.transfers.Set(s.transfers)`.
  - `init()` set initial signal.
  - Add helper `func (a *App) cancelTransfer(id uint32)` calling current core (`a.mu.Lock(); core := a.core; a.mu.Unlock()`): server `core.Server.CancelFileTransfer(id)` / client `core.Client.CancelFileTransfer(id)`.
  - Add pure formatting helpers in `internal/gui/transfer.go` (new file) so tests don't depend on mygo UI.
- `internal/gui/view.go`:
  - In `workspace`, after `a.topBar()` add `a.transferBar()`.
  - `transferBar()` uses `ui.Show(func() bool { return len(a.transfers.Get()) > 0 }, ...)`; renders a row/column container under topBar with per-transfer rows: direction+peer text, current file truncated (`s.SingleLine(true)`), `ui.ProgressBar(func() float64 { return transferPercent(p) }).Label(...)`, percent/bytes/rate text, and for active state a `ui.Button(tr("Cancel"))` calling `a.cancelTransfer(p.ID)`.
  - State text uses `tr("Transfer completed")`, `tr("Transfer canceled")`, `tr("Transfer failed")`.
- `internal/gui/i18n.go`: add zh-Hans entries:
  - `"File transfers": "文件传输"`
  - `"Sending to %s": "发送到 %s"`
  - `"Receiving from %s": "接收自 %s"`
  - `"Cancel": "取消"`
  - `"Transfer completed": "传输完成"`
  - `"Transfer canceled": "传输已取消"`
  - `"Transfer failed": "传输失败"`
  - `"Current file: %s": "当前文件：%s"` (if used)

- [ ] **Step 4: Run GUI tests and full build**

Run: `go test ./internal/gui -v`
Expected: PASS.
Run: `GOOS=windows go build ./...`
Expected: success.

- [ ] **Step 5: Commit**

```bash
git add internal/gui/app.go internal/gui/view.go internal/gui/i18n.go internal/gui/transfer.go internal/gui/i18n_test.go
git commit -m "feat(gui): global file transfer progress bar"
```

---

### Task 8: Full verification

- [ ] **Step 1: Run all tests**

Run: `go test ./...`
Expected: all packages PASS.

- [ ] **Step 2: Race check fileclip/server/client**

Run: `go test -race ./internal/fileclip ./internal/server ./internal/client`
Expected: PASS.

- [ ] **Step 3: Windows cross-build**

Run: `GOOS=windows go build ./...`
Expected: success.

- [ ] **Step 4: Final commit if any fixes were needed**
