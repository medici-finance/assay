package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/gitcore"
)

// Only the line coordinates match D. The synthetic tree must never qualify
// through the production entry point.
func controlFixture(t *testing.T) (string, string, []controlInput) {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	vfGit(t, root, vfMailHuman, "init", "-q")
	vfGit(t, root, vfMailHuman, "remote", "add", "origin", "https://github.com/"+adoptRepo+".git")
	lines := func(n int, body map[int]string) string {
		src := make([]string, n)
		src[0] = "package refresh"
		for i, s := range body {
			src[i-1] = s
		}
		return strings.Join(src, "\n") + "\n"
	}
	inputs := controlInputs()
	for _, in := range inputs {
		text := "package refresh\n// " + in.Path + "\n"
		switch in.Path {
		case controlCoordinator:
			text = lines(320, map[int]string{
				3: "import (", 4: "\t\"context\"", 5: "\t\"errors\"", 8: ")",
				12: "type Coordinator struct {", 21: "}", 37: "func read() {", 38: "if c==nil {", 39: "return", 40: "}",
				65: "\t\treturn c.release(ctx, a, q, caller, r, State{}, nil)",
				79: "key := FillKey{ConfigEpoch: caller.ConfigEpoch, PolicyClass: caller.PolicyClass}",
				80: "f(Demand{CallerID: caller.ID, Limits: caller.Limits})", 81: "\tif err != nil {", 82: "}",
				110: "\t\tresult, err = c.release(ctx, a, q, caller, result.Result, State{Reason: result.Reason, RetryAt: result.RetryAt}, err)",
				119: "\tif ticket.Joined {", 121: "}", 123: "fillCtx, cancel := context.WithTimeout(c.lifetime, caller.Limits.FillTimeout)",
				257: "\tqualifiedPopulation := scan.Complete || scan.NotModified", 282: "\tcomplete.Update = &update",
				311: "\tif err := c.authority.Authorize(ctx, caller, q.Scope); err != nil {", 312: "\t\treturn held(q, mirror.Permission), errors.Join(cause, err)", 313: "\t}", 320: "}",
			})
		case controlGate:
			text = lines(82, map[int]string{5: "func completion() {",
				72: "\tif err := c.Authority.Authorize(ctx, c.Caller, q.Scope); err != nil {", 73: "\t\treturn held(q, mirror.Permission), err", 74: "\t}",
				78: "\tif err := ctx.Err(); err != nil {", 79: "\t\treturn held(q, mirror.Transport), err", 80: "\t}", 82: "}"})
		}
		file := filepath.Join(root, in.Path)
		if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
			t.Fatal(err)
		}
		putFile(t, file, text)
	}
	putFile(t, filepath.Join(root, "STATUS.md"), "also covered\n")
	vfCommit(t, root, vfMailHuman)
	rev := vfRev(t, root, "HEAD")
	repo := ordinaryGitCore(root)
	if repo.err != nil {
		t.Fatal(repo.err)
	}
	for i := range inputs {
		inputs[i].Blob, err = repo.repo.TreeishID(rev, inputs[i].Path)
		if err != nil {
			t.Fatal(err)
		}
	}
	return root, rev, inputs
}

