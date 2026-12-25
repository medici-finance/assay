package cli

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/internal/sandboxtest"
	"github.com/medici-finance/assay/statusgen/runner"
)

// TestANewRepository walks the way of an adopter with the program itself: init, a brief of his own,
// lint, the work, a run by somebody else, and what the gate makes of it. Nothing is converted.
func TestANewRepository(t *testing.T) {
	bin := t.TempDir()
	if out, err := exec.Command("go", "build", "-o", filepath.Join(bin, "statusgen"), "..").CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	t.Setenv("HOME", t.TempDir())
	t.Setenv("GITHUB_ACTIONS", "")
	now := time.Now()
	r := repo{t, filepath.Join(t.TempDir(), "app"), &now, new(string)}
	if err := os.Mkdir(r.dir, 0o755); err != nil {
		t.Fatal(err)
	}
	r.git("init", "-q", "-b", "main")
	r.git("config", "remote.origin.url", "https://github.com/acme/app.git")
	home := repo{T: t, dir: os.Getenv("HOME")}
	home.write(".config/assay/roster.env", "ASSAY_TRUSTED_BOT_SLUGS=reviewer=judge:13,verifier=checker:22,worker=worker:11\nASSAY_BLESS_LOGIN=ada:20\nASSAY_TRUSTED_LOGINS=ada:20\nASSAY_HUMAN_LOGIN_MAP=ada:ada\n")
	for name, mode := range map[string]os.FileMode{"": 0o700, "/roster.env": 0o600} {
		if err := os.Chmod(filepath.Join(home.dir, ".config/assay"+name), mode); err != nil {
			t.Fatal(err)
		}
	}
	// The read verb stands beside the program. It knows one thing: whose credential it has.
	do := func(want int, args ...string) string {
		t.Helper()
		login, id := "worker[bot]", "11"
		if strings.HasPrefix(*r.me, "22+") {
			login, id = "checker[bot]", "22"
		}
		reads := repo{T: t, dir: bin}
		reads.write("deskread", "#!/bin/sh\n[ \"$1\" = self ] || exit 1\necho '{\"schema\":1,\"repos\":[{\"repo\":\"acme/app\",\"self\":{\"login\":\""+login+"\",\"id\":"+id+",\"type\":\"Bot\"}}]}'\n")
		if err := os.Chmod(filepath.Join(bin, "deskread"), 0o755); err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		cmd := exec.Command(filepath.Join(bin, "statusgen"), append(args, "--root", r.dir)...)
		cmd.Stdout, cmd.Stderr = &out, &out
		cmd.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"))
		err := cmd.Run()
		var exit *exec.ExitError
		if err != nil && !errors.As(err, &exit) || cmd.ProcessState.ExitCode() != want {
			t.Fatalf("statusgen %v: %v, want exit %d\n%s", args, err, want, &out)
		}
		return out.String()
	}
	landed := func(who, message string) string {
		sha := r.commit(who, message)
		r.git("update-ref", "refs/remotes/origin/main", sha)
		return sha
	}

	do(Yes, "init")
	landed(worker, "start")
	do(Yes, "board")
	if got := r.git("status", "--porcelain"); got != "?? STATUS.md\n?? docs/streams/FINDINGS.md\n?? docs/streams/INTAKE.md" {
		t.Errorf("the board job would write a new repository again: %s", got)
	}
	r.git("clean", "-qfd")
	if out := do(Yes, "lint"); strings.Contains(out, "PROBLEM") {
		t.Errorf("a new board has problems:\n%s", out)
	}
	do(Yes, "newbrief", "--stream", "app", "--title", "Say hello", "--effort", "S", "--verify-command", "grep -q hello src/hello.txt",
		"--regulatory", "no", "--customer", "no", "--irreversible", "no", "--sensitive-data", "no", "--offline")
	const file = "docs/streams/app/brief-02-say-hello.md"
	text := strings.NewReplacer("files: []", "files: [src/hello.txt]", `why: ""`, "why: Somebody has to begin.", "## Task\n1.", "## Task\n1. Write hello.").Replace(r.read(file))
	r.write(file, text)
	if strings.Contains(text, "## Verify") || strings.Contains(text, "| Command |") || !strings.Contains(text, "checks:") {
		t.Errorf("the brief has the old form:\n%s", text)
	}
	do(Yes, "regen", "--readmes")
	do(Yes, "lint")
	landed(worker, "a brief (#6)")
	if out := do(Unchecked, "verifyrun", "app/01", "--sandbox", "none"); strings.Contains(out, "not converted") {
		t.Errorf("the first brief of a new board cannot be run:\n%s", out)
	}
	r.git("checkout", "-q", "--", ".")
	r.git("clean", "-qfd")

	r.write("src/hello.txt", "hello\n")
	work := landed(worker, "say hello (#7)\n\nBrief: app/02")
	do(Yes, "reconcile", "--apply", "--offline")
	do(Yes, "lint")
	at := landed(worker, "record the delivery")
	table := func(status string) bool {
		return regexp.MustCompile(`(?m)^\| 02 \|.*\| ` + status + ` \|`).MatchString(r.read("docs/streams/app/README.md"))
	}
	if !table("implemented") {
		t.Fatalf("not delivered:\n%s", r.read("docs/streams/app/README.md"))
	}

	sandboxtest.Need(t, runner.Netns{}.Ready)
	r.identity(checker)
	do(Yes, "verifyrun", "app/02")
	ran := landed(checker, "record the run")
	f := r.merged(work)
	f.PRs[7].Briefs[0], f.At, f.PRs[7].MergedAt = "app/02", now, now
	forge := r.snapshot(f)
	do(Yes, "verifyflip", "--brief", "app/02", "--sha", at, "--runner", "checker[bot]", "--forge-snapshot", forge)
	if !table("verified") {
		t.Errorf("not verified:\n%s", r.read("docs/streams/app/README.md"))
	}
	landed(checker, "verified")
	do(Yes, "decision-gate", "--base", ran, "--forge-snapshot", r.snapshot(f))
	do(Yes, "verifyclosure", "--brief", "app/02", "--forge-snapshot", forge)
	do(Yes, "lint", "--forge-snapshot", forge)
	if err := os.RemoveAll(filepath.Join(r.dir, "docs/streams/app/records")); err != nil {
		t.Fatal(err)
	}
	if out := do(No, "lint", "--forge-snapshot", forge); !strings.Contains(out, "PROBLEM: app/02 (delivery ") {
		t.Errorf("the records went away and nobody says so:\n%s", out)
	}
}
