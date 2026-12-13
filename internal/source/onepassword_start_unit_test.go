package source

import (
	"errors"
	"io/fs"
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

func TestStartOnePasswordLogFailsWithoutItsDirectory(t *testing.T) {
	_, err := StartOnePasswordLog(filepath.Join(t.TempDir(), "absent"))
	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("err = %v, want one wrapping fs.ErrNotExist", err)
	}
}
