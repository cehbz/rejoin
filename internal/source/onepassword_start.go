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
	Missing bool     // the log's directory doesn't exist: nothing to read or follow
}

// StartOnePasswordLog reads 1Password's log in dir as ReadOnePasswordLog
// does. When dir exists but holds no current file yet, it returns Pending,
// with Current to follow from offset 0, which Follow reads once the file
// appears; when dir doesn't exist, it returns Missing. Any other failure is
// returned.
func StartOnePasswordLog(dir string) (OnePasswordLogStart, error) {
	lines, current, offset, err := ReadOnePasswordLog(dir)
	if err == nil {
		return OnePasswordLogStart{Lines: lines, Current: current, Offset: offset}, nil
	}
	current = filepath.Join(dir, CurrentOnePasswordLog)
	var pe *fs.PathError
	if errors.As(err, &pe) && errors.Is(err, fs.ErrNotExist) {
		switch pe.Path {
		case current:
			return OnePasswordLogStart{Current: current, Pending: true}, nil
		case dir:
			return OnePasswordLogStart{Missing: true}, nil
		}
	}
	return OnePasswordLogStart{}, err
}
