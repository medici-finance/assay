package board

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/git"
)

// --diff-base: lint the working tree and its merge base, and fail only on what the difference introduced.

// DiffLint is one such run over some roots.
type DiffLint struct {
	Config *Config
	Base   string
	All    bool
	Pass   []string // flags handed to both inner runs
}

// NotRebuilt is the exit code of a run that needed something this build does not do. It is never a pass.
const NotRebuilt = 99

type lintRun struct {
	problems, notices []string
	err               error
	gap               string
}

type comparison struct {
	introduced, demoted, notices, promoted []string
	carried, examined, historical          int
	incomparable, unratcheted              string // why the trees, or their notices, were not compared
	uncounted                              string // why the count may hold briefs closed long ago
}

func (d DiffLint) Run(roots []string) int {
	total, failed := 0, 0
	for _, root := range roots {
		if len(roots) > 1 {
			fmt.Fprintf(os.Stderr, "statusgen: === root %s ===\n", root)
		}
		c, err := d.compare(root)
		if err != nil {
			fmt.Fprintln(os.Stderr, "statusgen: --diff-base:", err)
			failed++
			continue
		}
		c.print()
		total += len(c.introduced) + len(c.promoted)
	}
	switch {
	case total > 0:
		fmt.Printf("LINT: FAIL %d problem(s)\n", total)
	case failed > 0:
		fmt.Printf("LINT: FAIL %d root(s) could not be linted\n", failed)
	default:
		fmt.Println("LINT: PASS")
		return 0
	}
	return 1
}

func (d DiffLint) compare(root string) (*comparison, error) {
	v := NewView(root, d.Config, Options{Mode: "lint"})
	defer v.git.close()
	base, whole := d.mergeBase(v)
	headDone := make(chan lintRun, 1)
	go func() { headDone <- d.lint(root, base, os.Environ()) }()
	var was lintRun
	baseRoot := ""
	if whole == "" {
		baseRoot, was, whole = d.lintBase(v, base)
	}
	head := <-headDone
	if head.err != nil {
		return nil, fmt.Errorf("could-not-check: head lint of %s: %w — no base-vs-diff comparison was made", root, head.err)
	}
	if missing := head.gap + was.gap; missing != "" {
		gap(missing)
	}
	c := &comparison{notices: head.notices}
	if whole != "" {
		c.introduced, c.incomparable = head.problems, whole
		c.unratcheted = "no base tree to compare against (see the diff-lint could-not-check above)"
		return c, nil
	}
	if was.err != nil {
		return nil, fmt.Errorf("could-not-check: base lint of %s (commit %s): %w — no base-vs-diff comparison was made", baseRoot, short12(base), was.err)
	}
	c.compareProblems(head.problems, was.problems, root, baseRoot)
	changed, err := v.changedBriefs(base)
	if err != nil {
		c.unratcheted = fmt.Sprintf("the briefs this diff changes could not be listed (%v)", err)
		return c, nil
	}
	c.ratchet(head.notices, was.notices, root, baseRoot, changed)
	if !d.All {
		v.RecordBase = base
		if err := v.load(); err != nil {
			c.uncounted = err.Error()
			return c, nil
		}
		old := v.standing().old
		for p := range changed {
			if old[filepath.Base(filepath.Dir(p))+"/"+filepath.Base(p)] {
				c.examined--
				c.historical++
			}
		}
	}
	return c, nil
}

