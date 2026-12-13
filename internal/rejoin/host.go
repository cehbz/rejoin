package rejoin

import "strings"

// Host is a remote machine reached through the tunnel: its name and its
// WireGuard peer's public key (base64). Its needs are declared in config and
// handed to its connection.
type Host struct {
	Name string
	Peer string
}

// HeardFrom reports whether a wireguard-go log line is the host's own peer
// starting a handshake. wireguard-go writes a peer as its base64 key's
// [0:4] + "…" + [39:43] (device/peer.go).
func (h Host) HeardFrom(line string) bool {
	return strings.Contains(line, "peer("+h.Peer[0:4]+"…"+h.Peer[39:43]+") - Received handshake initiation")
}
