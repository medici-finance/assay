package intake

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

const (
	signedAt = "https://github.com/o/n/issues/1#issuecomment-5"
	armed7   = "## R-7 — scan\n**Sign-off:** " + signedAt + "\n"
)

// laneOf runs the unattended scan with a good sign-off for R-7, after change had its way with it.
func laneOf(t *testing.T, page string, change func(*tree.Tree, *Ask), is ...*tree.Issue) tree.Plan {
	t.Helper()
	tr := board(t, files{rulings: page, "docs/streams/issue-loop/README.md": readmeText})
	a := Ask{Unattended: true, SignOff: &SignOff{By: boss, Body: "R-7 accepted"}, Repos: map[string]*tree.Forge{"o/n": forge(is...)}}
	if change != nil {
		change(tr, &a)
	}
	p, _ := Scan(tr, a)
	return p
}

// Each lane is armed by the sign-off of its own ruling, and only by the account that may sign.
// regression: #9769
func TestLaneSignOffIsItsOwn(t *testing.T) {
	empty7 := "## R-6 — verdicts\n**Sign-off:** " + signedAt + "\n## R-7 — scan\n**Sign-off:**\n"
	empty6 := "## R-6 — verdicts\n**Sign-off:**\n" + armed7
	both := "The comment names R-6 and R-7."
	for name, c := range map[string]struct {
		rule, page string
		by         fact.Actor
		why        string // no reason: it is armed
	}{
		"R-7, signed":                     {"R-7", armed7, boss, ""},
		"R-7 is empty, R-6 is not":        {"R-7", empty7, boss, "R-7 has no sign-off link"},
		"R-6 is empty, R-7 is not":        {"R-6", empty6, boss, "R-6 has no sign-off link"},
		"R-6, signed":                     {"R-6", empty7, boss, ""},
		"R-7, the id under another login": {"R-7", armed7, fact.Actor{Login: "other", UID: 1, Kind: "human"}, "an account that may not sign"},
		"R-6, the id under another login": {"R-6", empty7, fact.Actor{Login: "other", UID: 1, Kind: "human"}, "an account that may not sign"},
		"R-6, signed by an app":           {"R-6", empty7, verifier, "not by a person"},
		"R-6, signed by somebody else":    {"R-6", empty7, writer, "an account that may not sign"},
	} {
		var p tree.Plan
		if c.rule == "R-7" {
			p = laneOf(t, c.page, func(_ *tree.Tree, a *Ask) { a.SignOff = &SignOff{By: c.by, Body: both} }, issue(7, writer))
		} else {
			p, _ = Transcribe(board(t, files{rulings: c.page}), Verdicts{SignOff: &SignOff{By: c.by, Body: both}, Home: forge()})
		}
		if c.why == "" {
			if p.Exit != OK || !strings.Contains(p.Lines[0], "armed: "+c.rule) {
				t.Errorf("%s: exit %d %q", name, p.Exit, p.Lines)
			}
			continue
		}
		if p.Exit != OK || len(p.Files)+len(p.Events) != 0 || len(p.Lines) != 1 || !strings.Contains(p.Lines[0], "INERT — ") || !strings.Contains(p.Lines[0], c.why) {
			t.Errorf("%s: exit %d %q, want it inert since %q", name, p.Exit, p.Lines, c.why)
		}
	}
	for url, want := range map[string][2]string{signedAt: {"o/n", "5"}, "https://github.com/a/b.c/pull/33#issuecomment-987": {"a/b.c", "987"}} {
		if repo, id, ok := CommentOf(url); !ok || repo != want[0] || id != want[1] {
			t.Errorf("%s reads as %q %q %v", url, repo, id, ok)
		}
	}
}

// Who may file work while nobody watches, and what the lane says of everybody else.
// regression: #9769
func TestLaneAuthors(t *testing.T) {
	nobody := func(tr *tree.Tree, _ *Ask) { tr.Config.Authors = nil }
	for name, c := range map[string]struct {
		by     fact.Actor
		change func(*tree.Tree, *Ask)
		on     bool
	}{
		"boss":                          {boss, nil, true},
		"an app without its [bot]":      {fact.Actor{Login: "worker", UID: 4, Kind: "app"}, nil, false},
		"no authors are named: boss":    {boss, nobody, true},
		"no authors are named: an app":  {worker, nobody, true},
		"no authors are named: writer":  {writer, nobody, false},
		"no authors are named: trusted": {reader, nobody, false},
	} {
		p := laneOf(t, armed7, c.change, issue(7, c.by))
		skipped := slices.ContainsFunc(p.Lines, func(l string) bool {
			return strings.HasPrefix(l, "transcribe-scan: SKIP o/n#7 — clause-1 (trust): ")
		})
		if on := p.Files[file7] != nil; p.Exit != OK || on != c.on || skipped == c.on {
			t.Errorf("%s: exit %d, on the board %v\n%q", name, p.Exit, on, p.Lines)
		}
	}
	p := laneOf(t, armed7, func(tr *tree.Tree, _ *Ask) { tr.Config = &tree.Config{} }, issue(7, writer))
	if text := strings.Join(append(p.Lines, p.Errs...), "\n"); p.Exit != Refused || p.Files != nil || !strings.Contains(text, "--transcribe-scan REFUSED: the trust roster is not configured") {
		t.Errorf("no roster: exit %d %q", p.Exit, text)
	}
}