// mergeBase finds the commit to compare with, or says why there is none and the lint runs at full strength.
func (d DiffLint) mergeBase(v *View) (base, whole string) {
	ref := d.Base
	if strings.TrimSpace(ref) == "" {
		ref = remoteMain
	}
	head, err := v.git.run("rev-parse", "HEAD")
	if head = strings.TrimSpace(head); err != nil {
		return "", fmt.Sprintf("base ref %q could not be resolved to a merge-base with HEAD (%v) — every problem below is reported at full strength, none demoted", d.Base, fmt.Errorf("rev-parse HEAD: %w", v.noHead(err)))
	}
	out, err := exec.Command("git", "-C", v.root, "merge-base", "HEAD", ref).Output()
	base = strings.TrimSpace(string(out))
	switch {
	case err != nil:
		return "", fmt.Sprintf("base ref %q could not be resolved to a merge-base with HEAD (%v) — every problem below is reported at full strength, none demoted", ref, fmt.Errorf("merge-base HEAD %s: %w", ref, err))
	case base == head:
		return base, fmt.Sprintf("base (%s) resolves to HEAD — nothing to diff against, so this is a full `--lint` (demoting against an identical tree would silence every real problem)", short12(base))
	}
	return base, ""
}

// materialise checks a commit out in a worktree of its own; the caller drops it.
func (v *View) materialise(commit string) (dir string, drop func(), err error) {
	if dir, err = os.MkdirTemp("", "statusgen-lint-audit-"); err != nil {
		return "", nil, err
	}
	if out, err := exec.Command("git", "-C", v.root, "worktree", "add", "--detach", "--quiet", dir, commit).CombinedOutput(); err != nil {
		return "", nil, errors.Join(fmt.Errorf("worktree add %s: %v: %s", commit, err, strings.TrimSpace(string(out))), os.RemoveAll(dir))
	}
	return dir, func() {
		if out, err := exec.Command("git", "-C", v.root, "worktree", "remove", "--force", dir).CombinedOutput(); err != nil {
			fmt.Fprintf(os.Stderr, "statusgen: temporary worktree %s was not unregistered: %v: %s\n", dir, err, strings.TrimSpace(string(out)))
		}
		if err := os.RemoveAll(dir); err != nil {
			fmt.Fprintf(os.Stderr, "statusgen: temporary worktree %s was not deleted: %v\n", dir, err)
		}
	}, nil
}

// lintBase lints the merge base in a worktree of its own, and leaves none behind.
func (d DiffLint) lintBase(v *View, base string) (baseRoot string, run lintRun, whole string) {
	top := v.git.line("rev-parse", "--show-toplevel")
	at, err := filepath.Abs(v.root)
	if err == nil {
		at, err = filepath.EvalSymlinks(at)
	}
	rel, relErr := filepath.Rel(top, at)
	if err = errors.Join(err, relErr); err != nil {
		return "", run, fmt.Sprintf("could not locate the root inside its worktree (%v) — full-strength lint, none demoted", err)
	}
	dir, drop, err := v.materialise(base)
	if err != nil {
		return "", run, fmt.Sprintf("base tree %s could not be materialised (%v) — a shallow checkout that lacks the base commit produces this; fetch enough history to reach the merge-base. Full-strength lint, none demoted", short12(base), err)
	}
	defer drop()
	env := slices.DeleteFunc(os.Environ(), func(kv string) bool { // the event describes the change, not its base
		return strings.HasPrefix(kv, "GITHUB_EVENT_NAME=") || strings.HasPrefix(kv, "GITHUB_EVENT_PATH=")
	})
	baseRoot = filepath.Join(dir, rel)
	return baseRoot, d.lint(baseRoot, base, env), ""
}

func (d DiffLint) lint(root, base string, env []string) lintRun {
	if base == "" {
		base = "unresolved"
	}
	return ownLint(env, append([]string{"--root", root, "--lint", "--record-base", base}, d.Pass...)...)
}

