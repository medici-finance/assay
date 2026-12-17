package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/evaluation"
)

// Tests for #7516 case 1: a fail-first row whose pass needs the PASS line of a
// Go test the delivering change adds could not be shown red at base when the
// base run could not execute (the container's module cache lacked a base-tree
// requirement). Such a row is recorded `absent` only when its command proves
// the pass needs that test's PASS line AND the base tree names no such test.
// Every other row that could not run at base stays `unproven`.

// absentPassRow is the delivery-added-test row shape: go test writes a fresh
// mktemp file and a fixed-string grep then needs the named test's PASS line.
func absentPassRow(name string) string {
	return `out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^` + name +
		`$' ./... > "$out" 2>&1 && grep -F -- '--- PASS: ` + name + ` ' "$out"`
}

// ffAbsentRepo builds a base commit (a Go package holding TestOld) and a head
// commit that adds TestNew, and puts a stand-in `go` first on PATH that exits
// 127 — the shell's "could not execute" — so every row that reaches go test is
// could-not-run at base, as the container lane's module-cache gap made it.
func ffAbsentRepo(t *testing.T) (root, base string) {
	t.Helper()
	ffHermeticGitEnv(t)
	root = t.TempDir()
	gitRun(t, root, "init", "-q")
	writeTemp(t, root, "go.mod", "module example.com/ff\n\ngo 1.22\n")
	writeTemp(t, root, "ff.go", "package ff\n")
	writeTemp(t, root, "old_test.go", "package ff\n\nimport \"testing\"\n\nfunc TestOld(t *testing.T) {}\n")
	gitRun(t, root, "add", "-A")
	gitRun(t, root, "commit", "-q", "-m", "base")
	base = gitOutT(t, root, "rev-parse", "HEAD")
	writeTemp(t, root, "new_test.go", "package ff\n\nimport \"testing\"\n\nfunc TestNew(t *testing.T) {}\n")
	gitRun(t, root, "add", "-A")
	gitRun(t, root, "commit", "-q", "-m", "head adds TestNew")
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "go"), []byte("#!/bin/sh\nexit 127\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return root, base
}

// regression: #7516
func TestFFAbsentTestIsRed(t *testing.T) {
	root, base := ffAbsentRepo(t)
	rows := []verifyRow{{ID: "1", Command: absentPassRow("TestNew"), Expect: "exit 0"}}
	got, err := runFailFirstBase(resolveShellPlan(), sandboxUnshare, root, base, rows, map[string]bool{"1": true}, time.Minute, false)
	if err != nil {
		t.Fatalf("runFailFirstBase: %v", err)
	}
	if got["1"].State != baseAbsent {
		t.Fatalf("a row that needs the PASS line of a test the base does not hold must be absent at base; got %+v", got["1"])
	}
	cell := failFirstCell(got["1"].Base, got["1"].State, got["1"].Exit, "aaaaaaaaaaaa") + " · delivering=bbbbbbbbbbbb"
	if !heldBaseCellRe.MatchString(cell) {
		t.Errorf("the held-scope Base grammar must accept an absent cell: %s", cell)
	}
	w := witness{ID: "1", Command: rows[0].Command, State: statePass, OutHash: "0123456789ab",
		Date: "2026-12-15", Runner: "human:fixture", Tree: "aaaaaaaaaaaa", Base: cell}
	ff, ok := failFirstOf(w.row())
	if !ok || ff.State != baseAbsent || ff.Delivering != "bbbbbbbbbbbb" {
		t.Fatalf("failFirstOf must read an absent cell back with its delivering commit; got %+v ok=%v", ff, ok)
	}
	if p := evaluation.FailFirstProblem(evaluation.FailFirst{Required: true, Found: true, State: baseAbsent}); p != "" {
		t.Errorf("an absent base is proven red, so the gate must accept it; got %q", p)
	}
	// The base-binding checks still bind an absent record.
	if p := evaluation.FailFirstProblem(evaluation.FailFirst{Required: true, Found: true, State: baseAbsent, AncestryProblem: "x"}); p != "ancestry" {
		t.Errorf("an absent base on an unbound tree must still be an ancestry problem; got %q", p)
	}
}

