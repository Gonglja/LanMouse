// Package filetransfer implements drag-and-drop file snapshots, streaming
// sends and disk-backed receives. File transfer is independent of the system
// clipboard, which only carries text, HTML and bitmap data.
package filetransfer

import (
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Gonglja/LanMouse/internal/protocol"
)

// ErrCanceled is returned by a sender when the transfer was canceled.
var ErrCanceled = errors.New("file transfer canceled")

// maxRelativePathBytes mirrors the receiver's path limit so a sender never
// emits a manifest that the peer is guaranteed to reject.
const maxRelativePathBytes = 4096

// partialSuffix marks an in-flight receive directory. Completed transfers are
// renamed to drop the suffix and kept for the session so received-files inbox
// entries remain draggable out to another application.
const partialSuffix = ".partial"

// ReceivedFile records a completed inbound transfer for the GUI inbox. Its
// receive directory is retained for the whole session so the listed paths stay
// usable for drag-out.
type ReceivedFile struct {
	ID      uint32
	Peer    string
	Files   []string
	At      time.Time
	Pending bool
}

// Receive modes control what happens to completed inbound transfers.
const (
	// ReceiveModeInbox keeps received files in the session inbox so they
	// can be dragged out.
	ReceiveModeInbox = "inbox"
	// ReceiveModeConfirm holds each completed transfer as pending until the
	// user accepts or rejects it.
	ReceiveModeConfirm = "confirm"
	// ReceiveModeForce automatically places received files into the
	// configured receive directory (or the inbox when none is set).
	ReceiveModeForce = "force"
)

// NormalizeReceiveMode maps a configured value to a receive mode, defaulting
// to the inbox mode.
func NormalizeReceiveMode(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case ReceiveModeConfirm, "ask", "manual":
		return ReceiveModeConfirm
	case ReceiveModeForce, "auto", "folder":
		return ReceiveModeForce
	default:
		return ReceiveModeInbox
	}
}

// RemoveReceived deletes the paths of a received transfer the user rejected.
func RemoveReceived(files []string) error {
	var firstErr error
	for _, f := range files {
		if f == "" {
			continue
		}
		if err := os.RemoveAll(f); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// File is one snapshot entry with its source path.
type File struct {
	Path   string // relative slash-separated path; trailing / marks a directory
	Source string // absolute source path (empty for directories)
	Size   uint64
	Dir    bool
}

// Snapshot is a frozen view of files to send.
type Snapshot struct {
	Files []File
	Total uint64
}

var transferCounter uint32

func init() {
	var b [4]byte
	if _, err := rand.Read(b[:]); err == nil {
		transferCounter = binary.BigEndian.Uint32(b[:])
	} else {
		transferCounter = uint32(time.Now().UnixNano())
	}
}

// NewTransferID returns a transfer identifier for a new outgoing transfer.
func NewTransferID() uint32 { return atomic.AddUint32(&transferCounter, 1) }

// Entries returns the protocol manifest for the snapshot.
func (s *Snapshot) Entries() []protocol.FileEntry {
	out := make([]protocol.FileEntry, 0, len(s.Files))
	for _, f := range s.Files {
		out = append(out, protocol.FileEntry{Path: f.Path, Size: f.Size})
	}
	return out
}

func uniqueName(name string, used map[string]bool) string {
	if !used[name] {
		used[name] = true
		return name
	}
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	for i := 2; ; i++ {
		cand := fmt.Sprintf("%s (%d)%s", base, i, ext)
		if !used[cand] {
			used[cand] = true
			return cand
		}
	}
}

// TakeSnapshot expands dropped paths into a deterministic file manifest.
func TakeSnapshot(paths []string) (*Snapshot, error) {
	s := &Snapshot{}
	used := map[string]bool{}
	for _, raw := range paths {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		abs, err := filepath.Abs(raw)
		if err != nil {
			return nil, err
		}
		info, err := os.Lstat(abs)
		if err != nil {
			return nil, err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			continue
		}
		root := uniqueName(filepath.Base(abs), used)
		if info.Mode().IsRegular() {
			s.Files = append(s.Files, File{Path: root, Source: abs, Size: uint64(info.Size())})
			s.Total += uint64(info.Size())
			continue
		}
		if !info.IsDir() {
			continue
		}
		entries, err := walkDir(abs, root, used)
		if err != nil {
			return nil, err
		}
		if len(entries) == 0 {
			// Preserve empty directories with a trailing slash marker.
			entries = append(entries, File{Path: root + "/", Dir: true})
		}
		for _, f := range entries {
			s.Files = append(s.Files, f)
			s.Total += f.Size
		}
	}
	return s, nil
}

func walkDir(root, prefix string, used map[string]bool) ([]File, error) {
	var out []File
	list, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Name() < list[j].Name() })
	for _, de := range list {
		name := de.Name()
		abs := filepath.Join(root, name)
		rel := prefix + "/" + name
		if de.Type()&os.ModeSymlink != 0 {
			continue
		}
		info, err := de.Info()
		if err != nil {
			return nil, err
		}
		if info.IsDir() {
			children, err := walkDir(abs, rel, used)
			if err != nil {
				return nil, err
			}
			if len(children) == 0 {
				out = append(out, File{Path: rel + "/", Dir: true})
			} else {
				out = append(out, children...)
			}
			continue
		}
		if !info.Mode().IsRegular() {
			continue
		}
		out = append(out, File{Path: rel, Source: abs, Size: uint64(info.Size())})
	}
	return out, nil
}

