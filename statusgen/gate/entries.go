package gate

import (
	"cmp"
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// claim is a field of a register entry that says who decided what this change does to the entry.
// Anybody can type a name there, so it counts only with that person's own word on the pull request.
type claim struct {
	rec         *tree.Record
	field, what string
	any         bool      // a public record may keep the name to itself; then any person answers for it
	ends        time.Time // of a park
}

// Claimed reports whether the change rests on the word of a person in a register, which only the
// pull request that it comes in shows.
func Claimed(t *tree.Tree) bool { return len(claims(t)) > 0 }

// claims are what the change adds. What the base says was judged when it landed.
func claims(t *tree.Tree) (out []claim) {
	if t.Base == nil {
		return nil
	}
	for _, r := range []struct {
		now, was []tree.Record
		of       func(was, now *tree.Record) []claim
	}{
		{t.Reg.Findings, t.Base.Reg.Findings, ofFinding},
		{t.Reg.Deploys, t.Base.Reg.Deploys, ofDeploy},
		{t.Reg.Drives, t.Base.Reg.Drives, ofDrive},
	} {
		for i := range r.now {
			now := &r.now[i]
			out = append(out, r.of(earlierEntry(now, r.now, r.was), now)...)
		}
	}
	return out
}

// earlierEntry is the entry of this id at the base, wherever it was, or the one in this file that no
// entry goes by any more; nil for a new one.
func earlierEntry(now *tree.Record, all, base []tree.Record) *tree.Record {
	at := func(is func(tree.Record) bool) *tree.Record {
		if i := slices.IndexFunc(base, is); i >= 0 {
			return &base[i]
		}
		return nil
	}
	if was := at(func(o tree.Record) bool { return strings.EqualFold(o.ID, now.ID) }); was != nil {
		return was
	}
	return at(func(o tree.Record) bool {
		return o.Path == now.Path && !slices.ContainsFunc(all, func(r tree.Record) bool { return strings.EqualFold(r.ID, o.ID) })
	})
}

func ofFinding(was, now *tree.Record) (out []claim) {
	old, does := was, []string{}
	if old == nil {
		old = &tree.Record{}
	} else {
		if was.Status != "resolved" && now.Status == "resolved" {
			does = append(does, "resolves it")
		}
		if slices.ContainsFunc(was.Affects, func(a string) bool { return !slices.Contains(now.Affects, a) }) {
			does = append(does, "narrows what it affects")
		}
		if typed(was, "ack") != "" && typed(now, "ack") == "" {
			does = append(does, "drops its ack")
		}
	}
	renamed := func(field string) bool { return typed(now, field) != "" && typed(now, field) != typed(old, field) }
	if len(does) == 0 && renamed("authorized-by") {
		does = []string{"changes who authorized it"}
	}
	if len(does) > 0 {
		out = append(out, claim{rec: now, field: "authorized-by", what: strings.Join(does, " and ")})
	}
	until, before := typed(now, "parked-until"), typed(old, "parked-until")
	end, bad := time.Parse(time.DateOnly, until)
	start, worse := time.Parse(time.DateOnly, before)
	longer := until != before && (bad != nil || worse != nil || end.After(start))
	if until != "" && (longer || typed(old, "parked-reason") == "" && renamed("parked-reason")) {
		out = append(out, claim{rec: now, field: "parked-by", what: "parks it until " + until, ends: end})
	} else if renamed("parked-by") {
		out = append(out, claim{rec: now, field: "parked-by", what: "changes who parked it"})
	}
	return out
}

// ofDeploy: who allowed the deploy allowed this one, with this way back.
func ofDeploy(was, now *tree.Record) (out []claim) {
	for _, field := range []string{"authority", "rollback-approver"} {
		if typed(now, field) != "" && differs(was, now, "kind", "environment", "brief", "rollback", field) {
			out = append(out, claim{rec: now, field: field, what: "records who allowed the deploy", any: true})
		}
	}
	return out
}

func ofDrive(was, now *tree.Record) []claim {
	if differs(was, now, "declared-by") || typed(now, "state") == "active" && differs(was, now, "state", "intensity", "starts", "expires", "items") {
		return []claim{{rec: now, field: "declared-by", what: "declares the drive", any: true}}
	}
	return nil
}

func differs(was, now *tree.Record, fields ...string) bool {
	return was == nil || slices.ContainsFunc(fields, func(f string) bool { return typed(was, f) != typed(now, f) })
}

// typed is a field as somebody typed it, a date with or without quotes alike.
func typed(r *tree.Record, field string) string {
	switch v := r.Fields[field].(type) {
	case nil:
		return ""
	case time.Time:
		if v.Equal(v.Truncate(24 * time.Hour)) {
			return v.Format(time.DateOnly)
		}
		return v.Format(time.RFC3339)
	default:
		return strings.TrimSpace(fmt.Sprint(v))
	}
}

func (c *change) entries() {
	for _, x := range claims(c.t) {
		c.whole(x.rec.Path, c.ownWord(x))
	}
}

// ownWord: the person whom the field names said yes to the entry as it stands, on the pull request
// under judgement. No other field, person or place answers for it.
func (g *Gate) ownWord(x claim) []Reason {
	id := cmp.Or(x.rec.ID, path.Base(x.rec.Path))
	says := id + ": this change " + x.what
	if x.ends.Sub(g.t.Now) > fact.ParkDays*24*time.Hour { // nobody can allow that, so nobody is asked
		return held("park-too-long", "human", says+", and a finding is parked for at most "+strconv.Itoa(fact.ParkDays)+" days at a time, whoever allows it: give it an earlier end")
	}
	name, person := strings.CutPrefix(typed(x.rec, x.field), "human:")
	if at := strings.IndexAny(name, " ,;"); at >= 0 {
		name = name[:at]
	}
	if !person || name == "" || unnamed(name) && !x.any {
		return held("needs-human", "human", says+", which only a person decides: name them in "+x.field+" as human:<name>")
	}
	who, ids := name, []int64{g.people.Humans[name].UID}
	if unnamed(name) {
		who, ids = "a person of the roster", nil
		for _, h := range g.people.Humans {
			ids = append(ids, h.UID)
		}
	}
	if ids = slices.DeleteFunc(ids, func(n int64) bool { return n == 0 }); len(ids) == 0 {
		return held("not-mapped", "human", says+", and "+x.field+" names "+name+", whom the roster does not give with a forge id")
	}
	raw, err := g.t.Read(x.rec.Path)
	if err != nil {
		return unknown("unreadable", "operator", says+", and the entry could not be read: "+err.Error())
	}
	digest := fact.Sum(raw)
	if g.t.Forge == nil {
		return unknown("forge-unread", "operator", says+" on the word of "+who+" in "+x.field+"; whether they said so is read on the pull request")
	}
	why := unknown("change-unread", "operator", says+" on the word of "+who+" in "+x.field+", and nobody said which pull request this is: name it with --pr")
	for _, p := range g.t.Proposals {
		if p.PR == 0 {
			continue
		}
		var ok bool
		if ok, why = g.saidYes(p.PR, id, digest, ids); ok {
			return nil
		} else if why == nil {
			why = held("needs-human", "human", says+" on the word of "+who+" in "+x.field+", who has not said so on pull request "+strconv.Itoa(p.PR)+
				": "+who+" approves it there as it stands, or writes \"approve "+id+" "+scopeEntry+" "+digest+"\" in a new comment, with nothing beside it")
		}
	}
	return why
}

// saidYes: the last word on the entry is a yes of one of these accounts, in the line made for it or
// as an approving review of what is judged. A no of any person stands until then.
func (g *Gate) saidYes(pr int, id, digest string, ids []int64) (yes bool, why []Reason) {
	cs, why := g.comments(place{pr, true})
	if why != nil {
		return false, why
	}
	p := g.t.Forge.PRs[pr]
	reviews, read := p.Reviews.All()
	if miss := g.t.Forge.Missing["reviews change "+strconv.Itoa(pr)]; !read || miss != "" {
		return false, unknown("forge-unread", "operator", strings.TrimSuffix("the reviews of pull request "+strconv.Itoa(pr)+" were not read from the forge: "+miss, ": "))
	}
	var approved, asked time.Time
	for _, r := range reviews { // oldest first; a mere remark leaves the last one standing
		if !slices.Contains(ids, r.Author.UID) || r.State == "COMMENTED" || r.State == "PENDING" {
			continue
		}
		approved, yes = time.Time{}, false
		if r.State == "CHANGES_REQUESTED" {
			asked = r.At
		} else if r.State == "APPROVED" && strings.EqualFold(r.Commit, p.HeadSHA) && g.judges(p.HeadSHA) {
			approved, yes = r.At, true
		}
	}
	is := func(name string) bool { return strings.EqualFold(name, id) }
	for _, c := range g.inOrder(cs) {
		who, bad := g.speaker(c.Author, false)
		ds := g.decisions(&c, is, nil, true)
		no := g.turnedDown(c.Body, is, false) || slices.ContainsFunc(ds, func(d decision) bool { return d.verdict == fact.Fail || d.mixed })
		switch {
		case no && who != "" && g.spokeAt(&c).After(approved) && yesAndNo(c.Body, is):
			yes, why = false, held("approval-mixed", "human", "the comment "+g.link(place{pr, true}, &c)+" opens with an approval and says no to something as well, so a person has to say what holds for the entry "+id)
		case no && who != "" && g.spokeAt(&c).After(approved): // an edited no is still one
			yes, why = false, fail("approval-refused", "human", "the comment "+g.link(place{pr, true}, &c)+" declines the entry "+id)
		case no || !slices.ContainsFunc(ds, func(d decision) bool { return d.verdict == fact.Pass && d.scope == scopeEntry && d.bound == digest }):
		case bad == nil && !c.Edited && !c.Internal && slices.Contains(ids, c.Author.UID) && c.At.After(asked):
			yes, why = true, nil
		case !yes && why == nil:
			_, why = g.author(&c, false)
		}
	}
	return yes, why
}

// judges: this commit is what the tree under judgement holds, by itself or merged with its base.
func (g *Gate) judges(commit string) bool {
	if g.t.Git == nil || commit == "" {
		return false
	}
	if strings.EqualFold(commit, g.t.Git.Head) {
		return true
	}
	head := g.t.Git.ByHash[g.t.Git.Head]
	return head != nil && slices.ContainsFunc(head.Parents, func(p string) bool { return strings.EqualFold(p, commit) })
}
