// Package fileclip implements clipboard file snapshots, streaming file sends
// and disk-backed file receives.
package fileclip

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
	"sync/atomic"
	"time"

	"github.com/lan-mouse/lan-mouse/internal/protocol"
)

// ErrCanceled is returned by a sender when the transfer was canceled.
var ErrCanceled = errors.New("file transfer canceled")

// File is one snapshot entry with its source path.
type File struct {
	Path   string // relative slash-separated path; trailing / marks a directory
	Source string // absolute source path (empty for directories)
	Size   uint64
	Dir    bool
}

// Snapshot is a frozen view of clipboard files.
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

// TakeSnapshot expands clipboard paths into a deterministic file manifest.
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

// Signature summarizes a clipboard path list including sizes and mtimes so
// self-triggered clipboard changes can be ignored.
func Signature(paths []string) string {
	parts := make([]string, 0, len(paths)*3)
	for _, p := range paths {
		info, err := os.Lstat(p)
		if err != nil {
			parts = append(parts, p+"|missing")
			continue
		}
		parts = append(parts, fmt.Sprintf("%s|%d|%d|%v", p, info.Size(), info.ModTime().UnixNano(), info.IsDir()))
	}
	return strings.Join(parts, "\n")
}

// Send streams the snapshot over protocol DFTR messages. write must send one
// protocol message and may be called from the caller's goroutine.
func (s *Snapshot) Send(id uint32, write func([]byte) error, canceled func() bool) error {
	isCanceled := func() bool { return canceled != nil && canceled() }
	if s.Total > protocol.MaxFileClipboardSize {
		return protocol.ErrLimitExceeded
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
			if err := write(protocol.FileChunkMessage(id, uint16(idx), offset, chunk[:read])); err != nil {
				in.Close()
				return err
			}
			offset += uint64(read)
			sent += uint64(read)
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
	return write(protocol.FileEndMessage(id, s.Total))
}

// Event is the outcome of feeding one DFTR message to a Receiver.
type Event struct {
	Complete   bool
	Cancel     bool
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
type Receiver struct {
	BaseDir string
	Limit   uint64
	active  *rxState
	lastDir string
	files   []string
	lastID  uint32
}

// NewReceiver creates a receiver and clears stale transfer directories.
func NewReceiver(baseDir string, limit uint64) *Receiver {
	if limit == 0 || limit > protocol.MaxFileClipboardSize {
		limit = protocol.MaxFileClipboardSize
	}
	r := &Receiver{BaseDir: baseDir, Limit: limit}
	if baseDir != "" {
		_ = os.MkdirAll(baseDir, 0o755)
		if entries, err := os.ReadDir(baseDir); err == nil {
			for _, e := range entries {
				_ = os.RemoveAll(filepath.Join(baseDir, e.Name()))
			}
		}
	}
	return r
}

func (r *Receiver) limit() uint64 {
	if r.Limit == 0 {
		return protocol.MaxFileClipboardSize
	}
	return r.Limit
}

// Close aborts any in-flight transfer and removes its partial files. Completed
// clipboard files are kept so the user can still paste them.
func (r *Receiver) Close() { r.cleanupActive() }

// Files returns the absolute paths installed by the last completed transfer.
func (r *Receiver) Files() []string {
	if len(r.files) == 0 {
		return nil
	}
	out := make([]string, len(r.files))
	copy(out, r.files)
	return out
}

// LastTransferID returns the id of the last completed transfer.
func (r *Receiver) LastTransferID() uint32 { return r.lastID }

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

func (r *Receiver) cleanupCompleted() {
	if r.lastDir != "" {
		_ = os.RemoveAll(r.lastDir)
		r.lastDir = ""
	}
	r.files = nil
}

// Handle processes one DFTR payload. On errors the active transfer is cleaned
// up and Cancel is set so the caller can send DFTR Cancel back.
func (r *Receiver) Handle(payload []byte) Event {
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
		return Event{TransferID: id}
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
	if p == "" || len(p) > 4096 {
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
	if msg.TotalBytes > r.limit() {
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
		if f.Size > msg.TotalBytes || sum > msg.TotalBytes-f.Size {
			return Event{Cancel: true, TransferID: id, Err: errors.New("manifest exceeds total")}
		}
		sum += f.Size
	}
	if sum != msg.TotalBytes {
		return Event{Cancel: true, TransferID: id, Err: errors.New("manifest total mismatch")}
	}
	// Validation passed: replace any previous incoming/completed clipboard.
	r.cleanupActive()
	r.cleanupCompleted()
	if r.BaseDir == "" {
		r.BaseDir = filepath.Join(os.TempDir(), fmt.Sprintf("lan-mouse-clipboard-files-%d", os.Getpid()))
	}
	if err := os.MkdirAll(r.BaseDir, 0o755); err != nil {
		return Event{Cancel: true, TransferID: id, Err: err}
	}
	dir := filepath.Join(r.BaseDir, fmt.Sprintf("%d-%d", id, time.Now().UnixNano()))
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
	files := make([]string, 0, len(st.entries))
	for _, e := range st.entries {
		if entryIsDir(e.Path) {
			continue
		}
		clean, _, err := validateRelPath(e.Path)
		if err != nil {
			return r.fail(st, err)
		}
		files = append(files, filepath.Join(st.dir, filepath.FromSlash(clean)))
	}
	r.lastDir = st.dir
	r.files = files
	r.lastID = st.id
	r.active = nil
	return Event{Complete: true, TransferID: st.id}
}
