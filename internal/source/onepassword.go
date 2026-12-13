package source

import (
	"bufio"
	"io"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

var rotated = regexp.MustCompile(`^1Password_r(\d+)\.log$`)

// CurrentOnePasswordLog is the name of the log file 1Password writes to.
const CurrentOnePasswordLog = "1Password_rCURRENT.log"

// ReadOnePasswordLog returns every line of 1Password's rotated log files,
// oldest first, then of the current one, with the current file's path and
// the offset just after its last newline, to follow from. A trailing line
// without its newline yet is left for Follow, which delivers it whole once
// completed. It fails when the directory or the current file can't be read.
func ReadOnePasswordLog(dir string) ([]string, string, int64, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, "", 0, err
	}
	type numbered struct {
		n    int
		name string
	}
	var old []numbered
	for _, e := range entries {
		if m := rotated.FindStringSubmatch(e.Name()); m != nil {
			n, err := strconv.Atoi(m[1])
			if err != nil {
				return nil, "", 0, err
			}
			old = append(old, numbered{n, e.Name()})
		}
	}
	sort.Slice(old, func(i, j int) bool { return old[i].n < old[j].n })
	var lines []string
	for _, o := range old {
		l, _, err := readCompleteLines(filepath.Join(dir, o.name))
		if err != nil {
			return nil, "", 0, err
		}
		lines = append(lines, l...)
	}
	current := filepath.Join(dir, CurrentOnePasswordLog)
	l, offset, err := readCompleteLines(current)
	if err != nil {
		return nil, "", 0, err
	}
	return append(lines, l...), current, offset, nil
}

// readCompleteLines returns the newline-terminated lines of path and the
// offset just after the last newline.
func readCompleteLines(path string) ([]string, int64, error) {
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
		lines = append(lines, strings.TrimRight(text, "\r\n"))
	}
}

// SocketAccepts reports whether the unix socket at path accepts a
// connection. It sends nothing on it.
func SocketAccepts(path string) bool {
	c, err := net.DialTimeout("unix", path, time.Second)
	if err != nil {
		return false
	}
	c.Close()
	return true
}
