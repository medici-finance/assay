package main

// tmuxTarget is how cellctl names a tmux session to -t, whatever the command wants there: a
// session, a window or a pane. A bare name is a guess: when no session has it, tmux takes one whose
// name starts with it, so `down` on demo-cell ended demo-cell2. "=" asks for the exact name. The
// ":" is needed too: without it a command that wants a window or a pane (new-window, list-panes,
// set-option, respawn-pane) takes the word for a window's name, and guesses or fails. With both,
// every command cellctl uses finds the one session or none, for a name sessionNameOK takes (tried on tmux 2.6, 3.0a, 3.4, 3.7a and
// 3.8a). In a command line for a person or a shell it is quoted, because zsh reads a leading "="
// as the name of a program. TestTmuxTargetsAreExact finds a target that is not built here.
func tmuxTarget(session string) string { return "=" + session + ":" }

// tmuxWindowTarget is tmuxTarget for the one window of the session with this name.
func tmuxWindowTarget(session, window string) string { return tmuxTarget(session) + "=" + window }
