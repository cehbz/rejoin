package run

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/cehbz/rejoin/internal/kq"
	"golang.org/x/sys/unix"
)

// TestMain lets a copy of the test binary stand in for mosh-client or ssh,
// running for the duration in RUN_TEST_FAKE_FOR: a copied /bin/sleep is a
// platform binary and is killed at exec outside /bin.
func TestMain(m *testing.M) {
	if d := os.Getenv("RUN_TEST_FAKE_FOR"); d != "" {
		dur, err := time.ParseDuration(d)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		time.Sleep(dur)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// fake copies the test binary into a temporary directory under name, so its
// process has that command name, and returns its path.
func fake(t *testing.T, name string) string {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, b, 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestExitStatus(t *testing.T) {
	if got := ExitStatus(nil); got != 0 {
		t.Errorf("nil: %d, want 0", got)
	}
	if got := ExitStatus(exec.Command("sh", "-c", "exit 3").Run()); got != 3 {
		t.Errorf("exit 3: %d, want 3", got)
	}
	if got := ExitStatus(exec.Command("sh", "-c", "kill -TERM $$").Run()); got != 143 {
		t.Errorf("killed by SIGTERM: %d, want 143", got)
	}
}

type login struct {
	found bool
	err   error
}

// watch starts cmd in its own process group, runs WatchLogin on it and reaps
// it as the runner does, and returns WatchLogin's result, failing after a
// deadline. The group is killed when the test ends, so no process the test
// started outlives it.
func watch(t *testing.T, cmd *exec.Cmd) login {
	t.Helper()
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	reaped := make(chan struct{})
	go func() {
		cmd.Wait()
		close(reaped)
	}()
	t.Cleanup(func() {
		// darwin's kill fails with EPERM on a group whose only member is an
		// unreaped zombie, and with ESRCH once it has been reaped.
		err := unix.Kill(-cmd.Process.Pid, unix.SIGKILL)
		if err != nil && err != unix.EPERM && err != unix.ESRCH {
			t.Errorf("killing the test's process group: %v", err)
		}
		<-reaped
	})
	done := make(chan login, 1)
	go func() {
		found, err := WatchLogin(cmd.Process.Pid)
		done <- login{found, err}
	}()
	select {
	case l := <-done:
		return l
	case <-time.After(10 * time.Second):
		t.Fatal("WatchLogin did not return")
		return login{}
	}
}

func TestWatchLoginIsFalseWhenTheTreeExitsWithoutSsh(t *testing.T) {
	l := watch(t, exec.Command("sh", "-c", "sleep 0.2"))
	if l.found || l.err != nil {
		t.Errorf("WatchLogin = %v, %v; want false, nil", l.found, l.err)
	}
}

// mosh's script runs `mosh-client -c` to count colors before ssh starts; a
// mosh that dies before ssh, as on a failed host lookup, hasn't logged in.
func TestWatchLoginIsFalseWhenOnlyMoshClientRuns(t *testing.T) {
	cmd := exec.Command("sh", "-c", "RUN_TEST_FAKE_FOR=0.1s "+fake(t, "mosh-client")+"; true")
	l := watch(t, cmd)
	if l.found || l.err != nil {
		t.Errorf("WatchLogin = %v, %v; want false, nil", l.found, l.err)
	}
}

// The login finishes when ssh exits, not when the color-counting mosh-client
// that runs before it does. The trailing command keeps sh from exec'ing ssh
// in its own process, so ssh runs as a forked child that execs, as in mosh's
// script.
func TestWatchLoginIsTrueOnceSshExits(t *testing.T) {
	const sshRuns = time.Second
	cmd := exec.Command("sh", "-c",
		"RUN_TEST_FAKE_FOR=0.1s "+fake(t, "mosh-client")+"; "+
			"RUN_TEST_FAKE_FOR="+sshRuns.String()+" "+fake(t, "ssh")+"; true")
	start := time.Now()
	l := watch(t, cmd)
	if !l.found || l.err != nil {
		t.Errorf("WatchLogin = %v, %v; want true, nil", l.found, l.err)
	}
	if took := time.Since(start); took < sshRuns {
		t.Errorf("WatchLogin returned after %v, before ssh exited (it runs %v)", took, sshRuns)
	}
}

// A login watcher that reports the login finished only after msh has exited
// still has it reported before msh is reported ended. The injected watcher
// waits for msh's root process to exit, then for the first post, which on a
// runner that doesn't order the two is Ended, or for a grace period, then
// reports the login finished.
func TestRunnerReportsTheLoginFinishedBeforeMshEnded(t *testing.T) {
	shell := filepath.Join(t.TempDir(), "shell")
	script := "#!/bin/sh\nexec " + fake(t, "mosh-client") + "\n"
	if err := os.WriteFile(shell, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SHELL", shell)
	t.Setenv("RUN_TEST_FAKE_FOR", "0s")

	events := make(chan func(), 8)
	posted := make(chan struct{})
	var once sync.Once
	var got []string
	ended := false
	r := &Runner{
		Post: func(f func()) {
			once.Do(func() { close(posted) })
			events <- f
		},
		Before:        func() error { return nil },
		Error:         func(what string, err error) { t.Errorf("Error(%s, %v)", what, err) },
		LoginFinished: func() { got = append(got, "login finished") },
		Ended:         func(status int) { got = append(got, fmt.Sprintf("ended %d", status)); ended = true },
		LoginWatcher: func(root int) (bool, error) {
			if err := waitExit(root); err != nil {
				return false, err
			}
			select {
			case <-posted:
			case <-time.After(500 * time.Millisecond):
			}
			return true, nil
		},
	}
	r.Run("host", "0")
	for !ended {
		select {
		case f := <-events:
			f()
		case <-time.After(10 * time.Second):
			t.Fatalf("msh not reported ended; events %v", got)
		}
	}
	if want := []string{"login finished", "ended 0"}; !reflect.DeepEqual(got, want) {
		t.Errorf("events %v, want %v", got, want)
	}
}

// waitExit returns once pid has exited, at once if it already has.
func waitExit(pid int) error {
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
