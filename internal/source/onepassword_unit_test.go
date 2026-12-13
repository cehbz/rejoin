package source

import (
	"net"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func writeFile(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestReadOnePasswordLogReadsRotatedFilesNumericallyThenCurrent(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "1Password_r00010.log", "ten\n")
	writeFile(t, dir, "1Password_r00009.log", "nine\n")
	writeFile(t, dir, CurrentOnePasswordLog, "current\n")
	writeFile(t, dir, "other.log", "ignored\n")
	lines, current, offset, err := ReadOnePasswordLog(dir)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"nine", "ten", "current"}; !reflect.DeepEqual(lines, want) {
		t.Errorf("lines %q, want %q", lines, want)
	}
	if want := filepath.Join(dir, CurrentOnePasswordLog); current != want {
		t.Errorf("current %q, want %q", current, want)
	}
	if offset != int64(len("current\n")) {
		t.Errorf("offset %d, want %d", offset, len("current\n"))
	}
}

func TestReadOnePasswordLogLeavesATrailingPartialLineToFollow(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, CurrentOnePasswordLog, "one\ntwo\nLock state ch")
	lines, _, offset, err := ReadOnePasswordLog(dir)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"one", "two"}; !reflect.DeepEqual(lines, want) {
		t.Errorf("lines %q, want %q", lines, want)
	}
	if offset != int64(len("one\ntwo\n")) {
		t.Errorf("offset %d, want %d", offset, len("one\ntwo\n"))
	}
}

func TestReadOnePasswordLogFailsWithoutACurrentFile(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "1Password_r00001.log", "old\n")
	if _, _, _, err := ReadOnePasswordLog(dir); err == nil {
		t.Error("no error for a missing current file")
	}
}

func TestSocketAccepts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s")
	l, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	if !SocketAccepts(path) {
		t.Error("listening socket not accepted")
	}
	l.Close()
	if SocketAccepts(path) {
		t.Error("closed socket accepted")
	}
}

func TestWatchDirCallsChangeWhenAFileIsCreated(t *testing.T) {
	dir := t.TempDir()
	changed := make(chan struct{}, 8)
	go func() {
		if err := WatchDir(dir, func() { changed <- struct{}{} }); err != nil {
			t.Errorf("WatchDir returned: %v", err)
		}
	}()
	// The watch may not be registered yet; create files until one is seen.
	// Blocking wait on the channel with a deadline, creating once per round.
	for i := 0; ; i++ {
		writeFile(t, dir, "f"+string(rune('a'+i)), "x")
		select {
		case <-changed:
			return
		case <-time.After(200 * time.Millisecond):
			if i > 20 {
				t.Fatal("no change within the deadline")
			}
		}
	}
}
