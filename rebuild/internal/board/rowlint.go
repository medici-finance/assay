package board

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
)

// blockingRows are the row faults that stop a brief from being closed by this change; the rest are advice.
var blockingRows = []string{"ere-literal-pipe", "grep-zero-count", "pipeline-exit-sunk", "rE2-literal-pipe", "unsubstituted-metavar",
	"gorun-exit", "bre-alternation", "shredded-cell", "moving-ref", "consumer-delivery-range", "gnu-only"}

// rowFault is one fault of a Verify row, tagged with its rule.
type rowFault struct{ rule, text string }

type rowFaults []rowFault

func (f *rowFaults) add(rule, format string, a ...any) {
	*f = append(*f, rowFault{rule, fmt.Sprintf(format, a...)})
}

func unfailableRows(v *View) (r report) {
	_, known := v.closedAt(v.git.mergeBase(remoteMain))
	for c := range v.cards(v.checked) {
		path, bf := c.File.Path, c.File
		verify := bf.Verify
		closing := false
		if c.Num != "" && c.Row != nil && settled(c.Row.Status) {
			closing = known && !v.wasClosed(c.id())
			if plan, refusal := v.acceptance(bf); refusal == "" {
				verify = plan.Verify
			}
		}
		declared := declaredPaths(bf.DeclaredPaths)
		var commands []string
		briefdoc.VerifyTable(verify, func(row briefdoc.RowCells) {
			if cmd := briefdoc.VerifyCommand(row.Command); cmd != "" {
				commands = append(commands, cmd)
			}
			for _, f := range rowFaultsOf(row.Command, row.Expect, declared) {
				text := fmt.Sprintf("%s: %s [%s] %s", path, whichRow(row), f.rule, f.text)
				if closing && in(f.rule, blockingRows...) {
					r.prob("%s", text+" — a PROBLEM because this branch closes the brief (it was not verified/done at the merge-base): an unfailable row cannot be the basis of a new closure. Fix the row and re-run it before closing")
				} else {
					r.note("%s", text)
				}
			}
		})
		if !filesLabelled(bf.Body) {
			continue
		}
		switch {
		case len(declared) == 0:
			r.note("%s: [%s] COULD-NOT-CHECK — the `files:` line is present but yields no path, so whether the Verify table touches the deliverable cannot be read (never a pass)", path, "table-touches-no-files")
		case len(commands) > 0 && !slices.ContainsFunc(commands, func(cmd string) bool { return namesDeclared(cmd, declared) }):
			var names []string
			for _, d := range declared {
				names = append(names, d.path)
			}
			r.note("%s: [%s] "+"no Verify command references any path the brief's `files:` line declares (%s) — the table can pass without the deliverable it lists ever being read, built or run. Point at least one row at a declared path (grep it, test its package, run its binary)", path, "table-touches-no-files", strings.Join(names, ", "))
		}
	}
	if !known {
		r.note("%s", "unfailable-row gate is running degraded: origin/main could not be resolved, so no brief can be shown to have been closed on THIS branch and every R1–R10 finding is a NOTICE. If this is CI, fetch origin/main before the lint step")
	}
	return r.sorted()
}

// wasClosed is whether a brief was already verified or done at the merge base.
func (v *View) wasClosed(id string) bool {
	set, _ := v.closedAt(v.git.mergeBase(remoteMain))
	return set[id]
}

func filesLabelled(body string) bool {
	return slices.ContainsFunc(strings.Split(briefdoc.Section(body, "Context", true), "\n"), filesLabelRe.MatchString)
}

func namesDeclared(cmd string, declared []declaredPath) bool {
	return slices.ContainsFunc(readLine(cmd).words, func(w word) bool {
		p := barePath(w.text)
		return !w.op && slices.ContainsFunc(declared, func(d declaredPath) bool { return d.namedBy(p) })
	})
}

var bareExitZeroRe = regexp.MustCompile(`(?i)^(?:exit(?:s)?(?:\s+(?:code|status))?)\s*[=:]?\s*0$`)

