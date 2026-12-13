package rejoin

// State is where a connection stands.
type State int

const (
	// Waiting: not connecting; the tab shows unmet needs or the last exit status.
	Waiting State = iota
	// Connecting: waiting for the login turn, or logging in.
	Connecting
	// Connected: logged in; mosh owns the terminal.
	Connected
	// Refused: another tab already holds this connection; it never connects.
	Refused
)

// Unmet is one unmet need as a tab shows it.
type Unmet struct {
	Need  string
	Cause string
	Fix   string
}

// View is what a connection's tab shows.
type View struct {
	State State
	// Unmet lists each unmet need, in declared order, while waiting.
	Unmet []Unmet
	// AwaitingTurn: connecting, but another tab is logging in.
	AwaitingTurn bool
	// Exited and Exit: the last run of msh ended with Exit.
	Exited bool
	Exit   int
	// Error is a message shown in place of everything else, such as another
	// tab already holding this connection.
	Error string
}

// Turn is the login queue, shared by every connection.
type Turn interface {
	// Request takes a ticket; TurnGranted follows when it holds the turn.
	Request()
	// Release gives the ticket back, held or still waiting.
	Release()
}

// Runner runs msh for a connection; LoginFinished and Ended follow.
type Runner interface {
	Run(host, session string)
}

// Sources re-reads every need's sources, so each need's state is current
// when Refresh returns.
type Sources interface {
	Refresh()
}

// Ports are what a connection acts through.
type Ports struct {
	Turn    Turn
	Runner  Runner
	Sources Sources
}

// Connection is the user's standing connection to one tmux session on a host,
// shown in its tab.
type Connection struct{}

// NewConnection returns the connection to session on host ("" is session 0),
// with the host's needs in declared order.
func NewConnection(host Host, session string, needs []Need, ports Ports) *Connection {
	return &Connection{}
}

// Name is the connection's identity, host and session: "alpha 0".
func (c *Connection) Name() string { return "" }

// Start begins the connection once its tab has tried to claim it; claimed is
// false when another tab already holds it.
func (c *Connection) Start(claimed bool) {}

// NeedsChanged reports that a need's sources changed and its state may have.
func (c *Connection) NeedsChanged() {}

// Key reports a keypress in the tab while rejoin owns the terminal.
func (c *Connection) Key() {}

// WGLine takes one new line of the wireguard-go log.
func (c *Connection) WGLine(line string) {}

// TurnGranted reports that this connection now holds the login turn.
func (c *Connection) TurnGranted() {}

// LoginFinished reports that msh's ssh login has finished.
func (c *Connection) LoginFinished() {}

// Ended reports that msh ended with status.
func (c *Connection) Ended(status int) {}

// View is what the tab shows now.
func (c *Connection) View() View { return View{} }
