package source

import (
	"net"
	"syscall"

	"github.com/cehbz/rejoin/internal/rejoin"
	"golang.org/x/net/route"
	"golang.org/x/sys/unix"
)

// DefaultRoutes lists the IPv4 default routes, scoped or not, each with
// whether its interface is a tunnel (point-to-point, as utun is).
func DefaultRoutes() ([]rejoin.Route, error) {
	rib, err := route.FetchRIB(unix.AF_INET, route.RIBTypeRoute, 0)
	if err != nil {
		return nil, err
	}
	msgs, err := route.ParseRIB(route.RIBTypeRoute, rib)
	if err != nil {
		return nil, err
	}
	ifs, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	byIndex := make(map[int]net.Interface, len(ifs))
	for _, ifi := range ifs {
		byIndex[ifi.Index] = ifi
	}
	var out []rejoin.Route
	for _, m := range msgs {
		rm, ok := m.(*route.RouteMessage)
		if !ok || rm.Flags&unix.RTF_UP == 0 || !isDefault(rm.Addrs) {
			continue
		}
		ifi, ok := byIndex[rm.Index]
		if !ok {
			continue // its interface is gone, so the route is dead
		}
		out = append(out, rejoin.Route{Interface: ifi.Name, Tunnel: ifi.Flags&net.FlagPointToPoint != 0})
	}
	return out, nil
}

func isDefault(addrs []route.Addr) bool {
	if len(addrs) <= unix.RTAX_DST {
		return false
	}
	dst, ok := addrs[unix.RTAX_DST].(*route.Inet4Addr)
	if !ok || dst.IP != [4]byte{} {
		return false
	}
	if len(addrs) > unix.RTAX_NETMASK && addrs[unix.RTAX_NETMASK] != nil {
		if m, ok := addrs[unix.RTAX_NETMASK].(*route.Inet4Addr); ok && m.IP != [4]byte{} {
			return false
		}
	}
	return true
}

// InterfaceHolding names the interface holding addr, "" for none, and
// whether it is up.
func InterfaceHolding(addr string) (string, bool, error) {
	ifs, err := net.Interfaces()
	if err != nil {
		return "", false, err
	}
	for _, ifi := range ifs {
		addrs, err := ifi.Addrs()
		if err != nil {
			return "", false, err
		}
		for _, a := range addrs {
			if ipn, ok := a.(*net.IPNet); ok && ipn.IP.String() == addr {
				return ifi.Name, ifi.Flags&net.FlagUp != 0, nil
			}
		}
	}
	return "", false, nil
}

// WatchRoutes calls change on every routing or interface message. It blocks
// and returns only on an error.
func WatchRoutes(change func()) error {
	fd, err := routeSocket()
	if err != nil {
		return err
	}
	defer unix.Close(fd)
	buf := make([]byte, 4096)
	for {
		if _, err := unix.Read(fd, buf); err != nil {
			if err == unix.EINTR {
				continue
			}
			return err
		}
		change()
	}
}

// routeSocket opens a routing socket, close-on-exec so msh's processes don't
// inherit it. ForkLock keeps a concurrent fork from inheriting it before the
// flag is set, as package syscall does.
func routeSocket() (int, error) {
	syscall.ForkLock.RLock()
	defer syscall.ForkLock.RUnlock()
	fd, err := unix.Socket(unix.AF_ROUTE, unix.SOCK_RAW, unix.AF_UNSPEC)
	if err != nil {
		return 0, err
	}
	unix.CloseOnExec(fd)
	return fd, nil
}
