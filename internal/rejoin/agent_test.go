package rejoin

import "testing"

const (
	opStart    = "INFO  2026-12-08T08:02:25.217+00:00 ThreadId(1) [client:typescript] Client starting."
	opAgentUp  = "INFO  2026-12-08T08:03:18.272+00:00 runtime-worker(ThreadId(5)) [1P:ssh/op-agent-controller/src/lib.rs:769] SSH Agent has started."
	opUnlocked = "INFO  2026-12-08T08:03:39.575+00:00 runtime-worker(ThreadId(5)) [1P:app/op-app/src/app/backend/unlock.rs:200] Lock state changed: Unlocked"
	opLocked   = "INFO  2026-12-08T09:56:03.517+00:00 runtime-worker(ThreadId(4)) [1P:app/op-app/src/app/backend/lock.rs:265] Lock state changed: Locked"
	opOther    = "INFO  2026-12-08T10:12:00.000+00:00 runtime-worker(ThreadId(9)) [1P:app/op-app-common/src/unlocked_session_keepalive.rs:316] Server session extension succeeded"
)

func agentAfter(socket bool, lines ...string) *Agent {
	a := NewAgent()
	a.Socket(socket)
	for _, l := range lines {
		a.LogLine(l)
	}
	return a
}

func TestAgentIsUnmetWhileItsSocketRefuses(t *testing.T) {
	pending(t)
	got := agentAfter(false, opStart, opUnlocked).State()
	want := NeedState{Met: false, Cause: "1Password SSH agent not running", Fix: "open 1Password"}
	if got != want {
		t.Errorf("socket refusing: %+v, want %+v", got, want)
	}
}

func TestAgentIsUnmetWhileOnePasswordIsLocked(t *testing.T) {
	pending(t)
	got := agentAfter(true, opStart, opUnlocked, opLocked).State()
	want := NeedState{Met: false, Cause: "1Password locked", Fix: "unlock 1Password"}
	if got != want {
		t.Errorf("latest lock line Locked: %+v, want %+v", got, want)
	}
}

func TestAgentIsLockedAfterAStartWithNoLockLine(t *testing.T) {
	pending(t)
	got := agentAfter(true, opUnlocked, opStart, opAgentUp, opOther).State()
	if got.Met || got.Cause != "1Password locked" {
		t.Errorf("unlocked before a start, no lock line since: %+v, want locked", got)
	}
}

func TestAgentLockStateCarriesIntoARotatedLog(t *testing.T) {
	pending(t)
	// The old file ends locked; the file that replaced it by size has no start
	// and no lock line.
	got := agentAfter(true, opStart, opUnlocked, opLocked, opOther, opOther).State()
	if got.Met || got.Cause != "1Password locked" {
		t.Errorf("locked in the rotated-out file: %+v, want locked", got)
	}
	got = agentAfter(true, opStart, opLocked, opUnlocked, opOther, opOther).State()
	if !got.Met {
		t.Errorf("unlocked in the rotated-out file: %+v, want met", got)
	}
}

func TestAgentCountsAMissingLogAsUnlocked(t *testing.T) {
	pending(t)
	a := NewAgent()
	a.Socket(true)
	a.LogMissing()
	if got := a.State(); !got.Met {
		t.Errorf("log missing, socket accepting: %+v, want met", got)
	}
}

func TestAgentIsMetWhenItsSocketAcceptsAndOnePasswordIsUnlocked(t *testing.T) {
	pending(t)
	got := agentAfter(true, opStart, opAgentUp, opUnlocked, opOther).State()
	if got != (NeedState{Met: true}) {
		t.Errorf("socket accepting, unlocked: %+v, want met", got)
	}
}
