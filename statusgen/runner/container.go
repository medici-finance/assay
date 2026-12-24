package runner

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
)

// Container runs each check in a fresh container of one image, named by digest. Tool is
// docker or podman.
type Container struct {
	Tool    string
	Image   string // repository@sha256:<64 hex>
	Network bool   // only for lanes whose class may reach out
	Memory  string // e.g. "8g"; empty means no limit
}

var digestRe = regexp.MustCompile(`@sha256:[0-9a-f]{64}$`)

func digestRef(image string) error {
	if !digestRe.MatchString(image) {
		return fmt.Errorf("image %q is not named by digest", image)
	}
	return nil
}

func (c Container) Name() string   { return "container:" + c.Image }
func (c Container) Traits() Traits { return Traits{Offline: !c.Network, OwnTools: true, OwnRoot: true} }

func (c Container) start(ctx context.Context, args ...string) *exec.Cmd {
	switch c.Tool {
	case "podman":
		return exec.CommandContext(ctx, "podman", args...)
	case "docker":
		return exec.CommandContext(ctx, "docker", args...)
	}
	return &exec.Cmd{Path: c.Tool, Err: fmt.Errorf("%q is neither docker nor podman", c.Tool)}
}

// Ready fetches the image if needed, so a pull never writes into a check's output.
func (c Container) Ready(ctx context.Context) error {
	if err := digestRef(c.Image); err != nil {
		return err
	}
	if c.start(ctx, "image", "inspect", c.Image).Run() == nil {
		return nil
	}
	if out, err := c.start(ctx, "pull", "--quiet", c.Image).CombinedOutput(); err != nil {
		return fmt.Errorf("%s cannot fetch %s: %v: %s", c.Tool, c.Image, err, lastLine(out))
	}
	return nil
}

func (c Container) args(name, envFile string, s Spec) []string {
	network := "none"
	if c.Network {
		network = "bridge"
	}
	a := []string{"run", "--rm", "--init", "--name", name, "--pull", "never", "--network", network,
		"--read-only", "--cap-drop", "ALL", "--security-opt", "no-new-privileges", "--pids-limit", "4096",
		"--user", fmt.Sprintf("%d:%d", os.Getuid(), os.Getgid()), "--env-file", envFile, "--workdir", s.Dir,
		"--entrypoint", s.Argv[0]}
	if c.Memory != "" {
		a = append(a, "--memory", c.Memory)
	}
	for _, m := range s.Mounts {
		spec := "type=bind,source=" + m.Host + ",target=" + m.At
		if !m.Write {
			spec += ",readonly"
		}
		a = append(a, "--mount", spec)
	}
	return append(append(a, c.Image), s.Argv[1:]...)
}

func (c Container) Exec(ctx context.Context, s Spec) Outcome {
	fail := func(err error) Outcome {
		return Outcome{Exit: -1, Blocked: environment("could not set up the container: %v", err)}
	}
	for _, kv := range s.Env {
		if strings.ContainsAny(kv, "\r\n") {
			name, _, _ := strings.Cut(kv, "=")
			return fail(errors.New(name + " holds a line break, which an env file cannot carry"))
		}
	}
	// A file, not arguments: argument lists are readable by every user of the machine.
	f, err := os.CreateTemp("", "sg-env-")
	if err != nil {
		return fail(err)
	}
	defer func() { _ = os.Remove(f.Name()) }()
	_, err = f.WriteString(strings.Join(s.Env, "\n") + "\n")
	if err := errors.Join(err, f.Close()); err != nil {
		return fail(err)
	}
	name := "sg-" + strings.ToLower(rand.Text())
	cmd := c.start(context.Background(), c.args(name, f.Name(), s)...)
	// The container is not our child: killing the client would leave it running.
	remove := func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		_ = c.start(ctx, "rm", "--force", name).Run()
	}
	res := proc{cmd: cmd, stop: func() { remove(); _ = cmd.Process.Kill() }, after: remove}.run(ctx)
	// 125 is the tool's own failure, before the check started.
	if res.Blocked == nil && res.Exit == 125 {
		res.Exit, res.Blocked = -1, &fact.Blocker{Kind: BlockEnvironment, Ref: c.Tool + " could not start the check: " + lastLine(res.Stderr)}
	}
	return res
}

func lastLine(b []byte) string {
	s := strings.TrimSpace(string(b))
	return s[strings.LastIndexByte(s, '\n')+1:]
}
