package rules

import (
	"cmp"
	"maps"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/orders"
	"github.com/medici-finance/assay/statusgen/tree"
)

func humanField(key string) field {
	return field{key: key, must: true, is: human, want: "human:<name>, the person who decided"}
}

func dated(prefix ...string) []field {
	return []field{
		{key: "id", must: true, is: slug(prefix...), want: prefix[0] + "-<10 to 20 lower-case letters, digits and dashes>"},
		{key: "date", must: true, is: isDate, want: "YYYY-MM-DD"},
		{key: "title", must: true},
	}
}

func isDeploy(m meta) bool  { return with(m, "kind", "deploy") }
func isRunbook(m meta) bool { return with(m, "kind", "runbook") }
func parked(m meta) bool {
	return m.str("parked-until")+m.str("parked-by")+m.str("parked-reason") != ""
}

// known: a person by name, and not the placeholder that a ruling still has to fill.
func known(s string) bool { return human(s) && humanName(s) != "<name>" }

// shelved: parked with an end, by a person and for a reason. With a part missing it keeps nothing quiet.
func shelved(m meta) bool {
	return isDate(m.str("parked-until")) && known(m.str("parked-by")) && strings.TrimSpace(m.str("parked-reason")) != ""
}

func proven(m meta) bool {
	return m.str("effectiveness")+m.str("effectiveness-date")+m.str("effectiveness-by") != ""
}

func noWayBack(m meta) bool { return isDeploy(m) && with(m, "rollback", "none-accepted") }

func ackShape(s string) bool { return leadsWithDate(s) && strings.TrimSpace(s[10:]) != "" }

// stampMost is as long as the longest role: a long text that was pasted into a stamp by mistake is
// not repeated in full in a log that anybody may read.
const stampMost = len("pr-review-desk")

// registers is one row per register: where its entries are, what they carry, how they begin.
var registers = []struct {
	name    string
	entries func(*tree.Registers) []tree.Record
	fields  []field
	frozen  bool // ids of the old numbered form stay valid for entries that already have them
}{
	{"findings", func(r *tree.Registers) []tree.Record { return r.Findings }, append(dated("F"),
		field{key: "affects", kind: strs, must: true},
		field{key: "resolved", kind: flag, must: true},
		field{key: "ack", is: ackShape, want: "YYYY-MM-DD and who took it on"},
		field{key: "class", enum: oneOf("recurring", "one-off")},
		field{key: "parked-until", when: parked, is: isDate, want: "YYYY-MM-DD"},
		field{key: "parked-by", when: parked, is: known, want: "human:<name>"},
		field{key: "parked-reason", when: parked},
		field{key: "effectiveness", when: proven, want: "the command that shows the failure is gone"},
		field{key: "effectiveness-date", when: proven, is: isDate, want: "YYYY-MM-DD"},
		field{key: "effectiveness-by", when: proven},
	), true},
	{"intake", func(r *tree.Registers) []tree.Record { return r.Intake }, append(dated("I"),
		field{key: "disposition", must: true},
		field{key: "triaged", is: dateOrTime, want: "YYYY-MM-DD or an RFC 3339 time", most: stampMost},
		field{key: "triaged-by", enum: tree.Triagers(), want: "a role, not a person: one of " + quoteList(tree.Triagers()), most: stampMost},
		field{key: "triager-tier", enum: tree.Tiers(), most: stampMost},
	), true},
	{"requirements", func(r *tree.Registers) []tree.Record { return r.Requirements }, append(dated("REQ"),
		field{key: "asked-by", must: true},
		field{key: "impact", must: true, enum: oneOf("minor", "major", "critical")},
		field{key: "status", must: true, enum: oneOf("proposed", "accepted", "satisfied", "withdrawn")},
		field{key: "acceptance", kind: strs, must: true, fill: true, want: "at least one criterion"},
		field{key: "satisfied-by", kind: strs, when: func(m meta) bool { return with(m, "status", "satisfied") }, is: anyRef, want: "references to briefs"},
	), false},
	{"decisions", func(r *tree.Registers) []tree.Record { return r.Decisions }, append(dated("DR"),
		field{key: "consequence", must: true, enum: oneOf("minor", "major", "critical")},
		humanField("decided-by"),
		field{key: "ruling", is: commentURL, want: "the link to the comment that decided it"},
		field{key: "alternatives", kind: strs, must: true, fill: true, want: "at least one alternative"},
		field{key: "accepted", kind: strs, must: true, fill: true, want: "at least one accepted consequence"},
		field{key: "rules", kind: objs, sub: []field{
			{key: "id", must: true, is: ruleID, want: "1 to 40 lower-case letters, digits and dashes"},
			{key: "statement", must: true, is: isLine, want: "one line"},
			{key: "check", is: goTest, want: "a Go test as pkg/path:TestName"},
			{key: "judged", enum: oneOf("prose")},
			{key: "supersedes", kind: strs, is: ruleRef, want: "DR-<slug>/<rule>"},
		}},
	), false},
	{"deploys", func(r *tree.Registers) []tree.Record { return r.Deploys }, append(dated("DEPLOY", "RUNBOOK"),
		field{key: "kind", must: true, enum: oneOf("deploy", "runbook")},
		field{key: "environment", when: isDeploy},
		field{key: "brief", when: isDeploy, is: localBriefRef, want: "<stream>/<NN>"},
		field{key: "authority", when: isDeploy, is: human, want: "human:<name>"},
		field{key: "rollback", when: isDeploy, want: "the way back, or none-accepted"},
		field{key: "rollback-approver", when: noWayBack, is: human, want: "human:<name>, who accepts that there is no way back"},
		field{key: "blocked-by", enum: oneOf("env")},
		field{key: "trigger", when: isRunbook},
		field{key: "cadence", when: isRunbook},
	), false},
	{"drives", func(r *tree.Registers) []tree.Record { return r.Drives }, []field{
		{key: "declared-by", must: true, is: human, want: "human:<name>"},
		{key: "starts", must: true, is: isDate, want: "YYYY-MM-DD"},
		{key: "expires", must: true, is: isDate, want: "YYYY-MM-DD"},
		{key: "items", kind: free, must: true},
	}, false},
}