func rowFaultsOf(cell, expect string, declared []declaredPath) (out rowFaults) {
	torn := strings.Count(cell, "`")%2 == 1
	if torn {
		out.add("shredded-cell", "the Command cell's code span is unterminated — a RAW `|` in the command was read as a table-cell delimiter, cutting the command at the pipe and shifting every column after it (the Expect cell shown is another fragment of the command, not an expectation). The brief therefore prints a command nobody can run, and every other row check goes blind past the cut. Escape shell pipes and regex alternations as `\\|` inside the table cell")
	} else if codes := looseExits(expect); len(codes) > 0 {
		out.add("exit-in-prose", "names %s in the Expect cell's prose, outside code spans — `statusgen verifyrun` reads the required exit only from a leading clause (the cell begins `exit N`) or a marked clause (a clause that is `exit N` and nothing else, e.g. `…; exit 1`), so this mention sets nothing and the row is held to the exit the leading or marked clause names, else `exit 0`. If it is a code the program under test returns, quote it (`exit 5`). If the row's own command must exit with it, lead the cell with it", strings.Join(codes, ", "))
	}
	vacuous := markerFaults(&out, cell)
	cmd := briefdoc.VerifyCommand(cell)
	readable := cmd != ""
	if !readable {
		if t := strings.TrimSpace(cell); t != "" && !torn && !briefdoc.RawMarkerPresent(cell) {
			out.add("cmd-marker-ambiguous", "has no unambiguous visible command. The runner will not execute this row. Keep one code span in Command and move explanations to Expect, or mark the intended command with `cmd:` in plain text")
		} else if strings.HasPrefix(t, "`") && strings.Count(t, "`") == 1 {
			cmd = briefdoc.VerifyCommand(t + "`")
		}
		if cmd == "" {
			return out
		}
	}
	l := readLine(cmd)
	commandFaults(&out, l, expect)
	testRunFaults(&out, l)
	if stage := l.grepBeforePipe(); stage != "" && printsZero(expect) && readExpect(expect).exit <= 0 {
		out.add("grep-pipe-zero-count", "pipes `%s` into a later stage and expects a count of `0` — `statusgen verifyrun` runs every row under `bash -o pipefail`, and grep exits 1 when it matches nothing, so on the SUCCESS path (nothing found) the pipeline exits 1 and the row FAILS; when a match IS present grep exits 0 and a bare `0` Expect is not machine-decidable, so the row can pass on exit status alone. Keep the grep but tolerate only its no-match status — `{ %s || [ $? -eq 1 ]; } | wc -l` — and write the Expect as output is `0`; where the searched path could vanish, add a positive leg that proves it exists (`test -n \"$(git ls-tree --name-only HEAD <dir>)\"`). A plain `|| true` also passes the success path but hides a real grep error", stage, stage)
	}
	if vacuous || torn || !readable || len(l.parts) == 0 {
		return out
	}
	if why := l.triviallyGreen(declared); why != "" {
		out.add("trivially-green", "is trivially green: %s — the row exits 0 whatever the tree holds, so it passes on the merge-base exactly as on the head and proves nothing about the deliverable. Assert on what the change produces: a content grep with a counted Expect, a test that fails without the change, or a command whose exit status the deliverable decides", why)
	} else if e := strings.TrimSpace(strings.ReplaceAll(expect, "`", "")); bareExitZeroRe.MatchString(strings.TrimSpace(strings.TrimSuffix(e, "."))) {
		if last := l.parts[len(l.parts)-1]; !last.quiet() {
			out.add("no-output-assertion", "expects only `exit 0` from `%s`, a command that produces output nobody asserts on — a run that printed the wrong thing, or nothing, passes the same way. State what the output must show: `exit 0; output contains \"…\"`, `exit 0; N lines`, or a hash; or end the command in a quiet assertion (`grep -q …`, `test …`, `cmp -s …`)", last.text())
		}
	}
	return out
}

