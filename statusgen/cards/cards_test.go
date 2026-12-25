package cards

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

var now = time.Date(2026, 11, 3, 9, 0, 0, 0, time.UTC)

const evidence = "\n## Verify\n| # | Command | Expect |\n|---|---|---|\n| 1 | `true` | exit 0 |\n\n## Evidence\n"

type fixture struct {
	*testing.T
	dir string
}

func (f fixture) write(p, text string) {
	f.Helper()
	p = filepath.Join(f.dir, p)
	if err := errors.Join(os.MkdirAll(filepath.Dir(p), 0o755), os.WriteFile(p, []byte(text), 0o644)); err != nil {
		f.Fatal(err)
	}
}

func run(result, verdict string) string {
	return "\n| # | Command | Result | Output | Date | Runner |\n|---|---|---|---|---|---|\n| 1 | `true` | " + result + " | exit 0 | 2026-11-02 | checker @ 0123456789ab |\n\n**VERIFY: " + verdict + "** done\n"
}

// board has one stream; each brief is status, extra frontmatter and the text after the Verify table.
func board(t *testing.T, briefs ...[3]string) fixture {
	f := fixture{t, t.TempDir()}
	table := "| # | Brief | Wave | Effort | Status | Verified | Reviewed |\n|---|---|---|---|---|---|---|\n"
	for i, b := range briefs {
		num := "0" + string(rune('1'+i))
		table += "| " + num + " | [T](./brief-" + num + "-x.md) | 1 | M | " + b[0] + " | — | — |\n"
		f.write("docs/streams/a/brief-"+num+"-x.md", "---\nschema: brief-v2\nbrief: c:self:a:"+num+"\ntitle: T "+num+"\nwhy: because\nwave: 1\neffort: M\ngate: human\ngate-why: money\ndepends: []\nunblocks: []\n"+
			"risk: {regulatory: no, customer: yes, irreversible: no, sensitive-data: no}\nissues: []\nauthored: 2026-11-01 by x\nsources:\n  - s\n"+b[1]+"---\n# x\n"+evidence+b[2])
	}
	f.write("docs/streams/graph-repos.yaml", "schema: graph-repos-v1\ncell: c\nrepos:\n  self: {cell: c, repo: o/n}\n")
	f.write("docs/streams/a/README.md", "---\nstream: a\nstatus: active\npriority: P1\nrepo: o/n\n---\n# a\n\n"+table)
	f.git("init", "-q", "-b", "main")
	f.git("add", "-A")
	f.git("commit", "-qm", "x")
	return f
}

func (f fixture) git(args ...string) {
	f.Helper()
	c := exec.Command("git", append([]string{"-C", f.dir, "-c", "user.name=w", "-c", "user.email=7+w@users.noreply." + "github.com"}, args...)...)
	c.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null")
	if out, err := c.CombinedOutput(); err != nil {
		f.Fatalf("git %v: %s", args, out)
	}
}

func (f fixture) load() *tree.Tree {
	f.Helper()
	t, err := tree.Load(context.Background(), tree.Options{Root: f.dir, Env: []string{}, Now: now, Base: "HEAD"})
	if err != nil {
		f.Fatal(err)
	}
	return t
}

func markers(cs []Card) (out []string) {
	for _, c := range cs {
		out = append(out, c.Marker)
	}
	return out
}

func TestWhoIsDue(t *testing.T) {
	f := board(t,
		[3]string{"verified", "", run("PASS", "PASS")},
		[3]string{"implemented", "", run("PASS", "PASS")},
		[3]string{"implemented", "", run("FAIL", "FAIL")},
		[3]string{"implemented", "decision-issue: 5\n", ""},
		[3]string{"todo", "", run("PASS", "PASS")},
		[3]string{"implemented", "", run("HELD", "PASS")},
		[3]string{"verified", "", run("HELD", "BLOCKED")},
		[3]string{"implemented", "", run("PASS", "PASS") + strings.ReplaceAll(run("FAIL", "FAIL"), "2026-11-02", "2026-11-03")},
	)
	tr := f.load()
	got := Plan(tr, Acceptance, "", trust)
	if want := []string{"<!-- verify-gate: a/01 -->", "<!-- verify-gate: a/02 -->"}; !slices.Equal(markers(got), want) {
		t.Fatalf("got %q", markers(got))
	}
	if n := len(Plan(tr, Decision, "", trust)); n != 6 {
		t.Errorf("%d decisions: a brief with its own decision issue, or not built yet, needs none", n)
	}
	b := tr.ByID["a/02"]
	if b.Gate = "model"; slices.Contains(markers(Plan(tr, Acceptance, "", trust)), "<!-- verify-gate: a/02 -->") {
		t.Error("a model gate asks nobody")
	}
}

