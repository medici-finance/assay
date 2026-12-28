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
			return "the last line of its " + x.Kind + " is no number: " + tail(string(redact(last)), 100)
		}
	}
	return ""
}

var (
	colour   = regexp.MustCompile("\x1b\\[[0-9;]*m")
	goTest   = regexp.MustCompile(`\bgo\s+(?:-C\s+\S+\s+)?test\b`)
	goResult = regexp.MustCompile(`(?m)(?:^|")\s*--- (PASS|SKIP|FAIL): `) // the quote: go test -json
	goEnd    = regexp.MustCompile(`(?m)^ok\s+\S+\s.*$`)
	unittest = regexp.MustCompile(`(?m)^Ran (\d+) tests? in [0-9.]+s\s+OK(?: \((.*)\))?$`)
	skipped  = regexp.MustCompile(`\bskipped=(\d+)`)
	// The last line of pytest, the counts of node --test, and those of jest and vitest, when nothing in them ran.
	noneRan = []*regexp.Regexp{
		regexp.MustCompile(`(?m)^(?:=+ )?(?:no tests ran|(?:\d+ (?:deselected|warnings?), )*\d+ (?:skipped|deselected)(?:, \d+ (?:skipped|deselected|warnings?))*) in [0-9.]+s\b`),
		regexp.MustCompile(`(?m)^(?:#|ℹ) tests \d+\n(?:(?:#|ℹ) suites \d+\n)?(?:#|ℹ) pass 0\n(?:#|ℹ) fail 0$`),
		regexp.MustCompile(`(?m)^\s*Tests:?\s+(?:no tests|(?:\d+ (?:skipped|todo|total)[,|\s]*)+(?:\(\d+\))?)$`),
	}
)

// allSkipped: a test run says that it skipped all its tests. For go test only -v and -json show that. Several of its commands are told
// apart by package, unless one of them runs whatever is there: then a package without a test for this machine is nothing special.
func allSkipped(run string, out []byte) bool {
	out = colour.ReplaceAll(bytes.ReplaceAll(out, []byte("\r\n"), []byte("\n")), nil)
	if slices.ContainsFunc(noneRan, func(re *regexp.Regexp) bool { return re.Match(out) }) {
		return true
	}
	for _, m := range unittest.FindAllSubmatch(out, -1) {
		skips := "0"
		if s := skipped.FindSubmatch(m[2]); s != nil {
			skips = string(s[1])
		}
		if string(m[1]) == skips {
			return true
		}
	}
	parts := [][]byte{out}
	if len(goTest.FindAllString(run, -1)) > 1 && !strings.Contains(run, "...") {
		parts = nil
		from := 0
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
