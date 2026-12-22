package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Exercise the actual CLI on local Git history and synthetic admission and approval.
func hostComparison(t *testing.T, pattern string) (transitionFixture, []string, string) {
	t.Helper()
	return hostComparisonAt(t, pattern, nil, nil)
}

// hostComparisonAt is hostComparison over a fixture built with merge flags
// (see contextHistoryFixture) and a further per-stage brief edit.
func hostComparisonAt(t *testing.T, pattern string, merge []bool, extra func(stage, body string) string) (transitionFixture, []string, string) {
	t.Helper()
	isolateGit(t)
	t.Setenv("GIT_CONFIG_COUNT", "0")
	c := newContainerFixture(t)
	f := contextFixture(t, merge, func(stage, body string) string {
		switch stage {
		case "original":
			body = strings.Replace(body, "`true`", "`grep -q '"+pattern+"' "+vfBriefRel+"`", 1)
		case "delivery":
			body = strings.Replace(body, "## Verify", "live delivery\n\n## Verify", 1)
			body = strings.Replace(body, "| 3 | `printf supplemental` | exit 0 |\n", "", 1)
		}
		if extra != nil {
			body = extra(stage, body)
		}
		return body
	})
	vfGit(t, f.root, vfMailVerifier, "config", "user.name", vfRunner)
	vfGit(t, f.root, vfMailVerifier, "config", "user.email", vfMailVerifier)
	vfGit(t, f.root, vfMailVerifier, "update-ref", "refs/remotes/origin/main", f.amendment)
	putFile(t, c.check, hostReceipt(f))
	t.Setenv("DESK_LOOP", "verify-desk")
	record := filepath.Join(t.TempDir(), "record")
	putFile(t, record, f.descriptor+"\n")
	log := filepath.Join(canonicalPath(t.TempDir()), "base")
	return f, []string{"--root", f.root, "--brief", f.path, "--acceptance-record", record, "--acceptance-forge", "--fail-first", "--delivering-commit", f.delivery, "--base", f.base, "--base-log", log}, log
}

// hostReceipt is the strong same-repository admission of the fixture's head.
func hostReceipt(f transitionFixture) string {
	return strings.Replace(checkJSON(1, fixtureRun, f.amendment, vfBriefRel, "m"), "example-org/one", rlRepo, 1)
}

// withoutFlag drops a flag and its value from an argument list.
func withoutFlag(args []string, flag string) []string {
	var out []string
	for i := 0; i < len(args); i++ {
		if args[i] == flag {
			i++
			continue
		}
		out = append(out, args[i])
	}
	return out
}

// refusedBeforeRows asserts a could-not-run exit naming want, with the brief
// unchanged and no baseline log directory: nothing ran.
func refusedBeforeRows(t *testing.T, f transitionFixture, before, log string, args []string, want string) {
	t.Helper()
	// A run that wrongly proceeds must not leave its log or evidence for the
	// next case: each case then fails only for its own guard.
	t.Cleanup(func() {
		if err := os.RemoveAll(log); err != nil {
			t.Error(err)
		}
		if getFile(t, f.path) != before {
			putFile(t, f.path, before)
		}
	})
	result, diag := captureVerifyrunOut(t, args)
	if result.code != verifyrunExitCouldNot || !strings.Contains(diag, want) {
		t.Fatalf("exit %d, want %d naming %q: %s", result.code, verifyrunExitCouldNot, want, diag)
	}
	if _, err := os.Stat(log); !os.IsNotExist(err) {
		t.Fatalf("a baseline ran before the refusal (%v): %s", err, diag)
	}
	if getFile(t, f.path) != before {
		t.Fatal("run produced evidence")
	}
}

// regression: #9386
func TestProtectedHostBaseline(t *testing.T) {
	f, args, log := hostComparison(t, "^live delivery$")
	result, diag := captureVerifyrunOut(t, args)
	if result.code != 0 {
		t.Fatalf("exit %d: %s", result.code, diag)
	}
	body := getFile(t, f.path)
	for _, want := range []string{f.history, f.descriptor, "base=" + ffShort(f.base) + " red", "delivering=" + ffShort(f.delivery), "output=sha256:", "log=row-000001.log", "sh check.sh --no-pull", "head=" + f.amendment} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %q in %s", want, body)
		}
	}
	if _, err := os.Stat(filepath.Join(log, "row-000001.log")); err != nil {
		t.Fatal(err)
	}
}

