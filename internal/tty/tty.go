// Package tty owns the tab's terminal while msh isn't running: raw mode,
// keypresses and the status text.
package tty

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"syscall"

	"github.com/cehbz/rejoin/internal/rejoin"
	"golang.org/x/sys/unix"
	"golang.org/x/term"
)

// Terminal switches the tab between raw mode, while rejoin reads keys, and
// the mode it started in, for msh. Its methods run on the event loop.
type Terminal struct {
	fd      int
	cooked  *term.State
	last    string
	keysOn  bool
	enable  chan struct{}
	wakeR   int
	wakeW   int
	stopped chan struct{}
}

// Open saves the terminal's mode and starts the key reader, disabled; key is
// called through post for each keypress while enabled.
func Open(post func(func()), key func()) (*Terminal, error) {
	return open(int(os.Stdin.Fd()), post, key)
}

// open is Open on the terminal fd.
func open(fd int, post func(func()), key func()) (*Terminal, error) {
	st, err := term.GetState(fd)
	if err != nil {
		return nil, err
	}
	wakeR, wakeW, err := wakePipe()
	if err != nil {
		return nil, err
	}
	t := &Terminal{fd: fd, cooked: st, enable: make(chan struct{}), wakeR: wakeR, wakeW: wakeW, stopped: make(chan struct{})}
	go t.readKeys(post, key)
	return t, nil
}

// wakePipe is the pipe Release wakes the key reader through, close-on-exec
// so msh's processes don't inherit it. ForkLock keeps a concurrent fork from
// inheriting it before the flag is set, as package syscall does.
func wakePipe() (r, w int, err error) {
	var p [2]int
	syscall.ForkLock.RLock()
	defer syscall.ForkLock.RUnlock()
	if err := unix.Pipe(p[:]); err != nil {
		return 0, 0, err
	}
	unix.CloseOnExec(p[0])
	unix.CloseOnExec(p[1])
	return p[0], p[1], nil
}

// Own puts the terminal in raw mode and reads keys: rejoin owns it. Input
// already pending, typed while msh ran and left unread by it, is discarded
// first, so it doesn't start a reconnect.
func (t *Terminal) Own() error {
	if _, err := term.MakeRaw(t.fd); err != nil {
		return err
	}
	if !t.keysOn {
		// tcflush(fd, TCIFLUSH): TIOCFLUSH with FREAD (sys/fcntl.h), which
		// x/sys/unix doesn't define.
		const fread = 0x1
		if err := unix.IoctlSetPointerInt(t.fd, unix.TIOCFLUSH, fread); err != nil {
			return fmt.Errorf("discarding typed-ahead input: %w", err)
		}
		t.keysOn = true
		t.enable <- struct{}{}
	}
	return nil
}

// Release stops reading keys, so no byte meant for msh is taken, and puts the
// terminal back in its starting mode.
func (t *Terminal) Release() error {
	if t.keysOn {
		if _, err := unix.Write(t.wakeW, []byte{0}); err != nil {
			return fmt.Errorf("waking the key reader: %w", err)
		}
		<-t.stopped
		t.keysOn = false
	}
	t.last = ""
	return term.Restore(t.fd, t.cooked)
}

// Restore puts the terminal back in its starting mode without stopping the
// key reader, which Release waits on: for a process about to die, whose loop
// can no longer take the reader's posts.
func (t *Terminal) Restore() error { return term.Restore(t.fd, t.cooked) }

// readKeys reads stdin only between Own and Release.
func (t *Terminal) readKeys(post func(func()), key func()) {
	for range t.enable {
		t.readUntilWoken(post, key)
		t.stopped <- struct{}{}
	}
}

// readUntilWoken posts key for each read from the terminal until Release
// wakes it. Poll reports readiness without consuming, so nothing is read once
// Release has woken it. A failed read is shown in the tab and ends reading
// keys until the next Own.
func (t *Terminal) readUntilWoken(post func(func()), key func()) {
	buf := make([]byte, 64)
	reading := true
	for {
		fds := []unix.PollFd{{Fd: int32(t.wakeR), Events: unix.POLLIN}}
		if reading {
			fds = append(fds, unix.PollFd{Fd: int32(t.fd), Events: unix.POLLIN})
		}
		if _, err := unix.Poll(fds, -1); err != nil {
			if err == unix.EINTR {
				continue
			}
			panic(fmt.Sprintf("polling the terminal: %v", err))
		}
		if fds[0].Revents != 0 {
			if _, err := unix.Read(t.wakeR, buf); err != nil {
				panic(fmt.Sprintf("reading the key reader's wake pipe: %v", err))
			}
			return
		}
		if !reading || fds[1].Revents == 0 {
			continue
		}
		n, err := unix.Read(t.fd, buf)
		switch {
		case err == unix.EINTR:
		case err == nil && n > 0:
			post(key)
		default:
			if err == nil {
				err = io.EOF
			}
			reading = false
			post(func() { t.Error("reading keys", err) })
		}
	}
}

// Show prints the view's text when it differs from what was last printed,
// and only while rejoin owns the terminal: nothing is written while msh does.
func (t *Terminal) Show(name string, v rejoin.View) {
	s := Render(name, v)
	if !t.keysOn || s == "" || s == t.last {
		return
	}
	t.last = s
	write(s)
}

// Error prints an error in the tab.
func (t *Terminal) Error(what string, err error) {
	write(fmt.Sprintf("\r\nrejoin: %s: %v\r\n", what, err))
	t.last = ""
}

// write prints s on the tab; the tab is where errors are shown, so failing
// to write to it ends the process.
func write(s string) {
	if _, err := os.Stdout.WriteString(s); err != nil {
		panic(errors.Join(errors.New("writing to the terminal"), err))
	}
}

// Render is a view's text, lines ending \r\n, after the escape that sets the
// tab's title to the connection's status; only the title while the connection
// holds the login turn, and "" once it is connected.
func Render(name string, v rejoin.View) string {
	var b strings.Builder
	switch v.State {
	case rejoin.Refused:
		setTitle(&b, name, "open in another tab")
		fmt.Fprintf(&b, "\r\nrejoin: %s\r\n", v.Error)
	case rejoin.Waiting:
		switch {
		case len(v.Unmet) > 0:
			setTitle(&b, name, "waiting")
			fmt.Fprintf(&b, "\r\nrejoin %s: waiting for\r\n", name)
			for _, u := range v.Unmet {
				fmt.Fprintf(&b, "  %s: %s\r\n", u.Cause, u.Fix)
			}
			b.WriteString("press a key to retry\r\n")
		case v.Exited:
			setTitle(&b, name, fmt.Sprintf("msh exited %d", v.Exit))
			fmt.Fprintf(&b, "\r\nrejoin %s: msh exited %d; press a key to reconnect\r\n", name, v.Exit)
		default:
			setTitle(&b, name, "waiting")
			fmt.Fprintf(&b, "\r\nrejoin %s: press a key to connect\r\n", name)
		}
	case rejoin.Connecting:
		if v.AwaitingTurn {
			setTitle(&b, name, "another tab is logging in")
			fmt.Fprintf(&b, "\r\nrejoin %s: another tab is logging in\r\n", name)
		} else {
			// The connection holds the turn: msh is about to run or running.
			setTitle(&b, name, "logging in")
		}
	}
	return b.String()
}

// setTitle writes the OSC 2 escape that sets the tab's title to
// "<name>: <status>".
func setTitle(b *strings.Builder, name, status string) {
	fmt.Fprintf(b, "\x1b]2;%s: %s\a", name, status)
}
