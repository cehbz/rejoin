package source

import (
	"os"

	"github.com/cehbz/rejoin/internal/kq"
	"golang.org/x/sys/unix"
)

// WatchDir calls change whenever an entry of dir is added, removed or
// renamed. It blocks and returns only on an error.
func WatchDir(dir string, change func()) error {
	w, err := kq.New()
	if err != nil {
		return err
	}
	defer w.Close()
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	if err := w.Vnode(int(d.Fd()), unix.NOTE_WRITE); err != nil {
		return err
	}
	for {
		if _, err := w.Wait(); err != nil {
			return err
		}
		change()
	}
}
