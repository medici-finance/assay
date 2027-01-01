package runner

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/needs"
)

// evidence is what a matcher may look at.
type evidence struct {
	Outcome
	tree   string   // the export the check ran in, for matchers that read a file it wrote
	hollow []string // the filters for which a go test ran no test, whatever became of its output
	hide   []string // granted values, which no reason may repeat
}

// opUnknown on an exit matcher names an exit by which the command itself says it could not
// look. It is the only matcher that can turn an answer into no answer.
const opUnknown = "unknown"

// kinds is the closed set of matchers: what each one measures, and the operators that make
// sense for it. measure returns ok=false when there is nothing there to judge.
var kinds = map[string]struct {
	ops     []string
	measure func(evidence, fact.Expect) (got string, ok bool)
}{
	"exit":     {[]string{"==", ">=", "<=", opUnknown}, func(e evidence, _ fact.Expect) (string, bool) { return strconv.Itoa(e.Exit), true }},
	"stdout":   {textOps, func(e evidence, x fact.Expect) (string, bool) { return text(e.Stdout, x) }},
	"stderr":   {textOps, func(e evidence, x fact.Expect) (string, bool) { return text(e.Stderr, x) }},
	"output":   {textOps, func(e evidence, x fact.Expect) (string, bool) { return text(e.both(), x) }},
	"lines":    {[]string{"==", ">=", "<=", "contains", "excludes"}, lines},
	"jsonpath": {textOps, jsonAt},
	"digest":   {[]string{"=="}, digest},
	"compare":  {[]string{"=="}, compare},
}

var textOps = []string{"==", ">=", "<=", "contains", "excludes", "regex"}

// Validate reports why a check could not be decided even if it ran, or nil.
func Validate(c fact.Check) error {
	if strings.TrimSpace(c.Run) == "" {
		return errors.New("it has no command")
	}
	if strings.ContainsRune(c.Run, 0) {
		return errors.New("its command holds a NUL byte")
	}
	if !slices.ContainsFunc(c.Expect, func(x fact.Expect) bool { return opOf(x) != opUnknown }) {
		return errors.New("no matcher says what a pass is")
	}
	for _, t := range c.Tags {
		if sh, ok := strings.CutPrefix(t, "shell:"); ok {
			return errors.New("it is written for " + sh + ", and only bash is run")
		}
	}
	if c.Timeout != "" {
		if d, err := time.ParseDuration(c.Timeout); err != nil || d <= 0 || d > maxTimeout {
			return fmt.Errorf("timeout: %q is not a time above zero and up to %s, like 35m", c.Timeout, maxTimeout)
		}
	}
	place, ok := fact.ParseEnv(c.Env)
	if !ok {
		return fmt.Errorf("%q names no environment", c.Env)
	}
	for _, t := range c.Needs {
		if _, ok := needs.Name(t); !ok {
			return fmt.Errorf("needs: %q is not a thing a runner can grant", t)
		}
	}
	for i, n := range inputs(place) {
		_, kind, folder := needs.Folder(place.Inputs[i])
		if why := needs.Refused(n); why != "" {
			return errors.New("it asks for the variable " + n + ": " + why)
		} else if folder && (c.Class != "host" || place.Kind != "host" || kind != "dir" && kind != "map" || slices.Contains(inputs(place)[:i], n)) {
			return errors.New("it asks for the folder " + n + ": want host:<name>:" + n + "=dir, or =map, once, on a check of class host")
		}
	}
	named := map[string]bool{}
	for _, entry := range c.Repos {
		name, _, ok := fact.ParseRepo(entry)
		if !ok || named[name] {
			return fmt.Errorf("repos: %q is not one repository's name, given once", entry)
		}
		named[name] = true
	}
	if c.In != "" && !named[c.In] {
		return fmt.Errorf("in: %q is not one of its repos", c.In)
	}
	for _, x := range c.Expect {
		k, ok := kinds[x.Kind]
		if !ok {
			return fmt.Errorf("unknown matcher kind %q", x.Kind)
		}
		op := opOf(x)
		if !slices.Contains(k.ops, op) {
			return fmt.Errorf("matcher %s has no operator %q", x.Kind, op)
		}
		number := op == ">=" || op == "<=" || x.Kind == "exit" || x.Kind == "lines" && op == "=="
		if _, err := strconv.Atoi(x.Value); number && err != nil {
			return fmt.Errorf("matcher %s %s needs a whole number, not %q", x.Kind, op, x.Value)
		}
		if op == "regex" {
			if _, err := regexp.Compile(x.Value); err != nil {
				return fmt.Errorf("matcher %s: %v", x.Kind, err)
			}
		}
		if x.Value == "" && op != "==" {
			return fmt.Errorf("matcher %s %s has no value, so it decides nothing", x.Kind, op)
		}
	}
	return nil
}