// onPage is an entry of a register still kept as one page of prose, which has no fields to check.
func onPage(e tree.Record) bool {
	return in(path.Base(e.Path), oneOf("FINDINGS.md", "INTAKE.md"))
}

func anyRef(s string) bool { _, ok := tree.ParseRef(s); return ok }

func ruleID(s string) bool { return word(s) && len(s) <= 40 && alnum(s[len(s)-1]) }

func ruleRef(s string) bool {
	r, id, ok := strings.Cut(s, "/")
	return ok && slug("DR")(r) && ruleID(id)
}

func goTest(s string) bool {
	pkg, name, ok := strings.Cut(s, ":")
	return ok && pkg != "" && strings.HasPrefix(name, "Test") && !strings.ContainsAny(s, " \t")
}

func registerSchema(t *tree.Tree, report emit) {
	for _, r := range registers {
		entries := slices.DeleteFunc(slices.Clone(r.entries(&t.Reg)), onPage)
		for _, e := range entries {
			out := onPath(e.Path, about(concerned(t, r.name, e), report))
			fields := withoutOldID(t, r.frozen, e, out, r.fields)
			if r.name == "findings" && !live(e) { // who took it on no longer matters
				fields = slices.DeleteFunc(slices.Clone(fields), func(f field) bool { return f.key == "ack" })
			}
			checkFields(e.Fields, fields, out)
			decisionRules(t, e, out)
		}
		for _, g := range groupBy(entries, func(e tree.Record) string { return e.ID }) {
			for _, e := range g.items[1:] {
				onPath(e.Path, about(concerned(t, r.name, g.items...), report))("id", "id %s already belongs to %s: give this entry its own.", g.key, g.items[0].Path)
			}
		}
	}
}

