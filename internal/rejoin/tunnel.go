package rejoin

import "strings"

const (
	logInstanceStart = "Starting wireguard-go version"
	logV4Started     = "Routine: receive incoming v4 - started"
	logV4Stopped     = "Routine: receive incoming v4 - stopped"
)

// Tunnel is the wg0 tunnel need: met when an up interface holds the tunnel's
// local address and the current wireguard-go instance's IPv4 receive loop is
// running.
type Tunnel struct {
	sourceFailure
	address string
	iface   string
	up      bool
	stopped bool
}

// NewTunnel returns the tunnel need for the tunnel's local address.
func NewTunnel(address string) *Tunnel { return &Tunnel{address: address} }

// Address records which interface holds the tunnel's address, "" for none,
// and whether it is up.
func (t *Tunnel) Address(iface string, up bool) { t.iface, t.up = iface, up }

// LogLine takes one line of the wireguard-go log, in order. A new instance
// forgets the previous one's receive-loop state.
func (t *Tunnel) LogLine(line string) {
	switch {
	case strings.Contains(line, logInstanceStart):
		t.stopped = false
	case strings.Contains(line, logV4Stopped):
		t.stopped = true
	case strings.Contains(line, logV4Started):
		t.stopped = false
	}
}

// State is the need's current state.
func (t *Tunnel) State() NeedState {
	if s, ok := t.failed(); ok {
		return s
	}
	if t.iface == "" || !t.up {
		return NeedState{Cause: "wg0 tunnel down", Fix: "sudo wg-quick up wg0"}
	}
	if t.stopped {
		return NeedState{Cause: "wg0 receive loop stopped", Fix: "sudo wg set " + t.iface + " listen-port 0"}
	}
	return NeedState{Met: true}
}
