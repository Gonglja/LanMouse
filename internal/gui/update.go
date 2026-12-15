package gui

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/lan-mouse/lan-mouse/internal/config"
	"github.com/lan-mouse/lan-mouse/internal/updater"
	"github.com/lan-mouse/lan-mouse/internal/version"
)

const (
	updateModeAuto   = "auto"
	updateModeManual = "manual"
	updateModeOff    = "off"
)

func normalizeUpdateMode(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case updateModeOff:
		return updateModeOff
	case updateModeManual:
		return updateModeManual
	default:
		return updateModeAuto
	}
}

func updateModeName(v string) string {
	switch normalizeUpdateMode(v) {
	case updateModeOff:
		return tr("Disabled")
	case updateModeManual:
		return tr("Manual only")
	default:
		return tr("Automatic (daily)")
	}
}

// updateLoop triggers the daily automatic update check while the app runs.
func (a *App) updateLoop() {
	go func() {
		a.maybeAutoCheck()
	}()
	t := time.NewTicker(time.Hour)
	defer t.Stop()
	for {
		select {
		case <-a.done:
			return
		case <-a.updateWake:
			a.maybeAutoCheck()
		case <-t.C:
			a.maybeAutoCheck()
		}
	}
}

// wakeUpdateLoop asks the loop to re-evaluate the automatic check schedule.
func (a *App) wakeUpdateLoop() {
	if a.updateWake == nil {
		return
	}
	select {
	case a.updateWake <- struct{}{}:
	default:
	}
}

func (a *App) maybeAutoCheck() {
	if a.updateMode == nil || a.updateMode.Peek() != updateModeAuto {
		return
	}
	a.updateMu.Lock()
	last := a.updateLastCheck
	busy := a.updateBusy
	a.updateMu.Unlock()
	if busy || !updater.Due(last, time.Now()) {
		return
	}
	go a.runUpdateCheck(false)
}

// manualUpdateCheck is triggered by the "Check now" button.
func (a *App) manualUpdateCheck() {
	if normalizeUpdateMode(a.updateMode.Peek()) == updateModeOff {
		return
	}
	go a.runUpdateCheck(true)
}

// installAvailableUpdate downloads and applies the currently known release.
func (a *App) installAvailableUpdate() {
	a.updateMu.Lock()
	rel := a.updateRelease
	busy := a.updateBusy
	a.updateMu.Unlock()
	if rel == nil || busy {
		return
	}
	go a.installUpdate(rel)
}

func (a *App) setUpdateUI(status string, busy, canInstall bool) {
	set := func() {
		a.updateStatus.Set(status)
		a.updateBusySignal.Set(busy)
		a.updateCanInstall.Set(canInstall)
	}
	if mygo.App.IsReady() {
		a.runOnUI(set)
	} else {
		set()
	}
}

func (a *App) runUpdateCheck(manual bool) {
	a.updateMu.Lock()
	if a.updateBusy {
		a.updateMu.Unlock()
		return
	}
	a.updateBusy = true
	a.updateMu.Unlock()
	a.setUpdateUI(tr("Checking for updates…"), true, false)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	rel, available, err := updater.Check(ctx, version.Version, a.updateOptions)
	now := time.Now()
	a.recordUpdateCheck(now)

	a.updateMu.Lock()
	a.updateBusy = false
	if err != nil {
		a.updateMu.Unlock()
		a.log.Warn("update check failed", "error", err)
		a.setUpdateUI(tr("Update check failed: ")+err.Error(), false, false)
		return
	}
	if !available {
		a.updateRelease = nil
		a.updateMu.Unlock()
		a.setUpdateUI(fmt.Sprintf(tr("You are running the latest version (v%s)."), version.Version), false, false)
		return
	}
	a.updateRelease = rel
	a.updateMu.Unlock()
	a.log.Info("update available", "version", rel.Version, "current", version.Version)
	a.setUpdateUI(fmt.Sprintf(tr("Version %s is available."), rel.Version), false, true)
	a.promptUpdate(rel, manual)
}

// promptUpdate asks the user whether to install a newly discovered release.
// Hidden windows (tray-only autostart) just keep the status text.
func (a *App) promptUpdate(rel *updater.Release, manual bool) {
	if !mygo.App.IsReady() || a.currentWindow() == nil {
		return
	}
	detail := strings.TrimSpace(rel.Notes)
	if len(detail) > 1500 {
		detail = detail[:1500] + "…"
	}
	if detail == "" {
		detail = tr("A new version is ready to download.")
	}
	res, err := mygo.Dialog.Message(mygo.MessageOptions{
		Type:          mygo.MessageQuestion,
		Title:         tr("Update available"),
		Message:       fmt.Sprintf(tr("Lan Mouse %s is available (current %s)."), rel.Version, version.Version),
		Detail:        detail,
		Buttons:       []string{tr("Later"), tr("Install now")},
		DefaultButton: 1, CancelButton: 0,
	})
	if err != nil {
		return
	}
	if res.Button == 1 {
		go a.installUpdate(rel)
	}
}

func (a *App) installUpdate(rel *updater.Release) {
	a.updateMu.Lock()
	if a.updateBusy || rel == nil {
		a.updateMu.Unlock()
		return
	}
	a.updateBusy = true
	a.updateMu.Unlock()
	a.setUpdateUI(tr("Downloading update…"), true, false)

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	staging, err := updater.Download(ctx, rel, a.manager.SettingsPath(), a.updateOptions)
	if err != nil {
		a.finishUpdateError(err)
		return
	}
	installDir, err := updater.InstallDir()
	if err != nil {
		a.finishUpdateError(err)
		return
	}
	if err := updater.LaunchHelper(staging, installDir, os.Getpid()); err != nil {
		a.finishUpdateError(err)
		return
	}
	a.log.Info("update helper launched", "version", rel.Version, "staging", staging)
	a.setUpdateUI(tr("Restarting to apply update…"), true, false)
	if mygo.App.IsReady() {
		mygo.App.Quit()
	}
}

func (a *App) finishUpdateError(err error) {
	a.updateMu.Lock()
	a.updateBusy = false
	a.updateMu.Unlock()
	a.log.Error("update failed", "error", err)
	a.setUpdateUI(tr("Update failed: ")+err.Error(), false, false)
}

// recordUpdateCheck persists the last check time.
func (a *App) recordUpdateCheck(now time.Time) {
	a.updateMu.Lock()
	a.updateLastCheck = now
	a.updateMu.Unlock()
	a.manager.Values.Set(config.KeyCoreUpdateLastCheck, now.UTC().Format(time.RFC3339))
	if err := a.manager.Save(); err != nil {
		a.log.Warn("could not persist update check time", "error", err)
	}
}

func formatLastCheck(t time.Time) string {
	if t.IsZero() {
		return tr("Never checked for updates.")
	}
	return fmt.Sprintf(tr("Last checked: %s"), t.Local().Format("2006-01-02 15:04"))
}

func parseLastCheck(s string) time.Time {
	t, err := time.Parse(time.RFC3339, strings.TrimSpace(s))
	if err != nil {
		return time.Time{}
	}
	return t
}