// A merge delivery compares against its first parent, which differs from the
// merge base the Verification-Table marker records.
// regression: #9386
func TestProtectedHostBaselineMerge(t *testing.T) {
	f, args, log := hostComparisonAt(t, "^live delivery$", []bool{false, false, true}, nil)
	parent := vfRev(t, f.root, f.delivery+"^1")
	if parent == f.base {
		t.Fatal("fixture delivery's first parent is the marker base")
	}
	before := getFile(t, f.path)
	refusedBeforeRows(t, f, before, log, args, "exact first parent")
	a := withoutFlag(args, "--base")
	a = append(a, "--base", parent)
	result, diag := captureVerifyrunOut(t, a)
	if result.code != 0 || !strings.Contains(getFile(t, f.path), "base="+ffShort(parent)+" red") {
		t.Fatalf("exit %d: %s", result.code, diag)
	}
}

func TestProtectedHostBaselineRefusals(t *testing.T) {
	f, args, log := hostComparison(t, "^live delivery$")
	before := getFile(t, f.path)
	for _, tc := range []struct{ name, flag, value, want string }{
		{"partial", "--rows", "1", "complete approved transition"},
		{"wrong delivery", "--delivering-commit", f.amendment, "exact first parent"},
		{"wrong base", "--base", f.delivery, "exact first parent"},
		{"no logs", "--base-log", "", "--base-log"},
		{"log in checkout", "--base-log", filepath.Join(f.root, "logs"), "--base-log"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := append([]string{}, args...)
			a = append(a, tc.flag, tc.value)
			result, diag := captureVerifyrunOut(t, a)
			if result.code == 0 || !strings.Contains(diag, tc.want) {
				t.Fatalf("exit %d: %s", result.code, diag)
			}
			if _, err := os.Stat(log); !os.IsNotExist(err) || getFile(t, f.path) != before {
				t.Fatal("run produced evidence")
			}
		})
	}
	check := os.Getenv("FAKE_DD_RECEIPT")
	raw := getFile(t, check)
	for _, pair := range [][2]string{{f.amendment, f.delivery}, {rlRepo, "example-org/wrong"}, {vfBriefRel, "other.md"}, {"strong", "weak"}, {`"Version":1`, `"Version":2`}, {`"Tier"`, `"TrackingSource":"` + f.amendment + `","Tier"`}} {
		if err := hostBaselineSource(f.root, f.path, []byte(strings.Replace(raw, pair[0], pair[1], 1))); err == nil {
			t.Errorf("accepted changed %s", pair[0])
		}
	}
	putFile(t, filepath.Join(f.root, "untracked"), "dirty")
	if err := hostBaselineSource(f.root, f.path, []byte(raw)); err == nil {
		t.Error("accepted dirty source")
	}
}

