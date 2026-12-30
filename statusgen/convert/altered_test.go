package convert_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/convert"
	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/gate"
)

func TestChecksThatChangedAfterTheWork(t *testing.T) {
	for name, c := range map[string]struct {
		person   bool // the brief asks for one
		changed  bool
		approved bool
	}{
		"it asks for nobody":   {false, true, true},
		"it asks for a person": {true, true, false},
		"never changed":        {false, false, false},
	} {
		t.Run(name, func(t *testing.T) {
			root := worked(t, c.person, c.changed, "the work (#8)\n\nBrief: demo/01")
			rep, err := convert.Run(context.Background(), root, convert.Options{})
			if err != nil {
				t.Fatal(err)
			}
			b := load(t, root).ByID["demo/01"]
			marked := slices.ContainsFunc(b.Events, func(e fact.Event) bool {
				return e.Kind == fact.KApproval && e.Basis == fact.Imported && e.Note == fact.ChecksDigest(b.Checks) && e.Approval.Scope == "check-change" && e.Approval.Verdict == fact.Pass
			})
			i := slices.IndexFunc(rep.Altered, func(a convert.Altered) bool { return a.Brief == "demo/01" })
			if marked != c.approved || (i >= 0) != c.changed || i >= 0 && (rep.Altered[i].Approved != c.approved || (rep.Altered[i].Line == gate.ApproveChecks(b)) == c.approved) {
				t.Errorf("marked %v; %s; report %+v", marked, b.State.Status, rep.Altered)
			}
		})
	}
}

// worked is a repository whose brief demo/01 was delivered, and its checks changed after that.
func worked(t *testing.T, person, changed bool, message string) string {
	const file = "docs/streams/demo/brief-01-a.md"
	root := demo(t, "\n")
	at := time.Now()
	save := func(path, text, title string) {
		at = at.Add(time.Minute) // each landing has a time of its own
		for _, of := range []string{"GIT_AUTHOR_DATE", "GIT_COMMITTER_DATE"} {
			t.Setenv(of, at.Format(time.RFC3339))
		}
		path = filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		run(t, root, "git", "add", "-A")
		run(t, root, "git", "-c", "user.name=w", "-c", "user.email=w@example.com", "-c", "commit.gpgsign=false", "commit", "-qm", title)
	}
	raw, err := os.ReadFile(filepath.Join(root, file))
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	if person {
		text = strings.Replace(text, "gate: model", "gate: human", 1)
	}
	save("notes.txt", "x\n", "notes")
	save(file, text+"\n", "edit")
	save("code.go", "package x\n", message)
	if changed {
		save(file, strings.ReplaceAll(text, demoCommand, demoCommand+" -v"), "mend the check")
	}
	return root
}