// withoutOldID lets an entry keep a numbered id, but not a new one take the next number: two
// branches would take the same one.
func withoutOldID(t *tree.Tree, frozen bool, e tree.Record, out say, fields []field) []field {
	if !frozen || !oldNumeric(e.ID) {
		return fields
	}
	if t.Base != nil && !slices.ContainsFunc(slices.Concat(t.Base.Reg.Findings, t.Base.Reg.Intake), func(o tree.Record) bool { return o.ID == e.ID }) {
		out("id", "id %s has the old numbered form: use %s-<slug>, which two branches cannot both pick.", e.ID, e.ID[:1])
	}
	return slices.DeleteFunc(slices.Clone(fields), func(f field) bool { return f.key == "id" })
}

// decisionRules: each rule of a decision says how it is judged, and replaces only rules that exist.
func decisionRules(t *tree.Tree, e tree.Record, out say) {
	l, _ := list(e.Fields["rules"])
	seen := map[string]bool{}
	for _, it := range l {
		m, _ := it.(map[string]any)
		id := meta(m).str("id")
		if seen[id] {
			out(id, "rule id %s is used twice in this record.", id)
		}
		seen[id] = true
		if meta(m).has("check") == meta(m).has("judged") {
			out(id, "rule %s needs exactly one of check and judged.", id)
		}
		for _, ref := range texts(m["supersedes"]) {
			dr, rule, _ := strings.Cut(ref, "/")
			switch old := record(t.Reg.Decisions, dr); {
			case ref == e.ID+"/"+id:
				out(id, "rule %s supersedes itself.", id)
			case old == nil || !slices.Contains(ruleIDs(*old), rule):
				out(id, "rule %s supersedes %s, which does not exist.", id, ref)
			}
		}
	}
}

func ruleIDs(r tree.Record) (ids []string) {
	l, _ := list(r.Fields["rules"])
	for _, it := range l {
		m, _ := it.(map[string]any)
		ids = append(ids, meta(m).str("id"))
	}
	return ids
}

func ruleLoop(t *tree.Tree, report emit) {
	g, at := map[string][]string{}, map[string]string{}
	for _, r := range t.Reg.Decisions {
		l, _ := list(r.Fields["rules"])
		for _, it := range l {
			m, _ := it.(map[string]any)
			id := r.ID + "/" + meta(m).str("id")
			g[id], at[id] = texts(m["supersedes"]), r.Path
		}
	}
	for id := range loops(g) {
		onPath(at[id], report)(id, "%s is superseded by itself through other rules, so none of them is the latest.", id)
	}
}

// ---- findings

func live(r tree.Record) bool { return !meta(r.Fields).yes("resolved") }

// affected yields the brief behind "<stream>/<NN>" or "<stream>/brief-<NN>".
func affected(t *tree.Tree, a string) (stream, brief bool, b *tree.Brief) {
	name, num, one := strings.Cut(a, "/")
	stream = slices.ContainsFunc(slices.Concat(t.Streams, t.Archived), func(s *tree.Stream) bool { return s.Name == name })
	return stream, one, t.ByID[fact.ID(name+"/"+strings.TrimPrefix(num, "brief-"))]
}

// concerned is what a problem of register entries is about. Findings concern the briefs and streams
// that they name now or named at the base; with no name, or one that does not exist, they may be
// against any brief.
func concerned(t *tree.Tree, register string, es ...tree.Record) (s tree.Subject) {
	for _, e := range es {
		if register != "findings" {
			s.Paths = append(s.Paths, e.Path)
			continue
		}
		for _, a := range e.Affects {
			_, _, b := affected(t, a)
			if b == nil && t.Base != nil {
				_, _, b = affected(t.Base, a)
			}
			name, _, _ := strings.Cut(a, "/")
			all := slices.Concat(t.Streams, t.Archived)
			i := slices.IndexFunc(all, func(s *tree.Stream) bool { return s.Name == name })
			switch {
			case b != nil:
				s.Briefs = append(s.Briefs, b.ID)
			case i >= 0:
				s.Paths = append(s.Paths, streamFile(all[i]))
			default:
				return tree.Subject{}
			}
		}
	}
	return s
}

