# TODO

- A tab reopened right after its tab is closed is refused ("already open in another tab"): the closing tab's rejoin still holds the session's lock, and a refused tab never connects. Options: the refused tab waits on the lock and connects once it is released (a spec change: DESIGN.md's "never connects" and its model-level test), or it claims again on a keypress.
- The tab title is set with OSC 2, which iTerm shows as the window title only; the host profiles' tab label is the Session Name, set by OSC 1 or 0 (inferred). Switch to OSC 0, then check that tmux's titles still reach the tab once connected.
- Each tab start reads the whole wireguard-go log (`source.ReadFromLast`) to find the current instance.
- The wireguard-go log path is compiled into `cmd/rejoin`, not read from the config file.
- `cmd/rejoin` has no tests, and nothing tests that `Terminal.Show` writes nothing while msh owns the terminal; `Terminal.Error` can still write then.
- If a tab's own ticket in the login queue disappeared, `Queue.holds` would return false and the tab would wait silently; nothing removes a live tab's ticket, and it has not been seen.
