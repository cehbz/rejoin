# Install

1. `go install ./cmd/rejoin` (to `~/go/bin`, on the login shell's PATH).
2. Copy `docs/config.example.toml` to `~/.config/rejoin/config.toml` and fill in `tunnel_address` and one `[hosts.<name>]` per host: its WireGuard public key (`peer`) and its needs.
3. Bound a login to a tunnel host that doesn't answer, in ssh config: a `Match host <tunnel subnet>` block with `ConnectTimeout 10`, `ServerAliveInterval 10` and `ServerAliveCountMax 3`.
4. In each host's iTerm profile: Command `rejoin <host> [session]` with Run Command In Login Shell on, and Close Sessions On End off.