func findingAffects(t *tree.Tree, report emit) {
	for _, f := range t.Reg.Findings {
		if !live(f) {
			continue
		}
		for _, a := range f.Affects {
			if stream, one, b := affected(t, a); !stream || one && b == nil {
				onPath(f.Path, about(concerned(t, "findings", f), report))(a, "affects names %s, which does not exist.", a)
			}
		}
	}
}

// findingBlocks: work goes on only when the findings against it are settled. taken says whether
// somebody has taken the finding on.
func findingBlocks(taken bool) func(*tree.Tree, emit) {
	return func(t *tree.Tree, report emit) {
		for _, f := range t.Reg.Findings {
			if !live(f) || ackShape(meta(f.Fields).str("ack")) != taken {
				continue
			}
			for _, a := range f.Affects {
				_, _, b := affected(t, a)
				if b == nil || b.State.Status != fact.InProgress && b.State.Status != fact.Implemented {
					continue
				}
				if taken {
					onBrief(b, report)(f.ID, "%s is open against it: settle the finding, or put the brief back to todo.", f.ID)
				} else {
					onBrief(b, report)(f.ID, "%s is open against it and nobody has taken it on.", f.ID)
				}
			}
		}
	}
}

const (
	openFor     = 7  // days before an open finding is standing
	openAtOnce  = 7  // more open findings than this is a flood
	parkFor     = 90 // days a finding may be parked at a time
	untriaged   = 3  // days before an untriaged intake entry is debt
	unscoped    = 7  // days before scoped intake must have its stream
	proofNeeded = "2026-10-08"
)

func age(t *tree.Tree, r tree.Record) int { return int(t.Now.Sub(r.Date) / day) }

func standing(t *tree.Tree, report emit) {
	n := 0
	for _, f := range t.Reg.Findings {
		if !live(f) {
			continue
		}
		out, until := onPath(f.Path, report), meta(f.Fields).str("parked-until")
		over := isDate(until) && until <= t.Now.Format(time.DateOnly)
		if !over && shelved(meta(f.Fields)) {
			continue
		}
		n++
		switch {
		case over:
			out("parked", "it was parked until %s: settle it, or have it parked again.", until)
		case !f.Date.IsZero() && age(t, f) > openFor:
			out("open", "it has been open for %s: settle it, or have it parked.", plural(age(t, f), "day"))
		}
	}
	if n > openAtOnce {
		onPath("docs/streams/findings", report)("flood", "%s are open at once: settle or park some, or none of them will be read.", plural(n, "finding"))
	}
}

// controlLanded: a check, test or tool is taken at its word; a brief stops nothing before it is done.
func controlLanded(t *tree.Tree, control string) bool {
	if id, here := t.Local(strings.Replace(control, "/brief-", "/", 1)); here {
		b := t.ByID[id]
		return b != nil && b.State.Status == fact.Done
	}
	return control != ""
}

func recurring(t *tree.Tree, report emit) {
	for _, f := range t.Reg.Findings {
		m := meta(f.Fields)
		if live(f) && with(m, "class", "recurring") && !controlLanded(t, m.str("control")) {
			onPath(f.Path, report)("control", "it keeps coming back and nothing stops it yet: name the check, test or finished brief that does.")
		}
	}
}

func unprovenFix(fresh bool) func(*tree.Tree, emit) {
	return func(t *tree.Tree, report emit) {
		for _, f := range t.Reg.Findings {
			if m := meta(f.Fields); !live(f) && !proven(m) && (m.str("date") >= proofNeeded) == fresh {
				onPath(f.Path, about(concerned(t, "findings", f), report))("effectiveness", "it is resolved but nothing shows the fix works: record the command, the date and who ran it.")
			}
		}
	}
}

// ---- what a change may do to a finding

