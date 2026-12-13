package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const peer = "AbcdEfghIjklMnopQrstUvwxYzabCdefGhijKlmWxyz="

func load(t *testing.T, text string) (Config, error) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return Load(path)
}

func TestLoadReadsAValidFile(t *testing.T) {
	c, err := load(t, `
tunnel_address = "10.0.0.1"

[hosts.example]
peer = "`+peer+`"
needs = ["agent", "network", "wg0"]

[hosts.other-1]
peer = "`+peer+`"
needs = ["network"]
`)
	if err != nil {
		t.Fatal(err)
	}
	want := Config{TunnelAddress: "10.0.0.1", Hosts: map[string]Host{
		"example": {Peer: peer, Needs: []string{"agent", "network", "wg0"}},
		"other-1": {Peer: peer, Needs: []string{"network"}},
	}}
	if !reflect.DeepEqual(c, want) {
		t.Errorf("Load = %+v, want %+v", c, want)
	}
	if h, err := c.Host("example"); err != nil || !reflect.DeepEqual(h, want.Hosts["example"]) {
		t.Errorf("Host(example) = %+v, %v", h, err)
	}
	if _, err := c.Host("missing"); err == nil || !strings.Contains(err.Error(), `"missing"`) {
		t.Errorf("Host(missing): err %v, want one naming the host", err)
	}
}

func TestLoadRejectsAnInvalidFileNamingTheProblem(t *testing.T) {
	cases := []struct {
		name, text, want string
	}{
		{"unknown need", `[hosts.h]
peer = "` + peer + `"
needs = ["vpn"]`, `unknown need "vpn"`},
		{"bad host name", `[hosts."h;rm"]
peer = "` + peer + `"`, `host name "h;rm"`},
		{"short peer", `[hosts.h]
peer = "Abcd"`, "host h: peer must be"},
		{"missing peer", `[hosts.h]
needs = ["network"]`, "host h: peer must be"},
		{"wg0 without tunnel_address", `[hosts.h]
peer = "` + peer + `"
needs = ["wg0"]`, "tunnel_address is not set"},
		{"unknown key", `tunnel_adress = "10.0.0.1"`, "unknown keys [tunnel_adress]"},
	}
	for _, c := range cases {
		_, err := load(t, c.text)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err %v, want one containing %q", c.name, err, c.want)
		}
	}
}

func TestValidSession(t *testing.T) {
	for s, want := range map[string]bool{"": true, "0": true, "work.1": true, "a b": false, "x;y": false} {
		if got := ValidSession(s); got != want {
			t.Errorf("ValidSession(%q) = %v, want %v", s, got, want)
		}
	}
}
