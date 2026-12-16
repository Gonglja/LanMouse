package gui

import "testing"

func TestSortLocalAddrs(t *testing.T) {
	in := []localAddr{
		{IFace: "eth0", IP: "8.8.8.8"},
		{IFace: "wlan0", IP: "192.168.1.20"},
		{IFace: "eth1", IP: "10.0.0.5"},
		{IFace: "eth2", IP: "172.16.1.9"},
		{IFace: "eth3", IP: "172.32.1.9"},
	}
	got := sortLocalAddrs(in)
	want := []string{"192.168.1.20", "10.0.0.5", "172.16.1.9", "8.8.8.8", "172.32.1.9"}
	if len(got) != len(want) {
		t.Fatalf("len = %d, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i].IP != want[i] {
			t.Fatalf("got[%d] = %q, want %q", i, got[i].IP, want[i])
		}
	}
	if in[0].IP != "8.8.8.8" {
		t.Fatalf("input slice was mutated: %+v", in)
	}
}

func TestPrimaryIPAndJoinHostPort(t *testing.T) {
	if got := primaryIP(nil); got != "" {
		t.Fatalf("primaryIP(nil) = %q", got)
	}
	if got := primaryIP([]localAddr{{IP: "192.168.1.20"}, {IP: "10.0.0.5"}}); got != "192.168.1.20" {
		t.Fatalf("primaryIP = %q", got)
	}
	if got := joinHostPort("192.168.1.20", "24800"); got != "192.168.1.20:24800" {
		t.Fatalf("joinHostPort = %q", got)
	}
	if got := joinHostPort("192.168.1.20", ""); got != "192.168.1.20" {
		t.Fatalf("joinHostPort empty port = %q", got)
	}
	if got := joinHostPort("", "24800"); got != "" {
		t.Fatalf("joinHostPort empty ip = %q", got)
	}
}

func TestListenDisplay(t *testing.T) {
	cases := []struct {
		name    string
		listen  string
		port    int
		running string
		addr    string
		mode    string
	}{
		{"running specified", "", 24800, "192.168.1.20:24800", "192.168.1.20:24800", listenModeSpecified},
		{"running all ipv4", "", 24800, "0.0.0.0:24800", "0.0.0.0:24800", listenModeAll},
		{"running all ipv6", "", 24800, "[::]:24800", "[::]:24800", listenModeAll},
		{"config empty", "", 24800, "", "0.0.0.0:24800", listenModeAll},
		{"config zero ipv4", "0.0.0.0", 24800, "", "0.0.0.0:24800", listenModeAll},
		{"config zero ipv6", "::", 24800, "", "0.0.0.0:24800", listenModeAll},
		{"config specified", "192.168.1.20", 24800, "", "192.168.1.20:24800", listenModeSpecified},
		{"config specified no port", "192.168.1.20", 0, "", "192.168.1.20", listenModeSpecified},
		{"config empty no port", "", 0, "", "0.0.0.0", listenModeAll},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			addr, mode := listenDisplay(tc.listen, tc.port, tc.running)
			if addr != tc.addr || mode != tc.mode {
				t.Fatalf("listenDisplay = (%q, %q), want (%q, %q)", addr, mode, tc.addr, tc.mode)
			}
		})
	}
}

func TestFormatLocalAddrs(t *testing.T) {
	if got := formatLocalAddrs(nil); got != "" {
		t.Fatalf("formatLocalAddrs(nil) = %q", got)
	}
	got := formatLocalAddrs([]localAddr{{IFace: "eth0", IP: "192.168.1.20"}, {IFace: "wlan0", IP: "10.0.0.5"}})
	if got != "eth0 · 192.168.1.20\nwlan0 · 10.0.0.5" {
		t.Fatalf("formatLocalAddrs = %q", got)
	}
}
