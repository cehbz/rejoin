package tty

import (
	"testing"

	"github.com/cehbz/rejoin/internal/rejoin"
)

func TestRender(t *testing.T) {
	cases := []struct {
		name string
		view rejoin.View
		want string
	}{
		{"waiting on two needs", rejoin.View{State: rejoin.Waiting, Unmet: []rejoin.Unmet{
			{Cause: "1Password locked", Fix: "unlock 1Password"},
			{Cause: "tunnel down", Fix: "start wg0"},
		}}, "\r\nrejoin host 0: waiting for\r\n" +
			"  1Password locked: unlock 1Password\r\n" +
			"  tunnel down: start wg0\r\n" +
			"press a key to retry\r\n"},
		{"exited", rejoin.View{State: rejoin.Waiting, Exited: true, Exit: 255},
			"\r\nrejoin host 0: msh exited 255; press a key to reconnect\r\n"},
		{"awaiting the turn", rejoin.View{State: rejoin.Connecting, AwaitingTurn: true},
			"\r\nrejoin host 0: another tab is logging in\r\n"},
		{"logging in", rejoin.View{State: rejoin.Connecting}, ""},
		{"connected", rejoin.View{State: rejoin.Connected}, ""},
		{"refused", rejoin.View{State: rejoin.Refused, Error: "host 0 is already open in another tab"},
			"\r\nrejoin: host 0 is already open in another tab\r\n"},
	}
	for _, c := range cases {
		if got := Render("host 0", c.view); got != c.want {
			t.Errorf("%s: Render = %q, want %q", c.name, got, c.want)
		}
	}
}
