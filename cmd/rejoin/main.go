// Command rejoin runs one tab's connection: `rejoin <host> [session]`.
package main

import (
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/cehbz/rejoin/internal/config"
	"github.com/cehbz/rejoin/internal/rejoin"
	"github.com/cehbz/rejoin/internal/run"
	"github.com/cehbz/rejoin/internal/source"
	"github.com/cehbz/rejoin/internal/tty"
	"github.com/cehbz/rejoin/internal/turn"
)

const (
	agentSocket = "Library/Group Containers/2BUA8C4S2C.com.1password/t/agent.sock"
	opLogDir    = "Library/Group Containers/2BUA8C4S2C.com.1password/Library/Application Support/1Password/Data/logs"
	wgLog       = "/var/log/wg0-boot.log"
	wgInstance  = "Starting wireguard-go version"
	configFile  = ".config/rejoin/config.toml"
	stateDir    = "Library/Application Support/rejoin" // the login queue and the claims, shared by every tab
)

func main() {
	if err := runTab(); err != nil {
		fmt.Fprintf(os.Stderr, "rejoin: %v\n", err)
		os.Exit(1)
	}
}

func runTab() error {
	if len(os.Args) < 2 || len(os.Args) > 3 {
		return fmt.Errorf("usage: rejoin <host> [session]")
	}
	hostName, session := os.Args[1], ""
	if len(os.Args) == 3 {
		session = os.Args[2]
	}
	if !config.ValidSession(session) {
		return fmt.Errorf("session %q: use letters, digits, '.', '_' and '-'", session)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	cfg, err := config.Load(filepath.Join(home, configFile))
	if err != nil {
		return err
	}
	entry, err := cfg.Host(hostName)
	if err != nil {
		return err
	}

	// The event loop: every event, and everything acting on the connection
	// and the terminal, runs on this goroutine. Only other goroutines post,
	// since a post from the loop to its own full channel would deadlock.
	events := make(chan func(), 256)
	post := func(f func()) { events <- f }
	var conn *rejoin.Connection
	term, err := tty.Open(post, func() { conn.Key() })
	if err != nil {
		return err
	}
	// A panic on the loop puts the terminal back in its starting mode first,
	// so its message prints legibly in the tab, which stays open.
	defer func() {
		if p := recover(); p != nil {
			if err := term.Restore(); err != nil {
				fmt.Fprintf(os.Stderr, "\r\nrejoin: restoring the terminal: %v\r\n", err)
			}
			panic(p)
		}
	}()
	auto := true // false once a source has failed: only keypresses connect
	stopAuto := func(what string, err error) {
		auto = false
		term.Error(what+" (automatic connecting stopped; keys still connect)", err)
	}
	failed := func(what string) func(error) {
		return func(err error) { post(func() { stopAuto(what, err) }) }
	}

	// Needs, in declared order.
	var needs []rejoin.Need
	var agent *rejoin.Agent
	var network *rejoin.Network
	var tunnel *rejoin.Tunnel
	for _, n := range entry.Needs {
		switch n {
		case "agent":
			agent = rejoin.NewAgent()
			needs = append(needs, agent)
		case "network":
			network = rejoin.NewNetwork()
			needs = append(needs, network)
		case "wg0":
			tunnel = rejoin.NewTunnel(cfg.TunnelAddress)
			needs = append(needs, tunnel)
		}
	}
	sock := filepath.Join(home, agentSocket)
	// refresh re-reads the socket, routes and interfaces; on the loop.
	refresh := func() {
		if agent != nil {
			agent.Socket(source.SocketAccepts(sock))
		}
		if network != nil {
			if rs, err := source.DefaultRoutes(); err != nil {
				stopAuto("reading routes", err)
			} else {
				network.DefaultRoutes(rs)
			}
		}
		if tunnel != nil {
			if name, up, err := source.InterfaceHolding(cfg.TunnelAddress); err != nil {
				stopAuto("reading interfaces", err)
			} else {
				tunnel.Address(name, up)
			}
		}
	}

	// Startup: read current state once.
	refresh()
	var opCurrent string
	var opOffset int64
	if agent != nil {
		// A current file not there yet is followed from its start once it
		// appears; until then, as for any other failure, the log is missing.
		opLog, err := source.StartOnePasswordLog(filepath.Join(home, opLogDir))
		if err != nil || opLog.Pending {
			agent.LogMissing()
		}
		if err == nil {
			for _, l := range opLog.Lines {
				agent.LogLine(l)
			}
			opCurrent, opOffset = opLog.Current, opLog.Offset
		}
	}
	lines, wgOffset, err := source.ReadFromLast(wgLog, wgInstance)
	wgOK := err == nil
	if !wgOK {
		stopAuto("reading the wireguard-go log", err)
	} else if tunnel != nil {
		for _, l := range lines {
			tunnel.LogLine(l)
		}
	}

	state := filepath.Join(home, stateDir)
	queue, err := turn.NewQueue(filepath.Join(state, "turn"), post, func() { conn.TurnGranted() })
	if err != nil {
		return err
	}
	runner := &run.Runner{
		Post:          post,
		Before:        term.Release,
		Error:         term.Error,
		LoginFinished: func() { conn.LoginFinished() },
		Ended: func(status int) {
			if err := term.Own(); err != nil {
				term.Error("taking the terminal back from msh", err)
			}
			conn.Ended(status)
		},
	}
	conn = rejoin.NewConnection(rejoin.Host{Name: hostName, Peer: entry.Peer}, session, needs,
		rejoin.Ports{Turn: queue, Runner: runner, Sources: sourcesFunc(refresh)})
	// The name's space separates host from session; neither can contain one.
	claimed, err := turn.Claim(filepath.Join(state, "claims"), conn.Name())
	if err != nil {
		return err
	}

	// Signals: ^C, ^\ and ^Z belong to msh; a closed tab cleans up.
	signal.Notify(make(chan os.Signal, 8), syscall.SIGINT, syscall.SIGQUIT, syscall.SIGTSTP)
	hup := make(chan os.Signal, 1)
	signal.Notify(hup, syscall.SIGHUP, syscall.SIGTERM)
	go func() {
		<-hup
		post(func() {
			queue.Release()
			if err := term.Release(); err != nil {
				fmt.Fprintf(os.Stderr, "rejoin: restoring the terminal: %v\n", err)
				os.Exit(1)
			}
			os.Exit(0)
		})
	}()

	// Sources, as events.
	needsChanged := func() {
		if auto {
			conn.NeedsChanged()
		}
	}
	if agent != nil {
		go func() {
			failed("watching the 1Password agent socket")(source.WatchDir(filepath.Dir(sock), func() {
				post(func() { agent.Socket(source.SocketAccepts(sock)); needsChanged() })
			}))
		}()
		if opCurrent != "" {
			go func() {
				failed("following 1Password's log")(source.Follow(opCurrent, opOffset, func(l string) {
					post(func() { agent.LogLine(l); needsChanged() })
				}))
			}()
		}
	}
	if network != nil || tunnel != nil {
		go func() {
			failed("watching routes")(source.WatchRoutes(func() { post(func() { refresh(); needsChanged() }) }))
		}()
	}
	if wgOK {
		go func() {
			failed("following the wireguard-go log")(source.Follow(wgLog, wgOffset, func(l string) {
				post(func() {
					if tunnel != nil {
						tunnel.LogLine(l)
						needsChanged()
					}
					if auto {
						conn.WGLine(l)
					}
				})
			}))
		}()
	}

	if err := term.Own(); err != nil {
		return err
	}
	conn.Start(claimed)
	term.Show(conn.Name(), conn.View())
	for f := range events {
		f()
		term.Show(conn.Name(), conn.View())
	}
	return nil
}

type sourcesFunc func()

func (f sourcesFunc) Refresh() { f() }
