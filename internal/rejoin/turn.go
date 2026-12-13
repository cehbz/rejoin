package rejoin

import "sort"

// Ticket is one connection's place in the login queue: its sequence number
// and the process holding it.
type Ticket struct {
	Seq uint64
	PID int
}

// TurnHolder is the ticket holding the login turn: the lowest-numbered ticket
// whose process is alive. ok is false when no live ticket remains.
func TurnHolder(tickets []Ticket, alive func(pid int) bool) (holder Ticket, ok bool) {
	sorted := append([]Ticket(nil), tickets...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Seq < sorted[j].Seq })
	for _, t := range sorted {
		if alive(t.PID) {
			return t, true
		}
	}
	return Ticket{}, false
}