func opOf(x fact.Expect) string {
	if x.Op == "" {
		return "=="
	}
	return x.Op
}

// Judge says whether an outcome is what a check asks for, for a caller that ran it on its own. dir
// is where it ran. A check that Validate refuses has no answer.
func Judge(c fact.Check, o Outcome, dir string) fact.Result {
	if Validate(c) != nil {
		return fact.Unknown
	}
	res, _ := judge(c.Expect, evidence{Outcome: o, tree: dir})
	return res
}

// judge decides a check that ran and validated. Exit 0 is required unless a matcher says
// which exit is; output alone never excuses a failing command.
func judge(want []fact.Expect, e evidence) (fact.Result, string) {
	exitNamed := false
	for _, x := range want {
		if x.Kind != "exit" {
			continue
		}
		if opOf(x) != opUnknown {
			exitNamed = true
		} else if x.Value == strconv.Itoa(e.Exit) {
			return fact.Unknown, fmt.Sprintf("exit %d means the command could not look", e.Exit)
		}
	}
	if !exitNamed {
		want = append([]fact.Expect{{Kind: "exit", Op: "==", Value: "0"}}, want...)
	}
	res, why := fact.Pass, ""
	for _, x := range want {
		if opOf(x) == opUnknown {
			continue
		}
		r, w := match(x, e)
		if r == fact.Fail {
			return r, w
		}
		if r == fact.Unknown && res == fact.Pass {
			res, why = r, w
		}
	}
	return res, why
}

func match(x fact.Expect, e evidence) (fact.Result, string) {
	got, ok := kinds[x.Kind].measure(e, x)
	name := strings.TrimSpace(x.Kind + " " + x.Path)
	if !ok {
		return fact.Unknown, name + ": nothing there to compare"
	}
	op := opOf(x)
	if holds(op, got, x) {
		return fact.Pass, ""
	}
	if got = seenAs(got, x, e); len(got) > 80 { // a cut or a quoted value would not be found later
		got = got[:80] + "..."
	}
	return fact.Fail, fmt.Sprintf("%s: want %s %q, got %q", name, op, x.Value, got)
}

// seenAs is what a reason may say was there. It is measured again in the output as shown: some matchers
// take a part of it or put it in another form.
func seenAs(got string, x fact.Expect, e evidence) string {
	if len(e.hide) == 0 {
		return got
	} else if x.Kind == "digest" && x.Path != "" {
		return "another" // the file may hold a value
	}
	e.Stdout, e.Stderr = []byte(mask(string(e.Stdout), e.hide)), []byte(mask(string(e.Stderr), e.hide))
	got, _ = kinds[x.Kind].measure(e, x)
	return mask(got, e.hide)
}

func holds(op, got string, x fact.Expect) bool {
	switch op {
	case ">=", "<=":
		g, err1 := strconv.Atoi(got)
		w, err2 := strconv.Atoi(x.Value)
		return err1 == nil && err2 == nil && (op == ">=" && g >= w || op == "<=" && g <= w)
	case "contains", "excludes":
		if x.Kind == "lines" { // measured as "found" or "absent"
			return got == map[string]string{"contains": "found", "excludes": "absent"}[op]
		}
		return strings.Contains(got, x.Value) == (op == "contains")
	case "regex":
		re, err := regexp.Compile(x.Value)
		return err == nil && re.MatchString(got)
	}
	if x.Kind == "exit" || x.Kind == "lines" {
		g, err1 := strconv.Atoi(got)
		w, err2 := strconv.Atoi(x.Value)
		return err1 == nil && err2 == nil && g == w
	}
	return got == strings.TrimSpace(x.Value)
}

