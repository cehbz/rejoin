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
	// Request takes a ticket and reports whether it holds the turn at once;
	// when it doesn't, TurnGranted follows once it does.
	Request() bool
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
type Connection struct {
	host    Host
	session string
	needs   []Need
	p       Ports

	state    State
	allMet   bool
	awaiting bool // holds a ticket, turn not yet granted
	running  bool // msh is running
	inLogin  bool // msh running and its login not yet finished: holds the turn
	exited   bool
	exit     int
	retry    bool // one connection on the host's next being heard from
	byHeard  bool // the current run was started by the host being heard from
}

// NewConnection returns the connection to session on host ("" is session 0),
// with the host's needs in declared order.
func NewConnection(host Host, session string, needs []Need, ports Ports) *Connection {
	if session == "" {
		session = "0"
	}
	return &Connection{host: host, session: session, needs: needs, p: ports}
}

// Name is the connection's identity, host and session: "alpha 0".
func (c *Connection) Name() string { return c.host.Name + " " + c.session }

// Start begins the connection once its tab has tried to claim it; claimed is
// false when another tab already holds it.
func (c *Connection) Start(claimed bool) {
	if !claimed {
		c.state = Refused
		return
	}
	c.allMet = c.met()
	if c.allMet {
		c.connect(false)
	}
}

// NeedsChanged reports that a need's sources changed and its state may have.
func (c *Connection) NeedsChanged() {
	was := c.allMet
	c.allMet = c.met()
	switch {
	case c.state == Waiting && !was && c.allMet:
		c.connect(false)
	case c.state == Connecting && c.awaiting && !c.allMet:
		c.awaiting = false
		c.p.Turn.Release()
		c.state = Waiting
	}
}

// Key reports a keypress in the tab while rejoin owns the terminal.
func (c *Connection) Key() {
	if c.state != Waiting {
		return
	}
	c.p.Sources.Refresh()
	c.allMet = c.met()
	if c.allMet {
		c.connect(false)
	}
}

// WGLine takes one new line of the wireguard-go log.
func (c *Connection) WGLine(line string) {
	if c.state != Waiting || !c.retry || !c.allMet || !c.host.HeardFrom(line) {
		return
	}
	c.retry = false
	c.connect(true)
}

// TurnGranted reports that this connection now holds the login turn. It
// panics unless the connection is awaiting the turn.
func (c *Connection) TurnGranted() {
	if c.state != Connecting || !c.awaiting {
		panic("rejoin: " + c.Name() + ": login turn granted while not awaiting it")
	}
	c.login()
}

// LoginFinished reports that msh's ssh login has finished. It panics unless
// a login is in progress.
func (c *Connection) LoginFinished() {
	if !c.inLogin {
		panic("rejoin: " + c.Name() + ": login finished while not logging in")
	}
	c.inLogin = false
	c.p.Turn.Release()
	c.state = Connected
}

// Ended reports that msh ended with status. It panics unless msh is running.
func (c *Connection) Ended(status int) {
	if !c.running {
		panic("rejoin: " + c.Name() + ": msh ended while not running")
	}
	if c.inLogin {
		c.inLogin = false
		c.p.Turn.Release()
	}
	c.running = false
	c.state = Waiting
	c.exited, c.exit = true, status
	c.retry = !c.byHeard
	c.allMet = c.met()
}

// View is what the tab shows now.
func (c *Connection) View() View {
	v := View{State: c.state}
	switch c.state {
	case Refused:
		v.Error = c.Name() + " is already open in another tab"
	case Waiting:
		for _, n := range c.needs {
			if s := n.State(); !s.Met {
				v.Unmet = append(v.Unmet, Unmet{Cause: s.Cause, Fix: s.Fix})
			}
		}
		if len(v.Unmet) == 0 && c.exited {
			v.Exited, v.Exit = true, c.exit
		}
	case Connecting:
		v.AwaitingTurn = c.awaiting
	}
	return v
}

func (c *Connection) connect(byHeard bool) {
	c.state = Connecting
	c.awaiting = true
	c.byHeard = byHeard
	if c.p.Turn.Request() {
		c.login()
	}
}

// login runs msh once the connection holds the login turn.
func (c *Connection) login() {
	c.awaiting = false
	c.running, c.inLogin = true, true
	c.p.Runner.Run(c.host.Name, c.session)
}

func (c *Connection) met() bool {
	for _, n := range c.needs {
		if !n.State().Met {
			return false
		}
	}
	return true
}
