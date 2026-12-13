package run

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A login watch that fails panics through the event loop, naming the error,
// before msh is reported ended, rather than leaving the login unfinished.
func TestAFailedLoginWatchPanicsThroughTheLoop(t *testing.T) {
	shell := filepath.Join(t.TempDir(), "shell")
	if err := os.WriteFile(shell, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SHELL", shell)

	events := make(chan func(), 8)
	var got []string
	r := &Runner{
		Post:          func(f func()) { events <- f },
		Before:        func() error { return nil },
		Error:         func(what string, err error) { got = append(got, fmt.Sprintf("error %s: %v", what, err)) },
		LoginFinished: func() { got = append(got, "login finished") },
		Ended:         func(status int) { got = append(got, fmt.Sprintf("ended %d", status)) },
		LoginWatcher:  func(int) (bool, error) { return false, errors.New("kqueue exhausted") },
	}
	r.Run("host", "0")
	var panicked any
	for panicked == nil && len(got) == 0 {
		select {
		case f := <-events:
			func() {
				defer func() { panicked = recover() }()
				f()
			}()
		case <-time.After(10 * time.Second):
			t.Fatal("nothing posted within 10 s")
		}
	}
	msg := fmt.Sprint(panicked)
	if panicked == nil || !strings.Contains(msg, "kqueue exhausted") {
		t.Errorf("first event: panic %v, events %v; want a panic naming the watch error", panicked, got)
	}
}
