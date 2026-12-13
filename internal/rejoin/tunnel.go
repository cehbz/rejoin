package rejoin

// Tunnel is the wg0 tunnel need: met when an up interface holds the tunnel's
// local address and the current wireguard-go instance's IPv4 receive loop is
// running.
type Tunnel struct{}

// NewTunnel returns the tunnel need for the tunnel's local address.
func NewTunnel(address string) *Tunnel { return &Tunnel{} }

// Name names the need in a tab.
func (t *Tunnel) Name() string { return "" }

// Address records which interface holds the tunnel's address, "" for none,
// and whether it is up.
func (t *Tunnel) Address(iface string, up bool) {}

// LogLine takes one line of the wireguard-go log, in order.
func (t *Tunnel) LogLine(line string) {}

// State is the need's current state.
func (t *Tunnel) State() NeedState { return NeedState{} }
