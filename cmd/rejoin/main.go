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
	needsChanged := func() { conn.NeedsChanged() }

	// Needs, in declared order.
	var needs []rejoin.Need
	var failable []interface{ ClearSourceFailure() }
	var agent *rejoin.Agent
	var network *rejoin.Network
	var tunnel *rejoin.Tunnel
	for _, n := range entry.Needs {
		switch n {
		case "agent":
			agent = rejoin.NewAgent()
			needs, failable = append(needs, agent), append(failable, agent)
		case "network":
			network = rejoin.NewNetwork()
			needs, failable = append(needs, network), append(failable, network)
		case "wg0":
			tunnel = rejoin.NewTunnel(cfg.TunnelAddress)
			needs, failable = append(needs, tunnel), append(failable, tunnel)
		}
	}

	// readNet re-reads routes and interfaces; on the loop.
	readNet := func() {
		if network != nil {
			if rs, err := source.DefaultRoutes(); err != nil {
				network.SourceFailed(fmt.Errorf("reading routes: %w", err))
			} else {
				network.DefaultRoutes(rs)
			}
		}
		if tunnel != nil {
			if name, up, err := source.InterfaceHolding(cfg.TunnelAddress); err != nil {
				tunnel.SourceFailed(fmt.Errorf("reading interfaces: %w", err))
			} else {
				tunnel.Address(name, up)
			}
		}
	}

	// Sources, read and then watched as events; each watch's goroutine posts.
	sock := filepath.Join(home, agentSocket)
	var feeds []*source.Feed
	feed := func(f source.Feed, fed ...source.FailableNeed) {
		f.Post, f.Needs, f.Changed = post, fed, needsChanged
		feeds = append(feeds, &f)
	}
	if agent != nil {
		feed(source.Feed{
			Watching: "watching the 1Password agent socket's directory",
			Read: func() (func() error, error) {
				return func() error {
					return source.WatchDir(filepath.Dir(sock), func() {
						post(func() { agent.Socket(source.SocketAccepts(sock)); needsChanged() })
					})
				}, nil
			},
		}, agent)
		feed(source.Feed{
			Reading:  "reading 1Password's log",
			Watching: "following 1Password's log",
			Read: func() (func() error, error) {
				// A missing log counts as unlocked; a current file not there
				// yet is followed from its start once it appears.
				opLog, err := source.StartOnePasswordLog(filepath.Join(home, opLogDir))
				if err != nil {
					return nil, err
				}
				if opLog.Missing || opLog.Pending {
					agent.LogMissing()
				}
				for _, l := range opLog.Lines {
					agent.LogLine(l)
				}
				if opLog.Missing {
					return nil, nil
				}
				return func() error {
					return source.Follow(opLog.Current, opLog.Offset, func(l string) {
						post(func() { agent.LogLine(l); needsChanged() })
					})
				}, nil
			},
		}, agent)
	}
	if network != nil || tunnel != nil {
		var fed []source.FailableNeed
		if network != nil {
			fed = append(fed, network)
		}
		if tunnel != nil {
			fed = append(fed, tunnel)
		}
		feed(source.Feed{
			Watching: "watching routes",
			Read: func() (func() error, error) {
				return func() error {
					return source.WatchRoutes(func() { post(func() { readNet(); needsChanged() }) })
				}, nil
			},
		}, fed...)
	}
	// The wireguard-go log also says when the host is heard from, so it is
	// followed even when no need is the tunnel; its failure is then shown.
	var wgFed []source.FailableNeed
	if tunnel != nil {
		wgFed = append(wgFed, tunnel)
	}
	feed(source.Feed{
		Reading:  "reading the wireguard-go log",
		Watching: "following the wireguard-go log",
		Read: func() (func() error, error) {
			lines, offset, err := source.ReadFromLast(wgLog, wgInstance)
			if err != nil {
				return nil, err
			}
			if tunnel != nil {
				for _, l := range lines {
					tunnel.LogLine(l)
				}
			}
			return func() error {
				return source.Follow(wgLog, offset, func(l string) {
					post(func() {
						if tunnel != nil {
							tunnel.LogLine(l)
							needsChanged()
						}
						conn.WGLine(l)
					})
				})
			}, nil
		},
		Unshown: func(what string, err error) { term.Error(what+" (press a key to read it again)", err) },
	}, wgFed...)

	// refresh forgets every need's failure, then reads every source again and
	// starts each watch that has stopped; at start and on a keypress, on the
	// loop.
	refresh := func() {
		for _, n := range failable {
			n.ClearSourceFailure()
		}
		if agent != nil {
			agent.Socket(source.SocketAccepts(sock))
		}
		readNet()
		for _, f := range feeds {
			f.Start()
		}
	}
	refresh()

	state := filepath.Join(home, stateDir)
	queue, err := turn.NewQueue(filepath.Join(state, "turn"), post, func() { conn.TurnGranted() })
	if err != nil {
		return err
	}
	runner := &run.Runner{
		Post: post,
		Before: func() error {
			term.Show(conn.Name(), conn.View())
			return term.Release()
		},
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
