package rejoin

import (
	"errors"
	"testing"
)

// failable is a need kind whose sources can fail.
type failable interface {
	Need
	SourceFailed(error)
	ClearSourceFailure()
}

func TestANeedWhoseSourceFailedIsUnmetWithTheFailureUntilItIsCleared(t *testing.T) {
	pending(t)
	agent := NewAgent()
	agent.Socket(true)
	network := NewNetwork()
	network.DefaultRoutes([]Route{{Interface: "en0"}})
	tunnel := NewTunnel(tunnelAddr)
	tunnel.Address("utun0", true)
	noNetwork := NewNetwork()

	failure := errors.New("following the wireguard-go log: input/output error")
	failed := NeedState{Cause: failure.Error(), Fix: "press a key to read it again"}
	for _, k := range []struct {
		name    string
		need    failable
		cleared NeedState
	}{
		{"met agent", agent, NeedState{Met: true}},
		{"met network", network, NeedState{Met: true}},
		{"met tunnel", tunnel, NeedState{Met: true}},
		{"network with no default route", noNetwork, NeedState{Cause: "no network", Fix: "connect to a network"}},
	} {
		k.need.SourceFailed(failure)
		if got := k.need.State(); got != failed {
			t.Errorf("%s, source failed: %+v, want %+v", k.name, got, failed)
		}
		k.need.ClearSourceFailure()
		if got := k.need.State(); got != k.cleared {
			t.Errorf("%s, failure cleared: %+v, want %+v", k.name, got, k.cleared)
		}
	}
}