// Send streams the snapshot over protocol DFTR messages. write must send one
// protocol message and may be called from the caller's goroutine.
func (s *Snapshot) Send(id uint32, write func([]byte) error, canceled func() bool) error {
	return s.SendWithProgress(id, write, canceled, nil)
}

// SendWithProgress is Send with an optional progress callback invoked after
// every sent chunk with the cumulative bytes, total bytes, current path and
// file index.
func (s *Snapshot) SendWithProgress(id uint32, write func([]byte) error, canceled func() bool, onProgress func(done, total uint64, current string, fileIndex int)) error {
	isCanceled := func() bool { return canceled != nil && canceled() }
	if s.Total > protocol.MaxFileTransferSize {
		return protocol.ErrLimitExceeded
	}
	if len(s.Files) > 0xFFFF {
		return fmt.Errorf("too many files in clipboard snapshot: %d", len(s.Files))
	}
	for _, f := range s.Files {
		if len(f.Path) > maxRelativePathBytes {
			return protocol.ErrLimitExceeded
		}
	}
	if err := write(protocol.FileStartMessage(id, s.Total, s.Entries())); err != nil {
		return err
	}
	sent := uint64(0)
	chunk := make([]byte, protocol.FileChunkSize)
	for idx, f := range s.Files {
		if f.Dir {
			continue
		}
		if isCanceled() {
			_ = write(protocol.FileCancelMessage(id))
			return ErrCanceled
		}
		in, err := os.Open(f.Source)
		if err != nil {
			_ = write(protocol.FileCancelMessage(id))
			return err
		}
		info, err := in.Stat()
		if err != nil || !info.Mode().IsRegular() || uint64(info.Size()) != f.Size {
			in.Close()
			_ = write(protocol.FileCancelMessage(id))
			if err != nil {
				return err
			}
			return fmt.Errorf("source file changed during snapshot: %s", f.Source)
		}
		offset := uint64(0)
		for offset < f.Size {
			if isCanceled() {
				in.Close()
				_ = write(protocol.FileCancelMessage(id))
				return ErrCanceled
			}
			n := int(f.Size - offset)
			if n > len(chunk) {
				n = len(chunk)
			}
			read, rerr := io.ReadFull(in, chunk[:n])
			if rerr != nil {
				in.Close()
				_ = write(protocol.FileCancelMessage(id))
				if rerr == io.ErrUnexpectedEOF || rerr == io.EOF {
					return fmt.Errorf("source file truncated during transfer: %s", f.Source)
				}
				return rerr
			}
			if isCanceled() {
				in.Close()
				_ = write(protocol.FileCancelMessage(id))
				return ErrCanceled
			}
			if err := write(protocol.FileChunkMessage(id, uint16(idx), offset, chunk[:read])); err != nil {
				in.Close()
				return err
			}
			offset += uint64(read)
			sent += uint64(read)
			if onProgress != nil {
				onProgress(sent, s.Total, f.Path, idx)
			}
		}
		// Detect growth during the transfer.
		var extra [1]byte
		if n, _ := in.Read(extra[:]); n > 0 {
			in.Close()
			_ = write(protocol.FileCancelMessage(id))
			return fmt.Errorf("source file grew during transfer: %s", f.Source)
		}
		in.Close()
	}
	if isCanceled() {
		_ = write(protocol.FileCancelMessage(id))
		return ErrCanceled
	}
	if sent != s.Total {
		_ = write(protocol.FileCancelMessage(id))
		return fmt.Errorf("sent size %d does not match snapshot total %d", sent, s.Total)
	}
	if isCanceled() {
		_ = write(protocol.FileCancelMessage(id))
		return ErrCanceled
	}
	return write(protocol.FileEndMessage(id, s.Total))
}

