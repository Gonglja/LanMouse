// Package app contains reusable core startup logic.
package app

import (
	"crypto/tls"
	"fmt"
	"image"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/Gonglja/LanMouse/internal/client"
	"github.com/Gonglja/LanMouse/internal/config"
	"github.com/Gonglja/LanMouse/internal/filetransfer"
	"github.com/Gonglja/LanMouse/internal/hotkey"
	"github.com/Gonglja/LanMouse/internal/input"
	"github.com/Gonglja/LanMouse/internal/ipc"
	"github.com/Gonglja/LanMouse/internal/logging"
	"github.com/Gonglja/LanMouse/internal/secure"
	"github.com/Gonglja/LanMouse/internal/server"
	"github.com/Gonglja/LanMouse/internal/version"
	"github.com/Gonglja/LanMouse/serverconfig"
)

// Mode selects the core role.
type Mode string

const (
	ModeServer Mode = "server"
	ModeClient Mode = "client"
)

// Options configures a core process.
type Options struct {
	Mode Mode
	// Port optionally overrides the configured core/port for this run.
	Port int
	// Host optionally overrides the configured client remote host for this run.
	Host          string
	SettingsFile  string
	MultiInstance bool
	Log           *logging.Logger
	Input         input.Backend
	// TrustPrompt optionally asks the desktop user to confirm a new peer fingerprint.
	TrustPrompt func(fingerprint string) bool
	// OnNotify shows a desktop notification from a hotkey action.
	OnNotify func(title, body string)
	// OnRestart restarts the core when the restartServer hotkey fires.
	OnRestart func()
}

// Core is a running server or client process.
type Core struct {
	Mode    Mode
	Manager *config.Manager
	Server  *server.Server
	Client  *client.Client
	IPC     *ipc.Server
	Input   input.Backend
	Log     *logging.Logger
}

// Status describes the running core for the GUI and CLI.
type Status struct {
	Running       bool
	Mode          Mode
	Clients       []string
	Active        string
	Connected     bool
	Address       string
	ProtocolMinor uint16
	FileTransfers []filetransfer.Progress
	ReceivedFiles []filetransfer.ReceivedFile
}

// Status returns a point-in-time snapshot of the core.
func (c *Core) Status() Status {
	if c == nil {
		return Status{}
	}
	st := Status{Running: true, Mode: c.Mode}
	if c.Server != nil {
		st.Clients = c.Server.Clients()
		st.Active = c.Server.ActiveName()
		if a := c.Server.Addr(); a != nil {
			st.Address = a.String()
		}
		st.FileTransfers = c.Server.FileTransfers()
		st.ReceivedFiles = c.Server.ReceivedFiles()
	} else if c.Client != nil {
		st.Connected = c.Client.Connected()
		st.ProtocolMinor = c.Client.Version()
		st.FileTransfers = c.Client.FileTransfers()
		st.ReceivedFiles = c.Client.ReceivedFiles()
	}
	return st
}

