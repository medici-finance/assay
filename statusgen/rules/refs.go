package rules

import (
	"cmp"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

func localBriefRef(s string) bool {
	r, ok := tree.ParseRef(s)
	return ok && r.ID != "" && r.Repo == "" && r.Rev == 0
}

func milestoneRef(s string) bool {
	r, ok := tree.ParseRef(s)
	return ok && r.Milestone != "" && r.Rev > 0
}

// requirementRef is REQ-<slug>, or <alias>:REQ-<slug> for one in another repository.
func requirementRef(s string) bool {
	alias, id, far := strings.Cut(s, ":")
	if !far {
		alias, id = "", alias
	}
	return slug("REQ")(id) && (!far || word(alias))
}

// target is what a reference turned out to name.
type target struct {
	ok    fact.Result // Unknown = it lives where this checkout cannot see
	brief *tree.Brief
	alias string // the other repository, when ok is Unknown
	why   string
}

// resolve finds the brief a reference names, here or in a sibling checkout.
// A reference to an issue is well-formed or not; whether the issue exists only the forge knows.
func resolve(t *tree.Tree, ref string) target {
	r, ok := tree.ParseRef(ref)
	if !ok || r.Milestone != "" {
		return target{ok: fact.Fail, why: "is not a reference: want <stream>/<NN> or <repo>:<stream>/<NN>"}
	}
	if r.Repo != "" && !strings.Contains(r.Repo, "/") {
		if _, known := t.Reg.Aliases[r.Repo]; !known && r.Repo != t.Reg.Self {
			return target{ok: fact.Fail, why: "names repository " + r.Repo + ", which is not in docs/streams/graph-repos.yaml"}
		}
	}
	if r.Cell != "" && r.Cell != t.Reg.Cell {
		return target{ok: fact.Fail, why: "names cell " + r.Cell + ", but this repository is in cell " + t.Reg.Cell}
	}
	if r.Issue != 0 {
		return target{ok: fact.Pass}
	}
	var b *tree.Brief
	if id, here := t.Local(ref); here {
		b = t.ByID[id]
	} else if far := t.Reg.Aliases[r.Repo]; far.ByID == nil {
		return target{ok: fact.Unknown, alias: r.Repo, why: far.Why}
	} else {
		b = far.ByID[r.ID]
	}
	switch {
	case b == nil:
		return target{ok: fact.Fail, why: "names no brief"}
	case r.Rev > b.Revision:
		return target{ok: fact.Fail, why: "asks for a later version than the brief has"}
	}
	return target{ok: fact.Pass, brief: b}
}

func edgeRefs(es []fact.Edge) (out []string) {
	for _, e := range es {
		out = append(out, e.Ref)
	}
	return out
}

func consumersOf(b *tree.Brief) (out []string) {
	for _, h := range b.Handoffs {
		out = append(out, h.Consumer)
	}
	return out
}

func successors(b *tree.Brief) []string {
	if b.Withdrawal == nil || b.State.Status != fact.Withdrawn {
		return nil // an older brief may use the key for a note
	}
	return b.Withdrawal.SupersededBy
}

// briefRefs are the brief fields that name other briefs.
var briefRefs = []struct {
	key    string
	refs   func(*tree.Brief) []string
	issues bool // may also name an issue
}{
	{"depends", func(b *tree.Brief) []string { return b.Depends }, false},
	{"unblocks", func(b *tree.Brief) []string { return b.Unblocks }, false},
	{"supersedes", func(b *tree.Brief) []string { return b.Supersedes }, false},
	{"superseded-by", successors, false},
	{"handoffs", consumersOf, false},
	{"gates", func(b *tree.Brief) []string { return edgeRefs(b.Gates) }, true},
	{"feathers", func(b *tree.Brief) []string { return edgeRefs(b.Feathers) }, true},
}

func refsResolve(t *tree.Tree, report emit) {
	unseen := map[string]int{}
	for _, s := range t.Streams {
		for _, b := range s.Briefs {
			out := onBrief(b, report)
			for _, f := range briefRefs {
				for _, ref := range f.refs(b) {
					got := resolve(t, ref)
					switch {
					case got.ok == fact.Unknown:
						unseen[got.alias]++
					case got.ok == fact.Fail:
						out(f.key+" "+ref, "%s: %s %s.", f.key, ref, got.why)
					case got.brief == b:
						out(f.key+" "+ref, "%s: %s is this brief itself.", f.key, ref)
					case got.brief == nil && !f.issues:
						out(f.key+" "+ref, "%s: %s is an issue: name a brief or its placeholder.", f.key, ref)
					}
				}
			}
			registerRefs(t, b, out, unseen)
		}
	}
	for alias, n := range unseen {
		report(tree.Finding{Path: "docs/streams/graph-repos.yaml", Key: alias, Unknown: true,
			Msg: plural(n, "reference") + " into " + alias + " could not be followed: " + cmp.Or(t.Reg.Aliases[alias].Why, "only its briefs are read") + "."})
	}
}

// registerRefs follows a brief's requirements and design decision into their registers.
func registerRefs(t *tree.Tree, b *tree.Brief, out say, unseen map[string]int) {
	reqs := slices.Clone(b.Satisfies)
	if o := meta(b.Meta).str("outcome"); o != "" && o != "none" {
		reqs = append(reqs, o)
	}
	for _, r := range reqs {
		alias, _, far := strings.Cut(r, ":")
		_, known := t.Reg.Aliases[alias]
		switch {
		case !requirementRef(r): // the schema rule says so
		case far && !known:
			out(r, "%s names repository %s, which is not in docs/streams/graph-repos.yaml.", r, alias)
		case far && alias != t.Reg.Self:
			unseen[alias]++
		case record(t.Reg.Requirements, strings.TrimPrefix(r, alias+":")) == nil:
			out(r, "%s is not in the requirements register.", r)
		}
	}
	if slug("DR")(b.Design) && record(t.Reg.Decisions, b.Design) == nil {
		out("design", "design: %s is not in the decisions register.", b.Design)
	}
}

func record(rs []tree.Record, id string) *tree.Record {
	if i := slices.IndexFunc(rs, func(r tree.Record) bool { return r.ID == id }); i >= 0 {
		return &rs[i]
	}
	return nil
}

// milestones: a brief may only wait for a milestone some stream declares.
func milestones(t *tree.Tree, b *tree.Brief, out say) {
	for _, m := range b.Milestones {
		r, ok := tree.ParseRef(m)
		if !ok || r.Repo != "" && r.Repo != t.Reg.Self {
			continue
		}
		stream, id, _ := strings.Cut(r.Milestone, ":")
		i := slices.IndexFunc(t.Streams, func(s *tree.Stream) bool { return s.Name == stream })
		if i < 0 || !slices.Contains(declaredMilestones(t.Streams[i]), id) {
			out(m, "requires-milestones: stream %s declares no milestone %s.", stream, id)
		}
	}
}

func declaredMilestones(s *tree.Stream) (ids []string) {
	l, _ := list(s.Extra["milestones"])
	for _, it := range l {
		if m, ok := it.(map[string]any); ok {
			ids = append(ids, meta(m).str("id"))
		} else if id, ok := text(it); ok {
			ids = append(ids, id)
		}
	}
	return ids
}

// handoffs: what one brief owes another is on both sides, and one of its own checks proves it.
func handoffs(t *tree.Tree, b *tree.Brief, out say) {
	seen := map[string]bool{}
	for _, h := range b.Handoffs {
		if seen[h.Consumer] {
			out(h.Consumer, "handoffs names %s twice: one entry per consumer.", h.Consumer)
		}
		seen[h.Consumer] = true
		if c := resolve(t, h.Consumer).brief; c != nil && !slices.ContainsFunc(c.Depends, func(d string) bool { return resolve(t, d).brief == b }) {
			out(h.Consumer, "%s is a consumer of this brief but does not list it in depends.", h.Consumer)
		}
		if h.Contract != "" && !slices.ContainsFunc(b.Checks, func(c fact.Check) bool { return c.ID == h.Contract }) {
			out(h.Contract, "handoff contract %s is not a check of this brief.", h.Contract)
		}
	}
}

// loops returns every node that can come back to itself.
func loops(g map[string][]string) map[string]bool {
	index, low, on, out := map[string]int{}, map[string]int{}, map[string]bool{}, map[string]bool{}
	var stack []string
	var visit func(string)
	visit = func(n string) {
		index[n] = len(index) + 1
		low[n], on[n] = index[n], true
		stack = append(stack, n)
		for _, m := range g[n] {
			if m == n {
				out[n] = true
			}
			if index[m] == 0 {
				visit(m)
			}
			if on[m] {
				low[n] = min(low[n], low[m])
			}
		}
		if low[n] < index[n] {
			return
		}
		for i := len(stack) - 1; ; i-- {
			on[stack[i]] = false
			if i < len(stack)-1 || stack[i] != n {
				out[stack[i]] = true
			}
			if stack[i] == n {
				stack = stack[:i]
				return
			}
		}
	}
	for n := range g {
		if index[n] == 0 {
			visit(n)
		}
	}
	return out
}

// noWaitingLoop: briefs that wait for each other never start. Finished work no longer waits.
func noWaitingLoop(t *tree.Tree, report emit) {
	waits, next := map[string][]string{}, map[string][]string{}
	for id, b := range t.ByID {
		for _, d := range b.Depends {
			if to := resolve(t, d).brief; to != nil && to != b && open(b) && open(to) {
				waits[string(id)] = append(waits[string(id)], string(to.ID))
			}
		}
		for _, d := range successors(b) {
			if to := resolve(t, d).brief; to != nil && to != b {
				next[string(id)] = append(next[string(id)], string(to.ID))
			}
		}
	}
	for id := range loops(waits) {
		onBrief(t.ByID[fact.ID(id)], report)("depends", "%s waits for itself through depends: drop one of the edges.", id)
	}
	for id := range loops(next) {
		onBrief(t.ByID[fact.ID(id)], report)("superseded-by", "%s is superseded by itself through its successors: name the brief that carries the work.", id)
	}
}

func deadLinks(t *tree.Tree, report emit) {
	unread := 0
	for _, d := range t.Docs {
		for _, l := range d.Links {
			switch l.OK {
			case fact.Fail:
				fix := "correct it"
				if l.Tick {
					fix = "correct it, or write (planned) after a file still to be made"
				}
				onPath(d.Path, report)(l.Target, "line %d names %s, which does not exist: %s.", l.Line, l.Target, fix)
			case fact.Unknown:
				unread++
			}
		}
	}
	if unread > 0 {
		report(tree.Finding{Path: "docs", Key: "links", Unknown: true, Msg: plural(unread, "path") + " could not be looked up."})
	}
}

// registerLinks: a link that shows a register id goes to that entry and no other.
func registerLinks(t *tree.Tree, report emit) {
	at := map[string]string{}
	for _, r := range slices.Concat(t.Reg.Findings, t.Reg.Intake) {
		at[r.Path] = r.ID
	}
	for _, d := range t.Docs {
		for _, l := range d.Links {
			if l.Tick || !oldNumeric(l.Text) || !strings.HasPrefix(l.Text, "F-") && !strings.HasPrefix(l.Text, "I-") || strings.Contains(l.Target, "://") {
				continue
			}
			file, _, _ := strings.Cut(l.Target, "#")
			file = path.Join(path.Dir(d.Path), file)
			switch id, isEntry := at[file]; {
			case strings.HasSuffix(file, "/FINDINGS.md") || strings.HasSuffix(file, "/INTAKE.md"):
			case !isEntry:
				onPath(d.Path, report)(l.Text, "line %d: %s links to %s, which is not a register entry.", l.Line, l.Text, l.Target)
			case id != l.Text:
				onPath(d.Path, report)(l.Text, "line %d: %s links to the entry of %s.", l.Line, l.Text, id)
			}
		}
	}
}

var routes = oneOf("fixed-here", "follow-up", "out-of-scope")

// route reads "<who reads it>: <route> <the rest>". The last route word after a colon counts, since
// the first part may quote one.
func route(entry string) (site, word, rest string) {
	for i := len(entry) - 1; i >= 0; i-- {
		if entry[i] != ':' {
			continue
		}
		after := strings.TrimLeft(entry[i+1:], " \t*`")
		for _, w := range routes {
			if len(after) >= len(w) && strings.EqualFold(after[:len(w)], w) && !strings.HasPrefix(after[len(w):], "-") {
				return strings.Trim(entry[:i], " `*"), w, after[len(w):]
			}
		}
	}
	return entry, "", ""
}

// consumerRoutes: whoever reads what the brief changes is dealt with here, later or knowingly not.
func consumerRoutes(t *tree.Tree, b *tree.Brief, out say) {
	for _, entry := range b.Consumers {
		site, word, rest := route(entry)
		switch word {
		case "":
			out(entry, "consumer %q has no route: end it with fixed-here, follow-up <stream>/<NN>, or out-of-scope and the reason.", site)
		case "out-of-scope":
			if len(strings.Trim(rest, " ().-—")) < 3 {
				out(entry, "consumer %q is out of scope without a reason: say why it is not affected.", site)
			}
		case "follow-up":
			named, wrong := false, ""
			for _, w := range strings.FieldsFunc(rest, func(r rune) bool { return strings.ContainsRune(" ,;()[]`*", r) }) {
				w = strings.TrimRight(w, ".:")
				if _, ref := tree.ParseRef(w); !ref && !issueRef(w) {
					continue
				}
				if to := resolve(t, w); !issueRef(w) && to.ok == fact.Fail {
					wrong = w + " " + to.why
				} else {
					named = true
				}
			}
			if !named {
				out(entry, "consumer %q is left to a follow-up that is not there%s: name the brief that will do it.", site, prefixed(" (", wrong, ")"))
			}
		}
	}
}

// consumerUndone: a path the brief says it changed was last changed before the brief was written.
func consumerUndone(t *tree.Tree, b *tree.Brief, out say) {
	if b.State.Status != fact.Implemented || b.Authored.IsZero() || t.Git == nil || t.Git.Shallow || t.Paths == nil {
		return
	}
	for _, entry := range b.Consumers {
		site, word, _ := route(entry)
		site, _, _ = strings.Cut(site, " ")
		site = strings.Trim(site, "`/")
		if word != "fixed-here" || !strings.Contains(site, "/") || !cleanPath(site) || t.Paths[site] == tree.Absent {
			continue
		}
		if c := lastTouched(t.Git, site); c == nil || c.At.Before(b.Authored) {
			out(entry, "it says that %s is changed here, but nothing changed it since the brief was written: make the change, or route it elsewhere.", site)
		}
	}
}

func issueRef(s string) bool {
	_, n, ok := strings.Cut(s, "#")
	return ok && digits(n)
}

func prefixed(before, s, after string) string {
	if s == "" {
		return ""
	}
	return before + s + after
}

func plural(n int, what string) string {
	if n == 1 {
		return "1 " + what
	}
	return strconv.Itoa(n) + " " + what + "s"
}

var refRules = []tree.Rule{
	{ID: "ref-resolves", Sev: tree.Problem, Doc: "Every brief, requirement and decision a brief names exists.", Check: refsResolve},
	{ID: "milestone-resolves", Sev: tree.Problem, Doc: "A brief waits only for a milestone somebody declared.", Check: eachBrief(typed, milestones)},
	{ID: "handoff", Sev: tree.Problem, Doc: "Both briefs of a handoff agree, and a check proves it.", Check: eachBrief(typed, handoffs)},
	{ID: "consumer-route", Sev: tree.Notice, Doc: "Whoever reads what a brief changes is accounted for.", Check: eachBrief(open, consumerRoutes)},
	{ID: "consumer-route-new", Sev: tree.Problem, Doc: "The same, for every consumer a change adds.", Check: added(eachBrief(open, consumerRoutes))},
	{ID: "consumer-undone", Sev: tree.Notice, Doc: "A consumer that a brief says it changed was changed.", Check: eachBrief(open, consumerUndone)},
	{ID: "consumer-undone-new", Sev: tree.Problem, Doc: "The same, when a change delivers the brief.", Check: added(eachBrief(open, consumerUndone))},
	{ID: "cycle", Sev: tree.Problem, Doc: "No brief waits for itself.", Check: noWaitingLoop},
	{ID: "dead-link", Sev: tree.Problem, Doc: "A path in a document leads somewhere.", Check: deadLinks},
	{ID: "register-link", Sev: tree.Problem, Doc: "A register id links to its own entry.", Check: registerLinks},
}
