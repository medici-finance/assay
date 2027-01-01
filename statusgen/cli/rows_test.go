package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// The checks that run here, and those in a container.
const onHost, boxed = "4,5", "1,2,3"

const pinned = "example.invalid/img@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

// halves is a delivered brief with three checks for a container and two for this machine. Each check
// leaves a file of its name in a folder: a stand-in docker does so for the first three. The delivery
// itself may bring further checks.
func halves(t *testing.T, brought ...string) (r repo, ran func() string, check func() (int, string)) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-ins are shell scripts")
	}
	r = newRepo(t)
	jobRoster(t)
	bin, left := t.TempDir(), t.TempDir()
	docker := `#!/bin/bash
[ "$1" = run ] || exit 0
for a; do case $a in type=bind,*,target=/check) a=${a%,target=/check}; echo yes >"${a#*source=}/go/began";; esac; done # as bash in there does first
bash -c "${*: -1}"
`
	if err := os.WriteFile(filepath.Join(bin, "docker"), []byte(docker), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	page := brief("01", "depends: []\n")
	head, rest, _ := strings.Cut(page, "  - {id: c1")
	_, rest, _ = strings.Cut(rest, "\n")
	line := func(n int, class string) string {
		return fmt.Sprintf("  - {id: \"%d\", class: %s, text: works, run: \"touch %s/%d; test ! -e %s/broken-%d\", expect: [{kind: exit, value: \"0\"}]}\n", n, class, left, n, left, n)
	}
	for n, class := range []string{"ci", "ci", "ci", "host", "host"} {
		head += line(n+1, class)
	}
	r.write("docs/streams/alpha/brief-01-one.md", head+rest)
	r.commit(checker, "plan it")
	for n, class := range brought {
		head += line(n+6, class)
	}
	r.write("docs/streams/alpha/brief-01-one.md", head+rest)
	r.write("src/01.txt", "done\n")
	sha := r.commit(worker, "add it (#7)\n\nBrief: alpha/01")
	r.run("reconcile", "--apply")
	r.commit(worker, "record the delivery")
	ran = func() string {
		files, _ := filepath.Glob(left + "/[0-9]")
		var ids []string
		for _, f := range files {
			ids = append(ids, filepath.Base(f))
			_ = os.Remove(f)
		}
		return strings.Join(ids, ",")
	}
	check = func() (int, string) {
		code, out, errs := r.run("verifyrun", "alpha/01", "--check", "--forge-snapshot", r.snapshot(r.merged(sha)))
		return code, out + errs
	}
	t.Setenv("LEFT", left)
	return r, ran, check
}

// verify is a run of the named checks, all when there are none, and its record landed.
func (r repo) verify(rows string) (code int, out string) {
	r.Helper()
	r.identity(checker)
	args := []string{"verifyrun", "alpha/01", "--sandbox", "container", "--image", pinned}
	if rows != "" {
		args = append(args, "--rows", rows)
	}
	if rows == onHost {
		args[3] = "none"
	}
	code, out, errs := r.run(args...)
	r.commit(checker, "record the run")
	return code, out + errs
}

// TestRowsRunsOnlyTheNamed: only the named checks run, in a container as here, and only they are recorded.
func TestRowsRunsOnlyTheNamed(t *testing.T) {
	r, ran, check := halves(t)
	for rows, want := range map[string]string{"2,4": "2,4", "1": "1", "5": "5"} {
		before := r.git("ls-files", "docs/streams/alpha/records/01")
		if code, out := r.verify(rows); code != Yes || ran() != want {
			t.Fatalf("--rows %s: exit %d\n%s", rows, code, out)
		}
		for f := range strings.Lines(r.git("ls-files", "docs/streams/alpha/records/01")) {
			if f = strings.TrimSpace(f); !strings.Contains(before, f) {
				var got []string
				for _, m := range regexp.MustCompile(`"id": "(\d)"`).FindAllStringSubmatch(r.read(f), -1) {
					got = append(got, m[1])
				}
				if strings.Join(got, ",") != want {
					t.Errorf("--rows %s: the record names %q\n%s", rows, got, r.read(f))
				}
			}
		}
	}
	if code, out := check(); code != Unchecked || !strings.HasSuffix(out, "unknown: 3\n") {
		t.Errorf("--check with 3 still open: exit %d\n%s", code, out)
	}
	if code, out := r.verify("2,6"); code != Unchecked || ran() != "" {
		t.Errorf("a check nobody knows: exit %d\n%s", code, out)
	}
	if code, out := r.verify(""); code != Yes || ran() != "1,2,3,4,5" {
		t.Errorf("without --rows: exit %d\n%s", code, out)
	}
}

