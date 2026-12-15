//go:build windows

// Package winservice installs and runs the Windows SYSTEM helper that injects
// input into the Winlogon secure desktop (lock screen password / UAC prompts).
package winservice

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

// ServiceName is the name used in the Windows Service Control Manager.
const ServiceName = "LanMouseInput"

const serviceDescription = "Provides privileged keyboard and mouse injection for Lan Mouse on the Windows secure desktop (lock screen and UAC prompts)."

func serviceBinaryPath() (string, string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", "", err
	}
	return exe, syscall.EscapeArg(exe) + " --service", nil
}

// Install creates or updates the input helper service and starts it.
func Install() error {
	exe, bin, err := serviceBinaryPath()
	if err != nil {
		return err
	}
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()

	s, openErr := m.OpenService(ServiceName)
	if openErr == nil {
		if err := stopService(s); err != nil {
			s.Close()
			return err
		}
		path, _ := windows.UTF16PtrFromString(bin)
		changeErr := windows.ChangeServiceConfig(s.Handle, windows.SERVICE_WIN32_OWN_PROCESS, windows.SERVICE_AUTO_START, windows.SERVICE_ERROR_NORMAL, path, nil, nil, nil, nil, nil, nil)
		s.Close()
		if changeErr != nil {
			return fmt.Errorf("update service configuration: %w", changeErr)
		}
	} else {
		if !errors.Is(openErr, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
			return openErr
		}
		s, err = m.CreateService(ServiceName, exe, mgr.Config{
			ServiceType:  windows.SERVICE_WIN32_OWN_PROCESS,
			StartType:    mgr.StartAutomatic,
			ErrorControl: mgr.ErrorNormal,
			DisplayName:  "Lan Mouse Input Helper",
			Description:  serviceDescription,
		}, "--service")
		if err != nil {
			return err
		}
		s.Close()
	}
	return Start()
}

// Uninstall stops and removes the input helper service.
func Uninstall() error {
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()
	s, err := m.OpenService(ServiceName)
	if err != nil {
		if errors.Is(err, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
			return nil
		}
		return err
	}
	defer s.Close()
	if err := stopService(s); err != nil {
		return err
	}
	return s.Delete()
}

func withService(fn func(*mgr.Service) error) error {
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()
	s, err := m.OpenService(ServiceName)
	if err != nil {
		return err
	}
	defer s.Close()
	return fn(s)
}

// Start starts the installed input helper service.
func Start() error {
	return withService(func(s *mgr.Service) error {
		st, err := s.Query()
		if err == nil && st.State == svc.Running {
			return nil
		}
		if err := s.Start(); err != nil && !errors.Is(err, windows.ERROR_SERVICE_ALREADY_RUNNING) {
			return err
		}
		return waitState(s, svc.Running, 5*time.Second)
	})
}

// Stop stops the installed input helper service.
func Stop() error {
	return withService(func(s *mgr.Service) error {
		return stopService(s)
	})
}

func stopService(s *mgr.Service) error {
	st, err := s.Query()
	if err != nil {
		return err
	}
	if st.State == svc.Stopped {
		return nil
	}
	if _, err := s.Control(svc.Stop); err != nil && !errors.Is(err, windows.ERROR_SERVICE_NOT_ACTIVE) {
		return err
	}
	return waitState(s, svc.Stopped, 5*time.Second)
}