// markerFaults judges how a cell names its command; it reports whether the marked command checks nothing.
func markerFaults(out *rowFaults, cell string) (vacuous bool) {
	first, why := briefdoc.ProseLedCommandWhy(cell)
	switch why {
	case "":
	case briefdoc.ShellCommentWhy, briefdoc.ShellCommentMarkedWhy, briefdoc.ShellNoOpWhy, briefdoc.ShellNoOpMarkedWhy:
		out.add("prose-led-command", "lifts `%s` as its command, which is %s, not a command — `statusgen verifyrun`, the check:ci lane, `verifyloop` and `deskrebaseline` all record the row could-not-run without executing it, so the check this row describes is never witnessed. %s", first, why, briefdoc.ProseLedRemedy(why))
	default:
		out.add("prose-led-command", "is a prose cell whose FIRST code span `%s` is %s, not a command — `statusgen verifyrun` executes the first code span of a Command cell, so verifyrun records the row could-not-run without executing `%s`, and the check this row describes is never witnessed. Mark the real command with the explicit marker: write it as a code span starting `cmd:` (e.g. `cmd: cd tools/desk && go test ./pkg/ -count=1`), which verifyrun prefers over the first span — or make the Command cell exactly one code span and move the prose to Expect. A row that names no command at all (a cold read, a human judgment) cannot be fixed with the marker; it stays could-not-run until it is re-authored with a command", first, why, first)
	}
	marked := briefdoc.MarkedCommands(cell)
	if len(marked) == 0 {
		if briefdoc.RawMarkerPresent(cell) {
			out.add("cmd-marker-not-honoured", "carries a `cmd:` span that verifyrun does NOT honour, so the row cannot run: a marker counts only in a cell whose rendered text shows it as code — not between backslash-escaped backticks, and not in a cell whose prose carries a `<` or `[` (raw HTML, an HTML comment, a link or an image, each of which can hide text from the rendered table) or a `$` in any spelling (bare, `\\$`, or a character reference such as `&#36;`; any character reference counts — GitHub renders a dollar-wrapped span as math, not code), and not in a cell where a code span is fused to the text before it (a URL, a dollar, `~~`; only whitespace, the start of the cell or a `(` may lead a span). The marker span itself must follow whitespace or the start of the cell, and end the cell or be followed by whitespace or punctuation. Remove the escapes, move the HTML/link/math/dollar out of the Command cell, and set the spans apart with spaces")
		}
		return false
	}
	if len(marked) > 1 {
		out.add("cmd-marker-ambiguous", "carries %d `cmd:`-marked code spans — the marker names THE command, so two of them leave the row ambiguous (verifyrun runs the first, `%s`). Join them into one marked span (`cmd: a && b`) or split the row", len(marked), marked[0])
	}
	if first := briefdoc.MarkerOverridesCommandSpan(cell); first != "" {
		out.add("cmd-marker-overrides-command", "has a `cmd:` marker that REPLACES its first code span `%s`, which reads as a command itself — verifyrun runs `%s`, not the span a reader of the table sees first. The marker is for cells whose earlier spans are mentions (a function, a file, a label); make the marked span the first span, or move the other command out of this row", first, marked[0])
	}
	if vacuous = checksNothing(marked[0]); vacuous {
		out.add("cmd-marker-vacuous", "marks `%s` as its command, which exits 0 without looking at anything — the row passes whatever the tree holds. Mark the command that performs the check", marked[0])
	}
	return vacuous
}

func checksNothing(cmd string) bool {
	if strings.ContainsAny(cmd, "'\"`$|<>&()") {
		return false
	}
	cmd, _, _ = strings.Cut(strings.TrimSpace(cmd), " #")
	cmd = strings.TrimRight(strings.TrimSpace(cmd), ";")
	f := strings.Fields(cmd)
	if len(f) == 0 || strings.Contains(cmd, ";") {
		return false
	}
	return in(strings.Join(f, " "), "true", ":", "exit", "exit 0", "/bin/true", "/usr/bin/true") || f[0] == "echo" || f[0] == "printf"
}

