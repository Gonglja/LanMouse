// Package gui implements the Lan Mouse desktop application with github.com/egoist/mygo.
package gui

import (
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Gonglja/LanMouse/app"
	"github.com/Gonglja/LanMouse/internal/autostart"
	"github.com/Gonglja/LanMouse/internal/config"
	"github.com/Gonglja/LanMouse/internal/filetransfer"
	"github.com/Gonglja/LanMouse/internal/layout"
	"github.com/Gonglja/LanMouse/internal/logging"
	"github.com/Gonglja/LanMouse/internal/protocol"
	"github.com/Gonglja/LanMouse/internal/secure"
	"github.com/Gonglja/LanMouse/internal/updater"
	"github.com/Gonglja/LanMouse/internal/version"
	dc "github.com/Gonglja/LanMouse/serverconfig"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const (
	maxGridCols  = 8
	maxGridRows  = 6
	maxGridCells = maxGridCols * maxGridRows
)

type gridCell struct {
	Computer *ui.Signal[string]
	Over     *ui.Signal[bool]
}

type snapshot struct {
	running      bool
	coreActive   bool
	status       string
	detail       string
	localIPs     string
	hostname     string
	connectAddr  string
	listenAddr   string
	listenMode   string
	clients      string
	connected    []string
	serverOnline bool
	active       string
	logs         []logging.Entry
	transfers    []filetransfer.Progress
	received     []filetransfer.ReceivedFile
}

// App is the MyGo application state and the in-process Lan Mouse core controller.
type App struct {
	settingsFile string
	manager      *config.Manager
	logBuf       *logging.Buffer
	log          *logging.Logger
	logPath      string
	// allLogEntries is the latest snapshot of the log buffer before the
	// logs page level filter; both are owned by the UI thread.
	allLogEntries []logging.Entry
	logList       *ui.ListElement[logging.Entry, uint64]

	mu       sync.Mutex
	core     *app.Core
	runMode  string
	win      *mygo.Window
	tray     *mygo.Tray
	quitting bool
	// Desktop floating device list window state (guarded by ballMu).
	ballMu     sync.Mutex
	ballWin    *mygo.Window
	ballMsg    *ui.Signal[string]
	ballState  floatingBallState
	ballOrder  []string
	ballSel    map[string]bool
	ballSelRev *ui.Signal[int]
	// Auto-save state: fingerprints of the settings and layout pages as
	// they were last persisted, the state whose save failed last (so a bad
	// value is not retried on every poll), and how long changes have been
	// pending. The fingerprints are read by the poll loop and updated from
	// the UI thread, so saveMu guards them.
	saveMu           sync.Mutex
	savedSettingsFP  string
	savedLayoutFP    string
	failedSettingsFP string
	failedLayoutFP   string
	settle           int
	awake            func()
	keepAwake        func()
	done             chan struct{}
	doneOnce         sync.Once
	busy             atomic.Bool

	snapMu sync.Mutex
	snap   snapshot

	// Native UI state (created on the main goroutine and owned by the UI).
	lang               *ui.Signal[string]
	langRev            *ui.Signal[int]
	page               *ui.Signal[string]
	overviewMoreOpen   *ui.Signal[bool]
	role               *ui.Signal[string]
	mode               *ui.Signal[string]
	computerName       *ui.Signal[string]
	interfaceAddr      *ui.Signal[string]
	port               *ui.Signal[string]
	remoteHost         *ui.Signal[string]
	retryInterval      *ui.Signal[string]
	heartbeat          *ui.Signal[string]
	protocolName       *ui.Signal[string]
	logLevel           *ui.Signal[string]
	certPath           *ui.Signal[string]
	keySize            *ui.Signal[string]
	clipboardSize      *ui.Signal[string]
	fileTransferLimit  *ui.Signal[string]
	switchDelay        *ui.Signal[string]
	doubleTap          *ui.Signal[string]
	xScale             *ui.Signal[string]
	yScale             *ui.Signal[string]
	gridWidth          *ui.Signal[string]
	gridHeight         *ui.Signal[string]
	enterCommand       *ui.Signal[string]
	exitCommand        *ui.Signal[string]
	tlsEnabled         *ui.Signal[bool]
	quicEnabled        *ui.Signal[bool]
	checkPeers         *ui.Signal[bool]
	clipboardOn        *ui.Signal[bool]
	floatingBall       *ui.Signal[bool]
	serverOnline       *ui.Signal[bool]
	receiveMode        *ui.Signal[string]
	receiveDir         *ui.Signal[string]
	relativeMoves      *ui.Signal[bool]
	enableDelay        *ui.Signal[bool]
	enableDoubleTap    *ui.Signal[bool]
	defaultLock        *ui.Signal[bool]
	disableLock        *ui.Signal[bool]
	enableEnter        *ui.Signal[bool]
	enableExit         *ui.Signal[bool]
	languageSync       *ui.Signal[bool]
	invertX            *ui.Signal[bool]
	invertY            *ui.Signal[bool]
	preventSleep       *ui.Signal[bool]
	autoStart          *ui.Signal[bool]
	winHelperStatus    *ui.Signal[string]
	winHelperInstalled *ui.Signal[bool]
	winHelperRunning   *ui.Signal[bool]
	winHelperBusy      *ui.Signal[bool]
	updateMode         *ui.Signal[string]
	uiThemeMode        *ui.Signal[string]
	uiAccent           *ui.Signal[string]
	updateStatus       *ui.Signal[string]
	updateBusySignal   *ui.Signal[bool]
	updateCanInstall   *ui.Signal[bool]
	heartbeatOn        *ui.Signal[bool]
	win32Foreground    *ui.Signal[bool]

	running           *ui.Signal[bool]
	coreActive        *ui.Signal[bool]
	status            *ui.Signal[string]
	statusDetail      *ui.Signal[string]
	clientsText       *ui.Signal[string]
	activeText        *ui.Signal[string]
	localIPsText      *ui.Signal[string]
	hostnameText      *ui.Signal[string]
	connectAddr       *ui.Signal[string]
	listenAddrText    *ui.Signal[string]
	listenModeText    *ui.Signal[string]
	logEntries        *ui.Signal[[]logging.Entry]
	logFilter         *ui.Signal[string]
	transfers         *ui.Signal[[]filetransfer.Progress]
	activeTransfers   *ui.Signal[[]filetransfer.Progress]
	receivedFiles     *ui.Signal[[]filetransfer.ReceivedFile]
	connectedClients  *ui.Signal[[]string]
	notice            *ui.Signal[string]
	fingerprint       *ui.Signal[string]
	certArt           *ui.Signal[string]
	trustedText       *ui.Signal[string]
	serverConfigPath  *ui.Signal[string]
	serverConfig      *ui.Signal[string]
	hotkeyRows        *ui.Signal[[]hotkeyRow]
	hotkeyEditing     *ui.Signal[int]
	hotkeyCondition   *ui.Signal[string]
	hotkeyTriggerKind *ui.Signal[string]
	hotkeyMouseButton *ui.Signal[string]
	hotkeyRecorder    *ui.Signal[ui.KeyShortcut]
	hotkeyActions     *ui.Signal[string]
	hotkeyActionKind  *ui.Signal[string]
	hotkeyActionParam *ui.Signal[string]
	hotkeyRelease     *ui.Signal[string]
	hotkeyRuleEnabled *ui.Signal[bool]
	hotkeyApplied     *ui.Signal[string]
	computers         *ui.Signal[[]string]
	computerOptions   *ui.Signal[[]string]
	newComputer       *ui.Signal[string]
	gridCols          *ui.Signal[int]
	gridRows          *ui.Signal[int]
	gridCellCount     *ui.Signal[int]
	gridCells         []*gridCell
	monitors          *ui.Signal[[]layout.Monitor]
	layoutZoom        *ui.Signal[float32]
	lastClients       string
	canvasEl          ui.Element
	canvasMinX        int
	canvasMinY        int
	canvasScale       float32

	updateMu        sync.Mutex
	updateBusy      bool
	updateRelease   *updater.Release
	updateLastCheck time.Time
	updateOptions   updater.Options
	updateWake      chan struct{}
	// logWake coalesces log writes into an immediate UI refresh, so new
	// lines show up and scroll into view without waiting for the poll tick.
	logWake chan struct{}
}

// New opens the settings and builds the native UI state.
func New(settingsFile string) (*App, error) {
	m, err := config.Open(settingsFile)
	if err != nil {
		return nil, err
	}
	if err := m.EnsureLayoutConfig(); err != nil {
		return nil, err
	}
	m.Values.EnsureInternalGrid()
	a := &App{
		settingsFile: settingsFile,
		manager:      m,
		logBuf:       logging.NewBuffer(2500),
		done:         make(chan struct{}),
		logWake:      make(chan struct{}, 1),
	}
	a.logBuf.SetOnWrite(a.wakeLogRefresh)
	level := m.Values.GetDefaulted(config.KeyLogLevel)
	a.logPath = m.Values.Get(config.KeyLogFile)
	if a.logPath == "" && m.Values.BoolDefaulted(config.KeyLogToFile) {
		a.logPath = filepath.Join(m.SettingsPath(), "lan-mouse.log")
	}
	a.log = logging.NewWithBuffer(level, a.logPath, a.logBuf)
	setUILang(mygo.App.Locale())
	a.updateWake = make(chan struct{}, 1)
	a.initSignals()
	a.loadSignals()
	// Baseline fingerprints: the state just loaded from disk counts as
	// saved, so auto-save only reacts to edits made from here on.
	a.savedSettingsFP = a.settingsFingerprint()
	a.savedLayoutFP = a.layoutFingerprint()
	a.role.Set(normalizeMode(a.mode.Peek()))
	a.rebuildComputers()
	a.reloadServerConfig()
	a.refreshSecurity()
	a.snap = a.computeSnapshot()
	a.status.Set(a.snap.status)
	a.statusDetail.Set(a.snap.detail)
	a.clientsText.Set(a.snap.clients)
	a.activeText.Set(a.snap.active)
	a.localIPsText.Set(a.snap.localIPs)
	a.hostnameText.Set(a.snap.hostname)
	a.connectAddr.Set(a.snap.connectAddr)
	a.listenAddrText.Set(a.snap.listenAddr)
	a.listenModeText.Set(a.snap.listenMode)
	a.allLogEntries = a.snap.logs
	a.setLogEntries()
	a.running.Set(a.snap.running)
	a.coreActive.Set(a.snap.coreActive)
	a.refreshWinHelper()
	return a, nil
}

func (a *App) initSignals() {
	a.page = ui.NewSignal("overview")
	a.overviewMoreOpen = ui.NewSignal(false)
	a.role = ui.NewSignal("server")
	a.lang = ui.NewSignal(normalizeLang(mygo.App.Locale()))
	a.langRev = ui.NewSignal(0)
	a.mode = ui.NewSignal("server")
	a.computerName = ui.NewSignal("")
	a.interfaceAddr = ui.NewSignal("")
	a.port = ui.NewSignal("24800")
	a.remoteHost = ui.NewSignal("")
	a.retryInterval = ui.NewSignal("1000")
	a.heartbeat = ui.NewSignal("5000")
	a.protocolName = ui.NewSignal("barrier")
	a.logLevel = ui.NewSignal("info")
	a.certPath = ui.NewSignal("")
	a.keySize = ui.NewSignal("2048")
	a.clipboardSize = ui.NewSignal("100")
	a.fileTransferLimit = ui.NewSignal("16384")
	a.switchDelay = ui.NewSignal("250")
	a.doubleTap = ui.NewSignal("250")
	a.xScale = ui.NewSignal("1")
	a.yScale = ui.NewSignal("1")
	a.gridWidth = ui.NewSignal("5")
	a.gridHeight = ui.NewSignal("3")
	a.enterCommand = ui.NewSignal("")
	a.exitCommand = ui.NewSignal("")
	a.tlsEnabled = ui.NewSignal(true)
	a.quicEnabled = ui.NewSignal(true)
	a.checkPeers = ui.NewSignal(true)
	a.clipboardOn = ui.NewSignal(true)
	a.floatingBall = ui.NewSignal(true)
	a.serverOnline = ui.NewSignal(false)
	a.receiveMode = ui.NewSignal(filetransfer.ReceiveModeInbox)
	a.receiveDir = ui.NewSignal("")
	a.ballMsg = ui.NewSignal("")
	a.ballSel = map[string]bool{}
	a.ballSelRev = ui.NewSignal(0)
	a.relativeMoves = ui.NewSignal(false)
	a.enableDelay = ui.NewSignal(false)
	a.enableDoubleTap = ui.NewSignal(false)
	a.defaultLock = ui.NewSignal(false)
	a.disableLock = ui.NewSignal(false)
	a.enableEnter = ui.NewSignal(false)
	a.enableExit = ui.NewSignal(false)
	a.languageSync = ui.NewSignal(true)
	a.invertX = ui.NewSignal(false)
	a.invertY = ui.NewSignal(false)
	a.preventSleep = ui.NewSignal(false)
	a.autoStart = ui.NewSignal(false)
	a.winHelperStatus = ui.NewSignal(tr("Checking…"))
	a.winHelperInstalled = ui.NewSignal(false)
	a.winHelperRunning = ui.NewSignal(false)
	a.winHelperBusy = ui.NewSignal(false)
	a.updateMode = ui.NewSignal(updateModeAuto)
	a.uiThemeMode = ui.NewSignal("system")
	a.uiAccent = ui.NewSignal("indigo")
	a.updateStatus = ui.NewSignal(tr("Never checked for updates."))
	a.updateBusySignal = ui.NewSignal(false)
	a.updateCanInstall = ui.NewSignal(false)
	a.heartbeatOn = ui.NewSignal(true)
	a.win32Foreground = ui.NewSignal(true)

	a.status = ui.NewSignal(tr("Stopped"))
	a.statusDetail = ui.NewSignal(tr("Core is not running."))
	a.clientsText = ui.NewSignal(tr("No clients connected."))
	a.activeText = ui.NewSignal("")
	a.localIPsText = ui.NewSignal("")
	a.hostnameText = ui.NewSignal("")
	a.connectAddr = ui.NewSignal("")
	a.listenAddrText = ui.NewSignal("")
	a.listenModeText = ui.NewSignal("")
	a.logEntries = ui.NewSignalFunc([]logging.Entry(nil), nil)
	a.logFilter = ui.NewSignal("all")
	a.transfers = ui.NewSignalFunc([]filetransfer.Progress(nil), nil)
	a.activeTransfers = ui.NewSignalFunc([]filetransfer.Progress(nil), nil)
	a.receivedFiles = ui.NewSignalFunc([]filetransfer.ReceivedFile(nil), nil)
	a.connectedClients = ui.NewSignalFunc([]string(nil), nil)
	a.notice = ui.NewSignal("")
	a.fingerprint = ui.NewSignal("")
	a.certArt = ui.NewSignal("")
	a.trustedText = ui.NewSignal("")
	a.serverConfigPath = ui.NewSignal("")
	a.running = ui.NewSignal(false)
	a.coreActive = ui.NewSignal(false)
	a.serverConfig = ui.NewSignal("")
	a.hotkeyRows = ui.NewSignalFunc([]hotkeyRow(nil), nil)
	a.hotkeyEditing = ui.NewSignal(-1)
	a.hotkeyCondition = ui.NewSignal("keystroke(Control+Alt+F9)")
	a.hotkeyTriggerKind = ui.NewSignal("keyboard")
	a.hotkeyMouseButton = ui.NewSignal("middle")
	a.hotkeyRecorder = ui.NewSignal(ui.KeyShortcut{})
	a.hotkeyActions = ui.NewSignal("toggleCursor()")
	a.hotkeyActionKind = ui.NewSignal("switchToScreen")
	a.hotkeyActionParam = ui.NewSignal("")
	a.hotkeyRelease = ui.NewSignal("")
	a.hotkeyRuleEnabled = ui.NewSignal(true)
	a.hotkeyApplied = ui.NewSignal("")
	a.computers = ui.NewSignalFunc([]string(nil), nil)
	a.computerOptions = ui.NewSignalFunc([]string{""}, nil)
	a.newComputer = ui.NewSignal("")
	a.gridCols = ui.NewSignal(5)
	a.gridRows = ui.NewSignal(3)
	a.gridCellCount = ui.NewSignal(15)
	a.gridCells = make([]*gridCell, maxGridCells)
	for i := range a.gridCells {
		a.gridCells[i] = &gridCell{Computer: ui.NewSignal(""), Over: ui.NewSignal(false)}
	}
	a.monitors = ui.NewSignalFunc([]layout.Monitor(nil), nil)
	a.layoutZoom = ui.NewSignal(float32(1))
}

// setRole switches the role view and configured role. A running core keeps
// running in the mode it was started with, so browsing the other role's
// settings does not drop live connections.
func (a *App) setRole(role string) {
	role = normalizeMode(role)
	if a.role != nil && a.role.Peek() == role {
		return
	}
	a.role.Set(role)
	a.mode.Set(role)
	a.page.Set("overview")
	a.notice.Set("")
	a.refreshSecurity()
	// Refresh the snapshot immediately so the overview and top bar show the
	// newly selected role's state without waiting for the poll tick.
	a.refreshSnapshot()
	a.snapMu.Lock()
	snap := a.snap
	a.snapMu.Unlock()
	a.applySnapshot(snap)
}

func (a *App) isServer() bool { return a.role != nil && a.role.Peek() == "server" }
func (a *App) isClient() bool { return a.role != nil && a.role.Peek() == "client" }

func normalizeMode(s string) string {
	if strings.EqualFold(strings.TrimSpace(s), "client") {
		return "client"
	}
	return "server"
}

func boolString(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

func (a *App) loadSignals() {
	v := a.manager.Values
	a.mode.Set(normalizeMode(v.GetDefaulted(config.KeyCoreMode)))
	a.computerName.Set(v.GetDefaulted(config.KeyCoreComputerName))
	a.interfaceAddr.Set(v.Get(config.KeyCoreInterface))
	a.port.Set(v.GetDefaulted(config.KeyCorePort))
	a.remoteHost.Set(v.GetDefaulted(config.KeyClientRemoteHost))
	a.retryInterval.Set(v.GetDefaulted(config.KeyClientDynamicRetry))
	if a.retryInterval.Peek() == "" {
		a.retryInterval.Set("1000")
	}
	a.heartbeat.Set(v.GetDefaulted(config.KeyServerHeartbeat))
	a.protocolName.Set(strings.ToLower(v.GetDefaulted(config.KeyServerProtocol)))
	if a.protocolName.Peek() == "" {
		a.protocolName.Set("barrier")
	}
	a.logLevel.Set(v.GetDefaulted(config.KeyLogLevel))
	cp := v.GetDefaulted(config.KeySecurityCertificate)
	if cp == "" {
		cp = a.manager.CertificatePath()
	}
	a.certPath.Set(cp)
	a.keySize.Set(v.GetDefaulted(config.KeySecurityKeySize))
	a.clipboardSize.Set(v.GetDefaulted(config.KeyServerClipboardSize))
	a.fileTransferLimit.Set(v.GetDefaulted(config.KeyFileTransferLimit))
	a.switchDelay.Set(v.GetDefaulted(config.KeyServerSwitchDelay))
	a.doubleTap.Set(v.GetDefaulted(config.KeyServerSwitchDoubleTap))
	a.xScale.Set(strconv.FormatFloat(v.FloatDefaulted(config.KeyClientXScrollScale), 'f', -1, 64))
	a.yScale.Set(strconv.FormatFloat(v.FloatDefaulted(config.KeyClientYScrollScale), 'f', -1, 64))
	a.gridWidth.Set(v.GetDefaulted(config.KeyServerGridWidth))
	a.gridHeight.Set(v.GetDefaulted(config.KeyServerGridHeight))
	a.enterCommand.Set(v.GetDefaulted(config.KeyCoreEnterCommand))
	a.exitCommand.Set(v.GetDefaulted(config.KeyCoreExitCommand))
	a.tlsEnabled.Set(v.BoolDefaulted(config.KeySecurityTLS))
	a.quicEnabled.Set(v.BoolDefaulted(config.KeyCoreQuic))
	a.checkPeers.Set(v.BoolDefaulted(config.KeySecurityCheckPeers))
	a.clipboardOn.Set(v.BoolDefaulted(config.KeyServerEnableClipboard))
	a.floatingBall.Set(v.BoolDefaulted(config.KeyCoreFloatingBall))
	a.ballMu.Lock()
	a.ballOrder = strings.Split(strings.Trim(v.Get(config.KeyCoreBallDeviceOrder), ","), ",")
	if len(a.ballOrder) == 1 && a.ballOrder[0] == "" {
		a.ballOrder = nil
	}
	a.ballMu.Unlock()
	a.receiveMode.Set(filetransfer.NormalizeReceiveMode(v.Get(config.KeyFileTransferReceiveMode)))
	a.receiveDir.Set(v.Get(config.KeyFileTransferReceiveDir))
	a.relativeMoves.Set(v.BoolDefaulted(config.KeyServerRelativeMouse))
	a.enableDelay.Set(v.BoolDefaulted(config.KeyServerEnableSwitchDelay))
	a.enableDoubleTap.Set(v.BoolDefaulted(config.KeyServerEnableSwitchDoubleTap))
	a.defaultLock.Set(v.BoolDefaulted(config.KeyServerDefaultLock))
	a.disableLock.Set(v.BoolDefaulted(config.KeyServerDisableLock))
	a.enableEnter.Set(v.BoolDefaulted(config.KeyCoreEnableEnterCommand))
	a.enableExit.Set(v.BoolDefaulted(config.KeyCoreEnableExitCommand))
	a.languageSync.Set(v.BoolDefaulted(config.KeyClientLanguageSync))
	a.invertX.Set(v.BoolDefaulted(config.KeyClientInvertXScroll))
	a.invertY.Set(v.BoolDefaulted(config.KeyClientInvertYScroll))
	a.preventSleep.Set(v.BoolDefaulted(config.KeyCorePreventSleep))
	a.autoStart.Set(v.Bool(config.KeyCoreAutoStart, false))
	a.updateMode.Set(normalizeUpdateMode(v.GetDefaulted(config.KeyCoreUpdateMode)))
	a.uiThemeMode.Set(normalizeThemeMode(v.GetDefaulted(config.KeyCoreUITheme)))
	a.uiAccent.Set(normalizeAccent(v.Get(config.KeyCoreUIAccent)))
	if raw := strings.TrimSpace(v.Get(config.KeyCoreUILanguage)); raw != "" {
		loc := normalizeLang(raw)
		a.lang.Set(loc)
		setUILang(loc)
	}
	a.updateLastCheck = parseLastCheck(v.Get(config.KeyCoreUpdateLastCheck))
	a.updateStatus.Set(formatLastCheck(a.updateLastCheck))
	a.heartbeatOn.Set(v.BoolDefaulted(config.KeyServerEnableHeartbeat))
	a.win32Foreground.Set(v.BoolDefaulted(config.KeyServerWin32KeepForeground))

	cells, w, h := v.ReadInternalGrid()
	if w < 1 {
		w = 1
	}
	if w > maxGridCols {
		w = maxGridCols
	}
	if h < 1 {
		h = 1
	}
	if h > maxGridRows {
		h = maxGridRows
	}
	a.gridCols.Set(w)
	a.gridRows.Set(h)
	a.gridCellCount.Set(w * h)
	for i := range a.gridCells {
		name := ""
		if i < len(cells) {
			name = cells[i].Name
		}
		a.gridCells[i].Computer.Set(name)
	}
	mons := v.EnsureMonitors(v.GetDefaulted(config.KeyCoreComputerName), image.Rectangle{})
	a.monitors.Set(cloneMonitors(mons))
}

func (a *App) rebuildComputers() {
	set := map[string]bool{}
	for _, n := range a.manager.Values.KnownComputers() {
		if n != "" {
			set[n] = true
		}
	}
	if n := strings.TrimSpace(a.computerName.Peek()); n != "" {
		set[n] = true
	}
	for i := 0; i < a.gridCellCount.Peek() && i < len(a.gridCells); i++ {
		if n := strings.TrimSpace(a.gridCells[i].Computer.Peek()); n != "" {
			set[n] = true
		}
	}
	if a.monitors != nil {
		for _, m := range a.monitors.Peek() {
			if n := strings.TrimSpace(m.Name); n != "" {
				set[n] = true
			}
		}
	}
	names := make([]string, 0, len(set))
	for n := range set {
		names = append(names, n)
	}
	sort.Strings(names)
	a.computers.Set(names)
	opts := append([]string{""}, names...)
	a.computerOptions.Set(opts)
}

func reflectComputerNames(a *App) []string {
	v := a.manager.Values
	for i := 1; i <= a.gridCellCount.Peek() && i <= len(a.gridCells); i++ {
		name := strings.TrimSpace(a.gridCells[i-1].Computer.Peek())
		if name != "" {
			v.Set("computer_"+name+"/name", name)
		}
	}
	return v.KnownComputers()
}

// ---- settings and configuration ----

func parseIntField(name, raw string, lo, hi int) (int, error) {
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || n < lo || n > hi {
		return 0, fmt.Errorf(tr("%s must be a whole number between %d and %d"), name, lo, hi)
	}
	return n, nil
}

func parseFloatField(name, raw string, lo, hi float64) (float64, error) {
	n, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	if err != nil || n < lo || n > hi {
		return 0, fmt.Errorf(tr("%s must be a number between %g and %g"), name, lo, hi)
	}
	return n, nil
}

// applySettingsFromSignals validates the native UI fields and persists them.
// It reads signals with Peek, so it is safe from button/menu handlers. The
// role currently being viewed is persisted as the last mode.
func (a *App) applySettingsFromSignals() error {
	return a.applySettingsFromSignalsWithMode(normalizeMode(a.mode.Peek()))
}

// applySettingsFromSignalsWithMode is applySettingsFromSignals with an
// explicit mode to persist, used by auto-save to keep the stored mode when
// the user only switched role tabs to view another page.
func (a *App) applySettingsFromSignalsWithMode(mode string) error {
	v := a.manager.Values
	port, err := parseIntField(tr("Port"), a.port.Peek(), 1, 65535)
	if err != nil {
		return err
	}
	gw, err := parseIntField(tr("Grid width"), a.gridWidth.Peek(), 1, maxGridCols)
	if err != nil {
		return err
	}
	gh, err := parseIntField(tr("Grid height"), a.gridHeight.Peek(), 1, maxGridRows)
	if err != nil {
		return err
	}
	cs, err := parseIntField(tr("Clipboard size"), a.clipboardSize.Peek(), 1, 16384)
	if err != nil {
		return err
	}
	ft, err := parseIntField(tr("File transfer limit MB"), a.fileTransferLimit.Peek(), 1, 16384)
	if err != nil {
		return err
	}
	sd, err := parseIntField(tr("Switch delay"), a.switchDelay.Peek(), 0, 60000)
	if err != nil {
		return err
	}
	dt, err := parseIntField(tr("Double-tap delay"), a.doubleTap.Peek(), 0, 60000)
	if err != nil {
		return err
	}
	ks, err := parseIntField(tr("TLS key size"), a.keySize.Peek(), 1024, 8192)
	if err != nil {
		return err
	}
	xs, err := parseFloatField(tr("Horizontal scroll scale"), a.xScale.Peek(), 0.01, 100)
	if err != nil {
		return err
	}
	ys, err := parseFloatField(tr("Vertical scroll scale"), a.yScale.Peek(), 0.01, 100)
	if err != nil {
		return err
	}
	retry, err := parseIntField(tr("Reconnect interval"), a.retryInterval.Peek(), 100, 600000)
	if err != nil {
		return err
	}
	hb, err := parseIntField(tr("Keep-alive interval"), a.heartbeat.Peek(), 1000, 600000)
	if err != nil {
		return err
	}

	v.Set(config.KeyCoreMode, normalizeMode(mode))
	v.Set(config.KeyCoreComputerName, strings.TrimSpace(a.computerName.Peek()))
	v.Set(config.KeyCoreInterface, strings.TrimSpace(a.interfaceAddr.Peek()))
	v.Set(config.KeyCorePort, strconv.Itoa(port))
	v.Set(config.KeyClientRemoteHost, strings.TrimSpace(a.remoteHost.Peek()))
	v.Set(config.KeyClientDynamicRetry, strconv.Itoa(retry))
	v.Set(config.KeyServerHeartbeat, strconv.Itoa(hb))
	v.Set(config.KeyServerProtocol, strings.ToLower(strings.TrimSpace(a.protocolName.Peek())))
	v.Set(config.KeyLogLevel, strings.ToLower(strings.TrimSpace(a.logLevel.Peek())))
	v.Set(config.KeySecurityCertificate, strings.TrimSpace(a.certPath.Peek()))
	v.Set(config.KeySecurityKeySize, strconv.Itoa(ks))
	v.Set(config.KeyServerClipboardSize, strconv.Itoa(cs))
	v.Set(config.KeyFileTransferLimit, strconv.Itoa(ft))
	v.Set(config.KeyServerSwitchDelay, strconv.Itoa(sd))
	v.Set(config.KeyServerSwitchDoubleTap, strconv.Itoa(dt))
	v.Set(config.KeyServerGridWidth, strconv.Itoa(gw))
	v.Set(config.KeyServerGridHeight, strconv.Itoa(gh))
	v.Set(config.KeyClientXScrollScale, strconv.FormatFloat(xs, 'f', -1, 64))
	v.Set(config.KeyClientYScrollScale, strconv.FormatFloat(ys, 'f', -1, 64))
	v.Set(config.KeyCoreEnterCommand, a.enterCommand.Peek())
	v.Set(config.KeyCoreExitCommand, a.exitCommand.Peek())
	v.Set(config.KeySecurityTLS, boolString(a.tlsEnabled.Peek()))
	v.Set(config.KeyCoreQuic, boolString(a.quicEnabled.Peek()))
	v.Set(config.KeySecurityCheckPeers, boolString(a.checkPeers.Peek()))
	v.Set(config.KeyServerEnableClipboard, boolString(a.clipboardOn.Peek()))
	v.Set(config.KeyCoreFloatingBall, boolString(a.floatingBall.Peek()))
	v.Set(config.KeyFileTransferReceiveMode, filetransfer.NormalizeReceiveMode(a.receiveMode.Peek()))
	v.Set(config.KeyFileTransferReceiveDir, strings.TrimSpace(a.receiveDir.Peek()))
	v.Set(config.KeyServerRelativeMouse, boolString(a.relativeMoves.Peek()))
	v.Set(config.KeyServerEnableSwitchDelay, boolString(a.enableDelay.Peek()))
	v.Set(config.KeyServerEnableSwitchDoubleTap, boolString(a.enableDoubleTap.Peek()))
	v.Set(config.KeyServerDefaultLock, boolString(a.defaultLock.Peek()))
	v.Set(config.KeyServerDisableLock, boolString(a.disableLock.Peek()))
	v.Set(config.KeyCoreEnableEnterCommand, boolString(a.enableEnter.Peek()))
	v.Set(config.KeyCoreEnableExitCommand, boolString(a.enableExit.Peek()))
	v.Set(config.KeyClientLanguageSync, boolString(a.languageSync.Peek()))
	v.Set(config.KeyClientInvertXScroll, boolString(a.invertX.Peek()))
	v.Set(config.KeyClientInvertYScroll, boolString(a.invertY.Peek()))
	v.Set(config.KeyCorePreventSleep, boolString(a.preventSleep.Peek()))
	v.Set(config.KeyCoreAutoStart, boolString(a.autoStart.Peek()))
	v.Set(config.KeyCoreUpdateMode, normalizeUpdateMode(a.updateMode.Peek()))
	v.Set(config.KeyCoreUITheme, normalizeThemeMode(a.uiThemeMode.Peek()))
	v.Set(config.KeyCoreUIAccent, normalizeAccent(a.uiAccent.Peek()))
	v.Set(config.KeyCoreUILanguage, normalizeLang(a.lang.Peek()))
	v.Set(config.KeyServerEnableHeartbeat, boolString(a.heartbeatOn.Peek()))
	v.Set(config.KeyServerWin32KeepForeground, boolString(a.win32Foreground.Peek()))
	if err := a.manager.Save(); err != nil {
		return err
	}
	a.log.SetLevel(v.GetDefaulted(config.KeyLogLevel))
	a.log.Debug("settings saved", "file", a.manager.SettingsPath())
	a.syncFloatingBall()
	a.wakeUpdateLoop()
	return nil
}

func (a *App) syncAutoStart(enable bool) error {
	if enable {
		return autostart.Enable()
	}
	return autostart.Disable()
}

// onAutoStartToggled runs only when the user flips the launch-at-login
// switch. Starting the server/client or saving settings must never touch the
// system login entry.
func (a *App) onAutoStartToggled() {
	enable := a.autoStart.Peek()
	a.manager.Values.Set(config.KeyCoreAutoStart, boolString(enable))
	if err := a.manager.Save(); err != nil {
		a.notice.Set(err.Error())
		a.log.Error("could not save settings", "error", err)
		return
	}
	if err := a.syncAutoStart(enable); err != nil {
		msg := fmt.Sprintf("%s: %v", tr("Could not update launch at login"), err)
		a.notice.Set(msg)
		a.log.Error("could not update launch at login", "error", err)
		return
	}
	a.log.Info("launch at login updated", "enabled", enable)
}

func (a *App) syncLocale(tag string) {
	loc := normalizeLang(tag)
	setUILang(loc)
	if a.lang != nil {
		a.lang.Set(loc)
	}
	if a.langRev != nil {
		a.langRev.Set(a.langRev.Peek() + 1)
	}
}

func (a *App) applyLanguage() {
	tag := normalizeLang(a.lang.Peek())
	setUILang(tag)
	mygo.App.SetLocale(tag)
	a.syncLocale(mygo.App.Locale())
	a.notice.Set(tr("Language changed."))
}

// savePresentationSettings persists the appearance and language choices at
// once, so they survive a restart even if the app closes before the poll
// loop's debounced auto-save runs. It runs on the UI thread.
func (a *App) savePresentationSettings() bool {
	v := a.manager.Values
	v.Set(config.KeyCoreUITheme, normalizeThemeMode(a.uiThemeMode.Peek()))
	v.Set(config.KeyCoreUIAccent, normalizeAccent(a.uiAccent.Peek()))
	v.Set(config.KeyCoreUILanguage, normalizeLang(a.lang.Peek()))
	if err := a.manager.Save(); err != nil {
		a.notice.Set(err.Error())
		a.log.Error("could not save appearance settings", "error", err)
		return false
	}
	return true
}

func (a *App) saveSettings() {
	if err := a.applySettingsFromSignals(); err != nil {
		a.notice.Set(err.Error())
		a.log.Error("could not save settings", "error", err)
		return
	}
	a.log.Info("settings saved", "file", a.manager.SettingsPath())
	a.notice.Set(tr("Settings saved."))
}

// settingsFingerprint summarizes every signal that applySettingsFromSignals
// persists, plus the interface language, so the poll loop can detect user
// edits and save them without an explicit save button. The role tab is left
// out on purpose: switching tabs only changes the view, not the saved mode.
func (a *App) settingsFingerprint() string {
	p := []string{
		a.computerName.Peek(), a.interfaceAddr.Peek(), a.port.Peek(),
		a.remoteHost.Peek(), a.retryInterval.Peek(), a.heartbeat.Peek(),
		a.protocolName.Peek(), a.logLevel.Peek(), a.certPath.Peek(), a.keySize.Peek(),
		a.clipboardSize.Peek(), a.fileTransferLimit.Peek(), a.switchDelay.Peek(),
		a.doubleTap.Peek(), a.gridWidth.Peek(), a.gridHeight.Peek(),
		a.xScale.Peek(), a.yScale.Peek(),
		a.enterCommand.Peek(), a.exitCommand.Peek(),
		boolString(a.tlsEnabled.Peek()), boolString(a.quicEnabled.Peek()),
		boolString(a.checkPeers.Peek()), boolString(a.clipboardOn.Peek()),
		boolString(a.floatingBall.Peek()),
		a.receiveMode.Peek(), a.receiveDir.Peek(),
		boolString(a.relativeMoves.Peek()), boolString(a.enableDelay.Peek()),
		boolString(a.enableDoubleTap.Peek()), boolString(a.defaultLock.Peek()),
		boolString(a.disableLock.Peek()), boolString(a.enableEnter.Peek()),
		boolString(a.enableExit.Peek()), boolString(a.languageSync.Peek()),
		boolString(a.invertX.Peek()), boolString(a.invertY.Peek()),
		boolString(a.preventSleep.Peek()), a.updateMode.Peek(),
		boolString(a.heartbeatOn.Peek()), boolString(a.win32Foreground.Peek()),
		normalizeThemeMode(a.uiThemeMode.Peek()), normalizeAccent(a.uiAccent.Peek()),
		a.lang.Peek(),
	}
	return strings.Join(p, "\x1f")
}

// layoutFingerprint summarizes the computers page: the computer list, the
// grid shape and the placed monitors.
func (a *App) layoutFingerprint() string {
	p := []string{strconv.Itoa(a.gridCols.Peek()), strconv.Itoa(a.gridRows.Peek())}
	for i := 0; i < a.gridCellCount.Peek() && i < len(a.gridCells); i++ {
		p = append(p, a.gridCells[i].Computer.Peek())
	}
	for _, m := range a.monitors.Peek() {
		p = append(p, fmt.Sprintf("%s:%d,%d,%d,%d", m.Name, m.X, m.Y, m.W, m.H))
	}
	p = append(p, strings.Join(a.computers.Peek(), ","))
	return strings.Join(p, "\x1f")
}

// autoSave persists changes once their fingerprint has stayed stable for two
// consecutive polls (~700ms), so typing does not save halfway through. The
// fingerprints only advance when the save succeeds, and a value that failed
// validation is not retried until the user edits it again.
func (a *App) autoSave() {
	settingsFP := a.settingsFingerprint()
	layoutFP := a.layoutFingerprint()
	a.saveMu.Lock()
	unchanged := settingsFP == a.savedSettingsFP && layoutFP == a.savedLayoutFP
	failed := settingsFP == a.failedSettingsFP && layoutFP == a.failedLayoutFP
	a.saveMu.Unlock()
	if unchanged || failed {
		a.settle = 0
		return
	}
	a.settle++
	if a.settle < 2 {
		return
	}
	a.settle = 0
	save := func(applyLanguage bool) {
		ok := a.saveChangedSettings(applyLanguage)
		a.saveMu.Lock()
		if ok {
			a.savedSettingsFP = settingsFP
			a.savedLayoutFP = layoutFP
			a.failedSettingsFP, a.failedLayoutFP = "", ""
		} else {
			a.failedSettingsFP = settingsFP
			a.failedLayoutFP = layoutFP
		}
		a.saveMu.Unlock()
	}
	w := a.currentWindow()
	if w == nil || w.IsDestroyed() {
		save(false)
		return
	}
	w.Update(func() { save(true) })
}

// saveChangedSettings persists the current signals and, when monitors are
// placed, regenerates the layout configuration. applyLanguage refreshes the
// interface when the language select changed since it was last applied. It
// reports whether the settings were written.
func (a *App) saveChangedSettings(applyLanguage bool) bool {
	// Keep the persisted mode as it was: the role tab is only a view switch
	// until the user starts the core or saves explicitly.
	if err := a.applySettingsFromSignalsWithMode(a.lastMode()); err != nil {
		a.notice.Set(err.Error())
		a.log.Error("could not save settings", "error", err)
		return false
	}
	if len(a.monitors.Peek()) > 0 {
		a.applyLayoutToConfig()
	}
	if applyLanguage && normalizeLang(a.lang.Peek()) != normalizeLang(mygo.App.Locale()) {
		a.applyLanguage()
	}
	a.log.Debug("settings saved automatically")
	return true
}

// saveSettingsAndLanguage saves the settings page and applies the selected
// interface language in the same action. If saving fails, the error is kept
// and the language is left untouched.
func (a *App) saveSettingsAndLanguage() {
	if err := a.applySettingsFromSignals(); err != nil {
		a.notice.Set(err.Error())
		a.log.Error("could not save settings", "error", err)
		return
	}
	a.log.Info("settings saved", "file", a.manager.SettingsPath())
	a.applyLanguage()
	a.notice.Set(tr("Settings saved."))
}

func (a *App) refreshSecurity() {
	keySize, _ := strconv.Atoi(strings.TrimSpace(a.keySize.Peek()))
	fp, art := "", ""
	cp := strings.TrimSpace(a.certPath.Peek())
	if cp == "" {
		cp = a.manager.CertificatePath()
	}
	if st, err := os.Stat(cp); err == nil && !st.IsDir() {
		if id, err := secure.LoadOrCreate(cp, keySize); err == nil {
			fp = id.Fingerprint
			if raw, err := hex.DecodeString(fp); err == nil {
				art = secure.Art(raw)
			}
		} else {
			a.log.Warn("could not load TLS identity", "error", err)
		}
	}
	a.fingerprint.Set(fp)
	a.certArt.Set(art)
	a.trustedText.Set(a.readTrusted())
}

// generateIdentity creates or loads the local TLS identity.
func (a *App) generateIdentity() error {
	if err := a.applySettingsFromSignals(); err != nil {
		return err
	}
	cp := a.manager.CertificatePath()
	ks, _ := strconv.Atoi(a.manager.Values.GetDefaulted(config.KeySecurityKeySize))
	id, err := secure.LoadOrCreate(cp, ks)
	if err != nil {
		return err
	}
	a.refreshSecurity()
	a.notice.Set(tr("TLS identity ready: ") + cp)
	_ = id
	return nil
}

func (a *App) readTrusted() string {
	var b strings.Builder
	type entry struct{ label, path string }
	var entries []entry
	role := ""
	if a.role != nil {
		role = a.role.Peek()
	}
	switch role {
	case "server":
		entries = append(entries, entry{tr("Trusted clients (server)"), a.manager.TrustedClientsPath()})
	case "client":
		entries = append(entries, entry{tr("Trusted servers (client)"), a.manager.TrustedServersPath()})
	default:
		entries = append(entries,
			entry{tr("Trusted clients (server)"), a.manager.TrustedClientsPath()},
			entry{tr("Trusted servers (client)"), a.manager.TrustedServersPath()},
		)
	}
	for _, e := range entries {
		b.WriteString(e.label + "\n" + e.path + "\n")
		data, err := os.ReadFile(e.path)
		if err != nil {
			if os.IsNotExist(err) {
				b.WriteString(tr("(empty)") + "\n\n")
			} else {
				b.WriteString(tr("error: ") + err.Error() + "\n\n")
			}
			continue
		}
		text := strings.TrimSpace(string(data))
		if text == "" {
			b.WriteString(tr("(empty)") + "\n\n")
		} else {
			b.WriteString(text + "\n\n")
		}
	}
	return strings.TrimRight(b.String(), "\n")
}

func (a *App) clearTrusted() error {
	paths := []string{a.manager.TrustedClientsPath(), a.manager.TrustedServersPath()}
	if a.role != nil {
		switch a.role.Peek() {
		case "server":
			paths = []string{a.manager.TrustedClientsPath()}
		case "client":
			paths = []string{a.manager.TrustedServersPath()}
		}
	}
	for _, p := range paths {
		if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	a.trustedText.Set(a.readTrusted())
	return nil
}

// ---- server config and hotkeys ----

func (a *App) reloadServerConfig() {
	path := a.manager.EffectiveServerConfigPath()
	b, err := os.ReadFile(path)
	if err != nil {
		a.log.Warn("could not read server config", "path", path, "error", err)
	}
	a.serverConfigPath.Set(path)
	a.serverConfig.Set(string(b))
	if err == nil {
		a.syncHotkeySignalFromText(string(b))
	}
}

func (a *App) writeServerConfig(text string) error {
	path := a.manager.EffectiveServerConfigPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		return err
	}
	a.serverConfigPath.Set(path)
	return nil
}

func (a *App) saveServerConfig() error {
	raw := a.serverConfig.Peek()
	cfg, err := dc.Parse(strings.NewReader(raw))
	if err != nil {
		return fmt.Errorf(tr("server config: %w"), err)
	}
	text := cfg.Format()
	if err := a.writeServerConfig(text); err != nil {
		return err
	}
	a.serverConfig.Set(text)
	a.syncHotkeySignalFromText(text)
	a.persistHotkeyValues(a.hotkeyRows.Peek())
	return nil
}

// saveServerConfigIfNeeded writes the raw server config before starting a server.
func (a *App) saveServerConfigIfNeeded() error { return a.saveServerConfig() }

// cellIndexFor returns the grid index holding name, or -1.
func (a *App) cellIndexFor(name string) int {
	for i := 0; i < a.gridCellCount.Peek() && i < len(a.gridCells); i++ {
		if strings.EqualFold(a.gridCells[i].Computer.Peek(), name) {
			return i
		}
	}
	return -1
}

// clearCell removes the computer from one grid cell.
func (a *App) clearCell(index int) {
	if index < 0 || index >= a.gridCellCount.Peek() || index >= len(a.gridCells) {
		return
	}
	name := a.gridCells[index].Computer.Peek()
	if name == "" {
		return
	}
	a.gridCells[index].Computer.Set("")
	a.notice.Set(fmt.Sprintf(tr("Removed %s from the grid."), name))
}

// placeComputerInCell moves or swaps a computer into a grid cell.
func (a *App) placeComputerInCell(index int, name string) {
	name = strings.TrimSpace(name)
	if name == "" || index < 0 || index >= a.gridCellCount.Peek() || index >= len(a.gridCells) {
		return
	}
	src := a.cellIndexFor(name)
	if src == index {
		return
	}
	occupant := a.gridCells[index].Computer.Peek()
	if src >= 0 {
		a.gridCells[src].Computer.Set(occupant)
	}
	a.gridCells[index].Computer.Set(name)
	switch {
	case src >= 0 && occupant != "":
		a.notice.Set(fmt.Sprintf(tr("Swapped %s and %s."), name, occupant))
	case src >= 0:
		a.notice.Set(fmt.Sprintf(tr("Moved %s to cell %d."), name, index+1))
	default:
		a.notice.Set(fmt.Sprintf(tr("Placed %s in cell %d."), name, index+1))
	}
}

// unplaceComputer removes a computer from the grid when dropped on the tray.
func (a *App) unplaceComputer(name string) {
	name = strings.TrimSpace(name)
	if name == "" {
		return
	}
	if i := a.cellIndexFor(name); i >= 0 {
		a.clearCell(i)
	}
}

func (a *App) rebuildGridSignals() {
	gw, err := parseIntField(tr("Grid width"), a.gridWidth.Peek(), 1, maxGridCols)
	if err != nil {
		a.notice.Set(err.Error())
		return
	}
	gh, err := parseIntField(tr("Grid height"), a.gridHeight.Peek(), 1, maxGridRows)
	if err != nil {
		a.notice.Set(err.Error())
		return
	}
	// Preserve as many existing assignments as fit in the new dimensions.
	oldCols := a.gridCols.Peek()
	oldCells := make([]string, a.gridCellCount.Peek())
	for i := range oldCells {
		oldCells[i] = a.gridCells[i].Computer.Peek()
	}
	newW, newH := gw, gh
	if newW > maxGridCols {
		newW = maxGridCols
	}
	if newH > maxGridRows {
		newH = maxGridRows
	}
	for i := 0; i < maxGridCells; i++ {
		a.gridCells[i].Computer.Set("")
	}
	for r := 0; r < newH && r < maxGridRows; r++ {
		for c := 0; c < newW; c++ {
			// Copy same column/row when possible.
			if r*oldCols+c < len(oldCells) {
				a.gridCells[r*newW+c].Computer.Set(oldCells[r*oldCols+c])
			}
		}
	}
	// Keep the server computer on the grid.
	server := strings.TrimSpace(a.computerName.Peek())
	if server != "" {
		found := false
		for i := 0; i < newW*newH; i++ {
			if a.gridCells[i].Computer.Peek() == server {
				found = true
				break
			}
		}
		if !found {
			for i := 0; i < newW*newH; i++ {
				if a.gridCells[i].Computer.Peek() == "" {
					a.gridCells[i].Computer.Set(server)
					found = true
					break
				}
			}
			if !found {
				a.gridCells[0].Computer.Set(server)
			}
		}
	}
	a.gridCols.Set(newW)
	a.gridRows.Set(newH)
	a.gridCellCount.Set(newW * newH)
	a.notice.Set(fmt.Sprintf(tr("Grid resized to %d × %d."), newW, newH))
}

func (a *App) applyGridToConfig() {
	gw, err := parseIntField(tr("Grid width"), a.gridWidth.Peek(), 1, maxGridCols)
	if err != nil {
		a.notice.Set(err.Error())
		return
	}
	gh, err := parseIntField(tr("Grid height"), a.gridHeight.Peek(), 1, maxGridRows)
	if err != nil {
		a.notice.Set(err.Error())
		return
	}
	if gw != a.gridCols.Peek() || gh != a.gridRows.Peek() {
		a.rebuildGridSignals()
	}
	n := gw * gh
	v := a.manager.Values
	v.Set(config.KeyServerGridWidth, strconv.Itoa(gw))
	v.Set(config.KeyServerGridHeight, strconv.Itoa(gh))
	v.Set("internalConfig/screens/size", strconv.Itoa(n))
	for i := 0; i < n; i++ {
		name := strings.TrimSpace(a.gridCells[i].Computer.Peek())
		v.Set(fmt.Sprintf("internalConfig/screens/%d/name", i+1), name)
		if name != "" {
			v.Set("computer_"+name+"/name", name)
		}
	}
	v.ValuesFixServerCell()
	if err := a.manager.Save(); err != nil {
		a.notice.Set(err.Error())
		return
	}

	generated, err := dc.Parse(strings.NewReader(v.FormatInternalServerConfig()))
	if err != nil {
		a.notice.Set(tr("generated layout is invalid: ") + err.Error())
		return
	}
	var cur *dc.Config
	cur, err = dc.Parse(strings.NewReader(a.serverConfig.Peek()))
	if err != nil {
		cur = dc.New()
		for _, line := range hotkeyLinesOf(a.hotkeyRows.Peek()) {
			if h, e := dc.ParseHotkeyRule(line); e == nil {
				cur.Hotkeys = append(cur.Hotkeys, h)
			}
		}
	}
	cur.Computers = generated.Computers
	cur.Aliases = generated.Aliases
	cur.Links = generated.Links
	text := cur.Format()
	a.serverConfig.Set(text)
	if err := a.writeServerConfig(text); err != nil {
		a.notice.Set(err.Error())
		return
	}
	a.syncHotkeySignalFromText(text)
	a.rebuildComputers()
	a.notice.Set(tr("Screen layout written to the server configuration. Restart the server to apply it."))
}

func (a *App) addComputer() {
	name := strings.TrimSpace(a.newComputer.Peek())
	if name == "" {
		a.notice.Set(tr("Enter a computer name first."))
		return
	}
	if !dc.ValidName(name) {
		a.notice.Set(tr("Computer names may contain letters, digits, dots, underscores and interior hyphens."))
		return
	}
	for _, n := range a.computers.Peek() {
		if strings.EqualFold(n, name) {
			a.notice.Set(tr("That computer already exists."))
			return
		}
	}
	a.manager.Values.Set("computer_"+name+"/name", name)
	a.newComputer.Set("")
	a.rebuildComputers()
	a.notice.Set(fmt.Sprintf(tr("Added computer %s."), name))
}

func (a *App) removeComputer(name string) {
	if strings.EqualFold(name, a.computerName.Peek()) {
		a.notice.Set(tr("The server computer cannot be removed. Change the computer name first."))
		return
	}
	for _, prefix := range []string{"computer_" + name + "/"} {
		for _, k := range a.manager.Values.KeysWithPrefix(prefix) {
			a.manager.Values.Remove(k)
		}
	}
	for i := 0; i < a.gridCellCount.Peek() && i < len(a.gridCells); i++ {
		if strings.EqualFold(a.gridCells[i].Computer.Peek(), name) {
			a.gridCells[i].Computer.Set("")
		}
	}
	if a.monitors != nil {
		mons := a.monitors.Peek()
		out := make([]layout.Monitor, 0, len(mons))
		for _, m := range mons {
			if !strings.EqualFold(m.Name, name) {
				out = append(out, m)
			}
		}
		a.monitors.Set(out)
		a.manager.Values.SaveMonitors(out)
	}
	a.rebuildComputers()
	a.notice.Set(fmt.Sprintf(tr("Removed computer %s."), name))
}

func (a *App) setServerComputer(name string) {
	a.computerName.Set(name)
	a.rebuildComputers()
	a.notice.Set(fmt.Sprintf(tr("%s will be the server computer after saving settings."), name))
}

// ---- core lifecycle ----

func (a *App) currentWindow() *mygo.Window {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.win
}

func (a *App) runOnUI(fn func()) {
	w := a.currentWindow()
	if w == nil || w.IsDestroyed() {
		return
	}
	w.Update(fn)
}

func (a *App) acquirePower() {
	v := a.manager.Values
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.keepAwake == nil {
		a.keepAwake = mygo.Power.KeepRunning("Lan Mouse core is running")
	}
	if a.awake == nil && v.BoolDefaulted(config.KeyCorePreventSleep) {
		a.awake = mygo.Power.KeepAwake("Lan Mouse mouse and keyboard sharing", false)
	}
}

func (a *App) releasePower() {
	a.mu.Lock()
	awake, keep := a.awake, a.keepAwake
	a.awake, a.keepAwake = nil, nil
	a.mu.Unlock()
	if awake != nil {
		awake()
	}
	if keep != nil {
		keep()
	}
}

func (a *App) lastMode() string {
	return normalizeMode(a.manager.Values.GetDefaulted(config.KeyCoreMode))
}

// startLastMode starts the core in the last persisted role. It is used for
// launch-at-login starts so the computer resumes sharing automatically.
func (a *App) startLastMode() {
	mode := a.lastMode()
	if a.role != nil && a.role.Peek() != mode {
		a.role.Set(mode)
	}
	if a.mode != nil && a.mode.Peek() != mode {
		a.mode.Set(mode)
	}
	if a.busy.Swap(true) {
		return
	}
	a.log.Info("launch at login: starting core", "mode", mode)
	go a.startCoreMode(mode)
}

// startFromUI is called from buttons, menus and the tray on the main thread.
func (a *App) startFromUI(mode string) {
	if a.busy.Swap(true) {
		return
	}
	a.mode.Set(normalizeMode(mode))
	if a.role != nil && a.role.Peek() != normalizeMode(mode) {
		a.role.Set(normalizeMode(mode))
		a.page.Set("overview")
		a.notice.Set("")
	}
	if err := a.applySettingsFromSignals(); err != nil {
		a.busy.Store(false)
		a.showError(tr("Invalid settings"), err)
		return
	}
	if mode == "server" {
		if err := a.saveServerConfigIfNeeded(); err != nil {
			a.busy.Store(false)
			a.showError(tr("Invalid server configuration"), err)
			return
		}
	}
	a.runOnUI(func() { a.notice.Set(tr("Starting ") + tr(titleWord(mode)) + "…") })
	go a.startCoreMode(mode)
}

// restartCoreFromHotkey restarts the core in the current mode after a
// restartServer hotkey action.
func (a *App) restartCoreFromHotkey() {
	a.mu.Lock()
	mode := a.runMode
	a.mu.Unlock()
	if mode == "" {
		mode = a.mode.Peek()
	}
	if mode == "" {
		mode = "server"
	}
	if a.busy.Swap(true) {
		return
	}
	a.startCoreMode(mode)
}

func (a *App) startCoreMode(mode string) {
	defer a.busy.Store(false)
	a.stopCore()
	core, err := app.Start(app.Options{
		Mode: app.Mode(mode), SettingsFile: a.settingsFile, MultiInstance: true, Log: a.log, TrustPrompt: a.confirmPeer,
		OnNotify:  a.notify,
		OnRestart: func() { a.restartCoreFromHotkey() },
	})
	if err != nil {
		a.log.Error("core failed to start", "mode", mode, "error", err)
		a.runOnUI(func() { a.notice.Set(tr("Core failed to start: ") + err.Error()) })
		a.showError(tr("Could not start Lan Mouse core"), err)
		a.refreshSnapshot()
		a.pushSnapshot()
		return
	}
	a.mu.Lock()
	a.core = core
	a.runMode = mode
	a.mu.Unlock()
	a.acquirePower()
	a.log.Info("core started", "mode", mode)
	a.notify("Lan Mouse", fmt.Sprintf(tr("%s started"), tr(titleWord(mode))))
	a.refreshSnapshot()
	a.pushSnapshot()
}

// stopFromUI stops the core from a button, menu or tray callback.
func (a *App) stopFromUI() {
	if a.busy.Swap(true) {
		return
	}
	go func() {
		defer a.busy.Store(false)
		a.stopCore()
		a.log.Info("core stopped")
		a.refreshSnapshot()
		a.pushSnapshot()
	}()
}

func (a *App) stopCore() {
	a.mu.Lock()
	core := a.core
	a.core = nil
	a.runMode = ""
	if core != nil {
		core.Stop()
	}
	a.mu.Unlock()
	a.releasePower()
}

func (a *App) coreRunning() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.core != nil
}

// Shutdown stops the core and releases desktop resources.
func (a *App) Shutdown() {
	a.doneOnce.Do(func() {
		a.quitting = true
		close(a.done)
		a.stopCore()
		a.mu.Lock()
		tray := a.tray
		a.tray = nil
		a.mu.Unlock()
		if tray != nil {
			tray.Destroy()
		}
		a.closeFloatingBall()
		mygo.GlobalShortcut.UnregisterAll()
		_ = a.log.Close()
	})
}

func (a *App) showError(title string, err error) {
	if err == nil {
		return
	}
	a.log.Error(title, "error", err)
	if mygo.App.IsReady() {
		go func() { mygo.Dialog.Error(title, err.Error()) }()
	}
}

func (a *App) notify(title, body string) {
	if !mygo.NotificationsSupported() {
		return
	}
	n := mygo.NewNotification(mygo.NotificationOptions{ID: "lan-mouse-status", Title: title, Body: body, Silent: true})
	if err := n.Show(); err != nil {
		a.log.Debug("notification failed", "error", err)
	}
}

// ---- status snapshots ----

func (a *App) computeSnapshot() snapshot {
	a.mu.Lock()
	core := a.core
	var st app.Status
	if core != nil {
		st = core.Status()
	}
	a.mu.Unlock()
	// The overview shows the selected role's state. A core running in the
	// other role stays alive but is not reported as this role running.
	coreActive := st.Running
	if st.Running {
		role := "server"
		if a.role != nil && a.role.Peek() != "" {
			role = normalizeMode(a.role.Peek())
		}
		if normalizeMode(string(st.Mode)) != role {
			st = app.Status{}
		}
	}
	s := snapshot{running: st.Running, coreActive: coreActive, logs: a.logBuf.Entries(), connected: st.Clients, transfers: st.FileTransfers, received: st.ReceivedFiles}
	remote := strings.TrimSpace(a.manager.Values.GetDefaulted(config.KeyClientRemoteHost))
	port := a.manager.Values.GetDefaulted(config.KeyCorePort)
	portInt := a.manager.Values.IntDefaulted(config.KeyCorePort)
	info := currentNetInfo()
	s.localIPs = formatLocalAddrs(info.addrs)
	s.hostname = info.hostname
	if ip := primaryIP(info.addrs); ip != "" {
		s.connectAddr = joinHostPort(ip, port)
	}
	if !st.Running {
		s.status = tr("Stopped")
		s.detail = tr("Core is not running.")
		if a.isClient() {
			s.clients = tr("Not connected.")
		} else {
			s.clients = tr("No clients connected.")
			s.listenAddr, s.listenMode = listenDisplay(a.manager.Values.Get(config.KeyCoreInterface), portInt, "")
		}
		s.active = "—"
		return s
	}
	if st.Mode == app.ModeServer {
		s.status = tr("Server running")
		addr := st.Address
		if addr == "" {
			addr = ":" + port
		}
		s.detail = fmt.Sprintf(tr("Listening on %s · protocol v%d.%d · %s"), addr, protocol.MajorVersion, protocol.MinorVersion, version.Version)
		if len(st.Clients) == 0 {
			s.clients = tr("No clients connected.")
		} else {
			s.clients = strings.Join(st.Clients, ", ")
		}
		s.active = st.Active
		if s.active == "" {
			s.active = a.manager.Values.GetDefaulted(config.KeyCoreComputerName)
		}
		if s.active == "" {
			s.active = "—"
		}
		s.listenAddr, s.listenMode = listenDisplay(a.manager.Values.Get(config.KeyCoreInterface), portInt, st.Address)
	} else {
		s.clients = tr("Client mode — input is forwarded from the server.")
		s.active = "—"
		s.serverOnline = st.Connected
		if st.Connected {
			s.status = tr("Client connected")
			s.detail = fmt.Sprintf(tr("Connected to %s:%s · protocol v1.%d"), remote, port, st.ProtocolMinor)
		} else {
			s.status = tr("Client connecting")
			s.detail = fmt.Sprintf(tr("Trying to reach %s:%s…"), remote, port)
		}
	}
	return s
}

func (a *App) sendFiles(files []string) error {
	if len(files) == 0 {
		return nil
	}
	a.mu.Lock()
	core := a.core
	role := a.runMode
	a.mu.Unlock()
	if core == nil {
		return errors.New("core is not running")
	}
	if role == "client" {
		if core.Client == nil {
			return errors.New("client core is not running")
		}
		return core.Client.SendFiles(files)
	}
	if core.Server == nil {
		return errors.New("server core is not running")
	}
	return core.Server.SendFiles("", files)
}

func (a *App) sendFilesTo(files []string, computer string) error {
	if len(files) == 0 {
		return nil
	}
	a.mu.Lock()
	core := a.core
	role := a.runMode
	a.mu.Unlock()
	if core == nil || core.Server == nil || role != "server" {
		return errors.New("start the server to send files to a computer")
	}
	return core.Server.SendFiles(computer, files)
}

func (a *App) cancelTransfer(id uint32) {
	a.mu.Lock()
	core := a.core
	a.mu.Unlock()
	if core == nil {
		return
	}
	if core.Server != nil {
		core.Server.CancelFileTransfer(id)
		return
	}
	if core.Client != nil {
		core.Client.CancelFileTransfer(id)
	}
}

func (a *App) acceptReceivedFile(id uint32) {
	a.mu.Lock()
	core := a.core
	a.mu.Unlock()
	if core == nil {
		return
	}
	if core.Server != nil {
		core.Server.AcceptReceivedFile(id)
	} else if core.Client != nil {
		core.Client.AcceptReceivedFile(id)
	}
	a.refreshSnapshot()
	a.pushSnapshot()
}

func (a *App) rejectReceivedFile(id uint32) {
	a.mu.Lock()
	core := a.core
	a.mu.Unlock()
	if core == nil {
		return
	}
	var err error
	if core.Server != nil {
		err = core.Server.RejectReceivedFile(id)
	} else if core.Client != nil {
		err = core.Client.RejectReceivedFile(id)
	}
	if err != nil {
		a.log.Warn("could not remove rejected files", "error", err)
	}
	a.refreshSnapshot()
	a.pushSnapshot()
}

// chooseReceiveDir opens a folder picker for the forced receive directory.
func (a *App) chooseReceiveDir() {
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:      a.currentWindow(),
			Title:       tr("Choose receive folder"),
			Directory:   true,
			DefaultPath: strings.TrimSpace(a.receiveDir.Peek()),
		})
		if err != nil || len(paths) == 0 {
			return
		}
		a.runOnUI(func() { a.receiveDir.Set(paths[0]) })
	}()
}