// text is a stream as a matcher sees it: for a number, the last whole number on its last
// non-empty line, which covers a bare count and grep's "file:count"; for equality, trimmed.
func text(b []byte, x fact.Expect) (string, bool) {
	switch opOf(x) {
	case ">=", "<=":
		b = bytes.TrimSpace(b)
		return lastNumber(string(b[bytes.LastIndexByte(b, '\n')+1:]))
	case "==":
		return string(bytes.TrimSpace(b)), true
	}
	return string(b), true
}

func lastNumber(s string) (string, bool) {
	digit := func(r rune) bool { return r >= '0' && r <= '9' }
	end := strings.LastIndexFunc(s, digit) + 1
	if end == 0 {
		return "", false
	}
	start := end
	for start > 0 && digit(rune(s[start-1])) {
		start--
	}
	_, err := strconv.Atoi(s[start:end])
	return s[start:end], err == nil
}

// lines counts non-empty lines, or for contains/excludes looks for one equal to Value.
// Path names the stream; stdout when empty.
func lines(e evidence, x fact.Expect) (string, bool) {
	b := e.Stdout
	switch x.Path {
	case "", "stdout":
	case "stderr":
		b = e.Stderr
	case "output":
		b = e.both()
	default:
		return "", false
	}
	n, found := 0, false
	for l := range bytes.Lines(b) {
		l = bytes.TrimSpace(l)
		if len(l) > 0 {
			n++
		}
		found = found || string(l) == strings.TrimSpace(x.Value)
	}
	if op := opOf(x); op == "contains" || op == "excludes" {
		if found {
			return "found", true
		}
		return "absent", true
	}
	return strconv.Itoa(n), true
}

// jsonAt reads stdout as one JSON value and follows a dotted path ("a.b[0].c", "$.a").
func jsonAt(e evidence, x fact.Expect) (string, bool) {
	d := json.NewDecoder(bytes.NewReader(e.Stdout))
	d.UseNumber()
	var v any
	if d.Decode(&v) != nil {
		return "", false
	}
	if _, err := d.Token(); !errors.Is(err, io.EOF) {
		return "", false
	}
	path := strings.TrimPrefix(strings.NewReplacer("[", ".", "]", "").Replace(x.Path), "$")
	for _, key := range strings.Split(path, ".") {
		if key == "" {
			continue
		}
		switch at := v.(type) {
		case map[string]any:
			next, ok := at[key]
			if !ok {
				return "", false
			}
			v = next
		case []any:
			i, err := strconv.Atoi(key)
			if err != nil || i < 0 || i >= len(at) {
				return "", false
			}
			v = at[i]
		default:
			return "", false
		}
	}
	if s, ok := v.(string); ok {
		return s, true
	}
	b, err := json.Marshal(v)
	return string(b), err == nil
}

// digest is the sha256 of stdout, or of the file Path names in the tree after the run.
func digest(e evidence, x fact.Expect) (string, bool) {
	b := e.Stdout
	if x.Path != "" {
		var ok bool
		if b, ok = fileIn(e.tree, x.Path); !ok {
			return "", false
		}
	}
	s := sha256.Sum256(b)
	return "sha256:" + hex.EncodeToString(s[:]), true
}

// compare asks whether two files of the tree hold the same bytes after the run.
func compare(e evidence, x fact.Expect) (string, bool) {
	a, ok1 := fileIn(e.tree, x.Path)
	b, ok2 := fileIn(e.tree, x.Value)
	if !ok1 || !ok2 {
		return "", false
	}
	if bytes.Equal(a, b) {
		return strings.TrimSpace(x.Value), true
	}
	return "different content", true
}

