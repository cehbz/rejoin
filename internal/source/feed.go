package source

import "fmt"

// FailableNeed is a need a source's failure is recorded on.
type FailableNeed interface {
	SourceFailed(error)
}

// Feed is one source a tab watches, feeding its needs: read, then watched on
// a goroutine of its own until the watch fails, and read and watched again by
// Start once it has. Start and the callbacks run on the event loop; the watch
// reaches it through Post.
type Feed struct {
	Post func(func())
	// Reading and Watching name the read and the watch in their failures:
	// "reading the wireguard-go log", "following the wireguard-go log".
	Reading, Watching string
	// Read reads the source, feeding its needs, and returns its watch, which
	// blocks and returns only on an error; nil when there is nothing to watch.
	Read func() (watch func() error, err error)
	// Needs are the needs the source feeds, each failure recorded on all.
	Needs []FailableNeed
	// Unshown shows a failure when the source feeds no need.
	Unshown func(what string, err error)
	// Changed follows a watch's failure once it is recorded.
	Changed func()

	running bool
}

// Start reads the source and starts its watch, unless its watch is running.
// A failed read is recorded only, since Start's caller works out the needs
// afterwards; a failed watch is recorded, then Changed follows.
func (f *Feed) Start() {
	if f.running {
		return
	}
	watch, err := f.Read()
	if err != nil {
		f.failed(f.Reading, err)
		return
	}
	if watch == nil {
		return
	}
	f.running = true
	go func() {
		err := watch()
		f.Post(func() {
			f.running = false
			f.failed(f.Watching, err)
			f.Changed()
		})
	}()
}

// failed records what failed, and why, on every need the source feeds.
func (f *Feed) failed(what string, err error) {
	if len(f.Needs) == 0 {
		f.Unshown(what, err)
		return
	}
	for _, n := range f.Needs {
		n.SourceFailed(fmt.Errorf("%s: %w", what, err))
	}
}
