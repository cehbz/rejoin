# rejoin

Terminal tabs on remote hosts that connect once their needs are met, say why while they wait, and stay open when the connection ends.

## What
`rejoin <host> [session]` is the command an iTerm host profile runs in place of `msh <host> [session]` (mosh into a tmux session). It waits until the host's needs are met (the 1Password SSH agent running and unlocked, a network, the WireGuard tunnel up and receiving), showing each unmet one with its cause and fix, then runs msh. When msh ends, the tab stays and waits again; a keypress, a need coming back, or the host being heard from over WireGuard starts the next connection.

## Why
Host tabs used to need manual repair after a login, a reboot or a lost connection. A tab started before 1Password's agent was up failed and closed; a tab whose key the agent refused sat at a password prompt for hours; a remote reboot closed its tab. rejoin makes each tab reconnect with as little manual work as possible, driven by events rather than polling, and makes every failure visible in the tab with its cause.

## How
One Go binary, one process per tab. A pure domain core (Host, Connection, Need; see [DESIGN.md](DESIGN.md)) takes facts from event-driven adapters: kqueue on the agent socket's directory and the login queue, followers of 1Password's log and the wireguard-go log, the routing socket, raw-mode keypresses, and kqueue on msh's process tree to see the ssh login finish. Connections share a first-come-first-served login queue (a directory of tickets) so 1Password is asked to sign by one login at a time. Configuration is TOML in `~/.config/rejoin/config.toml`.

## How it differs
autossh and mosh keep an established connection alive; rejoin handles getting one at all and what happens after it ends. It doesn't share an authenticated connection (ssh `ControlMaster`), since any same-user process could then use it without 1Password's per-use approval, doesn't wait inside ssh (a waiting `ProxyCommand`), and doesn't fall back to routes outside the tunnel, so a tunnel failure stays visible.

## What it doesn't do
It doesn't bring back a tab closed by hand, show a host's last screen while offline, or watch a connection once mosh is up: mosh handles network loss on its own.

## More
- Tests: `go test ./...`; pending model-level tests: `RUN_PENDING=1 go test ./...`
- Domain model: [DESIGN.md](DESIGN.md)
- Install and config: [docs/install.md](docs/install.md)
- License: MIT ([LICENSE](LICENSE))