func waitState(s *mgr.Service, want svc.State, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for {
		st, err := s.Query()
		if err != nil {
			return err
		}
		if st.State == want {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("service state is %d, want %d", st.State, want)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func stateName(st svc.State) string {
	switch st {
	case svc.Stopped:
		return "stopped"
	case svc.StartPending:
		return "start-pending"
	case svc.StopPending:
		return "stop-pending"
	case svc.Running:
		return "running"
	case svc.ContinuePending:
		return "continue-pending"
	case svc.PausePending:
		return "pause-pending"
	case svc.Paused:
		return "paused"
	default:
		return fmt.Sprintf("state-%d", st)
	}
}

// QueryStatus reports whether the service is installed and its current state.
// A missing service is not an error.
func QueryStatus() (installed bool, state string, err error) {
	m, err := mgr.Connect()
	if err != nil {
		return false, "", err
	}
	defer m.Disconnect()
	s, err := m.OpenService(ServiceName)
	if err != nil {
		if errors.Is(err, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
			return false, "", nil
		}
		return false, "", err
	}
	defer s.Close()
	st, err := s.Query()
	if err != nil {
		return true, "", err
	}
	return true, stateName(st.State), nil
}

// Status returns the current service state name.
func Status() (string, error) {
	installed, state, err := QueryStatus()
	if err != nil {
		return "", err
	}
	if !installed {
		return "", fmt.Errorf("service %s is not installed", ServiceName)
	}
	return state, nil
}

// RunService runs the service dispatcher; it is used by the binary installed
// with the Service Control Manager.
func RunService() error {
	return svc.Run(ServiceName, &inputService{})
}

type inputService struct{}

func (s *inputService) Execute(args []string, r <-chan svc.ChangeRequest, changes chan<- svc.Status) (bool, uint32) {
	const accepts = svc.AcceptStop | svc.AcceptShutdown | svc.AcceptSessionChange
	changes <- svc.Status{State: svc.StartPending}
	w := newWorkerManager()
	w.start()
	changes <- svc.Status{State: svc.Running, Accepts: accepts}
	for req := range r {
		switch req.Cmd {
		case svc.Interrogate:
			changes <- req.CurrentStatus
		case svc.Stop, svc.Shutdown:
			changes <- svc.Status{State: svc.StopPending}
			w.stop()
			return false, 0
		case svc.SessionChange:
			w.ensure()
		}
	}
	w.stop()
	return false, 0
}

type workerManager struct {
	mu      sync.Mutex
	stopCh  chan struct{}
	doneCh  chan struct{}
	proc    windows.Handle
	session uint32
}

func newWorkerManager() *workerManager {
	return &workerManager{stopCh: make(chan struct{}), doneCh: make(chan struct{})}
}

func (m *workerManager) start() {
	go func() {
		defer close(m.doneCh)
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			m.ensure()
			select {
			case <-m.stopCh:
				return
			case <-ticker.C:
			}
		}
	}()
}

func (m *workerManager) ensure() {
	m.mu.Lock()
	defer m.mu.Unlock()
	sid := windows.WTSGetActiveConsoleSessionId()
	if sid == 0xFFFFFFFF {
		return
	}
	if m.proc != 0 {
		exited := false
		if ev, _ := windows.WaitForSingleObject(m.proc, 0); ev == windows.WAIT_OBJECT_0 {
			exited = true
		}
		if exited || m.session != sid {
			_ = windows.TerminateProcess(m.proc, 1)
			_ = windows.CloseHandle(m.proc)
			m.proc = 0
		}
	}
	if m.proc == 0 {
		exe, err := os.Executable()
		if err != nil {
			return
		}
		p, err := launchWorker(exe, sid)
		if err != nil {
			return
		}
		m.proc = p
		m.session = sid
	}
}

func (m *workerManager) stop() {
	close(m.stopCh)
	<-m.doneCh
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.proc != 0 {
		_ = windows.TerminateProcess(m.proc, 1)
		_ = windows.CloseHandle(m.proc)
		m.proc = 0
	}
}

func enablePrivilege(name string) error {
	var tok windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_ADJUST_PRIVILEGES|windows.TOKEN_QUERY, &tok); err != nil {
		return err
	}
	defer tok.Close()
	n, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return err
	}
	var luid windows.LUID
	if err := windows.LookupPrivilegeValue(nil, n, &luid); err != nil {
		return err
	}
	tp := windows.Tokenprivileges{PrivilegeCount: 1}
	tp.Privileges[0] = windows.LUIDAndAttributes{Luid: luid, Attributes: windows.SE_PRIVILEGE_ENABLED}
	return windows.AdjustTokenPrivileges(tok, false, &tp, 0, nil, nil)
}

func launchWorker(exe string, sessionID uint32) (windows.Handle, error) {
	for _, name := range []string{"SeTcbPrivilege", "SeAssignPrimaryTokenPrivilege", "SeIncreaseQuotaPrivilege", "SeDebugPrivilege"} {
		_ = enablePrivilege(name)
	}
	var cur windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_ALL_ACCESS, &cur); err != nil {
		return 0, err
	}
	defer cur.Close()
	var tok windows.Token
	if err := windows.DuplicateTokenEx(cur, windows.MAXIMUM_ALLOWED, nil, windows.SecurityImpersonation, windows.TokenPrimary, &tok); err != nil {
		return 0, err
	}
	defer tok.Close()
	sid := sessionID
	if err := windows.SetTokenInformation(tok, uint32(windows.TokenSessionId), (*byte)(unsafe.Pointer(&sid)), 4); err != nil {
		return 0, fmt.Errorf("set worker session: %w", err)
	}
	cmdline, err := windows.UTF16PtrFromString(syscall.EscapeArg(exe) + " --input-helper")
	if err != nil {
		return 0, err
	}
	desktop, err := windows.UTF16PtrFromString(`WinSta0\Default`)
	if err != nil {
		return 0, err
	}
	dir, _ := windows.UTF16PtrFromString(filepath.Dir(exe))
	var si windows.StartupInfo
	si.Cb = uint32(unsafe.Sizeof(si))
	si.Desktop = desktop
	si.Flags = windows.STARTF_USESHOWWINDOW
	si.ShowWindow = windows.SW_HIDE
	var pi windows.ProcessInformation
	if err := windows.CreateProcessAsUser(tok, nil, cmdline, nil, nil, false, windows.CREATE_NO_WINDOW, nil, dir, &si, &pi); err != nil {
		return 0, err
	}
	_ = windows.CloseHandle(pi.Thread)
	return pi.Process, nil
}