// Event is the outcome of feeding one DFTR message to a Receiver.
type Event struct {
	Complete   bool
	Cancel     bool
	PeerCancel bool
	TransferID uint32
	Err        error
}

type rxState struct {
	id        uint32
	entries   []protocol.FileEntry
	dir       string
	total     uint64
	received  uint64
	curIndex  int
	curFile   *os.File
	curWrite  uint64
	completed map[int]bool
}

// Receiver streams incoming DFTR transfers into a dedicated directory.
//
// OnStart and OnProgress are optional UI callbacks. They run while the
// receiver lock is held and must not call Receiver methods.
type Receiver struct {
	mu      sync.Mutex
	BaseDir string
	// SaveDir, when non-empty, moves completed top-level entries there
	// instead of leaving them in the session inbox.
	SaveDir string
	// Limit caps the size of a single received file (not the whole
	// transfer). Zero means protocol.MaxFileTransferSize.
	Limit      uint64
	OnStart    func(id uint32, total uint64, fileCount int)
	OnProgress func(id uint32, done, total uint64, current string, fileIndex int)
	OnComplete func(id uint32, files []string)
	active     *rxState
	lastDir    string
	files      []string
	lastID     uint32
}

// NewReceiver creates a receiver and removes partial directories left by an
// interrupted transfer. Completed receive directories are kept so received
// files stay available to the inbox for the session.
func NewReceiver(baseDir string, limit uint64) *Receiver {
	if limit == 0 || limit > protocol.MaxFileTransferSize {
		limit = protocol.MaxFileTransferSize
	}
	r := &Receiver{BaseDir: baseDir, Limit: limit}
	if baseDir != "" {
		_ = os.MkdirAll(baseDir, 0o755)
		cleanupPartials(baseDir)
	}
	return r
}

func cleanupPartials(base string) {
	entries, err := os.ReadDir(base)
	if err != nil {
		return
	}
	for _, e := range entries {
		name := e.Name()
		p := filepath.Join(base, name)
		if !e.IsDir() || strings.HasSuffix(name, partialSuffix) {
			_ = os.RemoveAll(p)
		}
	}
}

// topLevelPaths returns the top-level file and directory entries of a
// completed transfer in manifest order so a folder can be dragged out as one
// item instead of every nested file separately.
func topLevelPaths(dir string, entries []protocol.FileEntry) []string {
	seen := make(map[string]bool)
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		clean, _, err := validateRelPath(e.Path)
		if err != nil {
			continue
		}
		root := clean
		if i := strings.IndexByte(root, '/'); i >= 0 {
			root = root[:i]
		}
		if seen[root] {
			continue
		}
		seen[root] = true
		out = append(out, filepath.Join(dir, filepath.FromSlash(root)))
	}
	return out
}

func (r *Receiver) limit() uint64 {
	if r.Limit == 0 {
		return protocol.MaxFileTransferSize
	}
	return r.Limit
}

// Close aborts any in-flight transfer and removes its partial files. Completed
// received files are kept so the inbox can still drag them out.
func (r *Receiver) Close() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.cleanupActive()
}

// Abort cancels the active incoming transfer matching id (or any active
// transfer when id is 0), cleaning its partial directory.
func (r *Receiver) Abort(id uint32) (uint32, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.active == nil || (id != 0 && r.active.id != id) {
		return 0, false
	}
	aborted := r.active.id
	r.cleanupActive()
	return aborted, true
}

// Files returns the absolute paths installed by the last completed transfer.
func (r *Receiver) Files() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.files) == 0 {
		return nil
	}
	out := make([]string, len(r.files))
	copy(out, r.files)
	return out
}

// LastTransferID returns the id of the last completed transfer.
func (r *Receiver) LastTransferID() uint32 {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.lastID
}

func (r *Receiver) cleanupActive() {
	if r.active == nil {
		return
	}
	if r.active.curFile != nil {
		r.active.curFile.Close()
		r.active.curFile = nil
	}
	if r.active.dir != "" {
		_ = os.RemoveAll(r.active.dir)
	}
	r.active = nil
}

