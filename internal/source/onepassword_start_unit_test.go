package source

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestStartOnePasswordLogReadsAnExistingLog(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "1Password_r00001.log", "old\n")
	writeFile(t, dir, CurrentOnePasswordLog, "current\n")
	got, err := StartOnePasswordLog(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := OnePasswordLogStart{
		Lines:   []string{"old", "current"},
		Current: filepath.Join(dir, CurrentOnePasswordLog),
		Offset:  int64(len("current\n")),
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

// A log directory without its current file is followed, and the file is
// read from its start once it appears.
func TestStartOnePasswordLogFollowsACurrentFileThatAppearsLater(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "1Password_r00001.log", "old\n")
	got, err := StartOnePasswordLog(dir)
	want := OnePasswordLogStart{Current: filepath.Join(dir, CurrentOnePasswordLog), Pending: true}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, %v; want %+v, nil", got, err, want)
	}
	lines := startFollow(t, got.Current, got.Offset)
	writeFile(t, dir, CurrentOnePasswordLog, "[client:typescript] Client starting.\n")
	expect(t, lines, "[client:typescript] Client starting.")
}

// A missing directory is a missing log, with nothing to follow.
func TestStartOnePasswordLogReportsAMissingDirectory(t *testing.T) {
	got, err := StartOnePasswordLog(filepath.Join(t.TempDir(), "absent"))
	if want := (OnePasswordLogStart{Missing: true}); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, %v; want %+v, nil", got, err, want)
	}
}

func TestStartOnePasswordLogFailsOnAnUnreadableCurrentFile(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, CurrentOnePasswordLog, "current\n")
	if err := os.Chmod(filepath.Join(dir, CurrentOnePasswordLog), 0); err != nil {
		t.Fatal(err)
	}
	if _, err := StartOnePasswordLog(dir); !errors.Is(err, fs.ErrPermission) {
		t.Errorf("err = %v, want one wrapping fs.ErrPermission", err)
	}
}
