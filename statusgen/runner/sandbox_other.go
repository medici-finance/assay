//go:build !linux

package runner

import (
	"context"
	"errors"
	"os/exec"

	"github.com/medici-finance/assay/statusgen/internal/procgroup"
)

// Netns exists only on Linux; elsewhere class ci needs a Container lane.
type Netns struct{}

func (Netns) Name() string   { return "netns" }
func (Netns) Traits() Traits { return Traits{Offline: true} }
func (Netns) Ready(context.Context) error {
	return errors.New("network namespaces need Linux; use a container lane")
}
func (n Netns) Exec(ctx context.Context, _ Spec) Outcome {
	return Outcome{Exit: -1, Blocked: environment("%v", n.Ready(ctx))}
}

// execReaped off Linux ends what stayed in the check's process group; a process that left it
// is not found.
func execReaped(ctx context.Context, s Spec, offline bool) Outcome {
	if offline {
		return Outcome{Exit: -1, Blocked: environment("cannot prove there is no network on this system")}
	}
	cmd := exec.Command(s.Argv[0], s.Argv[1:]...)
	cmd.Env, cmd.Dir = s.Env, s.Dir
	kill := procgroup.Own(cmd)
	return proc{cmd: cmd, stop: kill, after: kill}.run(ctx)
}
