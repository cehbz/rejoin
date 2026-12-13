package rejoin

import "testing"

func networkWith(routes ...Route) NeedState {
	n := NewNetwork()
	n.DefaultRoutes(routes)
	return n.State()
}

func TestNetworkIsMetWithADefaultRouteOnAnInterfaceThatIsNotATunnel(t *testing.T) {
	pending(t)
	// A VPN's tunnel holds the unscoped default and en0's is scoped: both are
	// reported as default routes.
	got := networkWith(Route{Interface: "utun5", Tunnel: true}, Route{Interface: "en0"})
	if got != (NeedState{Met: true}) {
		t.Errorf("default via en0 beside a tunnel's: %+v, want met", got)
	}
}

func TestNetworkIsUnmetWithOnlyTunnelDefaultRoutesOrNone(t *testing.T) {
	pending(t)
	want := NeedState{Met: false, Cause: "no network", Fix: "connect to a network"}
	if got := networkWith(Route{Interface: "utun5", Tunnel: true}); got != want {
		t.Errorf("only a tunnel's default route: %+v, want %+v", got, want)
	}
	if got := networkWith(); got != want {
		t.Errorf("no default route: %+v, want %+v", got, want)
	}
}