func (a *App) refreshSnapshot() {
	s := a.computeSnapshot()
	a.snapMu.Lock()
	a.snap = s
	a.snapMu.Unlock()
	a.mu.Lock()
	tray := a.tray
	a.mu.Unlock()
	if tray != nil {
		tray.SetToolTip("Lan Mouse — " + s.status)
	}
}

func (a *App) applySnapshot(s snapshot) {
	a.running.Set(s.running)
	a.coreActive.Set(s.coreActive)
	a.status.Set(s.status)
	a.statusDetail.Set(s.detail)
	a.clientsText.Set(s.clients)
	a.activeText.Set(s.active)
	a.localIPsText.Set(s.localIPs)
	a.hostnameText.Set(s.hostname)
	a.connectAddr.Set(s.connectAddr)
	a.listenAddrText.Set(s.listenAddr)
	a.listenModeText.Set(s.listenMode)
	a.applyLogSnapshot(s.logs)
	a.transfers.Set(s.transfers)
	a.activeTransfers.Set(activeTransfersOf(s.transfers))
	a.receivedFiles.Set(s.received)
	prevClients := a.connectedClients.Peek()
	prevOnline := a.serverOnline.Peek()
	ordered := a.orderClientNames(s.connected)
	a.connectedClients.Set(ordered)
	a.serverOnline.Set(s.serverOnline)
	a.pruneBallSelection(ordered)
	if !slices.Equal(prevClients, ordered) || prevOnline != s.serverOnline {
		a.relayoutBallWindow()
	}
}