// ownLint runs this program's own lint and believes it only when its lines, verdict and exit code agree.
func ownLint(env []string, args ...string) (r lintRun) {
	exe, err := os.Executable()
	if err != nil {
		exe = "statusgen"
	}
	cmd := exec.Command(exe, args...)
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	if exited := (*exec.ExitError)(nil); err != nil && !errors.As(err, &exited) {
		r.err = fmt.Errorf("exec %s --lint: %w", cmd.Path, err)
		return r
	}
	var verdicts []string
	stopped, last := false, "no diagnostic"
	for l := range strings.SplitSeq(string(out), "\n") {
		switch {
		case l == "statusgen: stopped before the checks ran":
			stopped = true
		case strings.HasPrefix(l, "PROBLEM:"):
			r.problems = append(r.problems, l)
		case strings.HasPrefix(l, "NOTICE:"):
			r.notices = append(r.notices, l)
		case strings.HasPrefix(l, "LINT: "):
			verdicts = append(verdicts, l)
		case strings.HasPrefix(l, "statusgen:"), strings.HasPrefix(l, "panic:"), strings.HasPrefix(l, "fatal error:"):
			last = l
		}
	}
	want, code := "LINT: PASS", 0
	if n := len(r.problems); n > 0 {
		want, code = fmt.Sprintf("LINT: FAIL %d problem(s)", n), 1
	}
	got := cmd.ProcessState.ExitCode()
	if got == NotRebuilt {
		r.gap = strings.TrimPrefix(last, "statusgen: not rebuilt yet: ")
	} else if stopped || got != code || len(verdicts) != 1 || verdicts[0] != want {
		r.err = fmt.Errorf("the lint did not complete (exit %d, verdict line(s) %q, %d PROBLEM line(s)): %s", got, verdicts, len(r.problems), last)
	}
	return r
}

// bareLine drops the PROBLEM or NOTICE lead and every spelling of the tree's own path, followed by sep.
func bareLine(line, root, sep string) string {
	line = strings.TrimSpace(line)
	for _, lead := range []string{"PROBLEM:", "NOTICE:"} {
		if rest, ok := strings.CutPrefix(line, lead); ok {
			line = strings.TrimSpace(rest)
			break
		}
	}
	at := []string{root}
	if abs, err := filepath.Abs(root); err == nil {
		at = append(at, abs)
		if real, err := filepath.EvalSymlinks(abs); err == nil {
			at = append(at, real)
		}
	}
	slices.SortStableFunc(at, func(a, b string) int { return len(b) - len(a) })
	for _, r := range at {
		if !in(r, "", ".", "/") {
			line = strings.ReplaceAll(line, r+sep, "")
		}
	}
	return line
}

func (c *comparison) compareProblems(head, was []string, root, baseRoot string) {
	key := func(p, root string) string { return strings.TrimPrefix(strings.TrimSpace(bareLine(p, root, "")), "/") }
	old, seen := map[string]bool{}, map[string]bool{}
	for _, p := range was {
		old[key(p, baseRoot)] = true
	}
	for _, p := range head {
		k := key(p, root)
		switch {
		case seen[k]:
		case old[k]:
			c.demoted = append(c.demoted, p)
		default:
			c.introduced = append(c.introduced, p)
		}
		seen[k] = true
	}
}

// ratchet promotes a finding that is new on a brief this change touched.
func (c *comparison) ratchet(head, was []string, root, baseRoot string, changed map[string]string) {
	c.examined = len(changed)
	old, seen := map[finding]bool{}, map[finding]bool{}
	for _, n := range was {
		if f, ok := ratcheted(n, baseRoot); ok {
			old[f] = true
		}
	}
	c.notices = slices.DeleteFunc(slices.Clone(head), func(n string) bool {
		f, ok := ratcheted(n, root)
		before, touched := changed[f.path]
		if !ok || !touched || seen[f] {
			return false
		}
		seen[f] = true
		at := f
		if at.path = before; before != "" && old[at] {
			c.carried++
			return false
		}
		c.promoted = append(c.promoted, n)
		return true
	})
	c.notices = slices.DeleteFunc(c.notices, func(n string) bool { return slices.Contains(c.promoted, n) })
	slices.Sort(c.promoted)
}

// noHead is why there is no HEAD, in the words of the reader that looks for it first.
func (v *View) noHead(err error) error {
	switch _, _, odd, failed := git.OpenPlain(v.root); {
	case failed != nil:
		return failed
	case odd == "":
		return errors.New("reference not found")
	}
	return err
}