// The admission scope is refused through the command before any row runs.
// regression: #9386
func TestProtectedHostEntry(t *testing.T) {
	f, args, log := hostComparison(t, "^live delivery$")
	before := getFile(t, f.path)
	check := os.Getenv("FAKE_DD_RECEIPT")
	raw := getFile(t, check)
	gate := "complete approved transition"
	for _, tc := range []struct {
		name, want string
		args       func() []string
		setup      func(t *testing.T)
	}{
		{name: "dry run", want: gate, args: func() []string { return append(append([]string{}, args...), "--dry-run") }},
		{name: "ci", want: gate, args: func() []string { return append(append([]string{}, args...), "--ci") }},
		{name: "no root", want: gate, args: func() []string { return withoutFlag(args, "--root") }},
		{name: "unadmitted", want: gate, setup: func(t *testing.T) { t.Setenv("DESK_LOOP", "") }},
		{name: "weak tier", want: "strong same-repository", setup: receiptEdit(check, raw, `"Tier":"strong"`, `"Tier":"weak"`)},
		{name: "short run", want: "strong same-repository", setup: receiptEdit(check, raw, fixtureRun, "abc123")},
		{name: "source not hex", want: "strong same-repository", setup: receiptEdit(check, raw, f.amendment, strings.ToUpper(f.amendment))},
		{name: "tracking source", want: "strong same-repository", setup: receiptEdit(check, raw, `"Tier":"strong"`, `"Tier":"strong","TrackingSource":"`+f.amendment+`"`)},
		{name: "binding type", want: "strong same-repository", setup: receiptEdit(check, raw, `"Tier":"strong"`, `"Tier":"strong","Checkout":5`)},
		{name: "source repo", want: "strong same-repository", setup: receiptEdit(check, raw, `"Tier":"strong"`, `"Tier":"strong","SourceRepo":"example-org/two"`)},
		{name: "other source", want: "admitted source commit", setup: receiptEdit(check, raw, f.amendment, f.delivery)},
		{name: "other repository", want: "does not match protected repository", setup: receiptEdit(check, raw, rlRepo, "example-org/wrong")},
		{name: "version only", want: "incomplete cross-repository", setup: receiptEdit(check, raw, `"Version":1`, `"Version":2`)},
		{name: "version 2", want: "admitted deliverable home", setup: func(t *testing.T) {
			putFile(t, check, strings.Replace(checkJSON(2, fixtureRun, f.amendment, vfBriefRel, "m"), "example-org/one", rlRepo, 1))
		}},
		{name: "dirty", want: "untracked changes", setup: func(t *testing.T) {
			dirt := filepath.Join(f.root, "untracked")
			putFile(t, dirt, "dirty")
			t.Cleanup(func() {
				if err := os.Remove(dirt); err != nil && !os.IsNotExist(err) {
					t.Error(err)
				}
			})
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Cleanup(func() { putFile(t, check, raw) })
			if tc.setup != nil {
				tc.setup(t)
			}
			a := args
			if tc.args != nil {
				a = tc.args()
			}
			refusedBeforeRows(t, f, before, log, a, tc.want)
		})
	}
}

// Each brief-binding term refuses alone: the brief path relative to the
// repository, the brief path relative to --root, and the brief's own
// resolution. A root below the repository top separates the first two.
// regression: #9386
func TestProtectedHostBriefBinding(t *testing.T) {
	f, _, _ := hostComparison(t, "^live delivery$")
	raw := getFile(t, os.Getenv("FAKE_DD_RECEIPT"))
	sub := filepath.Join(f.root, "docs")
	inSub := strings.TrimPrefix(vfBriefRel, "docs/")
	for _, tc := range []struct{ name, root, path, brief, want string }{
		{"repository path", sub, f.path, inSub, "does not match protected repository and brief"},
		{"root path", sub, f.path, vfBriefRel, "this run's brief is home-relative " + inSub},
		{"unresolvable brief", f.root, filepath.Join(f.root, "missing.md"), vfBriefRel, "protected source: cannot resolve"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			check := strings.Replace(raw, `"Brief":"`+vfBriefRel+`"`, `"Brief":"`+tc.brief+`"`, 1)
			if !strings.Contains(check, `"Brief":"`+tc.brief+`"`) {
				t.Fatalf("receipt has no brief %q: %s", tc.brief, check)
			}
			err := hostBaselineSource(tc.root, tc.path, []byte(check))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err=%v, want %q", err, tc.want)
			}
		})
	}
	if err := hostBaselineSource(f.root, f.path, []byte(raw)); err != nil {
		t.Fatalf("control refused: %v", err)
	}
}

func receiptEdit(check, raw, from, to string) func(t *testing.T) {
	return func(t *testing.T) {
		if !strings.Contains(raw, from) {
			t.Fatalf("receipt has no %q", from)
		}
		putFile(t, check, strings.Replace(raw, from, to, 1))
	}
}

// A protected record that carries no approved transition keeps its refusal.
// regression: #9386
func TestProtectedHostPlain(t *testing.T) {
	f, args, log := hostComparisonAt(t, "^live delivery$", nil, func(stage, body string) string {
		if stage == "amendment" {
			body = strings.Replace(body, "`sh check.sh --no-pull`", "`sh check.sh`", 1)
		}
		return body
	})
	record := filepath.Join(t.TempDir(), "plain")
	putFile(t, record, strings.SplitN(f.descriptor, "\n", 2)[0]+"\n")
	a := append(withoutFlag(args, "--acceptance-record"), "--acceptance-record", record)
	refusedBeforeRows(t, f, getFile(t, f.path), log, a, "complete approved transition")
}

