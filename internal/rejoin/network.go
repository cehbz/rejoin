package rejoin

// Route is one default route, scoped or not, and whether its interface is a
// tunnel.
type Route struct {
	Interface string
	Tunnel    bool
}

// Network is the Mac's uplink: met when a default route exists on an
// interface that isn't a tunnel.
type Network struct{}

// NewNetwork returns the network need before any fact is known.
func NewNetwork() *Network { return &Network{} }

// Name names the need in a tab.
func (n *Network) Name() string { return "" }

// DefaultRoutes records the current default routes.
func (n *Network) DefaultRoutes(routes []Route) {}

// State is the need's current state.
func (n *Network) State() NeedState { return NeedState{} }
