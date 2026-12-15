package gui

import (
	"errors"
	"runtime"

	"github.com/egoist/mygo"
	"github.com/lan-mouse/lan-mouse/internal/winservice"
)

// Test seams: GUI tests replace these so they never touch the SCM or UAC.
var (
	winServiceQuery       = winservice.QueryStatus
	winServiceRunElevated = winservice.RunElevatedServiceCommand
)

func winHelperStateLabel(state string) string {
	switch state {
	case "running":
		return tr("Running")
	case "stopped":
		return tr("Stopped")
	case "start-pending":
		return tr("Starting…")
	case "stop-pending":
		return tr("Stopping…")
	case "continue-pending":
		return tr("Resuming…")
	case "pause-pending":
		return tr("Pausing…")
	case "paused":
		return tr("Paused")
	default:
		return state
	}
}

func describeWinHelperStatus(installed bool, state string, err error) (string, bool, bool) {
	if err != nil {
		return tr("Unable to query service: ") + err.Error(), installed, false
	}
	if !installed {
		return tr("Not installed"), false, false
	}
	return tr("Installed") + " · " + winHelperStateLabel(state), true, state == "running"
}

func (a *App) setWinHelperUI(status string, installed, running, busy bool) {
	set := func() {
		a.winHelperStatus.Set(status)
		a.winHelperInstalled.Set(installed)
		a.winHelperRunning.Set(running)
		a.winHelperBusy.Set(busy)
	}
	if mygo.App.IsReady() {
		a.runOnUI(set)
	} else {
		set()
	}
}

// refreshWinHelper updates the service state shown in settings.
func (a *App) refreshWinHelper() {
	if runtime.GOOS != "windows" {
		return
	}
	installed, state, err := winServiceQuery()
	status, inst, running := describeWinHelperStatus(installed, state, err)
	a.setWinHelperUI(status, inst, running, a.winHelperBusy.Peek())
}

func (a *App) refreshWinHelperAsync() {
	if runtime.GOOS != "windows" || a.winHelperBusy.Peek() {
		return
	}
	a.winHelperBusy.Set(true)
	go func() {
		installed, state, err := winServiceQuery()
		status, inst, running := describeWinHelperStatus(installed, state, err)
		a.setWinHelperUI(status, inst, running, false)
	}()
}

func (a *App) runWinHelperAction(action, successMsg string) {
	if runtime.GOOS != "windows" || a.winHelperBusy.Peek() {
		return
	}
	a.winHelperBusy.Set(true)
	a.winHelperStatus.Set(tr("Waiting for administrator permission…"))
	go func() {
		runErr := winServiceRunElevated(action)
		installed, state, queryErr := winServiceQuery()
		status, inst, running := describeWinHelperStatus(installed, state, queryErr)
		finish := func() {
			a.winHelperStatus.Set(status)
			a.winHelperInstalled.Set(inst)
			a.winHelperRunning.Set(running)
			a.winHelperBusy.Set(false)
			switch {
			case errors.Is(runErr, winservice.ErrElevationCancelled):
				a.notice.Set(tr("Administrator permission is required."))
			case runErr != nil:
				a.notice.Set(tr("Operation failed: ") + runErr.Error())
			default:
				a.notice.Set(successMsg)
			}
		}
		if mygo.App.IsReady() {
			a.runOnUI(finish)
		} else {
			finish()
		}
	}()
}

func (a *App) installWinHelper() {
	a.runWinHelperAction("install", tr("Lock screen input service installed and started."))
}

func (a *App) startWinHelper() {
	a.runWinHelperAction("start", tr("Lock screen input service started."))
}

func (a *App) uninstallWinHelper() {
	a.runWinHelperAction("uninstall", tr("Lock screen input service uninstalled."))
}
