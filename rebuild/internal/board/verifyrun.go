package board

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
)

// `verifyrun` runs the rows of a brief's Verify table and records in its Evidence section what came of them, under the
// name of whoever ran it. Every refusal, and a run that proves nothing, ends with exit code 2.

const (
	rowTimeout       = 10 * time.Minute
	harnessEnvFile   = "ASSAY_VERIFY_ENV_FILE"
	noIdentity       = "could-not-attribute — no executing identity is available (no GITHUB_ACTOR under GitHub Actions, no git user.name/user.email in this repo). Refusing to write a witness with no runner: an unattributed witness is not a witness, and inventing a placeholder would make the one field naming who ran this the one field anybody could have written. Set the repo's git identity and re-run."
	belowTheToplevel = "refusing --root %s: it is the subdirectory %s, below its repository's toplevel. Rows run in --root, but coverage judges their paths from the toplevel and the witness does not record where they ran, so a file there could shadow a different one at the toplevel. Run from the toplevel (omit --root, or pass the repository's root)."
)

var (
	namesRunner   = []string{"runner", "run-as", "as", "identity", "attribution", "who"}
	notInRunnerRe = regexp.MustCompile(`[^0-9A-Za-z_]+`)
	readSetEntry  = regexp.MustCompile(`^(?:\?\?|A ) (.+)/` + readSetDir + `/([0-9a-f]{64})$`)
)

// runFlags are the command line as given.
type runFlags struct {
	given map[string]bool
	args  []string

	brief, root, sandbox, base, delivering, baseLog, envFile, inputRoot, lane, rows, register string
	check, dryRun, ci, inContainer, failFirst, rule51, forge                                  bool
	timeout                                                                                   time.Duration

	record, receipt, image, historyPack, witness string // a container run, and protected tables

	open, close, sourceAcceptance                      bool // the host's steps around one
	out, historyOut, modules, roster, gitDir, observed string

	digest, credit, creditCI bool
	source                   string
}

func (f *runFlags) read(args []string, stderr io.Writer) (*flag.FlagSet, error) {
	fs := verbFlags("verifyrun", stderr)
	fs.Usage = func() {}
	fs.DurationVar(&f.timeout, "timeout", rowTimeout, "per-row wall-clock limit")
	for name, to := range map[string]*string{
		"brief": &f.brief, "acceptance-record": &f.record, "root": &f.root, "base": &f.base, "delivering-commit": &f.delivering,
		"base-log": &f.baseLog, "env-file": &f.envFile, "admission-receipt": &f.receipt, "container-image-digest": &f.image,
		"input-root": &f.inputRoot, "service-lane": &f.lane, "out": &f.out, "history-out": &f.historyOut, "module-cache": &f.modules,
		"roster-copy": &f.roster, "git-history": &f.gitDir, "history-pack": &f.historyPack, "kubernetes-observation": &f.observed,
		"witness": &f.witness, "source": &f.source, "rows": &f.rows, "register-commit": &f.register, "sandbox": &f.sandbox,
	} {
		fs.StringVar(to, name, "", "")
	}
	f.sandbox = sandboxUnshare
	for name, to := range map[string]*bool{
		"acceptance-forge": &f.forge, "source-acceptance": &f.sourceAcceptance, "check": &f.check, "dry-run": &f.dryRun, "ci": &f.ci,
		"in-container": &f.inContainer, "fail-first": &f.failFirst, "open-bracket": &f.open, "close-bracket": &f.close, "credit": &f.credit,
		"ci-workflow-token": &f.creditCI, "bracket-digest": &f.digest, "rule51": &f.rule51,
	} {
		fs.BoolVar(to, name, false, "")
	}
	f.given = map[string]bool{}
	if err := fs.Parse(args); err != nil {
		return nil, err
	}
	fs.Visit(func(set *flag.Flag) { f.given[set.Name] = true })
	f.args = fs.Args()
	return fs, nil
}

// clause is the first reason a list of conditions gives, or "".
type clause struct {
	is  bool
	why string
}