func commandFaults(out *rowFaults, l line, expect string) {
	if why := l.unpinnedConsumers(expect); why != "" {
		out.add("consumer-delivery-range", "%s; post-merge consumer checks must name --brief and pin both --delivery and its first-parent --base. A branch-only check must explicitly say pre-merge and pin its --base. Exit 0 alone does not establish corroboration; preserve exact counts and unchecked obligations", why)
	}
	greps := l.greps()
	for _, g := range greps {
		piped := func(bare bool) int {
			return slices.IndexFunc(g.patterns, func(p string) bool { return hasPipe(p, bare) })
		}
		if i := piped(false); g.extended && !g.fixed && i >= 0 {
			out.add("ere-literal-pipe", "uses `\\|` inside a `grep -E` pattern (%q) — in an extended regex `\\|` is a LITERAL pipe, not alternation, so the row matches almost nothing and passes whatever the file contains. The raw text is also ambiguous: GFM renders `\\|` in a table cell as `|`, so this command means one thing copied from the rendered page and another copied from the source. Write the alternatives as separate patterns (`grep -E -e alpha -e beta`), which reads identically in both. For a genuine literal pipe use a bracket class (`[\\|]`)", g.patterns[i])
		}
		if i := piped(true); !g.extended && !g.perl && !g.fixed && i >= 0 {
			out.add("bre-alternation", "uses a pipe inside a grep pattern (%q) with no `-E`/`-P` — that grep compiles a BASIC regex, where `|` is an ORDINARY CHARACTER. The pattern therefore searches for one long literal string, and in a brief the single line containing that string is THE VERIFY ROW ITSELF: the row returns 1, exits 0, and passes a `≥1` bar having measured nothing (#257 returned 1,1,1,1,1,1,1 against thresholds 3,3,1,3,2,3,3 this way). The `\\|` spelling is no safer — GFM renders it as a bare `|`, so the source and the rendered page are different commands, and `\\|` alternation is a GNU extension absent from POSIX BRE. Write the alternatives as separate `-e` patterns (`grep -cE -e alpha -e beta`), which carries no pipe at all and so reads identically in the source and on the rendered page. Adding `-E` alone to a `\\|` pattern only trades this defect for the mirror one, where `\\|` becomes a literal pipe in the extended regex. For a genuinely literal pipe use `-F` or a `[\\|]` bracket class", g.patterns[i])
		}
		if g.count && g.last && expectsZero(expect) && !l.statusHidden() {
			out.add("grep-zero-count", "expects a count of `0` from `grep -c`, but grep exits 1 when it matches nothing — on the success path the row FAILS, and it only passes when it finds what it was meant to prove absent. Gate on the exit status instead (`! grep -qE …`), or keep the count as output and neutralise the status (`grep -cE … || true`)")
		}
	}
	if l.endsInTee() {
		out.add("pipeline-exit-sunk", "pipes into `%s`, so the row reports `%s`'s exit status, not the check's — the command before it can fail and the row still passes. Assert on the real command (write to a file, then check it), or set `set -o pipefail`", "tee", "tee")
	}
	for _, t := range l.testSelectors() {
		if hasPipe(t.pattern, false) {
			out.add("rE2-literal-pipe", "uses `\\|` inside a `go test %s` pattern (%q) — `go test %s` compiles its argument as RE2, same as `grep -E`: `\\|` there is a LITERAL pipe, not alternation, so the pattern matches no name, `go test` reports \"no tests to run\", and the row passes having run nothing. The raw text is also ambiguous: GFM renders `\\|` in a table cell as `|`, so this command means one thing copied from the rendered page and another copied from the source. Inside a table cell there is no spelling of an RE2 alternation that is unambiguous — a raw `|` is a cell delimiter and shreds the row — so do not try to fix the pattern: use a single unambiguous token (`%s Dora`), or chain single-pattern runs (`go test %s A ./... && go test %s B ./...`), or move the command into a fenced block outside the table", t.flag, t.pattern, t.flag, t.flag, t.flag, t.flag)
			break
		}
	}
	if names := l.placeholders(); len(names) > 0 {
		out.add("unsubstituted-metavar", "carries the unsubstituted placeholder(s) %s — the command cannot run as literally written. A verifier either gets an error instead of a verdict, or silently substitutes a value, in which case the command recorded in the brief is not the command that produced the Evidence and the row is no longer reproducible. Substitute a concrete value, or derive it in the command (a `$(…)` lookup); if the row is genuinely manual, move the placeholder out of the code span. Only bracket and ellipsis placeholder shapes are decidable from the text — one spelled as a plain word is NOT — so this check is a LOWER BOUND on the class, never the complete set", strings.Join(names, ", "))
	}
	if codes := nonZeroExits(expect); len(codes) > 0 && l.runsGoRun() {
		out.add("gorun-exit", "expects exit code %s from a `go run` invocation — but `go run` does NOT propagate the program's status: it prints `exit status N` to stderr and itself exits 1, so every non-zero code flattens to 1 and the row cannot tell 3 from 4 from 5 from 6. `go run` also exits 1 when the package fails to COMPILE, so the row passes on a tree whose code never built. Build once and assert on the binary: `go build -o /tmp/tool ./cmd/tool && /tmp/tool …; echo $?`", strings.Join(codes, "/"))
	}
	if refs := l.movingBases(); len(refs) > 0 {
		out.add("moving-ref", "compares against the moving ref(s) %s — the row is then a function of another branch's tip, not of the tree under test, so the identical command returns different answers as that ref advances (measured: `--consumers --base origin/main` returned exit 1 and exit 2 on consecutive runs while background commits moved main). A green run and a red run are equally unreproducible, so re-running settles nothing. Pin the base: `--base $(git merge-base origin/main HEAD)`, an explicit SHA, or the PR's own `base.sha`. `refs/remotes/origin/main` is the same moving ref by its long name, not a fix", strings.Join(refs, ", "))
	}
	for _, c := range l.gnuOnly(greps) {
		out.add("gnu-only", "uses %s, which is GNU-only — the row is run by whoever verifies, on macOS desks as well as ubuntu CI, and it does not mean the same thing on both. Write it %s", c, gnuOnly[c])
	}
}