func (c *comparison) print() {
	lead := func(p string) string { return bareLine(p, "", "") }
	say := func(format string, a ...any) { fmt.Fprintf(os.Stderr, format+"\n", a...) }
	notices := slices.Clone(c.notices)
	if c.incomparable != "" {
		notices = append(notices, "diff-lint could-not-check: "+c.incomparable)
	}
	for _, p := range c.demoted {
		notices = append(notices, "[pre-existing on base] "+lead(p))
	}
	slices.Sort(notices)
	for _, n := range notices {
		say("NOTICE: %s", n)
	}
	if c.unratcheted != "" {
		say("NOTICE: notice-ratchet could-not-check: %s"+" — actionable notices on changed briefs are reported as NOTICE only, none compared", c.unratcheted)
	}
	for _, p := range c.introduced {
		say("PROBLEM: %s", lead(p))
	}
	for _, p := range c.promoted {
		say("PROBLEM: [notice-ratchet] new actionable finding on a changed brief, absent at the merge-base: %s", lead(p))
	}
	if c.incomparable != "" {
		say("diff-lint: base-vs-diff comparison UNAVAILABLE — %d problem(s) reported at full strength, 0 demoted", len(c.introduced))
	} else {
		say("diff-lint: %d base-side problem(s) demoted to NOTICE, %d diff-introduced problem(s)", len(c.demoted), len(c.introduced))
	}
	if c.unratcheted != "" {
		say("diff-lint: notice-ratchet comparison UNAVAILABLE — no new-notice result is claimed")
		return
	}
	fmt.Fprintf(os.Stderr, "diff-lint: notice-ratchet: %d new actionable notice(s) promoted to PROBLEM across %d compared changed brief(s), %d already at the base stay NOTICE\n", len(c.promoted), c.examined, c.carried)
	if c.historical > 0 {
		fmt.Fprintf(os.Stderr, "diff-lint: notice-ratchet: %d changed brief(s) closed at the base not counted as compared — their historical findings are summarised; --all compares them\n", c.historical)
	}
	if c.uncounted != "" {
		say("NOTICE: notice-ratchet could-not-check: which changed briefs are historical could not be read (%s) — the compared count may include them", c.uncounted)
	}
}

// finding is a notice about one brief, told apart from the others on that brief.
type finding struct{ path, rule, row, subject string }

var (
	rowRules = strings.Fields(`ere-literal-pipe grep-zero-count pipeline-exit-sunk rE2-literal-pipe unsubstituted-metavar gorun-exit
		bre-alternation shredded-cell moving-ref gnu-only gotest-run-vacuous prose-led-command cmd-marker-ambiguous
		cmd-marker-overrides-command cmd-marker-not-honoured cmd-marker-vacuous grep-pipe-zero-count verify-row-portability
		trivially-green no-output-assertion`)
	briefRules = []string{"declared-file-alias", "id-dereference", "risk-files-crossread", "table-touches-no-files"}

	ratchetRowRe     = regexp.MustCompile(`^(\S+\.md): (Verify row |a Verify row)`)
	ratchetTagRe     = regexp.MustCompile(` \[([A-Za-z0-9-]+)\]`)
	ratchetLeadRe    = regexp.MustCompile(`^\[([A-Za-z0-9-]+)\] (\S+\.md): (.*)$`)
	ratchetPathRe    = regexp.MustCompile(`^(\S+\.md): \[([A-Za-z0-9-]+)\] (.*)$`)
	ratchetPlainRe   = regexp.MustCompile(`^(\S+\.md): (.*)$`)
	ratchetUnknownRe = regexp.MustCompile(`^(?:COULD-NOT-CHECK|identifier dereference COULD-NOT-CHECK|brief \S+ COULD-NOT-CHECK)\b`)
	backtickedRe     = regexp.MustCompile("`([^`]*)`")
	declaresRe       = regexp.MustCompile(`declares path ("(?:[^"\\]|\\.)*")`)

	untaggedFindings = []struct {
		rule string
		re   *regexp.Regexp
	}{
		{"consumers-prose", regexp.MustCompile(`^consumers: is a prose paragraph()`)},
		{"consumers-no-verify-row", regexp.MustCompile(`^brief \S+ carries consumers: but no Verify row runs ()`)},
		{"consumers-unrouted", regexp.MustCompile(`^consumers entry ("(?:[^"\\]|\\.)*") names no routing`)},
		{"consumers-followup-no-target", regexp.MustCompile(`^consumers entry ("(?:[^"\\]|\\.)*") routes to a follow-up but names no`)},
		{"consumers-followup-one-way", regexp.MustCompile(`^consumers entry ("(?:[^"\\]|\\.)*") routes to follow-up \S+, but \S+ never references `)},
		{"consumers-out-of-scope-no-reason",
			regexp.MustCompile(`^consumers entry ("(?:[^"\\]|\\.)*") is routed out-of-scope with no substantive reason`)},
		{"checkBriefFiles/why-absent", regexp.MustCompile(`^brief \S+ has no why:()`)},
		{"checkBriefFiles/why-substance", regexp.MustCompile(`^brief \S+ has a why: that fails the substance floor()`)},
		{"checkBriefFiles/exec-tier-why-absent", regexp.MustCompile(`^brief \S+ has exec-tier: strong but no exec-tier-why()`)},
	}
)