func firstOf(all ...clause) string {
	for _, f := range all {
		if f.is {
			return f.why
		}
	}
	return ""
}

func (f *runFlags) boxed() bool { return f.sandbox == sandboxNetns }

// notHost is whether something else than a run of rows on this host was asked for.
func (f *runFlags) notHost() bool { return f.check || f.inContainer || f.open || f.close || f.digest }

func (f *runFlags) misused() string {
	left := f.args
	if f.brief == "" && len(left) > 0 {
		left = left[1:]
	}
	hint := ""
	if slices.ContainsFunc(left, func(a string) bool { return strings.HasPrefix(a, "-") }) {
		hint = "; flags go before the brief path"
	}
	const hostOnly = " runs rows in the host lane only: it does not combine with --check, --in-container, --sandbox " + sandboxNetns + " or the bracket steps; no row ran"
	return firstOf(
		clause{len(left) > 0, fmt.Sprintf("unexpected argument(s) after the brief: %q%s. No row ran", left, hint)},
		clause{f.sourceAcceptance && (!f.open || f.record == ""), "--source-acceptance requires --open-bracket and --acceptance-record"},
		clause{f.rule51 && (f.notHost() || f.boxed()), "--rule51" + hostOnly},
		clause{f.register != "" && (f.notHost() || f.boxed()), "--register-commit applies to a host row run only" + hostOnly[strings.Index(hostOnly, ": it"):]},
		clause{f.register != "" && !fullSHARe.MatchString(f.register), "--register-commit takes a full 40-hex lowercase commit id; no row ran"},
		clause{f.baseLog != "" && (!f.failFirst || f.notHost()), "--base-log requires --fail-first row execution; no row ran"},
		clause{f.given["delivering-commit"] && f.delivering == "", "explicit --delivering-commit is empty; no row ran"},
		clause{f.given["base"] && f.base == "", "explicit --base is empty; no row ran"},
		clause{f.given["kubernetes-observation"] && (!f.close || f.observed == ""), "--kubernetes-observation requires --close-bracket and a sha256 digest"},
		clause{f.given["service-lane"] && f.lane != witnessJob, fmt.Sprintf("unknown --service-lane %q: the only lane is %s. No row ran", f.lane, witnessJob)},
		clause{f.given["service-lane"] && !f.boxed(), "--service-lane " + witnessJob + " requires --sandbox=" + sandboxNetns + ": the lane runs only inside the witness Job's loopback-only namespace. No row ran"},
		clause{f.given["service-lane"] && strings.TrimSpace(f.receipt) == "", "--service-lane " + witnessJob + " requires --admission-receipt: the lane serves only an admitted run. No row ran"},
	)
}

// chosenRows reads --rows.
func (f *runFlags) chosenRows() (ids []string, why string) {
	if !f.given["rows"] {
		return nil, ""
	}
	for _, m := range []clause{{f.check, "--check"}, {f.open, "--open-bracket"}, {f.close, "--close-bracket"}, {f.digest, "--bracket-digest"}} {
		if m.is {
			return nil, "refusing --rows with " + m.why + ": it runs no rows, and an audit always covers the whole Verify table. No row ran"
		}
	}
	no := func(format string, a ...any) ([]string, string) { return nil, f.rowsRefused(fmt.Sprintf(format, a...)) }
	if strings.TrimSpace(f.rows) == "" {
		return no("the list is empty; name at least one Verify row ID")
	}
	for i, part := range strings.Split(f.rows, ",") {
		id := briefdoc.NormalizeRowID(part)
		if id == "" {
			return no("element %d is empty; every comma-separated element names one Verify row ID", i+1)
		}
		if in(id, ids...) {
			return no("row %s is named twice", id)
		}
		ids = append(ids, id)
	}
	return ids, ""
}

func (f *runFlags) rowsRefused(why string) string {
	return fmt.Sprintf("refusing --rows %q: %s. No row ran", f.rows, why)
}

