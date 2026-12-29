package deskkit

import (
	"bytes"
	"fmt"
	"os/exec"
	"strings"
)

// StdoutOf runs cmd and gives what it wrote to stdout, for a caller that reads the answer of a
// program. A program may say more on stderr at any time, a notice or a warning, and that is no part of
// the answer: it stands in the error when the program fails.
func StdoutOf(cmd *exec.Cmd) (string, error) {
	var out, said bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &said
	err := cmd.Run()
	if err != nil {
		why := strings.TrimSpace(strings.TrimSpace(said.String()) + "\n" + out.String()) // some name the reason on stdout
		err = fmt.Errorf("%w: %s", err, RedactRemoteUserinfo(why))
	}
	return out.String(), err
}