// loosened: a finding is not settled, narrowed or silenced by editing it quietly.
// The typed name here only says who; package gate looks for that person's own word.
func loosened(t *tree.Tree, report emit) {
	if t.Base == nil {
		return
	}
	for _, f := range t.Reg.Findings {
		old := record(t.Base.Reg.Findings, f.ID)
		if old == nil {
			continue
		}
		out, now, was := onPath(f.Path, about(concerned(t, "findings", f, *old), report)), meta(f.Fields), meta(old.Fields)
		ask := func(what, key string) {
			if n := humanName(now.str(key)); !human(now.str(key)) || t.Config != nil && t.Config.Humans[n].UID == 0 {
				out(what, "this change %s: it needs %s: human:<name> of somebody who may decide it.", what, key)
			}
		}
		if live(*old) && !live(f) {
			ask("resolves it", "authorized-by")
		}
		if slices.ContainsFunc(old.Affects, func(a string) bool { return !slices.Contains(f.Affects, a) }) {
			ask("narrows what it affects", "authorized-by")
		}
		if was.str("ack") != "" && now.str("ack") == "" {
			ask("drops its ack", "authorized-by")
		}
		if until := now.str("parked-until"); until > was.str("parked-until") {
			ask("parks it", "parked-by")
			if end, err := time.Parse(time.DateOnly, until); err == nil && end.Sub(t.Now) > parkFor*day {
				out("parked-until", "it is parked until %s: at most %d days at a time.", until, parkFor)
			}
		}
	}
}

// removed: a register is a history. An entry is closed in place, never deleted.
func removed(t *tree.Tree, report emit) {
	if t.Base == nil {
		return
	}
	for _, r := range registers {
		if r.name == "drives" {
			continue
		}
		now := r.entries(&t.Reg)
		for _, old := range r.entries(&t.Base.Reg) {
			if old.ID != "" && record(now, old.ID) == nil {
				onPath(old.Path, about(concerned(t, r.name, old), report))("deleted", "%s was deleted: put it back and close it in place.", old.ID)
			}
		}
	}
}

// ---- intake, requirements, deploys

var intakeDirs = map[string]string{"new": "new", "decision-needed": "decision-needed", "watching": "watching",
	"scoped": "completed", "adopted": "completed", "rejected": "rejected"}

func disposition(r tree.Record) string {
	w, _, _ := strings.Cut(meta(r.Fields).str("disposition"), " ")
	return strings.ToLower(w)
}

func intakePlace(t *tree.Tree, report emit) {
	for _, r := range t.Reg.Intake {
		if onPage(r) {
			continue
		}
		want, known := intakeDirs[disposition(r)]
		switch at := path.Base(path.Dir(r.Path)); {
		case !known:
			onPath(r.Path, report)("disposition", "disposition is %q: want new, decision-needed, watching, scoped, adopted or rejected.", disposition(r))
		case at != "intake" && at != want:
			onPath(r.Path, report)("directory", "it is %s but lies in %s: move it to %s.", disposition(r), at, want)
		}
	}
}

func intakeWaits(t *tree.Tree, report emit) {
	for _, r := range t.Reg.Intake {
		out, m := onPath(r.Path, report), meta(r.Fields)
		switch d := disposition(r); {
		case d == "new" && age(t, r) > untriaged:
			out("triage", "nobody has triaged it for %s.", plural(age(t, r), "day"))
		case d == "decision-needed" && m.str("decision-issue") == "":
			out("decision-issue", "it needs a decision but names no decision-issue: open one.")
		case d == "scoped" && age(t, r) > unscoped:
			name, _, _ := strings.Cut(m.str("scoped-to"), " ")
			if stream, _, _ := affected(t, name); name != "" && !stream {
				out("scoped-to", "it was scoped to %s %s ago and there is no such stream yet.", name, plural(age(t, r), "day"))
			}
		}
	}
}

// requirementWaits lists the gravest first. One without a valid impact has a problem of its own and
// comes last.
func requirementWaits(t *tree.Tree, report emit) {
	asked := map[string]bool{}
	for _, b := range t.ByID {
		for _, r := range append(slices.Clone(b.Satisfies), meta(b.Meta).str("outcome")) {
			asked[r[strings.LastIndex(r, ":")+1:]] = true
		}
	}
	gravest := []string{"critical", "major", "minor", "unknown"}
	grave := func(r tree.Record) int {
		if i := slices.Index(gravest, strings.ToLower(meta(r.Fields).str("impact"))); i >= 0 {
			return i
		}
		return len(gravest) - 1
	}
	left := slices.DeleteFunc(slices.Clone(t.Reg.Requirements), func(r tree.Record) bool { return !with(r.Fields, "status", "accepted") || asked[r.ID] })
	slices.SortStableFunc(left, func(a, b tree.Record) int { return cmp.Or(grave(a)-grave(b), cmp.Compare(a.ID, b.ID)) })
	for i, r := range left {
		onPath(r.Path, func(f tree.Finding) {
			f.Order = i
			report(f)
		})("briefs", "its impact is %s, it is %s old and accepted, and no brief works on it.", gravest[grave(r)], plural(max(0, age(t, r)), "day"))
	}
}

