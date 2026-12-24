package board

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

const buildProbe = "go-build"

// mergeBlindSpots are printed with every answer: a clean run is easily read as more than it is.
var mergeBlindSpots = []string{
	"TYPE- AND SIGNATURE-LEVEL collisions (the emit() arity case) unless --probe runs a build over the merged tree. Without --probe, nothing here compiles anything.",
	"BEHAVIOURAL collisions — two changes that compile and contradict each other at runtime. No probe here executes the merged program's logic beyond whatever --probe runs.",
	"SEMANTIC collisions in any hand-maintained namespace other than docs/brief-rules.md rule numbers: issue/finding IDs, board rows, config keys, generated-artifact contents.",
	"Collisions with a PR that is OPEN but NOT YET MERGED. The trial merge is against the base ref only; two open PRs that collide with each other are invisible until the first one lands.",
	"APPROVAL currency — see the file header. The available signal (review commit_id) has been observed once to disagree with the head named in a review body, and the direction and frequency of that error are unmeasured, so it is not a sound staleness signal in either direction and is reported as could-not-check rather than measured.",
	"PR-BODY and Verify-table claims contradicted by the diff (#74). That is a reviewer-discipline rule here (docs/brief-rules.md, review-desk SKILL.md), not a mechanised probe: deciding whether a body's prose still describes a diff is a judgement.",
	"Anything the base ref does not yet contain. `mergecheck` is only as current as the last fetch; run with --fetch, or fetch first, or the answer is about yesterday's main.",
}

type mergeCheck struct {
	v                        *View
	stdout, stderr           io.Writer
	base, head, tree         string
	failed, notices, unknown []string // what the merge breaks; what is told only; what could not be looked at
}

func (m *mergeCheck) say(format string, a ...any) { fmt.Fprintf(m.stdout, format+"\n", a...) }
func (m *mergeCheck) fail(format string, a ...any) {
	m.failed = append(m.failed, fmt.Sprintf(format, a...))
}
func (m *mergeCheck) note(format string, a ...any) {
	m.notices = append(m.notices, fmt.Sprintf(format, a...))
}
func (m *mergeCheck) lost(format string, a ...any) {
	m.unknown = append(m.unknown, fmt.Sprintf(format, a...))
}

func (m *mergeCheck) unread(format string, a ...any) int {
	fmt.Fprintf(m.stderr, "could-not-check: "+format+"\n", a...)
	return 2
}

func (m *mergeCheck) git(args ...string) (string, error) {
	out, err := m.v.git.run(args...)
	if err != nil {
		return "", fmt.Errorf("git %s: %s", strings.Join(args, " "), either(strings.TrimSpace(stderrOf(err)), err.Error()))
	}
	return strings.TrimRight(out, "\n"), nil
}

