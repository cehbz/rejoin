package tty

import (
	"testing"

	"golang.org/x/sys/unix"
)

// The wake pipe isn't inherited by msh's shell, ssh or mosh-client.
func TestTheWakePipeIsCloseOnExec(t *testing.T) {
	r, w, err := wakePipe()
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(r)
	defer unix.Close(w)
	for name, fd := range map[string]int{"read end": r, "write end": w} {
		flags, err := unix.FcntlInt(uintptr(fd), unix.F_GETFD, 0)
		if err != nil {
			t.Fatal(err)
		}
		if flags&unix.FD_CLOEXEC == 0 {
			t.Errorf("wake pipe %s: FD_CLOEXEC not set", name)
		}
	}
}
