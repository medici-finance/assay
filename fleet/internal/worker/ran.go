package worker

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/fleet/internal/api"
	"github.com/medici-finance/assay/statusgen/fact"
)

// What go test prints does not say whether a test ran: "ok" is also what a package gets whose tests were all skipped, or whose program
// ended before them. So every check gets GOFLAGS with -exec, whatever its command is, and the program named there keeps each test program
// with its arguments before it runs. A check that passed is then asked once more, with -test.v and beside its own output, what ran.
// Where the command sets GOFLAGS itself, nothing is kept and nothing is known, and then nothing is said.

// keeper is that program. go run uses it too, for programs that are no tests. Neither they nor the tests see it in their environment.
const keeper = `#!/usr/bin/env bash
export GOFLAGS=%s
[ -n "$GOFLAGS" ] || unset GOFLAGS
case " $* " in
*" -test.timeout="* | *" -test.paniconexit0 "*)
	{
		n=$(mktemp -d "${0%%/*}/XXXXXXXX") && ln "$1" "$n/${1##*/}" && env -0 >"$n/env" && pwd >"$n/dir" && printf '%%s\0' "$@" >"$n/args"
	} 2>/dev/null ;;
esac
exec "$@"
`

func (w *worker) keptDir() string { return filepath.Join(w.cfg.Dir, "kept") }

// keepTests sets the keeper up and returns the environment of a check.
func (w *worker) keepTests() ([]string, error) {
	env := w.childEnv()
	at, flags := filepath.Join(w.keptDir(), "keep"), ""
	env = slices.DeleteFunc(env, func(kv string) bool {
		v, ok := strings.CutPrefix(kv, "GOFLAGS=")
		if ok {
			flags = v
		}
		return ok
	})
	if err := os.MkdirAll(w.keptDir(), 0o755); err != nil {
		return nil, err
	}
	quoted := "'" + strings.ReplaceAll(flags, "'", `'\''`) + "'"
	if err := os.WriteFile(at, fmt.Appendf(nil, keeper, quoted), 0o755); err != nil {
		return nil, err
	}
	return append(env, strings.TrimSpace("GOFLAGS="+flags+" -exec="+at)), nil
}

// tally is what one test program says that it did.
type tally struct {
	dir     string // of its package, from the top of the repository
	ran     bool   // a test ran to its end, or it is not known that none did
	skipped int    // tests that were skipped, and fuzz tests that had nothing to try
	early   bool   // it ended with 0, and without having come to its tests
}

var (
	// The mark is what -test.v=test2json puts before what the testing package itself says.
	testLine = regexp.MustCompile("(?m)\x16\\s*--- (PASS|SKIP|FAIL): (\\S+)")
	// A test program is asked again without what writes files or repeats.
	notAgain = regexp.MustCompile(`^-test\.(v|v=.*|count=[1-9]\d*|\w*profile=.*|trace=.*|gocoverdir=.*|outputdir=.*|testlogfile=.*)$`)
	// These do something else than running tests.
	otherWork = regexp.MustCompile(`^-test\.(bench|fuzz|list)=.`)
)

// tallied reads the output of a test program that ended with 0. A test with parts counts for them, and a fuzz test always has parts.
func tallied(out []byte) (t tally) {
	all := testLine.FindAllSubmatch(out, -1)
	for _, m := range all {
		name := string(m[2])
		if slices.ContainsFunc(all, func(o [][]byte) bool { return strings.HasPrefix(string(o[2]), name+"/") }) {
			continue
		}
		if string(m[1]) == "SKIP" || strings.HasPrefix(name, "Fuzz") && !strings.Contains(name, "/") {
			t.skipped++
		} else {
			t.ran = true
		}
	}
	t.early = len(all) == 0 && !bytes.Contains(out, []byte("\x16PASS"))
	return t
}

// The time for asking again, for one test program and for all of a check. What takes longer is taken to run tests.
const (
	askOne = 2 * time.Minute
	askAll = 5 * time.Minute
)

// kept asks the kept test programs what they did, until enough says so. nil: there is none.
func (w *worker) kept(ctx context.Context, enough func(tally) bool) (l []tally, err error) {
	dirs, _ := filepath.Glob(filepath.Join(w.keptDir(), "*", "args"))
	end := time.Now().Add(askAll)
	for _, d := range dirs {
		d = filepath.Dir(d)
		read := func(n string) string { b, _ := os.ReadFile(filepath.Join(d, n)); return string(b) }
		args := strings.Split(strings.TrimSuffix(read("args"), "\x00"), "\x00")
		t := tally{ran: true}
		if left := time.Until(end); left > 0 && !slices.ContainsFunc(args, otherWork.MatchString) {
			again := append([]string{filepath.Join(d, filepath.Base(args[0])), "-test.v=test2json"},
				slices.DeleteFunc(args[1:], notAgain.MatchString)...)
			res, err := w.procs.run(ctx, command{dir: strings.TrimSpace(read("dir")), env: strings.Split(strings.TrimSuffix(read("env"), "\x00"), "\x00"),
				timeout: min(left, askOne), argv: again})
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			if err == nil && res.exit == 0 && !res.timedOut && res.complete {
				t = tallied(res.output)
			}
		}
		t.dir, _ = filepath.Rel(w.repo, strings.TrimSpace(read("dir")))
		if l = append(l, t); enough(t) {
			break
		}
	}
	return l, nil
}

// tested takes the pass away from a check whose go test ran no test. One program that ran some is enough, but where the command names its
// packages, none of them may end before its tests.
func (w *worker) tested(ctx context.Context, c api.Check) (outcome, error) {
	named := goTest.MatchString(c.Run) && !strings.Contains(c.Run, "...")
	l, err := w.kept(ctx, func(t tally) bool { return t.ran && !named })
	if err != nil {
		return outcome{}, err
	}
	i := slices.IndexFunc(l, func(t tally) bool { return t.early })
	ran := slices.ContainsFunc(l, func(t tally) bool { return t.ran })
	skipped := slices.ContainsFunc(l, func(t tally) bool { return t.skipped > 0 })
	switch {
	case i >= 0 && (named || !ran):
		return unknown("the test program of %s ends with success before it comes to its tests", l[i].dir).absentHere(), nil
	case len(l) == 0 || ran:
	case skipped:
		return unknown("every test was skipped, or is a fuzz test with nothing to try").absentHere(), nil
	default:
		return unknown("no test ran").absentHere(), nil
	}
	return outcome{result: fact.Pass}, nil
}

var noTarget = regexp.MustCompile("(?m)^make(?:\\[\\d+\\])?: \\*\\*\\* No rule to make target [`'][^']+'\\.  Stop\\.$")

// notYet: the check failed because the test that it asks for, or the target of the makefile, is not there.
func (w *worker) notYet(ctx context.Context, row api.RowResult) (bool, error) {
	if noTarget.MatchString(row.Output) {
		return true, nil
	}
	l, err := w.kept(ctx, func(t tally) bool { return t != tally{dir: t.dir} })
	return len(l) > 0 && !slices.ContainsFunc(l, func(t tally) bool { return t != tally{dir: t.dir} }), err
}
