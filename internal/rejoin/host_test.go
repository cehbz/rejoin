package rejoin

import "testing"

// A synthetic peer key: wireguard-go logs a peer as the key's base64 [0:4] +
// "…" + [39:43].
const (
	peerKey = "Abcd" + "xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx" + "Wxyz="
)

func wgPeerLine(peer, event string) string {
	return "DEBUG: (utun0) 2026/12/08 15:44:01 peer(" + peer + ") - " + event
}

func TestHostIsHeardFromWhenItsPeerStartsAHandshake(t *testing.T) {
	pending(t)
	h := Host{Name: "alpha", Peer: peerKey}
	if !h.HeardFrom(wgPeerLine("Abcd…Wxyz", "Received handshake initiation")) {
		t.Error("its own peer's handshake initiation: not heard from, want heard from")
	}
}

func TestHostIsNotHeardFromOnLinesTheMacCausesOrOnOtherPeers(t *testing.T) {
	pending(t)
	h := Host{Name: "alpha", Peer: peerKey}
	for _, line := range []string{
		wgPeerLine("Abcd…Wxyz", "Sending handshake initiation"),
		wgPeerLine("Abcd…Wxyz", "Received handshake response"),
		wgPeerLine("Abcd…Wxyz", "Sending keepalive packet"),
		wgPeerLine("Abcd…Wxyz", "Receiving keepalive packet"),
		wgPeerLine("Abcd…Wxyz", "Handshake did not complete after 5 seconds, retrying (try 2)"),
		wgPeerLine("Efgh…Stuv", "Received handshake initiation"),
	} {
		if h.HeardFrom(line) {
			t.Errorf("HeardFrom(%q) = true, want false", line)
		}
	}
	if !h.HeardFrom(wgPeerLine("Abcd…Wxyz", "Received handshake initiation")) {
		t.Error("its own peer's handshake initiation: not heard from, want heard from")
	}
}