// Table shape and risk are refused through the command before any row runs.
// regression: #9386
func TestProtectedHostShape(t *testing.T) {
	for _, tc := range []struct {
		name, pattern, want string
		extra               func(stage, body string) string
	}{
		{"supplemental row", "^live delivery$", "without supplemental rows", func(stage, body string) string {
			if stage == "delivery" {
				body = strings.Replace(body, "\n\n## Evidence", "\n| 3 | `printf supplemental` | exit 0 |\n\n## Evidence", 1)
			}
			return body
		}},
		{"no risky rows", "^delivered$", "no risk-bearing rows", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, args, log := hostComparisonAt(t, tc.pattern, nil, tc.extra)
			refusedBeforeRows(t, f, getFile(t, f.path), log, args, tc.want)
		})
	}
}

func TestProtectedHostBaselineBoundaries(t *testing.T) {
	staging := `{"NpmStaging":{"Digest":"sha256:` + strings.Repeat("c", 64) + `","Cache":"sha256:` + strings.Repeat("d", 64) + `"},`
	for _, tc := range []struct {
		name string
		read int
		want string
		act  func(t *testing.T, f transitionFixture, log, check string)
	}{
		{"removed log directory", 3, "baseline log directory", func(t *testing.T, _ transitionFixture, log, _ string) {
			if err := os.Rename(log, log+"-moved"); err != nil {
				t.Fatal(err)
			}
		}},
		{"approval lost after base", 2, "plan or approval changed", nil},
		{"approval lost after head", 3, "plan or approval changed", nil},
		{"changed output", 3, "baseline output changed", func(t *testing.T, _ transitionFixture, log, _ string) {
			putFile(t, filepath.Join(log, "row-000001.log"), "changed")
		}},
		{"missing output", 3, "lost its private baseline log", func(t *testing.T, _ transitionFixture, log, _ string) {
			if err := os.Remove(filepath.Join(log, "row-000001.log")); err != nil {
				t.Fatal(err)
			}
		}},
		{"log directory mode", 3, "baseline log directory", func(t *testing.T, _ transitionFixture, log, _ string) {
			if err := os.Chmod(log, 0o750); err != nil {
				t.Fatal(err)
			}
		}},
		{"log file mode", 3, "lost its private baseline log", func(t *testing.T, _ transitionFixture, log, _ string) {
			if err := os.Chmod(filepath.Join(log, "row-000001.log"), 0o640); err != nil {
				t.Fatal(err)
			}
		}},
		{"admission refused", 2, "pre-work verifier admission failed", func(t *testing.T, _ transitionFixture, _, _ string) {
			t.Setenv("FAKE_DD_EXIT", "1")
		}},
		{"issue changed", 2, "attestation line differs", func(t *testing.T, _ transitionFixture, _, check string) {
			putFile(t, check, strings.Replace(getFile(t, check), `"Issue":7`, `"Issue":8`, 1))
		}},
		{"binding changed", 2, "binding differs", func(t *testing.T, _ transitionFixture, _, check string) {
			putFile(t, check, strings.Replace(getFile(t, check), `"Tier":"strong"`, `"Tier":"strong","Checkout":"elsewhere"`, 1))
		}},
		{"staging added", 2, "npm staging differs", func(t *testing.T, _ transitionFixture, _, check string) {
			putFile(t, check, strings.Replace(getFile(t, check), "{", staging, 1))
		}},
		{"binding unreadable", 2, "unreadable binding", func(t *testing.T, _ transitionFixture, _, check string) {
			putFile(t, check, strings.Replace(getFile(t, check), `"Tier":"strong"`, `"Tier":"strong","Checkout":5`, 1))
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, args, log := hostComparison(t, "^live delivery$")
			check := os.Getenv("FAKE_DD_RECEIPT")
			before := getFile(t, f.path)
			original := transitionClient
			reads := 0
			refused := (&rlForge{commentStatus: 404, issueStatus: 404}).client(t)
			transitionClient = func() *ghClient {
				reads++
				if reads == tc.read {
					if tc.act == nil {
						return refused
					}
					tc.act(t, f, log, check)
				}
				return original()
			}
			result, diag := captureVerifyrunOut(t, args)
			if result.code != verifyrunExitCouldNot || !strings.Contains(diag, tc.want) || getFile(t, f.path) != before {
				t.Fatalf("exit %d after %d reads: %s", result.code, reads, diag)
			}
		})
	}
}