var (
	testNameRe = regexp.MustCompile(`^Test[A-Za-z0-9_]*$`)
	// onePassRe is the one written-out form that captures a run and counts its named test's PASS line.
	onePassRe = regexp.MustCompile(strings.ReplaceAll(`^([A-Za-z_]\w*)=\$\(mktemp\) && (?:cd WORD && )?`+
		`go test ((?:WORD )*-run '\^(Test\w*)\$' (?:WORD )*)> "\$(\w+)" 2>&1(?:;| &&) `+
		`test "\$\(grep -c -F -e "--- PASS: (Test\w*) " "\$(\w+)"\)" -eq 1$`, "WORD", `[A-Za-z0-9_./=,:@-]+`))
)

func countsOnePass(cmd string) bool {
	m := onePassRe.FindStringSubmatch(cmd)
	if m == nil || strings.Contains(cmd, "...") {
		return false
	}
	packages := 0
	for _, w := range strings.Fields(m[2]) {
		if strings.HasPrefix(w, ".") {
			packages++
		}
	}
	return packages <= 1 && m[4] == m[1] && m[6] == m[1] && m[5] == m[3]
}

// testRunFaults finds `go test -run` selectors whose match nothing in the line asserts.
func testRunFaults(out *rowFaults, l line) {
	runs := slices.DeleteFunc(l.testSelectors(), func(t testSelector) bool { return t.flag != "-run" || t.pattern == "^$" })
	if len(runs) == 0 || len(runs) == 1 && countsOnePass(l.raw) {
		return
	}
	asserted := func(want string) bool {
		return !l.statusHidden() && slices.ContainsFunc(l.greps(), func(g grepUse) bool {
			return !g.negated && slices.ContainsFunc(g.patterns, func(p string) bool { return strings.Contains(p, want) })
		})
	}
	for _, t := range runs {
		name := strings.TrimSuffix(strings.TrimPrefix(t.pattern, "^"), "$")
		switch named := testNameRe.MatchString(name); {
		case named && !asserted("--- PASS: "+name):
			out.add("gotest-run-vacuous", "runs `go test -run %q` with no `--- PASS: %s` assertion in the same command — `go test` exits 0 and prints \"no tests to run\" whether %s exists, is built, or was ever renamed away, so this row cannot tell a real pass from a vacuous one. ANCHOR the selector too (`-run '^%s$'`; an unanchored `-run %s` also matches any test whose name merely starts with %s) — redirect the output to a file and chain a positive assertion on its `--- PASS:` line: `go test -run '^%s$' -v ./pkg/... > \"${TMPDIR:-/tmp}/x.out\" 2>&1 && grep -F -e '--- PASS: %s' \"${TMPDIR:-/tmp}/x.out\"`", t.pattern, name, name, name, name, name, name, name)
		case !named && !asserted("--- PASS"):
			out.add("gotest-run-vacuous", "runs `go test -run %q` with no `--- PASS` assertion in the same command — `go test` exits 0 and prints \"no tests to run\" whether anything matching that selector exists, is built, or was ever renamed away, so this row cannot tell a real pass from a vacuous one. Redirect the output to a file and chain a positive assertion on a `--- PASS:` line: `go test -run %q -v ./pkg/... > \"${TMPDIR:-/tmp}/x.out\" 2>&1 && grep -F -e '--- PASS' \"${TMPDIR:-/tmp}/x.out\"`", t.pattern, t.pattern)
		}
	}
}

