package rejoin

import (
	"reflect"
	"testing"
)

type fakeNeed struct {
	name  string
	state NeedState
}

func (n *fakeNeed) State() NeedState { return n.state }

func (n *fakeNeed) meet()   { n.state = NeedState{Met: true} }
func (n *fakeNeed) unmeet() { n.state = NeedState{Cause: n.name + " cause", Fix: n.name + " fix"} }

func metNeed(name string) *fakeNeed { n := &fakeNeed{name: name}; n.meet(); return n }
func unmetNeed(name string) *fakeNeed {
	n := &fakeNeed{name: name}
	n.unmeet()
	return n
}

// fakeTurn is the login queue; free says whether a request finds the turn
// free, else another tab holds it until the test grants it.
type fakeTurn struct {
	requests, releases int
	free               bool
}

func (f *fakeTurn) Request() bool { f.requests++; return f.free }
func (f *fakeTurn) Release()      { f.releases++ }

type fakeRunner struct{ runs []string }

func (f *fakeRunner) Run(host, session string) { f.runs = append(f.runs, host+" "+session) }

type fakeSources struct {
	refreshes int
	onRefresh func()
}

func (f *fakeSources) Refresh() {
	f.refreshes++
	if f.onRefresh != nil {
		f.onRefresh()
	}
}

type rig struct {
	c       *Connection
	turn    *fakeTurn
	runner  *fakeRunner
	sources *fakeSources
}

var alpha = Host{Name: "alpha", Peer: peerKey}

var (
	heardLine = wgPeerLine("Abcd…Wxyz", "Received handshake initiation")
	otherLine = wgPeerLine("Efgh…Stuv", "Received handshake initiation")
)

func newRig(session string, needs ...*fakeNeed) rig {
	r := rig{turn: &fakeTurn{}, runner: &fakeRunner{}, sources: &fakeSources{}}
	ns := make([]Need, len(needs))
	for i, n := range needs {
		ns[i] = n
	}
	r.c = NewConnection(alpha, session, ns, Ports{Turn: r.turn, Runner: r.runner, Sources: r.sources})
	return r
}

// runToEnd takes a started, connecting rig through its turn, login and the
// end of msh with status.
func (r rig) runToEnd(t *testing.T, status int) {
	t.Helper()
	r.c.TurnGranted()
	r.c.LoginFinished()
	r.c.Ended(status)
}

func TestConnectionNamesTheDefaultSessionZero(t *testing.T) {
	if got := newRig("").c.Name(); got != "alpha 0" {
		t.Errorf("msh alpha: Name() = %q, want %q", got, "alpha 0")
	}
	if got := newRig("1").c.Name(); got != "alpha 1" {
		t.Errorf("msh alpha 1: Name() = %q, want %q", got, "alpha 1")
	}
}

func TestConnectionWithItsNeedsMetAtStartTakesTheTurnThenRunsMsh(t *testing.T) {
	r := newRig("", metNeed("agent"), metNeed("network"))
	r.c.Start(true)
	if r.turn.requests != 1 || len(r.runner.runs) != 0 {
		t.Fatalf("after start: %d turn requests, runs %v; want 1 request, no run before the turn", r.turn.requests, r.runner.runs)
	}
	r.c.TurnGranted()
	if want := []string{"alpha 0"}; !reflect.DeepEqual(r.runner.runs, want) {
		t.Errorf("after the turn: runs %v, want %v", r.runner.runs, want)
	}
	if got := r.c.View().State; got != Connecting {
		t.Errorf("logging in: state %v, want Connecting", got)
	}
}

func TestConnectionWaitsAndShowsEachUnmetNeedWithItsCauseAndFix(t *testing.T) {
	r := newRig("", unmetNeed("agent"), metNeed("network"), unmetNeed("wg0"))
	r.c.Start(true)
	got := r.c.View()
	want := View{State: Waiting, Unmet: []Unmet{
		{Cause: "agent cause", Fix: "agent fix"},
		{Cause: "wg0 cause", Fix: "wg0 fix"},
	}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("view %+v, want %+v", got, want)
	}
	if r.turn.requests != 0 {
		t.Errorf("%d turn requests with needs unmet, want 0", r.turn.requests)
	}
}

func TestConnectionConnectsWhenItsNeedsBecomeAllMet(t *testing.T) {
	agent, wg := unmetNeed("agent"), unmetNeed("wg0")
	r := newRig("", agent, wg)
	r.c.Start(true)
	agent.meet()
	r.c.NeedsChanged()
	if r.turn.requests != 0 {
		t.Fatalf("one need still unmet: %d turn requests, want 0", r.turn.requests)
	}
	wg.meet()
	r.c.NeedsChanged()
	if r.turn.requests != 1 || r.c.View().State != Connecting {
		t.Errorf("all met: %d turn requests, state %v; want 1, Connecting", r.turn.requests, r.c.View().State)
	}
}

