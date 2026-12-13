// Package rejoin is the domain core: Host, Connection and Need, driven by
// facts the adapters report and acting through ports. It does no I/O.
package rejoin

// NeedState is a need's current state: met, or unmet with a cause in plain
// words and the fix, a command line where one exists.
type NeedState struct {
	Met   bool
	Cause string
	Fix   string
}

// Need is something a host must have before a connection to it can log in.
// Its state is worked out from facts its sources report.
type Need interface {
	State() NeedState
}

// sourceFailure is the failure of one of a need's sources, which makes the
// need unmet until it is cleared, whatever its facts say.
type sourceFailure struct {
	err error
}

// SourceFailed records that one of the need's sources can't be read or
// watched.
func (f *sourceFailure) SourceFailed(err error) {}

// ClearSourceFailure forgets the failure, before the need's sources are read
// again.
func (f *sourceFailure) ClearSourceFailure() {}