// TestHalvesMakeAWhole: two runs of half the checks make one whole answer, in either order. One half
// alone does not, a table typed into the brief counts for nothing, and the last word on a check stands.
func TestHalvesMakeAWhole(t *testing.T) {
	const breaks, typed = "", "typed" // all checks, of which 4 fails
	for name, c := range map[string]struct {
		runs []string
		want int
		says string
	}{
		"container, then here":          {[]string{boxed, onHost}, Yes, "every check passed"},
		"here, then container":          {[]string{onHost, boxed}, Yes, "every check passed"},
		"container alone":               {[]string{boxed}, Unchecked, "unknown: 4, 5"},
		"here alone":                    {[]string{onHost}, Unchecked, "unknown: 1, 2, 3"},
		"container, the rest typed":     {[]string{boxed, typed}, Unchecked, "unknown: 4, 5"},
		"here, then all, and 4 fails":   {[]string{onHost, breaks}, No, "fail: 4"},
		"all, 4 fails, then typed over": {[]string{breaks, typed}, No, "fail: 4"},
	} {
		t.Run(name, func(t *testing.T) {
			r, _, check := halves(t)
			for _, rows := range c.runs {
				if rows == typed { // the table that an older statusgen read
					page := "docs/streams/alpha/brief-01-one.md"
					row := "| %d | x | pass exit=0 | 2030-01-02 | checker[bot] |\n"
					r.write(page, r.read(page)+"\n## Evidence\n\n| # | Command | Result | Date | Runner |\n|---|---|---|---|---|\n"+fmt.Sprintf(row+row, 4, 5))
					r.commit(checker, "type the rest")
					continue
				}
				if rows == breaks {
					if err := os.WriteFile(os.Getenv("LEFT")+"/broken-4", nil, 0o600); err != nil {
						t.Fatal(err)
					}
				}
				if code, out := r.verify(rows); (code == Yes) == (rows == breaks) {
					t.Fatalf("--rows %q: exit %d\n%s", rows, code, out)
				}
			}
			if code, out := check(); code != c.want || !strings.Contains(out, c.says) {
				t.Errorf("exit %d, want %d\n%s", code, c.want, out)
			}
		})
	}
}

// A check that waits for a builder is named and not run, neither with the others nor by its name.
func TestRowsLeaveOutACheckThatWaits(t *testing.T) {
	r, ran, _ := halves(t)
	const page = "docs/streams/alpha/brief-01-one.md"
	r.write(page, strings.Replace(r.read(page), "class: host, text: works", "class: host, tags: [risk-bearing], waits: the lamp is out, text: works", 1))
	r.commit(checker, "it waits")
	if code, out := r.verify("4,5"); code == Yes || ran() != "" || !strings.Contains(out, "check 4 waits for a builder, so it is not run: the lamp is out") {
		t.Errorf("by its name: exit %d\n%s", code, out)
	}
	if code, out := r.verify(""); code != Yes || ran() != "1,2,3,5" || !strings.Contains(out, "check 4 waits for a builder and is not run: the lamp is out") || strings.Contains(out, "without the work") {
		t.Errorf("with the others: exit %d\n%s", code, out)
	}
	// without the word it runs, and first where the work was missing
	r.write(page, strings.Replace(r.read(page), "waits: the lamp is out, ", "", 1))
	r.commit(checker, "it is mended")
	if _, out := r.verify("4"); ran() != "4" || strings.Contains(out, "waits for a builder") {
		t.Errorf("mended: %s", out)
	}

	// nor does anybody need to know what delivered the work, to show that such a check fails without it
	for waits, refused := range map[string]bool{"": true, "waits: the lamp is out, ": false} {
		other := strings.Replace(brief("02", ""), "  - {id: c1, class: ci,", "  - {id: c2, class: host, run: \"true\", expect: [{kind: exit, value: \"0\"}]}\n  - {id: c1, tags: [risk-bearing], "+waits+"class: ci,", 1)
		r.write("docs/streams/alpha/brief-02-two.md", other)
		r.commit(checker, "plan another")
		if code, out, errs := r.run("verifyrun", "alpha/02", "--fail-first", "--sandbox", "none"); strings.Contains(errs, "no record says which commit delivered") != refused || !refused && code != Yes {
			t.Errorf("%q: exit %d\n%s%s", waits, code, out, errs)
		}
	}
}

