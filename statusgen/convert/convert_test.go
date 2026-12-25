package convert_test

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/convert"
	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/gate"
	"github.com/medici-finance/assay/statusgen/rules"
	"github.com/medici-finance/assay/statusgen/tree"
)

// noreply is the forge's commit address of the account with this id and login.
func noreply(id int, login string) string {
	return fmt.Sprintf("%d+%s@users.noreply.github.com", id, login)
}

func load(t *testing.T, root string) *tree.Tree {
	t.Helper()
	start := time.Now()
	tr, err := tree.Load(context.Background(), tree.Options{Root: root, Now: time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("loaded in %v", time.Since(start))
	return tr
}

func run(t *testing.T, dir, name string, args ...string) string {
	t.Helper()
	c := exec.Command(name, args...)
	c.Dir = dir
	out, err := c.CombinedOutput()
	if err != nil {
		t.Fatalf("%s %v: %v\n%s", name, args, err, out)
	}
	return string(out)
}

// undeclare takes back what the conversion adds to a check.
func undeclare(b *tree.Brief) {
	was := map[string]string{}
	for i := range b.Checks {
		c := &b.Checks[i]
		now := c.Hash()
		c.Repos, c.In, c.Needs = nil, "", nil
		was[now] = c.Hash()
	}
	for _, e := range b.Events {
		if e.Kind == fact.KRun {
			for j := range e.Run.Checks {
				if h := was[e.Run.Checks[j].Hash]; h != "" {
					e.Run.Checks[j].Hash = h
				}
			}
		}
	}
}

// same compares everything a rule, gate or board may read of a brief before and after.
func same(t *testing.T, a, b *tree.Brief) {
	x, xh := a.State.Covered(a.Checks)
	y, yh := b.State.Covered(b.Checks)
	undeclare(b)
	if !reflect.DeepEqual(a.Checks, b.Checks) && len(a.Checks)+len(b.Checks) > 0 {
		t.Errorf("%s: checks differ", a.ID)
	}
	real := slices.DeleteFunc(slices.Clone(b.Events), func(e fact.Event) bool { return e.Kind == fact.KNote })
	if len(real) != len(a.Events) {
		t.Errorf("%s: %d events, was %d", a.ID, len(real), len(a.Events))
	}
	for i := range min(len(real), len(a.Events)) {
		if x, y := fact.Digest(a.Events[i]), fact.Digest(real[i]); x != y {
			t.Errorf("%s: event %d (%s) differs", a.ID, i, real[i].Kind)
		}
	}
	if a.State.Status != b.State.Status || x != y || !slices.Equal(xh, yh) {
		t.Errorf("%s: state %s/%s, was %s/%s", a.ID, b.State.Status, y, a.State.Status, x)
	}
	p, q := *a, *b
	for _, c := range []*tree.Brief{&p, &q} {
		c.Checks, c.Events, c.State, c.Legacy, c.BodyHash, c.Meta, c.Stream = nil, nil, fact.State{}, nil, "", nil, nil
	}
	if !reflect.DeepEqual(p, q) {
		t.Errorf("%s: fields differ\n%+v\n%+v", a.ID, p, q)
	}
}

func roundTrip(t *testing.T, root string) {
	before := load(t, root)
	start := time.Now()
	if _, err := convert.Run(context.Background(), root, convert.Options{}); err != nil {
		t.Fatal(err)
	}
	t.Logf("converted in %v", time.Since(start))
	after := load(t, root)
	if len(before.ByID) != len(after.ByID) {
		t.Errorf("%d briefs, was %d", len(after.ByID), len(before.ByID))
	}
	for id, a := range before.ByID {
		if b := after.ByID[id]; b != nil {
			same(t, a, b)
		} else {
			t.Errorf("%s is gone", id)
		}
	}
	for _, g := range after.Gaps {
		if g.Blocks {
			t.Errorf("gap %s: %s", g.Path, g.Why)
		}
	}
	run(t, root, "git", "add", "-A")
	first := run(t, root, "git", "write-tree")
	if _, err := convert.Run(context.Background(), root, convert.Options{}); err != nil {
		t.Fatal(err)
	}
	run(t, root, "git", "add", "-A")
	if again := run(t, root, "git", "write-tree"); again != first {
		t.Error("a second conversion changed something")
	}
}

// TestCorpusRoundTrip converts a copy of the repository STATUSGEN_CORPUS names, under
// STATUSGEN_CORPUS_COPY.
func TestCorpusRoundTrip(t *testing.T) {
	root, at := os.Getenv("STATUSGEN_CORPUS"), os.Getenv("STATUSGEN_CORPUS_COPY")
	if root == "" || at == "" {
		t.Skip("STATUSGEN_CORPUS and STATUSGEN_CORPUS_COPY name no repository and place for a copy")
	}
	dir := filepath.Join(at, "copy-"+filepath.Base(root))
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	run(t, at, "cp", "-r", "--reflink=auto", root, dir)
	roundTrip(t, dir)
}

const briefText = `---
schema: brief-v2
brief: demo/01
gate: model
---
# Brief

## Context
files: ` + "`a/b.go`, `a/{c,d}.go` (new)" + `

## Verify

Prose before.

| # | Command | Expect | Class |
|---|---|---|---|
| 1 | ` + "`grep -c 'x: \\| y' a/b.go`" + ` | exit 0; output is ` + "`3`" + ` or more | check:ci |
| 2 | Does it read well? | a person says so | gate:human |

Prose after.

## Evidence

### Run 2030-01-02

| # | Command | Result | Output | Date | Runner |
|---|---|---|---|---|---|
| 1 | ` + "`grep -c 'x: \\| y' a/b.go`" + ` | pass exit=0 | sha256:0123456789ab | 2030-01-02 | ver[bot] @ 0123456789ab |
| 2 | Does it read well? | looks fine to me | | 2030-01-02 | ver[bot] @ 0123456789ab |

**VERIFY: PASS** — both.
`

const readmeText = `---
stream: demo
status: active
---
# Demo

| # | Brief | Wave | Effort | Status | Verified | Reviewed | Landed |
|---|---|---|---|---|---|---|---|
| 01 | [A \| B](brief-01-a.md) | 0 | S | verified | 2030-01-02 ver[bot] @ 0123456789ab | — | kept text |
| 02 | [B](brief-02-b.md) | 0 | S | todo | — | — | |

Prose.
`

const demoCommand = `grep -c 'x: \| y' a/b.go`

func demo(t *testing.T, eol string) string { return demoOf(t, eol, demoCommand) }

// demoOf is a repository whose first check runs command.
func demoOf(t *testing.T, eol, command string) string {
	root := t.TempDir()
	for p, s := range map[string]string{
		"docs/streams/demo/README.md":        readmeText,
		"docs/streams/demo/brief-01-a.md":    strings.ReplaceAll(briefText, demoCommand, command),
		"docs/streams/demo/brief-02-b.md":    "---\nschema: brief-v2\nbrief: demo/02\ngate: model\n---\n# B\n",
		"docs/streams/demo/spec.md":          "# Spec\n\n**Status:** approved — by a person\n\n## One\n",
		"docs/streams/demo/idea.md":          "# Idea\n\n**Status:** roughly right\n",
		"docs/streams/deploys/RUNBOOK-x.md":  "---\nid: RUNBOOK-x\nkind: runbook\n---\n\n## Drill rows\n\n| # | Action | Evidence |\n|---|---|---|\n| 1 | go | |\n",
		"docs/streams/.history.jsonl":        `{"ts":"2030-01-01T10:00:00Z","brief":"demo/01","from":"todo","to":"implemented"}` + "\n",
		"docs/streams/verify-outcomes.jsonl": `{"ts":"2030-01-02T10:00:00Z","brief":"demo/01","outcome":"verified","sha":"0123456789ab","verifier":"ver[bot]"}` + "\n",
	} {
		p = filepath.Join(root, p)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(strings.ReplaceAll(s, "\n", eol)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("GITHUB_ACTIONS", "") // there the roster comes from the environment
	if err := os.MkdirAll(filepath.Join(home, ".config/assay"), 0o700); err != nil {
		t.Fatal(err)
	}
	roster := "ASSAY_HOME_REPO=o/n\nASSAY_ALLOWED_REPOS=o/n:public,o/near:public,o/gone:public\nASSAY_TRUSTED_BOT_SLUGS=board-writer=github:writer:71\n"
	if err := os.WriteFile(filepath.Join(home, ".config/assay/roster.env"), []byte(roster), 0o600); err != nil {
		t.Fatal(err)
	}
	run(t, root, "git", "init", "-q")
	run(t, root, "git", "add", "-A")
	run(t, root, "git", "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false", "commit", "-qm", "start")
	run(t, root, "git", "-c", "user.name=w", "-c", "user.email="+noreply(71, "writer[bot]"), "-c", "commit.gpgsign=false", "commit", "-q", "--allow-empty",
		"-m", "chore(board): reconcile 2030-01-03\n\nreconcile --apply: held 1 row(s)\n  demo/02   todo -> implemented   [PR #7 (merged abcdef0)]")
	return root
}

func TestRoundTrip(t *testing.T) {
	for name, eol := range map[string]string{"unix": "\n", "windows": "\r\n"} {
		t.Run(name, func(t *testing.T) { roundTrip(t, demo(t, eol)) })
	}
}

func TestConvertedFiles(t *testing.T) {
	root := demo(t, "\n")
	if _, err := convert.Run(context.Background(), root, convert.Options{Dry: true}); err != nil {
		t.Fatal(err)
	}
	if out := run(t, root, "git", "status", "--porcelain"); out != "" {
		t.Fatalf("a dry run wrote:\n%s", out)
	}
	if _, err := convert.Run(context.Background(), root, convert.Options{}); err != nil {
		t.Fatal(err)
	}
	tr := load(t, root)
	if b := tr.ByID["demo/02"]; len(b.Events) == 0 || b.Events[0].Kind != fact.KDelivery || b.Events[0].Basis != fact.Inferred || b.Events[0].Delivery.PR != 7 || b.State.Delivery != nil {
		t.Errorf("the delivery nobody recorded was lost or became a proof: %+v", b.Events)
	}
	b := tr.ByID["demo/01"]
	if want := []string{"a/b.go", "a/c.go", "a/d.go"}; !slices.Equal(b.Files, want) {
		t.Errorf("files %v, want %v", b.Files, want)
	}
	for _, c := range []struct {
		file, has string
		want      bool
	}{
		{"demo/brief-01-a.md", "Prose before.\n\n\nProse after.\n", true},
		{"demo/brief-01-a.md", "**VERIFY: PASS** — both.\n", true},
		{"demo/brief-01-a.md", "\n| ", false},
		{"demo/README.md", "| — | kept text |", true},
		{"demo/README.md", "<!-- statusgen:briefs:begin -->\n| # |", true},
		{"demo/README.md", "[A \\| B](brief-01-a.md)", true},
		{"demo/records/01/import.jsonl", "looks fine to me", true},
		{"demo/spec.md", "---\nstatus: approved\n---\n\n# Spec", true},
		{"demo/idea.md", "---", false},
		{"deploys/RUNBOOK-x.md", "drills:\n", true},
	} {
		raw, err := os.ReadFile(filepath.Join(root, "docs/streams", c.file))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(raw), c.has) != c.want {
			t.Errorf("%s: contains %q is %v, want %v\n%s", c.file, c.has, !c.want, c.want, raw)
		}
	}
}

func TestNoConversionWithoutTheRoster(t *testing.T) {
	root := demo(t, "\n")
	t.Setenv("HOME", t.TempDir())
	if _, err := convert.Run(context.Background(), root, convert.Options{}); err == nil {
		t.Error("converted although the list of landed work could not be read")
	}
	if out := run(t, root, "git", "status", "--porcelain"); out != "" {
		t.Errorf("it wrote:\n%s", out)
	}
}

// TestConvertingAddsNoFinding: what the lint says of a repository after it was converted, compared
// with the commit before, it said already.
func TestConvertingAddsNoFinding(t *testing.T) {
	root := demo(t, "\n")
	for p, s := range map[string]string{
		"docs/streams/demo/brief-02-b.md": "---\nschema: brief-v2\nbrief: demo/02\ngate: model\n---\n# B\n\n## Verify\n\n| # | Command | Expect |\n|---|---|---|\n" +
			"| 1 | `grep -cF '](../../references/x.md)' a.md` | exit 0 |\n| 2 | `sed -E 's#.*[:/]([^/]+/[^/]+?)(\\.git)?$#\\1#' a.md` | exit 0 |\n",
		"docs/streams/decisions/DR-one.md": "---\nid: DR-one\ndecided-by: human:ada\n---\n\n**Status:** draft\n\n## Why\n",
	} {
		p = filepath.Join(root, p)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	commit := func() {
		run(t, root, "git", "add", "-A")
		run(t, root, "git", "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-qm", "x")
	}
	lint := func() map[string]string {
		tr, err := tree.Load(context.Background(), tree.Options{Root: root, Now: time.Date(2030, 1, 9, 0, 0, 0, 0, time.UTC), Base: "HEAD~1", Docs: true})
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]string{}
		for _, f := range slices.Concat(tree.Run(tr, rules.Table), gate.Transitions(tr)) {
			out[fmt.Sprint(f.Rule, " ", f.Brief, " ", f.Path, " ", f.Key)] = f.Msg
		}
		return out
	}
	commit()
	run(t, root, "git", "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "--allow-empty", "-m", "y")
	before := lint()
	if _, err := convert.Run(context.Background(), root, convert.Options{}); err != nil {
		t.Fatal(err)
	}
	commit()
	for k, msg := range lint() {
		if strings.HasPrefix(k, "gate-conversion ") {
			continue // the one that holds the change for its owner
		}
		if before[k] == "" {
			t.Errorf("new: %s: %s", k, msg)
		}
	}
}

func TestHolds(t *testing.T) {
	const src = "R1: it is slow.\nR2: \"quoted: text\"; nobody could look."
	give := func(edit func(*convert.Held)) []convert.Held {
		h := convert.Held{Brief: "demo/01", Src: src, Holds: []tree.Hold{
			{ID: "R1", Ask: "May it be: \"slow\"?", Why: "it is slow.", State: tree.HoldOpen, OnCard: true, Ruling: "https://example.com/o/n/pull/1#issuecomment-2"},
			{ID: "R2", Why: "\"quoted: text\"; nobody could look.", State: tree.HoldUnchecked}}}
		if edit != nil {
			edit(&h)
		}
		return []convert.Held{h}
	}
	for name, edit := range map[string]func(*convert.Held){
		"another brief":       func(h *convert.Held) { h.Brief = "demo/09" },
		"the line changed":    func(h *convert.Held) { h.Src += " " },
		"a line was added":    func(h *convert.Held) { h.Src += "\nR3: more." },
		"over a gap":          func(h *convert.Held) { h.Holds[0].Why = src },
		"no line":             func(h *convert.Held) { h.Src = "" },
		"reworded":            func(h *convert.Held) { h.Holds[0].Why = "it is a bit slow." },
		"no text":             func(h *convert.Held) { h.Holds[0].Why = "" },
		"an id twice":         func(h *convert.Held) { h.Holds[1].ID = "R1" },
		"a state of its own":  func(h *convert.Held) { h.Holds[0].State = "closed" },
		"an ask of two lines": func(h *convert.Held) { h.Holds[0].Ask = "May it?\nOr not?" },
		"a blank ask":         func(h *convert.Held) { h.Holds[0].Ask = " " },
		"nobody signs":        func(h *convert.Held) { h.Brief = "demo/02" },
		"none":                nil,
	} {
		root := demo(t, "\n")
		for _, f := range []string{"brief-01-a.md", "brief-02-b.md"} {
			p := filepath.Join(root, "docs/streams/demo", f)
			raw, _ := os.ReadFile(p)
			text := string(raw)
			if f == "brief-01-a.md" {
				text = strings.Replace(text, "gate: model", "gate: human", 1)
			}
			if err := os.WriteFile(p, []byte(text+"\n"+strings.Replace(src, "\n", "\n\nWords between.\n", 1)+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		run(t, root, "git", "add", "-A")
		list := give(edit)
		_, err := convert.Run(context.Background(), root, convert.Options{Holds: list})
		if edit != nil {
			if err == nil || run(t, root, "git", "diff", "--name-only") != "" {
				t.Errorf("%s: err %v, or it wrote", name, err)
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		if got := load(t, root).ByID["demo/01"].Holds; !slices.Equal(got, list[0].Holds) {
			t.Errorf("holds %+v", got)
		}
		if _, err := convert.Run(context.Background(), root, convert.Options{Holds: list}); err != nil {
			t.Errorf("the second time: %v", err)
		}
	}
}

func TestDeclarations(t *testing.T) {
	for command, want := range map[string]fact.Check{
		"cat ../near/f":            {Repos: []string{"near"}},
		"grep x only/there.txt":    {Repos: []string{"near"}, In: "near"},
		"gh pr list; cat ../n/f":   {Needs: []string{"forge"}},
		"cat ../far/f":             {},
		"grep x docs only/there.x": {},
	} {
		root := demoOf(t, "\n", command)
		near := filepath.Join(filepath.Dir(root), "near")
		if err := os.MkdirAll(filepath.Join(near, "only"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(near, "only/there.txt"), []byte(command), 0o644); err != nil {
			t.Fatal(err)
		}
		run(t, near, "git", "init", "-q")
		run(t, near, "git", "add", "-A")
		run(t, near, "git", "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false", "commit", "-qm", "start")
		rep, err := convert.Run(context.Background(), root, convert.Options{})
		if err != nil {
			t.Fatal(err)
		}
		if n := rep.Unknown["far"]; (n == 1) != (command == "cat ../far/f") {
			t.Errorf("%s: %d unknown neighbours", command, n)
		}
		b := load(t, root).ByID["demo/01"]
		if c := b.Checks[0]; !slices.Equal(c.Repos, want.Repos) || c.In != want.In || !slices.Equal(c.Needs, want.Needs) {
			t.Errorf("%s: %+v", command, c)
		}
		if b.State.Result["1"].Result != fact.Pass {
			t.Errorf("%s: the old pass no longer speaks for the check", command)
		}
		if err := os.RemoveAll(near); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRewrites(t *testing.T) {
	const machine, person = "| 1 | `grep -c 'x: \\| y' a/b.go` | exit 0; output is `3` or more | check:ci |", "| 2 | Does it read well? | a person says so | gate:human |"
	exit := []fact.Expect{{Kind: "exit", Op: "==", Value: "0"}}
	type part = convert.Rewrite
	for name, c := range map[string]struct {
		give convert.Rewrite
		want string // ids and classes afterwards; "" when it does not fit
	}{
		"stricter":       {part{ID: "1", Src: machine, Do: "expect", Class: "ci", Run: "make x", Expect: exit, Unmatched: []string{"that it is quick"}}, "1 ci, 2 human"},
		"for a person":   {part{ID: "1", Src: machine, Do: "person", Class: "human", Look: "the count"}, "1 human, 2 human"},
		"in two":         {part{ID: "1", Src: machine, Do: "split", Class: "ci", Parts: []part{{ID: "1a", Class: "ci", Run: "make x", Expect: exit, Text: "one"}, {ID: "1b", Class: "host", Run: "make y", Expect: exit, Text: "two"}}}, "1a ci, 1b host, 2 human"},
		"nobody can say": {part{ID: "1", Src: machine, Do: "stuck", Class: "ci"}, ""},
		"another row":    {part{ID: "1", Src: machine + " ", Do: "expect", Class: "ci", Run: "make x", Expect: exit}, ""},
		"no matcher":     {part{ID: "1", Src: machine, Do: "expect", Class: "ci", Run: "make x"}, ""},
		"from a person":  {part{ID: "2", Src: person, Do: "command", Class: "ci", Run: "make x", Expect: exit}, ""},
		"a new question": {part{ID: "Q1", Do: "add", Class: "model", Text: "Is it quick?"}, "1 ci, 2 human, Q1 model"},
		"waits":          {part{ID: "1", Src: machine, Do: "command", Class: "ci", Run: "make x", Expect: exit, Waits: true}, ""},
		"to read":        {part{ID: "1", Src: machine, Do: "person", Class: "model", Run: "cat x", Look: "is it clear?"}, "1 model, 2 human"},
		"unjudged":       {part{ID: "1", Src: machine, Do: "command", Class: "model", Run: "cat x"}, ""},
		"of old words":   {part{ID: "Q1", Do: "add", Class: "model", Text: "Is it quick?", Src: "words that are not there"}, ""},
		"a new command":  {part{ID: "Q1", Do: "add", Class: "ci", Run: "make x", Expect: exit}, ""},
		"an old id":      {part{ID: "2", Do: "add", Class: "model", Text: "Is it quick?"}, ""},
		"an id in use":   {part{ID: "1", Src: machine, Do: "split", Class: "ci", Parts: []part{{ID: "1", Class: "ci", Run: "make x", Expect: exit}, {ID: "2", Class: "ci", Run: "make y", Expect: exit}}}, ""},
	} {
		root := demo(t, "\n")
		c.give.Brief, c.give.Why = "demo/01", "because"
		opts := convert.Options{Checks: []convert.Rewrite{c.give}}
		rep, err := convert.Run(context.Background(), root, opts)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		b := load(t, root).ByID["demo/01"]
		var got, unmatched []string
		for _, k := range b.Checks {
			got = append(got, k.ID+" "+k.Class)
			unmatched = append(unmatched, k.Unmatched...)
		}
		changed := slices.ContainsFunc(b.Events, func(e fact.Event) bool { return e.Kind == fact.KCheckChange })
		want, fits := c.want, c.want != ""
		if !fits {
			want = "1 ci, 2 human"
		}
		if s := strings.Join(got, ", "); s != want || (rep.Rewritten+rep.Added == 1) != fits || changed != fits || len(rep.Left)+rep.Stuck+rep.Rewritten+rep.Added != 1 {
			t.Errorf("%s: %s, changed %v, %+v %d %d", name, s, changed, rep.Left, rep.Stuck, rep.Rewritten)
		}
		if answered := b.State.Result["1"].Result == fact.Pass; answered == (fits && c.give.Do != "add") {
			t.Errorf("%s: the old pass counts: %v", name, answered)
		}
		if !slices.Equal(unmatched, c.give.Unmatched) {
			t.Errorf("%s: unmatched %q", name, unmatched)
		}
		if _, err := convert.Run(context.Background(), root, opts); err != nil {
			t.Errorf("%s, the second time: %v", name, err)
		}
	}
}

func TestReadChecks(t *testing.T) {
	for in, want := range map[string]string{
		`"env": "host:lab:A_X"`: "host:lab:A_X", `"env": ["A_X", "A_Y"]`: "host::A_X,A_Y", `"env": ["GH_TOKEN"]`: "", `"env": ["ASSAY_TEST_POSTGRES_DSN"]`: "service:disposable-postgres:ASSAY_TEST_POSTGRES_DSN", `"env": ["host:lab:A_X"]`: "host:lab:A_X", `"env": null`: "", `"look": "x"`: "", `"eyes": "x"`: "refused",
	} {
		p := filepath.Join(t.TempDir(), "x.json")
		if err := os.WriteFile(p, []byte(`[{"brief": "demo/01", "id": "1", "run": null, `+in+`}]`), 0o644); err != nil {
			t.Fatal(err)
		}
		got, err := convert.ReadChecks(p)
		if s := "refused"; err != nil && s != want || err == nil && string(got[0].Env) != want {
			t.Errorf("%s: %+v, %v", in, got, err)
		}
	}
}
