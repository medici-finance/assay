package rules

import (
	"cmp"
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/needs"
	"github.com/medici-finance/assay/statusgen/runner"
	"github.com/medici-finance/assay/statusgen/tree"
)

// hasCheck: work with nothing to check can be called done by saying so.
func hasCheck(_ *tree.Tree, b *tree.Brief, out say) {
	if len(b.Checks) == 0 && !otherSchema(b.Meta) {
		out("checks", "it has no check: say what shows that the work is done.")
	}
}

// decidable: the runner itself says whether it could carry the check out and tell the result.
func decidable(_ *tree.Tree, b *tree.Brief, out say) {
	for _, c := range b.Checks {
		if command, runs := c.Runs(); !runs && (c.Class == "model" || c.Class == "human") {
			if c.Text == "" && c.Target == "" && c.Run == "" {
				out(c.ID, "check %s asks a %s to judge but not what: say what to look at.", c.ID, c.Class)
			}
		} else if err := runner.Validate(command); err != nil {
			out(c.ID, "check %s cannot be decided by running it: %v.", c.ID, err)
		}
	}
}

// addedBare is decidable, without the parts of an old check that a conversion took from a list with
// a reviewer: that list left them open knowingly, and the notice goes on naming them.
func addedBare(t *tree.Tree, b *tree.Brief, out say) {
	decidable(t, b, func(key, f string, args ...any) {
		if !slices.ContainsFunc(b.Events, func(e fact.Event) bool {
			c := e.Change
			return c != nil && e.Basis == fact.Imported && c.Check == key && c.List != "" && c.Review != "" && slices.ContainsFunc(b.Checks, func(k fact.Check) bool { return k.ID == key && k.Hash() == c.New })
		}) {
			out(key, f, args...)
		}
	})
}

// undecidable is the same for a brief that has been there a while: one line, not one per check.
func undecidable(t *tree.Tree, b *tree.Brief, out say) {
	var ids []string
	decidable(t, b, func(key, _ string, _ ...any) { ids = append(ids, key) })
	if len(ids) > 0 {
		out("checks", "%d of its %s cannot be decided by running them (%s): give each a command and an expectation.", len(ids), plural(len(b.Checks), "check"), quoteList(ids))
	}
}

// hiding: a script whose last command always succeeds exits 0 whatever happened before it.
func hiding(_ *tree.Tree, b *tree.Brief, out say) {
	for _, c := range b.Checks {
		said := func(e fact.Expect) bool { return e.Kind != "exit" || e.Op != "unknown" && e.Value != "0" }
		if command, runs := c.Runs(); runs && len(command.Expect) > 0 && needs.Hides(c.Run) && !slices.ContainsFunc(command.Expect, said) {
			out(c.ID, "check %s ends in a command that always succeeds, so its exit code 0 says nothing: end with the command that decides, or expect what it prints.", c.ID)
		}
	}
}

// blind: a command whose own words show that its answer says nothing of the work.
func blind(_ *tree.Tree, c fact.Check) []string { return needs.Blind(c.Run) }

// linuxOnly: only a check of class ci always runs on Linux. Any other may meet the Mac of whoever
// starts it, and fails there for a reason that is not the work.
func linuxOnly(_ *tree.Tree, c fact.Check) []string {
	if c.Class == "ci" {
		return nil
	}
	return needs.LinuxOnly(c.Run)
}

// undeclared names the repositories next door that c reads and does not say. The runner holds such a
// check. Only the names that the register or the roster lists are known.
func undeclared(t *tree.Tree, c fact.Check) (names []string) {
	slugs := slices.Collect(maps.Keys(t.Config.Repos))
	for _, a := range t.Reg.Aliases {
		slugs = append(slugs, a.Repo) // "" for one that is not published
	}
	var known []string
	for _, slug := range slugs {
		if slug != "" {
			known = append(known, path.Base(slug))
		}
	}
	return slices.DeleteFunc(needs.Of(c.Run, known).Repos, func(n string) bool {
		return n == path.Base(t.Repo) || slices.ContainsFunc(c.Repos, func(r string) bool { name, _, _ := fact.ParseRepo(r); return name == n })
	})
}