func TestAdoptControlsManifest(t *testing.T) {
	// Independent digest of the ordered "path SP blob LF" rows in the proposal.
	var pinned strings.Builder
	for _, in := range controlInputs() {
		_, _ = fmt.Fprintf(&pinned, "%s %s\n", in.Path, in.Blob)
	}
	if fmt.Sprintf("%x", sha256.Sum256([]byte(pinned.String()))) != "d848b94cdff7821f72b750ebd68e27dff4379a3af15fa977b06d7911556a6bb8" {
		t.Fatal("delivery input list drift")
	}
	root, rev, inputs := controlFixture(t)
	if _, err := controlDelivery(root); err == nil {
		t.Fatal("production accepted a fixture")
	}
	if _, err := controlPlanAt(root, rev, controlInputs()); err == nil {
		t.Fatal("synthetic blobs matched D")
	}
	if len(inputs) != 7 {
		t.Fatal("incomplete input set")
	}
	for i := range inputs {
		bad := slices.Clone(inputs)
		bad[i].Blob = strings.Repeat("f", 40)
		if _, err := controlPlanAt(root, rev, bad); err == nil {
			t.Fatalf("wrong input %d accepted", i)
		}
	}
	plan, err := controlPlanAt(root, rev, inputs)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(plan.manifest)
	if err != nil {
		t.Fatal(err)
	}
	again, err := controlPlanAt(root, rev, inputs)
	if err != nil || !again.matches(raw) || again.matches(append(raw, '\n')) {
		t.Fatalf("noncanonical manifest: %v", err)
	}
	names := strings.Fields("publish coalesce partial epoch allowance lifetime fallback dependency race hit caller completion deadline leave raw-os raw-syscall hex-os octal-syscall")
	rows := []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 11, 11, 11, 11, 11, 12, 12, 12, 12}
	changed := []string{"_ = update", "controlJoin.Do", "scan.Complete = true", "PolicyClass: caller.PolicyClass", "CallerID: caller.AdmissionID", "context.WithTimeout(ctx,", "errors.Is(err, ErrHeld)", "database/sql", "runtime.KeepAlive", "return present(r, q, State{}), nil", "", "", "", "", "`os`", "`syscall`", "\"\\x6f\\x73\"", "\"\\163\\171\\163\\143\\141\\154\\154\""}
	removed := map[int]string{0: "complete.Update = &update", 3: "ConfigEpoch:", 4: "CallerID: caller.ID,", 5: "context.WithTimeout(c.lifetime", 10: "c.authority.Authorize", 11: "c.Authority.Authorize", 12: "ctx.Err()", 13: "result, err = c.release"}
	pairs := plan.manifest.Pairs
	if len(pairs) != len(names) {
		t.Fatalf("got %d pairs", len(pairs))
	}
	seen := map[string]bool{}
	repo := ordinaryGitCore(root)
	clean, err := repo.repo.TreeEntries(rev, true, false)
	if err != nil {
		t.Fatal(err)
	}
	for i, pair := range pairs {
		t.Run(names[i], func(t *testing.T) {
			if pair.Row != rows[i] || pair.Variant != names[i] || seen[pair.Tree] || pair.Tree == plan.manifest.Clean {
				t.Fatalf("wrong or repeated pair: %+v", pair)
			}
			seen[pair.Tree] = true
			src := plan.sources[i]
			if controlBlob(src) != pair.After {
				t.Fatal("wrong output blob")
			}
			if _, err := parser.ParseFile(token.NewFileSet(), pair.Path, src, 0); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(src, changed[i]) || (removed[i] != "" && strings.Contains(src, removed[i])) {
				t.Fatal("wrong source change")
			}
			swapped := slices.Clone(pairs)
			swapped[i] = pairs[(i+1)%len(pairs)]
			for _, tamper := range [][]controlPair{
				slices.Delete(slices.Clone(pairs), i, i+1),
				slices.Insert(slices.Clone(pairs), i, pair), swapped,
			} {
				m := plan.manifest
				m.Pairs = tamper
				b, err := json.Marshal(m)
				if err != nil || plan.matches(b) {
					t.Fatal("accepted altered manifest")
				}
			}
			tree := slices.Clone(clean)
			idx := slices.IndexFunc(tree, func(e gitcore.TreeEntry) bool { return e.Path == pair.Path })
			if idx < 0 {
				if pair.Before != "" {
					t.Fatal("missing input")
				}
				tree = append(tree, gitcore.TreeEntry{Mode: "100644", Path: pair.Path, Hash: pair.After})
			} else {
				if pair.Before != tree[idx].Hash {
					t.Fatal("wrong preimage")
				}
				tree[idx].Hash = pair.After
			}
			if !plan.matchesSide(i, true, tree) || plan.matchesSide(i, false, tree) || !plan.matchesSide(i, false, clean) || plan.matchesSide(i, true, clean) {
				t.Fatal("sides not distinct")
			}
			for j := range tree {
				bad := slices.Clone(tree)
				bad[j].Hash = strings.Repeat("1", 40)
				if plan.matchesSide(i, true, bad) {
					t.Fatalf("extra change: %s", tree[j].Path)
				}
				bad[j] = tree[j]
				bad[j].Mode = "100755"
				if plan.matchesSide(i, true, bad) {
					t.Fatalf("mode change: %s", tree[j].Path)
				}
			}
			extra := gitcore.TreeEntry{Path: "forgeread/refresh/extra.go", Mode: "100644", Hash: tree[0].Hash}
			if plan.matchesSide(i, true, append(tree, extra)) || plan.matchesSide(i, true, tree[1:]) {
				t.Fatal("added or missing file")
			}
			if plan.matchesSide(i, true, append(tree, tree[0])) {
				t.Fatal("duplicate file")
			}
		})
	}
	if plan.matchesSide(-1, false, clean) || plan.matchesSide(len(pairs), true, clean) {
		t.Fatal("nonexistent variant")
	}
}

