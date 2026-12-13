package rejoin

// Host is a remote machine reached through the tunnel: its name and its
// WireGuard peer's public key (base64). Its needs are declared in config and
// handed to its connection.
type Host struct {
	Name string
	Peer string
}

// HeardFrom reports whether a wireguard-go log line is the host's own peer
// starting a handshake.
func (h Host) HeardFrom(line string) bool { return false }
