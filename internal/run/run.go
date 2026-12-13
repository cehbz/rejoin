// Package run runs msh for a connection and reports when its ssh login has
// finished and when it ends.
package run

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"syscall"

	"github.com/cehbz/rejoin/internal/kq"
	"golang.org/x/sys/unix"
)

// Runner runs `msh <host> <session>` through an interactive shell, since msh
// is a shell function, on the tab's terminal. Run and the hooks run on the
// event loop; the runner's goroutines reach the hooks through Post.
type Runner struct {
	Post          func(func())
	Before        func() error                 // before msh starts: stop reading keys, cooked mode
	Error         func(what string, err error) // msh didn't start
	LoginFinished func()
	Ended         func(status int)
	// LoginWatcher follows msh's process tree, as WatchLogin does, which it
	// is when nil.
	LoginWatcher func(root int) (bool, error)
}

// Run starts msh; LoginFinished and Ended follow through Post. When msh
// can't start, Error shows why and Ended follows with 127. A failed login
// watch panics through Post, since the login turn would otherwise be held
// for the whole mosh session.
func (r *Runner) Run(host, session string) {
	if err := r.Before(); err != nil {
		r.notStarted("handing the terminal to msh", err)
		return
	}
	shell := os.Getenv("SHELL")
	if shell == "" {
		shell = "/bin/zsh"
	}
	cmd := exec.Command(shell, "-ic", "msh "+host+" "+session)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Start(); err != nil {
		r.notStarted("starting msh", err)
		return
	}
	pid := cmd.Process.Pid
	watch := r.LoginWatcher
	if watch == nil {
		watch = WatchLogin
	}
	watched := make(chan struct{})
	go func() {
		defer close(watched)
		found, err := watch(pid)
		switch {
		case err != nil:
			r.Post(func() { panic(fmt.Sprintf("watching msh's login (pid %d): %v", pid, err)) })
		case found:
			r.Post(r.LoginFinished)
		}
	}()
	go func() {
		err := cmd.Wait()
		// The login watcher returns once msh has exited, so a
		// LoginFinished is always posted before Ended.
		<-watched
		r.Post(func() { r.Ended(ExitStatus(err)) })
	}()
}

// notStarted shows why msh didn't start and reports it ended. Run is on the
// loop, so Ended goes through a goroutine rather than a post from the loop.
func (r *Runner) notStarted(what string, err error) {
	r.Error(what, err)
	go r.Post(func() { r.Ended(127) })
}

// ExitStatus is a finished command's status, 128+signal when a signal ended
// it.
func ExitStatus(err error) int {
	if err == nil {
		return 0
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		if ws, ok := ee.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
			return 128 + int(ws.Signal())
		}
		return ee.ExitCode()
	}
	return 127
}

// WatchLogin follows the process tree under root and returns true once an ssh
// in it exits (the login has finished, successfully or not), false when root
// exits without one having exited. Only ssh counts: mosh's script runs a
// short-lived `mosh-client -c` to count colors before it forks ssh, and its
// ProxyCommand child isn't ssh. ssh is identified by its command name, which
// changes on exec, so an exec or fork event anywhere in the tree triggers a
// rescan of the whole tree; a process counts as ssh by its name at the last
// scan that found it. A process is watched before the rescan that follows, so
// an exec between a scan and its watch is seen by that rescan. An ssh that
// execs and exits between two scans is missed, and root's exit returns false.
func WatchLogin(root int) (bool, error) {
	w, err := kq.New()
	if err != nil {
		return false, err
	}
	defer w.Close()
	const fflags = unix.NOTE_EXIT | unix.NOTE_FORK | unix.NOTE_EXEC
	switch err := w.Proc(root, fflags); {
	case err == unix.ESRCH:
		return false, nil
	case err != nil:
		return false, err
	}
	watched := map[int]bool{root: true}
	named := map[int]string{}
	for {
		tree, err := descendants(root)
		if err != nil {
			return false, err
		}
		added := false
		for pid, comm := range tree {
			named[pid] = comm
			if watched[pid] {
				continue
			}
			err := w.Proc(pid, fflags)
			switch {
			case err == unix.ESRCH && comm == "ssh":
				return true, nil
			case err == unix.ESRCH:
				// exited since the scan; its parent's next event rescans
			case err != nil:
				return false, err
			default:
				watched[pid] = true
				added = true
			}
		}
		if added {
			continue
		}
		evs, err := w.Wait()
		if err != nil {
			return false, err
		}
		rootExited := false
		for _, ev := range evs {
			if ev.Fflags&unix.NOTE_EXIT == 0 {
				continue
			}
			switch pid := int(ev.Ident); {
			case named[pid] == "ssh":
				return true, nil
			case pid == root:
				rootExited = true
			}
		}
		if rootExited {
			return false, nil
		}
	}
}

// descendants maps root and every process under it to its command name.
func descendants(root int) (map[int]string, error) {
	procs, err := unix.SysctlKinfoProcSlice("kern.proc.all")
	if err != nil {
		return nil, err
	}
	children := map[int][]int{}
	comm := map[int]string{}
	for _, p := range procs {
		pid, ppid := int(p.Proc.P_pid), int(p.Eproc.Ppid)
		children[ppid] = append(children[ppid], pid)
		comm[pid] = cstring(p.Proc.P_comm[:])
	}
	out := map[int]string{}
	if _, ok := comm[root]; !ok {
		return out, nil
	}
	queue := []int{root}
	for len(queue) > 0 {
		pid := queue[0]
		queue = queue[1:]
		out[pid] = comm[pid]
		queue = append(queue, children[pid]...)
	}
	return out, nil
}

func cstring(b []byte) string {
	for i, c := range b {
		if c == 0 {
			return string(b[:i])
		}
	}
	return string(b)
}
