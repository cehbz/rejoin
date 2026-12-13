package source

import (
	"errors"
	"io/fs"
	"path/filepath"
)

// OnePasswordLogStart is 1Password's log as a tab finds it at start.
type OnePasswordLogStart struct {
	Lines   []string // every line so far, oldest first; none when Pending
	Current string   // the current file's path, to follow
	Offset  int64    // where to follow Current from
	Pending bool     // Current doesn't exist yet: follow it from 0 once it appears
}

// StartOnePasswordLog reads 1Password's log in dir as ReadOnePasswordLog
// does. When dir exists but holds no current file yet, it returns Pending,
// with Current to follow from offset 0, which Follow reads once the file
// appears. Any other failure, a missing dir included, is returned.
func StartOnePasswordLog(dir string) (OnePasswordLogStart, error) {
	lines, current, offset, err := ReadOnePasswordLog(dir)
	if err == nil {
		return OnePasswordLogStart{Lines: lines, Current: current, Offset: offset}, nil
	}
	current = filepath.Join(dir, CurrentOnePasswordLog)
	var pe *fs.PathError
	if errors.As(err, &pe) && pe.Path == current && errors.Is(err, fs.ErrNotExist) {
		return OnePasswordLogStart{Current: current, Pending: true}, nil
	}
	return OnePasswordLogStart{}, err
}
