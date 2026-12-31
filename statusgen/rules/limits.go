package rules

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/statusgen/tree"
)

// Options these rules read. All may be left out.
const (
	optBudget = "word-budget"      // "<path>:<words>[,...]"
	optEmpty  = "allow-empty-root" // a root without streams is meant
)

const defaultBudget = "CLAUDE.md:2850"

func opt(t *tree.Tree, k string) string {
	if t.Config == nil {
		return ""
	}
	return t.Config.Opts[k]
}

func active(t *tree.Tree) (out []*tree.Stream) {
	for _, s := range t.Streams {
		if s.Status == "active" {
			out = append(out, s)
		}
	}
	return out
}

// activated are the streams this change made active.
func activated(t *tree.Tree) (out []*tree.Stream) {
	if t.Base == nil {
		return nil
	}
	for _, s := range active(t) {
		if !slices.ContainsFunc(active(t.Base), func(o *tree.Stream) bool { return o.Name == s.Name }) {
			out = append(out, s)
		}
	}
	return out
}

func overCap(t *tree.Tree) (n, limit int, over bool) {
	if t.Config != nil {
		limit = t.Config.StreamCap
	}
	n = len(active(t))
	return n, limit, limit > 0 && n > limit
}

func capStanding(t *tree.Tree, report emit) {
	if n, limit, over := overCap(t); over && len(activated(t)) == 0 {
		onPath("docs/streams", report)("cap", "%d streams are active and the limit is %d: finish or park some.", n, limit)
	}
}

func capNew(t *tree.Tree, report emit) {
	n, limit, over := overCap(t)
	for _, s := range activated(t) {
		if over {
			onPath(streamFile(s), report)("cap", "it would be active stream %d and the limit is %d: start it as parked, or park another.", n, limit)
		}
	}
}

// scanned says that every item of a stream stands in for an issue. The issue is its spec, so the
// stream names none; what an issue still needs before anyone works on it is asked item by item.
func scanned(s *tree.Stream) bool {
	return len(s.Briefs) > 0 && !slices.ContainsFunc(s.Briefs, func(b *tree.Brief) bool { return !b.Placeholder })
}

// sourced: a stream starts from something a person agreed to.
func sourced(t *tree.Tree, report emit) {
	for _, s := range activated(t) {
		if s.Spec == "" && scanned(s) {
			continue
		}
		out := onPath(streamFile(s), report)
		i := slices.IndexFunc(t.Docs, func(d *tree.Doc) bool { return d.Path == s.Spec })
		switch {
		case s.Spec == "":
			out("spec", "an active stream names the spec it carries out: add spec, or start it as parked.")
		case i < 0:
			out("spec", "spec %s was not found under docs or spec.", s.Spec)
		case t.Docs[i].State != "approved" && t.Docs[i].State != "routed":
			out("spec", "spec %s is %q: it must be approved before work on it starts.", s.Spec, t.Docs[i].State)
		}
	}
}

// specWaits: an approved spec that no brief cites is agreed work nobody has planned.
func specWaits(t *tree.Tree, report emit) {
	cited := func(p string) bool {
		for _, b := range t.ByID {
			if slices.ContainsFunc(b.Sources, func(s string) bool { return strings.Contains(s, p) }) {
				return true
			}
		}
		return false
	}
	for _, d := range t.Docs {
		if d.State == "approved" && !cited(d.Path) {
			onPath(d.Path, report)("briefs", "it is approved but no brief names it in sources: write the briefs, or mark it routed.")
		}
	}
}

// specLost: an approved document says where its work goes.
func specLost(t *tree.Tree, report emit) {
	for _, d := range t.Docs {
		if d.Lost {
			onPath(d.Path, report)("routes-to", "it is approved but its header does not say to which stream the work goes: add **Routes-to:** docs/streams/<stream>/.")
		}
	}
}

func budgets(t *tree.Tree, report emit) {
	spec, asked := opt(t, optBudget), true
	if spec == "" {
		spec, asked = defaultBudget, false
	}
	for _, one := range strings.Split(spec, ",") {
		file, words, _ := strings.Cut(strings.TrimSpace(one), ":")
		limit, err := strconv.Atoi(words)
		size, there := t.Sizes[file]
		if i := slices.IndexFunc(t.Docs, func(d *tree.Doc) bool { return d.Path == file }); i >= 0 && !there {
			size, there = t.Docs[i].Words, true
		}
		out := onPath(file, func(f tree.Finding) {
			if err == nil {
				f.Size = size
			}
			report(f)
		})
		switch {
		case err != nil:
			out("budget", "word budget %q does not read: want <path>:<words>.", one)
		case asked && !there && t.Paths[file] == tree.Absent: // one that is there was not read, and that is said
			out("budget", "it has a word budget but was not found.")
		case asked && !there && t.Paths[file] != tree.File && t.Paths[file] != tree.Exec:
			out("budget", "it has a word budget but is no file.")
		case size > limit:
			out("budget", "it has %d words and the budget is %d: cut something.", size, limit)
		}
	}
}

const (
	loadDir  = "docs/reports/daily/"
	loadFile = "/opmetrics.json"
	loadDays = 3 // a weekend, or one day that was skipped
)

// loadIsOld: the load of the person who runs the desks is measured on that person's own machine, so
// nothing else sees that a day was missed. A repository that never had a day file measures none.
func loadIsOld(t *tree.Tree, report emit) {
	var last time.Time
	for p, kind := range t.Paths {
		day, ok := strings.CutSuffix(strings.TrimPrefix(p, loadDir), loadFile)
		if !ok || kind == tree.Dir {
			continue
		}
		if d, err := time.ParseInLocation(time.DateOnly, day, t.Now.Location()); err == nil && d.After(last) {
			last = d
		}
	}
	if !last.IsZero() && !t.Now.Before(last.AddDate(0, 0, loadDays+1)) {
		day := last.Format(time.DateOnly)
		onPath(loadDir+day+loadFile, report)("date", "the newest day file of the operator's load is of %s, more than %d days ago: run opmetrics.", day, loadDays)
	}
}

var limitRules = []tree.Rule{
	{ID: "stream-cap", Sev: tree.Notice, Doc: "No more streams run than can be looked after.", Check: capStanding},
	{ID: "stream-cap-new", Sev: tree.Problem, Doc: "No change starts a stream over the limit.", Check: capNew, Change: true},
	{ID: "stream-source", Sev: tree.Problem, Doc: "A new stream carries out an approved spec.", Check: sourced, Change: true},
	{ID: "spec-route", Sev: tree.Problem, Doc: "An approved spec says which stream carries it out.", Check: specLost},
	{ID: "spec-waits", Sev: tree.Notice, Doc: "Approved specs become briefs.", Check: specWaits},
	{ID: "word-budget", Sev: tree.Problem, Doc: "What every session reads stays short.", Check: budgets},
	{ID: "opmetrics-stale", Sev: tree.Notice, Doc: "The load of the operator is measured every day.", Check: loadIsOld},
}
