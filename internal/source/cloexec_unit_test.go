package source

import (
	"testing"

	"golang.org/x/sys/unix"
)

// The routing socket isn't inherited by msh's shell, ssh or mosh-client.
func TestTheRoutingSocketIsCloseOnExec(t *testing.T) {
	fd, err := routeSocket()
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(fd)
	flags, err := unix.FcntlInt(uintptr(fd), unix.F_GETFD, 0)
	if err != nil {
		t.Fatal(err)
	}
	if flags&unix.FD_CLOEXEC == 0 {
		t.Error("routing socket: FD_CLOEXEC not set")
	}
}