const controlRaceExample = `WARNING: DATA RACE
Write at 0x1234 by goroutine 12:
  refresh.(*Coordinator).Read.func1.1()
      /fixture/coordinator.go:50 +0x32
Previous write at 0x1234 by goroutine 13:
  refresh.(*Coordinator).Read.func1.2()
      /fixture/coordinator.go:55 +0x32
Goroutine 12 (running) created at:
  refresh.(*Coordinator).Read.func1()
      /fixture/coordinator.go:48 +0x100
Goroutine 13 (finished) created at:
  refresh.(*Coordinator).Read.func1()
      /fixture/coordinator.go:53 +0x123
race detected during execution of test
`

func fixtureEvents(t *testing.T, s controlStep) string {
	t.Helper()
	var b strings.Builder
	emit := func(action, name, output string) {
		raw, err := json.Marshal(controlEvent{action, refreshModule, name, output})
		if err != nil {
			t.Fatal(err)
		}
		b.Write(raw)
		b.WriteByte('\n')
	}
	fault := s.Side == "fault"
	emit("start", "", "")
	test := controlTest(s.Row)
	if s.Row == 9 {
		for _, name := range strings.Fields("Boundary JoinedFlow SharedGate MixedDemandBackoff ReleaseAfterLeave FailureBackoff ScopeEpochs FairBudgets WaiterCancel GateFence ReleaseAuthority OwnerDeadline AdmissionDenial Observations ReadDeadline") {
			name = "TestRefresh" + name
			emit("run", name, "")
			if fault && name == "TestRefreshJoinedFlow" {
				emit("output", name, controlRaceExample)
				emit("fail", name, "")
			} else {
				emit("pass", name, "")
			}
		}
	} else {
		emit("run", test, "")
		subtests := strings.Fields(map[int]string{
			1: "false true completion-clock", 2: "read-commit/joined-requery", 3: "false true", 4: "access config policy-class policy-epoch admission source", 5: "window-budget", 7: "missing takeover", 11: "completion-deadline/cancel completion-deadline/deadline after-leave/admission after-leave/caller after-leave/epoch after-leave/deadline after-leave/freshness joined completion fresh-caller fresh-admission fresh-epoch hit-observer/admission hit-observer/freshness authority-age/caller authority-age/admission",
		}[s.Row])
		sites := controlSites(s.Variant)
		report := func(n string, site controlSite) {
			file := "coordinator_test.go"
			if site.line == 36 {
				file = "boundary_test.go"
			}
			extra := ""
			if strings.HasSuffix(site.message, ":") {
				extra = " {Fulfilled:true Records:[one]} <nil>"
			}
			switch site.line {
			case 421:
				extra = " {Fulfilled:false Records:[]} <nil>"
			case 1499:
				extra = " {Fulfilled:false} <nil> calls=1"
			case 1238, 1645:
				extra = " {Fulfilled:false} refresh: caller quota unavailable"
			case 1411:
				extra = " " + site.facts[0] + "<nil> fulfilled=true rows=1"
			}
			emit("output", n, fmt.Sprintf("    %s:%d: %s%s\n", file, site.line, site.message, extra))
		}
		parents := map[string]bool{}
		for _, sub := range subtests {
			if parent, _, ok := strings.Cut(sub, "/"); ok {
				if _, seen := parents[parent]; !seen {
					emit("run", test+"/"+parent, "")
				}
				_, bad := sites[sub]
				parents[parent] = parents[parent] || bad && fault
			}

			name := test + "/" + sub
			emit("run", name, "")
			if site, ok := sites[sub]; ok && fault {
				report(name, site)
				emit("fail", name, "")
			} else {
				emit("pass", name, "")
			}
		}
		for parent, fail := range parents {
			action := "pass"
			if fail {
				action = "fail"
			}
			emit(action, test+"/"+parent, "")
		}
		if site, ok := sites[""]; ok && fault {
			report(test, site)
		}
		if fault {
			emit("fail", test, "")
		} else {
			emit("pass", test, "")
		}
	}
	if fault {
		emit("fail", "", "")
	} else {
		emit("pass", "", "")
	}
	return b.String()
}