func TestCard(t *testing.T) {
	f := board(t, [3]string{"implemented", "", run("PASS", "PASS") + "\nBuilt in [#9](https://github.com/o/n/pull/9).\n"})
	c := Plan(f.load(), Acceptance, "", trust)[0]
	if c.Brief != "c:self:a:01" || c.Title != "verify-gate: c:self:a:01 — T 01" || !slices.Equal(c.Labels, []string{"verify-gate"}) || !strings.HasPrefix(c.Body, c.Marker+"\n\n<!-- assay-card: {") {
		t.Errorf("%+v", c)
	}
	_, line, _ := strings.Cut(c.Body, "<!-- assay-card: ")
	line, _, _ = strings.Cut(line, " -->\n")
	var g Gate
	if err := json.Unmarshal([]byte(line), &g); err != nil || !reflect.DeepEqual(g, *c.Gate) || g.Brief != "c:self:a:01" || g.Local != "a/01" || g.Repository != "o/n" ||
		len(g.SourceRevision) != 40 || g.VerifyRevision != "0123456789ab" || g.Unavailable != "" {
		t.Errorf("%v %+v", err, g)
	}
	for _, want := range []string{"[o/n#9](https://github.com/o/n/pull/9)", "## T 01\n\n**Closing this card marks the work done.**", "**Risks: customer.**\n\n> money\n", "**The one check passed, on 2 Nov 2026.**\n\n<details>", "| 1 | pass | true: exit 0 |", "> | 1 | \\`true\\` | exit 0 |", "> **Why this work exists:** because", "`approve a/01 delivery`"} {
		if !strings.Contains(c.Body, want) {
			t.Errorf("the body lacks %q: %s", want, c.Body)
		}
	}
	raw, err := json.Marshal(Plan(f.load(), Acceptance, "", trust))
	again, err2 := json.Marshal(Plan(f.load(), Acceptance, "", trust))
	if errors.Join(err, err2) != nil || string(raw) != string(again) {
		t.Error("two runs differ")
	}
	var keys []map[string]any
	if json.Unmarshal(raw, &keys) != nil || keys[0]["card"] == nil || keys[0]["marker"] == nil || keys[0]["adjudicationRoute"] != nil {
		t.Errorf("keys: %s", raw)
	}

	f.write("docs/streams/a/brief-01-x.md", strings.Replace(read(t, f, "docs/streams/a/brief-01-x.md"), "because", "changed", 1))
	if g := Plan(f.load(), Acceptance, "", trust)[0].Gate; g.SourceRevision != "" || g.SourceURL != "" || g.Unavailable == "" {
		t.Errorf("an edit that is not committed has no source revision: %+v", g)
	}
}

func read(t *testing.T, f fixture, p string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(f.dir, p))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestOpenCardsAreRecognised(t *testing.T) {
	tr := board(t, [3]string{"verified", "", run("PASS", "PASS")}).load()
	for open, n := range map[string]int{
		"x <!-- verify-gate: a/01 --> y":        1, // known, but bound to nothing: it is replaced
		"<!-- verify-gate: c:self:a:01 -->":     1,
		"<!-- verify-gate: a/02 -->":            1,
		"<!-- needs-decision: a/01 -->":         1,
		"<!-- verify-gate: a/01":                1,
		"<!-- verify-gate: > a/01 --> a/01 -->": 1,
	} {
		if got := Plan(tr, Acceptance, open, trust); len(got) != n || got == nil {
			t.Errorf("%q: %d cards, want %d", open, len(got), n)
		}
	}
	if Plan(tr, Decision, "<!-- needs-decision: c:self:a:01 -->", trust)[:0] == nil || len(Plan(tr, Decision, "<!-- needs-decision: c:self:a:01 -->", trust)) != 0 {
		t.Error("an open decision is asked again")
	}
}

