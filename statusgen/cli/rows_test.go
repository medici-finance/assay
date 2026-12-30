package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

// The checks that run here, and those in a container.
const onHost, boxed = "4,5", "1,2,3"

const pinned = "example.invalid/img@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

// halves is a delivered brief with three checks for a container and two for this machine. Each check
// leaves a file of its name in a folder: a stand-in docker does so for the first three.
func halves(t *testing.T) (r repo, ran func() string, check func() (int, string)) {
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
	for n, class := range []string{"ci", "ci", "ci", "host", "host"} {
		head += fmt.Sprintf("  - {id: \"%d\", class: %s, text: works, run: \"touch %s/%d; test ! -e %s/broken-%d\", expect: [{kind: exit, value: \"0\"}]}\n", n+1, class, left, n+1, left, n+1)
	}
	r.write("docs/streams/alpha/brief-01-one.md", head+rest)
	r.commit(checker, "plan it")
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
