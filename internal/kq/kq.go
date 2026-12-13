// Package kq wraps the kqueue calls the adapters share.
package kq

import "golang.org/x/sys/unix"

// Watch is one kqueue.
type Watch struct{ fd int }

// New opens a kqueue.
func New() (*Watch, error) {
	fd, err := unix.Kqueue()
	if err != nil {
		return nil, err
	}
	return &Watch{fd: fd}, nil
}

// Vnode watches an open file or directory for fflags (NOTE_WRITE, ...).
// Closing fd removes the watch.
func (w *Watch) Vnode(fd int, fflags uint32) error {
	var ev unix.Kevent_t
	unix.SetKevent(&ev, fd, unix.EVFILT_VNODE, unix.EV_ADD|unix.EV_CLEAR)
	ev.Fflags = fflags
	_, err := unix.Kevent(w.fd, []unix.Kevent_t{ev}, nil, nil)
	return err
}

// Proc watches a process for fflags (NOTE_EXIT, NOTE_FORK, NOTE_EXEC).
func (w *Watch) Proc(pid int, fflags uint32) error {
	var ev unix.Kevent_t
	unix.SetKevent(&ev, pid, unix.EVFILT_PROC, unix.EV_ADD|unix.EV_CLEAR)
	ev.Fflags = fflags
	_, err := unix.Kevent(w.fd, []unix.Kevent_t{ev}, nil, nil)
	return err
}

// Wait blocks until at least one event arrives.
func (w *Watch) Wait() ([]unix.Kevent_t, error) {
	events := make([]unix.Kevent_t, 16)
	for {
		n, err := unix.Kevent(w.fd, nil, events, nil)
		if err == unix.EINTR {
			continue
		}
		if err != nil {
			return nil, err
		}
		return events[:n], nil
	}
}

// Close closes the kqueue.
func (w *Watch) Close() { unix.Close(w.fd) }