func TestNativeCard(t *testing.T) {
	f := board(t, [3]string{"todo", "", ""})
	p := "docs/streams/a/brief-01-x.md"
	front, _, _ := strings.Cut(read(t, f, p), "---\n# x")
	f.write(p, front+"checks:\n  - {id: \"1\", class: ci, run: \"true | cat\", expect: [{kind: exit, op: \"==\", value: \"0\"}]}\n---\n# x\n")
	record := func(e fact.Event) {
		t.Helper()
		e.V, e.Brief, e.Basis = 1, "a/01", fact.Recorded
		raw, err := json.Marshal(e)
		if err = errors.Join(err, e.Validate()); err != nil {
			t.Fatal(err)
		}
		f.write("docs/streams/a/records/01/"+e.FileName(), string(raw))
	}
	commit := strings.Repeat("ab", 20)
	check := fact.Check{ID: "1", Class: "ci", Run: "true | cat", Expect: []fact.Expect{{Kind: "exit", Op: "==", Value: "0"}}}
	by := fact.Actor{Login: "checker", UID: 7, Kind: "app"}
	record(fact.Event{Kind: fact.KDelivery, At: now.Add(-3 * time.Hour), By: by, Commit: commit, Delivery: &fact.Delivery{Repo: "o/n", PR: 9, Merge: commit, Author: by}})
	record(fact.Event{Kind: fact.KState, At: now.Add(-3 * time.Hour), By: by, State: &fact.StateChange{To: fact.Implemented, From: fact.Todo}})
	if got := Plan(f.load(), Acceptance, "", trust); len(got) != 0 {
		t.Errorf("nothing was run, so there is nothing to accept: %q", markers(got))
	}
	pass := func(hash string, at time.Time) fact.Event {
		return fact.Event{Kind: fact.KRun, At: at, By: by, Commit: commit, Run: &fact.Run{Verdict: fact.Pass, Checks: []fact.CheckResult{{ID: "1", Hash: hash, Result: fact.Pass}}}}
	}
	record(pass(fact.Digest("another check"), now.Add(-2*time.Hour)))
	if got := Plan(f.load(), Acceptance, "", trust); len(got) != 0 {
		t.Error("a pass of another check text is no pass of this one")
	}
	record(pass(check.Hash(), now.Add(-time.Hour)))
	got := Plan(f.load(), Acceptance, "", trust)
	if len(got) != 1 || !strings.Contains(got[0].Body, `true \| cat`) || !strings.Contains(got[0].Body, "| 1 | pass |") || got[0].Gate.VerifyRevision != commit {
		t.Errorf("%+v", got)
	}
	// Of two runs the card names the one that the gate counts, and none where it counts none.
	for _, c := range []Answer{{ID: "1", Code: Passed, At: now.Add(-2 * time.Hour), Commit: "older"}, {ID: "1", Code: "own-work", At: now, Commit: "newer"}} {
		want := map[bool]string{true: c.Commit}[c.Code == Passed]
		if got := Plan(f.load(), Acceptance, "", signs{trusting{func([]Answer) []Answer { return []Answer{c} }}}); len(got) != 1 || got[0].Gate.VerifyRevision != want {
			t.Errorf("%s: %+v, want %q", c.Code, got, want)
		}
	}
}

func TestLongCardsKeepWhatMatters(t *testing.T) {
	for name, open := range map[string]string{"a fence": "\n```\n", "a comment": "\n<!--\n", "a tag": "\n<details>\n<pre>\n", "emoji": "\n"} {
		fill := "x"
		if name == "emoji" {
			fill = "\U0001F600"
		}
		long := open + strings.Repeat(strings.Repeat(fill, 99)+"\n", 900)
		body := fit("HEAD\n", []string{fold("A", words(long)), "short\n", fold("B", words(long))}, "TAIL: only a human closes this.\n", "LINK")
		if n := size(body); n > bodyLimit || n < bodyLimit*9/10 {
			t.Errorf("%s: %d characters", name, n)
		}
		if !strings.HasPrefix(body, "HEAD\n") || !strings.HasSuffix(body, "TAIL: only a human closes this.\n") || !strings.Contains(body, "short\n") || strings.Count(body, "LINK") != 2 {
			t.Errorf("%s: a part that must stay is gone", name)
		}
		if strings.Contains(body, "```") || strings.Contains(body, "<!--") || strings.Contains(body, "<pre>") || strings.Count(body, "<details>") != 2 || strings.Count(body, "</details>") != 2 {
			t.Errorf("%s: the cut leaves it open and hides the text below", name)
		}
	}
	if s := title(strings.Repeat("é", 400)); len([]rune(s)) != 256 || !strings.HasSuffix(s, "…") {
		t.Error("a long title")
	}
}

