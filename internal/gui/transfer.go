package gui

import (
	"fmt"
	"math"
	"path/filepath"
	"strings"

	"github.com/Gonglja/LanMouse/internal/filetransfer"
)

func formatBytes(n uint64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	units := []string{"KB", "MB", "GB", "TB"}
	v := float64(n)
	i := -1
	for v >= unit && i < len(units)-1 {
		v /= unit
		i++
	}
	return fmt.Sprintf("%.1f %s", v, units[i])
}

func formatRate(bytesPerSec uint64) string {
	return formatBytes(bytesPerSec) + "/s"
}

func transferPercent(p filetransfer.Progress) float64 {
	if p.Total == 0 {
		if p.State == filetransfer.TransferDone {
			return 1
		}
		return 0
	}
	v := float64(p.Done) / float64(p.Total)
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func transferDirectionLabel(p filetransfer.Progress) string {
	if p.Direction == filetransfer.DirectionSend {
		return fmt.Sprintf(tr("Sending to %s"), p.Peer)
	}
	return fmt.Sprintf(tr("Receiving from %s"), p.Peer)
}

func transferDetailLabel(p filetransfer.Progress) string {
	switch p.State {
	case filetransfer.TransferDone:
		return tr("Transfer completed")
	case filetransfer.TransferCanceled:
		return tr("Transfer canceled")
	case filetransfer.TransferFailed:
		if p.Error != "" {
			return tr("Transfer failed") + ": " + p.Error
		}
		return tr("Transfer failed")
	}
	percent := int(math.Round(transferPercent(p) * 100))
	return fmt.Sprintf("%d%% · %s / %s · %s", percent, formatBytes(p.Done), formatBytes(p.Total), formatRate(p.BytesPerSec))
}

func receivedFileNames(files []string) string {
	names := make([]string, 0, len(files))
	for _, f := range files {
		if f == "" {
			continue
		}
		names = append(names, filepath.Base(f))
	}
	return strings.Join(names, ", ")
}