// Handle processes one DFTR payload. On errors the active transfer is cleaned
// up and Cancel is set so the caller can send DFTR Cancel back.
func (r *Receiver) Handle(payload []byte) Event {
	r.mu.Lock()
	defer r.mu.Unlock()
	msg, err := protocol.ParseDFTR(payload)
	if err != nil {
		// Only cancel if we can extract a transfer id from a DFTR payload.
		id, cancel := extractTransferID(payload)
		if cancel {
			if r.active != nil && r.active.id == id {
				r.cleanupActive()
			}
			return Event{Cancel: true, TransferID: id, Err: err}
		}
		return Event{Err: err}
	}
	id := msg.TransferID
	switch msg.Kind {
	case protocol.FileTransferStart:
		return r.handleStart(msg)
	case protocol.FileTransferChunk:
		return r.handleChunk(msg)
	case protocol.FileTransferEnd:
		return r.handleEnd(msg)
	case protocol.FileTransferCancel:
		if r.active != nil && (r.active.id == id || id == 0) {
			r.cleanupActive()
		}
		return Event{TransferID: id, PeerCancel: true}
	default:
		return Event{Cancel: true, TransferID: id, Err: errors.New("unknown DFTR kind")}
	}
}

func extractTransferID(payload []byte) (uint32, bool) {
	if len(payload) < 9 || string(payload[:4]) != protocol.MsgDFileTransfer {
		return 0, false
	}
	return binary.BigEndian.Uint32(payload[5:9]), true
}

func validateRelPath(p string) (clean string, isDir bool, err error) {
	if p == "" || len(p) > maxRelativePathBytes {
		return "", false, errors.New("invalid file path length")
	}
	if strings.HasSuffix(p, "/") {
		isDir = true
		p = strings.TrimSuffix(p, "/")
	}
	if p == "" || strings.HasPrefix(p, "/") || strings.Contains(p, "\\") || strings.ContainsRune(p, 0) {
		return "", false, fmt.Errorf("unsafe file path %q", p)
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return "", false, fmt.Errorf("unsafe file path %q", p)
		}
		for _, ch := range seg {
			if ch < 0x20 || strings.ContainsRune(`:*?"<>|`, ch) {
				return "", false, fmt.Errorf("illegal character in file path %q", p)
			}
		}
	}
	return p, isDir, nil
}

func (r *Receiver) handleStart(msg *protocol.DFTRMessage) Event {
	id := msg.TransferID
	if msg.TotalBytes > protocol.MaxFileTransferSize {
		return Event{Cancel: true, TransferID: id, Err: protocol.ErrLimitExceeded}
	}
	if len(msg.Files) == 0 {
		return Event{Cancel: true, TransferID: id, Err: errors.New("empty file manifest")}
	}
	seen := map[string]bool{}
	var sum uint64
	for _, f := range msg.Files {
		clean, _, err := validateRelPath(f.Path)
		if err != nil {
			return Event{Cancel: true, TransferID: id, Err: err}
		}
		if seen[clean] {
			return Event{Cancel: true, TransferID: id, Err: fmt.Errorf("duplicate file path %q", clean)}
		}
		seen[clean] = true
		// The configured limit applies per single file, not to the whole
		// transfer.
		if f.Size > r.limit() {
			return Event{Cancel: true, TransferID: id, Err: protocol.ErrLimitExceeded}
		}
		if f.Size > msg.TotalBytes || sum > msg.TotalBytes-f.Size {
			return Event{Cancel: true, TransferID: id, Err: errors.New("manifest exceeds total")}
		}
		sum += f.Size
	}
	if sum != msg.TotalBytes {
		return Event{Cancel: true, TransferID: id, Err: errors.New("manifest total mismatch")}
	}
	// Validation passed: replace any previous in-flight transfer. Previously
	// completed received files are kept for the session.
	r.cleanupActive()
	if r.BaseDir == "" {
		r.BaseDir = filepath.Join(os.TempDir(), fmt.Sprintf("lan-mouse-received-files-%d", os.Getpid()))
	}
	if err := os.MkdirAll(r.BaseDir, 0o755); err != nil {
		return Event{Cancel: true, TransferID: id, Err: err}
	}
	final := filepath.Join(r.BaseDir, fmt.Sprintf("%d-%d", id, time.Now().UnixNano()))
	dir := final + partialSuffix
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return Event{Cancel: true, TransferID: id, Err: err}
	}
	st := &rxState{id: id, entries: msg.Files, dir: dir, total: msg.TotalBytes, curIndex: -1, completed: map[int]bool{}}
	// Pre-create directory markers, parents and zero-length files.
	for _, f := range st.entries {
		clean, isDir, err := validateRelPath(f.Path)
		if err != nil {
			_ = os.RemoveAll(dir)
			return Event{Cancel: true, TransferID: id, Err: err}
		}
		target := filepath.Join(dir, filepath.FromSlash(clean))
		if !withinDir(dir, target) {
			_ = os.RemoveAll(dir)
			return Event{Cancel: true, TransferID: id, Err: errors.New("path escapes transfer directory")}
		}
		if isDir {
			if err := os.MkdirAll(target, 0o755); err != nil {
				_ = os.RemoveAll(dir)
				return Event{Cancel: true, TransferID: id, Err: err}
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			_ = os.RemoveAll(dir)
			return Event{Cancel: true, TransferID: id, Err: err}
		}
		fh, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if err != nil {
			_ = os.RemoveAll(dir)
			return Event{Cancel: true, TransferID: id, Err: err}
		}
		fh.Close()
	}
	r.active = st
	if r.OnStart != nil {
		r.OnStart(id, msg.TotalBytes, len(msg.Files))
	}
	return Event{TransferID: id}
}

