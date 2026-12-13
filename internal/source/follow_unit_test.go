package source

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func startFollow(t *testing.T, path string, offset int64) chan string {
	t.Helper()
	lines := make(chan string, 64)
	go func() {
		if err := Follow(path, offset, func(s string) { lines <- s }); err != nil {
			t.Errorf("Follow returned: %v", err)
		}
	}()
	return lines
}

func expect(t *testing.T, lines chan string, want string) {
	t.Helper()
	select {
	case got := <-lines:
		if got != want {
			t.Fatalf("got line %q, want %q", got, want)
		}
	case <-time.After(5 * time.Second):
		t.Fatalf("no line %q within the deadline", want)
	}
}

func appendTo(t *testing.T, path, s string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.WriteString(s); err != nil {
		t.Fatal(err)
	}
}

func TestFollowDeliversAppendedLinesAndAPartialLineOnceCompleted(t *testing.T) {
	path := filepath.Join(t.TempDir(), "log")
	appendTo(t, path, "old\n")
	lines := startFollow(t, path, 4)
	appendTo(t, path, "one\ntw")
	expect(t, lines, "one")
	select {
	case got := <-lines:
		t.Fatalf("partial line delivered early: %q", got)
	case <-time.After(100 * time.Millisecond):
	}
	appendTo(t, path, "o\n")
	expect(t, lines, "two")
}

func TestFollowReadsARenamedAwayFilesReplacementFromItsStart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "log")
	appendTo(t, path, "")
	lines := startFollow(t, path, 0)
	appendTo(t, path, "before\n")
	expect(t, lines, "before")
	if err := os.Rename(path, path+".1"); err != nil {
		t.Fatal(err)
	}
	appendTo(t, path, "after\nagain\n")
	expect(t, lines, "after")
	expect(t, lines, "again")
}

func TestFollowReadsARecreatedFileFromItsStart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "log")
	appendTo(t, path, "")
	lines := startFollow(t, path, 0)
	appendTo(t, path, "before\n")
	expect(t, lines, "before")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	appendTo(t, path, "fresh\n")
	expect(t, lines, "fresh")
}

func TestReadFromLastReturnsLinesFromTheLastMarkerLine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "log")
	appendTo(t, path, "a\nSTART 1\nb\nSTART 2\nc\n")
	got, size, err := ReadFromLast(path, "START")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"START 2", "c"}; !reflect.DeepEqual(got, want) {
		t.Errorf("lines = %q, want %q", got, want)
	}
	if size != 22 {
		t.Errorf("size = %d, want 22", size)
	}
}

func TestReadFromLastReturnsAllLinesWithNoMarker(t *testing.T) {
	path := filepath.Join(t.TempDir(), "log")
	appendTo(t, path, "a\nb\n")
	got, _, err := ReadFromLast(path, "START")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"a", "b"}; !reflect.DeepEqual(got, want) {
		t.Errorf("lines = %q, want %q", got, want)
	}
}

func TestReadFromLastLeavesATrailingPartialLineForFollow(t *testing.T) {
	path := filepath.Join(t.TempDir(), "log")
	appendTo(t, path, "a\nb\npart")
	got, offset, err := ReadFromLast(path, "START")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"a", "b"}; !reflect.DeepEqual(got, want) {
		t.Errorf("lines = %q, want %q", got, want)
	}
	if offset != 4 {
		t.Errorf("offset = %d, want 4", offset)
	}
	lines := startFollow(t, path, offset)
	appendTo(t, path, "ial\n")
	expect(t, lines, "partial")
}

func TestFollowRereadsAFileTruncatedInPlaceFromItsStart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "log")
	appendTo(t, path, "")
	lines := startFollow(t, path, 0)
	appendTo(t, path, "a long line before truncation\npart")
	expect(t, lines, "a long line before truncation")
	if err := os.Truncate(path, 0); err != nil {
		t.Fatal(err)
	}
	appendTo(t, path, "short\n")
	expect(t, lines, "short")
}