func TestConnectionKeypressRechecksEveryNeedAndConnectsIfAllAreMet(t *testing.T) {
	agent := unmetNeed("agent")
	r := newRig("", agent)
	r.c.Start(true)
	r.c.Key()
	if r.sources.refreshes != 1 || r.turn.requests != 0 {
		t.Fatalf("keypress, need still unmet: %d refreshes, %d requests; want 1, 0", r.sources.refreshes, r.turn.requests)
	}
	if got := r.c.View().Unmet; len(got) != 1 {
		t.Errorf("keypress, need still unmet: shows %v, want the unmet need", got)
	}
	r.sources.onRefresh = agent.meet
	r.c.Key()
	if r.sources.refreshes != 2 || r.turn.requests != 1 {
		t.Errorf("keypress, need met on recheck: %d refreshes, %d requests; want 2, 1", r.sources.refreshes, r.turn.requests)
	}
}

func TestConnectionShowsAnotherTabLoggingInUntilItsTurnIsGranted(t *testing.T) {
	r := newRig("", metNeed("agent"))
	r.c.Start(true)
	if v := r.c.View(); !v.AwaitingTurn || v.State != Connecting {
		t.Errorf("before the turn: %+v, want Connecting, awaiting the turn", v)
	}
	if len(r.runner.runs) != 0 {
		t.Errorf("before the turn: runs %v, want none", r.runner.runs)
	}
	r.c.TurnGranted()
	if v := r.c.View(); v.AwaitingTurn {
		t.Errorf("after the turn: %+v, want not awaiting it", v)
	}
}

func TestConnectionAwaitingTheTurnWithdrawsWhenANeedGoesUnmet(t *testing.T) {
	agent := metNeed("agent")
	r := newRig("", agent)
	r.c.Start(true)
	agent.unmeet()
	r.c.NeedsChanged()
	if r.turn.releases != 1 || r.c.View().State != Waiting {
		t.Fatalf("need unmet while awaiting the turn: %d releases, state %v; want 1, Waiting", r.turn.releases, r.c.View().State)
	}
	agent.meet()
	r.c.NeedsChanged()
	if r.turn.requests != 2 {
		t.Errorf("need met again: %d turn requests, want 2", r.turn.requests)
	}
}

func TestConnectionKeypressWhileConnectingDoesNotTakeASecondTicket(t *testing.T) {
	r := newRig("", metNeed("agent"))
	r.c.Start(true)
	r.c.Key()
	if r.turn.requests != 1 {
		t.Errorf("keypress while awaiting the turn: %d turn requests, want 1", r.turn.requests)
	}
	r.c.TurnGranted()
	r.c.LoginFinished()
	r.c.Ended(0)
	r.c.Key()
	if r.turn.requests != 2 {
		t.Errorf("keypress after msh ended: %d turn requests, want 2", r.turn.requests)
	}
}

func TestTurnPassesFirstComeFirstServedSkippingDeadHolders(t *testing.T) {
	tickets := []Ticket{{Seq: 3, PID: 30}, {Seq: 1, PID: 10}, {Seq: 2, PID: 20}}
	all := func(int) bool { return true }
	if got, ok := TurnHolder(tickets, all); !ok || got != (Ticket{Seq: 1, PID: 10}) {
		t.Errorf("all alive: holder %+v, %v; want ticket 1", got, ok)
	}
	not10 := func(pid int) bool { return pid != 10 }
	if got, ok := TurnHolder(tickets, not10); !ok || got != (Ticket{Seq: 2, PID: 20}) {
		t.Errorf("ticket 1's process dead: holder %+v, %v; want ticket 2", got, ok)
	}
	if _, ok := TurnHolder(tickets, func(int) bool { return false }); ok {
		t.Error("all dead: a holder, want none")
	}
}

func TestConnectionReleasesTheTurnWhenTheLoginFinishesOrMshEnds(t *testing.T) {
	r := newRig("", metNeed("agent"))
	r.c.Start(true)
	r.c.TurnGranted()
	r.c.LoginFinished()
	if r.turn.releases != 1 || r.c.View().State != Connected {
		t.Errorf("login finished: %d releases, state %v; want 1, Connected", r.turn.releases, r.c.View().State)
	}
	r.c.Ended(0)
	if r.turn.releases != 1 {
		t.Errorf("msh ended after the login: %d releases, want still 1", r.turn.releases)
	}

	r = newRig("", metNeed("agent"))
	r.c.Start(true)
	r.c.TurnGranted()
	r.c.Ended(255)
	if r.turn.releases != 1 {
		t.Errorf("msh ended during the login: %d releases, want 1", r.turn.releases)
	}
}

