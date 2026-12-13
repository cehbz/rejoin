package rejoin

// Agent is the 1Password SSH agent need: met when the agent's socket accepts
// a connection and 1Password is unlocked, as its own log says.
type Agent struct{}

// NewAgent returns the agent need before any fact is known.
func NewAgent() *Agent { return &Agent{} }

// Name names the need in a tab.
func (a *Agent) Name() string { return "" }

// Socket records whether the agent's socket accepts a connection.
func (a *Agent) Socket(accepts bool) {}

// LogLine takes one line of 1Password's log, in order, across its rotation.
func (a *Agent) LogLine(line string) {}

// LogMissing records that 1Password's log is missing or unreadable.
func (a *Agent) LogMissing() {}

// State is the need's current state.
func (a *Agent) State() NeedState { return NeedState{} }