// fileIn never follows a link out of the tree: the check could have planted one.
func fileIn(tree, name string) ([]byte, bool) {
	root, err := os.OpenRoot(tree)
	if err != nil {
		return nil, false
	}
	defer func() { _ = root.Close() }()
	if st, err := root.Stat(name); err != nil || !st.Mode().IsRegular() { // opening a pipe would wait for ever
		return nil, false
	}
	f, err := root.Open(name)
	if err != nil {
		return nil, false
	}
	defer func() { _ = f.Close() }()
	if st, err := f.Stat(); err != nil || !st.Mode().IsRegular() || st.Size() > maxOutput {
		return nil, false
	}
	b, err := io.ReadAll(f)
	return b, err == nil
}

var (
	// Bash 3.2 can omit the line number under either name. Require the shell name and full diagnostic.
	shellNotFoundRe = regexp.MustCompile(`(?m)^(?:\S+: (?:line )?\d+: .+: (?:command )?not found|(?:\S*/)?(?:ba)?sh: .+: command not found)$`)
	goNoTestsRe     = regexp.MustCompile(`(?m)(?:^testing: warning: no tests to run$|\[no tests to run\]$|\[no test files\]$)`)
	goRanRe         = regexp.MustCompile(`(?m)(?:^ok\s+\S+\s+(?:\(cached\)|[0-9.]+s)(?:\s+coverage: [^\[\n]*)?$|^\s*--- (?:PASS|SKIP|FAIL): )`)
	goPassRe        = regexp.MustCompile(`(?m)^--- PASS: (\S+)`)
	goTestRe        = regexp.MustCompile(`\bgo\s+(?:-C\s+\S+\s+)?test\b`)
	goRunRe         = regexp.MustCompile(`\s-(?:test\.)?run[= ]\s*("[^"]*"|'[^']*'|\S+)`)
	shellVarRe      = regexp.MustCompile(`^[^'].*\$[A-Za-z_{]|^\$`)
	// a tool's own words for something that is not in a sandbox: another machine, never loopback,
	// or a file in a place where only somebody's own machine has files
	missingRe = regexp.MustCompile(`(?i)could not resolve host|temporary failure in name resolution|network is unreachable|cannot connect to the docker daemon|gh auth login` +
		`|(?m:^|[\s'"=:(])/(?:opt|home|root|users|mnt|srv)/[^\n]*: no such file or directory|no such file or directory: '/(?:opt|home|root|users|mnt|srv)/[^'\n]*`)
	goLostRe = regexp.MustCompile(`(?m)^go: cannot find GOROOT directory`)
	// a tool's own words for a file, a folder or a package that is not there
	goneRe      = regexp.MustCompile(`(?m)^.*(?:[Nn]o such file or directory|directory not found|cannot find (?:package|module)|is not in std).*$`)
	lookupRe    = regexp.MustCompile(`module lookup disabled by GOPROXY=off`)
	goResolveRe = regexp.MustCompile(`module lookup disabled by GOPROXY=off|\(running go [^)]*GOTOOLCHAIN=local\)|missing go\.sum entry|modcache/cache(?:/download/\S*)?: read-only file system`)
)

var (
	// the words for what nothing gets in here: a sandbox of its own, a file given to another user, and
	// a root folder that is known to belong to root
	refusedRe = regexp.MustCompile(`bwrap: setting up uid map: Read-only file system|could not start the sandbox: fork/exec /proc/self/exe: read-only file system|\bchown /\S*: invalid argument|untrusted installation directory:? /(?:[.:]?\s|\.?$)`)
	goTurnRe  = regexp.MustCompile(`^(?:=== (RUN|NAME|CONT|PAUSE) +(\S+)|( *)--- (FAIL|PASS|SKIP): (\S+) \([0-9.]+s\))$`)
	goEndRe   = regexp.MustCompile(`^(?:ok  |\?   |FAIL)\t\S`)
	saidRe    = regexp.MustCompile(`^ *[^\s:]+\.go:\d+: `) // how a message of a test begins
	// a race that go found, perhaps in no test, or what go test says of a test, behind something that was printed
	// without an end of line
	gluedRe    = regexp.MustCompile(`^WARNING: DATA RACE$|=== (?:RUN|NAME|CONT|PAUSE) |--- FAIL: | {4}[^\s:]+\.go:\d+: `)
	testNameRe = regexp.MustCompile(`\b(?:Test|Fuzz|Example|Benchmark)[\w/.#=,:+-]*`)
)