// regression: #7516
func TestFFOrdinaryStaysUnproven(t *testing.T) {
	root, base := ffAbsentRepo(t)
	cases := map[string]string{
		// No PASS-line assertion: nothing proves the pass needs the test.
		"no-pass-grep": `go test -count=1 -run '^TestNew$' ./...`,
		// The named test exists at base, so the row could have passed there.
		"present-at-base": absentPassRow("TestOld"),
		// Absent at head too: the positive control fails.
		"absent-at-head": absentPassRow("TestGone"),
		// An `||` lets the row pass without the PASS line. The fallback must
		// itself fail to run at base, so both the command allowlist and the
		// operator check refuse it here; TestFFAbsentShape pins the operator
		// check alone with fallbacks the allowlist accepts.
		"or-fallback": absentPassRow("TestNew") + ` || go version`,
		// A second writer can put the PASS line in the file itself.
		"second-writer": strings.Replace(absentPassRow("TestNew"), `2>&1 &&`, `2>&1 && echo '--- PASS: TestNew ' >> "$out" &&`, 1),
		// A negated grep passes when the line is missing.
		"negated": strings.Replace(absentPassRow("TestNew"), `grep -F`, `! grep -F`, 1),
		// An unknown command could write the test into the tree first.
		"unknown-cmd": `touch new_test.go && ` + absentPassRow("TestNew"),
		// go test outside the checked-out tree runs some other tree's tests.
		"cd-out": `cd .. && ` + absentPassRow("TestNew"),
		// -exec hands the test binary to a wrapper that can print anything.
		"exec-wrapper": strings.Replace(absentPassRow("TestNew"), `-count=1`, `-exec /bin/echo -count=1`, 1),
	}
	var rows []verifyRow
	risky := map[string]bool{}
	ids := map[string]string{}
	i := 0
	for name, cmd := range cases {
		i++
		id := string(rune('a' + i))
		ids[id] = name
		rows = append(rows, verifyRow{ID: id, Command: cmd, Expect: "exit 0"})
		risky[id] = true
	}
	got, err := runFailFirstBase(resolveShellPlan(), sandboxUnshare, root, base, rows, risky, time.Minute, false)
	if err != nil {
		t.Fatalf("runFailFirstBase: %v", err)
	}
	for id, name := range ids {
		if got[id].State != baseUnproven {
			t.Errorf("%s: an ordinary row that could not run at base must stay unproven, never absent; got %+v", name, got[id])
		}
	}
	// A row that ran and passed at base stays green: absent never rewrites a
	// result the base run produced.
	// A row cmd or pwsh runs is not read by a bash model, so it stays unproven.
	for _, sh := range []string{"cmd", "pwsh"} {
		r := []verifyRow{{ID: "1", Command: absentPassRow("TestNew"), Shell: sh, Expect: "exit 0"}}
		g, err := runFailFirstBase(resolveShellPlan(), sandboxUnshare, root, base, r, map[string]bool{"1": true}, time.Minute, false)
		if err != nil || g["1"].State == baseAbsent {
			t.Errorf("a %s row must never be absent; got %+v err=%v", sh, g["1"], err)
		}
	}
	green := []verifyRow{{ID: "1", Command: "true", Expect: "exit 0"}}
	g, err := runFailFirstBase(resolveShellPlan(), sandboxUnshare, root, base, green, map[string]bool{"1": true}, time.Minute, false)
	if err != nil || g["1"].State != baseGreen {
		t.Errorf("a row green at base must stay green; got %+v err=%v", g["1"], err)
	}
}