// MergeCheck is `statusgen mergecheck`: what goes wrong only once a branch and its base are together.
func MergeCheck(args []string, stdout, stderr io.Writer) int {
	flags := verbFlags("mergecheck", stderr)
	root := flags.String("root", ".", "repository root to check")
	base := flags.String("base", remoteMain, "base ref the branch will merge into — spell it in full (see defaultMergecheckBase)")
	head := flags.String("head", "HEAD", "the branch head to re-check")
	probe := flags.String("probe", "", "optional build probe: go-build (runs go build ./... in each project module with local dependencies)")
	fetch := flags.Bool("fetch", false, "run `git fetch origin` first — otherwise the base is only as current as the last fetch")
	if flags.Parse(args) != nil {
		return 2
	}
	if !in(*probe, "", buildProbe) || flags.NArg() != 0 {
		fmt.Fprintln(stderr, "mergecheck: expected --probe go-build and no positional arguments")
		return 2
	}
	m := &mergeCheck{stdout: stdout, stderr: stderr}
	abs, err := filepath.Abs(*root)
	if err != nil {
		return m.unread("--root %q could not be resolved: %v", *root, err)
	}
	m.v = NewView(abs, LoadConfig(false), Options{})
	if *fetch {
		if _, err := m.git("fetch", "--quiet", "origin"); err != nil {
			return m.unread("--fetch failed: %v\nThe base ref would be stale and the whole re-check would be about an old main. Nothing was checked.", err)
		}
	}
	commit := func(ref string) (string, error) { return m.git("rev-parse", "--verify", "--quiet", ref+"^{commit}") }
	if m.head, err = commit(*head); err != nil {
		return m.unread("the head ref %q would not resolve: %v\nNothing was checked.", *head, err)
	}
	if m.base, err = commit(*base); err != nil {
		return m.unread("the base ref %q would not resolve: %v\n"+
			"This is the fail-open case the check exists to refuse: an unreachable base must never render as \"current\". Nothing was checked.", *base, err)
	}
	m.say("statusgen mergecheck — merge-time re-check")
	m.say("  head: %s (%s)", m.head, *head)
	m.say("  base: %s (%s)", m.base, *base)
	fork, err := m.git("merge-base", m.base, m.head)
	if err != nil {
		return m.unread("no merge-base between %s and %s: %v", *base, *head, err)
	}
	m.say("  merge-base: %s", fork)
	count, err := m.git("rev-list", "--count", m.head+".."+m.base)
	if err != nil {
		return m.unread("the currency distance could not be counted: %v", err)
	}
	behind, _ := strconv.Atoi(count)
	m.say("  currency: head is %d commit(s) behind the base — ADVISORY, this never fails the check.", behind)
	m.say("            (measured 2026-08-13: 52 of 52 open PRs in this repo are behind main; a gate here reds the whole queue)\n")
	if err := m.trial(); err != nil {
		return m.unread("the trial merge could not be computed: %v\nNo conclusion is drawn about this merge — this is the absence of a check, not a pass.", err)
	}
	m.staleBase()
	m.ruleNumbers()
	if *probe == "" {
		m.note("no --probe given: NOTHING WAS COMPILED. The emit() arity class of collision is not covered by this run.")
	} else {
		m.builds()
	}
	return m.verdict()
}

func (m *mergeCheck) verdict() int {
	m.say("")
	for _, part := range []struct {
		label string
		lines []string
	}{{"notice", m.notices}, {"could-not-check", m.unknown}, {"checked-failed", m.failed}} {
		for _, line := range part.lines {
			m.say("%s: %s", part.label, line)
		}
	}
	m.say("\nCollision shapes this check CANNOT see — read them before treating a clean run as safe:")
	for _, b := range mergeBlindSpots {
		m.say("  · %s", b)
	}
	m.say("\nmergecheck does not merge, flip, approve, or push. Merge is always the human's.\n")
	if n := len(m.unknown); n > 0 {
		m.say("VERDICT: could-not-check — %d probe(s) did not run. This is NOT a pass.", n)
		return 2
	}
	if n := len(m.failed); n > 0 {
		m.say("VERDICT: checked-failed — %d merge-introduced finding(s).", n)
		return 1
	}
	m.say("VERDICT: checked-clean for the probes listed above, and only those.")
	return 0
}

// trial merges the two in git's object store, without touching the checkout.
func (m *mergeCheck) trial() error {
	out, err := m.v.git.run("merge-tree", "--write-tree", "--name-only", m.base, m.head)
	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
	m.tree = strings.TrimSpace(lines[0])
	exit := (*exec.ExitError)(nil)
	switch {
	case err == nil && m.tree == "":
		return errors.New("git merge-tree reported success but printed no tree oid")
	case err != nil && !(errors.As(err, &exit) && exit.ExitCode() == 1):
		return fmt.Errorf("git merge-tree --write-tree failed (git >= 2.38 required): %s", either(strings.TrimSpace(stderrOf(err)), err.Error()))
	case err != nil:
		var conflicts []string
		for _, line := range lines[1:] {
			if line = strings.TrimSpace(line); line == "" {
				break
			}
			conflicts = append(conflicts, line)
		}
		if len(conflicts) > 0 {
			m.fail("TEXTUAL CONFLICT in %d path(s): %s", len(conflicts), strings.Join(conflicts, ", "))
			return nil
		}
	}
	m.say("checked-clean: the trial merge is textually clean (merged tree %s).", m.tree)
	m.say("  This is the WEAKEST result in this report and the one most often over-read. Every")
	m.say("  incident in #54 merged cleanly. \"No conflict\" means git could combine the bytes.")
	return nil
}