func (f *runFlags) misplaced() string {
	opens := func(name, value string) clause {
		return clause{value != "" && !f.open, "--" + name + " only applies to --open-bracket"}
	}
	lane := ""
	switch {
	case f.boxed() && (f.ci || inCI()):
		lane = "refusing --sandbox=" + sandboxNetns + " in the CI lane (--ci or GITHUB_ACTIONS=true): CI re-executes check:ci rows under `unshare --net`, and this mode is for a runner already inside a --network none container"
	case f.boxed() && f.inContainer:
		lane = "refusing --sandbox=" + sandboxNetns + " with --in-container: the harness container verifyrun starts is not a --network none container. Run verifyrun with this mode from inside the --network none container instead"
	case !f.boxed() && f.sandbox != sandboxUnshare:
		lane = fmt.Sprintf("unknown --sandbox %q — the values are %q (the default) and %q", f.sandbox, sandboxUnshare, sandboxNetns)
	}
	return firstOf(
		clause{f.credit || f.source != "" || f.creditCI, "--credit, --source and --ci-workflow-token are read-only options of --bracket-digest"},
		clause{lane != "", lane},
		opens("module-cache", f.modules), opens("roster-copy", f.roster), opens("git-history", f.gitDir), opens("history-out", f.historyOut),
		clause{f.historyPack != "" && (!f.boxed() || !f.failFirst || f.notHost()), "--history-pack applies only to a container-netns --fail-first execution"},
	)
}

// unfit is why the flags of a run of rows do not go together.
func (f *runFlags) unfit(path string) string {
	box := f.boxed()
	return firstOf(
		clause{box && f.record != "" && f.root == "", "protected container execution needs --root; it never derives a root from Git"},
		clause{box && f.record != "" && f.failFirst && !adoptionFile(f.record) && in("", f.historyPack, f.baseLog, f.base, f.delivering),
			"protected container --fail-first needs --history-pack, --base-log, --base and --delivering-commit"},
		clause{box && f.forge, "--acceptance-forge is refused inside the container; approval is read on the host"},
		clause{!box && (f.receipt != "" || f.image != ""),
			"--admission-receipt and --container-image-digest apply only with --sandbox=" + sandboxNetns + " (and --admission-receipt with --close-bracket)"},
		clause{box && f.receipt == "", "refusing --sandbox=" + sandboxNetns + " without --admission-receipt <file>: a container run reads the host open step's receipt, read-only and outside the home, and never runs admission itself. An unattested container run is not a witness; no row ran"},
		clause{box && f.image == "", "refusing --sandbox=" + sandboxNetns + " without --container-image-digest sha256:<64 hex>: the host names the image the rows ran in, and a run whose image cannot be named is could-not-run. No row ran"},
		clause{box && !prefixedSumRe.MatchString(f.image), fmt.Sprintf("refusing --container-image-digest %q: want sha256: followed by 64 lowercase hex digits", f.image)},
		clause{!box && f.witness != "", "--witness applies only with --sandbox=" + sandboxNetns + " and --close-bracket"},
		clause{box && !f.check && !f.dryRun && f.witness == "", "refusing --sandbox=" + sandboxNetns + " without --witness <file> (or --dry-run): the witness is written to a new file outside the home, since writing it into the brief would change the tree the bracket binds. No row ran"},
		clause{f.base != "" && !f.failFirst, "--base only applies to --fail-first"},
		clause{f.delivering != "" && !f.failFirst, "--delivering-commit only applies to --fail-first"},
		clause{f.failFirst && (f.check || f.inContainer), "--fail-first runs rows on two trees; it is refused with --check (which runs nothing) and with --in-container (which does not mount the base)"},
	)
}

// verifyRun is one invocation.
type verifyRun struct {
	runFlags
	stdout, stderr   io.Writer
	path, named      string
	chosen           []string
	verify, evidence string
	home             string // where the rows run
	admission
	runner rowRunner
	who    rowRecord // the runner, tree and date of every row's record
	table  fixedTable
}

// stopped ends a run with a message that goes to stderr.
type stopped struct{ error }

func (r *verifyRun) stop(format string, a ...any) error { return stopped{fmt.Errorf(format, a...)} }