// Start opens settings and starts the selected role.
func Start(opts Options) (*Core, error) {
	m, err := config.Open(opts.SettingsFile)
	if err != nil {
		return nil, err
	}
	if opts.Port > 0 {
		m.Values.Set(config.KeyCorePort, fmt.Sprint(opts.Port))
	}
	log := opts.Log
	if log == nil {
		log = logging.New(m.Values.GetDefaulted(config.KeyLogLevel), "")
	}
	fileDir, sharedDir := fileTransferDir(m.SettingsPath())
	if sharedDir {
		log.Warn("running as a different Windows user than the console session; using shared received-files directory", "dir", fileDir)
	}
	receiveMode, receiveDir := receiveOptions(m)
	core := &Core{Mode: opts.Mode, Manager: m, Log: log}
	if attached, err := attachExisting(opts.MultiInstance); err == nil && attached {
		return nil, fmt.Errorf("an instance is already running")
	}
	if m.Values.BoolDefaulted(config.KeySecurityTLS) {
		id, err := secure.LoadOrCreate(m.CertificatePath(), m.Values.IntDefaulted(config.KeySecurityKeySize))
		if err != nil {
			return nil, fmt.Errorf("tls identity: %w", err)
		}
		log.Info("tls identity loaded", "fingerprint", id.Fingerprint)
	}
	useQUIC := quicEnabled(m, log)
	backend := input.New()
	core.Input = backend
	if err := backend.Start(); err != nil {
		log.Warn("native input backend unavailable", "error", err)
	}
	switch opts.Mode {
	case ModeServer:
		if err := m.EnsureLayoutConfig(); err != nil {
			return nil, err
		}
		// Keep the internal monitor layout in sync with the local screen and
		// migrate legacy grid settings on startup.
		m.Values.EnsureMonitors(m.Values.GetDefaulted(config.KeyCoreComputerName), backend.Shape())
		if err := m.Save(); err != nil {
			log.Warn("could not save monitor layout", "error", err)
		}
		cfg, err := serverconfig.Load(m.EffectiveServerConfigPath())
		if err != nil {
			return nil, err
		}
		if !cfg.IsComputer(m.Values.GetDefaulted(config.KeyCoreComputerName)) {
			_ = cfg.AddComputer(m.Values.GetDefaulted(config.KeyCoreComputerName))
		}
		// Every client must be listed in the server configuration. Add
		// configured GUI computers so a freshly generated config accepts them.
		for _, name := range m.Values.KnownComputers() {
			if name != "" && !cfg.IsComputer(name) {
				_ = cfg.AddComputer(name)
			}
		}
		var tlsCfg *tls.Config
		if m.Values.BoolDefaulted(config.KeySecurityTLS) {
			id, _ := secure.LoadOrCreate(m.CertificatePath(), m.Values.IntDefaulted(config.KeySecurityKeySize))
			tlsCfg = secure.ServerConfig(id, m.Values.BoolDefaulted(config.KeySecurityCheckPeers))
			tlsCfg = secure.ApplyServer(tlsCfg, secure.PeerPolicy{Database: secure.TrustedDatabase{Path: m.TrustedClientsPath()}, Check: m.Values.BoolDefaulted(config.KeySecurityCheckPeers), Log: log, TrustPrompt: opts.TrustPrompt})
		}
		var srv *server.Server
		updateCfg := func(updated *serverconfig.Config) {
			if srv != nil {
				srv.UpdateConfig(updated)
			}
		}
		autoRegister := func(name string, shape image.Rectangle) {
			if err := autoAddClient(m, backend.Shape(), name, shape, log, updateCfg); err != nil {
				log.Warn("auto-add client failed", "name", name, "error", err)
			}
		}
		hotkeyRules, hotkeyErrs := hotkey.ParseRules(cfg.Hotkeys)
		for _, err := range hotkeyErrs {
			log.Warn("invalid hotkey rule skipped", "error", err)
		}
		srv = server.New(server.Options{
			Config: cfg, Settings: m.Values, Input: backend, Log: log,
			ProtocolName: protocolDisplayName(m), Port: m.Values.IntDefaulted(config.KeyCorePort),
			ListenAddr: m.Values.Get(config.KeyCoreInterface), TLSConfig: tlsCfg,
			QUIC:               useQUIC,
			ClipboardEnabled:   m.Values.BoolDefaulted(config.KeyServerEnableClipboard),
			MaxClipboardKB:     m.Values.IntDefaulted(config.KeyServerClipboardSize) * 1024,
			MaxFileTransferKB:  m.Values.IntDefaulted(config.KeyServerClipboardSize) * 1024,
			FileTransferDir:    fileDir,
			ReceiveMode:        receiveMode,
			ReceiveDir:         receiveDir,
			RelativeMoves:      m.Values.BoolDefaulted(config.KeyServerRelativeMouse),
			Hotkeys:            hotkeyRules,
			EnableEnterCommand: m.Values.BoolDefaulted(config.KeyCoreEnableEnterCommand), EnterCommand: m.Values.GetDefaulted(config.KeyCoreEnterCommand),
			EnableExitCommand: m.Values.BoolDefaulted(config.KeyCoreEnableExitCommand), ExitCommand: m.Values.GetDefaulted(config.KeyCoreExitCommand),
			OnClientConnected: autoRegister,
			OnClientGeometry:  autoRegister,
			OnNotify:          opts.OnNotify,
			OnRestart:         opts.OnRestart,
		})
		if err := srv.Start(); err != nil {
			return nil, err
		}
		core.Server = srv
	case ModeClient:
		var tlsCfg *tls.Config
		if m.Values.BoolDefaulted(config.KeySecurityTLS) {
			id, _ := secure.LoadOrCreate(m.CertificatePath(), m.Values.IntDefaulted(config.KeySecurityKeySize))
			tlsCfg = secure.ClientConfig(id, m.Values.BoolDefaulted(config.KeySecurityCheckPeers))
			tlsCfg = secure.ApplyClient(tlsCfg, secure.PeerPolicy{Database: secure.TrustedDatabase{Path: m.TrustedServersPath()}, Check: m.Values.BoolDefaulted(config.KeySecurityCheckPeers), Log: log, TrustPrompt: opts.TrustPrompt})
		}
		hosts := m.Values.List(config.KeyClientRemoteHost)
		if len(hosts) == 0 {
			if h := strings.TrimSpace(m.Values.Get(config.KeyClientRemoteHost)); h != "" {
				hosts = []string{h}
			}
		}
		if h := strings.TrimSpace(opts.Host); h != "" {
			hosts = []string{h}
		}
		reconnectMin, reconnectMax := clientReconnectBounds(m)
		cl := client.New(client.Options{
			Settings: m.Values, Input: backend, Log: log,
			ServerHosts: hosts,
			Port:        m.Values.IntDefaulted(config.KeyCorePort), TLSConfig: tlsCfg,
			QUIC:                useQUIC,
			Name:                m.Values.GetDefaulted(config.KeyCoreComputerName),
			ReconnectMin:        reconnectMin,
			ReconnectMax:        reconnectMax,
			FileTransferLimitKB: m.Values.IntDefaulted(config.KeyServerClipboardSize) * 1024,
			FileTransferDir:     fileDir,
			ReceiveMode:         receiveMode,
			ReceiveDir:          receiveDir,
		})
		go func() {
			if err := cl.Run(); err != nil {
				log.Error("client stopped", "error", err)
			}
		}()
		core.Client = cl
	default:
		return nil, fmt.Errorf("invalid mode %q", opts.Mode)
	}
	core.IPC = ipc.NewServer("lan-mouse-core", func(command, args string) string {
		switch command {
		case "stop":
			core.Stop()
			return "ok"
		case "status":
			if core.Server != nil {
				return "status=server:" + fmt.Sprint(len(core.Server.Clients()))
			}
			return "status=client"
		case "clients":
			if core.Server != nil {
				return "clients=" + fmt.Sprint(core.Server.Clients())
			}
			return "clients="
		}
		return "error=unknown command"
	})
	_ = core.IPC.Listen()
	core.IPC.Broadcast("connectionState", "connected")
	return core, nil
}