// staleBase finds files CI runs that the branch does not have yet.
func (m *mergeCheck) staleBase() {
	files := func(side, commit string) ([]string, bool) {
		out, err := m.git("ls-tree", "-r", "--name-only", commit)
		if err != nil {
			m.lost("stale-base probe: the %s tree could not be listed: %v", side, err)
		}
		return strings.Split(out, "\n"), err == nil
	}
	base, ok := files("base", m.base)
	head, ok2 := files("head", m.head)
	if !ok || !ok2 {
		return
	}
	var missing []string
	for _, f := range base {
		for _, dir := range []string{".github/scripts/", ".github/actions/", ".github/workflows/"} {
			if strings.HasPrefix(f, dir) && !slices.Contains(head, f) {
				missing = append(missing, f)
			}
		}
	}
	if len(missing) == 0 {
		m.say("checked-clean: no CI-invoked path exists on the base and is missing from your head (no stale-base exit-127 class).")
		return
	}
	slices.Sort(missing)
	m.note("STALE-BASE: the base carries %d CI-invoked path(s) your head does not have — %s.\n"+
		"    Your branch is STALE here, not BROKEN. A CI job that calls one of these against your\n"+
		"    tree fails with exit 127 (file not found) and the failure is about currency, not your\n"+
		"    work. Measured 2026-08-13: 46 of 52 open PRs predate .github/scripts/verify-inscope.sh\n"+
		"    alone. Resync before you investigate the failure.", len(missing), strings.Join(missing, ", "))
}

// rules is the brief rules as a tree has them; ok is false when it has none.
func (m *mergeCheck) rules(tree string) (text string, ok bool, err error) {
	text, err = m.v.git.run("cat-file", "-p", tree+":"+briefRulesDoc)
	if err == nil {
		return text, true, nil
	}
	said := stderrOf(err)
	if strings.Contains(said, "does not exist") || strings.Contains(said, "exists on disk, but not in") {
		return "", false, nil
	}
	return "", false, fmt.Errorf("git cat-file %s:%s: %s", tree, briefRulesDoc, strings.TrimSpace(said))
}

func (m *mergeCheck) ruleNumbers() {
	merged, ok, err := m.rules(m.tree)
	if err != nil {
		m.lost("numbering-space probe: %s could not be read from the merged tree: %v", briefRulesDoc, err)
		return
	}
	if !ok {
		m.say("checked-clean: %s is not present in the merged tree — numbering-space probe not applicable.", briefRulesDoc)
		return
	}
	mine, _, err := m.rules(m.head)
	if err != nil {
		m.lost("numbering-space probe: %s could not be read from the head tree, so merge-introduced and pre-existing cannot be told apart: %v", briefRulesDoc, err)
		return
	}
	had, clashes, before := numberClashes(mine), numberClashes(merged), len(m.failed)
	for _, c := range clashes {
		if in(c, had...) {
			m.note("PRE-EXISTING numbering collision (already on your branch, the merge did not create it): %s", c)
		} else {
			m.fail("MERGE-INTRODUCED numbering collision — invisible in either diff alone, present in the tree you would land: %s", c)
		}
	}
	if len(clashes) == 0 {
		m.say("checked-clean: no rule-number collision in the merged copy of %s.", briefRulesDoc)
	} else if len(m.failed) == before {
		m.say("checked-failed(pre-existing): %d numbering collision(s) in the merged tree, all already present on your head.", len(clashes))
	}
}

// builds compiles the merged tree, and the branch alone when that fails, to tell whose failure it is.
func (m *mergeCheck) builds() {
	merged, err := m.build(m.tree)
	if err != nil {
		m.lost("build probe: the merged tree could not be materialised or run: %v", err)
		return
	}
	var broken []string
	for module, b := range merged {
		if b.code != 0 {
			broken = append(broken, module)
		}
	}
	if len(broken) == 0 {
		m.say("checked-clean: `%s` exits 0 over all %d project module(s) in the merged tree.", buildProbe, len(merged))
		return
	}
	tree, err := m.git("rev-parse", m.head+"^{tree}")
	if err != nil {
		m.lost("build probe: cannot resolve the head tree: %v", err)
		return
	}
	alone, err := m.build(tree)
	if err != nil {
		m.lost("build probe: cannot compare with head: %v", err)
		return
	}
	slices.Sort(broken)
	for _, module := range broken {
		before, there := alone[module]
		after := merged[module]
		switch {
		case !there:
			m.lost("build probe: failing module %s has no counterpart on your head", module)
		case before.code == 0:
			said := "      " + strings.ReplaceAll(strings.TrimRight(after.out, "\n"), "\n", "\n      ")
			m.fail("MERGE-INTRODUCED: `%s` in %s exits 0 on your head and %d over the merged tree.\n    Output:\n%s", buildProbe, module, after.code, said)
		case before.unloaded || after.unloaded:
			m.lost("build probe: cannot load the packages and dependencies of %s with the local toolchain", module)
		case before != after:
			m.lost("build probe: %s fails differently on your head and the merged tree", module)
		default:
			m.note("PRE-EXISTING: `%s` in %s fails identically over the merged tree and on your head alone.", buildProbe, module)
		}
	}
}