// traced lists the briefs that name a requirement, so that a reader knows the names were followed.
func traced(t *tree.Tree, report emit) {
	var who []string
	for _, s := range t.Streams {
		for _, b := range s.Briefs {
			if len(b.Satisfies) > 0 {
				who = append(who, string(b.ID))
			}
		}
	}
	if len(who) > 0 {
		onPath("docs/streams/requirements", report)("satisfies", "%s with satisfies, traced to the requirements they name: %s.", plural(len(who), "brief"), strings.Join(who, ", "))
	}
}

// untraced: a stream with traced: true says that its work serves requirements.
func untraced(t *tree.Tree, report emit) {
	for _, s := range t.Streams {
		for _, b := range s.Briefs {
			if s.Traced && typed(b) && b.State.Status.Rank() > 0 && len(b.Satisfies) == 0 {
				onBrief(b, report)("satisfies", "its stream is traced and it names no requirement: add satisfies.")
			}
		}
	}
}

func deployReady(t *tree.Tree, report emit) {
	for _, r := range t.Reg.Deploys {
		m, out := meta(r.Fields), onPath(r.Path, report)
		prefix, _, _ := strings.Cut(r.ID, "-")
		if k := m.str("kind"); k != "" && prefix != strings.ToUpper(k) {
			out("id", "it is a %s but its id is %s.", k, r.ID)
		}
		if isRunbook(m) && r.Drills == 0 {
			out("drills", "it lists no drill: say how the recovery is practised.")
		}
		if id, here := t.Local(m.str("brief")); isDeploy(m) && here {
			switch b := t.ByID[id]; {
			case b == nil:
				out("brief", "brief %s does not exist.", id)
			case b.State.Status != fact.Verified && b.State.Status != fact.Done:
				out("brief", "%s is %s: nothing is deployed to %s before it is verified.", id, b.State.Status, m.str("environment"))
			}
		}
	}
}

func undrilled(t *tree.Tree, report emit) {
	for _, r := range t.Reg.Deploys {
		if r.Undrilled > 0 {
			onPath(r.Path, report)("drills", "%d of its %s were never carried out: a runbook nobody has practised is a guess.", r.Undrilled, plural(r.Drills, "drill"))
		}
	}
}

func driveRefs(t *tree.Tree, report emit) {
	for _, d := range t.Reg.Drives {
		if m := meta(d.Fields); !with(m, "state", "active") || m.str("expires") < t.Now.Format(time.DateOnly) {
			continue
		}
		items, _ := list(d.Fields["items"])
		for _, it := range items {
			m, _ := it.(map[string]any)
			s, b := meta(m).str("stream"), meta(m).str("brief")
			if known, _, _ := affected(t, s); s != "" && !known {
				onPath(d.Path, report)(s, "it pushes stream %s, which does not exist.", s)
			}
			if b != "" && resolve(t, b).ok == fact.Fail {
				onPath(d.Path, report)(b, "it pushes %s, which does not exist.", b)
			}
		}
	}
}

