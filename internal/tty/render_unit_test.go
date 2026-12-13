package tty

import (
	"testing"

	"github.com/cehbz/rejoin/internal/rejoin"
)

// title is the OSC 2 escape that sets the tab's title.
func title(s string) string { return "\x1b]2;" + s + "\a" }

func TestRender(t *testing.T) {
	cases := []struct {
		name string
		view rejoin.View
		want string
	}{
		{"waiting on two needs", rejoin.View{State: rejoin.Waiting, Unmet: []rejoin.Unmet{
			{Cause: "1Password locked", Fix: "unlock 1Password"},
			{Cause: "tunnel down", Fix: "start wg0"},
		}}, title("host 0: waiting") +
			"\r\nrejoin host 0: waiting for\r\n" +
			"  1Password locked: unlock 1Password\r\n" +
			"  tunnel down: start wg0\r\n" +
			"press a key to retry\r\n"},
		{"waiting on a need after msh exited", rejoin.View{State: rejoin.Waiting, Exited: true, Exit: 255, Unmet: []rejoin.Unmet{
			{Cause: "tunnel down", Fix: "start wg0"},
		}}, title("host 0: waiting") +
			"\r\nrejoin host 0: waiting for\r\n" +
			"  tunnel down: start wg0\r\n" +
			"press a key to retry\r\n"},
		{"exited", rejoin.View{State: rejoin.Waiting, Exited: true, Exit: 255},
			title("host 0: msh exited 255") +
				"\r\nrejoin host 0: msh exited 255; press a key to reconnect\r\n"},
		{"waiting with nothing unmet", rejoin.View{State: rejoin.Waiting},
			title("host 0: waiting") +
				"\r\nrejoin host 0: press a key to connect\r\n"},
		{"awaiting the turn", rejoin.View{State: rejoin.Connecting, AwaitingTurn: true},
			title("host 0: another tab is logging in") +
				"\r\nrejoin host 0: another tab is logging in\r\n"},
		{"logging in", rejoin.View{State: rejoin.Connecting}, title("host 0: logging in")},
		{"connected", rejoin.View{State: rejoin.Connected}, ""},
		{"refused", rejoin.View{State: rejoin.Refused, Error: "host 0 is already open in another tab"},
			title("host 0: open in another tab") +
				"\r\nrejoin: host 0 is already open in another tab\r\n"},
	}
	for _, c := range cases {
		if got := Render("host 0", c.view); got != c.want {
			t.Errorf("%s: Render = %q, want %q", c.name, got, c.want)
		}
	}
}
