# Install

Prerequisites:
- wireguard-go's verbose log at `/var/log/wg0-boot.log`, readable by the user: wireguard-go started with `LOG_LEVEL=verbose` in its environment (without it, it discards its log) and its output written to that file. rejoin follows it for the tunnel's receive loop and for hosts being heard from.
- `msh` defined in the interactive shell's startup file (`~/.zshrc` for zsh), taking a host and a tmux session name, such as `msh() { mosh "$1" -- tmux new-session -ADs "${2:-0}"; }`: rejoin runs it as `$SHELL -ic 'msh <host> <session>'`.

Steps:
1. `go install ./cmd/rejoin` (to `~/go/bin`, on the login shell's PATH).
2. Copy `docs/config.example.toml` to `~/.config/rejoin/config.toml` and fill in `tunnel_address` and one `[hosts.<name>]` per host: its WireGuard public key (`peer`) and its needs.
3. Bound a login to a tunnel host that doesn't answer, in ssh config: a `Match host <tunnel subnet>` block with `ConnectTimeout 10`, `ServerAliveInterval 10` and `ServerAliveCountMax 3`.
4. In each host's iTerm profile: Command `rejoin <host> [session]` with Run Command In Login Shell on, and Close Sessions On End off.
