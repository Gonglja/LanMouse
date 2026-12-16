package gui

import (
	"fmt"
	"net"
	"os"
	"strings"
	"sync"
	"time"
)

const (
	listenModeAll       = "All interfaces (0.0.0.0)"
	listenModeSpecified = "Specified address only"
)

// localAddr is one non-loopback IPv4 address bound to a network interface.
type localAddr struct {
	IFace string
	IP    string
}

func isPrivateIPv4(ip net.IP) bool {
	v4 := ip.To4()
	if v4 == nil {
		return false
	}
	switch {
	case v4[0] == 10:
		return true
	case v4[0] == 172 && v4[1] >= 16 && v4[1] <= 31:
		return true
	case v4[0] == 192 && v4[1] == 168:
		return true
	}
	return false
}

func isLoopbackOrLinkLocal(ip net.IP) bool {
	v4 := ip.To4()
	if v4 == nil {
		return true
	}
	return v4.IsLoopback() || v4.IsLinkLocalUnicast() || v4.IsUnspecified()
}

// sortLocalAddrs returns a copy with private IPv4 addresses first, preserving
// the original order within each group.
func sortLocalAddrs(addrs []localAddr) []localAddr {
	out := append([]localAddr(nil), addrs...)
	priv := make([]localAddr, 0, len(out))
	pub := make([]localAddr, 0, len(out))
	for _, a := range out {
		if isPrivateIPv4(net.ParseIP(a.IP)) {
			priv = append(priv, a)
		} else {
			pub = append(pub, a)
		}
	}
	return append(priv, pub...)
}

func primaryIP(addrs []localAddr) string {
	if len(addrs) == 0 {
		return ""
	}
	return addrs[0].IP
}

func joinHostPort(ip, port string) string {
	ip = strings.TrimSpace(ip)
	if ip == "" {
		return ""
	}
	port = strings.TrimSpace(port)
	if port == "" {
		return ip
	}
	return net.JoinHostPort(ip, port)
}

// listenDisplay resolves the displayed listen address and mode description.
// runningAddr is the actual listener address (empty when not running).
func listenDisplay(listenAddr string, port int, runningAddr string) (string, string) {
	addr := strings.TrimSpace(runningAddr)
	if addr == "" {
		host := strings.TrimSpace(listenAddr)
		if host == "" || host == "0.0.0.0" || host == "::" {
			if port > 0 {
				addr = "0.0.0.0:" + fmt.Sprint(port)
			} else {
				addr = "0.0.0.0"
			}
		} else {
			portStr := ""
			if port > 0 {
				portStr = fmt.Sprint(port)
			}
			addr = joinHostPort(host, portStr)
		}
	}
	host := addr
	if h, _, err := net.SplitHostPort(addr); err == nil {
		host = h
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		return addr, listenModeAll
	}
	return addr, listenModeSpecified
}

func formatLocalAddrs(addrs []localAddr) string {
	if len(addrs) == 0 {
		return ""
	}
	lines := make([]string, 0, len(addrs))
	for _, a := range addrs {
		lines = append(lines, fmt.Sprintf("%s · %s", a.IFace, a.IP))
	}
	return strings.Join(lines, "\n")
}

const netInfoTTL = 5 * time.Second

type netInfo struct {
	addrs    []localAddr
	hostname string
}

var (
	netInfoMu     sync.Mutex
	netInfoCache  netInfo
	netInfoExpiry time.Time
)

// currentNetInfo returns the cached interface/hostname info, refreshing it at
// most once every 5 seconds.
func currentNetInfo() netInfo {
	now := time.Now()
	netInfoMu.Lock()
	defer netInfoMu.Unlock()
	if now.Before(netInfoExpiry) {
		return cloneNetInfo(netInfoCache)
	}
	netInfoCache = collectNetInfo()
	netInfoExpiry = now.Add(netInfoTTL)
	return cloneNetInfo(netInfoCache)
}

func cloneNetInfo(in netInfo) netInfo {
	return netInfo{addrs: append([]localAddr(nil), in.addrs...), hostname: in.hostname}
}

func collectNetInfo() netInfo {
	info := netInfo{hostname: "—"}
	if name, err := os.Hostname(); err == nil && strings.TrimSpace(name) != "" {
		info.hostname = strings.TrimSpace(name)
	}
	ifaces, err := net.Interfaces()
	if err != nil {
		return info
	}
	var addrs []localAddr
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		list, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range list {
			var ip net.IP
			switch v := a.(type) {
			case *net.IPNet:
				ip = v.IP
			case *net.IPAddr:
				ip = v.IP
			}
			if ip == nil || ip.To4() == nil || isLoopbackOrLinkLocal(ip) {
				continue
			}
			addrs = append(addrs, localAddr{IFace: iface.Name, IP: ip.To4().String()})
		}
	}
	info.addrs = sortLocalAddrs(addrs)
	return info
}
