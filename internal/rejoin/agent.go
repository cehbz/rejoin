package rejoin

import "strings"

const (
	opStartLine    = "[client:typescript] Client starting."
	opLockedLine   = "Lock state changed: Locked"
	opUnlockedLine = "Lock state changed: Unlocked"
)

// Agent is the 1Password SSH agent need: met when the agent's socket accepts
// a connection and 1Password is unlocked, as its own log says. 1Password
// starts locked and logs no lock-state line until its state next changes.
type Agent struct {
	sourceFailure
	socket bool
	locked bool
}

// NewAgent returns the agent need before any fact is known.
func NewAgent() *Agent { return &Agent{} }

// Socket records whether the agent's socket accepts a connection.
func (a *Agent) Socket(accepts bool) { a.socket = accepts }

// LogLine takes one line of 1Password's log, in order, across its rotation.
func (a *Agent) LogLine(line string) {
	line = strings.TrimSpace(line)
	switch {
	case strings.Contains(line, opStartLine):
		a.locked = true
	case strings.HasSuffix(line, opLockedLine):
		a.locked = true
	case strings.HasSuffix(line, opUnlockedLine):
		a.locked = false
	}
}

// LogMissing records that 1Password's log is missing, which counts as
// unlocked until it appears and is read.
func (a *Agent) LogMissing() { a.locked = false }

// State is the need's current state.
func (a *Agent) State() NeedState {
	if s, ok := a.failed(); ok {
		return s
	}
	if !a.socket {
		return NeedState{Cause: "1Password SSH agent not running", Fix: "open 1Password"}
	}
	if a.locked {
		return NeedState{Cause: "1Password locked", Fix: "unlock 1Password"}
	}
	return NeedState{Met: true}
}
