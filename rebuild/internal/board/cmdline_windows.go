package board

import (
	"os/exec"
	"strings"
	"syscall"
)

// plainCommandLine hands cmd.exe the row's text between plain quotes; the usual escaping would change it.
func plainCommandLine(cmd *exec.Cmd, argv []string) {
	last := len(argv) - 1
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: strings.Join(argv[:last], " ") + ` "` + argv[last] + `"`}
}