// orderClientNames sorts the connected clients by the saved floating-device
// order, keeping unseen devices at the end.
func (a *App) orderClientNames(clients []string) []string {
	a.ballMu.Lock()
	defer a.ballMu.Unlock()
	return sortClientNames(clients, a.ballOrder)
}

// pruneBallSelection drops selected devices that are no longer connected so
// a stale checkbox never sends to a ghost target.
func (a *App) pruneBallSelection(ordered []string) {
	a.ballMu.Lock()
	sel := a.ballSel
	if len(sel) == 0 {
		a.ballMu.Unlock()
		return
	}
	live := map[string]bool{}
	for _, n := range ordered {
		live[n] = true
	}
	next := map[string]bool{}
	for n := range sel {
		if live[n] {
			next[n] = true
		}
	}
	if len(next) != len(sel) {
		a.ballSel = next
		a.ballMu.Unlock()
		a.ballSelRev.Set(a.ballSelRev.Peek() + 1)
		return
	}
	a.ballMu.Unlock()
}

func (a *App) pushSnapshot() {
	w := a.currentWindow()
	if w == nil || w.IsDestroyed() {
		return
	}
	a.snapMu.Lock()
	s := a.snap
	a.snapMu.Unlock()
	w.Update(func() {
		a.applySnapshot(s)
		if s.running && s.clients != a.lastClients {
			a.lastClients = s.clients
			if a.isServer() {
				a.syncMachinesFromDisk()
			}
		}
	})
}

