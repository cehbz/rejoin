package config

import (
	"strings"
	"testing"
)

// tunnel_address is compared as text with the interface's address, so only
// an IPv4 address in its canonical form can ever match.
func TestLoadRejectsATunnelAddressThatIsNotACanonicalIPv4Address(t *testing.T) {
	for _, a := range []string{"10.0.0.1/24", "010.0.0.1", "fd00::1", "::ffff:10.0.0.1", "wg0"} {
		_, err := load(t, `tunnel_address = "`+a+`"`)
		want := `tunnel_address "` + a + `": use an IPv4 address such as 10.0.0.1`
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("tunnel_address %q: err %v, want one containing %q", a, err, want)
		}
	}
	if _, err := load(t, `tunnel_address = "10.0.0.1"`); err != nil {
		t.Errorf("tunnel_address 10.0.0.1: err %v, want nil", err)
	}
}

func TestLoadRejectsAHostListingANeedTwice(t *testing.T) {
	_, err := load(t, `[hosts.h]
peer = "`+peer+`"
needs = ["network", "agent", "network"]`)
	want := `host h: need "network" listed twice`
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("err %v, want one containing %q", err, want)
	}
}
