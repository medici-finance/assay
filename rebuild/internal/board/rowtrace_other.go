//go:build !linux || (!amd64 && !arm64)

package board

import (
	"context"
	"os/exec"
)

const canTrace = false

func traceCommand(context.Context, *exec.Cmd, int, string) (out []byte, exit int, log accessLog, err error) {
	return nil, -1, log, exec.ErrNotFound
}
