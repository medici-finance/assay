package rules

import (
	"slices"
	"strings"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/needs"
	"github.com/medici-finance/assay/statusgen/runner"
	"github.com/medici-finance/assay/statusgen/tree"
)

func judged(c fact.Check) bool { return c.Class == "model" || c.Class == "human" }

// hasCheck: work with nothing to check can be called done by saying so.
func hasCheck(_ *tree.Tree, b *tree.Brief, out say) {
	if len(b.Checks) == 0 && !otherSchema(b.Meta) {
		out("checks", "it has no check: say what shows that the work is done.")
	}
}

// decidable: the runner itself says whether it could carry the check out and tell the result.
func decidable(_ *tree.Tree, b *tree.Brief, out say) {
	for _, c := range b.Checks {
		if judged(c) {
			if c.Text == "" && c.Target == "" && c.Run == "" {
				out(c.ID, "check %s asks a %s to judge but not what: say what to look at.", c.ID, c.Class)
			}
		} else if err := runner.Validate(c); err != nil {
			out(c.ID, "check %s cannot be decided by running it: %v.", c.ID, err)
		}
	}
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
		if !judged(c) && len(c.Expect) > 0 && needs.Hides(c.Run) && !slices.ContainsFunc(c.Expect, said) {
			out(c.ID, "check %s ends in a command that always succeeds, so its exit code 0 says nothing: end with the command that decides, or expect what it prints.", c.ID)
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

var checkRules = []tree.Rule{
	{ID: "no-check", Sev: tree.Problem, Doc: "Every brief says how it is checked.", Check: eachBrief(open, hasCheck)},
	{ID: "check-decidable", Sev: tree.Notice, Doc: "A machine can carry a check out and tell whether it passed.", Check: eachBrief(open, undecidable)},
	{ID: "check-decidable-new", Sev: tree.Problem, Doc: "The same, for every check a change adds.", Check: added(eachBrief(open, decidable))},
	{ID: "check-hides-new", Sev: tree.Problem, Doc: "A check a change adds can fail.", Check: added(eachBrief(open, hiding))},
	{ID: "check-script", Sev: tree.Problem, Doc: "A check's script is there and can run.", Check: eachBrief(open, scripts)},
	{ID: "files-missing", Sev: tree.Notice, Doc: "Delivered work left the files it named.", Check: eachBrief(open, promisedFiles)},
}