func TestConnectionReturnsToWaitingShowingTheExitStatusHoweverMshEnded(t *testing.T) {
	for _, status := range []int{0, 255} {
		r := newRig("", metNeed("agent"))
		r.c.Start(true)
		r.runToEnd(t, status)
		want := View{State: Waiting, Exited: true, Exit: status}
		if got := r.c.View(); !reflect.DeepEqual(got, want) {
			t.Errorf("msh ended %d: view %+v, want %+v", status, got, want)
		}
		if r.turn.requests != 1 {
			t.Errorf("msh ended %d: %d turn requests, want 1 (no reconnect on its own)", status, r.turn.requests)
		}
	}
}

func TestConnectionConnectsOnceWhenItsHostIsNextHeardFrom(t *testing.T) {
	r := newRig("", metNeed("agent"))
	r.c.Start(true)
	r.runToEnd(t, 0)
	r.c.WGLine(otherLine)
	if r.turn.requests != 1 {
		t.Fatalf("another host heard from: %d turn requests, want 1", r.turn.requests)
	}
	r.c.WGLine(heardLine)
	if r.turn.requests != 2 {
		t.Fatalf("its host heard from: %d turn requests, want 2", r.turn.requests)
	}
	r.runToEnd(t, 255)
	r.c.WGLine(heardLine)
	if r.turn.requests != 2 {
		t.Errorf("heard from again after that run ended: %d turn requests, want still 2", r.turn.requests)
	}
	r.c.Key()
	if r.turn.requests != 3 {
		t.Errorf("keypress: %d turn requests, want 3", r.turn.requests)
	}
	r.runToEnd(t, 0)
	r.c.WGLine(heardLine)
	if r.turn.requests != 4 {
		t.Errorf("heard from after a keypress-started run ended: %d turn requests, want 4", r.turn.requests)
	}
}

func TestConnectionHeardFromWithANeedUnmetWaitsForTheNeed(t *testing.T) {
	agent := metNeed("agent")
	r := newRig("", agent)
	r.c.Start(true)
	r.runToEnd(t, 0)
	agent.unmeet()
	r.c.NeedsChanged()
	r.c.WGLine(heardLine)
	if r.turn.requests != 1 {
		t.Fatalf("heard from with a need unmet: %d turn requests, want 1", r.turn.requests)
	}
	agent.meet()
	r.c.NeedsChanged()
	if r.turn.requests != 2 {
		t.Errorf("need met again: %d turn requests, want 2", r.turn.requests)
	}
}

func TestConnectionIgnoresEventsThatLeaveItsNeedsUnchanged(t *testing.T) {
	agent := metNeed("agent")
	r := newRig("", agent)
	r.c.Start(true)
	r.runToEnd(t, 255)
	r.c.NeedsChanged()
	r.c.NeedsChanged()
	if r.turn.requests != 1 {
		t.Fatalf("needs unchanged: %d turn requests, want 1", r.turn.requests)
	}
	agent.unmeet()
	r.c.NeedsChanged()
	agent.meet()
	r.c.NeedsChanged()
	if r.turn.requests != 2 {
		t.Errorf("need unmet and met again: %d turn requests, want 2", r.turn.requests)
	}
}

func TestSecondTabOnTheSameSessionShowsAnErrorAndNeverConnects(t *testing.T) {
	r := newRig("", metNeed("agent"))
	r.c.Start(false)
	want := View{State: Refused, Error: "alpha 0 is already open in another tab"}
	if got := r.c.View(); !reflect.DeepEqual(got, want) {
		t.Errorf("claim held elsewhere: view %+v, want %+v", got, want)
	}
	r.c.NeedsChanged()
	r.c.Key()
	r.c.WGLine(heardLine)
	if r.turn.requests != 0 {
		t.Errorf("refused connection: %d turn requests, want 0", r.turn.requests)
	}
}

func TestConnectedConnectionIgnoresNeedsAndItsHostBeingHeardFrom(t *testing.T) {
	agent := metNeed("agent")
	r := newRig("", agent)
	r.c.Start(true)
	r.c.TurnGranted()
	r.c.LoginFinished()
	agent.unmeet()
	r.c.NeedsChanged()
	agent.meet()
	r.c.NeedsChanged()
	r.c.WGLine(heardLine)
	if v := r.c.View(); v.State != Connected || r.turn.requests != 1 {
		t.Errorf("connected: state %v, %d turn requests; want Connected, 1", v.State, r.turn.requests)
	}
}

func TestConnectionWhoseTurnIsFreeLogsInWithoutShowingAnotherTabLoggingIn(t *testing.T) {
	pending(t)
	r := newRig("", metNeed("agent"))
	r.turn.free = true
	r.c.Start(true)
	if want := []string{"alpha 0"}; !reflect.DeepEqual(r.runner.runs, want) {
		t.Fatalf("turn free at the request: runs %v, want %v without waiting for a grant", r.runner.runs, want)
	}
	if v := r.c.View(); v.State != Connecting || v.AwaitingTurn {
		t.Errorf("turn free at the request: %+v, want Connecting, not awaiting the turn", v)
	}
	r.c.LoginFinished()
	if got := r.c.View().State; got != Connected {
		t.Errorf("login finished: state %v, want Connected", got)
	}
}
