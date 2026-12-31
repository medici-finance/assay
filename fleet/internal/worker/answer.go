package worker

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/fleet/internal/api"
	"github.com/medici-finance/assay/statusgen/fact"
)

// noProgram is a shell's word for a program that is not on its PATH. A script of the repository has a path or is given to a shell, and
// then the word is "No such file".
var noProgram = regexp.MustCompile(`(?m)^\S+: (?:line )?\d+: [^\s/:]+: (?:command )?not found$|^\S*\benv: \S+: No such file or directory$`)

// saysUnknown: the check itself says that this exit means it could not look.
func saysUnknown(c api.Check, exit int) bool {
	return slices.ContainsFunc(c.Expect, func(x fact.Expect) bool {
		return x.Kind == "exit" && x.Op == "unknown" && x.Value == strconv.Itoa(exit)
	})
}

// fileLimit is the size above which statusgen's runner does not compare a file.
const fileLimit = 32 << 20

// tooMuch: a file that the check compares is there, but is not one that can be compared.
func tooMuch(c api.Check, dir string) bool {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return true
	}
	defer func() { _ = root.Close() }()
	for _, x := range c.Expect {
		names := map[string][]string{"compare": {x.Path, x.Value}, "digest": {x.Path}}[x.Kind]
		for _, n := range names {
			st, err := root.Stat(n)
			if n != "" && (err == nil && (!st.Mode().IsRegular() || st.Size() > fileLimit) || err != nil && !errors.Is(err, fs.ErrNotExist)) {
				return true
			}
		}
	}
	return false
}

// count is a line that is a number: alone, behind a label as grep and many scripts write it, or before a name as wc does.
var count = regexp.MustCompile(`^(?:.*[:=]\s*)?\d+(?:\s+\S+)?$`)

// noNumber: the check wants a small number, and the line it is read from is none. The last digits of any text would do otherwise, as in
// "suite v1". A lower bound is left alone: an accident seldom meets it, and honest checks use it on lines of text.
func noNumber(c api.Check, res ran) string {
	for _, x := range c.Expect {
		out, text := map[string][]byte{"stdout": res.stdout, "stderr": res.stderr, "output": slices.Concat(res.stdout, res.stderr)}[x.Kind]
		if !text || x.Op != "<=" {
			continue
		}
		out = bytes.TrimSpace(out)
		if last := bytes.TrimSpace(out[bytes.LastIndexByte(out, '\n')+1:]); !count.Match(last) {
			return "the last line of its " + x.Kind + " is no number: " + tail(last, 100)
		}
	}
	return ""
}

var (
	colour   = regexp.MustCompile("\x1b\\[[0-9;]*m")
	goTest   = regexp.MustCompile(`\bgo\s+(?:-C\s+\S+\s+)?test\b`)
	goResult = regexp.MustCompile(`(?m)(?:^|")\s*--- (PASS|SKIP|FAIL): `) // the quote: go test -json
	goEnd    = regexp.MustCompile(`(?m)^ok\s+\S+\s.*`)
	// The last line of pytest, the counts of node --test, and those of jest and vitest, when nothing in them ran. A test that is expected
	// to fail, or still to do, shows nothing when it fails.
	noneRan = []*regexp.Regexp{
		regexp.MustCompile(`(?m)^(?:=+ )?(?:no tests ran|(?:\d+ warnings?, )*\d+ (?:skipped|deselected|xfailed)(?:, \d+ (?:skipped|deselected|xfailed|warnings?))*) in [0-9.]+s\b`),
		regexp.MustCompile(`(?m)^(?:#|ℹ) tests \d+\n(?:(?:#|ℹ) suites \d+\n)?(?:#|ℹ) pass 0\n(?:#|ℹ) fail 0$`),
		regexp.MustCompile(`(?m)^\s*Tests:?\s+(?:no tests|(?:\d+ (?:skipped|todo|total)[,|\s]*)+(?:\(\d+\))?)$`),
	}
	unittest     = regexp.MustCompile(`(?m)^Ran (\d+) tests? in [0-9.]+s\s+OK(?: \((.*)\))?$`)
	notRun       = regexp.MustCompile(`\b(?:skipped|expected failures)=(\d+)`)
	unittestPass = regexp.MustCompile(`(?m) \.\.\. ok$|^[sxu]*\.[.sxu]*$`) // one test, with -v and without
	tapPlan      = regexp.MustCompile(`(?m)^1\.\.[1-9]\d*\b`)
	tapLine      = regexp.MustCompile(`(?mi)^\s*(not )?ok \d+\b(?: -)?([^#\n]*)(# (?:skip|todo))?`)
	nodeTodo     = regexp.MustCompile(`(?m)^\s*✖ (.+?)(?: \([0-9.]+ms\))? # TODO`)
	nodePass     = regexp.MustCompile(`(?m)^(?:#|ℹ) pass ([1-9]\d*)$`)
	nodeFile     = regexp.MustCompile(`(?m)^(?:ok \d+ - |✔ )\S+\.[cm]?[jt]s(?: \([0-9.]+ms\))?$`)
)