// TestFFAbsentShape checks the command-shape proof in isolation.
// regression: #7516
func TestFFAbsentShape(t *testing.T) {
	good := append(absentGoodRows(),
		strings.Replace(absentPassRow("TestNew"), `-count=1 -v`, `--count=1 -v=true -short -race -failfast -json -timeout 5m -tags x,y -p 1 -parallel=2 -cpu 1,2 -shuffle off -skip '^TestOld$'`, 1),
		strings.Replace(absentPassRow("TestNew"), `> "$out" 2>&1`, `2>&1 1>"${out}"`, 1),
	)
	for _, c := range good {
		if got := absentPassNames(c); len(got) != 1 || got[0] != "TestNew" {
			t.Errorf("the PASS-line shape must name TestNew; got %v for %s", got, c)
		}
	}
	bad := []string{
		// Operators other than `&&`, each followed by an allowed command so
		// that only the operator check refuses them.
		absentPassRow("TestNew") + ` || cd .`,
		absentPassRow("TestNew") + `; cd .`,
		absentPassRow("TestNew") + ` | grep -q x`,
		absentPassRow("TestNew") + ` || grep -q x "$out"`,
		strings.Replace(absentPassRow("TestNew"), `grep -F`, `grep -v -F`, 1),
		strings.Replace(absentPassRow("TestNew"), `grep -F`, `grep -i -F`, 1),
		strings.Replace(absentPassRow("TestNew"), `trap 'rm -f "$out"' 0`, `trap 'exit 0' 0`, 1),
		strings.Replace(absentPassRow("TestNew"), `> "$out"`, `>> "$out"`, 1),
		strings.Replace(absentPassRow("TestNew"), `./...`, `../other/...`, 1),
		strings.Replace(absentPassRow("TestNew"), `'--- PASS: TestNew '`, `'--- PASS: TestNew' -e 'ok'`, 1),
		`out=$(mktemp) && grep -F -- '--- PASS: TestNew ' "$out"`,
		`grep -F -- '--- PASS: TestNew ' log.txt`,
		// Without `--` or -e, grep reads the pattern as an option.
		`out=$(mktemp) && go test -run '^TestNew$' . > "$out" && grep -qF '--- PASS: TestNew' "$out"`,
		// Two go tests writing the same file.
		`out=$(mktemp) && go test . > "$out" && go test . > "$out" && grep -F -- '--- PASS: TestNew' "$out"`,
		absentPassRow("TestNew") + ` &`,
		"echo `x` && " + absentPassRow("TestNew"),
	}
	// Package operands Go reads as import paths: their tests come from GOROOT
	// or the module cache, not from the tree the scan reads.
	for _, pkg := range []string{"strings", "net/url", "all", "std", "cmd", "sub",
		"example.com/dep/pkg", "example.com/dep/...", "./x>y", "./$d"} {
		bad = append(bad, strings.Replace(absentPassRow("TestNew"), `./...`, pkg, 1))
	}
	// A `cd` operand that is a redirect runs `cd` with no operand ($HOME).
	for _, op := range []string{">/dev/null", "<x", "2>x", "$d", "~"} {
		bad = append(bad, `cd `+op+` && `+absentPassRow("TestNew"))
	}
	// Env values and other go test words with an expansion or a chosen file.
	bad = append(bad,
		strings.Replace(absentPassRow("TestNew"), `GOWORK=off`, `GOWORK=$PWD/x.work`, 1),
		strings.Replace(absentPassRow("TestNew"), `GOWORK=off`, `GOWORK=x.work`, 1),
		strings.Replace(absentPassRow("TestNew"), `GOWORK=off`, `GOTOOLCHAIN=path`, 1),
		strings.Replace(absentPassRow("TestNew"), `-count=1`, `-count=1 -coverprofile=$HOME/c`, 1),
		strings.Replace(absentPassRow("TestNew"), `-count=1`, `-count $n`, 1),
		strings.Replace(absentPassRow("TestNew"), `grep -F`, `grep -q x "$HOME/f" && grep -F`, 1),
	)
	// Review round 2: bash syntax the proof once read as plain text, so bash
	// ran a command other than the one checked. A `#` comment skips the PASS
	// grep; a backslash, a brace expansion or $'…' hands go a refused flag;
	// a flag off the allow-list (-ldflags with -extld, -gcflags) picks a tool.
	pr := absentPassRow("TestNew")
	bad = append(bad,
		strings.Replace(pr, `2>&1 && grep -F`, `2>&1 && grep -q ok "$out" # && grep -F`, 1),
		strings.Replace(pr, `-count=1`, `-\C=.. -count=1`, 1),
		strings.Replace(pr, `-count=1`, `-\exec=/bin/echo -count=1`, 1),
		strings.Replace(pr, `-count=1`, `-\modfile=x.mod -count=1`, 1),
		strings.Replace(pr, `-count=1`, `-{C=..,v} -count=1`, 1),
		strings.Replace(pr, `-count=1`, `-$'\x43'=.. -count=1`, 1),
		strings.Replace(pr, `-count=1`, `'-ldflags=-linkmode=external -extld=/bin/true' -count=1`, 1),
		strings.Replace(pr, `-count=1`, `-gcflags=all=-N -count=1`, 1),
		strings.Replace(pr, `-count=1`, `'-C=..' -count=1`, 1),
		strings.Replace(pr, `-count=1`, `-coverprofile=c.out -count=1`, 1),
		strings.Replace(pr, `./...`, `./... -args -x`, 1),
		strings.Replace(pr, `-count=1`, `-count=1 -run`, 1)+` > "$out"`,
		// Words bash would build differently from the text the proof reads.
		strings.Replace(pr, `> "$out"`, `> "$out"x`, 1),
		strings.Replace(pr, `> "$out"`, `> x"$out"`, 1),
		strings.Replace(pr, `> "$out"`, `> "${out:-x}"`, 1),
		strings.Replace(pr, `> "$out"`, `> "$(id)"`, 1),
		strings.Replace(pr, `out=$(mktemp)`, `out=$(mktemp)x`, 1),
		strings.Replace(pr, `out=$(mktemp)`, `out=$(mktemp -d)`, 1),
		strings.Replace(pr, `out=$(mktemp)`, `out=$(id)`, 1),
		strings.Replace(pr, `> "$out"`, `>| "$out"`, 1),
		strings.Replace(pr, `> "$out" 2>&1`, `&> "$out"`, 1),
		strings.Replace(pr, `2>&1`, `>&2`, 1),
		strings.Replace(pr, `2>&1`, `2>&1x`, 1),
		strings.Replace(pr, `2>&1`, `3>&1`, 1),
		strings.Replace(pr, `trap 'rm -f "$out"' 0`, `trap "rm -f $out" 0`, 1),
		strings.Replace(pr, `trap 'rm -f "$out"' 0`, `trap 'rm -f "$out"; id' 0`, 1),
		strings.Replace(pr, `-run '^TestNew$'`, `-run "^TestNew\$"`, 1),
		strings.Replace(pr, `-run '^TestNew$'`, `-run ^TestNew$`, 1),
		strings.Replace(pr, `'--- PASS: TestNew '`, `$'--- PASS: TestNew '`, 1),
		strings.Replace(pr, `grep -F`, `grep -q x $(mktemp) && grep -F`, 1),
		strings.Replace(pr, `GOWORK=off`, `GOWORK='off'`, 1),
		"((cd sub)) && "+pr,
		"(cd sub) > x && "+pr,
		pr+"\n",
		pr+"\ngrep -q x y",
		"cd ~ && "+pr,
		"cd sub* && "+pr,
	)
	for _, c := range bad {
		if got := absentPassNames(c); len(got) != 0 {
			t.Errorf("no PASS-line proof may be read from %s; got %v", c, got)
		}
	}
}

