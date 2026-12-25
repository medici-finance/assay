package rules

import (
	"cmp"
	"fmt"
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

// blind: a command whose own words show that its answer says nothing of the work. It is refused in a
// check that the change writes, and in every check of a brief that the change closes.
func blind(t *tree.Tree, report emit) {
	if t.Base == nil {
		return
	}
	ended := func(b *tree.Brief) bool { return b != nil && b.State.Status.Rank() >= fact.Verified.Rank() }
	eachBrief(typed, func(t *tree.Tree, b *tree.Brief, out say) {
		was := t.Base.ByID[b.ID]
		closes := ended(b) && !ended(was)
		for _, c := range b.Checks {
			same := func(o fact.Check) bool { return o.Run == c.Run && slices.Equal(o.Expect, c.Expect) }
			converted := func(e fact.Event) bool {
				return e.Change != nil && e.Basis == fact.Imported && e.Change.Check == c.ID && e.Change.New == c.Hash()
			}
			if _, runs := c.Runs(); !runs || !closes && (was != nil && slices.ContainsFunc(was.Checks, same) || slices.ContainsFunc(b.Events, converted)) {
				continue
			}
			for _, why := range needs.Blind(c.Run) {
				out(c.ID, "the answer of check %s says nothing of the work: %s.", c.ID, why)
			}
		}
	})(t, report)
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
	{ID: "check-blind-new", Sev: tree.Problem, Doc: "The same, told from the words of its command; also for all checks of a brief that a change closes.", Check: blind, Change: true},
	{ID: "check-script", Sev: tree.Problem, Doc: "A check's script is there and can run.", Check: eachBrief(open, scripts)},
	{ID: "cluster-probe", Sev: tree.Notice, Doc: "A check that needs the cluster names a script that its owner listed.", Check: eachBrief(typed, probes)},
	{ID: "cluster-probe-list", Sev: tree.Notice, Doc: "The list of scripts for the cluster names files that are there.", Check: probeList},
	{ID: "files-missing", Sev: tree.Notice, Doc: "Delivered work left the files it named.", Check: eachBrief(open, promisedFiles)},
	{ID: "risk-files-crossread", Sev: tree.Notice, Doc: "Work on a risk path has its risk answers looked at.", Check: riskyFiles},
}