// floorRun is the one script whose refused tests may excuse a check. It says any other failure as one of a test.
const floorRun = "bash tools/desk/internal/regression/check-floor.sh"

// plainRe is any other command that they may excuse: go, cd and a look at the format, joined by &&. So the go test
// that failed is the last thing that ran, and all that it said is there. What is not known here is not plain: a
// flag like -exec or a variable like PATH can put another program in the place of go's.
var plainRe = func() *regexp.Regexp {
	const (
		text  = `(?:[^"\\$` + "`" + `\n]|\$[|)])*\$?"` // the $ is none for the shell
		bare  = `[\w./:=,+@%^][\w./:=,+@%^-]*`
		word  = `(?:` + bare + `|'(?:[^-'\n][^'\n]*)?'|""|"[^-"\\$` + "`" + `\n]` + text + `)`
		value = `(?:[\w./:=,+@%^-]*|'[^'\n]*'|"` + text + `)`
		set   = `(?:GOFLAGS=-buildvcs=false|GIT_CONFIG_KEY_\d=grep\.\w+|` + // these names are all that checks use
			`(?:GOWORK|GOOS|GOARCH|GOPROXY|GOSUMDB|GIT_CONFIG_COUNT|GIT_CONFIG_VALUE_\d|GIT_NO_REPLACE_OBJECTS|GH_TOKEN|CLI_OWNER|DESKWT_PERF_N)=` + value + `)`
		flag   = `--?(?:run|skip|count|v|timeout|race|tags|bench|benchmem|short)(?:=` + value + `)?`
		format = `-z "\$\(gofmt -l(?: +` + bare + `)+\)"`
		part   = `(?:cd +` + word + `|export +` + set + `|test ` + format + `|\[ ` + format + ` \]|` +
			`(?:` + set + ` +)*go(?: +-C +` + word + `)? +(?:vet|build|list|test)(?: +(?:` + flag + `|` + word + `))*)`
	)
	return regexp.MustCompile(`^\s*` + part + `(?:\s*&&\s*` + part + `)*\s*$`)
}()