func VerifyRun(args []string, stdout, stderr io.Writer) int {
	refuse := func(format string, a ...any) int {
		fmt.Fprintf(stderr, "statusgen verifyrun: "+format+"\n", a...)
		return 2
	}
	for _, a := range args {
		name, _, _ := strings.Cut(strings.TrimLeft(a, "-"), "=")
		if strings.HasPrefix(a, "-") && in(strings.ToLower(name), namesRunner...) {
			return refuse("refusing %q — the runner is derived from the executing identity (GITHUB_ACTOR, or the repo's git identity), never from an argument. A witness whose runner the caller names is a witness the caller can forge, which would defeat the only thing this record is for.", a)
		}
	}
	r := &verifyRun{stdout: stdout, stderr: stderr}
	switch _, err := r.read(args, stderr); {
	case errors.Is(err, flag.ErrHelp):
		fmt.Fprint(stdout, verifyRunUsage)
		return 0
	case err != nil:
		fmt.Fprint(stderr, verifyRunUsage)
		return 2
	}
	why := r.misused()
	if why == "" {
		r.chosen, why = r.chosenRows()
	}
	if why == "" && r.digest {
		return r.checkBrackets()
	}
	if why == "" {
		why = r.misplaced()
	}
	if why != "" {
		return refuse("%s", why)
	}
	if r.path = r.runFlags.brief; r.path == "" && len(r.args) > 0 {
		r.path = r.args[0]
	}
	r.named, r.path = r.path, belowRoot(r.root, r.path)
	if r.open || r.close || r.out != "" {
		return r.hostStep()
	}
	if why := r.unfit(r.path); why != "" {
		return refuse("%s", why)
	}
	if r.path == "" {
		fmt.Fprint(stderr, verifyRunUsage)
		return 2
	}
	code, err := r.run()
	if err != nil {
		if errors.As(err, &stopped{}) {
			fmt.Fprintln(stderr, err)
			return 2
		}
		return refuse("%v", err)
	}
	return code
}

// belowRoot reads a relative brief path from the root it is named with.
func belowRoot(root, brief string) string {
	if root == "" || brief == "" || filepath.IsAbs(brief) {
		return brief
	}
	if wd, err := os.Getwd(); err == nil && !filepath.IsAbs(root) {
		root = wd + string(filepath.Separator) + root
	}
	return root + string(filepath.Separator) + brief
}

func toplevelOf(path string) string {
	dir := filepath.Dir(path)
	if abs, err := filepath.Abs(dir); err == nil {
		dir = abs
	}
	if top, err := tellGit(dir, "rev-parse", "--show-toplevel"); err == nil && top != "" {
		return top
	}
	if wd, err := os.Getwd(); err == nil {
		return wd
	}
	return "."
}

// belowToplevel is why rows may not run in a directory: it is not the top of its repository.
func belowToplevel(root string) error {
	prefix, err := tellGit(root, "rev-parse", "--show-prefix")
	if err != nil && headOf(root) != "" {
		return fmt.Errorf("refusing --root %s: where it sits in its git repository could not be read (git rev-parse --show-prefix failed), and a witness must be taken at the repository's toplevel", root)
	}
	if prefix = strings.TrimSpace(prefix); err == nil && prefix != "" {
		return fmt.Errorf(belowTheToplevel, root, strings.TrimSuffix(prefix, "/"))
	}
	return nil
}

func headOf(root string) string {
	head, _ := tellGit(root, "rev-parse", "HEAD")
	return strings.TrimSpace(head)
}

