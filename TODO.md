# TODO

- A tab reopened right after its tab is closed is refused ("already open in another tab"): the closing tab's rejoin still holds the session's lock, and a refused tab never connects. Options: the refused tab waits on the lock and connects once it is released (a spec change: DESIGN.md's "never connects" and its model-level test), or it claims again on a keypress.
- While rejoin waits, the tab's icon-name line (OSC 1, the remote directory tmux last sent) keeps showing the last remote directory; rejoin sets only OSC 2. Decide whether rejoin also sets OSC 1 while it holds the terminal (cleared, or a status).
- Each tab start reads the whole wireguard-go log (`source.ReadFromLast`) to find the current instance.
- The wireguard-go log path is compiled into `cmd/rejoin`, not read from the config file.
- `cmd/rejoin` has no tests, and nothing tests that `Terminal.Show` writes nothing while msh owns the terminal; `Terminal.Error` can still write then.
- If a tab's own ticket in the login queue disappeared, `Queue.holds` would return false and the tab would wait silently; nothing removes a live tab's ticket, and it has not been seen.
