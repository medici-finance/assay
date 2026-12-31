//go:build !windows

package main

// claimsweep_test.go — the claim-gone rule in the kits, held to the helper it names.
//
// Review-kit clause 8 carries a shell block that a reviewer runs beside a hostile tree.
// TestClaimSweepKitPin holds the wording and the helper's flags; TestClaimSweepClause8Block
// runs the block as rendered, against trees that try to supply its tools or its scratch.

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"testing"
	"time"
)

const (
	claimSweepScript = "../../../../plugins/assay/scripts/claim-sweep.sh"
	clause8Title     = "Body and Verify table are re-checked against the CURRENT diff"
	clause9Title     = `A "claim is false" finding is swept, not just its cited line`
)

// clause8Pins are the parts of clause 8 a claim-gone verdict cannot do without.
var clause8Pins = []string{
	"claim-sweep.sh", "rerun:", "ASSAY_BUNDLE", "helper-sha256:", "refs/remotes/origin/main",
	"--trust-repo", "scanned:", `case "${SCRATCH:-}" in /*)`, `case ":${PATH:-}:" in`,
	"cd -P --", "pwd -P", "-ef", "command -v bash", "d=${d%/*}", "e=${r%%:*}",
	`mktemp -d "$s/claim-sweep.XXXXXX"`, "cat-file -e", "cat-file -s", "cat-file blob",
	"shasum -a 256", `[ -n "$have" ]`, "own home worktree", "common clause C1",
	"never the PR head", "the copy is never run", "Never eval", "could-not-check",
	"deletes nothing", "No role adds a shell deletion hook", "file identity",
	"other than 0 or 1 is could-not-check", "never pasted on a public surface",
	// The withheld-pattern exception holds only where a private record exists.
	"with no such record it is",
	// What the helper cannot match, so exit 0 is not read as more than it is.
	"at the start of a word are dropped", "a line break inside a word", `'\''`,
}

// clause8Deletions are the plain spellings of a deletion or a home path. They are a
// tripwire, not a shell parser: a name the shell assembles at run time passes them.
var clause8Deletions = []*regexp.Regexp{
	regexp.MustCompile(`\b(rm|rmdir|unlink|shred|trap)\b`),
	regexp.MustCompile(`\bgit\s+clean\b`),
	regexp.MustCompile(`-delete\b`),
	regexp.MustCompile(`\$\{?HOME\b`),
	regexp.MustCompile(`~/`),
}

