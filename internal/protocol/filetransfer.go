package protocol

import (
	"errors"
	"fmt"
)

// DFTR message kinds for the direct file-transfer extension. File transfer
// is independent of the system clipboard.
const (
	FileTransferStart  uint8 = 1
	FileTransferChunk  uint8 = 2
	FileTransferEnd    uint8 = 3
	FileTransferCancel uint8 = 4
)

// FileEntry describes one file in a direct file transfer.
type FileEntry struct {
	Path string
	Size uint64
}

// DFTRMessage is a decoded direct file-transfer message.
type DFTRMessage struct {
	Kind       uint8
	TransferID uint32
	TotalBytes uint64
	Files      []FileEntry
	FileIndex  uint16
	Offset     uint64
	Data       []byte
}

// ClientFileTransferMessage announces whether a client supports direct file
// transfer (CFTR).
func ClientFileTransferMessage(enabled bool) []byte {
	if enabled {
		return NewWriter(MsgCFileTransfer).U8(1).Bytes()
	}
	return NewWriter(MsgCFileTransfer).U8(0).Bytes()
}

// FileStartMessage builds a DFTR start message carrying the complete manifest.
func FileStartMessage(id uint32, total uint64, files []FileEntry) []byte {
	w := NewWriter(MsgDFileTransfer)
	w.U8(FileTransferStart).U32(id).U64(total).U16(uint16(len(files)))
	for _, f := range files {
		w.String(f.Path).U64(f.Size)
	}
	return w.Bytes()
}

// FileChunkMessage builds one DFTR data chunk.
func FileChunkMessage(id uint32, index uint16, offset uint64, data []byte) []byte {
	w := NewWriter(MsgDFileTransfer)
	w.U8(FileTransferChunk).U32(id).U16(index).U64(offset).U32(uint32(len(data))).Write(data)
	return w.Bytes()
}

// FileEndMessage marks a completed DFTR transfer.
func FileEndMessage(id uint32, total uint64) []byte {
	return NewWriter(MsgDFileTransfer).U8(FileTransferEnd).U32(id).U64(total).Bytes()
}

// FileCancelMessage aborts a DFTR transfer in either direction.
func FileCancelMessage(id uint32) []byte {
	return NewWriter(MsgDFileTransfer).U8(FileTransferCancel).U32(id).Bytes()
}

// ParseDFTR decodes one DFTR payload.
func ParseDFTR(payload []byte) (*DFTRMessage, error) {
	if len(payload) < 9 || string(payload[:4]) != MsgDFileTransfer {
		return nil, ErrBadCode
	}
	kind := payload[4]
	r := NewReader(payload[5:])
	id, err := r.U32()
	if err != nil {
		return nil, err
	}
	m := &DFTRMessage{Kind: kind, TransferID: id}
	switch kind {
	case FileTransferStart:
		total, err := r.U64()
		if err != nil {
			return nil, err
		}
		count, err := r.U16()
		if err != nil {
			return nil, err
		}
		m.TotalBytes = total
		if total > MaxFileTransferSize {
			return nil, ErrLimitExceeded
		}
		m.Files = make([]FileEntry, 0, count)
		var sum uint64
		for i := 0; i < int(count); i++ {
			path, err := r.String()
			if err != nil {
				return nil, err
			}
			size, err := r.U64()
			if err != nil {
				return nil, err
			}
			if size > total || sum > total-size {
				return nil, errors.New("file manifest exceeds declared total")
			}
			sum += size
			m.Files = append(m.Files, FileEntry{Path: path, Size: size})
		}
		if sum != total {
			return nil, fmt.Errorf("file manifest total mismatch: %d != %d", sum, total)
		}
	case FileTransferChunk:
		idx, err := r.U16()
		if err != nil {
			return nil, err
		}
		off, err := r.U64()
		if err != nil {
			return nil, err
		}
		n, err := r.U32()
		if err != nil {
			return nil, err
		}
		if n > FileChunkSize {
			return nil, ErrLimitExceeded
		}
		if uint64(n) > uint64(r.Len()) {
			return nil, ErrShortPacket
		}
		buf := make([]byte, n)
		if _, err := r.Read(buf); err != nil {
			return nil, err
		}
		m.FileIndex = idx
		m.Offset = off
		m.Data = buf
	case FileTransferEnd:
		total, err := r.U64()
		if err != nil {
			return nil, err
		}
		m.TotalBytes = total
	case FileTransferCancel:
	default:
		return nil, errors.New("unknown file transfer kind")
	}
	if err := r.Done(); err != nil {
		return nil, err
	}
	return m, nil
}