// admissionHook replaces the fake deskdispatch with one that runs act just
// before it prints its receipt for the at-th time: admission is asked once
// before any row, then once at each boundary.
func admissionHook(t *testing.T, at int, act string) {
	t.Helper()
	bin, count := t.TempDir(), filepath.Join(t.TempDir(), "count")
	script := "#!/bin/sh\nn=$(( $(cat \"$HOOK_COUNT\" 2>/dev/null || echo 0) + 1 ))\necho \"$n\" > \"$HOOK_COUNT\"\n" +
		"[ \"$n\" = \"$HOOK_AT\" ] && sh -c \"$HOOK_ACT\"\ncat \"$FAKE_DD_RECEIPT\"\nexit \"${FAKE_DD_EXIT:-0}\"\n"
	if err := os.WriteFile(filepath.Join(bin, "deskdispatch"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("HOOK_COUNT", count)
	t.Setenv("HOOK_AT", fmt.Sprint(at))
	t.Setenv("HOOK_ACT", act)
}

// The admitted source is checked again at each boundary, before the plan.
// regression: #9386
func TestProtectedHostSource(t *testing.T) {
	for _, tc := range []struct {
		name string
		at   int
		act  func(f transitionFixture) string
		want string
	}{
		{"dirtied after head", 3, func(f transitionFixture) string { return "touch '" + filepath.Join(f.root, "untracked") + "'" }, "untracked changes"},
		{"moved after base", 2, func(f transitionFixture) string {
			return "git -C '" + f.root + "' commit -q --allow-empty -m moved"
		}, "admitted source commit"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, args, _ := hostComparison(t, "^live delivery$")
			before := getFile(t, f.path)
			admissionHook(t, tc.at, tc.act(f))
			result, diag := captureVerifyrunOut(t, args)
			if result.code != verifyrunExitCouldNot || !strings.Contains(diag, tc.want) || getFile(t, f.path) != before {
				t.Fatalf("exit %d: %s", result.code, diag)
			}
		})
	}
}

func TestProtectedHostBaselineGreen(t *testing.T) {
	_, args, _ := hostComparison(t, "live")
	result, diag := captureVerifyrunOut(t, args)
	if result.code != verifyrunExitFail || !strings.Contains(diag, "non-discriminating") {
		t.Fatalf("exit %d: %s", result.code, diag)
	}
}

func TestProtectedHostBaselineTable(t *testing.T) {
	p := protectedPlan{Delivery: strings.Repeat("a", 40), DeliveryParent: strings.Repeat("b", 40), Verify: vfVerify}
	rows, n := numberedVerifyRows(p.Verify)
	if err := hostBaselinePlan(p, p.Delivery, p.DeliveryParent, rows, n); err != nil {
		t.Fatal(err)
	}
	for _, edit := range []func(*verifyRow){
		func(r *verifyRow) { r.ID = rows[0].ID },
		func(r *verifyRow) { r.CommandCell = "`cmd: echo one` and `cmd: echo two`" },
		func(r *verifyRow) { r.Command = "" },
		func(r *verifyRow) { r.Class = classCheckCluster },
	} {
		changed := append([]verifyRow{}, rows...)
		edit(&changed[1])
		if err := hostBaselinePlan(p, p.Delivery, p.DeliveryParent, changed, n); err == nil {
			t.Errorf("accepted %+v", changed[1])
		}
	}
}

// Every table-shape term refuses on its own.
// regression: #9386
func TestProtectedHostTableTerms(t *testing.T) {
	good := protectedPlan{Delivery: strings.Repeat("a", 40), DeliveryParent: strings.Repeat("b", 40), Verify: vfVerify}
	rows, n := numberedVerifyRows(good.Verify)
	for _, tc := range []struct {
		name, want string
		plan       func(*protectedPlan)
		row        func(*verifyRow)
		num        func([]bool) []bool
		rows       func([]verifyRow) []verifyRow
	}{
		{name: "delivery not an object", want: "exact first parent", plan: func(p *protectedPlan) { p.Delivery = "HEAD" }},
		{name: "base not an object", want: "exact first parent", plan: func(p *protectedPlan) { p.DeliveryParent = "HEAD~1" }},
		{name: "no rows", want: "without supplemental rows", num: func([]bool) []bool { return nil }, rows: func([]verifyRow) []verifyRow { return nil }},
		{name: "ambiguous", want: fmt.Sprint(ruleCmdMarkerAmbiguous), row: func(r *verifyRow) { r.CommandCell = "`cmd: grep -q a b` and `cmd: grep -q c d`" }},
		{name: "supplemental", plan: func(p *protectedPlan) { p.Added = []checkFinding{{"3", stateAuthorAdded, "supplemental"}} }},
		{name: "unplaced", plan: func(p *protectedPlan) {
			p.Verify += "\nA paragraph splits the table.\n\n| 3 | `grep -q x y` | exit 0 |\n"
		}},
		{name: "unnumbered", num: func(b []bool) []bool { return []bool{b[0], false} }},
		{name: "count", num: func(b []bool) []bool { return b[:1] }},
		{name: "no id", row: func(r *verifyRow) { r.ID = "" }},
		{name: "service", row: func(r *verifyRow) { r.service = "db" }},
		{name: "prose-led", row: func(r *verifyRow) { r.ProseLed = "prose" }},
		{name: "overrides", want: fmt.Sprint(ruleCmdMarkerOverrides), row: func(r *verifyRow) { r.CommandCell = "`grep -q a b` then `cmd: grep -q c d`" }},
		{name: "vacuous", want: fmt.Sprint(ruleCmdMarkerVacuous), row: func(r *verifyRow) { r.CommandCell = "`cmd: true`" }},
		{name: "not honoured", want: fmt.Sprint(ruleCmdMarkerNotHonoured), row: func(r *verifyRow) { r.CommandCell = "costs $5 `cmd: grep -q c d`" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := good
			if tc.plan != nil {
				tc.plan(&p)
			}
			changed := append([]verifyRow{}, rows...)
			if tc.row != nil {
				tc.row(&changed[1])
			}
			num := append([]bool{}, n...)
			if tc.num != nil {
				num = tc.num(num)
			}
			if tc.rows != nil {
				changed = tc.rows(changed)
			}
			err := hostBaselinePlan(p, p.Delivery, p.DeliveryParent, changed, num)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("%s: err=%v, want %q", tc.name, err, tc.want)
			}
		})
	}
}