// exitWord is an exit code other than 0 in what a check wants to read.
var exitWord = regexp.MustCompile(`(?i)(?:\brc|\bexit(?:s|ed)?(?:[ \t-]*(?:code|status))?|\$\?)[ \t]*[:=]?[ \t]*[(\[]*[1-9]`)

// notBuilt is what go run says of code that does not compile.
const notBuilt = "# example.com/x\n./x.go:3:5: undefined: y\n"

// onlyBuilt: the check also wants to read something that code which does not compile never leaves, so
// it cannot take that for the failure it expects. An exit code, silence and what the script itself
// prints are no such thing, and a file may have been there before. Not seen: other messages of go, the
// name of the package among them, and a text that the script prints without echo or printf.
func onlyBuilt(script string) func(fact.Expect) bool {
	return func(e fact.Expect) bool {
		switch {
		case !slices.Contains([]string{"stdout", "stderr", "output", "lines", "jsonpath"}, e.Kind) || e.Op == "excludes" || e.Op == "<=" || e.Value == "" || exitWord.MatchString(e.Value):
			return false
		case e.Op == "regex":
			re, err := regexp.Compile(e.Value)
			return err == nil && !re.MatchString(notBuilt) && !re.MatchString("")
		case e.Op == "contains":
			printed := regexp.MustCompile(`\b(?:echo|printf)\b[^\n;&|]*` + regexp.QuoteMeta(e.Value))
			return !strings.Contains(notBuilt, e.Value) && !printed.MatchString(script)
		}
		return e.Kind != "lines" && e.Value != "0"
	}
}

// throughGoRun: the code of a failure is lost, and code that does not compile looks like one.
func throughGoRun(_ *tree.Tree, c fact.Check) (why []string) {
	if !needs.GoRun(c.Run) || slices.ContainsFunc(c.Expect, onlyBuilt(c.Run)) {
		return nil
	}
	for _, e := range c.Expect {
		switch {
		case e.Kind == "exit" && e.Op != "unknown" && (e.Value != "0" || e.Op == ">="):
			why = append(why, "exit "+cmp.Or(e.Op, "==")+" "+e.Value)
		case e.Kind != "exit" && e.Op != "excludes" && strings.Contains(c.Run, "$?") && exitWord.MatchString(e.Value):
			why = append(why, e.Value)
		}
	}
	return why
}

// written looks at the command of each check that the change writes, and of every check of a brief
// that the change closes. Others stay as they are.
func written(format string, look func(*tree.Tree, fact.Check) []string) func(*tree.Tree, emit) {
	ended := func(b *tree.Brief) bool { return b != nil && b.State.Status.Rank() >= fact.Verified.Rank() }
	each := eachBrief(typed, func(t *tree.Tree, b *tree.Brief, out say) {
		was := t.Base.ByID[b.ID]
		closes := ended(b) && !ended(was)
		for _, c := range b.Checks {
			same := func(o fact.Check) bool { return o.Run == c.Run && slices.Equal(o.Expect, c.Expect) }
			converted := func(e fact.Event) bool {
				return e.Change != nil && e.Basis == fact.Imported && e.Change.Check == c.ID && e.Change.New == c.Hash()
			}
			command, runs := c.Runs()
			if !runs || !closes && (was != nil && slices.ContainsFunc(was.Checks, same) || slices.ContainsFunc(b.Events, converted)) {
				continue
			}
			for _, why := range look(t, command) {
				out(c.ID, format, c.ID, why)
			}
		}
	})
	return func(t *tree.Tree, report emit) {
		if t.Base != nil {
			each(t, report)
		}
	}
}