func isBriefPath(p string) bool {
	name := filepath.Base(p)
	return strings.HasPrefix(name, "brief-") && strings.HasSuffix(name, ".md")
}

func firstGroup(re *regexp.Regexp, s string) string {
	if m := re.FindStringSubmatch(s); m != nil {
		return m[1]
	}
	return ""
}

// ratcheted reads a notice line into a finding, for the rules that may not gain one on a changed brief.
func ratcheted(line, root string) (f finding, ok bool) {
	s := strings.TrimSpace(strings.ReplaceAll(bareLine(line, filepath.Clean(root), "/"), "./docs/", "docs/"))
	if m := ratchetRowRe.FindStringSubmatch(s); m != nil {
		tail, tagged := s[len(m[0]):], false
		for _, at := range ratchetTagRe.FindAllStringSubmatchIndex(tail, -1) {
			if at[1] >= len(tail) || tail[at[1]] != ' ' {
				continue
			}
			tagged = true
			row, rule := tail[:at[0]], tail[at[2]:at[3]]
			if !slices.Contains(rowRules, rule) || m[2] == "a Verify row" && row != "" {
				continue
			}
			f = finding{path: m[1], rule: rule, row: row}
			if row == "" {
				f.subject = firstGroup(backtickedRe, tail[at[1]+1:])
			}
			return f, isBriefPath(m[1])
		}
		if tagged {
			return f, false
		}
	}
	if m := ratchetLeadRe.FindStringSubmatch(s); m != nil {
		f = finding{path: m[2], rule: m[1]}
		switch m[1] {
		case "id-dereference", "declared-file-alias":
			f.subject = firstGroup(backtickedRe, m[3])
		case "risk-files-crossread":
			f.subject = firstGroup(declaresRe, m[3])
		}
		return f, slices.Contains(briefRules, m[1]) && isBriefPath(m[2]) && !ratchetUnknownRe.MatchString(m[3])
	}
	if m := ratchetPathRe.FindStringSubmatch(s); m != nil {
		return finding{path: m[1], rule: m[2]}, slices.Contains(briefRules, m[2]) && isBriefPath(m[1]) && !ratchetUnknownRe.MatchString(m[3])
	}
	if m := ratchetPlainRe.FindStringSubmatch(s); m != nil && isBriefPath(m[1]) {
		for _, u := range untaggedFindings {
			if hit := u.re.FindStringSubmatch(m[2]); hit != nil {
				return finding{path: m[1], rule: u.rule, subject: hit[1]}, true
			}
		}
	}
	return f, false
}

func short12(id string) string { return id[:min(12, len(id))] }
