package runner

import (
	"io"
	"os"
	"os/exec"
)

// EndWhole makes the end of cmd's context end everything that cmd started, too: git leaves the
// transport to a program of its own. On Windows only cmd ends, and what it started can stay behind
// (group_windows.go).
//
// Where a person can be asked, for a passphrase for one, cmd stays in this program's group: a Ctrl-C
// reaches them all there, but a transport that never answers may outlive the context. In says whether
// somebody can be asked. A person at a terminal who gives this program another input still sees the
// question, and the answer does not arrive; many programs are started so with nobody there.
func EndWhole(cmd *exec.Cmd, in io.Reader) {
	if f, ok := in.(*os.File); ok && atTerminal(f) {
		return
	}
	kill := ownGroup(cmd)
	cmd.Cancel = func() error { kill(); return nil }
}