// scripts: a check that is a script file needs the file, once work has begun.
func scripts(t *tree.Tree, b *tree.Brief, out say) {
	if t.Paths == nil || b.State.Status == fact.Todo {
		return
	}
	for _, c := range b.Checks {
		if !strings.HasPrefix(c.Run, "docs/streams/") || strings.ContainsAny(c.Run, " \t\n;|&") || !strings.Contains(c.Run, "/verify.d/") {
			continue
		}
		switch t.Paths[c.Run] {
		case tree.Absent, tree.Dir:
			out(c.ID, "check %s runs %s, which does not exist.", c.ID, c.Run)
		case tree.File:
			out(c.ID, "check %s runs %s, which is not executable.", c.ID, c.Run)
		}
	}
}

// lastTouched is the newest commit that had the file, or a file below the directory.
func lastTouched(g *tree.Git, p string) *tree.Commit {
	last := g.Touched[p]
	if last != nil {
		return last
	}
	for f, c := range g.Touched {
		if strings.HasPrefix(f, p) && f[len(p)] == '/' && (last == nil || c.At.After(last.At)) {
			last = c
		}
	}
	return last
}

func literalPath(s string) bool {
	return cleanPath(strings.TrimSuffix(s, "/")) && strings.Trim(s, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-_./@+") == ""
}

func bookkeeping(p string) bool { return p == "STATUS.md" || strings.HasPrefix(p+"/", "docs/streams/") }

// outsideInputs: a result stays valid while the declared inputs do, so a check that reads more
// would keep a result that no longer holds.
func outsideInputs(t *tree.Tree, b *tree.Brief, out say) {
	if b.Inputs != nil && len(b.Inputs) == 0 {
		out("inputs", "inputs is empty: name what the checks read, or drop it.")
	}
	var declared []string
	for _, p := range b.Inputs {
		switch p = strings.TrimPrefix(p, "./"); {
		case !literalPath(p):
			out("inputs", "inputs has %q: want the plain path of a file, or of a directory with a / at its end.", p)
			return
		case bookkeeping(p):
			out("inputs", "inputs has %s, which the board itself changes: take it out.", p)
		default:
			declared = append(declared, p)
		}
	}
	if len(declared) == 0 {
		return
	}
	for _, c := range b.Checks {
		if slices.ContainsFunc(c.Tags, func(g string) bool { return in(g, shells) }) {
			continue
		}
		for _, p := range needs.Named(c.Run) {
			kind := t.Paths[p]
			covered := func(d string) bool {
				return p == d || strings.HasSuffix(d, "/") && strings.HasPrefix(p+"/", d) || kind == tree.Dir && strings.HasPrefix(d, p+"/")
			}
			if kind != tree.Absent && !bookkeeping(p) && !slices.ContainsFunc(declared, covered) {
				out(c.ID, "check %s reads %s, which is not among the inputs of the brief: add it there, or drop inputs.", c.ID, p)
			}
		}
	}
}

// promisedFiles: a path that no commit ever had was not renamed or cleaned up since: it was
// never made, or the list has the wrong name.
func promisedFiles(t *tree.Tree, b *tree.Brief, out say) {
	if t.Paths == nil || t.Git == nil || t.Git.Shallow || b.State.Status != fact.Implemented {
		return
	}
	var never []string
	for _, f := range b.Files {
		f = strings.TrimSuffix(f, "/")
		if strings.Contains(f, "/") && cleanPath(f) && !strings.ContainsAny(f, "*?[{ ") && t.Paths[f] == tree.Absent && lastTouched(t.Git, f) == nil {
			never = append(never, f)
		}
	}
	if len(never) > 0 {
		out("files", "it was delivered but no commit ever had %s from its files: correct the list, or finish the work.", quoteList(never))
	}
}

// probes only tells: the runner holds such a check anyway, and it may be meant for a person.
func probes(t *tree.Tree, b *tree.Brief, out say) {
	for _, c := range b.Checks {
		if command, runs := c.Runs(); runs {
			if why := runner.Probe(command, t.Reg.Probes); why != "" {
				out(c.ID, "the runner holds check %s: it %s.", c.ID, why)
			}
		}
	}
}

// probeList: a bare name was enough while only a program inside the cluster read the list.
func probeList(t *tree.Tree, report emit) {
	if t.Paths == nil {
		return
	}
	var lost []string
	for _, p := range t.Reg.Probes {
		if k := t.Paths[p]; k != tree.File && k != tree.Exec {
			lost = append(lost, p)
		}
	}
	if len(lost) > 0 {
		report(tree.Finding{Path: "docs/streams/.pod-probes", Key: "probes", Msg: fmt.Sprintf("it lists %s, and no such file is here, so no check may call it with the login of the cluster: "+
			"write each script as its path from the top of this repository, like tools/probe.sh; one that is only inside the cluster needs a script here that calls it.", quoteList(lost))})
	}
}

// riskyFiles compares two things the author typed: the four risk answers and the files. Whether the
// answers are right is for a reader to say, since a file may only be named to be read.
func riskyFiles(t *tree.Tree, report emit) {
	eachBrief(open, func(t *tree.Tree, b *tree.Brief, out say) {
		if b.Risk.Any() {
			return
		}
		if len(b.Files) == 0 {
			report(tree.Finding{Brief: b.ID, Path: b.Path, Key: "files", Unknown: true, Msg: "it names no files, so nobody can tell whether it touches a risk path: list them under files."})
			return
		}
		for _, f := range b.Files {
			if p := t.RiskPath(cmp.Or(b.Stream.Repo, t.Repo), f); p != "" {
				out("risk", "no risk answer is yes, but its files name %s, which is under the risk path %s: correct the answer if the work changes that file.", f, p)
				return
			}
		}
	})(t, report)
}

var checkRules = []tree.Rule{
	{ID: "no-check", Sev: tree.Problem, Doc: "Every brief says how it is checked.", Check: eachBrief(open, hasCheck)},
	{ID: "check-inputs", Sev: tree.Problem, Doc: "A brief that declares its inputs names all that its checks read.", Check: eachBrief(typed, outsideInputs)},
	{ID: "check-decidable", Sev: tree.Notice, Doc: "A machine can carry a check out and tell whether it passed.", Check: eachBrief(open, undecidable)},
	{ID: "check-decidable-new", Sev: tree.Problem, Doc: "The same, for every check a change adds.", Check: added(eachBrief(open, addedBare)), Change: true},
	{ID: "check-hides-new", Sev: tree.Problem, Doc: "A check a change adds can fail.", Check: added(eachBrief(open, hiding)), Change: true},
	{ID: "check-blind-new", Sev: tree.Problem, Doc: "The same, told from the words of its command; also for all checks of a brief that a change closes.", Check: written("the answer of check %s says nothing of the work: %s.", blind), Change: true},
	{ID: "check-go-run-new", Sev: tree.Problem, Doc: "No check that a change adds or closes a brief on expects a failure from go run.", Check: written("check %s expects %q from go run, which ends with 1 for every failure, also when the code does not compile: build the program first and run that.", throughGoRun), Change: true},
	{ID: "check-linux-new", Sev: tree.Problem, Doc: "No check that a change adds or closes a brief on needs Linux where it may run elsewhere.", Check: written("check %s works only on Linux, and only a check of class ci always runs there: %s.", linuxOnly), Change: true},
	{ID: "check-neighbour-new", Sev: tree.Problem, Doc: "Every check that a change adds or closes a brief on names the repositories it reads beside this one.", Check: written("check %s reads ../%s and does not declare it, so the runner holds it: name that repository under its repos.", undeclared), Change: true},
	{ID: "check-script", Sev: tree.Problem, Doc: "A check's script is there and can run.", Check: eachBrief(open, scripts)},
	{ID: "cluster-probe", Sev: tree.Notice, Doc: "A check that needs the cluster names a script that its owner listed.", Check: eachBrief(typed, probes)},
	{ID: "cluster-probe-list", Sev: tree.Notice, Doc: "The list of scripts for the cluster names files that are there.", Check: probeList},
	{ID: "files-missing", Sev: tree.Notice, Doc: "Delivered work left the files it named.", Check: eachBrief(open, promisedFiles)},
	{ID: "risk-files-crossread", Sev: tree.Notice, Doc: "Work on a risk path has its risk answers looked at.", Check: riskyFiles},
}