// The record and plan read before any row runs are compared again at each
// boundary. Through the command a changed record also changes the plan, which
// carries the record as its Evidence, so each term is pinned here against a
// capture that differs in that term alone.
// regression: #9386
func TestProtectedHostRecheckPlan(t *testing.T) {
	f, args, _ := hostComparison(t, "^live delivery$")
	record := ""
	for i := range args[:len(args)-1] {
		if args[i] == "--acceptance-record" {
			record = args[i+1]
		}
	}
	line, _, home, staging, check, err := verifierAdmission(f.root, f.path)
	if err != nil || home != "" {
		t.Fatalf("admission: home %q: %v", home, err)
	}
	verify, evidence, err := briefSections(f.path)
	if err != nil {
		t.Fatal(err)
	}
	plan, descriptor, transition, why := planAcceptanceRecord(f.path, verify, evidence, record)
	if why != "" || !transition {
		t.Fatalf("plan: transition %v: %s", transition, why)
	}
	dir := filepath.Join(t.TempDir(), "base")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := root.Close(); err != nil {
			t.Error(err)
		}
	})
	captured := hostBaseline{root: f.root, path: f.path, named: f.path, record: record, descriptor: descriptor,
		line: line, staging: staging, check: check, plan: plan, logs: &baseOutputLog{dir: root}}
	if err := captured.recheck(nil, nil); err != nil {
		t.Fatalf("unchanged capture refused: %v", err)
	}
	for _, tc := range []struct {
		name string
		edit func(h *hostBaseline)
	}{
		{"descriptor", func(h *hostBaseline) { h.descriptor += "\nEvidence-Repair: other" }},
		{"plan", func(h *hostBaseline) { h.plan.Changes += " other" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := captured
			tc.edit(&h)
			if err := h.recheck(nil, nil); err == nil || !strings.Contains(err.Error(), "plan or approval changed") {
				t.Fatalf("err=%v", err)
			}
		})
	}
}