func fixtureLog(t *testing.T, s controlStep) controlLog {
	t.Helper()
	l := controlLog{Step: s}
	if s.Side == "base" {
		l.Exit = 42
		return l
	}
	if s.Row == 10 {
		l.Stdout = []byte("summary: 3 corroborated, 0 disproved, 2 unchecked, 0 brief(s) claiming nothing\n")
		return l
	}
	fault := s.Side == "fault"
	ok := "ok  \t" + refreshModule + "\t0.1s\n"
	switch {
	case s.Kind == "events":
		if fault {
			l.Exit = 1
		}
		l.Stdout = []byte(fixtureEvents(t, s))
	case s.Kind == "compile":
	case s.Kind == "fixtures":
		l.Stdout = []byte("--- PASS: TestEnvImportRows (0.00s)\n--- PASS: TestEnvImportFailures (0.00s)\nPASS\nok\n")
	case s.Kind == "environment" || s.Row == 12:
		l.Stdout = []byte("0\n")
		if fault && s.Kind != "environment" {
			name := "os"
			if strings.HasSuffix(s.Variant, "syscall") {
				name = "syscall"
			}
			l.Stdout = []byte("1\n")
			l.Exit = 1
			l.Stderr = []byte("forgeread/refresh/control_import.go:3:8: forbidden import " + name + "\n")
			if s.Kind == "original" {
				l.Stderr = append(l.Stderr, "exit status 1\n"...)
			}
		}
	case s.Kind == "ordinary":
		l.Stdout = []byte(ok)
	case s.Row == 9:
		l.Stdout = []byte(ok)
		if fault {
			l.Exit = 1
			l.Stdout = []byte(controlRaceExample + "FAIL\t" + refreshModule + "\t1s\n")
		}
	case fault:
		l.Exit = 1
	default:
		l.Stdout = []byte("--- PASS: " + controlTest(s.Row) + " (0.00s)\n")
		if s.Row == 8 {
			l.Stdout = append(l.Stdout, ok...)
		}
	}
	return l
}

func controlExample(t *testing.T) controlAuthority {
	a, d := controlsFixture(t)
	c := controlAuthority{record: a, definition: d, approved: adoptDate(9), base: adoptFacts{readable: true}, head: adoptFacts{true, true, true}}
	c.plan.manifest.Pairs = controlVariants()
	c.plan.manifest.Clean = strings.Repeat("a", 64)
	for i := range c.plan.manifest.Pairs {
		c.plan.manifest.Pairs[i].Tree = fmt.Sprintf("%064x", i+1)
	}
	return c
}
func sampleControls(t *testing.T, c controlAuthority, n int) (containerAttestation, controlProof) {
	t.Helper()
	att := containerAttestation{version: 1, repo: adoptRepo, brief: adoptPath, issue: strconv.Itoa(123 + n), source: c.record.head, run: strings.Repeat(strconv.Itoa(n+1), 64), model: []string{"claude-opus-4", "gpt-5"}[n], tier: []string{"strong", "any"}[n]}
	p := controlProof{Binding: controlBinding(c.record, att), Timeout: int64(time.Minute), Cache: "sha256:" + strings.Repeat("7", 64)}
	for _, s := range c.steps() {
		l := fixtureLog(t, s)
		p.record(s, l.Exit, l.Stdout, l.Stderr)
	}
	return att, p
}