func (a *App) pollLoop() {
	t := time.NewTicker(350 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-a.done:
			return
		case <-a.logWake:
			a.refreshSnapshot()
			a.pushSnapshot()
		case <-t.C:
			a.refreshSnapshot()
			a.pushSnapshot()
			a.autoSave()
		}
	}
}

// confirmPeer asks the user to pin a previously unseen TLS fingerprint.
func (a *App) confirmPeer(fp string) bool {
	a.log.Info("new peer TLS fingerprint", "fingerprint", fp)
	if !mygo.App.IsReady() {
		return true
	}
	res, err := mygo.Dialog.Message(mygo.MessageOptions{
		Type: mygo.MessageQuestion, Title: tr("Trust this peer?"),
		Message: tr("A peer presented a new TLS certificate fingerprint."),
		Detail:  tr("Compare this fingerprint with the other computer before trusting it:\n\n") + secure.FormatFingerprintColumns(fp),
		Buttons: []string{tr("Reject"), tr("Trust")}, DefaultButton: 1, CancelButton: 0, DestructiveButtons: []int{0},
	})
	return err == nil && res.Button == 1
}

// Version returns the banner shown in the About dialog and Overview card.
func Version() string {
	return version.Name + " v" + version.Version + " · " + tr("designed for wire protocol v1.8")
}

// SettingsFile returns the resolved settings path for display in the UI.
func (a *App) SettingsFile() string { return a.manager.SettingsPath() }