// Retained output must stay private, decided and bound by name and digest.
// regression: #9386
func TestBaselineLogsIntact(t *testing.T) {
	const name = "row-000001.log"
	for _, tc := range []struct {
		name, want string
		edit       func(dir string, ff map[string]failFirst, logs *baseOutputLog) error
	}{
		{"intact", "", nil},
		{"directory mode", "log directory changed", func(dir string, _ map[string]failFirst, _ *baseOutputLog) error { return os.Chmod(dir, 0o750) }},
		{"file mode", "lost its private baseline log", func(dir string, _ map[string]failFirst, _ *baseOutputLog) error {
			return os.Chmod(filepath.Join(dir, name), 0o640)
		}},
		{"unproven", "lacks a completed comparison", func(_ string, ff map[string]failFirst, _ *baseOutputLog) error {
			f := ff["1"]
			f.State = baseUnproven
			ff["1"] = f
			return nil
		}},
		{"digest", "lacks a completed comparison", func(_ string, ff map[string]failFirst, _ *baseOutputLog) error {
			f := ff["1"]
			f.OutputDigest = "sha256:" + strings.Repeat("0", 64)
			ff["1"] = f
			return nil
		}},
		{"name", "lacks a completed comparison", func(_ string, ff map[string]failFirst, _ *baseOutputLog) error {
			f := ff["1"]
			f.LogName = "row-000002.log"
			ff["1"] = f
			return nil
		}},
		{"unrecorded", "lacks a completed comparison", func(_ string, _ map[string]failFirst, logs *baseOutputLog) error {
			delete(logs.rows, "1")
			return nil
		}},
		{"content", "baseline output changed", func(dir string, _ map[string]failFirst, _ *baseOutputLog) error {
			return os.WriteFile(filepath.Join(dir, name), []byte("changed"), 0o600)
		}},
		{"replaced directory", "log directory changed", func(dir string, _ map[string]failFirst, _ *baseOutputLog) error {
			if err := os.Rename(dir, dir+"-old"); err != nil {
				return err
			}
			return os.Mkdir(dir, 0o700)
		}},
		{"unrecorded and unbound", "lacks a completed comparison", func(_ string, ff map[string]failFirst, logs *baseOutputLog) error {
			ff["1"] = failFirst{State: baseRed}
			delete(logs.rows, "1")
			return nil
		}},
		{"directory in place", "lost its private baseline log", func(dir string, _ map[string]failFirst, _ *baseOutputLog) error {
			path := filepath.Join(dir, name)
			if err := os.Remove(path); err != nil {
				return err
			}
			if err := os.Mkdir(path, 0o700); err != nil {
				return err
			}
			return os.Chmod(path, 0o600)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "base")
			if err := os.Mkdir(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			data := []byte("base output\n")
			if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
				t.Fatal(err)
			}
			root, err := os.OpenRoot(dir)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := root.Close(); err != nil {
					t.Error(err)
				}
			})
			digest := fmt.Sprintf("sha256:%x", sha256.Sum256(data))
			logs := &baseOutputLog{dir: root, rows: map[string]baseOutputRecord{"1": {name: name, digest: digest}}}
			ff := map[string]failFirst{"1": {State: baseRed, OutputDigest: digest, LogName: name}}
			if tc.edit != nil {
				if err := tc.edit(dir, ff, logs); err != nil {
					t.Fatal(err)
				}
			}
			err = baselineLogsIntact(logs, ff, map[string]bool{"1": true})
			if (err == nil) != (tc.want == "") || err != nil && !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("%s: err=%v, want %q", tc.name, err, tc.want)
			}
		})
	}
}