func TestAdoptControlsSignals(t *testing.T) {
	c := controlExample(t)
	a, p := sampleControls(t, c, 0)
	if _, err := c.evaluate(a, p.Cache, p); err != nil {
		t.Fatal(err)
	}
	for i, l := range p.Logs {
		if l.Step.Side == "head" || l.Step.Side == "base" {
			continue
		}
		t.Run(l.Step.Variant+"/"+l.Step.Side+"/"+l.Step.Kind, func(t *testing.T) {
			if !controlSignal(l) {
				t.Fatal("signal not recognized")
			}
			broken := l
			broken.Exit = 2
			if controlSignal(broken) {
				t.Fatal("tool failure accepted")
			}
			broken = l
			broken.Stderr = []byte("panic: unrelated\n")
			if controlSignal(broken) {
				t.Fatal("unrelated failure accepted")
			}
			if l.Step.Kind == "events" {
				for _, s := range []string{string(l.Stdout[:len(l.Stdout)-2]), string(l.Stdout) + string(l.Stdout), strings.Replace(string(l.Stdout), "start", "skip", 1), strings.ReplaceAll(string(l.Stdout), "TestRefresh", "TestOther")} {
					broken = l
					broken.Stdout = []byte(s)
					if controlSignal(broken) {
						t.Fatal("malformed, missing or replayed events accepted")
					}
				}
				other := l.Step
				other.Side = map[string]string{"clean": "fault", "fault": "clean"}[other.Side]
				broken = l
				broken.Stdout = fixtureLog(t, other).Stdout
				if controlSignal(broken) {
					t.Fatal("swapped logs")
				}
			}
			if l.Step.Side == "fault" && l.Step.Kind == "original" {
				broken = l
				broken.Exit = 0
				if controlSignal(broken) {
					t.Fatal("surviving fault accepted")
				}
			}
			q := p
			q.Logs = slices.Clone(p.Logs)
			q.Logs[i] = p.Logs[i-1]
			if _, err := c.evaluate(a, p.Cache, q); err == nil {
				t.Fatal("replayed log accepted")
			}
		})
	}
}

func TestAdoptControlsSpecialCases(t *testing.T) {
	c := controlExample(t)
	_, p := sampleControls(t, c, 0)
	for _, l := range p.Logs {
		if l.Step.Side != "fault" {
			continue
		}
		switch l.Step.Row {
		case 9:
			if l.Step.Kind == "events" {
				for _, bad := range []string{"coordinator.go:50", "coordinator.go:55", "coordinator.go:48", "coordinator.go:53", "WARNING: DATA RACE"} {
					q := l
					q.Stdout = bytes.ReplaceAll(q.Stdout, []byte(bad), []byte("wrong"))
					if controlSignal(q) {
						t.Fatal("wrong race site", bad)
					}
				}
			} else {
				l.Exit = 2
				if controlSignal(l) {
					t.Fatal("missing race prerequisite")
				}
			}
		case 11:
			if l.Step.Kind != "events" {
				continue
			}
			q := l
			q.Stdout = bytes.ReplaceAll(q.Stdout, []byte("coordinator_test.go:"), []byte("other_test.go:"))
			if controlSignal(q) {
				t.Fatal("unrelated exposure", q.Step.Variant)
			}
		case 12:
			if l.Step.Kind == "direct" || l.Step.Kind == "original" {
				for _, wrong := range []string{"3:8", "control_import.go", "forbidden import"} {
					q := l
					q.Stderr = bytes.ReplaceAll(q.Stderr, []byte(wrong), []byte("wrong"))
					if controlSignal(q) {
						t.Fatal("wrong import diagnostic", wrong)
					}
				}
			}
		}
	}
}

