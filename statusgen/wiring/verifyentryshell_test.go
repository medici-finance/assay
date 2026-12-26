package wiring

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The verify-runner image's entrypoints are executed directly, so their `#!`
// line decides what bash reads from the environment before the first command.

const verifyRunnerDir = "../images/verify-runner"

const privilegedShebang = "#!/bin/bash -p"

// bashShebangProblems lists every bash `#!` line in the shell scripts of dir,
// heredoc ones included, that is not the privileged form, and returns how many
// bash `#!` lines it read.
func bashShebangProblems(t *testing.T, dir string) (problems []string, seen int) {
	t.Helper()
	scripts, err := filepath.Glob(filepath.Join(dir, "*.sh"))
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range scripts {
		for _, line := range strings.Split(getFile(t, s), "\n") {
			if !strings.HasPrefix(line, "#!") || !strings.Contains(line, "bash") {
				continue
			}
			seen++
			if line != privilegedShebang {
				problems = append(problems, filepath.Base(s)+": "+line)
			}
		}
	}
	return problems, seen
}

// regression: #4268
// TestEntrypointShebangs: every bash script the image ships, and every one such
// a script writes, starts bash in privileged mode; a planted script that does
// not is reported.
func TestEntrypointShebangs(t *testing.T) {
	problems, seen := bashShebangProblems(t, verifyRunnerDir)
	if len(problems) != 0 || seen < 4 {
		t.Errorf("%d bash #! lines read (want the three entrypoints and the helper), not %q: %q", seen, privilegedShebang, problems)
	}
	planted := t.TempDir()
	putFile(t, filepath.Join(planted, "fourth.sh"), "#!/usr/bin/env bash\ncat > h <<'H'\n#!/bin/bash\nH\n")
	if problems, _ := bashShebangProblems(t, planted); len(problems) != 2 {
		t.Errorf("planted script: reported %q, want both lines", problems)
	}
}

// startupProbe writes a startup file and an exported function that each append
// to a marker, and returns the environment that offers both to a bash.
func startupProbe(t *testing.T) (env []string, marker string) {
	t.Helper()
	dir := t.TempDir()
	marker = filepath.Join(dir, "ran")
	rc := filepath.Join(dir, "startup")
	putFile(t, rc, "echo startup-file >> "+shq(t, marker)+"\n")
	fn := `() { echo exported-function >> "$STARTUP_MARKER"; builtin set "$@"; }`
	return []string{
		"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin",
		"HOME=" + dir,
		"STARTUP_MARKER=" + marker,
		"BASH_ENV=" + rc,
		"BASH_FUNC_set%%=" + fn,
	}, marker
}

// regression: #4268
// TestEntrypointStartupEnv: executed directly, no entrypoint runs a BASH_ENV
// file or an exported function. A plain `#!/bin/bash` script given the same
// environment does, so the probe is known to bite on this host.
func TestEntrypointStartupEnv(t *testing.T) {
	requireStageBash(t)
	env, marker := startupProbe(t)
	control := filepath.Join(t.TempDir(), "control.sh")
	if err := os.WriteFile(control, []byte("#!/bin/bash\nset -u\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("/bin/bash", control)
	cmd.Env = env
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("control: %v\n%s", err, out)
	}
	if got := getFile(t, marker); !strings.Contains(got, "startup-file") {
		t.Fatalf("control: the probe did not reach a plain bash: %q", got)
	}
	for _, name := range []string{"stage-source.sh", "stage-cache.sh", "witness.sh"} {
		env, marker := startupProbe(t)
		script, err := filepath.Abs(filepath.Join(verifyRunnerDir, name))
		if err != nil {
			t.Fatal(err)
		}
		// no argument: the entrypoint prints its usage before it does anything
		cmd := exec.Command(script)
		cmd.Env = env
		out, err := cmd.CombinedOutput()
		ee, ok := err.(*exec.ExitError)
		if !ok || ee.ExitCode() != 2 || !strings.HasPrefix(string(out), "usage: ") {
			t.Errorf("%s: %v %q, want the usage refusal", name, err, out)
		}
		if got, err := os.ReadFile(marker); err == nil {
			t.Errorf("%s: the caller's environment ran code at startup: %q", name, got)
		}
	}
}

// regression: #4268
// TestStageHelperStartupEnv: the credential helper stage-source.sh writes runs
// no BASH_ENV file either, and still answers.
func TestStageHelperStartupEnv(t *testing.T) {
	requireStageBash(t)
	env, marker := startupProbe(t)
	var rc string
	for _, kv := range env {
		if v, ok := strings.CutPrefix(kv, "BASH_ENV="); ok {
			rc = v
		}
	}
	fx := newStageFixture(t, legacyToken())
	git := filepath.Join(fx.bin, "git")
	const call = "| /bin/sh -c "
	stub := getFile(t, git)
	if strings.Count(stub, call) != 1 {
		t.Fatal("the stub git no longer calls the helper the way this test rewrites")
	}
	// only the helper's own environment carries the startup file
	putFile(t, git, strings.Replace(stub, call, "| BASH_ENV="+shq(t, rc)+" /bin/sh -c ", 1))
	code, stderr := fx.run(t, stageSourceEntrypoint)
	if got := strings.TrimSpace(getFile(t, fx.code)); got != "0" {
		t.Fatalf("the helper did not answer: helper exit %s, entrypoint exit %d %q", got, code, stderr)
	}
	if got, err := os.ReadFile(marker); err == nil {
		t.Errorf("the helper ran the startup file: %q", got)
	}
}
