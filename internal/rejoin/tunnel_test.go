package rejoin

import "testing"

const (
	tunnelAddr  = "10.0.0.1"
	wgInstance  = "DEBUG: (utun3) 2026/12/08 15:42:41 Starting wireguard-go version 0.0.20250522"
	wgV4Started = "DEBUG: (utun3) 2026/12/08 15:42:41 Routine: receive incoming v4 - started"
	wgV4Stopped = "DEBUG: (utun3) 2026/12/08 15:01:08 Routine: receive incoming v4 - stopped"
	wgV6Stopped = "DEBUG: (utun3) 2026/12/08 15:01:08 Routine: receive incoming v6 - stopped"
)

func tunnelAfter(iface string, up bool, lines ...string) NeedState {
	tn := NewTunnel(tunnelAddr)
	tn.Address(iface, up)
	for _, l := range lines {
		tn.LogLine(l)
	}
	return tn.State()
}

func TestTunnelIsDownWhenNoUpInterfaceHoldsItsAddress(t *testing.T) {
	pending(t)
	want := NeedState{Met: false, Cause: "wg0 tunnel down", Fix: "sudo wg-quick up wg0"}
	if got := tunnelAfter("", false, wgInstance, wgV4Started); got != want {
		t.Errorf("no interface holds the address: %+v, want %+v", got, want)
	}
	if got := tunnelAfter("utun3", false, wgInstance, wgV4Started); got != want {
		t.Errorf("interface down: %+v, want %+v", got, want)
	}
}

func TestTunnelReceiveLoopStoppedGivesTheRebindCommandForItsInterface(t *testing.T) {
	pending(t)
	got := tunnelAfter("utun3", true, wgInstance, wgV4Started, wgV4Stopped)
	want := NeedState{Met: false, Cause: "wg0 receive loop stopped", Fix: "sudo wg set utun3 listen-port 0"}
	if got != want {
		t.Errorf("v4 receive loop stopped: %+v, want %+v", got, want)
	}
	if got := tunnelAfter("utun3", true, wgInstance, wgV4Started, wgV6Stopped); !got.Met {
		t.Errorf("only v6 stopped: %+v, want met", got)
	}
}

func TestTunnelIgnoresAnEarlierInstancesReceiveLoopLines(t *testing.T) {
	pending(t)
	got := tunnelAfter("utun3", true, wgInstance, wgV4Started, wgV4Stopped, wgInstance, wgV4Started)
	if !got.Met {
		t.Errorf("stopped in an earlier instance, started in the current: %+v, want met", got)
	}
	got = tunnelAfter("utun3", true, wgInstance, wgV4Stopped, wgInstance, wgV4Started, wgV4Stopped)
	if got.Met {
		t.Errorf("stopped in the current instance: %+v, want unmet", got)
	}
}

func TestTunnelCountsANewInstanceWithNoReceiveLoopLineAsRunning(t *testing.T) {
	pending(t)
	if got := tunnelAfter("utun3", true, wgInstance, wgV4Stopped, wgInstance); !got.Met {
		t.Errorf("current instance with no receive-loop line yet: %+v, want met", got)
	}
	if got := tunnelAfter("utun3", true); !got.Met {
		t.Errorf("no log lines at all: %+v, want met", got)
	}
}
