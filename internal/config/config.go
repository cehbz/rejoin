// Package config reads ~/.config/rejoin/config.toml.
package config

import (
	"fmt"
	"net"
	"regexp"

	"github.com/BurntSushi/toml"
)

// Host is one host's entry: its WireGuard peer's public key and its needs.
type Host struct {
	Peer  string   `toml:"peer"`
	Needs []string `toml:"needs"`
}

// Config is the whole file.
type Config struct {
	TunnelAddress string          `toml:"tunnel_address"`
	Hosts         map[string]Host `toml:"hosts"`
}

var name = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

// Needs rejoin knows.
var Needs = map[string]bool{"agent": true, "network": true, "wg0": true}

// Load reads and checks the file.
func Load(path string) (Config, error) {
	var c Config
	md, err := toml.DecodeFile(path, &c)
	if err != nil {
		return c, err
	}
	if und := md.Undecoded(); len(und) > 0 {
		return c, fmt.Errorf("%s: unknown keys %v", path, und)
	}
	// The tunnel need compares it as text with the interface's address,
	// which is always in this form.
	if a := c.TunnelAddress; a != "" {
		if ip := net.ParseIP(a); ip == nil || ip.To4() == nil || ip.String() != a {
			return c, fmt.Errorf("%s: tunnel_address %q: use an IPv4 address such as 10.0.0.1, with no prefix length", path, a)
		}
	}
	for h, e := range c.Hosts {
		if !name.MatchString(h) {
			return c, fmt.Errorf("%s: host name %q: use letters, digits, '.', '_' and '-'", path, h)
		}
		if len(e.Peer) != 44 {
			return c, fmt.Errorf("%s: host %s: peer must be a 44-character base64 WireGuard public key", path, h)
		}
		listed := map[string]bool{}
		for _, n := range e.Needs {
			if !Needs[n] {
				return c, fmt.Errorf("%s: host %s: unknown need %q (agent, network, wg0)", path, h, n)
			}
			if listed[n] {
				return c, fmt.Errorf("%s: host %s: need %q listed twice", path, h, n)
			}
			listed[n] = true
			if n == "wg0" && c.TunnelAddress == "" {
				return c, fmt.Errorf("%s: host %s needs wg0 but tunnel_address is not set", path, h)
			}
		}
	}
	return c, nil
}

// Host returns the named host's entry.
func (c Config) Host(h string) (Host, error) {
	e, ok := c.Hosts[h]
	if !ok {
		return Host{}, fmt.Errorf("no host %q in the config", h)
	}
	return e, nil
}

// ValidSession reports whether s can name a tmux session in msh's argument.
func ValidSession(s string) bool { return s == "" || name.MatchString(s) }
