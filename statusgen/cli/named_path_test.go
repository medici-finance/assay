package cli

import (
	"cmp"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// It knows the commits that have a file in $KNOWN, and writes down what it is asked.
const forgeOfCommits = `#!/bin/sh
echo "$*" >> "$READS"
case "$1" in
commit)
	all=
	while [ $# -gt 0 ]; do
		[ "$1" != --sha ] || [ ! -f "$KNOWN/$2" ] || all="$all${all:+,}$(cat "$KNOWN/$2")"
		shift
	done
	echo '{"schema":1,"commits":['"$all"']}' ;;
change) echo '{"schema":1,"items":[{"repo":"acme/app","number":7,"change":{"number":7,"state":"merged","author":{"login":"worker[bot]","id":11,"type":"Bot"}}}]}' ;;
comments) echo '{"schema":1,"items":[{"repo":"acme/app","number":7,"comments":[]}]}' ;;
changes) echo '{"schema":1,"repos":[{"repo":"acme/app","incomplete":false,"changes":[]}]}' ;;
issue-list) echo '{"schema":1,"repos":[{"repo":"acme/app","incomplete":false,"issues":[]}]}' ;;
*) echo "deskread: refused: $1" >&2; exit 5 ;;
esac
`

// regression: #10476
func TestABriefByItsPath(t *testing.T) {
	bin := t.TempDir()
	buildInto(t, bin)
	if err := os.WriteFile(filepath.Join(bin, "deskread"), []byte(forgeOfCommits), 0o755); err != nil {
		t.Fatal(err)
	}
	r := newRepo(t)
	jobRoster(t)
	page := "docs/streams/alpha/brief-01-one.md"
	r.write("src/01.txt", "done\n")
	r.git("checkout", "-q", "-b", "work")
	delivery := r.commit(worker, "add it")
	r.git("checkout", "-q", "main")
	r.git("merge", "-q", "--no-ff", "-m", "bring it in\n\nBrief: alpha/01", "work")
	r.run("reconcile", "--apply")
	r.commit(worker, "record the delivery")
	r.passed()
	// With a check that nobody answered, who delivered is read only of a brief that the caller names.
	r.write(page, brief("01", "  - {id: c2, class: ci, run: \"test -f src/more.txt\", expect: [{kind: exit, value: \"0\"}]}\ndepends: []\n"))
	r.commit(worker, "ask for more")

	merge := r.git("log", "-1", "--format=%H", "--grep=bring it in")
	known, asked := t.TempDir(), filepath.Join(t.TempDir(), "asked")
	for _, l := range strings.Split(r.git("log", "--format=%H %ae"), "\n") {
		sha, mail, _ := strings.Cut(l, " ")
		id, login, _ := strings.Cut(strings.Split(mail, "@")[0], "+")
		by := `{"login":"` + login + `","id":` + id + `,"type":"Bot"}`
		changes := ""
		if sha == delivery || sha == merge {
			changes = `{"number":7,"mergeCommitSha":"","author":` + by + `}`
		}
		text := `{"repo":"acme/app","sha":"` + sha + `","verified":true,"author":` + by + `,"committer":{"login":"web-flow","id":19864447,"type":"User"},"changes":[` + changes + `]}`
		if err := os.WriteFile(filepath.Join(known, sha), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	call := func(args ...string) (code int, said string, commits []string, read bool) {
		t.Helper()
		if err := os.WriteFile(asked, nil, 0o644); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(filepath.Join(bin, "statusgen"), append([]string{"--root", r.dir, "--now", "2030-01-02T04:00:00Z"}, args...)...)
		cmd.Env = append(os.Environ(), "READS="+asked, "KNOWN="+known)
		out, _ := cmd.CombinedOutput()
		log, err := os.ReadFile(asked)
		if err != nil {
			t.Fatal(err)
		}
		for l := range strings.Lines(string(log)) {
			if f := strings.Fields(l); f[0] == "commit" {
				commits = append(commits, f[1:]...)
			}
		}
		slices.Sort(commits)
		return cmd.ProcessState.ExitCode(), string(out), commits, len(log) > 0
	}

	check := func(args ...string) (int, string, []string, bool) {
		t.Helper()
		return call(append([]string{"verifyrun", "--check", "--forge"}, args...)...)
	}

	const unshown = "it cannot be shown that the runner did not write the delivery"
	spellings := map[string][]string{
		"id": {"alpha/01"}, "path": {page}, "full path": {filepath.Join(r.dir, page)},
		"flag id": {"--brief", "alpha/01"}, "flag path": {"--brief", page},
	}
	code, said, commits, _ := check("alpha/01")
	if code == Yes || !strings.Contains(said, "c2") || strings.Contains(said, "c1") || !slices.Contains(commits, delivery) {
		t.Fatalf("by id: exit %d, asked for %v\n%s", code, commits, said)
	}
	for name, args := range spellings {
		if c, s, asks, _ := check(args...); c != code || s != said || !slices.Equal(asks, commits) {
			t.Errorf("%s: exit %d, not %d\n%s\nnot\n%s\nasked for %v\nnot %v", name, c, code, s, said, asks, commits)
		}
	}

	// The other commands that name a brief to the forge read.
	for _, args := range [][]string{{"brief", "--forge"}, {"verifyclosure", "--forge", "--brief"}, {"close-verify", "--dry-run", "--brief"}} {
		c1, s1, a1, _ := call(append(slices.Clone(args), "alpha/01")...)
		c2, s2, a2, _ := call(append(slices.Clone(args), page)...)
		if c1 != c2 || !slices.Contains(a1, delivery) || !slices.Equal(a1, a2) {
			t.Errorf("%v: by id exit %d, asked for %v\n%s\nby path exit %d, asked for %v\n%s", args, c1, a1, s1, c2, a2, s2)
		}
	}
	if c, s, _, read := call("brief", "--forge", "alpha/01", "alpha/77", "alpha/78"); c != Unchecked || read || !strings.Contains(s, "alpha/77") || !strings.Contains(s, "alpha/78") {
		t.Errorf("two of three are unknown: exit %d, the forge was read: %v\n%s", c, read, s)
	}

	if err := os.Remove(filepath.Join(known, delivery)); err != nil {
		t.Fatal(err)
	}
	for name, args := range spellings {
		if c, s, asks, _ := check(args...); c == Yes || !strings.Contains(s, unshown) || !slices.Equal(asks, commits) {
			t.Errorf("%s, and the forge does not know the delivery: exit %d\n%s\nasked for %v", name, c, s, asks)
		}
	}

	for ref, want := range map[string]string{
		"alpha/77":                              "there is no brief alpha/77 in ",
		"docs/streams/alpha/brief-77-no.md":     "docs/streams/alpha/brief-77-no.md is not a brief of the board",
		filepath.Join(r.dir, "docs", "spec.md"): "spec.md is not a brief of the board",
		"":                                      "name a brief as <stream>/<NN>",
	} {
		if c, s, _, read := check("--brief", ref); c != Unchecked || !strings.Contains(s, want) || read {
			t.Errorf("%s: exit %d, the forge was read: %v\n%s", cmp.Or(ref, "no brief"), c, read, s)
		}
	}
}