// admit has deskdispatch vouch for the run where that is due, and settles where the rows run.
func (r *verifyRun) admit() (err error) {
	root := r.root
	if root == "" {
		root = toplevelOf(r.path)
	}
	r.home = root
	if r.check {
		return nil
	}
	if r.admission, err = checkAdmission(root, r.named); err != nil {
		return err
	}
	if r.admission.home != "" {
		r.path, r.home = r.admission.brief, r.admission.home
		if why := r.wrongRoot(r.root, root); why != "" {
			return errors.New(why)
		}
	} else if r.line != "" {
		r.path = belowRoot(root, r.named)
		if abs, err := filepath.Abs(root); r.named != "" && !filepath.IsAbs(r.named) &&
			(err != nil || realPath(r.path) != realPath(filepath.Join(realPath(abs), r.named))) {
			return fmt.Errorf("refusing --brief %s: under the root %s it does not open the brief admission checked. No row ran", r.named, root)
		}
	}
	if r.root == "" && r.admission.home == "" {
		r.home = toplevelOf(r.path)
	}
	return nil
}

func (r *verifyRun) run() (code int, err error) {
	if err := r.admit(); err != nil {
		return 0, err
	}
	var cred *runCredential
	if r.line != "" && !r.boxed() {
		cred = credentialFor(r.line)
		ownRun = cred
		defer func() { ownRun = nil; cred.close(r.stderr) }()
	}
	switch {
	case r.record != "" && (r.inContainer || r.check):
		return 0, errors.New("--acceptance-record requires host execution and same-repository admission")
	case r.record != "" && r.admission.home != "" && r.failFirst:
		return 0, errors.New("--acceptance-record under cross-repository admission cannot run --fail-first; baseline history is not part of the bound acceptance plan")
	case r.inContainer && r.admission.home != "":
		return 0, fmt.Errorf("refusing --in-container: a cross-repository verifier run executes its Verify rows only in the admitted deliverable home %s on the host; the container would mount that home without the tracking brief, and its inner run would not carry this run's admission", r.home)
	case r.inContainer:
		if err := belowToplevel(r.home); err != nil {
			return 0, err
		}
		return r.runInHarness(), nil
	}
	raw, err := os.ReadFile(r.path)
	if err != nil {
		return 0, err
	}
	if r.verify, r.evidence = sectionsOf(string(raw)); strings.TrimSpace(r.verify) == "" {
		return 0, fmt.Errorf("%s has no `## Verify` section — there is nothing to witness", r.path)
	}
	if r.check {
		return r.audit(), nil
	}
	if err := belowToplevel(r.home); err != nil {
		return 0, err
	}
	if r.who.runner, r.who.runnerSource = executingRunner(r.home); r.who.runner == "" {
		return 0, errors.New(noIdentity)
	}
	if err := r.protect(); err != nil {
		return 0, err
	}
	all, rows, err := r.pickRows()
	if err != nil {
		return 0, err
	}
	if r.line == "" && r.inputRoot != "" {
		fmt.Fprintln(r.stderr, "statusgen verifyrun: --input-root is read only by an admitted run; this run is not admitted, so no declared path input is checked against it (statusgen/50)")
	}
	stop, release := watchSignals()
	defer release()
	r.runner = rowRunner{timeout: r.timeout, sandbox: r.sandbox, ci: r.ci, stop: stop}
	r.runner.findShell()
	if r.line != "" {
		drop, err := r.shareAdmitted(cred)
		if err != nil {
			return 0, err
		}
		defer drop()
	}
	if slices.ContainsFunc(rows, func(row VerifyRow) bool { _, cites := citedRule(row.Expect); return cites }) {
		if r.admission.home != "" {
			r.runner.rules = &standingRules{err: "a cross-repository run's rows run in the deliverable home, which does not hold the brief's register"}
		} else {
			r.runner.rules = openRules(r.home, r.register)
			defer r.runner.rules.git.close()
		}
	}
	var first *baseline
	if r.failFirst {
		if first, err = r.runFirst(rows); err != nil {
			return 0, err
		}
		defer first.keep.close()
	}
	if r.who.tree, err = r.executionTree(); err != nil {
		return 0, err
	}
	if !r.dryRun {
		r.runner.reads = newReadRecorder(r.home, r.path, r.runner.environ())
	}
	r.runner.forgeLint = r.rule51
	r.who.date = time.Now().Format(time.DateOnly)
	ws := r.runner.runRows(r.home, rows, r.who)
	return r.finish(ws, all, first)
}
