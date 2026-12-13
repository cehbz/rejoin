// Package source reads the Mac-side state rejoin's needs are worked out from,
// and reports its changes as events.
package source

import (
	"bufio"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/cehbz/rejoin/internal/kq"
	"golang.org/x/sys/unix"
)

// Follow calls line for each complete line appended to path after offset,
// and keeps following the path when its file is renamed, deleted or
// replaced, reading a replacement from its start. A file truncated in place is
// read again from its start once a write finds it shorter than the read
// position. It blocks and returns only on an error.
func Follow(path string, offset int64, line func(string)) error {
	w, err := kq.New()
	if err != nil {
		return err
	}
	defer w.Close()
	dir, err := os.Open(filepath.Dir(path))
	if err != nil {
		return err
	}
	defer dir.Close()
	if err := w.Vnode(int(dir.Fd()), unix.NOTE_WRITE); err != nil {
		return err
	}

	var f *os.File
	var partial []byte
	defer func() {
		if f != nil {
			f.Close()
		}
	}()
	open := func(off int64) error {
		nf, err := os.Open(path)
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return err
		}
		if _, err := nf.Seek(off, io.SeekStart); err != nil {
			nf.Close()
			return err
		}
		if err := w.Vnode(int(nf.Fd()), unix.NOTE_WRITE|unix.NOTE_EXTEND|unix.NOTE_DELETE|unix.NOTE_RENAME); err != nil {
			nf.Close()
			return err
		}
		f = nf
		return nil
	}
	// rewindIfTruncated reads a file truncated in place again from its start,
	// dropping the partial line read before the truncation.
	rewindIfTruncated := func() error {
		pos, err := f.Seek(0, io.SeekCurrent)
		if err != nil {
			return err
		}
		st, err := f.Stat()
		if err != nil {
			return err
		}
		if st.Size() >= pos {
			return nil
		}
		partial = partial[:0]
		_, err = f.Seek(0, io.SeekStart)
		return err
	}
	drain := func() error {
		chunk := make([]byte, 64*1024)
		for {
			n, err := f.Read(chunk)
			partial = append(partial, chunk[:n]...)
			for {
				i := bytes.IndexByte(partial, '\n')
				if i < 0 {
					break
				}
				line(strings.TrimRight(string(partial[:i]), "\r"))
				partial = partial[i+1:]
			}
			if err == io.EOF || (err == nil && n == 0) {
				return nil
			}
			if err != nil {
				return err
			}
		}
	}
	replaced := func() bool {
		cur, err := os.Stat(path)
		if err != nil {
			return true
		}
		mine, err := f.Stat()
		return err != nil || !os.SameFile(cur, mine)
	}

	if err := open(offset); err != nil {
		return err
	}
	for {
		if f == nil {
			if err := open(0); err != nil {
				return err
			}
		}
		if f != nil {
			if err := rewindIfTruncated(); err != nil {
				return err
			}
			if err := drain(); err != nil {
				return err
			}
			if replaced() {
				if err := drain(); err != nil {
					return err
				}
				f.Close()
				f = nil
				partial = partial[:0]
				continue
			}
		}
		if _, err := w.Wait(); err != nil {
			return err
		}
	}
}

// ReadFromLast returns the complete lines of path from the last line
// containing marker to the end (all lines when none does) and the offset just
// after the last newline, to follow from. A trailing line without its newline
// yet is left for Follow, which delivers it whole once completed.
func ReadFromLast(path, marker string) ([]string, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, 0, err
	}
	defer f.Close()
	var lines []string
	var offset int64
	r := bufio.NewReader(f)
	for {
		text, err := r.ReadString('\n')
		if err == io.EOF {
			return lines, offset, nil
		}
		if err != nil {
			return nil, 0, err
		}
		offset += int64(len(text))
		text = strings.TrimRight(text, "\r\n")
		if strings.Contains(text, marker) {
			lines = lines[:0]
		}
		lines = append(lines, text)
	}
}
