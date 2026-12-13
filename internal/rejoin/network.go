package rejoin

// Route is one default route, scoped or not, and whether its interface is a
// tunnel.
type Route struct {
	Interface string
	Tunnel    bool
}

// Network is the Mac's uplink: met when a default route exists on an
// interface that isn't a tunnel.
type Network struct {
	sourceFailure
	routes []Route
}

// NewNetwork returns the network need before any fact is known.
func NewNetwork() *Network { return &Network{} }

// DefaultRoutes records the current default routes.
func (n *Network) DefaultRoutes(routes []Route) { n.routes = routes }

// State is the need's current state.
func (n *Network) State() NeedState {
	if s, ok := n.failed(); ok {
		return s
	}
	for _, r := range n.routes {
		if !r.Tunnel {
			return NeedState{Met: true}
		}
	}
	return NeedState{Cause: "no network", Fix: "connect to a network"}
}