func withinDir(base, target string) bool {
	rel, err := filepath.Rel(base, target)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

func entryIsDir(p string) bool { return strings.HasSuffix(p, "/") }

func (st *rxState) closeCur() error {
	if st.curFile != nil {
		err := st.curFile.Close()
		st.curFile = nil
		return err
	}
	return nil
}

func (r *Receiver) fail(st *rxState, err error) Event {
	id := uint32(0)
	if st != nil {
		id = st.id
	}
	r.cleanupActive()
	return Event{Cancel: true, TransferID: id, Err: err}
}

func (r *Receiver) handleChunk(msg *protocol.DFTRMessage) Event {
	st := r.active
	if st == nil || st.id != msg.TransferID {
		return Event{Cancel: true, TransferID: msg.TransferID, Err: errors.New("file chunk for inactive transfer")}
	}
	idx := int(msg.FileIndex)
	if idx < 0 || idx >= len(st.entries) {
		return r.fail(st, errors.New("file index out of range"))
	}
	entry := st.entries[idx]
	if idx != st.curIndex {
		if idx < st.curIndex {
			return r.fail(st, errors.New("file index went backwards"))
		}
		// Close previous file and verify it is complete.
		if st.curIndex >= 0 {
			if st.curWrite != st.entries[st.curIndex].Size {
				return r.fail(st, fmt.Errorf("file %d incomplete before moving on", st.curIndex))
			}
			st.completed[st.curIndex] = true
		}
		if err := st.closeCur(); err != nil {
			return r.fail(st, err)
		}
		for j := st.curIndex + 1; j < idx; j++ {
			if entryIsDir(st.entries[j].Path) {
				st.completed[j] = true
				continue
			}
			if st.entries[j].Size != 0 {
				return r.fail(st, fmt.Errorf("missing data for file %d", j))
			}
			st.completed[j] = true
		}
		if entryIsDir(entry.Path) {
			return r.fail(st, errors.New("data chunk for directory entry"))
		}
		clean, _, err := validateRelPath(entry.Path)
		if err != nil {
			return r.fail(st, err)
		}
		target := filepath.Join(st.dir, filepath.FromSlash(clean))
		fh, err := os.OpenFile(target, os.O_WRONLY, 0o644)
		if err != nil {
			return r.fail(st, err)
		}
		st.curFile = fh
		st.curIndex = idx
		st.curWrite = 0
	}
	if entryIsDir(entry.Path) {
		return r.fail(st, errors.New("data chunk for directory entry"))
	}
	if msg.Offset != st.curWrite {
		return r.fail(st, fmt.Errorf("unexpected offset %d, want %d", msg.Offset, st.curWrite))
	}
	if st.curFile == nil {
		return r.fail(st, errors.New("no open file"))
	}
	if uint64(len(msg.Data)) > entry.Size-st.curWrite {
		return r.fail(st, errors.New("file data exceeds declared size"))
	}
	if st.received+uint64(len(msg.Data)) > st.total {
		return r.fail(st, errors.New("transfer exceeds declared total"))
	}
	if _, err := st.curFile.Write(msg.Data); err != nil {
		return r.fail(st, err)
	}
	st.curWrite += uint64(len(msg.Data))
	st.received += uint64(len(msg.Data))
	if st.curWrite == entry.Size {
		st.completed[idx] = true
	}
	if r.OnProgress != nil {
		r.OnProgress(st.id, st.received, st.total, entry.Path, idx)
	}
	return Event{TransferID: st.id}
}

func (r *Receiver) handleEnd(msg *protocol.DFTRMessage) Event {
	st := r.active
	if st == nil || st.id != msg.TransferID {
		return Event{Cancel: true, TransferID: msg.TransferID, Err: errors.New("file end for inactive transfer")}
	}
	if st.curIndex >= 0 && st.curWrite != st.entries[st.curIndex].Size {
		return r.fail(st, fmt.Errorf("file %d incomplete at end", st.curIndex))
	}
	if err := st.closeCur(); err != nil {
		return r.fail(st, err)
	}
	for j, e := range st.entries {
		if st.completed[j] {
			continue
		}
		if entryIsDir(e.Path) || e.Size == 0 {
			st.completed[j] = true
			continue
		}
		return r.fail(st, fmt.Errorf("file %d (%s) was never completed", j, e.Path))
	}
	if st.received != st.total || msg.TotalBytes != st.total {
		return r.fail(st, fmt.Errorf("transfer size mismatch: received %d, declared %d/%d", st.received, st.total, msg.TotalBytes))
	}
	finalDir := strings.TrimSuffix(st.dir, partialSuffix)
	if finalDir == st.dir || finalDir == "" {
		return r.fail(st, errors.New("invalid transfer directory state"))
	}
	if err := os.Rename(st.dir, finalDir); err != nil {
		return r.fail(st, err)
	}
	files := topLevelPaths(finalDir, st.entries)
	savedTo := finalDir
	if r.SaveDir != "" {
		moved, err := moveCompleted(finalDir, files, r.SaveDir)
		if err != nil {
			_ = os.RemoveAll(finalDir)
			r.active = nil
			return Event{Cancel: true, TransferID: st.id, Err: err}
		}
		files = moved
		savedTo = r.SaveDir
	}
	r.lastDir = savedTo
	r.files = files
	r.lastID = st.id
	r.active = nil
	if r.OnComplete != nil {
		r.OnComplete(st.id, files)
	}
	return Event{Complete: true, TransferID: st.id}
}

// moveCompleted moves top-level entries of a completed transfer into dir,
// renaming entries that would overwrite existing ones. It removes the source
// transfer directory once everything moved.
func moveCompleted(srcDir string, top []string, dir string) ([]string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	moved := make([]string, 0, len(top))
	for _, src := range top {
		info, err := os.Lstat(src)
		if err != nil {
			return moved, err
		}
		name := uniqueDestName(dir, filepath.Base(src), info.IsDir())
		dst := filepath.Join(dir, name)
		if err := movePath(src, dst); err != nil {
			return moved, err
		}
		moved = append(moved, dst)
	}
	_ = os.RemoveAll(srcDir)
	return moved, nil
}

// uniqueDestName returns name, or "name (n)" / "stem (n).ext" when dir
// already contains it.
func uniqueDestName(dir, name string, isDir bool) string {
	if _, err := os.Lstat(filepath.Join(dir, name)); err != nil {
		return name
	}
	ext := ""
	stem := name
	if !isDir {
		if e := filepath.Ext(name); e != "" && e != name {
			ext = e
			stem = strings.TrimSuffix(name, e)
		}
	}
	for i := 1; ; i++ {
		candidate := fmt.Sprintf("%s (%d)%s", stem, i, ext)
		if _, err := os.Lstat(filepath.Join(dir, candidate)); err != nil {
			return candidate
		}
	}
}

// movePath renames src to dst, falling back to a recursive copy when the
// destination is on another filesystem.
func movePath(src, dst string) error {
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	if err := copyEntry(src, dst); err != nil {
		return err
	}
	return os.RemoveAll(src)
}

func copyEntry(src, dst string) error {
	info, err := os.Lstat(src)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return copyFile(src, dst, info.Mode().Perm())
	}
	if err := os.MkdirAll(dst, info.Mode().Perm()|0o700); err != nil {
		return err
	}
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if err := copyEntry(filepath.Join(src, e.Name()), filepath.Join(dst, e.Name())); err != nil {
			return err
		}
	}
	return nil
}

func copyFile(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode|0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
