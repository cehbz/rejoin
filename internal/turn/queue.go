// Package turn shares the login queue and the connection claims between the
// rejoin processes of one user, through files in a directory.
package turn

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/cehbz/rejoin/internal/kq"
	"github.com/cehbz/rejoin/internal/rejoin"
	"github.com/cehbz/rejoin/internal/source"
	"golang.org/x/sys/unix"
)

// Queue is this process's place in the login queue: a ticket file named
// <seq>-<pid> in dir, seq being the request time in nanoseconds.
type Queue struct {
	dir      string
	post     func(func())
	granted  func()
	name     string
	ticket   rejoin.Ticket
	notified bool
	watching map[int]bool
}

// NewQueue watches dir and calls granted, from a check it posts, when this
// process's ticket comes to hold the turn after Request found it held
// elsewhere.
func NewQueue(dir string, post func(func()), granted func()) (*Queue, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	q := &Queue{dir: dir, post: post, granted: granted, watching: map[int]bool{}}
	go func() {
		err := source.WatchDir(dir, func() { post(q.check) })
		post(func() { panic(fmt.Sprintf("login queue watch on %s failed: %v", dir, err)) })
	}()
	return q, nil
}

// Request takes a ticket and reports whether it holds the turn at once.
func (q *Queue) Request() bool {
	q.Release()
	q.ticket = rejoin.Ticket{Seq: uint64(time.Now().UnixNano()), PID: os.Getpid()}
	q.name = fmt.Sprintf("%020d-%d", q.ticket.Seq, q.ticket.PID)
	q.notified = false
	f, err := os.OpenFile(filepath.Join(q.dir, q.name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		panic(fmt.Sprintf("taking a login ticket: %v", err))
	}
	f.Close()
	q.notified = q.holds()
	return q.notified
}

// Release gives the ticket back, held or still waiting.
func (q *Queue) Release() {
	if q.name == "" {
		return
	}
	removeTicket(filepath.Join(q.dir, q.name))
	q.name = ""
}

// removeTicket removes a ticket file; another process may have removed a
// dead ticket first, any other failure panics.
func removeTicket(path string) {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		panic(fmt.Sprintf("removing login ticket %s: %v", path, err))
	}
}

// check grants the turn when this ticket has come to hold it. It runs only
// through post: on a change in the queue's directory, or when the holder's
// process exits.
func (q *Queue) check() {
	if q.name == "" || q.notified || !q.holds() {
		return
	}
	q.notified = true
	q.granted()
}

// holds reads the queue, removing dead tickets, and reports whether this
// ticket holds the turn; when another does, it watches that ticket's process.
func (q *Queue) holds() bool {
	entries, err := os.ReadDir(q.dir)
	if err != nil {
		panic(fmt.Sprintf("reading the login queue: %v", err))
	}
	var tickets []rejoin.Ticket
	for _, e := range entries {
		t, err := parseTicket(e.Name())
		if err != nil {
			panic(fmt.Sprintf("login queue %s: %v", q.dir, err))
		}
		if !alive(t.PID) {
			removeTicket(filepath.Join(q.dir, e.Name()))
			continue
		}
		tickets = append(tickets, t)
	}
	holder, ok := rejoin.TurnHolder(tickets, alive)
	if ok && holder == q.ticket {
		return true
	}
	if ok && !q.watching[holder.PID] {
		q.watching[holder.PID] = true
		go func(pid int) {
			if err := watchExit(pid); err != nil {
				q.post(func() { panic(fmt.Sprintf("watching login holder pid %d: %v", pid, err)) })
				return
			}
			q.post(func() { delete(q.watching, pid); q.check() })
		}(holder.PID)
	}
	return false
}

func parseTicket(name string) (rejoin.Ticket, error) {
	seq, pid, ok := strings.Cut(name, "-")
	if !ok {
		return rejoin.Ticket{}, fmt.Errorf("file %q is not a ticket name <seq>-<pid>", name)
	}
	s, err := strconv.ParseUint(seq, 10, 64)
	if err != nil {
		return rejoin.Ticket{}, fmt.Errorf("ticket %q: %w", name, err)
	}
	p, err := strconv.Atoi(pid)
	if err != nil {
		return rejoin.Ticket{}, fmt.Errorf("ticket %q: %w", name, err)
	}
	return rejoin.Ticket{Seq: s, PID: p}, nil
}

// sZomb is p_stat for a process that has exited and not been reaped
// (SZOMB, <sys/proc.h>).
const sZomb = 5

// alive reports whether pid is running: an exited process its parent hasn't
// reaped yet is a zombie, which NOTE_EXIT can no longer be registered on, so
// it counts as dead.
func alive(pid int) bool {
	procs, err := unix.SysctlKinfoProcSlice("kern.proc.pid", pid)
	if err != nil {
		panic(fmt.Sprintf("reading process %d: %v", pid, err))
	}
	return len(procs) == 1 && procs[0].Proc.P_stat != sZomb
}

// watchExit returns nil when pid exits (at once if it already has) and an
// error when the watch cannot be made.
func watchExit(pid int) error {
	w, err := kq.New()
	if err != nil {
		return err
	}
	defer w.Close()
	if err := w.Proc(pid, unix.NOTE_EXIT); err != nil {
		if err == unix.ESRCH {
			return nil
		}
		return err
	}
	_, err = w.Wait()
	return err
}
