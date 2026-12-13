package turn

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const deadline = 5 * time.Second

// loop is a fake event loop: post queues a function, a goroutine runs them in
// order, and do runs one on it and waits.
type loop struct{ fns chan func() }

func newLoop() *loop {
	l := &loop{fns: make(chan func(), 64)}
	go func() {
		for fn := range l.fns {
			fn()
		}
	}()
	return l
}

func (l *loop) post(fn func()) { l.fns <- fn }

func (l *loop) do(fn func()) {
	done := make(chan struct{})
	l.fns <- func() { fn(); close(done) }
	<-done
}

func newTestQueue(t *testing.T) (*Queue, *loop, string, chan struct{}) {
	t.Helper()
	dir := t.TempDir()
	l := newLoop()
	granted := make(chan struct{}, 4)
	q, err := NewQueue(dir, l.post, func() { granted <- struct{}{} })
	if err != nil {
		t.Fatal(err)
	}
	return q, l, dir, granted
}

func expectGranted(t *testing.T, granted chan struct{}) {
	t.Helper()
	select {
	case <-granted:
	case <-time.After(deadline):
		t.Fatal("turn not granted, want granted")
	}
}

func TestALoneRequestIsGrantedAtOnce(t *testing.T) {
	q, l, _, granted := newTestQueue(t)
	l.do(func() { q.Request() })
	expectGranted(t, granted)
}

func TestARequestWaitsForALiveTicketWithALowerSeq(t *testing.T) {
	q, l, dir, granted := newTestQueue(t)
	other := filepath.Join(dir, fmt.Sprintf("%020d-%d", 1, os.Getppid()))
	if err := os.WriteFile(other, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	l.do(func() { q.Request() })
	select {
	case <-granted:
		t.Fatal("granted while an older live ticket exists, want waiting")
	case <-time.After(200 * time.Millisecond):
	}
	if err := os.Remove(other); err != nil {
		t.Fatal(err)
	}
	expectGranted(t, granted)
}

func TestADeadProcessTicketIsSkippedAndRemoved(t *testing.T) {
	q, l, dir, granted := newTestQueue(t)
	cmd := exec.Command("true")
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	dead := filepath.Join(dir, fmt.Sprintf("%020d-%d", 1, cmd.Process.Pid))
	if err := os.WriteFile(dead, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	l.do(func() { q.Request() })
	expectGranted(t, granted)
	if _, err := os.Stat(dead); !os.IsNotExist(err) {
		t.Errorf("dead ticket stat error %v, want not exist", err)
	}
}

func TestReleaseRemovesTheTicket(t *testing.T) {
	q, l, dir, granted := newTestQueue(t)
	l.do(func() { q.Request() })
	expectGranted(t, granted)
	l.do(q.Release)
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("%d files left after Release, want 0", len(entries))
	}
}

func TestClaimHelper(t *testing.T) {
	dir := os.Getenv("TURN_CLAIM_DIR")
	if dir == "" {
		t.Skip("helper for TestClaimIsExclusiveAcrossProcesses")
	}
	held, err := Claim(dir, "a")
	if err != nil {
		t.Fatal(err)
	}
	fmt.Printf("held=%v\n", held)
}

func TestClaimIsExclusiveAcrossProcesses(t *testing.T) {
	dir := t.TempDir()
	held, err := Claim(dir, "a")
	if err != nil {
		t.Fatal(err)
	}
	if !held {
		t.Fatal("first claim not held, want held")
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestClaimHelper$")
	cmd.Env = append(os.Environ(), "TURN_CLAIM_DIR="+dir)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("helper: %v\n%s", err, out)
	}
	if got := string(out); !strings.Contains(got, "held=false") {
		t.Errorf("second process's claim: %q, want held=false", got)
	}
}

// manual is an event loop the test drives itself: post only queues.
type manual struct{ fns chan func() }

func newManual() *manual { return &manual{fns: make(chan func(), 64)} }

func (m *manual) post(fn func()) { m.fns <- fn }

// drain runs posted functions until none arrives for quiet.
func (m *manual) drain(quiet time.Duration) {
	for {
		select {
		case fn := <-m.fns:
			fn()
		case <-time.After(quiet):
			return
		}
	}
}

func TestGrantIsDeliveredThroughPostAfterRequestReturns(t *testing.T) {
	m := newManual()
	grants := 0
	q, err := NewQueue(t.TempDir(), m.post, func() { grants++ })
	if err != nil {
		t.Fatal(err)
	}
	q.Request()
	if grants != 0 {
		t.Fatalf("granted called %d times inside Request, want 0", grants)
	}
	m.drain(500 * time.Millisecond)
	if grants != 1 {
		t.Errorf("granted called %d times through post, want 1", grants)
	}
}

func TestAGrantPendingAtReleaseDoesNotFireForTheNextTicket(t *testing.T) {
	m := newManual()
	dir := t.TempDir()
	grants := 0
	q, err := NewQueue(dir, m.post, func() { grants++ })
	if err != nil {
		t.Fatal(err)
	}
	q.Request()
	q.Release()
	older := filepath.Join(dir, fmt.Sprintf("%020d-%d", 1, os.Getppid()))
	if err := os.WriteFile(older, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	q.Request()
	m.drain(500 * time.Millisecond)
	if grants != 0 {
		t.Errorf("granted called %d times, want 0 (older live ticket holds the turn)", grants)
	}
}

func TestTheTurnPassesWhenTheHoldingProcessDies(t *testing.T) {
	q, l, dir, granted := newTestQueue(t)
	child := exec.Command("sleep", "30")
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { child.Process.Kill(); child.Wait() })
	held := filepath.Join(dir, fmt.Sprintf("%020d-%d", 1, child.Process.Pid))
	if err := os.WriteFile(held, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	l.do(func() { q.Request() })
	select {
	case <-granted:
		t.Fatal("granted while a live process holds the turn, want waiting")
	case <-time.After(200 * time.Millisecond):
	}
	if err := child.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	child.Wait()
	expectGranted(t, granted)
	if _, err := os.Stat(held); !os.IsNotExist(err) {
		t.Errorf("dead holder's ticket stat error %v, want not exist", err)
	}
}