// receiveOptions reads the configured inbound file transfer policy. A
// relative receive directory is resolved against the settings directory.
func receiveOptions(m *config.Manager) (mode, dir string) {
	mode = filetransfer.NormalizeReceiveMode(m.Values.Get(config.KeyFileTransferReceiveMode))
	dir = strings.TrimSpace(m.Values.Get(config.KeyFileTransferReceiveDir))
	if dir != "" && !filepath.IsAbs(dir) {
		dir = filepath.Join(m.SettingsPath(), dir)
	}
	return mode, dir
}

func protocolDisplayName(m *config.Manager) string {
	switch m.Values.GetDefaulted(config.KeyServerProtocol) {
	case "synergy", "Synergy":
		return "Synergy"
	default:
		return "Barrier"
	}
}

// clientReconnectBounds derives the exponential reconnect bounds from the
// configured client/dynamicConnectionInterval (milliseconds).
func clientReconnectBounds(m *config.Manager) (time.Duration, time.Duration) {
	ms := m.Values.IntDefaulted(config.KeyClientDynamicRetry)
	if ms <= 0 {
		ms = 1000
	}
	min := time.Duration(ms) * time.Millisecond
	return min, min * 10
}

// quicEnabled reports whether the QUIC transport should be used for this
// run. QUIC mandates TLS 1.3, so it is disabled whenever TLS is off.
func quicEnabled(m *config.Manager, log *logging.Logger) bool {
	if !m.Values.BoolDefaulted(config.KeyCoreQuic) {
		return false
	}
	if !m.Values.BoolDefaulted(config.KeySecurityTLS) {
		if log != nil {
			log.Warn("quic transport disabled because TLS is disabled; using TCP only")
		}
		return false
	}
	return true
}

// ReloadServerConfig re-reads server.yaml and hot-applies it to the server.
func (c *Core) ReloadServerConfig() error {
	if c == nil || c.Server == nil || c.Manager == nil {
		return nil
	}
	cfg, err := serverconfig.Load(c.Manager.EffectiveServerConfigPath())
	if err != nil {
		return err
	}
	c.Server.UpdateConfig(cfg)
	return nil
}

// Stop cleanly shuts down the core.
func (c *Core) Stop() {
	if c == nil {
		return
	}
	if c.Server != nil {
		_ = c.Server.Stop()
		c.Server = nil
	}
	if c.Client != nil {
		c.Client.Stop()
		c.Client = nil
	}
	if c.Input != nil {
		_ = c.Input.Stop()
		c.Input = nil
	}
	if c.IPC != nil {
		c.IPC.Broadcast("bye", "")
		_ = c.IPC.Close()
		c.IPC = nil
	}
}

// Wait blocks while the core is running.
func (c *Core) Wait() {
	for {
		time.Sleep(time.Second)
		if c.Server == nil && (c.Client == nil || !c.Client.Connected()) {
			return
		}
	}
}

// Attach checks for an existing core via IPC.
func attachExisting(multi bool) (bool, error) {
	if multi {
		return false, nil
	}
	c, err := ipc.Dial("lan-mouse-core", version.Version+"+"+"go")
	if err != nil {
		return false, nil
	}
	defer c.Close()
	return true, nil
}

// VersionString returns the protocol-compatible version banner.
func VersionString() string {
	return fmt.Sprintf("%s v%s (%s) protocol v%d.%d", version.Name, version.Version, version.DisplayVersion, version.ProtocolMajor, version.ProtocolMinor)
}

// RunCommand executes a configured enter/exit shell command.
func RunCommand(command string) error {
	if command == "" {
		return nil
	}
	cmd := exec.Command("sh", "-c", command)
	if os.PathSeparator == '\\' {
		cmd = exec.Command("cmd.exe", "/C", command)
	}
	return cmd.Run()
}