func TestComparedChecks(t *testing.T) {
	root := worked(t, true, true, "the work (#8)\n\nBrief: demo/01")
	run(t, root, "git", "remote", "add", "origin", "https://github.com/o/n.git")
	now := load(t, root).ByID["demo/01"]
	c := now.Checks[0]
	before := c
	before.Run = strings.TrimSuffix(c.Run, " -v")
	fits := convert.Compared{Repo: "n", Brief: "demo/01", Revision: now.Revision, Check: c.ID, Before: before.Asked(), Today: c.Asked(), After: c.Asked()}
	file := filepath.Join(t.TempDir(), "list.json")
	if err := os.WriteFile(file, []byte(`[{"brief":"demo/01","id":"F1","do":"add","class":"model","text":"Is it there?"}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	added, err := convert.ReadChecks(file)
	if err != nil {
		t.Fatal(err)
	}
	for name, x := range map[string]struct {
		do    func(e *convert.Compared)
		twice bool
		own   string
		stops bool
	}{
		"another version":           {do: func(e *convert.Compared) { e.Revision++ }, stops: true},
		"another check before":      {do: func(e *convert.Compared) { e.Before = "" }, stops: true},
		"another check today":       {do: func(e *convert.Compared) { e.Today = e.Before }, stops: true},
		"a check it has not":        {do: func(e *convert.Compared) { e.Check = "99" }, stops: true},
		"a brief without change":    {do: func(e *convert.Compared) { e.Brief = "demo/02" }, stops: true},
		"no such brief":             {do: func(e *convert.Compared) { e.Brief = "demo/77" }, stops: true},
		"twice":                     {twice: true, stops: true},
		"another check after":       {do: func(e *convert.Compared) { e.After = e.Before }, stops: true},
		"gone, and never there":     {do: func(e *convert.Compared) { e.Check, e.Before, e.Today, e.After = "99", "", "", "" }, stops: true},
		"an answer":                 {do: func(e *convert.Compared) { e.Answer, e.Do = 4, "accept" }},
		"an answer with a note":     {do: func(e *convert.Compared) { e.Answer, e.Do, e.Note = 4, "accept", "One thing NOTED." }},
		"no answer, but a note":     {do: func(e *convert.Compared) { e.Note = "It asks the SAME." }},
		"with one that a list adds": {do: func(e *convert.Compared) { e.Answer, e.Do, e.With = 4, "add", []string{"demo/01 check F1"} }},
		"with itself":               {do: func(e *convert.Compared) { e.Answer, e.Do, e.With = 4, "add", []string{"demo/01 check " + e.Check} }, stops: true},
		"with one that was there":   {do: func(e *convert.Compared) { e.Answer, e.Do, e.With = 4, "restore", []string{"demo/02 check 1"} }, stops: true},
		"which nobody brought":      {do: func(e *convert.Compared) { e.Answer, e.Do, e.With = 4, "add", []string{"demo/01 check 9"} }, stops: true},
		"which nobody names":        {do: func(e *convert.Compared) { e.Answer, e.Do = 4, "restore" }, stops: true},
		"with a reader for nothing": {do: func(e *convert.Compared) { e.Reader = "agent two" }, stops: true},
		"the owner's, and unread":   {own: "demo/01", stops: true},
		"of the owner's work":       {do: func(e *convert.Compared) { e.Reader = "agent two" }, own: "demo/01"},
		"easier, and only read":     {do: func(e *convert.Compared) { e.Answer, e.Do, e.Reader = 4, "accept", "agent two" }, own: "demo/01", stops: true},
		"with no answer":            {do: func(e *convert.Compared) { e.Do = "accept" }, stops: true},
		"of another repository":     {do: func(e *convert.Compared) { e.Repo = "other" }},
		"it fits":                   {},
	} {
		e := fits
		if x.do != nil {
			x.do(&e)
		}
		list := []convert.Compared{e}
		if x.twice {
			list = append(list, e)
		}
		rep, err := convert.Run(context.Background(), root, convert.Options{Dry: true, Compared: list, Checks: added, Own: []string{x.own}})
		if (err != nil) != x.stops {
			t.Errorf("%s: %v", name, err)
		} else if err == nil && (len(rep.Accepted) == 1) != !strings.HasPrefix(name, "of another") {
			t.Errorf("%s: %v", name, rep.Accepted)
		} else if err == nil && !strings.Contains(rep.String(), e.Note) {
			t.Errorf("%s: the report leaves the note out", name)
		} else if err == nil && (e.Note != "" && e.Answer == 0) != strings.Contains(rep.String(), "one reader called them easier") {
			t.Errorf("%s: it stands under the wrong heading", name)
		}
	}

	// A list makes another check of it: the approval is of what is written then, which has to be on the list.
	made := c
	made.Run, made.Class, made.Expect = "go test ./a", "host", []fact.Expect{{Kind: "exit", Op: "==", Value: "0"}}
	fits.After = made.Asked()
	file = filepath.Join(t.TempDir(), "compared.json")
	raw, err := json.Marshal([]convert.Compared{fits})
	if err == nil {
		err = os.WriteFile(file, raw, 0o644)
	}
	if err != nil {
		t.Fatal(err)
	}
	list, err := convert.ReadCompared(file)
	if err != nil {
		t.Fatal(err)
	}
	rep, err := convert.Run(context.Background(), root, convert.Options{Compared: list, Checks: []convert.Rewrite{{Brief: "demo/01", ID: c.ID, Src: "| 1 | `" + strings.ReplaceAll(c.Run, "|", `\|`) + "` | exit 0; output is `3` or more | check:ci |", Do: "command", Class: "host", Run: "go test ./a", Expect: []fact.Expect{{Kind: "exit", Op: "==", Value: "0"}}, Why: "it proved nothing"}}})
	if err != nil {
		t.Fatal(err)
	}
	b := load(t, root).ByID["demo/01"]
	var got []map[string]string
	for _, e := range b.Events {
		if e.Kind == fact.KApproval {
			got = append(got, e.Approval.Compared.Checks)
			if !strings.HasPrefix(e.Approval.Compared.List, "compared.json sha256:") || e.Note != "" {
				t.Errorf("%+v", e)
			}
		}
	}
	if len(got) != 1 || len(got[0]) != 1 || got[0][c.ID] != b.Checks[0].Asked() || b.Checks[0].Asked() == c.Asked() {
		t.Errorf("approved %v; the check is %+v; not applied %v", got, b.Checks[0], rep.Left)
	}
}

func TestListedDeliveries(t *testing.T) {
	root := worked(t, true, true, "some work")
	run(t, root, "git", "remote", "add", "origin", "https://github.com/o/n.git")
	tr := load(t, root)
	work := tr.Git.Chain()[1]
	for name, x := range map[string]struct {
		do    func(d *convert.Delivered)
		found bool // the change of the check after it
		stops bool
	}{
		"here":             {found: true},
		"in another place": {do: func(d *convert.Delivered) { d.Delivery.Repo, d.Delivery.Merge = "o/far", strings.Repeat("a", 40) }, found: true},
		"there, and later": {do: func(d *convert.Delivered) {
			d.Delivery.Repo, d.Delivery.Merge, d.At = "o/far", strings.Repeat("a", 40), d.At.Add(time.Hour)
		}},
		"of another board":    {do: func(d *convert.Delivered) { d.Repo = "far" }},
		"not a landing":       {do: func(d *convert.Delivered) { d.Delivery.Merge = strings.Repeat("a", 40) }, stops: true},
		"half a hash":         {do: func(d *convert.Delivered) { d.Delivery.Merge = d.Delivery.Merge[:12] }, stops: true},
		"without evidence":    {do: func(d *convert.Delivered) { d.Evidence = "" }, stops: true},
		"by nobody":           {do: func(d *convert.Delivered) { d.Delivery.Author.UID = 0 }, stops: true},
		"of no brief":         {do: func(d *convert.Delivered) { d.Brief = "demo/77" }, stops: true},
		"of one not finished": {do: func(d *convert.Delivered) { d.Brief = "demo/02" }, stops: true},
	} {
		d := convert.Delivered{Repo: "n", Brief: "demo/01", At: work.At.Add(-time.Second), Evidence: "its text names the brief",
			Delivery: fact.Delivery{Repo: "o/n", PR: 8, Merge: work.Hash, Author: fact.Actor{Login: "w", UID: 5}}}
		if x.do != nil {
			x.do(&d)
		}
		rep, err := convert.Run(context.Background(), root, convert.Options{Dry: true, Delivered: []convert.Delivered{d}})
		if (err != nil) != x.stops {
			t.Errorf("%s: %v", name, err)
			continue
		} else if err != nil {
			continue
		}
		i := slices.IndexFunc(rep.Altered, func(a convert.Altered) bool { return a.Brief == "demo/01" })
		if found := i >= 0 && rep.Altered[i].Why == "" && rep.Altered[i].Since > 0; found != x.found {
			t.Errorf("%s: %+v", name, rep.Altered)
		}
	}
}

// Where no delivery is on record a comment settles nothing, so the report asks nobody for one.
func TestNobodyIsAskedToApproveWithoutADelivery(t *testing.T) {
	for work, lost := range map[string]bool{"some work": true, "the work (#8)\n\nBrief: demo/01": false} {
		rep, err := convert.Run(context.Background(), worked(t, true, true, work), convert.Options{Dry: true})
		if err != nil {
			t.Fatal(err)
		}
		i := slices.IndexFunc(rep.Altered, func(a convert.Altered) bool { return a.Brief == "demo/01" })
		if i < 0 || rep.Altered[i].Lost != lost || strings.Contains(rep.String(), "approve demo/01") == lost {
			t.Errorf("%q: %+v", work, rep.Altered)
		}
	}
}

func TestADeliveryNeedsAReader(t *testing.T) {
	dir := t.TempDir()
	file := func(name, text string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	const entry = `{"repo":"n","brief":"demo/01","at":"2030-01-01T10:00:00Z","delivery":{"repo":"o/n","pr":8,"merge":"abc","author":{}},"evidence":"x"}`
	list := file("list.json", "["+entry+"]")
	for said, ok := range map[string]bool{
		`[{"repo":"n","brief":"demo/01","merge":"abc","verdict":"ok","entry":` + entry + `}]`:                                     true,
		`[{"repo":"n","brief":"demo/01","merge":"abc","verdict":"ok"}]`:                                                           false,
		`[{"repo":"n","brief":"demo/01","merge":"abc","verdict":"ok","entry":` + strings.Replace(entry, "2030", "2031", 1) + `}]`: false,
		`[{"repo":"n","brief":"demo/01","merge":"abc","verdict":"no"}]`:                                                           false,
		`[{"repo":"n","brief":"demo/01","merge":"abd","verdict":"ok"}]`:                                                           false,
		`[]`: false,
	} {
		if out, err := convert.ReadDelivered(list + "=" + file("review.json", said)); (err == nil) != ok || ok && len(out) != 1 {
			t.Errorf("%s: %v %v", said, out, err)
		}
	}
	if _, err := convert.ReadDelivered(list); err == nil {
		t.Error("no review")
	}
}

func TestWhoPushed(t *testing.T) {
	const page = "docs/streams/demo/records/01/import.jsonl"
	pusher := fact.Actor{Login: "wrk[bot]", UID: 7, Kind: "app"}
	for name, c := range map[string]struct {
		message string
		do      func(l []fact.Pushed) []fact.Pushed
		before  bool
		stops   bool
	}{
		"of a listed delivery":     {message: "some work"},
		"of one on record":         {message: "the work (#8)\n\nBrief: demo/01"},
		"of one that was squashed": {message: "some work", do: func(l []fact.Pushed) []fact.Pushed { l[0].Commit = strings.Repeat("a", 40); return l }},
		"of a commit before it":    {message: "some work", before: true, stops: true},
		"half a hash":              {message: "some work", do: func(l []fact.Pushed) []fact.Pushed { l[0].Commit = l[0].Commit[:12]; return l }, stops: true},
		"said twice":               {message: "some work", do: func(l []fact.Pushed) []fact.Pushed { return append(l, l[0]) }, stops: true},
		"by nobody":                {message: "some work", do: func(l []fact.Pushed) []fact.Pushed { l[0].By.UID = 0; return l }, stops: true},
		"by a number below zero":   {message: "some work", do: func(l []fact.Pushed) []fact.Pushed { l[0].By.UID = -1; return l }, stops: true},
		"that nobody looked at":    {message: "some work", do: func(l []fact.Pushed) []fact.Pushed { l[0].Seen = " "; return l }, stops: true},
	} {
		root := worked(t, true, true, c.message)
		run(t, root, "git", "remote", "add", "origin", "https://github.com/o/n.git")
		work := load(t, root).Git.Chain()[1]
		list := []fact.Pushed{{Commit: work.Hash, By: pusher, Seen: "it is the work of the bot"}}
		if c.do != nil {
			list = c.do(list)
		}
		if c.before {
			list[0].Commit = work.Parents[0]
		}
		d := convert.Delivered{Repo: "n", Brief: "demo/01", At: work.At, Evidence: "the push record of the forge",
			Delivery: fact.Delivery{Repo: "o/n", PR: 8, Merge: work.Hash, Author: pusher, Pushed: list}}
		_, err := convert.Run(context.Background(), root, convert.Options{Delivered: []convert.Delivered{d}})
		if (err != nil) != c.stops {
			t.Errorf("%s: %v", name, err)
		}
		if c.stops {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(root, page))
		if err != nil || strings.Count(string(raw), `"pushed":[{"commit":"`+list[0].Commit) != 1 || strings.Count(string(raw), `"kind":"delivery"`) != 1 {
			t.Errorf("%s: %v\n%s", name, err, raw)
		}
	}
}

// Two entries for one delivery, or one that says something else than the record.
func TestWhatIsOnRecordStays(t *testing.T) {
	bot, ann := fact.Actor{Login: "wrk[bot]", UID: 7, Kind: "app"}, fact.Actor{Login: "ann", UID: 8}
	for name, c := range map[string]struct {
		message string
		list    func(d convert.Delivered) []convert.Delivered
	}{
		"another pusher": {"some work", func(d convert.Delivered) []convert.Delivered {
			o := d
			o.Delivery.Pushed = []fact.Pushed{{Commit: d.Delivery.Merge, By: ann, Seen: "hers"}}
			return []convert.Delivered{d, o}
		}},
		"another author": {"some work", func(d convert.Delivered) []convert.Delivered {
			o := d
			d.Delivery.Pushed, o.Delivery.Author = nil, ann
			return []convert.Delivered{d, o}
		}},
		"a merge elsewhere in capitals": {"some work", func(d convert.Delivered) []convert.Delivered {
			d.Delivery.Pushed, d.Delivery.Repo, d.Delivery.Merge = nil, "o/far", strings.Repeat("A", 40)
			return []convert.Delivered{d}
		}},
	} {
		root := worked(t, true, true, c.message)
		run(t, root, "git", "remote", "add", "origin", "https://github.com/o/n.git")
		work := load(t, root).Git.Chain()[1]
		d := convert.Delivered{Repo: "n", Brief: "demo/01", At: work.At, Evidence: "read", Delivery: fact.Delivery{Repo: "o/n", PR: 8, Merge: work.Hash, Author: bot,
			Pushed: []fact.Pushed{{Commit: work.Hash, By: bot, Seen: "it is the work of the bot"}}}}
		if rep, err := convert.Run(context.Background(), root, convert.Options{Dry: true, Delivered: c.list(d)}); err == nil {
			t.Errorf("%s goes through: %q", name, rep.Delivered)
		}
	}
}