var unquoteShell = strings.NewReplacer(`'`, "", `"`, "", `\`, "")

const workerSweepSentence = "Before replying that a false-claim class is fixed, run the installed\n" +
	"  bundle's `claim-sweep.sh` with the reviewer's patterns (plus any phrasing you found) against\n" +
	"  your pushed tree, and paste its `rerun:` line in the finding reply, except that when any\n" +
	"  pattern is withheld content (a credential, an internal identifier, or anything else the\n" +
	"  target's public-surface rules withhold) the `rerun:` and `hit:` lines are never pasted on a\n" +
	"  public surface: paste the `tree:`, `scanned:`, `helper-sha256:` and `trust:` lines and the\n" +
	"  exit value, say that the patterns are withheld, and keep the full output in the project's\n" +
	"  private record; exit 1 means the class is not fixed yet, exit 2 means you could not check, and\n" +
	"  so does an installed bundle without the script, or a withheld pattern with no private record.\n"

func reviewClauses(t *testing.T, lane string) (clause8, clause9 string) {
	t.Helper()
	kit, err := kitText("review")
	if err != nil {
		t.Fatal(err)
	}
	cut, err := reviewKitForLane(kit, lane)
	if err != nil {
		t.Fatal(err)
	}
	clause8, clause9 = clauseBody(cut, clause8Title), clauseBody(cut, clause9Title)
	if clause8 == "" || clause9 == "" {
		t.Fatalf("lane %s renders no clause 8 or no clause 9", lane)
	}
	return clause8, clause9
}

// TestClaimSweepKitPin holds the claim-gone wording in all three kits to the helper's flags.
// regression: #4266
func TestClaimSweepKitPin(t *testing.T) {
	script, err := os.ReadFile(claimSweepScript)
	if err != nil {
		t.Fatal(err)
	}
	usage, err := exec.Command("bash", claimSweepScript, "--help").Output()
	if err != nil || len(usage) == 0 {
		t.Fatalf("claim-sweep.sh --help: %v, %d bytes", err, len(usage))
	}
	var kitProse string
	for _, lane := range reviewKitLanes() {
		c8, c9 := reviewClauses(t, lane)
		for _, pin := range clause8Pins {
			if !strings.Contains(c8, pin) {
				t.Errorf("lane %s: clause 8 lost %q", lane, pin)
			}
		}
		plain := unquoteShell.Replace(c8)
		for _, re := range clause8Deletions {
			if m := re.FindString(plain); m != "" {
				t.Errorf("lane %s: clause 8 carries %q: its block deletes nothing and names no home path", lane, m)
			}
		}
		if !strings.Contains(c9, "claim-sweep.sh") {
			t.Errorf("lane %s: clause 9 does not name claim-sweep.sh", lane)
		}
		if !strings.Contains(c9, "never listed on a public surface") {
			t.Errorf("lane %s: clause 9 lost the withheld-pattern rule", lane)
		}
		kitProse += c8 + "\n" + c9 + "\n"
	}
	for _, name := range []string{"worker", "worker-objective"} {
		kit, err := kitText(name)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(kit, workerSweepSentence) {
			t.Errorf("kit %s does not carry the sweep sentence verbatim: edit both worker kits together", name)
		}
	}
	for _, alternatives := range [][]string{{"--pattern", "-e"}, {"--tree"}, {"--pr-body"}, {"--trust-repo"}} {
		for _, flag := range alternatives {
			named := regexp.MustCompile("(^|[\\s`(])" + regexp.QuoteMeta(flag) + "([\\s`,)]|$)")
			if named.MatchString(kitProse) && !named.Match(usage) {
				t.Errorf("the kits name %s, which the usage text of claim-sweep.sh does not", flag)
			}
		}
	}
	for _, line := range []string{"rerun:", "tree:", "scanned:", "helper-sha256:", "trust:", "hit:"} {
		if !strings.Contains(string(script), line) {
			t.Errorf("the kits ask for a %s line, which claim-sweep.sh never prints", line)
		}
	}
}

// sweepWorld is one temporary layout: a trust repository whose origin/main holds a stub
// helper, a tree under review, and a scratch directory beside it.
type sweepWorld struct {
	root, trust, tree, scratch string
	ran, hostile               string // each exists only once a stub has run
}

const stubExit = "claim-sweep exit: 1"

func sweepGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t",
		"-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false"}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func sweepWrite(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o755); err != nil {
		t.Fatal(err)
	}
}

func newSweepWorld(t *testing.T) sweepWorld {
	t.Helper()
	root := t.TempDir()
	w := sweepWorld{
		root: root, trust: filepath.Join(root, "trust"),
		tree: filepath.Join(root, "tree"), scratch: filepath.Join(root, "tree-scratch"),
		ran: filepath.Join(root, "helper-ran"), hostile: filepath.Join(root, "hostile-ran"),
	}
	for _, d := range []string{w.trust, w.tree, w.scratch} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	sweepWrite(t, filepath.Join(w.trust, "plugins/assay/scripts/claim-sweep.sh"),
		"#!/bin/sh\necho ran >>'"+w.ran+"'\nexit 1\n")
	sweepWrite(t, filepath.Join(w.tree, "a.md"), "x\n")
	for _, r := range []string{w.trust, w.tree} {
		sweepGit(t, r, "init", "-q")
	}
	w.commit(t, w.trust)
	sweepGit(t, w.trust, "update-ref", "refs/remotes/origin/main", "HEAD")
	return w
}

func (w sweepWorld) commit(t *testing.T, repo string) {
	t.Helper()
	sweepGit(t, repo, "add", "-A")
	sweepGit(t, repo, "commit", "-qm", "c")
}

// plant tracks executables in the tree that log that they ran and print nothing else.
func (w sweepWorld) plant(t *testing.T, dir string, names ...string) {
	t.Helper()
	for _, n := range names {
		sweepWrite(t, filepath.Join(w.tree, dir, n), "#!/bin/sh\necho "+n+" >>'"+w.hostile+"'\n")
	}
	w.commit(t, w.tree)
}

// clause8Block is the rendered block with one quoted pattern in place of its placeholder.
func clause8Block(t *testing.T) string {
	t.Helper()
	c8, _ := reviewClauses(t, reviewKitLanes()[0])
	m := regexp.MustCompile("(?s)```bash\n(.*?)\n *```").FindAllStringSubmatch(c8, -1)
	if len(m) != 1 || strings.Count(m[0][1], "PATTERN...") != 1 {
		t.Fatalf("clause 8 holds %d bash blocks; want one, with one PATTERN... placeholder", len(m))
	}
	return strings.Replace(m[0][1], "PATTERN...", "'a claim'", 1)
}

// run executes the block and returns its output. The shell leads its own process group and
// the whole group is killed at the deadline: the block's subshell would outlive its parent,
// and a walk that loops must fail its subtest, not hang the test binary.
func (w sweepWorld) run(t *testing.T, shell, block string, set map[string]string) string {
	t.Helper()
	env := map[string]string{
		"PATH": os.Getenv("PATH"), "TREE": w.tree, "SCRATCH": w.scratch, "ASSAY_SOURCE": w.trust,
		"GIT_CONFIG_GLOBAL": "/dev/null", "GIT_CONFIG_NOSYSTEM": "1",
	}
	for k, v := range set {
		env[k] = v
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, shell, "-c", block)
	cmd.Dir = w.root
	for k, v := range env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = 5 * time.Second
	out, err := cmd.CombinedOutput()
	if ctx.Err() != nil {
		t.Fatalf("%s: the block did not finish in 30 seconds\n%s", shell, out)
	}
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatalf("%s: %v", shell, err)
	}
	return string(out)
}

func pathExists(p string) bool { _, err := os.Lstat(p); return err == nil }

// treeListing names everything under the tree outside git's own directory.
func (w sweepWorld) treeListing(t *testing.T) string {
	t.Helper()
	var names []string
	err := filepath.WalkDir(w.tree, func(p string, d os.DirEntry, err error) error {
		if err == nil && d.IsDir() && d.Name() == ".git" {
			return filepath.SkipDir
		}
		names = append(names, p)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return strings.Join(names, "\n")
}

// TestClaimSweepClause8Block runs clause 8's block as rendered, against hostile inputs.
// regression: #4266
func TestClaimSweepClause8Block(t *testing.T) {
	block := clause8Block(t)
	shells := map[string]string{}
	for _, name := range []string{"sh", "bash", "zsh", "dash"} {
		p, err := exec.LookPath(name)
		if err != nil {
			if name == "sh" || name == "bash" {
				t.Fatal(err)
			}
			t.Logf("%s is not installed: the block was not run with it", name)
			continue
		}
		shells[name] = p
	}
	// each runs the block once per shell, each time in a fresh world.
	each := func(t *testing.T, arrange func(*testing.T, sweepWorld) map[string]string,
		check func(*testing.T, sweepWorld, string, string)) {
		t.Helper()
		for name, shell := range shells {
			w := newSweepWorld(t)
			set := arrange(t, w)
			before := w.treeListing(t)
			out := w.run(t, shell, block, set)
			check(t, w, name, out)
			if pathExists(w.hostile) {
				t.Errorf("%s: an executable from the tree ran\n%s", name, out)
			}
			if after := w.treeListing(t); after != before {
				t.Errorf("%s: the block changed the tree\nbefore:\n%s\nafter:\n%s", name, before, after)
			}
		}
	}
	refused := func(reason string, arrange func(*testing.T, sweepWorld) map[string]string) func(*testing.T) {
		return func(t *testing.T) {
			each(t, arrange, func(t *testing.T, w sweepWorld, shell, out string) {
				if !strings.HasSuffix(out, "claim-sweep exit: 2\n") || !strings.Contains(out, reason) {
					t.Errorf("%s: want a refusal naming %q and exit 2, got\n%s", shell, reason, out)
				}
				if pathExists(w.ran) {
					t.Errorf("%s: the helper ran after a refusal", shell)
				}
			})
		}
	}
	runs := func(arrange func(*testing.T, sweepWorld) map[string]string) func(*testing.T) {
		return func(t *testing.T) {
			each(t, arrange, func(t *testing.T, w sweepWorld, shell, out string) {
				if !strings.HasSuffix(out, stubExit+"\n") || !pathExists(w.ran) {
					t.Errorf("%s: want the stub to run and %q, got\n%s", shell, stubExit, out)
				}
			})
		}
	}
	hostile := []string{"bash", "dirname", "sha256sum", "shasum", "git", "mktemp", "cp", "mkdir"}

	t.Run("scratch-symlink-through-tree-refused", refused("SCRATCH is TREE or lies inside it",
		func(t *testing.T, w sweepWorld) map[string]string {
			if err := os.Symlink(w.scratch, filepath.Join(w.tree, "way-out")); err != nil {
				t.Fatal(err)
			}
			w.commit(t, w.tree)
			return map[string]string{"SCRATCH": filepath.Join(w.tree, "way-out")}
		}))
	t.Run("scratch-case-variant-refused", func(t *testing.T) {
		probe := t.TempDir()
		sweepWrite(t, filepath.Join(probe, "probe"), "")
		if !pathExists(filepath.Join(probe, "PROBE")) {
			t.Skip("the temporary directory's file system is case-sensitive: a case variant names another directory")
		}
		refused("SCRATCH is TREE or lies inside it", func(t *testing.T, w sweepWorld) map[string]string {
			return map[string]string{"SCRATCH": filepath.Join(w.root, "TREE")}
		})(t)
	})
	t.Run("tree-root-refused", refused("TREE",
		func(*testing.T, sweepWorld) map[string]string { return map[string]string{"TREE": "/"} }))
	for _, c := range []struct {
		name, reason, dir string
		names             []string
		path              func(*testing.T, sweepWorld) []string
	}{
		{"path-relative-entry-refused", "empty or relative entry", ".", []string{"bash"},
			func(*testing.T, sweepWorld) []string {
				return []string{":" + os.Getenv("PATH"), ".:" + os.Getenv("PATH")}
			}},
		{"bash-in-tree-refused", "PATH has an entry that is TREE", ".", []string{"bash"},
			func(_ *testing.T, w sweepWorld) []string { return []string{w.tree + ":" + os.Getenv("PATH")} }},
		{"path-absolute-in-tree-entry-refused", "PATH has an entry that is TREE", "bin", hostile,
			func(_ *testing.T, w sweepWorld) []string { return []string{os.Getenv("PATH") + ":" + w.tree + "/bin"} }},
		{"path-outside-symlink-to-tree-dir-refused", "PATH has an entry that is TREE", "bin", hostile,
			func(t *testing.T, w sweepWorld) []string {
				link := filepath.Join(w.root, "link")
				if err := os.Symlink(filepath.Join(w.tree, "bin"), link); err != nil {
					t.Fatal(err)
				}
				return []string{link + ":" + os.Getenv("PATH")}
			}},
		{"path-in-tree-dir-before-usr-bin-refused", "PATH has an entry that is TREE", "bin", hostile,
			func(_ *testing.T, w sweepWorld) []string { return []string{w.tree + "/bin:/usr/bin:/bin"} }},
	} {
		t.Run(c.name, func(t *testing.T) {
			for i := range c.path(t, newSweepWorld(t)) {
				refused(c.reason, func(t *testing.T, w sweepWorld) map[string]string {
					w.plant(t, c.dir, c.names...)
					return map[string]string{"PATH": c.path(t, w)[i]}
				})(t)
			}
		})
	}
	t.Run("path-without-dirname-runs", runs(func(t *testing.T, w sweepWorld) map[string]string {
		bin := filepath.Join(w.root, "bin")
		if err := os.Mkdir(bin, 0o755); err != nil {
			t.Fatal(err)
		}
		for _, tool := range []string{"git", "bash", "mktemp", "cp", "mkdir", "shasum"} {
			real, err := exec.LookPath(tool)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(real, filepath.Join(bin, tool)); err != nil {
				t.Fatal(err)
			}
		}
		return map[string]string{"PATH": bin}
	}))
	t.Run("copy-differs-from-blob-refused", refused("the private copy differs from the blob",
		func(t *testing.T, w sweepWorld) map[string]string {
			src := filepath.Join(w.root, "stale.sh")
			sweepWrite(t, src, "#!/bin/sh\necho ran >>'"+w.ran+"'\nexit 0\n")
			return map[string]string{"SRC": src}
		}))
	t.Run("scratch-outside-runs", runs(
		func(*testing.T, sweepWorld) map[string]string { return nil }))
}