// absentNeverBare is every byte the strict lexer refuses outside quotes: each
// is shell syntax in some position (an escape, a comment, an expansion, a
// glob, history, an operator or a redirect) or is reserved to it.
const absentNeverBare = "\\{}#$~*?[]!|;<%^@`"

// regression: #7516
//
// TestFFAbsentPlantedSyntax plants each byte of absentNeverBare at every
// unquoted position of every accepted row. No single planted byte may leave
// the row proven: the refusal is a property of the grammar, not a list of
// shapes already reported.
func TestFFAbsentPlantedSyntax(t *testing.T) {
	for _, row := range absentGoodRows() {
		if len(absentPassNames(row)) != 1 {
			t.Fatalf("good row not accepted: %s", row)
		}
		var q byte
		for i := 0; i <= len(row); i++ {
			if q == 0 {
				for _, c := range []byte(absentNeverBare) {
					planted := row[:i] + string(c) + row[i:]
					if got := absentPassNames(planted); len(got) != 0 {
						t.Errorf("planted %q at %d proved %v: %s", c, i, got, planted)
					}
				}
			}
			if i < len(row) {
				switch {
				case q == 0 && (row[i] == '\'' || row[i] == '"'):
					q = row[i]
				case q != 0 && row[i] == q:
					q = 0
				}
			}
		}
	}
}

// absentGoodRows are the rows TestFFAbsentShape accepts.
func absentGoodRows() []string {
	return []string{
		absentPassRow("TestNew"),
		`grep -qF -- 'func TestNew(' a_test.go && (cd sub && out=$(mktemp) && trap 'rm -f "$out"' 0 && GOWORK=off go test -count=1 -v -run '^TestNew$' ./... > "$out" && grep -F -- '--- PASS: TestNew ' "$out")`,
		`out=$(mktemp) && go test -run '^TestNew$' . > "$out" && grep -qF -e '--- PASS: TestNew' "$out"`,
		`out=$(mktemp) && GOTOOLCHAIN=local CGO_ENABLED=0 go test -count 1 -run '^TestNew$' ./sub/... > "$out" && grep -q "$out" -e '--- PASS: TestNew'`,
	}
}