type moduleBuild struct {
	code     int
	out      string
	unloaded bool // the packages could not even be listed
}

// build compiles every Go module of a tree in a scratch directory, with the local toolchain and nothing fetched.
func (m *mergeCheck) build(tree string) (map[string]moduleBuild, error) {
	dir, err := os.MkdirTemp("", "statusgen-mergecheck-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	if err := m.unpack(tree, dir); err != nil {
		return nil, err
	}
	tool, err := exec.LookPath("go")
	if err != nil {
		return nil, err
	}
	if !filepath.IsAbs(tool) {
		return nil, errors.New("the Go tool must resolve to an absolute path")
	}
	env := []string{"GO111MODULE=on", "GOWORK=off", "GOENV=off", "GOTOOLCHAIN=local", "GOPROXY=off"}
	for _, key := range strings.Fields("PATH HOME USERPROFILE LOCALAPPDATA SYSTEMROOT TMPDIR TEMP TMP GOCACHE GOMODCACHE GOPATH XDG_CACHE_HOME") {
		if val, ok := os.LookupEnv(key); ok {
			env = append(env, key+"="+val)
		}
	}
	goIn := func(module, when string, args ...string) (*exec.Cmd, error) {
		cmd := exec.Command("go", args...)
		if cmd.Path != tool {
			return nil, errors.New("the Go tool path changed during " + when)
		}
		cmd.Dir, cmd.Env = module, env
		return cmd, nil
	}
	built := map[string]moduleBuild{}
	err = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case d.IsDir() && in(d.Name(), ".git", "vendor", "node_modules", "testdata"):
			return filepath.SkipDir
		case d.IsDir() || d.Name() != "go.mod":
			return nil
		case !d.Type().IsRegular():
			return fmt.Errorf("expected a regular go.mod at %s", path)
		}
		module := filepath.Dir(path)
		rel, err := filepath.Rel(dir, module)
		if err != nil {
			return err
		}
		cmd, err := goIn(module, "the build probe", "build", "./...")
		if err != nil {
			return err
		}
		out, err := cmd.CombinedOutput()
		b := moduleBuild{out: string(out)}
		if err == nil && strings.Contains(b.out, "matched no packages") {
			return fmt.Errorf("no buildable Go packages in %s", rel)
		}
		if err != nil {
			exit := (*exec.ExitError)(nil)
			if !errors.As(err, &exit) || exit.ExitCode() < 0 {
				return fmt.Errorf("cannot build %s: %w", rel, err)
			}
			list, err := goIn(module, "dependency loading", "list", "-deps", "./...")
			if err != nil {
				return err
			}
			b.code, b.unloaded = exit.ExitCode(), list.Run() != nil
		}
		built[filepath.ToSlash(rel)] = b
		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(built) == 0 {
		return nil, errors.New("no project Go module found")
	}
	return built, nil
}

func (m *mergeCheck) unpack(tree, dir string) error {
	archive := exec.Command("git", "-C", m.v.root, "archive", "--format=tar", tree)
	untar := exec.Command("tar", "-x", "-C", dir)
	pipe, err := archive.StdoutPipe()
	if err != nil {
		return err
	}
	defer pipe.Close()
	var said, saidToo bytes.Buffer
	untar.Stdin, archive.Stderr, untar.Stderr = pipe, &said, &saidToo
	if err := untar.Start(); err != nil {
		return err
	}
	if err := archive.Start(); err != nil {
		pipe.Close() // or tar waits for it for ever
		_ = untar.Wait()
		return err
	}
	archived := archive.Wait()
	pipe.Close()
	untarred := untar.Wait()
	why := strings.TrimSpace(said.String() + "\n" + saidToo.String())
	if archived != nil {
		return fmt.Errorf("git archive %s: %s", tree, why)
	}
	if untarred != nil {
		return fmt.Errorf("tar -x: %s", why)
	}
	return nil
}
