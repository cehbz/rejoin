package turn

import (
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

var claimed []*os.File

// Claim takes the exclusive lock dir/name.lock for the rest of the process's
// life; held is false when another process holds it. The OS releases the
// lock when the process exits, however it exits.
func Claim(dir, name string) (bool, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return false, err
	}
	f, err := os.OpenFile(filepath.Join(dir, name+".lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return false, err
	}
	if err := unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		f.Close()
		if err == unix.EWOULDBLOCK {
			return false, nil
		}
		return false, err
	}
	claimed = append(claimed, f)
	return true, nil
}
