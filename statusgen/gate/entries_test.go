package gate

import (
	"errors"
	"maps"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

const entryFile = "docs/streams/findings/F-a.md"

// entry is a register entry, read as the tree reads one.
func entry(id, file string, fields map[string]any) tree.Record {
	r := tree.Record{ID: id, Path: file, Fields: fields, Status: "open"}
	r.Affects, _ = fields["affects"].([]string)
	if fields["resolved"] == true {
		r.Status = "resolved"
	}
	return r
}

func with(r tree.Record, kv ...any) tree.Record {
	f := maps.Clone(r.Fields)
	for i := 0; i < len(kv); i += 2 {
		f[kv[i].(string)] = kv[i+1]
	}
	return entry(r.ID, r.Path, f)
}

// entered is a change by an app, on pull request 12, that turns one finding into another.
func entered(was, now []tree.Record) *world {
	w := newWorld()
	w.Config.Humans["bob"] = fact.Actor{Login: "bob-login", UID: 2, Kind: "human"}
	w.Reg.Findings = was
	w = w.branch()
	w.Reg.Findings = now
	w.push(builder, entryFile)
	w.Proposals = []tree.Proposal{{PR: 12}}
	w.Forge.PRs[12] = &tree.PR{Number: 12, State: "open", HeadSHA: w.Git.Head, Comments: tree.Read[tree.Comment](), Reviews: tree.Read[tree.Review]()}
	w.ReadBy(func(string) ([]byte, error) { return []byte(canon(w.Reg)), nil })
	return w
}

func (w *world) yes(id string) string {
	return "approve " + id + " entry " + fact.Sum([]byte(canon(w.Reg)))
}

func (w *world) reviewed(by fact.Actor, state, commit string) {
	w.n++
	w.Forge.PRs[12].Reviews.Add(tree.Review{Author: fact.Actor{Login: by.Login, UID: by.UID}, State: state, Commit: commit, At: w.at(w.n)})
}

var open = entry("F-a", entryFile, map[string]any{"date": "2026-12-20", "title": "t", "affects": []string{"x/01", "x/02"}, "resolved": false, "ack": "2026-12-21 x/01"})

// TestATypedNameDecidesNothing: a finding is parked, settled, narrowed or loses its ack only on the
// word of the person whom the entry names, given on the pull request that does it.
func TestATypedNameDecidesNothing(t *testing.T) {
	bob := fact.Actor{Login: "bob-login", UID: 2, Kind: "human"}
	parked := []any{"parked-until", "2027-01-20", "parked-by", "human:ada", "parked-reason", "later"}
	for name, now := range map[string]tree.Record{
		"parked":                  with(open, parked...),
		"parked, as a date":       with(open, "parked-until", time.Date(2027, 1, 20, 0, 0, 0, 0, time.UTC), "parked-by", "human:ada, by phone"),
		"resolved":                with(open, "resolved", true, "authorized-by", "human:ada"),
		"ack dropped":             with(open, "ack", "", "authorized-by", "human:ada"),
		"narrowed":                with(open, "affects", []string{"x/01"}, "authorized-by", "human:ada"),
		"only the name typed":     with(open, "authorized-by", "human:ada"),
		"on somebody's behalf":    with(open, "resolved", true, "authorized-by", "human:ada on-behalf-of human:bob"),
		"moved to another folder": with(entry("F-a", "docs/streams/findings/F-b.md", open.Fields), parked...),
		"under a new id":          with(entry("F-b", entryFile, open.Fields), "resolved", true, "authorized-by", "human:ada"),
	} {
		t.Run(name, func(t *testing.T) {
			fresh := func() *world { return entered([]tree.Record{open}, []tree.Record{now}) }
			late := func(w *world, says string) { // from then on a no is heard anywhere in a line
				w.Now = t0.AddDate(0, 3, 0)
				w.on(12, ada, says).At = t0.AddDate(0, 0, 40)
			}
			stopped(t, fresh(), "needs-human")
			if !Claimed(fresh().Tree) {
				t.Error("the pull request is not asked")
			}
			for how, c := range map[string]struct {
				do   func(w *world)
				code string
			}{
				"she says so":                {func(w *world) { w.on(12, ada, w.yes(now.ID)) }, ""},
				"she says so to two entries": {func(w *world) { w.on(12, ada, "approve F-c entry "+strings.Repeat("ab", 20)+"\n"+w.yes(now.ID)) }, ""},
				"she approves the change":    {func(w *world) { w.reviewed(ada, "APPROVED", w.Git.Head) }, ""},
				"an app says so":             {func(w *world) { w.on(12, builder, w.yes(now.ID)) }, "not-human"},
				"an app for her": {func(w *world) {
					w.on(12, fact.Actor{Login: "ada-login", UID: 1, Kind: "human", For: "ada"}, w.yes(now.ID))
				}, "not-human"},
				"somebody of her login":           {func(w *world) { w.on(12, fact.Actor{Login: "ada-login", UID: 9, Kind: "human"}, w.yes(now.ID)) }, "not-mapped"},
				"another person":                  {func(w *world) { w.on(12, bob, w.yes(now.ID)) }, "needs-human"},
				"another person approves":         {func(w *world) { w.reviewed(bob, "APPROVED", w.Git.Head) }, "needs-human"},
				"she edited it":                   {func(w *world) { w.on(12, ada, w.yes(now.ID)).Edited = true }, "comment-edited"},
				"only members can read it":        {func(w *world) { w.on(12, ada, w.yes(now.ID)).Internal = true }, "comment-internal"},
				"yes to something else":           {func(w *world) { w.on(12, ada, strings.Replace(w.yes(now.ID), now.ID, "F-c", 1)) }, "needs-human"},
				"yes to a brief":                  {func(w *world) { w.on(12, ada, "approve x/1 delivery") }, "needs-human"},
				"yes without what it said":        {func(w *world) { w.on(12, ada, "approve "+now.ID) }, "needs-human"},
				"yes with a condition":            {func(w *world) { w.on(12, ada, w.yes(now.ID)+" once the test is there") }, "needs-human"},
				"yes in a quote":                  {func(w *world) { w.on(12, ada, "> "+w.yes(now.ID)) }, "needs-human"},
				"yes, and then the entry changed": {func(w *world) { w.on(12, ada, w.yes(now.ID)); w.Reg.Findings[0].Title = "other" }, "needs-human"},
				"approved before the last commit": {func(w *world) { w.reviewed(ada, "APPROVED", hash(1)) }, "needs-human"},
				"approved another state of it":    {func(w *world) { w.Forge.PRs[12].HeadSHA = hash(99); w.reviewed(ada, "APPROVED", hash(99)) }, "needs-human"},
				"approved what is merged here": {func(w *world) {
					w.reviewed(ada, "APPROVED", w.Git.Head)
					w.put(&tree.Commit{Hash: hash(98), Parents: []string{hash(1), w.Git.Head}, At: w.at(w.n), Author: builder})
				}, ""},
				"yes, then changes asked for":    {func(w *world) { w.on(12, ada, w.yes(now.ID)); w.reviewed(ada, "CHANGES_REQUESTED", w.Git.Head) }, "needs-human"},
				"changes asked for, then yes":    {func(w *world) { w.reviewed(ada, "CHANGES_REQUESTED", w.Git.Head); w.on(12, ada, w.yes(now.ID)) }, ""},
				"yes, and a review dismissed":    {func(w *world) { w.on(12, ada, w.yes(now.ID)); w.reviewed(ada, "DISMISSED", w.Git.Head) }, ""},
				"her approval dismissed":         {func(w *world) { w.reviewed(ada, "DISMISSED", w.Git.Head) }, "needs-human"},
				"yes, and another asks for more": {func(w *world) { w.on(12, ada, w.yes(now.ID)); w.reviewed(bob, "CHANGES_REQUESTED", w.Git.Head) }, ""},
				"approval taken back": {func(w *world) {
					w.reviewed(ada, "APPROVED", w.Git.Head)
					w.reviewed(ada, "CHANGES_REQUESTED", w.Git.Head)
				}, "needs-human"},
				"then no": {func(w *world) { w.on(12, ada, w.yes(now.ID)); w.on(12, bob, "reject "+now.ID) }, "approval-refused"},
				"then no, in other words": {func(w *world) {
					w.on(12, ada, w.yes(now.ID))
					late(w, now.ID+" is not to be closed yet")
				}, "approval-refused"},
				"then no, in one word": {func(w *world) {
					w.on(12, ada, w.yes(now.ID))
					late(w, now.ID+": nack")
				}, "approval-refused"},
				"then no, to its text": {func(w *world) {
					w.on(12, ada, w.yes(now.ID))
					w.on(12, bob, strings.Replace(w.yes(now.ID), "approve", "reject", 1))
				}, "approval-refused"},
				"then no, by nobody we know": {func(w *world) { w.on(12, ada, w.yes(now.ID)); w.on(12, mallory, "reject "+now.ID) }, ""},
				"then a limit, by nobody we know": {func(w *world) {
					w.on(12, ada, w.yes(now.ID))
					w.on(12, mallory, "Approve "+now.ID+", never on a Monday")
				}, ""},
				"with a limit, then approved": {func(w *world) {
					w.on(12, ada, "Approve "+now.ID+", never on a Monday")
					w.reviewed(ada, "APPROVED", w.Git.Head)
				}, ""},
				"yes to its delivery": {func(w *world) { w.on(12, ada, strings.Replace(w.yes(now.ID), " entry ", " delivery ", 1)) }, "needs-human"},
				"approved, then no":   {func(w *world) { w.reviewed(ada, "APPROVED", w.Git.Head); w.on(12, ada, "reject "+now.ID) }, "approval-refused"},
				"then yes, with a limit": {func(w *world) {
					w.on(12, ada, w.yes(now.ID))
					late(w, "Approve "+now.ID+".\n"+now.ID+" must not close before the menu lands")
				}, "approval-mixed"},
				"approved, then with a limit": {func(w *world) {
					w.reviewed(ada, "APPROVED", w.Git.Head)
					late(w, "Approve "+now.ID+", never on a Monday")
				}, "approval-mixed"},
				"no, then yes":      {func(w *world) { w.on(12, ada, "reject "+now.ID); w.on(12, ada, w.yes(now.ID)) }, ""},
				"no, then approved": {func(w *world) { w.on(12, ada, "reject "+now.ID); w.reviewed(ada, "APPROVED", w.Git.Head) }, ""},
				"on another pull request": {func(w *world) {
					w.Forge.PRs[13] = &tree.PR{Number: 13, Comments: tree.Read[tree.Comment](), Reviews: tree.Read[tree.Review]()}
					w.on(13, ada, w.yes(now.ID))
				}, "needs-human"},
				"nobody read the forge":    {func(w *world) { w.Forge = nil }, "forge-unread"},
				"the comments are missing": {func(w *world) { w.Forge.Missing["comments change 12"] = "no answer" }, "forge-unread"},
				"the reviews are missing":  {func(w *world) { w.Forge.PRs[12].Reviews = tree.List[tree.Review]{} }, "forge-unread"},
				"which one is not known":   {func(w *world) { w.Proposals = nil }, "change-unread"},
				"the entry is gone":        {func(w *world) { w.ReadBy(func(string) ([]byte, error) { return nil, errors.New("gone") }) }, "unreadable"},
			} {
				w := fresh()
				w.Base.Rev = w.Git.Head
				if c.do(w); c.code == "" {
					clean(t, w)
				} else if stopped(t, w, c.code); t.Failed() {
					t.Fatal(how)
				}
				if t.Failed() {
					t.Fatal(how)
				}
			}
		})
	}
}

// TestWhatLoosensAnEntryNamesSomebody, and a park that was not whole counts from when it is.
func TestWhatLoosensAnEntryNamesSomebody(t *testing.T) {
	half := with(open, "parked-until", "2027-01-20", "parked-by", "human:ada")
	for name, c := range map[string]struct {
		was, now tree.Record
		says     string
	}{
		"resolved":           {open, with(open, "resolved", true), "F-a: this change resolves it, which only a person decides"},
		"by a role":          {open, with(open, "resolved", true, "authorized-by", "worker"), "F-a: this change resolves it, which only a person decides"},
		"by whoever it is":   {open, with(open, "resolved", true, "authorized-by", "human:<name>"), "F-a: this change resolves it, which only a person decides"},
		"under a new id":     {open, with(entry("F-b", entryFile, open.Fields), "resolved", true), "F-b: this change resolves it, which only"},
		"narrowed":           {open, with(open, "affects", []string{}), "narrows what it affects, which only"},
		"ack dropped":        {open, with(open, "ack", ""), "drops its ack, which only"},
		"parked":             {open, with(open, "parked-until", "2027-01-20"), "parks it until 2027-01-20, which only"},
		"with a reason":      {half, with(half, "parked-reason", "later"), "parks it until 2027-01-20 on the word of ada"},
		"by somebody else":   {half, with(half, "parked-by", "human:bob"), "changes who parked it on the word of bob"},
		"without an end":     {half, with(half, "parked-until", "for good"), "parks it until for good on the word of ada"},
		"by nobody we know":  {open, with(open, "resolved", true, "authorized-by", "human:eve"), "names eve, whom the roster does not give"},
		"two things at once": {open, with(open, "resolved", true, "ack", ""), "resolves it and drops its ack, which"},
	} {
		if fs := Transitions(entered([]tree.Record{c.was}, []tree.Record{c.now}).Tree); len(fs) != 1 || !strings.Contains(fs[0].Msg, c.says) {
			t.Errorf("%s: %+v", name, fs)
		}
	}
}

// TestAParkHasALimit: nobody can allow a park that ends more than 90 days from now, however it came
// to be so long. One that is on main already is not judged again.
// regression: #2013
func TestAParkHasALimit(t *testing.T) {
	until := func(days int) tree.Record {
		return with(open, "parked-until", newWorld().Now.AddDate(0, 0, days).Format(time.DateOnly), "parked-by", "human:ada", "parked-reason", "later")
	}
	for name, c := range map[string]struct {
		was  []tree.Record
		now  tree.Record
		long bool
	}{
		"90 days":                {[]tree.Record{open}, until(90), false},
		"91 days":                {[]tree.Record{open}, until(91), true},
		"for good":               {[]tree.Record{open}, until(36500), true},
		"a new one":              {nil, until(91), true},
		"longer":                 {[]tree.Record{until(60)}, until(90), false},
		"longer by too much":     {[]tree.Record{until(60)}, until(91), true},
		"longer again":           {[]tree.Record{until(400)}, until(401), true},
		"whole only now":         {[]tree.Record{with(until(91), "parked-reason", "")}, until(91), true},
		"as it landed":           {[]tree.Record{until(400)}, until(400), false},
		"shorter than it landed": {[]tree.Record{until(400)}, until(399), false},
	} {
		w := entered(c.was, []tree.Record{c.now})
		w.on(12, ada, w.yes("F-a"))
		w.reviewed(ada, "APPROVED", w.Git.Head)
		if c.long {
			stopped(t, w, "park-too-long")
		} else {
			clean(t, w)
		}
		if t.Failed() {
			t.Fatal(name)
		}
	}
}

// TestNoOtherFieldWillDo: she said yes, but the entry names her for something else.
// regression: #2013
func TestNoOtherFieldWillDo(t *testing.T) {
	for name, c := range map[string]struct {
		kv           []any
		right, wrong string
	}{
		"resolved":    {[]any{"resolved", true}, "authorized-by", "parked-by"},
		"narrowed":    {[]any{"affects", []string{"x/01"}}, "authorized-by", "parked-by"},
		"emptied":     {[]any{"affects", []string{}}, "authorized-by", "parked-by"},
		"ack dropped": {[]any{"ack", ""}, "authorized-by", "parked-by"},
		"parked":      {[]any{"parked-until", "2027-01-20", "parked-reason", "later"}, "parked-by", "authorized-by"},
	} {
		for _, field := range []string{c.right, c.wrong} {
			w := entered([]tree.Record{open}, []tree.Record{with(with(open, c.kv...), field, "human:ada")})
			w.on(12, ada, w.yes("F-a"))
			if field == c.right {
				clean(t, w)
			} else {
				stopped(t, w, "needs-human")
			}
			if t.Failed() {
				t.Fatal(name, field)
			}
		}
	}
}

// TestEachNameAnswersForItself: two things that two people allowed need the word of both.
func TestEachNameAnswersForItself(t *testing.T) {
	bob := fact.Actor{Login: "bob-login", UID: 2, Kind: "human"}
	w := entered([]tree.Record{open}, []tree.Record{with(open, "ack", "", "authorized-by", "human:bob", "parked-until", "2027-01-20", "parked-by", "human:ada")})
	w.on(12, ada, w.yes("F-a"))
	stopped(t, w, "needs-human")
	w.on(12, bob, w.yes("F-a"))
	clean(t, w)

	other := entry("F-b", "docs/streams/findings/F-b.md", open.Fields)
	settled := []any{"resolved", true, "authorized-by", "human:ada"}
	w = entered([]tree.Record{open, other}, []tree.Record{with(open, settled...), with(other, settled...)})
	w.on(12, ada, w.yes("F-a"))
	stopped(t, w, "needs-human")
	w.on(12, ada, w.yes("F-b"))
	clean(t, w)
}

// TestWhatNeedsNobody: an entry on main is as it was judged, and only what loosens one is asked about.
func TestWhatNeedsNobody(t *testing.T) {
	settled := with(open, "resolved", true, "authorized-by", "human:ada", "parked-until", "2027-01-20", "parked-by", "human:ada", "parked-reason", "later")
	page := settled
	page.Path = "docs/streams/FINDINGS.md"
	for name, c := range map[string]struct{ was, now []tree.Record }{
		"it stands as it was":  {[]tree.Record{settled}, []tree.Record{settled}},
		"its words change":     {[]tree.Record{settled}, []tree.Record{with(settled, "title", "u", "effectiveness", "go test")}},
		"it leaves the page":   {[]tree.Record{page}, []tree.Record{settled}},
		"it is parked shorter": {[]tree.Record{settled}, []tree.Record{with(settled, "parked-until", "2027-01-10")}},
		"no longer parked":     {[]tree.Record{settled}, []tree.Record{with(settled, "parked-until", nil, "parked-by", nil)}},
		"it is reopened":       {[]tree.Record{settled}, []tree.Record{with(settled, "resolved", false)}},
		"a new one":            {nil, []tree.Record{open}},
		"another ack":          {[]tree.Record{open}, []tree.Record{with(open, "ack", "2026-12-22 x/02")}},
		"it affects more":      {[]tree.Record{open}, []tree.Record{with(open, "affects", []string{"x/01", "x/02", "x/03"})}},
	} {
		w := entered(c.was, c.now)
		if clean(t, w); t.Failed() || Claimed(w.Tree) {
			t.Fatal(name)
		}
	}
	w := entered(nil, []tree.Record{with(settled, "id", "F-a")})
	stopped(t, w, "needs-human") // a new one that comes with a name

	w = entered([]tree.Record{page}, []tree.Record{with(settled, "parked-until", "2027-02-20")})
	stopped(t, w, "needs-human")
}

// TestOtherRegistersAskThePersonTheyName, when the entry comes in or what they allowed changes.
func TestOtherRegistersAskThePersonTheyName(t *testing.T) {
	deploy := map[string]any{"kind": "deploy", "environment": "prod", "brief": "x/1", "authority": "human:ada", "rollback": "none-accepted", "rollback-approver": "human:bob"}
	drive := map[string]any{"declared-by": "human:ada", "state": "active", "expires": "2026-12-31", "items": []any{map[string]any{"stream": "x"}}}
	none := func(tree.Record) *tree.Record { return nil }
	same := func(r tree.Record) *tree.Record { return &r }
	but := func(kv ...any) func(tree.Record) *tree.Record {
		return func(r tree.Record) *tree.Record { r = with(r, kv...); return &r }
	}
	for name, c := range map[string]struct {
		drive  bool
		fields map[string]any
		was    func(tree.Record) *tree.Record
		asks   int
	}{
		"a deploy":                 {false, deploy, none, 2},
		"on main":                  {false, deploy, same, 0},
		"to another place":         {false, deploy, but("environment", "test"), 2},
		"its title changed":        {false, deploy, but("title", "u"), 0},
		"nobody accepted it":       {false, deploy, but("rollback-approver", ""), 1},
		"a deploy without a name":  {false, map[string]any{"kind": "deploy", "authority": "human:<name>"}, none, 1},
		"a drive":                  {true, drive, none, 1},
		"a drive on main":          {true, drive, same, 0},
		"a drive that runs longer": {true, drive, but("expires", "2026-12-20"), 1},
		"a drive made active":      {true, drive, but("state", "ended"), 1},
		"a drive that ended":       {true, with(entry("", "", drive), "state", "ended").Fields, but("state", "active"), 0},
	} {
		w := entered(nil, nil)
		r := entry("E-a", "docs/a", c.fields)
		of := func(t *tree.Tree) *[]tree.Record { return &t.Reg.Deploys }
		if c.drive {
			of = func(t *tree.Tree) *[]tree.Record { return &t.Reg.Drives }
		}
		*of(w.Tree) = []tree.Record{r}
		if was := c.was(r); was != nil {
			*of(w.Base) = []tree.Record{*was}
		}
		if got := claims(w.Tree); len(got) != c.asks {
			t.Fatalf("%s: asks %+v, want %d", name, got, c.asks)
		}
		if c.asks > 0 {
			stopped(t, w, "needs-human")
			w.on(12, ada, w.yes("E-a"))
			w.on(12, fact.Actor{Login: "bob-login", UID: 2, Kind: "human"}, w.yes("E-a"))
		}
		if clean(t, w); t.Failed() {
			t.Fatal(name)
		}
	}
}
