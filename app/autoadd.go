package app

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"

	"github.com/lan-mouse/lan-mouse/internal/config"
	"github.com/lan-mouse/lan-mouse/internal/layout"
	"github.com/lan-mouse/lan-mouse/internal/logging"
	"github.com/lan-mouse/lan-mouse/serverconfig"
)

// autoAddClient registers a newly connected client computer, places it in the
// monitor layout when it has no entry yet, persists both settings and the
// server configuration, and hot-updates a running server through update.
func autoAddClient(m *config.Manager, localShape image.Rectangle, name string, shape image.Rectangle, log *logging.Logger, update func(*serverconfig.Config)) error {
	name = strings.TrimSpace(name)
	if name == "" || !serverconfig.ValidName(name) {
		return fmt.Errorf("invalid computer name %q", name)
	}
	v := m.Values
	localName := strings.TrimSpace(v.GetDefaulted(config.KeyCoreComputerName))
	monitors := v.EnsureMonitors(localName, localShape)

	w, h := shape.Dx(), shape.Dy()
	if w <= 0 || h <= 0 {
		w, h = 1920, 1080
	}
	idx := -1
	for i := range monitors {
		if strings.EqualFold(monitors[i].Name, name) {
			idx = i
			break
		}
	}
	if idx >= 0 {
		if monitors[idx].W == w && monitors[idx].H == h {
			// Nothing about the geometry changed; still make sure the name and
			// computer entry exist.
			monitors[idx].Name = name
		} else {
			monitors[idx].Name = name
			monitors[idx].W, monitors[idx].H = w, h
		}
	} else {
		x, y := 0, 0
		if len(monitors) > 0 {
			rightIdx := 0
			for i := 1; i < len(monitors); i++ {
				if monitors[i].X+monitors[i].W > monitors[rightIdx].X+monitors[rightIdx].W {
					rightIdx = i
				}
			}
			right := monitors[rightIdx]
			x = right.X + right.W
			y = right.Y
		}
		monitors = append(monitors, layout.Monitor{Name: name, X: x, Y: y, W: w, H: h})
	}
	v.SaveMonitors(monitors)
	v.Set("computer_"+name+"/name", name)
	if err := m.Save(); err != nil {
		return err
	}

	path := m.EffectiveServerConfigPath()
	cfg, err := serverconfig.Load(path)
	if err != nil {
		if !os.IsNotExist(err) {
			if log != nil {
				log.Warn("could not parse server config for auto-add", "path", path, "error", err)
			}
			return err
		}
		cfg = serverconfig.New()
	}
	for _, mon := range monitors {
		if mon.Name != "" && !cfg.IsComputer(mon.Name) {
			_ = cfg.AddComputer(mon.Name)
		}
	}
	if localName != "" && !cfg.IsComputer(localName) {
		_ = cfg.AddComputer(localName)
	}
	if !cfg.IsComputer(name) {
		_ = cfg.AddComputer(name)
	}
	cfg.Links = layout.MonitorsToLinks(monitors)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := cfg.Save(path); err != nil {
		return err
	}
	if update != nil {
		update(cfg)
	}
	if log != nil {
		log.Info("client auto-added to layout", "name", name, "width", w, "height", h)
	}
	return nil
}