func TestWatchdog(t *testing.T) {
	for age, exit := range map[time.Duration]int{time.Hour: Fresh, 48 * time.Hour: Fresh, 49 * time.Hour: Frozen} {
		p := Watchdog("/r", now.Add(-age), now)
		if p.Exit != exit || (len(p.Lines) == 1) != (exit == Frozen) {
			t.Errorf("%s: exit %d %q", age, p.Exit, p.Lines)
		}
	}
	if p := Watchdog("/r", time.Time{}, now); p.Exit != Blind || p.Errs == nil {
		t.Error("an unknown time is not a fresh board")
	}
	var got []map[string]any
	if err := json.Unmarshal([]byte(Watchdog("/r", now.Add(-72*time.Hour), now).Lines[0]), &got); err != nil || len(got) != 1 || len(got[0]) != 4 || got[0]["marker"] != "<!-- board-freeze -->" {
		t.Errorf("%v %v", err, got)
	}
}

func TestQueue(t *testing.T) {
	f := board(t, [3]string{"verified", "", run("PASS", "PASS")}, [3]string{"implemented", "", run("PASS", "PASS")}, [3]string{"todo", "", ""})
	if d := Queue(f.load(), trust, now, nil); d.State != "awaiting" || d.Awaiting != 2 || d.Verified != 1 || d.Implemented != 1 || d.AgesKnown || d.Oldest != "" {
		t.Errorf("without a log no age is known: %+v", d)
	}
	f.write("docs/streams/.history.jsonl", `{"ts":"2026-10-30T09:00:00Z","brief":"a/02","from":"todo","to":"implemented"}`+"\n"+`{"ts":"2026-11-02T10:00:00Z","brief":"a/01","from":"implemented","to":"verified"}`+"\n")
	d := Queue(f.load(), trust, now, nil)
	if !d.AgesKnown || d.Oldest != "4d" || d.rows[0].ID != "a/02" {
		t.Errorf("%+v", d)
	}
	if text := d.Text(now); !strings.HasPrefix(text, "<!-- signoff-digest -->\n") || strings.Index(text, "a:02") > strings.Index(text, "a:01") || !strings.Contains(text, "| 23h |") {
		t.Error(text)
	}
	raw, err := json.Marshal(d)
	if want := `{"date":"2026-11-03","state":"awaiting","awaiting_count":2,"wip_implemented":1,"wip_verified":1,"oldest_age":"4d","ages_known":true}`; err != nil || string(raw) != want {
		t.Errorf("%s", raw)
	}
	if d := Queue(nil, nil, now, errors.New("no")); d.State != "could-not-check" || !strings.Contains(d.Text(now), "UNKNOWN") {
		t.Errorf("a board that was not read is not a clear queue: %+v", d)
	}
	if d := Queue(board(t, [3]string{"todo", "", ""}).load(), trust, now, nil); d.State != "clear" {
		t.Errorf("%+v", d)
	}
}

func TestAHoldLetsNoCardCloseTheBrief(t *testing.T) {
	for _, status := range []string{"implemented", "verified"} {
		for hold, want := range map[string]int{"": 1, "holds:\n  - why: remarks are open\n": 0, "holds: soon\n": 0, "holds: [7]\n": 0, "holds: []\n": 1} {
			f := board(t, [3]string{status, hold, run("PASS", "PASS")})
			tr, err := tree.Load(context.Background(), tree.Options{Root: f.dir, Now: now})
			if err != nil {
				t.Fatal(err)
			}
			if got := Plan(tr, Acceptance, "", trust); len(got) != want {
				t.Errorf("%s with %q: %d cards, want %d", status, hold, len(got), want)
			}
		}
	}
}
