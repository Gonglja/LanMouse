//go:build windows

package app

import (
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	wtsUserName   = 5
	wtsDomainName = 7
)

var (
	wtsapi32                        = windows.NewLazySystemDLL("wtsapi32.dll")
	procWTSQuerySessionInformationW = wtsapi32.NewProc("WTSQuerySessionInformationW")
)

// wtsQueryString reads one string value for a Terminal Services session.
func wtsQueryString(sessionID uint32, class uint32) (string, error) {
	var buf uintptr
	var size uint32
	r, _, err := procWTSQuerySessionInformationW.Call(
		0,
		uintptr(sessionID),
		uintptr(class),
		uintptr(unsafe.Pointer(&buf)),
		uintptr(unsafe.Pointer(&size)),
	)
	if r == 0 {
		return "", err
	}
	defer windows.WTSFreeMemory(buf)
	if buf == 0 || size == 0 {
		return "", nil
	}
	u := unsafe.Slice((*uint16)(unsafe.Pointer(buf)), size/2)
	if len(u) > 0 && u[len(u)-1] == 0 {
		u = u[:len(u)-1]
	}
	return windows.UTF16ToString(u), nil
}

// runningAsOtherConsoleUser reports whether this process runs under a different
// Windows account than the one logged on to the active console session. This
// happens when a standard user elevates the program with another administrator
// account's credentials ("over-the-shoulder" UAC elevation).
func runningAsOtherConsoleUser() bool {
	sessionID := windows.WTSGetActiveConsoleSessionId()
	if sessionID == 0xFFFFFFFF {
		return false
	}
	user, err := wtsQueryString(sessionID, wtsUserName)
	if err != nil || user == "" {
		return false
	}
	domain, _ := wtsQueryString(sessionID, wtsDomainName)
	account := user
	if domain != "" {
		account = domain + `\` + user
	}
	tokUser, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return false
	}
	sessionSID, _, _, err := windows.LookupSID("", account)
	if err == nil {
		if sessionSID.Equals(tokUser.User.Sid) {
			return false
		}
		// SIDs differ, but avoid false positives if the session account could
		// not actually be resolved.
		return true
	}
	name, dom, _, lerr := tokUser.User.Sid.LookupAccount("")
	if lerr != nil {
		return false
	}
	if !strings.EqualFold(name, user) {
		return true
	}
	return domain != "" && dom != "" && !strings.EqualFold(dom, domain)
}

func publicClipboardFilesDir() string {
	base := strings.TrimSpace(os.Getenv("PUBLIC"))
	if base == "" {
		base = `C:\Users\Public`
	}
	return filepath.Join(base, "LanMouse", "clipboard-files")
}

// clipboardFilesDir returns the directory used to store received clipboard
// files. Normally it lives under the active settings directory. When the
// process runs as a different Windows account than the console session user,
// files under that account's AppData are unreadable by the desktop user's
// Explorer, so the shared Public directory is used instead.
func clipboardFilesDir(settingsDir string) (string, bool) {
	if runningAsOtherConsoleUser() {
		return publicClipboardFilesDir(), true
	}
	return filepath.Join(settingsDir, "clipboard-files"), false
}