func TestAdoptControlsParent(t *testing.T) {
	c := controlExample(t)
	a, p := sampleControls(t, c, 0)
	facts, err := c.evaluate(a, p.Cache, p)
	if err != nil {
		t.Fatal(err)
	}
	for i, f := range facts.parent {
		if (i == 9 && f != baseRed) || (i != 9 && f != baseUnproven) {
			t.Fatalf("historical status %d %s", i, f)
		}
	}
	b, h := p.Logs[0], p.Logs[len(p.Logs)-3]
	for _, bad := range []adoptFacts{{}, {true, true, false}, {true, false, true}} {
		if controlParent(bad, c.head, b, h) || controlParent(c.base, bad, b, h) {
			t.Fatal("incorrect declaration state")
		}
	}
	for _, exit := range []int{0, 1, 2} {
		q := b
		q.Exit = exit
		if controlParent(c.base, c.head, q, h) {
			t.Fatal("wrong parent exit")
		}
	}
	for _, text := range []string{"", "error", "summary: 0 corroborated, 0 disproved, 0 unchecked, 0 brief(s) claiming nothing\n"} {
		q := h
		q.Stdout = []byte(text)
		if controlParent(c.base, c.head, b, q) {
			t.Fatal("missing consumer corroboration")
		}
	}
	h.Exit = 2
	if controlParent(c.base, c.head, b, h) {
		t.Fatal("failed audit accepted")
	}
}

func TestAdoptControlsRuns(t *testing.T) {
	c := controlExample(t)
	var runs [2]controlFacts
	for n := range runs {
		a, p := sampleControls(t, c, n)
		packed, err := p.packed()
		if err != nil {
			t.Fatal(err)
		}
		q, err := unpackControls(packed)
		if err != nil {
			t.Fatal(err)
		}
		f, err := c.evaluate(a, p.Cache, q)
		if err != nil {
			t.Fatal(err)
		}
		runs[n] = f
		tampered := p
		tampered.Logs = slices.Clone(p.Logs)
		tampered.Logs[1].Digest = strings.Repeat("f", 64)
		if _, err := c.evaluate(a, p.Cache, tampered); err == nil {
			t.Fatal("corrupt log digest")
		}
		if _, err := unpackControls(packed + "a"); err == nil {
			t.Fatal("trailing bytes")
		}
		for i := range p.Logs {
			q := p
			q.Logs = slices.Delete(slices.Clone(p.Logs), i, i+1)
			if _, err := c.evaluate(a, p.Cache, q); err == nil {
				t.Fatal("missing invocation", i)
			}
		}
		a.source = adoptParent
		if _, err := c.evaluate(a, p.Cache, p); err == nil {
			t.Fatal("source moved")
		}
	}
	x, y := runs[0], runs[1]
	if !independentControls(x, y) || !independentControls(y, x) {
		t.Fatal("independent mixed-tier proofs rejected")
	}
	both := y
	both.verifier.tier = "strong"
	if !independentControls(x, both) {
		t.Fatal("two strong proofs rejected")
	}
	for _, tier := range []string{"", "weak", "ANY", "any "} {
		invalid := y
		invalid.verifier.tier = tier
		if c.record.admits(invalid.verifier) || independentControls(x, invalid) {
			t.Fatalf("unexpected tier %q", tier)
		}
	}
	for _, mode := range []string{"same", "weak", "replayed", "mixed", "missing", "rewritten"} {
		a, b := x, y
		switch mode {
		case "same":
			b.verifier.model = a.verifier.model
		case "weak":
			a.verifier.tier = "any"
			b.verifier.tier = "any"
		case "replayed":
			b.verifier.run = a.verifier.run
		case "mixed":
			b.verifier.source = adoptParent
		case "missing":
			b.detected[2] = false
		case "rewritten":
			b.parent[0] = baseRed
		}
		if independentControls(a, b) {
			t.Fatal(mode)
		}
	}
}
