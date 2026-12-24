package kit

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"gopkg.in/yaml.v3"
)

// Points in a worktree's life at which an operator's script runs.
const (
	HookAfterCreate  = "after_create"
	HookBeforeRun    = "before_run"
	HookAfterRun     = "after_run"
	HookBeforeRemove = "before_remove"
)

// Hooks is the operator's installed hook file.
type Hooks struct {
	AfterCreate  string `yaml:"after_create"`
	BeforeRun    string `yaml:"before_run"`
	AfterRun     string `yaml:"after_run"`
	BeforeRemove string `yaml:"before_remove"`
	TimeoutMS    int    `yaml:"timeout_ms"`
}

// LoadHooks reads the installed hooks, none when there are none. A hook file in the state directory is retired: it is
// refused, not ignored.
func LoadHooks() (h Hooks, err error) {
	const path = "/opt/desk-tools/etc/hooks.yaml"
	b, err := ReadTrusted(path)
	if errors.Is(err, fs.ErrNotExist) {
		dir, err := StateDir()
		if err != nil {
			return h, err
		}
		if _, err = os.Lstat(filepath.Join(dir, "hooks.yaml")); err == nil {
			return h, Unverifiable("legacy hooks.yaml requires migration",
				fmt.Errorf("review and install hooks at %s or remove the retired configuration", path))
		} else if !errors.Is(err, fs.ErrNotExist) {
			return h, Unverifiable("cannot check for legacy hooks.yaml", err)
		}
		return h, nil
	}
	if err != nil {
		return h, Unverifiable("cannot read "+path, err)
	}
	if err := yaml.Unmarshal(b, &h); err != nil {
		return h, Unverifiable("cannot parse "+path+" as hooks YAML",
			errors.New(strings.ReplaceAll(err.Error(), "into kit.", "into deskkit.")))
	}
	return h, nil
}

func (h Hooks) script(name string) string {
	return strings.TrimSpace(map[string]string{HookAfterCreate: h.AfterCreate, HookBeforeRun: h.BeforeRun,
		HookAfterRun: h.AfterRun, HookBeforeRemove: h.BeforeRemove}[name])
}

// HookDryRunLine is what a dry run says about a hook.
func HookDryRunLine(name string) (string, error) {
	h, err := LoadHooks()
	if err != nil {
		return "", err
	}
	if h.script(name) == "" {
		return "HOOK " + name + ": none", nil
	}
	return "HOOK " + name + ": would run", nil
}

// HookEnv is what a hook is told, in its environment.
type HookEnv struct{ RunKey, Worktree, Repo, Role string }

// RunHook runs one hook in the worktree, without any credential of ours, and kills all it started when its time is up.
func RunHook(name string, e HookEnv) (ran bool, err error) {
	h, err := LoadHooks()
	if err != nil || h.script(name) == "" {
		return false, err
	}
	timeout := time.Minute
	if h.TimeoutMS > 0 {
		timeout = time.Duration(h.TimeoutMS) * time.Millisecond
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/bin/sh", "-c", h.script(name))
	cmd.Dir = e.Worktree
	cmd.Env = ChildEnv(append(withoutSecrets(os.Environ()), "ASSAY_RUN_KEY="+e.RunKey, "ASSAY_WORKTREE="+e.Worktree,
		"ASSAY_REPO="+e.Repo, "ASSAY_ROLE="+e.Role, "ASSAY_HOOK="+name))
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		if err == syscall.ESRCH {
			return os.ErrProcessDone
		}
		return err
	}
	cmd.WaitDelay = 2 * time.Second
	var out strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &out
	err = RunProcess(cmd)
	said := strings.TrimSpace(out.String())
	if most := 2000; len(said) > most {
		said = said[:most] + "…(truncated)"
	}
	if said != "" {
		said = " — output: " + StripControl(said)
	}
	if ctx.Err() == context.DeadlineExceeded {
		return true, Unverifiable(fmt.Sprintf("hook %s timed out after %s (killed)%s", name, timeout, said), ctx.Err())
	}
	if err != nil {
		return true, Unverifiable(fmt.Sprintf("hook %s failed: %v%s", name, err, said), err)
	}
	return true, nil
}

func withoutSecrets(env []string) (out []string) {
	for _, kv := range env {
		k, _, _ := strings.Cut(kv, "=")
		k = strings.ToUpper(k)
		if !strings.HasPrefix(k, "GH_") && !strings.Contains(k, "TOKEN") && !strings.Contains(k, "SECRET") && !strings.Contains(k, "PEM") {
			out = append(out, kv)
		}
	}
	return out
}
