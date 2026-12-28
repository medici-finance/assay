package convert_test

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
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

// undo takes back what the conversion adds to the checks of b, which was a. A check that takes the
// delivery from the runner has one change on record, and that is taken back with it.
func undo(a, b *tree.Brief) {
	was := map[string]string{}
	names := strings.NewReplacer("$DELIVERY_BASE", "$ASSAY_DELIVERY_BASE_SHA", "${DELIVERY_BASE", "${ASSAY_DELIVERY_BASE_SHA",
		"$DELIVERY_HEAD", "$ASSAY_DELIVERY_SHA", "${DELIVERY_HEAD", "${ASSAY_DELIVERY_SHA", "$DELIVERY_SHA", "$ASSAY_DELIVERY_SHA", "${DELIVERY_SHA", "${ASSAY_DELIVERY_SHA")
	for i := range b.Checks {
		c := &b.Checks[i]
		now := c.Hash()
		c.Repos, c.In, c.Needs = nil, "", nil
		if i < len(a.Checks) {
			old := a.Checks[i]
			if c.Env == "service:disposable-postgres:ASSAY_TEST_POSTGRES_DSN" && strings.Contains(c.Run, "$ASSAY_TEST_POSTGRES_DSN") {
				c.Env = old.Env
			}
			at := slices.IndexFunc(b.Events, func(e fact.Event) bool {
				return e.Change != nil && e.Change.Check == c.ID && e.Change.New == now && e.Change.Why != ""
			})
			if c.Run != old.Run && c.Run == names.Replace(old.Run) && at >= 0 {
				c.Run, b.Events = old.Run, slices.Delete(slices.Clone(b.Events), at, at+1)
				defer func() { b.State = fact.Reduce(b.Checks, b.Events) }()
			}
		}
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
	undo(a, b)
	y, yh := b.State.Covered(b.Checks)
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
inputs: ` + "`a/`, `Makefile`" + `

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
	run(t, root, "git", "-c", "user.name=w", "-c", "user.email=71+writer[bot]@users.noreply."+"github.com", "-c", "commit.gpgsign=false", "commit", "-q", "--allow-empty",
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
	if want := []string{"a/", "Makefile"}; !slices.Equal(b.Inputs, want) {
		t.Errorf("inputs %v, want %v", b.Inputs, want)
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
			{ID: "R1", Ask: "May it be: \"slow\"?", Why: "it is slow.", State: tree.HoldOpen, OnCard: true, Typed: true, Ruling: "https://example.com/o/n/pull/1#issuecomment-2"},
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
		"an id in capitals":   func(h *convert.Held) { h.Holds[1].ID = "r1" },
		"typed, and no card":  func(h *convert.Held) { h.Holds[1].Typed = true },
		"typed, by no word":   func(h *convert.Held) { h.Holds[0].ID = "the log" },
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
		"cat ../near/f":                  {Repos: []string{"o/near"}},
		`python3 -c "open('../near/f')"`: {Repos: []string{"o/near"}},
		"grep x only/there.txt":          {Repos: []string{"o/near"}, In: "near"},
		"gh pr list; cat ../n/f":         {Needs: []string{"forge"}},
		"cat ../far/f":                   {},
		"grep x docs only/there.x":       {},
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
		run(t, near, "git", "remote", "add", "origin", "https://github.com/o/near.git")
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
		"stricter":             {part{ID: "1", Src: machine, Do: "expect", Class: "ci", Run: "make x", Expect: exit, Unmatched: []string{"that it is quick"}, Timeout: "35m"}, "1 ci, 2 human"},
		"for a person":         {part{ID: "1", Src: machine, Do: "person", Class: "human", Look: "the count"}, "1 human, 2 human"},
		"in two":               {part{ID: "1", Src: machine, Do: "split", Class: "ci", Parts: []part{{ID: "1a", Class: "ci", Run: "make x", Expect: exit, Text: "one"}, {ID: "1b", Class: "host", Run: "make y", Expect: exit, Text: "two"}}}, "1a ci, 1b host, 2 human"},
		"nobody can say":       {part{ID: "1", Src: machine, Do: "stuck", Class: "ci"}, ""},
		"another row":          {part{ID: "1", Src: machine + "x |", Do: "expect", Class: "ci", Run: "make x", Expect: exit}, ""},
		"no matcher":           {part{ID: "1", Src: machine, Do: "expect", Class: "ci", Run: "make x"}, ""},
		"from a person":        {part{ID: "2", Src: person, Do: "command", Class: "ci", Run: "make x", Expect: exit}, ""},
		"a new question":       {part{ID: "Q1", Do: "add", Class: "model", Text: "Is it quick?"}, "1 ci, 2 human, Q1 model"},
		"asks for a login":     {part{ID: "1", Src: machine, Do: "command", Class: "host", Run: "x $A_TOKEN", Env: "host::A_TOKEN", Expect: exit}, ""},
		"merged into nothing":  {part{ID: "1", Src: machine, Do: "merged", Into: "2"}, ""},
		"nobody read why":      {part{ID: "1", Src: machine, Do: "withdraw"}, ""},
		"waits":                {part{ID: "1", Src: machine, Do: "command", Class: "ci", Run: "make x", Expect: exit, Asks: true}, ""},
		"to read":              {part{ID: "1", Src: machine, Do: "person", Class: "model", Run: "cat x", Look: "is it clear?"}, "1 model, 2 human"},
		"unjudged":             {part{ID: "1", Src: machine, Do: "command", Class: "model", Run: "cat x"}, ""},
		"of old words":         {part{ID: "Q1", Do: "add", Class: "model", Text: "Is it quick?", Src: "words that are not there"}, ""},
		"a new command":        {part{ID: "Q1", Do: "add", Class: "ci", Run: "make x", Expect: exit}, ""},
		"with its words":       {part{ID: "Q1", Do: "add", Class: "ci", Run: "make x", Expect: exit, Text: "it builds"}, "1 ci, 2 human, Q1 ci"},
		"judged by nothing":    {part{ID: "Q1", Do: "add", Class: "ci", Run: "make x", Text: "it builds"}, ""},
		"for the owner":        {part{ID: "Q1", Do: "add", Class: "human", Text: "Do you accept it?"}, "1 ci, 2 human, Q1 human"},
		"a question that runs": {part{ID: "Q1", Do: "add", Class: "model", Run: "make x", Text: "Is it quick?"}, ""},
		"an old id":            {part{ID: "2", Do: "add", Class: "model", Text: "Is it quick?"}, ""},
		"an id in use":         {part{ID: "1", Src: machine, Do: "split", Class: "ci", Parts: []part{{ID: "1", Class: "ci", Run: "make x", Expect: exit}, {ID: "2", Class: "ci", Run: "make y", Expect: exit}}}, ""},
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
		timeout := ""
		for _, k := range b.Checks {
			got = append(got, k.ID+" "+k.Class)
			unmatched = append(unmatched, k.Unmatched...)
			timeout += k.Timeout
		}
		changed := slices.ContainsFunc(b.Events, func(e fact.Event) bool { return e.Kind == fact.KCheckChange })
		want, fits := c.want, c.want != ""
		if !fits {
			want = "1 ci, 2 human"
		}
		if s := strings.Join(got, ", "); s != want || (rep.Rewritten+rep.Added == 1) != fits || changed != fits || len(rep.Left)+len(rep.Settled)+rep.Stuck+rep.Rewritten+rep.Added != 1 {
			t.Errorf("%s: %s, changed %v, %+v %d %d", name, s, changed, rep.Left, rep.Stuck, rep.Rewritten)
		}
		if answered := b.State.Result["1"].Result == fact.Pass; answered == (fits && c.give.Do != "add") {
			t.Errorf("%s: the old pass counts: %v", name, answered)
		}
		if timeout != c.give.Timeout {
			t.Errorf("%s: timeout %q", name, timeout)
		}
		if !slices.Equal(unmatched, c.give.Unmatched) {
			t.Errorf("%s: unmatched %q", name, unmatched)
		}
		if _, err := convert.Run(context.Background(), root, opts); err != nil {
			t.Errorf("%s, the second time: %v", name, err)
		}
	}
}

// A rewritten check that no longer sees a planted fault caught is told by name.
func TestLostPlantedFault(t *testing.T) {
	const words = "output is `3` or more; mutation: drop the lock, and the test must fail"
	const src = "| 1 | `grep -c 'x: \\| y' a/b.go` | exit 0; " + words + " | check:ci |"
	exit := fact.Expect{Kind: "exit", Op: "==", Value: "0"}
	line := func(s string) fact.Expect { return fact.Expect{Kind: "lines", Op: "contains", Value: s} }
	type part = convert.Rewrite
	two := func(second fact.Expect) part {
		return part{Do: "split", Class: "ci", Parts: []part{{ID: "1a", Class: "ci", Run: "make x", Expect: []fact.Expect{exit}, Text: "one"}, {ID: "1b", Class: "ci", Run: "make y", Expect: []fact.Expect{second}, Text: "two"}}}
	}
	for name, c := range map[string]struct {
		give part
		told int
	}{
		"only the test":        {part{Do: "command", Class: "ci", Run: "go test ./x", Expect: []fact.Expect{exit}}, 1},
		"noted as left out":    {part{Do: "command", Class: "ci", Run: "go test ./x", Expect: []fact.Expect{exit}, Unmatched: []string{"the mutation"}}, 1},
		"the cut run fails":    {part{Do: "command", Class: "ci", Run: "go test ./x; go test -overlay o ./x", Expect: []fact.Expect{exit, line("cut rc=1")}}, 0},
		"as a pattern":         {part{Do: "command", Class: "ci", Run: "go test ./x; ./broken", Expect: []fact.Expect{exit, {Kind: "stdout", Op: "regex", Value: "(?m)^drift-exit=[1-9][0-9]*$"}}}, 0},
		"each cut run is red":  {part{Do: "command", Class: "ci", Run: "./cuts", Expect: []fact.Expect{exit, line("RED TestX: row 3")}}, 0},
		"one was not":          {part{Do: "command", Class: "ci", Run: "./cuts", Expect: []fact.Expect{exit, line("NOT RED TestX: row 3")}}, 1},
		"faults, not counted":  {part{Do: "command", Class: "ci", Run: "go run ./cmd/muhar -spec x.json", Expect: []fact.Expect{exit, {Kind: "stdout", Op: "contains", Value: "positive control CAUGHT"}}}, 1},
		"faults, counted":      {part{Do: "command", Class: "ci", Run: "go run ./cmd/muhar -spec x.json", Expect: []fact.Expect{exit, {Kind: "stdout", Op: "regex", Value: "(?m)^Totals: 3 caught, 0 NOT CAUGHT"}}}, 0},
		"it says where":        {part{Do: "command", Class: "ci", Run: "go test ./x", Expect: []fact.Expect{exit}, Planted: "TestX cuts the lock itself"}, 0},
		"the owner decided it": {part{Do: "command", Class: "ci", Run: "go test ./x", Expect: []fact.Expect{exit}, By: 17}, 0},
		"no failure is asked":  {part{Do: "command", Class: "ci", Run: "go test ./x", Expect: []fact.Expect{exit, {Kind: "lines", Op: "excludes", Value: "--- FAIL"}}}, 1},
		"none is asked":        {part{Do: "command", Class: "ci", Run: "go test ./x", Expect: []fact.Expect{exit, line("0 FAIL"), line("mutants: 0")}}, 1},
		"either will do":       {part{Do: "command", Class: "ci", Run: "go test ./x", Expect: []fact.Expect{exit, {Kind: "stdout", Op: "regex", Value: "^(ok|FAIL)"}}}, 1},
		"only in a comment":    {part{Do: "command", Class: "ci", Run: "go test ./x # no -overlay here", Expect: []fact.Expect{exit}}, 1},
		"it says nothing":      {part{Do: "command", Class: "ci", Run: "go test ./x", Expect: []fact.Expect{exit}, Planted: " "}, 1},
		"a reader looks":       {part{Do: "person", Class: "model", Look: "the faults"}, 0},
		"one part has it":      {two(line("2 mutants caught")), 0},
		"no part has it":       {two(exit), 1},
	} {
		root := demo(t, "\n")
		p := filepath.Join(root, "docs/streams/demo/brief-01-a.md")
		text, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(strings.Replace(string(text), "output is `3` or more", words, 1)), 0o644); err != nil {
			t.Fatal(err)
		}
		c.give.Brief, c.give.ID, c.give.Src, c.give.Why = "demo/01", "1", src, "because"
		ask := part{Brief: "demo/01", ID: "F1", Do: "add", Class: "model", Text: "Is the fault caught?", Faults: []string{"1"}, Why: "because"}
		idle := part{Brief: "demo/01", ID: "F1", Do: "add", Class: "ci", Run: "true", Expect: []fact.Expect{exit}, Text: "The fault.", Faults: []string{"1"}, Why: "because"}
		for i, list := range [][]part{{c.give}, {c.give, idle}, {c.give, ask}} {
			told := c.told
			if i == 2 {
				told = 0
			}
			rep, err := convert.Run(context.Background(), root, convert.Options{Dry: true, Checks: list})
			if err != nil || rep.Rewritten != 1 || len(rep.Unplanted) != told {
				t.Errorf("%s, %d entries: %v %+v %+v", name, len(list), err, rep.Unplanted, rep.Left)
			}
		}
	}
}

// A fault that only the words of an untouched check ask for is counted, and the words stay whole.
func TestPlantedFaultInWords(t *testing.T) {
	const page, words = "docs/streams/demo/brief-01-a.md", "mutation: drop the lock, and the test must fail"
	for name, c := range map[string]struct {
		history         string
		delivered, open int
	}{
		"delivered":     {`{"ts":"2030-01-01T10:00:00Z","brief":"demo/01","from":"todo","to":"implemented"}`, 1, 0},
		"not delivered": {`{"ts":"2030-01-01T10:00:00Z","brief":"demo/01","from":"todo","to":"in-progress"}`, 0, 1},
	} {
		root := demo(t, "\n")
		text, err := os.ReadFile(filepath.Join(root, page))
		if err != nil {
			t.Fatal(err)
		}
		readme, err := os.ReadFile(filepath.Join(root, "docs/streams/demo/README.md"))
		if err != nil {
			t.Fatal(err)
		}
		state := map[int]string{1: "implemented", 0: "in-progress"}[c.delivered]
		for file, next := range map[string]string{
			page:                                 strings.Replace(string(text), "output is `3` or more", "output is `3` or more; "+words, 1),
			"docs/streams/demo/README.md":        strings.Replace(string(readme), "verified", state, 1),
			"docs/streams/.history.jsonl":        c.history + "\n",
			"docs/streams/verify-outcomes.jsonl": "",
		} {
			if err := os.WriteFile(filepath.Join(root, file), []byte(next), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		run(t, root, "git", "remote", "add", "origin", "https://github.com/o/n.git")
		read := convert.Reading{Repo: "n", Brief: "demo/01", Check: "1", Asked: load(t, root).ByID["demo/01"].Checks[0].Asked(), Reader: "agent two", How: "full"}
		glance, other, stale := read, read, read
		glance.How, other.Repo, stale.Asked = "wording", "far", "x"
		lines := map[string]bool{}
		for _, by := range [][]convert.Reading{{glance}, {glance, read}, {read, glance}, {other, stale}, nil} {
			rep, err := convert.Run(context.Background(), root, convert.Options{Dry: true, Readings: by})
			if err != nil || len(rep.Words) != c.delivered || len(rep.WordsLater) != c.open {
				t.Fatalf("%s: %v %v %v", name, err, rep.Words, rep.WordsLater)
			}
			lines[slices.Concat(rep.Words, rep.WordsLater)[0]] = true
		}
		if len(lines) != 3 { // in full, the wording, nobody
			t.Errorf("%s: %v", name, lines)
		}
		if _, err := convert.Run(context.Background(), root, convert.Options{}); err != nil {
			t.Fatal(err)
		}
		if got := load(t, root).ByID["demo/01"].Checks[0].Text; !strings.Contains(got, words) {
			t.Errorf("%s: the words are now %q", name, got)
		}
	}
}

// Better words for a check that matchers decide cost no run.
func TestRewordedCheckKeepsItsPass(t *testing.T) {
	root := demo(t, "\n")
	c := load(t, root).ByID["demo/01"].Checks[0]
	e := convert.Rewrite{Brief: "demo/01", ID: "1", Do: "expect", Why: "because", Class: c.Class, Run: c.Run, Expect: c.Expect, Text: "at least three lines",
		Src: "| 1 | `grep -c 'x: \\| y' a/b.go` | exit 0; output is `3` or more | check:ci |"}
	if _, err := convert.Run(context.Background(), root, convert.Options{Checks: []convert.Rewrite{e}}); err != nil {
		t.Fatal(err)
	}
	b := load(t, root).ByID["demo/01"]
	if b.Checks[0].Text != e.Text || b.State.Result["1"].Result != fact.Pass || slices.ContainsFunc(b.Events, func(e fact.Event) bool { return e.Kind == fact.KCheckChange }) {
		t.Errorf("%+v is %v, events %+v", b.Checks[0], b.State.Result["1"].Result, b.Events)
	}
}

// The runner starts bash, so a check for another shell fits once its command starts that shell.
func TestAnotherShell(t *testing.T) {
	const row = "| 1 | `Get-Item x` | exit 0 | check:host | pwsh |"
	for name, c := range map[string]struct {
		run, review string
		want        int
	}{
		"it starts it":       {"cd a && pwsh -NoProfile -c 'Get-Item x'", "", 1},
		"as it was":          {"Get-Item x", "ok", 0},
		"written for bash":   {"test -e x", "ok", 1},
		"and nobody read it": {"test -e x", "", 0},
	} {
		root := demo(t, "\n")
		p := filepath.Join(root, "docs/streams/demo/brief-02-b.md")
		if err := os.WriteFile(p, []byte("---\nschema: brief-v2\nbrief: demo/02\ngate: model\n---\n# B\n\n## Verify\n\n| # | Command | Expect | Class | Shell |\n|---|---|---|---|---|\n"+row+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		file := func(name string, v any) string {
			at := filepath.Join(t.TempDir(), name)
			raw, err := json.Marshal([]any{v})
			if err != nil || os.WriteFile(at, raw, 0o644) != nil {
				t.Fatal(err)
			}
			return at
		}
		type m = map[string]any
		arg := file("list.json", m{"brief": "demo/02", "id": "1", "do": "command", "why": "because", "src": row, "class": "host", "run": c.run, "expect": []m{{"kind": "exit", "op": "==", "value": "0"}}})
		if c.review != "" {
			arg += "=" + file("review.json", m{"brief": "demo/02", "id": "1", "verdict": c.review})
		}
		list, err := convert.ReadChecks(arg)
		if err != nil {
			t.Fatal(err)
		}
		rep, err := convert.Run(context.Background(), root, convert.Options{Checks: list})
		if err != nil {
			t.Fatal(err)
		}
		if tags := load(t, root).ByID["demo/02"].Checks[0].Tags; rep.Rewritten != c.want || slices.Contains(tags, "shell:pwsh") == (c.want == 1) {
			t.Errorf("%s: %d rewritten, tags %v, %v", name, rep.Rewritten, tags, rep.Left)
		}
	}
}

// An entry fits a row that only looks different, and is no fault where the brief needs it no more.
func TestRowsThatMoved(t *testing.T) {
	const src = "| 1 | `make x` | says so |"
	for name, c := range map[string]struct {
		class, row, status  string
		by                  int
		took, left, settled int
	}{
		"as it was":             {"ci", "| 1 | `make x` | says so | |", "todo", 0, 1, 0, 0},
		"marked":                {"ci", "| 1 | `cmd: make x` | says so | check:ci |", "todo", 0, 1, 0, 0},
		"another class by now":  {"ci", "| 1 | `make x` | says so | check |", "todo", 0, 0, 1, 0},
		"a person's by now":     {"ci", "| 1 | `make x` | says so | gate:human |", "todo", 0, 0, 1, 0},
		"another word":          {"ci", "| 1 | `make x` | said so | check:ci |", "todo", 0, 0, 1, 0},
		"finished":              {"ci", "| 1 | `make x` | says so | check:ci |", "done", 0, 0, 0, 1},
		"finished, but decided": {"ci", "| 1 | `make x` | says so | check:ci |", "done", 7, 1, 0, 0},
		"finished and changed":  {"ci", "| 1 | `make y` | exit 0 | check:ci |", "done", 0, 0, 0, 1},
		"verified, no pass":     {"ci", "| 1 | `make y` | exit 0 | check:ci |", "verified", 0, 0, 1, 0},
	} {
		root := demo(t, "\n")
		run(t, root, "sed", "-i", "s/| S | todo |/| S | "+c.status+" |/", "docs/streams/demo/README.md")
		text := "---\nschema: brief-v2\nbrief: demo/02\ngate: model\n---\n# B\n\n## Verify\n\n| # | Command | Expect | Class |\n|---|---|---|---|\n" + c.row + "\n"
		if err := os.WriteFile(filepath.Join(root, "docs/streams/demo/brief-02-b.md"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		e := convert.Rewrite{Brief: "demo/02", ID: "1", Do: "command", Why: "because", Src: src, By: c.by, Class: c.class, Run: "make z", Expect: []fact.Expect{{Kind: "exit", Op: "==", Value: "0"}}}
		rep, err := convert.Run(context.Background(), root, convert.Options{Dry: true, Checks: []convert.Rewrite{e}})
		if err != nil {
			t.Fatal(err)
		}
		if rep.Rewritten != c.took || len(rep.Left) != c.left || len(rep.Settled) != c.settled {
			t.Errorf("%s: %d rewritten, left %v, settled %v", name, rep.Rewritten, rep.Left, rep.Settled)
		}
	}
}

// A brief that was written the new way before the conversion keeps its checks as they are.
func TestChecksInTheFrontmatterAlready(t *testing.T) {
	const checks = "checks:\n  - id: \"1\"\n    class: ci\n    run: cat ../near/x $DELIVERY_SHA\n    expect:\n      - {kind: exit, op: ==, value: \"0\"}\n"
	const table = "\n## Verify\n\n| # | Command | Expect | Class |\n|---|---|---|---|\n| 1 | `make x` | exit 0 | check:ci |\n"
	for body, fails := range map[string]bool{"# B\n": false, "# B\n" + table: true} {
		root := demo(t, "\n")
		p := filepath.Join(root, "docs/streams/demo/brief-02-b.md")
		if err := os.WriteFile(p, []byte("---\nschema: brief-v2\nbrief: demo/02\ngate: model\n"+checks+"---\n"+body), 0o644); err != nil {
			t.Fatal(err)
		}
		e := convert.Rewrite{Brief: "demo/02", ID: "1", Do: "command", Why: "because", Src: "| 1 | `make x` | exit 0 | check:ci |", Class: "ci", Run: "make z", Expect: []fact.Expect{{Kind: "exit", Op: "==", Value: "0"}}}
		rep, err := convert.Run(context.Background(), root, convert.Options{Checks: []convert.Rewrite{e}})
		if fails != (err != nil) {
			t.Fatalf("%q: %v", body, err)
		}
		if fails {
			continue
		}
		if raw, err := os.ReadFile(p); err != nil || strings.Count(string(raw), "checks:") != 1 || !strings.Contains(string(raw), checks) || len(rep.Left) != 1 {
			t.Errorf("%v, left %v\n%s", err, rep.Left, raw)
		}
	}
}

func TestACheckThatNothingReads(t *testing.T) {
	const loose = "| 2 | `make y` | exit 0 | check:ci |"
	const body = "---\nschema: brief-v2\nbrief: demo/02\ngate: model\n---\n# B\n\n## Verify\n\n| # | Command | Expect | Class |\n|---|---|---|---|\n| 1 | `make x` | exit 0 | check:ci |\n\nThen:\n\n" + loose + "\n"
	for name, c := range map[string]struct {
		list  []convert.Rewrite
		fails bool
	}{
		"nobody decides": {nil, true},
		"another check":  {[]convert.Rewrite{{Brief: "demo/02", ID: "3", Do: "add", Why: "because", Class: "model", Text: "Does make z still work?"}}, true},
		"a list does": {[]convert.Rewrite{
			{Brief: "demo/02", ID: "2", Do: "add", Why: "because", Class: "model", Text: "Does make y still work?"},
			{Brief: "demo/02", ID: "2", Do: "edit", Edit: convert.Edits{{Old: "Then:\n\n" + loose, New: "Then another."}}},
		}, false},
	} {
		root := demo(t, "\n")
		p := filepath.Join(root, "docs/streams/demo/brief-02-b.md")
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		rep, err := convert.Run(context.Background(), root, convert.Options{Checks: c.list})
		if c.fails != (err != nil) {
			t.Fatalf("%s: %v", name, err)
		}
		raw, _ := os.ReadFile(p)
		if done := strings.Contains(string(raw), "Does make y still work?") && !strings.Contains(string(raw), loose); done == c.fails || c.fails && string(raw) != body {
			t.Errorf("%s: left %v\n%s", name, rep.Left, raw)
		}
	}
}

func TestReadChecks(t *testing.T) {
	for in, want := range map[string]string{
		`"env": "host:lab:A_X"`: "host:lab:A_X", `"env": ["A_X", "A_Y"]`: "host::A_X,A_Y", `"env": ["GH_TOKEN"]`: "", `"env": ["ASSAY_DELIVERY_BASE"]`: "", `"env": ["ASSAY_TEST_POSTGRES_DSN"]`: "service:disposable-postgres:ASSAY_TEST_POSTGRES_DSN", `"env": ["host:lab:A_X"]`: "host:lab:A_X", `"env": null`: "", `"look": "x"`: "", `"eyes": "x"`: "refused",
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

func TestNeighbours(t *testing.T) {
	const own = "o/n:private"
	for name, c := range map[string]struct{ roster, list, slug, want string }{
		"on no list":              {own, "", "o/far", "o/far"},
		"in the roster":           {own + ",o/far:private", "", "", "o/far"},
		"registered":              {own, "x: {repo: o/far}", "o/far", "far"},
		"both may be known":       {"o/n:public,o/far:public", "", "", "o/far"},
		"may not be named":        {"o/n:public", "", "o/far", ""},
		"in the roster, hidden":   {"o/n:public,o/far:private", "", "", "far"},
		"nobody states a thing":   {"o/n", "", "o/far", ""},
		"one folder, two repos":   {own, "x: {repo: p/far}", "o/far", ""},
		"two of a name":           {own + ",o/far:private,p/far:private", "", "", "far"},
		"a name without an owner": {own, "", "far", ""},
		"a commit":                {own, "", "o/far@" + strings.Repeat("a", 40), ""},
	} {
		root := demoOf(t, "\n", "cat ../far/f")
		run(t, root, "sed", "-i", "s|^ASSAY_ALLOWED_REPOS=.*|ASSAY_ALLOWED_REPOS="+c.roster+"|", filepath.Join(os.Getenv("HOME"), ".config/assay/roster.env"))
		list := "schema: graph-repos-v1\ncell: c\nself: self\nrepos:\n  self: {repo: o/n}\n"
		if c.list != "" {
			list += "  " + c.list + "\n"
		}
		file := filepath.Join(root, "docs/streams/graph-repos.yaml")
		if err := os.WriteFile(file, []byte(list), 0o644); err != nil {
			t.Fatal(err)
		}
		o := convert.Options{}
		if c.slug != "" {
			o.Beside = []string{c.slug}
		}
		_, err := convert.Run(context.Background(), root, o)
		if c.want == "" {
			if err == nil {
				t.Errorf("%s was taken", name)
			}
			continue
		}
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got, _ := os.ReadFile(file); string(got) != list {
			t.Errorf("%s: the register was changed: %s", name, got)
		}
		if b := load(t, root).ByID["demo/01"]; !slices.Equal(b.Checks[0].Repos, []string{c.want}) || b.State.Result["1"].Result != fact.Pass {
			t.Errorf("%s: %+v", name, b.Checks[0])
		}
	}
}

func TestAChangeNamesTheCheckAsItIsWritten(t *testing.T) {
	root := demoOf(t, "\n", "cat ../near/f")
	src := "| 1 | `cat ../near/f` | exit 0; output is `3` or more | check:ci |"
	rep, err := convert.Run(context.Background(), root, convert.Options{Checks: []convert.Rewrite{{Brief: "demo/01", ID: "1", Src: src, Do: "command", Class: "ci",
		Run: "cat ../near/g", Expect: []fact.Expect{{Kind: "exit", Op: "==", Value: "0"}}, Repos: []string{"near"}}}})
	if err != nil || rep.Rewritten != 1 {
		t.Fatal(rep, err)
	}
	b := load(t, root).ByID["demo/01"]
	if i := slices.IndexFunc(b.Events, func(e fact.Event) bool { return e.Change != nil }); i < 0 || b.Events[i].Change.New != b.Checks[0].Hash() || !slices.Equal(b.Checks[0].Repos, []string{"o/near"}) {
		t.Errorf("%+v, %+v", b.Checks[0], b.Events)
	}
}

func TestReviews(t *testing.T) {
	dir := t.TempDir()
	put := func(name, text string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	const src = `| 1 | ` + "`grep -c 'x: \\\\| y' a/b.go`" + ` | exit 0; output is ` + "`3`" + ` or more | check:ci |`
	list := put("list.json", `[{"brief": "demo/01", "id": "1", "src": "`+src+`", "do": "command", "class": "ci", "run": "make x", "expect": [{"kind": "exit", "op": "==", "value": "0"}], "tags": ["fail-first"], "why": "w"}]`)
	no, yes := put("a.json", `[{"brief": "demo/01", "id": "1", "verdict": "reject"}]`), put("b.json", `[{"brief": "demo/01", "id": "1", "verdict": "fixed", "why": "x"}]`)
	for arg, want := range map[string]struct {
		fits   bool
		review string
		unread int
	}{
		list:                        {true, "", 1},
		list + "=" + no:             {},
		list + "=" + no + "," + yes: {true, "b.json ", 0},
		list + "=" + yes + "," + no: {},
	} {
		checks, err := convert.ReadChecks(arg)
		if err != nil {
			t.Fatal(err)
		}
		root := demo(t, "\n")
		rep, err := convert.Run(context.Background(), root, convert.Options{Checks: checks})
		if err != nil {
			t.Fatal(err)
		}
		if (rep.Rewritten == 1) != want.fits || rep.Unread != want.unread {
			t.Errorf("%s: %+v", arg, rep.Left)
		}
		b, found := load(t, root).ByID["demo/01"], false
		for _, e := range b.Events {
			if c := e.Change; c != nil {
				found = strings.HasPrefix(c.List, "list.json sha256:") && (c.Review == want.review || want.review != "" && strings.HasPrefix(c.Review, want.review+"sha256:"))
			}
		}
		if found != want.fits || want.fits && !slices.Contains(b.Checks[0].Tags, "risk-bearing") {
			t.Errorf("%s: %+v", arg, b.Checks[0])
		}
	}
	if _, err := convert.ReadChecks(list + "=" + filepath.Join(dir, "none.json")); err == nil {
		t.Error("a review that is not there was passed over")
	}
}

func TestMerged(t *testing.T) {
	root := demo(t, "\n")
	const machine = "| 1 | `grep -c 'x: \\| y' a/b.go` | exit 0; output is `3` or more | check:ci |"
	split := convert.Rewrite{Brief: "demo/01", ID: "1", Src: machine, Do: "split", Parts: []convert.Rewrite{
		{ID: "1a", Class: "human", Text: "look"}, {ID: "1b", Class: "ci", Run: "make y", Expect: []fact.Expect{{Kind: "exit", Op: "==", Value: "0"}}, Text: "two"}}}
	both := convert.Rewrite{Brief: "demo/01", ID: "1a", Src: machine, Do: "command", Class: "host", Run: "make z", Needs: []string{"cluster"}, Repos: []string{"far"}, Expect: split.Parts[1].Expect}
	gone := convert.Rewrite{Brief: "demo/01", ID: "1b", Src: machine, Do: "merged", Into: "1a", Why: "one server"}
	rep, err := convert.Run(context.Background(), root, convert.Options{Checks: []convert.Rewrite{split, both, gone}})
	if err != nil || len(rep.Left) > 0 {
		t.Fatal(err, rep.Left)
	}
	b := load(t, root).ByID["demo/01"]
	if len(b.Checks) != 2 || b.Checks[0].ID != "1a" || !slices.Equal(b.Checks[0].Needs, []string{"cluster"}) || !slices.Equal(b.Checks[0].Repos, []string{"far"}) {
		t.Errorf("%+v", b.Checks)
	}
	// A person's check stays a person's, also when it was split first.
	const person = "| 2 | Does it read well? | a person says so | gate:human |"
	split.ID, split.Src, split.Parts = "2", person, []convert.Rewrite{{ID: "2a", Class: "human", Text: "one"}, {ID: "2b", Class: "human", Text: "two"}}
	both.ID, both.Src = "2a", person
	if rep, err := convert.Run(context.Background(), demo(t, "\n"), convert.Options{Checks: []convert.Rewrite{split, both}}); err != nil || rep.Rewritten != 1 || len(rep.Left) != 1 {
		t.Errorf("%v %+v", err, rep)
	}
	if !slices.ContainsFunc(b.Events, func(e fact.Event) bool {
		return e.Change != nil && e.Change.Check == "1" && e.Change.New == "" && strings.Contains(e.Change.Why, "one server")
	}) {
		t.Error("nothing says where check 1b went")
	}
}

// A reader may mend the words of a withdrawal. One that he thought of himself has no second reader.
func TestAReaderWithdrawsNothingAlone(t *testing.T) {
	const src = `"brief": "demo/01", "id": "1", "src": "| 1 | ` + "`grep -c 'x: \\\\| y' a/b.go`" + ` | exit 0; output is ` + "`3`" + ` or more | check:ci |"`
	const command = `"do": "command", "class": "ci", "run": "make x", "expect": [{"kind": "exit", "op": "==", "value": "0"}], "why": "w"`
	for name, c := range map[string]struct {
		do   string
		want int
	}{
		"he mends its words": {`"do": "withdraw", "why": "w"`, 1},
		"it was his idea":    {command, 0},
	} {
		dir := t.TempDir()
		for file, text := range map[string]string{
			"list.json": "[{" + src + ", " + c.do + "}]",
			"read.json": `[{"brief": "demo/01", "id": "1", "verdict": "fixed", "entry": {` + src + `, "do": "withdraw", "why": "Better words."}}]`,
		} {
			if err := os.WriteFile(filepath.Join(dir, file), []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		list, err := convert.ReadChecks(filepath.Join(dir, "list.json") + "=" + filepath.Join(dir, "read.json"))
		if err != nil {
			t.Fatal(err)
		}
		root := demo(t, "\n")
		rep, err := convert.Run(context.Background(), root, convert.Options{Checks: list})
		if err != nil {
			t.Fatal(err)
		}
		if b := load(t, root).ByID["demo/01"]; len(rep.Dropped) != c.want || len(rep.Left) != 1-c.want || len(b.Checks) != 2-c.want {
			t.Errorf("%s: withdrawn %v, left %v, %d checks", name, rep.Dropped, rep.Left, len(b.Checks))
		}
	}
}

// A withdrawn check asks nothing and its old pass counts for nothing, but the page still says what
// became of it, and the records keep its row and its runs.
func TestAWithdrawnCheckStaysReadable(t *testing.T) {
	dir, root := t.TempDir(), demo(t, "\n")
	for name, text := range map[string]string{
		"list.json": `[{"brief": "demo/01", "id": "1", "src": "| 1 | ` + "`grep -c 'x: \\\\| y' a/b.go`" + ` | exit 0; output is ` + "`3`" + ` or more | check:ci |", "do": "withdraw", "why": "The part it tests is gone."}]`,
		"read.json": `[{"brief": "demo/01", "id": "1", "verdict": "ok"}]`,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	list, err := convert.ReadChecks(filepath.Join(dir, "list.json") + "=" + filepath.Join(dir, "read.json"))
	if err != nil {
		t.Fatal(err)
	}
	rep, err := convert.Run(context.Background(), root, convert.Options{Checks: list})
	if err != nil || len(rep.Dropped) != 1 || !slices.ContainsFunc(rep.Fates, func(f convert.Fate) bool { return f.Given == 1 && f.Found == 1 }) {
		t.Fatalf("%v %+v", err, rep)
	}
	b := load(t, root).ByID["demo/01"]
	if len(b.Checks) != 1 || b.Checks[0].ID != "2" || b.State.Result["1"].Result == fact.Pass {
		t.Errorf("%+v %+v", b.Checks, b.State.Result)
	}
	was := func(f func(fact.Event) bool) bool { return slices.ContainsFunc(b.Events, f) }
	if !was(func(e fact.Event) bool {
		return e.Change != nil && e.Change.Check == "1" && e.Change.New == "" && e.Change.Old != ""
	}) ||
		!was(func(e fact.Event) bool { return e.Kind == fact.KNote && strings.Contains(e.Note, "grep -c") }) ||
		!was(func(e fact.Event) bool { return e.Kind == fact.KRun }) {
		t.Errorf("its history is gone: %+v", b.Events)
	}
	page, err := os.ReadFile(filepath.Join(root, b.Path))
	if err != nil || !strings.Contains(string(page), "The part it tests is gone.") {
		t.Errorf("the page does not say it: %v\n%s", err, page)
	}
	if again, err := convert.Run(context.Background(), root, convert.Options{}); err != nil || len(again.Dropped) > 0 {
		t.Errorf("the second time: %v %+v", err, again.Dropped)
	}
	if after, _ := os.ReadFile(filepath.Join(root, b.Path)); string(after) != string(page) {
		t.Error("the second time changed the page")
	}
}

func TestEdits(t *testing.T) {
	for name, c := range map[string]struct {
		old, new string
		fits     bool
	}{
		"prose":           {"Prose before.", "Prose before, and `x.sh`.", true},
		"not there":       {"Prose between.", "x", false},
		"twice":           {"Prose", "x", false},
		"nothing":         {"", "", false},
		"the reason":      {"old words", "new words", true},
		"a broken header": {"why: old words", "why: old: words", false},
		"the frontmatter": {"gate: model", "gate: human", false},
		"a new key":       {"brief: demo/01\n", "brief: demo/01\nconsumers: [\"a/b.go: fixed-here\"]\n", false},
		"a row":           {"Does it read well? | a person", "x", false},
		"a new row":       {"\n\nProse after.", "\n| 3 | x | y | check:ci |\n\nProse after.", false},
		"the title":       {"brief: demo/01\n", "brief: demo/01\ntitle: New\n", false},
		"a ruling goes":   {"ruling: \"https://github.com/o/n/issues/5\"\n", "", false},
		"another ruling":  {"o/n/issues/5", "o/n/issues/6", false},
		"a note":          {"the first half", "the older half", true},
		"what it covers":  {"covers: partial", "covers: full", false},
	} {
		root := demo(t, "\n")
		run(t, root, "sed", "-i", "s/^gate: model$/&\\nwhy: old words\\nruling: \"https:\\/\\/github.com\\/o\\/n\\/issues\\/5\"\\ndelivery: [{in: \"n#7\", covers: partial, note: the first half}]/", "docs/streams/demo/brief-01-a.md")
		rep, err := convert.Run(context.Background(), root, convert.Options{Checks: []convert.Rewrite{{Brief: "demo/01", ID: "1", Do: "edit", Edit: convert.Edits{{Old: c.old, New: c.new}}}}})
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := os.ReadFile(filepath.Join(root, "docs/streams/demo/brief-01-a.md"))
		if len(rep.Edited) == 1 != c.fits || len(rep.Left) == 0 != c.fits || c.fits && !strings.Contains(string(raw), c.new) {
			t.Errorf("%s: %v %v", name, rep.Edited, rep.Left)
		}
	}
}

// A brief may lose its ruling only where a person still decides on it, on an issue that it names.
func TestAnEditTakesARulingOff(t *testing.T) {
	link := "ruling: \"https://github.com/o/n/issues/5\"\n"
	for name, c := range map[string]struct {
		header string
		fits   bool
	}{
		"a person decides":     {"gate: human\ndecision-issue: 5\n", true},
		"nobody has to decide": {"gate: model\ndecision-issue: 5\n", false},
		"on no issue":          {"gate: human\n", false},
	} {
		root := demo(t, "\n")
		page := filepath.Join(root, "docs/streams/demo/brief-01-a.md")
		raw, err := os.ReadFile(page)
		if err == nil {
			err = os.WriteFile(page, []byte(strings.Replace(string(raw), "gate: model\n", c.header+link, 1)), 0o644)
		}
		if err != nil {
			t.Fatal(err)
		}
		rep, err := convert.Run(context.Background(), root, convert.Options{Checks: []convert.Rewrite{{Brief: "demo/01", ID: "text", Do: "edit", Edit: convert.Edits{{Old: link}}}}})
		if err != nil {
			t.Fatal(err)
		}
		if len(rep.Edited) == 1 != c.fits {
			t.Errorf("%s: %v %v", name, rep.Edited, rep.Left)
		}
	}
}

// Of two lists that change the same words the later one counts, and what a reader held back before
// it is no longer open.
func TestALaterEditReplacesOneThatWasHeld(t *testing.T) {
	root, dir := demo(t, "\n"), t.TempDir()
	save := func(name string, v any) string {
		raw, err := json.Marshal(v)
		if err == nil {
			err = os.WriteFile(filepath.Join(dir, name), raw, 0o644)
		}
		if err != nil {
			t.Fatal(err)
		}
		return filepath.Join(dir, name)
	}
	type m = map[string]any
	var all []convert.Rewrite
	for _, l := range []struct{ name, new, verdict string }{{"one", "First.", "hold"}, {"two", "Second.", "ok"}} {
		e := m{"brief": "demo/01", "id": "text", "do": "edit", "why": "w", "brief_edit": []m{{"old": "Prose after.", "new": l.new}}}
		list, err := convert.ReadChecks(save(l.name+".json", []m{e}) + "=" + save("review-"+l.name+".json", []m{{"brief": "demo/01", "id": "text", "verdict": l.verdict}}))
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, list...)
	}
	for n, want := range [][3]int{{}, {1, 0, 0}, {0, 1, 1}} {
		rep, err := convert.Run(context.Background(), root, convert.Options{Dry: true, Checks: all[:n]})
		if err != nil {
			t.Fatal(err)
		}
		if got := [3]int{len(rep.Left), len(rep.Edited), len(rep.Replaced)}; got != want {
			t.Errorf("%d lists: %v, want %v", n, got, want)
		}
	}
}

func inTwo(e map[string]any) {
	part := func(id string) map[string]any {
		return map[string]any{"id": id, "class": "host", "run": "make " + id, "expect": e["expect"], "text": id}
	}
	e["do"], e["parts"] = "split", []map[string]any{part("1a"), part("1b")}
	delete(e, "run")
	delete(e, "expect")
}

func ofPart(before, repair map[string]any) {
	inTwo(before)
	repair["id"] = "1a"
}

func intoParts(before, repair map[string]any) {
	before["id"] = "1a"
	inTwo(repair)
}

// Of two texts for one check neither wins in silence: a repair names the list whose entry it replaces.
func TestARepairReplacesOnPurpose(t *testing.T) {
	for name, c := range map[string]struct {
		before, instead string
		change          func(before, repair map[string]any)
		review          string
		want            int // of the repairs, or -1 when the run stops
	}{
		"the only one":            {want: 1},
		"in silence":              {before: "ok", want: -1},
		"on purpose":              {before: "ok", instead: "one", want: 1},
		"instead of another list": {before: "ok", instead: "two", want: -1},
		"instead of nothing":      {instead: "one", want: -1},
		"of one that was refused": {before: "refused", want: 1},
		"a part, in silence":      {before: "ok", change: ofPart, want: -1},
		"a part, on purpose":      {before: "ok", instead: "one", change: ofPart, want: 1},
		"into parts, in silence":  {before: "ok", change: intoParts, want: -1},
		"no word of a repair":     {before: "ok", instead: "one", change: func(_, r map[string]any) { delete(r, "repair") }, want: -1},
		"held back":               {before: "ok", review: "hold", want: 0},
		"mended by its reader":    {before: "ok", review: "fixed", want: -1},
		"mended, on purpose":      {before: "ok", instead: "one", review: "fixed", want: 1},
	} {
		root, dir := demo(t, "\n"), t.TempDir()
		b := load(t, root).ByID["demo/01"]
		src := "| 1 | `" + strings.ReplaceAll(b.Checks[0].Run, "|", `\|`) + "` | exit 0; output is `3` or more | check:ci |"
		save := func(name string, v any) string {
			raw, err := json.Marshal(v)
			if err == nil {
				err = os.WriteFile(filepath.Join(dir, name), raw, 0o644)
			}
			if err != nil {
				t.Fatal(err)
			}
			return filepath.Join(dir, name)
		}
		type m = map[string]any
		entry := func(run string) m {
			return m{"brief": "demo/01", "id": b.Checks[0].ID, "src": src, "do": "command", "class": "host", "run": run, "expect": []m{{"kind": "exit", "op": "==", "value": "0"}}, "why": "it proved NOTHING"}
		}
		var all []convert.Rewrite
		first, repair := entry("go test ./a"), entry("go test ./b")
		repair["repair"], repair["instead_of"] = "Tests that never ran", c.instead
		if c.change != nil {
			c.change(first, repair)
		}
		if c.before != "" {
			list, err := convert.ReadChecks(save("one.json", []m{first}) + "=" + save("review-one.json", []m{{"brief": "demo/01", "id": b.Checks[0].ID, "verdict": c.before}}))
			if err != nil {
				t.Fatal(err)
			}
			all = list
		}
		last := save("last.json", []m{repair})
		if c.review != "" {
			last += "=" + save("review-last.json", []m{{"brief": "demo/01", "id": repair["id"], "verdict": c.review, "entry": entry("go test ./c")}})
		}
		list, err := convert.ReadChecks(last)
		if err != nil {
			t.Fatal(err)
		}
		rep, err := convert.Run(context.Background(), root, convert.Options{Dry: true, Checks: append(all, list...)})
		if (err != nil) != (c.want < 0) {
			t.Errorf("%s: %v", name, err)
		} else if err == nil && (len(rep.Repaired["Tests that never ran"]) != c.want || c.want > 0 && !strings.Contains(rep.String(), fmt.Sprintf("\n- demo/01 check %s: it proved NOTHING", repair["id"]))) {
			t.Errorf("%s: %v %v", name, rep.Repaired, rep.Left)
		}
	}
}

// The words a list holds about another repository, and the reasons behind a neutral question, may
// be private: neither the files nor the printed report may hold them.
func TestNothingPrivateIsWritten(t *testing.T) {
	const secret = "SECRETWORD"
	root := demo(t, "\n")
	opt := convert.Options{
		Answers: []convert.Answer{
			{Repo: "here", Brief: "demo/01", ID: "Q7", Question: "Is it so?", Answer: "It is OPENWORD."},
			{Repo: "there", Brief: "demo/01", ID: "Q8", Question: secret, Answer: secret},
			{Repo: "there", Brief: secret, ID: secret, Question: secret, Answer: secret},
		},
		Checks: []convert.Rewrite{
			{Brief: "demo/01", ID: "Q9", Do: "add", Class: "model", Text: "Look again at it.", Src: "Prose after.", Private: true, Why: secret, Note: secret, Look: secret, Wrong: secret, Repair: secret, Edit: convert.Edits{{New: secret}}},
			{Brief: "demo/01", ID: "Q9", Do: "add", Class: "model", Text: "Look again at it.", Src: "no such words", Private: true, Why: secret},
		},
	}
	if _, err := convert.Run(context.Background(), root, opt); err == nil {
		t.Fatal("answers were taken in a checkout that does not say which repository it is")
	}
	run(t, root, "git", "remote", "add", "origin", "https://github.com/someone/here.git")
	rep, err := convert.Run(context.Background(), root, opt)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Answers != 1 || rep.Elsewhere != 2 || rep.Added != 1 {
		t.Errorf("answers %d, elsewhere %d, added %d", rep.Answers, rep.Elsewhere, rep.Added)
	}
	all := rep.String()
	err = filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			raw, _ := os.ReadFile(p)
			all += p + string(raw)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(all, secret) {
		t.Errorf("private words were written: ...%s...", all[max(0, strings.Index(all, secret)-200):strings.Index(all, secret)])
	}
	if strings.Count(all, "OPENWORD") != 1 {
		t.Error("the answer about this repository is not on its brief once")
	}
}

func TestALaterListMendsAnEarlierOne(t *testing.T) {
	src := "| 2 | Does it read well? | a person says so | gate:human |"
	bad := convert.Rewrite{Brief: "demo/01", ID: "2", Src: src, Do: "command", Class: "ci", Run: "true"}
	good := convert.Rewrite{Brief: "demo/01", ID: "2", Src: src, Do: "person", Class: "human", Run: "cat \"$A\"", Env: "host::A", Look: "Read it."}
	for name, c := range map[string]struct {
		list []convert.Rewrite
		left int
	}{
		"mended":     {[]convert.Rewrite{bad, good}, 0},
		"spoiled":    {[]convert.Rewrite{good, bad}, 1},
		"both wrong": {[]convert.Rewrite{bad, bad}, 2},
		"both right": {[]convert.Rewrite{good, good}, 0},
	} {
		root := demo(t, "\n")
		rep, err := convert.Run(context.Background(), root, convert.Options{Checks: c.list})
		if err != nil {
			t.Fatal(err)
		}
		if len(rep.Left) != c.left {
			t.Errorf("%s: left %v, want %d", name, rep.Left, c.left)
		}
		changes := 0
		for _, e := range load(t, root).ByID["demo/01"].Events {
			if e.Change != nil {
				changes++
			}
		}
		if want := min(1, len(c.list)-c.left); changes != want {
			t.Errorf("%s: %d changes on record, want %d", name, changes, want)
		}
		if got := load(t, root).ByID["demo/01"].Checks[1]; got.Env != "" {
			t.Errorf("%s: a runner is asked for %s, which a person sets", name, got.Env)
		}
	}
}

// What a reader mended is what is taken, whatever the list still says.
func TestTheReadersEntryCounts(t *testing.T) {
	dir := t.TempDir()
	put := func(name, text string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	list := put("list.json", `[{"brief": "a/01", "id": "1", "do": "add", "text": "first", "private": true}]`)
	for name, c := range map[string]struct{ said, text string }{
		"mended":        {`"verdict": "fixed", "entry": {"brief": "a/01", "id": "1", "do": "add", "text": "second"}`, "second"},
		"right":         {`"verdict": "ok", "entry": {"brief": "a/01", "id": "1", "do": "add", "text": "second"}`, "first"},
		"mended before": {`"verdict": "fixed"`, "first"},
		"another check": {`"verdict": "fixed", "entry": {"brief": "a/02", "id": "1", "do": "add", "text": "second"}`, ""},
	} {
		got, err := convert.ReadChecks(list + "=" + put("review.json", `[{"brief": "a/01", "id": "1", `+c.said+`}]`))
		if (err != nil) != (c.text == "") {
			t.Fatalf("%s: %v", name, err)
		}
		if c.text != "" && (got[0].Text != c.text || !got[0].Private) {
			t.Errorf("%s: %+v", name, got[0])
		}
	}
}

// A brief without a decision issue gets one, so that a person has a place to answer.
func TestADecisionIssueIsNamed(t *testing.T) {
	for name, c := range map[string]struct {
		issue     int
		link, had string
		fits      bool
	}{
		"an issue":           {issue: 9, fits: true},
		"no issue":           {},
		"with a link":        {issue: 9, link: "https://github.com/someone/here/issues/9#issuecomment-77"},
		"where one is named": {issue: 9, had: "decision-issue: 3"},
	} {
		root := demo(t, "\n")
		if c.had != "" {
			run(t, root, "sed", "-i", "s/^gate: model$/&\\n"+c.had+"/", "docs/streams/demo/brief-01-a.md")
		}
		rep, err := convert.Run(context.Background(), root, convert.Options{Checks: []convert.Rewrite{{Brief: "demo/01", ID: "issue", Do: "issue", Issue: c.issue, Link: c.link}}})
		if err != nil {
			t.Fatal(err)
		}
		if b := load(t, root).ByID["demo/01"]; (b.DecisionIssue == 9) != c.fits || b.Ruling != "" || strings.Contains(rep.String(), "names issue 9") != c.fits || (len(rep.Left) == 0) != c.fits {
			t.Errorf("%s: %d %q %v %v", name, b.DecisionIssue, b.Ruling, rep.Asked, rep.Left)
		}
	}
}

// What git keeps of a conversion is still a whole one.
func TestAConversionSurvivesACommit(t *testing.T) {
	root := demo(t, "\n")
	empty := filepath.Join(root, "docs/streams/empty")
	if err := os.MkdirAll(empty, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(empty, "README.md"), []byte(strings.Split(readmeText, "| 01 |")[0]), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := convert.Run(context.Background(), root, convert.Options{}); err != nil {
		t.Fatal(err)
	}
	run(t, root, "git", "add", "-A")
	run(t, root, "git", "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false", "commit", "-qm", "convert")
	copied := filepath.Join(t.TempDir(), "copy")
	run(t, root, "git", "clone", "-q", root, copied)
	seen := 0
	for _, s := range load(t, copied).Streams {
		if seen++; !s.Native {
			t.Errorf("%s reads as not converted", s.Path)
		}
	}
	for _, g := range load(t, copied).Gaps {
		if strings.Contains(g.Path, "empty") {
			t.Errorf("%s: %s", g.Path, g.Why)
		}
	}
	if seen < 2 {
		t.Errorf("%d streams", seen)
	}
}

func TestRulings(t *testing.T) {
	const link = "https://github.com/someone/here/issues/9#issuecomment-77"
	for name, c := range map[string]struct {
		issue     int
		link, had string
		fits      bool
	}{
		"a comment on the issue": {9, link, "", true},
		"another issue":          {8, link, "", false},
		"another repository":     {9, "https://github.com/someone/else/issues/9#issuecomment-77", "", false},
		"another host":           {9, "https://github.example/someone/here/issues/9#issuecomment-77", "", false},
		"no comment":             {9, "https://github.com/someone/here/issues/9", "", false},
		"more than a link":       {9, link + "\ngate: model", "", false},
		"a decision issue":       {9, link, "decision-issue: 3", false},
	} {
		root := demo(t, "\n")
		run(t, root, "git", "remote", "add", "origin", "https://github.com/someone/here.git")
		if c.had != "" {
			run(t, root, "sed", "-i", "s/^gate: model$/&\\n"+c.had+"/", "docs/streams/demo/brief-01-a.md")
		}
		rep, err := convert.Run(context.Background(), root, convert.Options{Checks: []convert.Rewrite{{Brief: "demo/01", ID: "ruling", Do: "ruling", Issue: c.issue, Link: c.link}}})
		if err != nil {
			t.Fatal(err)
		}
		b := load(t, root).ByID["demo/01"]
		if got := b.Ruling == link && b.DecisionIssue == 9; got != c.fits || strings.Contains(rep.String(), link) != c.fits && c.had == "" && c.issue == 9 && c.link == link || (len(rep.Left) == 0) != c.fits {
			t.Errorf("%s: %q %d %v %v", name, b.Ruling, b.DecisionIssue, rep.Linked, rep.Left)
		}
	}
}

// An entry that its reader does not let through changes nothing at all, and what it would have
// replaced stands.
func TestHeldEntries(t *testing.T) {
	const (
		row  = "| 1 | `grep -c 'x: \\| y' a/b.go` | exit 0; output is `3` or more | check:ci |"
		page = "docs/streams/demo/README.md"
	)
	write := func(name string, v any) string {
		raw, err := json.Marshal(v)
		p := filepath.Join(t.TempDir(), name)
		if err != nil || os.WriteFile(p, raw, 0o644) != nil {
			t.Fatal(err)
		}
		return p
	}
	type entry = map[string]any
	pass := []entry{{"kind": "exit", "op": "==", "value": "0"}}
	words := func(old, new string) []entry { return []entry{{"old": old, "new": new}} }
	first := write("first.json", []entry{{"brief": "demo/01", "id": "1", "src": row, "do": "command", "class": "ci", "run": "make first", "expect": pass, "why": "w"}})
	later := write("later.json", []entry{
		{"brief": "demo/01", "id": "1", "src": row, "do": "command", "class": "ci", "run": "make later", "expect": pass, "why": "the owner said so", "decision": 7, "brief_edit": words("Prose before.", "With the check.")},
		{"brief": "demo/01", "id": "text", "do": "edit", "why": "the owner said so", "decision": 7, "brief_edit": words("Prose after.", "Alone.")},
		{"brief": "demo/01", "id": "page", "do": "edit", "why": "the owner said so", "decision": 7, "file": page, "brief_edit": words("Prose.", "Page.")},
	})
	for verdict, fits := range map[string]bool{"ok": true, "fixed": true, "hold": false, "reject": false, "": false, "perhaps": false} {
		review := write("review.json", []entry{{"brief": "demo/01", "id": "1", "verdict": verdict}, {"brief": "demo/01", "id": "text", "verdict": verdict}, {"brief": "demo/01", "id": "page", "verdict": verdict}})
		var list []convert.Rewrite
		for _, arg := range []string{first, later + "=" + review} {
			es, err := convert.ReadChecks(arg)
			if err != nil {
				t.Fatal(err)
			}
			list = append(list, es...)
		}
		root := demo(t, "\n")
		rep, err := convert.Run(context.Background(), root, convert.Options{Checks: list})
		if err != nil {
			t.Fatal(err)
		}
		run, all := "make first", ""
		if fits {
			run = "make later"
		}
		if got := load(t, root).ByID["demo/01"].Checks[0].Run; got != run {
			t.Errorf("%q: the check is %q, want %q", verdict, got, run)
		}
		for _, p := range []string{"docs/streams/demo/brief-01-a.md", page} {
			raw, err := os.ReadFile(filepath.Join(root, p))
			if err != nil {
				t.Fatal(err)
			}
			all += string(raw)
		}
		for _, w := range []string{"With the check.", "Alone.", "\nPage.\n"} {
			if strings.Contains(all, w) != fits {
				t.Errorf("%q: %q written is %v", verdict, w, !fits)
			}
		}
		if want := map[bool]int{true: 3}[fits]; len(rep.Decided[7]) != want || strings.Contains(rep.String(), "decision 7: demo/01") != fits || (len(rep.Left) == 3) == fits {
			t.Errorf("%q: decided %v, left %v", verdict, rep.Decided, rep.Left)
		}
	}
}

func TestPages(t *testing.T) {
	const readme = "docs/streams/demo/README.md"
	for name, c := range map[string]struct {
		file, old, new string
		fits           bool
	}{
		"a README":         {readme, "Prose.", "Other prose.", true},
		"a page":           {"docs/a.md", "One line.", "Another line.", true},
		"a table":          {readme, "[B]", "[C]", false},
		"a new row":        {readme, "Prose.", "| 03 | x |", false},
		"the frontmatter":  {readme, "status: active", "status: done", false},
		"a mark":           {"docs/a.md", "One line.", "<!-- decision-gate: demo/01 -->", false},
		"the state":        {"docs/a.md", "One line.", "**Status:** approved", false},
		"words not there":  {"docs/a.md", "No line.", "x", false},
		"a page not there": {"docs/b.md", "One line.", "x", false},
		"a brief":          {"docs/streams/demo/brief-02-b.md", "brief: demo/02", "x", false},
		"outside docs":     {"docs/../a.md", "One line.", "x", false},
		"not a page":       {"docs/a.yaml", "One line.", "x", false},
	} {
		root := demo(t, "\n")
		for _, p := range []string{"docs/a.md", "a.md", "docs/a.yaml"} {
			if err := os.WriteFile(filepath.Join(root, p), []byte("# A\n\nOne line.\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		rep, err := convert.Run(context.Background(), root, convert.Options{Checks: []convert.Rewrite{{Brief: "demo/01", ID: "page", Do: "edit", File: c.file, Edit: convert.Edits{{Old: c.old, New: c.new}}}}})
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := os.ReadFile(filepath.Join(root, c.file))
		if strings.Contains(string(raw), c.new) != c.fits || (len(rep.Left) == 0) != c.fits {
			t.Errorf("%s: %v\n%s", name, rep.Left, raw)
		}
	}
}

func TestDeliveryNames(t *testing.T) {
	for command, want := range map[string]string{
		"git show $DELIVERY_BASE:f": "git show $ASSAY_DELIVERY_BASE_SHA:f",
		`x --consumers --delivery "${DELIVERY_SHA:?which}" --base "$DELIVERY_BASE"`:        `x --consumers --delivery "${ASSAY_DELIVERY_SHA:?which}" --base "$ASSAY_DELIVERY_BASE_SHA"`,
		`git diff "$DELIVERY_BASE" "$DELIVERY_HEAD"; echo "$DELIVERY_BASE_X"`:              `git diff "$ASSAY_DELIVERY_BASE_SHA" "$ASSAY_DELIVERY_SHA"; echo "$DELIVERY_BASE_X"`,
		`test "$(git rev-parse HEAD)" = "$DELIVERY_HEAD" && x --delivery "$DELIVERY_HEAD"`: "",
		`x --consumers --base "$DELIVERY_BASE"`:                                            "",
		`git -C ../far show "$DELIVERY_BASE:f"`:                                            "",
		`DELIVERY_BASE=1; echo "$DELIVERY_BASE"`:                                           "",
		`echo "$MY_DELIVERY_BASE"`:                                                         "",
	} {
		for _, state := range []string{"verified", "done"} {
			root := demoOf(t, "\n", command)
			run(t, root, "sed", "-i", "s/| verified |/| "+state+" |/", "docs/streams/demo/README.md")
			rep, err := convert.Run(context.Background(), root, convert.Options{})
			if err != nil {
				t.Fatal(err)
			}
			b, changes := load(t, root).ByID["demo/01"], 0
			for _, e := range b.Events {
				if c := e.Change; c != nil && c.New == b.Checks[0].Hash() && c.Why != "" {
					changes++
				}
			}
			expect := cmp.Or(want, command)
			if state == "done" {
				expect = command
			}
			if moved := expect != command; b.Checks[0].Run != expect || changes != map[bool]int{true: 1}[moved] || (len(rep.Renamed) == 1) != moved || (b.State.Result["1"].Result == fact.Pass) == moved {
				t.Errorf("%s, %s (%s): %q, %d changes, %v", command, state, b.State.Status, b.Checks[0].Run, changes, b.State.Result["1"])
			}
		}
	}
}

// What a list and the rules both change is one change, from the brief's own check to the last form.
func TestRulesAfterLists(t *testing.T) {
	const row = "| 1 | `grep -c 'x: \\| y' a/b.go` | exit 0; output is `3` or more | check:ci |"
	entry := convert.Rewrite{Brief: "demo/01", ID: "1", Src: row, Do: "command", Class: "host", Expect: []fact.Expect{{Kind: "exit", Op: "==", Value: "0"}}, Why: "w"}
	for name, c := range map[string]struct {
		run, want, env string
		repos          []string
		left           int
	}{
		"delivery":     {run: "x $DELIVERY_BASE", want: "x $ASSAY_DELIVERY_BASE_SHA"},
		"database":     {run: "x $ASSAY_TEST_POSTGRES_DSN", want: "x $ASSAY_TEST_POSTGRES_DSN", env: "service:disposable-postgres:ASSAY_TEST_POSTGRES_DSN"},
		"in our place": {run: "x", repos: []string{"someone/here"}, want: `grep -c 'x: | y' a/b.go`, left: 1},
	} {
		root := demo(t, "\n")
		run(t, root, "git", "remote", "add", "origin", "https://github.com/someone/here.git")
		entry.Run, entry.Repos = c.run, c.repos
		rep, err := convert.Run(context.Background(), root, convert.Options{Checks: []convert.Rewrite{entry}})
		if err != nil {
			t.Fatal(err)
		}
		b, changes := load(t, root).ByID["demo/01"], 0
		for _, e := range b.Events {
			if e.Change != nil && e.Change.New == b.Checks[0].Hash() {
				changes++
			}
		}
		if got := b.Checks[0]; got.Run != c.want || got.Env != c.env || changes != 1-c.left || len(rep.Left) != c.left {
			t.Errorf("%s: %+v, %d changes, left %v", name, got, changes, rep.Left)
		}
	}
}

// What asks more of a verified brief waits on its page, and takes no pass from it.
func TestVerifiedKeepsItsPasses(t *testing.T) {
	const src = "| 1 | `grep -c 'x: \\| y' a/b.go` | exit 0; output is `3` or more | check:ci |"
	for status, later := range map[string]bool{"verified": true, "implemented": false} {
		root := demo(t, "\n")
		if !later {
			readme := filepath.Join(root, "docs/streams/demo/README.md")
			raw, err := os.ReadFile(readme)
			if err == nil {
				err = os.WriteFile(readme, []byte(strings.Replace(string(raw), "verified", status, 1)), 0o644)
			}
			if err := errors.Join(err, os.Remove(filepath.Join(root, "docs/streams/verify-outcomes.jsonl"))); err != nil {
				t.Fatal(err)
			}
		}
		if got := load(t, root).ByID["demo/01"].State.Status; string(got) != status {
			t.Fatalf("it is %s", got)
		}
		exit := fact.Expect{Kind: "exit", Op: "==", Value: "0"}
		rep, err := convert.Run(context.Background(), root, convert.Options{Checks: []convert.Rewrite{
			{Brief: "demo/01", ID: "1", Src: src, Do: "expect", Class: "ci", Run: "go test ./x", Expect: []fact.Expect{exit}, Why: "It counts them.", Later: true},
			{Brief: "demo/01", ID: "F1", Do: "add", Class: "model", Text: "Is the fault caught?", Faults: []string{"1"}, Why: "because"}}})
		if err != nil || len(rep.Left)+len(rep.Unplanted) > 0 {
			t.Fatal(status, err, rep.Left, rep.Unplanted)
		}
		b := load(t, root).ByID["demo/01"]
		page, err := os.ReadFile(filepath.Join(root, b.Path))
		if err != nil {
			t.Fatal(err)
		}
		if there := strings.Contains(string(page), "Is the fault caught?") && strings.Contains(string(page), "go test ./x"); (len(rep.Next) == 2) != later || !there {
			t.Errorf("%s: %q waits; both on the page: %v", status, rep.Next, there)
		}
		if i := slices.IndexFunc(b.Checks, func(c fact.Check) bool { return c.ID == "1" }); (b.Checks[i].Run == "go test ./x") == later || slices.ContainsFunc(b.Checks, func(c fact.Check) bool { return c.ID == "F1" }) == later {
			t.Errorf("%s: %+v", status, b.Checks)
		}
	}
}
