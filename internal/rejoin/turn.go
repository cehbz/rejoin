package rejoin

// Ticket is one connection's place in the login queue: its sequence number
// and the process holding it.
type Ticket struct {
	Seq uint64
	PID int
}

// TurnHolder is the ticket holding the login turn: the lowest-numbered ticket
// whose process is alive. ok is false when no live ticket remains.
func TurnHolder(tickets []Ticket, alive func(pid int) bool) (holder Ticket, ok bool) {
	return Ticket{}, false
}