// The lane writes what a person's scan writes, a dry run tells of all of it, and a run as large as the limit is no flood.
// regression: #9769
func TestLaneWritesAsAttended(t *testing.T) {
	plain, risky := issue(7, writer, "bug", "area: x"), issue(8, worker, "risk:high")
	lane := laneOf(t, armed7, nil, plain, risky)
	by, _ := scanOf(t, files{}, plain, risky)
	if len(lane.Files) != 2 || len(by.Files) != 2 {
		t.Fatalf("%d and %d files\n%q", len(lane.Files), len(by.Files), lane.Lines)
	}
	for f, raw := range by.Files {
		if string(lane.Files[f]) != string(raw) {
			t.Errorf("%s:\n%s\nand by the lane\n%s", f, raw, lane.Files[f])
		}
	}
	dry := laneOf(t, armed7, func(_ *tree.Tree, a *Ask) { a.DryRun = true }, plain, risky)
	for _, l := range []string{"transcribe-scan: CREATE " + file7 + "  (o/n#7, gate:model)", "transcribe-scan: CREATE docs/streams/issue-loop/issue-8.md  (o/n#8, gate:human)"} {
		if !slices.Contains(dry.Lines, l) {
			t.Errorf("the dry run does not say %q: %q", l, dry.Lines)
		}
	}
	if strings.Contains(strings.Join(dry.Lines, "\n"), "created ") {
		t.Errorf("a dry run says that it wrote: %q", dry.Lines)
	}
	var many []*tree.Issue
	for n := range flood {
		many = append(many, issue(n+1, writer))
	}
	if p := laneOf(t, armed7, nil, many...); p.Exit != OK || len(p.Files) != flood {
		t.Errorf("as many as the limit: exit %d, %d files", p.Exit, len(p.Files))
	}
}

// What a signature says of its role, and a key that is only white space.
// regression: #9769
func TestVerdictRoleAndKey(t *testing.T) {
	key, pub := newKey(t)
	tr := board(t, briefs("no", "true"))
	body := signed(t, key, "verifier", message(row(2)))
	for name, c := range map[string]struct {
		body, why string // no reason: it counts
		key       []byte
	}{
		"the verifier's":   {body, "", pub},
		"no role declared": {strings.Replace(body, "role=verifier ", "", 1), "", pub},
		"a role nobody has": {strings.Replace(body, "role=verifier ", "role=reviewer ", 1),
			`declares role "reviewer"`, pub},
		"a blank key": {body, "ASSAY_VERIFIER_PUBKEY is not set", []byte(" \n\t\n")},
	} {
		i := issue(9, verifier)
		i.Body = c.body
		p, _ := Transcribe(tr, Verdicts{Home: forge(i), SignOff: &SignOff{By: boss, Body: "R-6 signed"}, Key: c.key, Trees: map[string]*tree.Tree{head: tr}})
		text := strings.Join(p.Lines, "\n")
		if c.why == "" {
			if len(p.Events) != 1 {
				t.Errorf("%s: %q", name, text)
			}
		} else if len(p.Events) != 0 || !strings.Contains(text, "REFUSE o/n#9 — clause-2 (signature)") || !strings.Contains(text, c.why) {
			t.Errorf("%s: %d records, %q", name, len(p.Events), text)
		}
	}
}

// After the write the record must stand as it was planned, under its own brief.
// regression: #9769
func TestRecordedOrRefused(t *testing.T) {
	key, pub := newKey(t)
	tr := board(t, briefs("no", "true"))
	i := issue(9, verifier)
	i.Body = signed(t, key, "verifier", message(row(2)))
	p, _ := Transcribe(tr, Verdicts{Home: forge(i), SignOff: &SignOff{By: boss, Body: "R-6 signed"}, Key: pub, Trees: map[string]*tree.Tree{head: tr}})
	if len(p.Events) != 1 {
		t.Fatalf("%q", p.Lines)
	}
	e := p.Events[0]
	with := func(change func(files, *fact.Event)) *tree.Tree {
		fs, x := briefs("no", "true"), e
		run := *e.Run
		run.Checks = slices.Clone(run.Checks)
		x.Run = &run
		if change != nil {
			change(fs, &x)
		}
		raw, err := json.Marshal(x)
		if err != nil {
			t.Fatal(err)
		}
		fs[recordPath(x)] = string(raw)
		return board(t, fs)
	}
	if err := Recorded(with(nil), p); err != nil {
		t.Fatal(err)
	}
	for name, after := range map[string]*tree.Tree{
		"another result": with(func(_ files, x *fact.Event) { x.Run.Checks[0].Result, x.Run.Verdict = fact.Fail, fact.Fail }),
		"another commit": with(func(_ files, x *fact.Event) { x.Commit = strings.Repeat("cd", 20) }),
		"under another brief": with(func(fs files, x *fact.Event) {
			fs["docs/streams/a/brief-02-y.md"] = strings.Replace(fs[path1], "c:self:a:01", "c:self:a:02", 1)
			x.Brief = "a/02"
		}),
		"the brief is gone": with(func(fs files, _ *fact.Event) { delete(fs, path1) }),
		"an empty board":    board(t, files{}),
	} {
		if err := Recorded(after, p); err == nil || !strings.Contains(err.Error(), "is not on the board after the write") {
			t.Errorf("%s, and it is confirmed: %v", name, err)
		}
	}
}