// refused returns those words if nothing else explains why c failed: its command is one of those above, every test
// that failed needed what they name, and each thing that c expects and did not get is the exit or the word of one
// of those tests. In doubt c failed.
func refused(c fact.Check, e evidence) string {
	if (c.Run != floorRun || c.In != "") && !plainRe.MatchString(c.Run) {
		return ""
	}
	words, belongs := refusedAll(e.both())
	if words == "" {
		return ""
	}
	for _, x := range c.Expect {
		if opOf(x) == opUnknown {
			continue
		}
		if r, _ := match(x, e); r == fact.Pass || x.Kind == "exit" && opOf(x) == "==" && x.Value == "0" {
			continue
		}
		names := testNameRe.FindAllString(strings.ReplaceAll(x.Value, `\`, ""), -1)
		if opOf(x) == "excludes" || len(names) == 0 || slices.ContainsFunc(names, func(n string) bool { return !belongs(n) }) {
			return ""
		}
	}
	return words
}

// maxName bounds the name of a test here, since it is looked up again for each line behind it.
const maxName = 4096

// refusedAll returns those words if they are in the own message of every test that failed, nothing but failed
// tests made a go test fail, and the output ends with it. Else it is "": it accepts only what go test itself
// writes in and around a test, and beside the tests what was printed there. With -v a test prints between its own
// messages. So from the first such test on a printed line is accepted only if go test could have written it at that
// place, and a message without the words counts against each test that was running, whoever it seems to belong to.
// belongs tells the tests that the words explain: one that failed, and a part that one of them did not get to. The
// output does not tell t.Log from t.Error, so any message without the words counts as an error. One order that a test
// can print still hides an error: its own result, the end of its package and the start of another test before the
// error, and the result of that one and its own start behind it.
//
// The tests that are judged write the output, up to maxOutput, and no limit of theirs holds here. So the time and
// the memory have to grow in line with it: nothing looks again at every message or at every test.
func refusedAll(out []byte) (words string, belongs func(string) bool) {
	type test struct {
		done          bool // it has a result
		failed, inner bool // inner: a part of it failed
		said          bool // it had a message
	}
	type message struct {
		of, words string
	}
	tests, now, in := map[string]*test{}, "", 0 // in: how far the messages of now are indented
	var open *message                           // the last one, if it can go on
	var fresh []string                          // the tests that started behind the last message without the words
	// those that such a message counts against. A test can print the end of a package, so it stays behind one.
	against := map[string]bool{}
	first := ""                    // the first words
	verbose := false               // from the first test that says when it starts to the end
	ended := ""                    // PASS or FAIL, if the tests said it themselves, which they do not after a crash
	tail := ""                     // the last line
	explained := map[string]bool{} // true: it had the words itself
	closed := func() {
		if open != nil && open.words == "" {
			against[open.of] = true
			for _, name := range fresh {
				if !tests[name].done {
					against[name] = true
				}
			}
			fresh = fresh[:0]
		} else if open != nil {
			first = cmp.Or(first, open.words)
		}
		open = nil
	}
	for line := range strings.Lines(string(out)) {
		line = strings.TrimRight(line, "\r\n")
		before := tail
		tail = line
		if goEndRe.MatchString(line) {
			closed()
			failed := slices.DeleteFunc(slices.Sorted(maps.Keys(tests)), func(name string) bool { return !tests[name].failed })
			running := slices.ContainsFunc(slices.Collect(maps.Values(tests)), func(t *test) bool { return !t.done })
			if pass := !strings.HasPrefix(line, "FAIL"); pass && (len(failed) > 0 || len(tests) > 0 && ended != "PASS") || running {
				return "", nil // a test printed this line, or it ended all
			} else if !pass {
				if len(failed) == 0 || ended != "FAIL" {
					return "", nil
				}
				words = first
				for _, name := range failed {
					if i := strings.LastIndex(name, "/"); i > 0 && tests[name[:i]] != nil {
						tests[name[:i]].inner = true
					}
				}
				for _, name := range failed {
					if explained[name] = tests[name].said; against[name] || !tests[name].said && !tests[name].inner {
						return "", nil
					}
				}
			}
			tests, now, fresh, ended = map[string]*test{}, "", fresh[:0], ""
			continue
		}
		if ended != "" {
			if line != "exit status 1" { // go adds this one in the folder of the package
				return "", nil // the package says it behind its tests
			}
			continue
		}
		if m := goTurnRe.FindStringSubmatch(line); m != nil {
			closed()
			turn, blanks, result, name := m[1], m[3], m[4], m[2]+m[5]
			whole, _, part := strings.Cut(name, "/")
			t, outer := tests[name], tests[whole]
			switch {
			case len(name) > maxName,
				result != "" && (blanks == "") == part,                     // blanks were printed in front of it
				part && (outer == nil || outer.done != (result != "")),     // the parts have their results behind the whole test
				t != nil && t.done && (verbose || t.failed),                // with -count it runs again, and one failure does not explain the other
				(verbose || result == "") && (t == nil) != (turn == "RUN"): // it never started, or it starts again
				return "", nil
			}
			if t == nil || t.done {
				t = &test{}
				tests[name], fresh = t, append(fresh, name)
			}
			now, in, verbose = name, len(blanks)+4, verbose || result == ""
			t.done, t.failed = result != "", result == "FAIL"
			continue
		}
		if line == "FAIL" && len(tests) == 0 && strings.Contains(before, "\t") {
			continue // it is the one behind the packages
		}
		if line == "FAIL" || line == "PASS" {
			ended = line
			continue
		}
		indent := len(line) - len(strings.TrimLeft(line, " "))
		for ; now != "" && indent < in; in -= 4 {
			now = now[:max(0, strings.LastIndex(now, "/"))] // it goes on with the outer test, or beside all
		}
		t, said := tests[now], saidRe.FindString(line)
		switch {
		case gluedRe.MatchString(line[len(said):]), verbose && (t == nil || t.done):
			return "", nil
		case t == nil:
			if said != "" {
				return "", nil
			}
			continue
		case said != "":
			closed()
			t.said, open = true, &message{of: now}
		case open == nil || indent < in+4:
			return "", nil
		}
		if w := strings.TrimSpace(refusedRe.FindString(line)); w != "" {
			open.words = w
		}
	}
	if ended != "" || tail != "FAIL" && !strings.HasPrefix(tail, "FAIL\t") {
		return "", nil
	}
	return words, func(name string) bool {
		if _, ok := explained[name]; ok {
			return true
		}
		for i := strings.LastIndex(name, "/"); i > 0; i = strings.LastIndex(name[:i], "/") {
			if explained[name[:i]] {
				return true
			}
		}
		return false
	}
}

// probeList names the scripts that may have the login of the cluster.
const probeList = "docs/streams/.pod-probes"

// Probe says why c may not run, or "": the login of the cluster goes to one call of a script that
// is in listed, and to nothing beside it.
func Probe(c fact.Check, listed []string) string {
	if !slices.Contains(needs.Uses(c), needs.Cluster) {
		return ""
	}
	const then = ": call a script that " + probeList + " lists by its path from the top of the repository, or let the owner add yours there; or make it a check of class human, which a person accepts with the work"
	switch file, ok := needs.Call(c.Run); {
	case !ok:
		return "needs the cluster and is not one plain call of a script with its arguments" + then
	case c.In != "":
		return "needs the cluster and starts in " + c.In + ", and only a script of this repository gets there" + then
	case !slices.Contains(listed, file):
		return "needs the cluster and calls " + file + ", which is not listed" + then
	}
	return ""
}

// ShellMissed names a command the shell could not start, or "". Its exit alone does not
// show this: a later stage, "||" or "!" can turn it into success.
func ShellMissed(o Outcome) string {
	if o.Exit == 126 || o.Exit == 127 {
		return fmt.Sprintf("the shell could not run the command (exit %d): %s", o.Exit, lastLine(o.Stderr))
	}
	if m := shellNotFoundRe.Find(o.Stderr); m != nil {
		return "the shell could not run part of the command: " + string(m)
	}
	return ""
}

// gone says what a check that did not pass named in vain, if a tool said so. It changes no result:
// a check can fail for another reason beside it.
func gone(run string, e evidence) string {
	if RanNoTests(run, e.Outcome) {
		return "; a go test found no tests to run"
	}
	line := goneRe.Find(e.both())
	switch {
	case line == nil:
		return ""
	case len(line) > 200: // not cut, since half of a secret would not be masked
		return "; it names what is not there, as its output says"
	}
	return "; it names what is not there: " + strings.Join(strings.Fields(tail(line, e.hide)), " ")
}

// RanNoTests reports that go test found nothing to run: in no package, or for one of several
// go test commands, which only the names of the tests that passed can tell apart. It looks at
// the command for its -run patterns and for nothing else.
func RanNoTests(run string, o Outcome) bool {
	b := o.both()
	if !goNoTestsRe.Match(b) {
		return false
	}
	if !goRanRe.Match(b) {
		return true
	}
	filters := goRunRe.FindAllStringSubmatch(run, -1)
	if len(goTestRe.FindAllString(run, -1)) < 2 && !slices.ContainsFunc(filters, func(m []string) bool { return shellVarRe.MatchString(m[1]) }) {
		return false // some packages have nothing for this one filter, as usual
	}
	passed := goPassRe.FindAllSubmatch(b, -1)
	return slices.ContainsFunc(filters, func(m []string) bool {
		top, _, _ := strings.Cut(strings.Trim(m[1], `"'`), "/")
		re, err := regexp.Compile(top)
		return top != "^$" && (err != nil || !slices.ContainsFunc(passed, func(p [][]byte) bool { return re.Match(p[1]) }))
	})
}
