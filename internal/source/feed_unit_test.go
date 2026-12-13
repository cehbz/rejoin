package source

import (
	"errors"
	"reflect"
	"testing"
	"time"
)

type recordingNeed struct{ failures []string }

func (n *recordingNeed) SourceFailed(err error) { n.failures = append(n.failures, err.Error()) }

// feedRig is a Feed whose watch blocks until the test fails it.
type feedRig struct {
	f       *Feed
	posts   chan func()
	reads   int
	readErr error
	watches int
	stop    chan error
	changed int
	unshown []string
}

func newFeedRig(needs ...FailableNeed) *feedRig {
	r := &feedRig{posts: make(chan func(), 8), stop: make(chan error)}
	r.f = &Feed{
		Post:     func(f func()) { r.posts <- f },
		Reading:  "reading the log",
		Watching: "following the log",
		Read: func() (func() error, error) {
			r.reads++
			if r.readErr != nil {
				return nil, r.readErr
			}
			return func() error { return <-r.stop }, nil
		},
		Needs:   needs,
		Unshown: func(what string, err error) { r.unshown = append(r.unshown, what+": "+err.Error()) },
		Changed: func() { r.changed++ },
	}
	return r
}

// failWatch ends the watch with err and runs what it posts, as the loop would.
func (r *feedRig) failWatch(t *testing.T, err error) {
	t.Helper()
	select {
	case r.stop <- err:
	case <-time.After(5 * time.Second):
		t.Fatal("no watch running to fail")
	}
	select {
	case f := <-r.posts:
		f()
	case <-time.After(5 * time.Second):
		t.Fatal("the watch's failure wasn't posted")
	}
}

func TestFeedRecordsAFailedReadOnEveryNeedAndReadsAgainOnTheNextStart(t *testing.T) {
	a, b := &recordingNeed{}, &recordingNeed{}
	r := newFeedRig(a, b)
	r.readErr = errors.New("permission denied")
	r.f.Start()
	want := []string{"reading the log: permission denied"}
	if !reflect.DeepEqual(a.failures, want) || !reflect.DeepEqual(b.failures, want) {
		t.Errorf("failures %q and %q, want %q on each", a.failures, b.failures, want)
	}
	if r.changed != 0 {
		t.Errorf("Changed called %d times after a failed read, want 0", r.changed)
	}
	r.readErr = nil
	r.f.Start()
	if r.reads != 2 {
		t.Errorf("%d reads, want 2: a failed read leaves the source to read again", r.reads)
	}
}

func TestFeedRecordsAFailedWatchThenReadsAndWatchesAgainOnTheNextStart(t *testing.T) {
	n := &recordingNeed{}
	r := newFeedRig(n)
	r.f.Start()
	r.f.Start()
	if r.reads != 1 {
		t.Fatalf("%d reads while the watch runs, want 1", r.reads)
	}
	r.failWatch(t, errors.New("input/output error"))
	if want := []string{"following the log: input/output error"}; !reflect.DeepEqual(n.failures, want) {
		t.Errorf("failures %q, want %q", n.failures, want)
	}
	if r.changed != 1 {
		t.Errorf("Changed called %d times after the watch failed, want 1", r.changed)
	}
	r.f.Start()
	if r.reads != 2 {
		t.Fatalf("%d reads after the watch failed, want 2", r.reads)
	}
	r.failWatch(t, errors.New("bad file descriptor"))
	if want := []string{"following the log: input/output error", "following the log: bad file descriptor"}; !reflect.DeepEqual(n.failures, want) {
		t.Errorf("failures %q, want %q: the restarted watch's failure re-recorded", n.failures, want)
	}
}

func TestFeedWithNothingToWatchReadsAgainOnTheNextStart(t *testing.T) {
	r := newFeedRig(&recordingNeed{})
	r.f.Read = func() (func() error, error) { r.reads++; return nil, nil }
	r.f.Start()
	r.f.Start()
	if r.reads != 2 {
		t.Errorf("%d reads, want 2", r.reads)
	}
}

func TestFeedShowsTheFailureOfASourceFeedingNoNeed(t *testing.T) {
	r := newFeedRig()
	r.f.Start()
	r.failWatch(t, errors.New("input/output error"))
	if want := []string{"following the log: input/output error"}; !reflect.DeepEqual(r.unshown, want) {
		t.Errorf("shown %q, want %q", r.unshown, want)
	}
	if r.changed != 1 {
		t.Errorf("Changed called %d times, want 1", r.changed)
	}
}