// allSkipped: a test run says that it skipped all its tests. For go test only -v and -json show that. Several of its commands are told
// apart by package, unless one of them runs whatever is there: then a package without a test for this machine is nothing special.
func allSkipped(run string, out []byte) bool {
	out = colour.ReplaceAll(bytes.ReplaceAll(out, []byte("\r\n"), []byte("\n")), nil)
	if slices.ContainsFunc(noneRan, func(re *regexp.Regexp) bool { return re.Match(out) }) {
		return true
	}
	from := 0
	for _, at := range unittest.FindAllSubmatchIndex(out, -1) {
		n, _ := strconv.Atoi(string(out[at[2]:at[3]]))
		for _, k := range notRun.FindAllSubmatch(out[at[0]:at[1]], -1) { // a class that is skipped as a whole counts here and not as a test
			skips, _ := strconv.Atoi(string(k[1]))
			n -= skips
		}
		if n <= 0 && !unittestPass.Match(out[from:at[0]]) {
			return true
		}
		from = at[1]
	}
	if m := nodePass.FindSubmatch(out); m != nil && strconv.Itoa(len(nodeFile.FindAll(out, -1))) == string(m[1]) {
		return true // node counts a file without a test as a test that passed
	}
	if lines := tapLine.FindAllSubmatch(out, -1); tapPlan.Match(out) && len(lines) > 0 &&
		!slices.ContainsFunc(lines, func(m [][]byte) bool { return len(m[3]) == 0 }) {
		return true
	}
	parts := [][]byte{out}
	if len(goTest.FindAllString(run, -1)) > 1 && !strings.Contains(run, "...") {
		parts, from = nil, 0
		for _, at := range goEnd.FindAllIndex(out, -1) {
			parts = append(parts, out[from:at[1]])
			from = at[1]
		}
		parts = append(parts, out[from:])
	}
	return slices.ContainsFunc(parts, func(b []byte) bool {
		all := goResult.FindAllSubmatch(b, -1)
		return len(all) > 0 && !slices.ContainsFunc(all, func(m [][]byte) bool { return string(m[1]) != "SKIP" })
	})
}

var (
	pyRunner = regexp.MustCompile(`^\s*(?:cd [^\s;&|]+ && )?(?:python3?(?: -[BIu])* -m (?:unittest|pytest)|pytest)\b[^|;&<>` + "`" + `$()\n]*$`)
	noReport = regexp.MustCompile(`\s(?:-qq|-q.*\s-q|--co\b|--collect-only|--no-summary|-h|--help|--version)`)
	pyReport = regexp.MustCompile(`\b\d+ [a-z]+(?:, \d+ [a-z]+)* in [0-9.]+s\b`)
)

// endedEarly: a test run of Python that is all of the command ended with success and without its last lines, so something ended it before.
func endedEarly(run string, out []byte) bool {
	return pyRunner.MatchString(run) && !noReport.MatchString(run) && !pyReport.Match(colour.ReplaceAll(out, nil))
}

var crash = regexp.MustCompile(`(?m)^Traceback \(most recent call last\):$|^panic: |^goroutine \d+ \[running\]:$|^\s+at .*\(?node:internal/modules/`)

const marked = "a test fails, and counts as passed because it is marked as still to do: "

// doubt says why a pass may be none, though that cannot be told from the output alone, so that the owner looks; "" when it does not.
func doubt(c api.Check, res ran) string {
	for _, m := range tapLine.FindAllSubmatch(res.output, -1) {
		if len(m[1]) > 0 && bytes.EqualFold(m[3], []byte("# todo")) {
			return marked + tail(bytes.TrimSpace(m[2]), 100)
		}
	}
	if m := nodeTodo.FindSubmatch(colour.ReplaceAll(res.output, nil)); m != nil {
		return marked + tail(m[1], 100)
	}
	if res.exit != 0 && crash.Match(res.stderr) && !slices.ContainsFunc(c.Expect, func(x fact.Expect) bool { return x.Kind != "exit" }) {
		return "it wants the command to fail, and the command crashed, which need not be the refusal that is meant"
	}
	return ""
}