// orderReads: the desks start nothing new while an order does not read, because it may be a hold.
func orderReads(t *tree.Tree, report emit) {
	for _, p := range slices.Sorted(maps.Keys(t.Paths)) {
		if !strings.HasPrefix(p, orders.Dir+"/") || !orders.Is(p) {
			continue
		}
		raw, err := []byte(nil), error(nil)
		if t.Paths[p] != tree.Dir { // Parse says that a folder has no place here
			raw, err = t.Read(p)
		}
		var o orders.Order
		if err == nil {
			o, err = orders.Parse(p, raw)
		}
		if err != nil {
			onPath(p, report)("order", "nobody can follow it: %v.", err)
			continue
		}
		for _, s := range o.Items {
			i, _ := orders.ItemOf(s)
			if i.Brief == "" || !strings.EqualFold(i.Repo, t.Repo) {
				continue
			}
			stream, all := strings.CutSuffix(i.Brief, "/*")
			if known, _, _ := affected(t, stream); all && !known || !all && t.ByID[fact.ID(i.Brief)] == nil {
				onPath(p, report)(s, "it names %s, which does not exist, so it would do nothing.", s)
			}
		}
	}
}

// planAlone: a drive is its manifest. A plan without one reads as if work were being pushed.
func planAlone(t *tree.Tree, report emit) {
	for _, p := range slices.Sorted(maps.Keys(t.Paths)) {
		stem, plan := strings.CutSuffix(p, ".md")
		if plan && path.Dir(p) == "docs/roadmap/drives" && t.Paths[p] != tree.Dir && t.Paths[stem+".yaml"] == tree.Absent {
			onPath(p, report)("manifest", "it plans a drive that does not exist: add %s.yaml, or remove the plan.", path.Base(stem))
		}
	}
}

var registerRules = []tree.Rule{
	{ID: "register-schema", Sev: tree.Problem, Doc: "Every register entry has the fields its register needs.", Check: registerSchema},
	{ID: "rule-cycle", Sev: tree.Problem, Doc: "Among decision rules there is a latest one.", Check: ruleLoop},
	{ID: "finding-affects", Sev: tree.Problem, Doc: "A finding names what it is about.", Check: findingAffects},
	{ID: "finding-blocks", Sev: tree.Problem, Doc: "Work does not go on over a finding somebody has taken on.", Check: findingBlocks(true)},
	{ID: "finding-unclaimed", Sev: tree.Notice, Doc: "Somebody takes on a finding against running work.", Check: findingBlocks(false)},
	{ID: "finding-standing", Sev: tree.Notice, Doc: "Findings are settled or parked, not left.", Check: standing},
	{ID: "finding-recurring", Sev: tree.Notice, Doc: "What keeps happening gets a control.", Check: recurring},
	{ID: "finding-unproven", Sev: tree.Problem, Doc: "A fix is shown to work.", Check: unprovenFix(true)},
	{ID: "finding-unproven-old", Sev: tree.Notice, Doc: "The same, for findings from before the record existed.", Check: unprovenFix(false)},
	{ID: "register-loosened", Sev: tree.Problem, Doc: "A finding is not settled or silenced quietly.", Check: loosened, Change: true},
	{ID: "register-deleted", Sev: tree.Problem, Doc: "Register entries are closed, not deleted.", Check: removed, Change: true},
	{ID: "intake-place", Sev: tree.Problem, Doc: "An intake entry lies where its disposition says.", Check: intakePlace},
	{ID: "intake-waits", Sev: tree.Notice, Doc: "Intake moves on.", Check: intakeWaits},
	{ID: "requirement-waits", Sev: tree.Notice, Doc: "An accepted requirement gets a brief.", Check: requirementWaits},
	{ID: "requirement-traced", Sev: tree.Notice, Doc: "Which briefs were traced to a requirement.", Check: traced},
	{ID: "untraced-brief", Sev: tree.Notice, Doc: "In a traced stream, work names the requirement it serves.", Check: untraced},
	{ID: "deploy-ready", Sev: tree.Problem, Doc: "Only verified work is deployed, and a runbook has drills.", Check: deployReady},
	{ID: "drill-missing", Sev: tree.Notice, Doc: "Recovery is practised.", Check: undrilled},
	{ID: "drive-manifest", Sev: tree.Problem, Doc: "A drive plan has the manifest that makes it a drive.", Check: planAlone},
	{ID: "order-reads", Sev: tree.Problem, Doc: "An order of the driver reads, and is about work that exists.", Check: orderReads},
	{ID: "drive-refs", Sev: tree.Notice, Doc: "A drive pushes work that exists.", Check: driveRefs},
}
