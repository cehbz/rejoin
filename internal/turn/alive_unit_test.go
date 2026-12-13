package turn

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/cehbz/rejoin/internal/kq"
	"golang.org/x/sys/unix"
)

// zombie starts a child that exits at once and returns its pid once it has
// exited, without reaping it; the child is reaped at cleanup.
func zombie(t *testing.T) int {
	t.Helper()
	cmd := exec.Command("sleep", "0.1")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cmd.Wait() })
	pid := cmd.Process.Pid
	w, err := kq.New()
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	// NOTE_EXIT fires at exit, before the parent reaps; ESRCH means the
	// child has already exited.
	if err := w.Proc(pid, unix.NOTE_EXIT); err != nil {
		if err != unix.ESRCH {
			t.Fatal(err)
		}
		return pid
	}
	if _, err := w.Wait(); err != nil {
		t.Fatal(err)
	}
	return pid
}

func TestAnExitedUnreapedProcessIsNotAlive(t *testing.T) {
	if alive(zombie(t)) {
		t.Error("alive(exited, unreaped child) = true, want false")
	}
	if !alive(os.Getpid()) {
		t.Error("alive(self) = false, want true")
	}
}

func TestAnExitedUnreapedProcessTicketIsSkippedAndRemoved(t *testing.T) {
	q, l, dir, granted := newTestQueue(t)
	held := filepath.Join(dir, fmt.Sprintf("%020d-%d", 1, zombie(t)))
	if err := os.WriteFile(held, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	l.do(func() { q.Request() })
	expectGranted(t, granted)
	if _, err := os.Stat(held); !os.IsNotExist(err) {
		t.Errorf("exited holder's ticket stat error %v, want not exist", err)
	}
}