var unmarkup = strings.NewReplacer("`", "", "*", "")

func expectsZero(expect string) bool {
	f := strings.Fields(unmarkup.Replace(expect))
	return len(f) > 0 && strings.TrimRight(f[0], ".,;:") == "0"
}

func printsZero(expect string) bool {
	if expectsZero(expect) {
		return true
	}
	f := strings.Fields(strings.ToLower(unmarkup.Replace(expect)))
	if len(f) < 2 || !in(strings.TrimRight(f[0], ":"), "prints", "printed", "output", "outputs") {
		return false
	}
	if f = f[1:]; in(f[0], "is", "=", ":") {
		f = f[1:]
	}
	return len(f) > 0 && strings.TrimRight(f[0], ".,;:") == "0"
}

var (
	exitWordsRe  = regexp.MustCompile(`(?i)(?:\brc\b|\bexit(?:s|ed)?(?:[ \t-]*(?:code|status))?|\$\?)[ \t]*[:=]?[ \t]*(\d+)`)
	clauseBreaks = []string{". ", ".\n", " — ", " – ", " -- ", ";", "\n"}
)

// clauses splits an Expect cell where a new statement starts, as offsets.
func clauses(s string) (out [][2]int) {
	for start := 0; ; {
		cut, width := len(s), 0
		for _, b := range clauseBreaks {
			if i := strings.Index(s[start:], b); i >= 0 && start+i < cut {
				cut, width = start+i, len(b)
			}
		}
		out = append(out, [2]int{start, cut})
		if width == 0 {
			return out
		}
		start = cut + width
	}
}

func nonZeroExits(expect string) (codes []string) {
	s := unmarkup.Replace(expect)
	for _, m := range exitWordsRe.FindAllStringSubmatch(strings.TrimSpace(s[:clauses(s)[0][1]]), -1) {
		if strings.Trim(m[1], "0") != "" {
			addOnce(&codes, m[1])
		}
	}
	return codes
}