// runsOf reads the records of the runs of alpha/01, each by the name of its file.
func (r repo) runsOf() map[string]fact.Event {
	r.Helper()
	files, err := filepath.Glob(filepath.Join(r.dir, "docs/streams/alpha/records/01/*-run-*.json"))
	if err != nil {
		r.Fatal(err)
	}
	out := map[string]fact.Event{}
	for _, f := range files {
		var e fact.Event
		raw, err := os.ReadFile(f)
		if err == nil {
			err = json.Unmarshal(raw, &e)
		}
		if err != nil || e.Run == nil {
			r.Fatalf("%s: %v", f, err)
		}
		out[filepath.Base(f)] = e
	}
	return out
}

// A run of named checks in a container leaves one record: these checks, one commit with its tree, the
// image that each ran in and who ran them. A run of the others here, before or after, leaves it as it is.
// What holds back a run of all checks holds back a run of some, before the first one starts. Without an
// image named by its digest no check starts in a container, and the record says so of each.
// regression: #10209
func TestRowsInAContainerAreBound(t *testing.T) {
	for name, order := range map[string][]string{"here first": {onHost, "1,2"}, "container first": {"1,2", onHost}} {
		r, ran, check := halves(t)
		var bound string
		for _, rows := range order {
			at, before := r.git("rev-parse", "HEAD", "HEAD^{tree}"), r.runsOf()
			if code, out := r.verify(rows); code != Yes || ran() != rows {
				t.Fatalf("%s, --rows %s: exit %d\n%s", name, rows, code, out)
			}
			after := r.runsOf()
			if len(after) != len(before)+1 {
				t.Fatalf("%s, --rows %s: %d records, then %d", name, rows, len(before), len(after))
			}
			for f, e := range after {
				if _, old := before[f]; old {
					continue
				}
				var ids []string
				for _, c := range e.Run.Checks {
					ids = append(ids, c.ID)
					if want := map[bool]string{true: "none", false: "container:" + pinned}[rows == onHost]; c.Sandbox != want {
						t.Errorf("%s: check %s ran in %q, want %q", name, c.ID, c.Sandbox, want)
					}
				}
				if strings.Join(ids, ",") != rows || e.Commit+"\n"+e.Run.Tree != at || e.By.UID != 22 {
					t.Errorf("%s, --rows %s: %v at %s with %s by %+v, want %s", name, rows, ids, e.Commit, e.Run.Tree, e.By, at)
				}
				if rows != onHost {
					bound = f
				}
			}
		}
		landed := "docs/streams/alpha/records/01/" + bound
		if n := r.git("log", "--format=%H", "--", landed); bound == "" || strings.Contains(n, "\n") {
			t.Errorf("%s: the other run touched %s: %s", name, landed, n)
		}
		if code, out := check(); code != Unchecked || !strings.HasSuffix(out, "unknown: 3\n") {
			t.Errorf("%s: exit %d\n%s", name, code, out)
		}
	}

	r, ran, _ := halves(t)
	bin, out := t.TempDir(), t.TempDir()
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	admits := func(script string) {
		if err := os.WriteFile(filepath.Join(bin, "deskdispatch"), []byte("#!/bin/sh\n"+script+"\n"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	receiptFor := func(commit string) string {
		return "echo '" + string(receipt(t, 7, "", "", map[string]any{"Version": 1, "Run": "r", "Source": commit, "Model": "m", "Tier": "any", "Brief": one})) + "'"
	}
	head := r.git("rev-parse", "HEAD")
	taken := filepath.Join(out, "taken.json")
	if err := os.WriteFile(taken, []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	r.identity(checker)
	for name, c := range map[string]struct {
		admission, image string
		more             []string
		says             string
	}{
		"not admitted":              {"echo no admission >&2; exit 1", pinned, nil, "not admitted"},
		"admitted for another tree": {receiptFor(r.git("rev-parse", "HEAD^")), pinned, nil, "admitted"},
		"no image":                  {receiptFor(head), "", nil, "not named by digest"},
		"an image by its tag":       {receiptFor(head), "example.invalid/img:v1", nil, "not named by digest"},
		"an order in the home":      {receiptFor(head), pinned, []string{"--order", filepath.Join(r.dir, "order.json")}, "--order"},
		"an order over a file":      {receiptFor(head), pinned, []string{"--order", taken}, "exist"},
	} {
		admits(c.admission)
		for _, rows := range [][]string{nil, {"--rows", "1,2"}} {
			args := append([]string{"verifyrun", "alpha/01", "--sandbox", "container", "--image", c.image}, append(c.more, rows...)...)
			code, out, errs := r.runIn([]string{"DESK_LOOP=verify-desk"}, args...)
			did, unpinned := ran(), c.says == "not named by digest"
			if unpinned && rows == nil { // those of this machine need no image
				did = strings.TrimPrefix(did, onHost)
			}
			if code != Unchecked || did != "" || !strings.Contains(out+errs, c.says) {
				t.Errorf("%s, %v: exit %d, ran %q\n%s%s", name, rows, code, did, out, errs)
			}
			runs := r.runsOf()
			if want := map[bool]int{true: 1}[unpinned]; len(runs) != want {
				t.Errorf("%s, %v: %d records, want %d", name, rows, len(runs), want)
			}
			for f, e := range runs {
				for _, x := range e.Run.Checks {
					if (x.ID < "4" || rows != nil) && (x.Result != fact.Unknown || x.Blocker == nil || !strings.Contains(x.Blocker.Ref, c.says)) {
						t.Errorf("%s, %v: %s says of check %s: %s", name, rows, f, x.ID, x.Result)
					}
				}
			}
			r.git("clean", "-qfd")
		}
	}
	if b, err := os.ReadFile(taken); err != nil || string(b) != "mine" {
		t.Errorf("the file that was there: %q, %v", b, err)
	}
	admits(receiptFor(head))
	if code, out, errs := r.runIn([]string{"DESK_LOOP=verify-desk"}, "verifyrun", "alpha/01", "--sandbox", "container", "--image", pinned, "--rows", "1,2"); code != Yes || ran() != "1,2" {
		t.Errorf("admitted: exit %d\n%s%s", code, out, errs)
	}
}

// A check that came with the work is run and recorded by its name like any other, and its pass stays
// held. A name that the brief does not have stops the run, and a trial of the same choice writes nothing.
// regression: #10209
func TestRowsKeepAnAuthorsCheckHeld(t *testing.T) {
	r, ran, check := halves(t, "ci")
	call := func(rows string, more ...string) (int, string) {
		r.identity(checker)
		code, out, errs := r.run(append([]string{"verifyrun", "alpha/01", "--sandbox", "container", "--image", pinned, "--rows", rows}, more...)...)
		return code, out + errs
	}
	untouched := func(what string) {
		t.Helper()
		if left := r.git("status", "--porcelain", "--untracked-files=all"); left != "" {
			t.Errorf("%s wrote %s", what, left)
		}
	}
	if code, out := call("1,7"); code != Unchecked || ran() != "" || !strings.Contains(out, `there is no check "7"`) {
		t.Errorf("a check that is not there: exit %d\n%s", code, out)
	}
	untouched("a refused choice")
	if code, out := call("1,6", "--dry-run"); code != Yes || ran() != "1,6" || !strings.Contains(out, "VERIFY: PASS") || strings.Contains(out, "record: ") {
		t.Errorf("a trial: exit %d\n%s", code, out)
	}
	untouched("a trial")
	if code, out := call("1,6"); code != Yes || ran() != "1,6" {
		t.Fatalf("exit %d\n%s", code, out)
	}
	runs := r.runsOf()
	for f, e := range runs {
		if c := e.Run.Checks; len(runs) != 1 || len(c) != 2 || c[0].ID != "1" || c[1].ID != "6" {
			t.Errorf("%d records; %s names %+v", len(runs), f, c)
		}
	}
	r.commit(checker, "record the run")
	if code, out := r.verify("2,3"); code != Yes {
		t.Fatalf("the rest in a container: exit %d\n%s", code, out)
	}
	if code, out := r.verify(onHost); code != Yes {
		t.Fatalf("the rest here: exit %d\n%s", code, out)
	}
	if code, out := check(); code != Unchecked || !strings.HasSuffix(out, "unknown: 6\n") {
		t.Errorf("nobody else read check 6: exit %d\n%s", code, out)
	}
	f := r.merged(r.git("log", "--format=%H", "--grep=^add it"))
	_, out, _ := r.run("decisions", "--forge-snapshot", r.snapshot(f))
	line := regexp.MustCompile(`approve alpha/01 check-change [0-9a-f]+`).FindString(out)
	if line == "" || !strings.Contains(out, "check 6: whoever delivered the work also wrote it") {
		t.Fatalf("why it is held: %s", out)
	}
	f.PRs[7].Comments = tree.Read(tree.Comment{ID: 70, Author: fact.Actor{Login: "ada", UID: 20, Kind: "human"}, Body: line, At: *r.now})
	if code, out, errs := r.run("verifyrun", "alpha/01", "--check", "--forge-snapshot", r.snapshot(f)); code != Yes {
		t.Errorf("a person approved the checks: exit %d\n%s%s", code, out, errs)
	}
}
