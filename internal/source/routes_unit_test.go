package source

import (
	"testing"

	"golang.org/x/net/route"
	"golang.org/x/sys/unix"
)

func addrs(dst, mask *route.Inet4Addr) []route.Addr {
	a := make([]route.Addr, unix.RTAX_NETMASK+1)
	if dst != nil {
		a[unix.RTAX_DST] = dst
	}
	if mask != nil {
		a[unix.RTAX_NETMASK] = mask
	}
	return a
}

func TestIsDefault(t *testing.T) {
	zero := &route.Inet4Addr{}
	for _, c := range []struct {
		name string
		in   []route.Addr
		want bool
	}{
		{"0.0.0.0 with no mask", addrs(zero, nil), true},
		{"0.0.0.0 with mask 0.0.0.0", addrs(zero, &route.Inet4Addr{}), true},
		{"10.0.0.0/8", addrs(&route.Inet4Addr{IP: [4]byte{10}}, &route.Inet4Addr{IP: [4]byte{255}}), false},
		{"0.0.0.0 with a non-zero mask", addrs(zero, &route.Inet4Addr{IP: [4]byte{255}}), false},
	} {
		if got := isDefault(c.in); got != c.want {
			t.Errorf("%s: isDefault = %v, want %v", c.name, got, c.want)
		}
	}
}
