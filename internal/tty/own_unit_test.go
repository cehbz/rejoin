package tty

import (
	"bytes"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
)

// openPTY opens a pseudo-terminal pair: the controller, where the test types,
// and the terminal, which rejoin owns.
func openPTY(t *testing.T) (controller, terminal int) {
	t.Helper()
	c, err := unix.Open("/dev/ptmx", unix.O_RDWR|unix.O_NOCTTY|unix.O_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { unix.Close(c) })
	if err := unix.IoctlSetInt(c, unix.TIOCPTYGRANT, 0); err != nil {
		t.Fatal("granting the pty:", err)
	}
	if err := unix.IoctlSetInt(c, unix.TIOCPTYUNLK, 0); err != nil {
		t.Fatal("unlocking the pty:", err)
	}
	var name [128]byte
	if _, _, errno := unix.Syscall(unix.SYS_IOCTL, uintptr(c), uintptr(unix.TIOCPTYGNAME), uintptr(unsafe.Pointer(&name[0]))); errno != 0 {
		t.Fatal("naming the pty:", errno)
	}
	path := string(name[:bytes.IndexByte(name[:], 0)])
	s, err := unix.Open(path, unix.O_RDWR|unix.O_NOCTTY|unix.O_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { unix.Close(s) })
	return c, s
}

// Keys typed while msh ran and left unread by it don't start a reconnect
// once rejoin owns the terminal again; a key typed after does.
func TestOwnDiscardsKeysTypedBeforeIt(t *testing.T) {
	c, s := openPTY(t)
	keys := make(chan struct{}, 16)
	term, err := open(s, func(f func()) { f() }, func() { keys <- struct{}{} })
	if err != nil {
		t.Fatal(err)
	}
	if _, err := unix.Write(c, []byte("typed ahead\n")); err != nil {
		t.Fatal(err)
	}
	if err := term.Own(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := term.Release(); err != nil {
			t.Error(err)
		}
	}()
	select {
	case <-keys:
		t.Fatal("a key typed before Own was read as a keypress")
	case <-time.After(200 * time.Millisecond):
	}
	if _, err := unix.Write(c, []byte("k")); err != nil {
		t.Fatal(err)
	}
	select {
	case <-keys:
	case <-time.After(5 * time.Second):
		t.Fatal("a key typed after Own was not read")
	}
}
