package cli

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/internal/sandboxtest"
	"github.com/medici-finance/assay/statusgen/runner"
)

// The work of alpha/01 landed in the repository beside this one, so that one is what goes back.
func TestTheWorkLandedBesideThisRepository(t *testing.T) {
	sandboxtest.Need(t, runner.Netns{}.Ready)
	r := newRepo(t)
	lib := repo{t, t.TempDir(), r.now, r.me}
	lib.git("init", "-q", "-b", "main")
	lib.git("config", "remote.origin.url", "https://github.com/acme/lib.git")
	lib.write("lib.txt", "old\n")
	before := lib.commit(worker, "start")
	lib.write("lib.txt", "done\n")
	merge := lib.commit(worker, "do it (#12)\n\nBrief: app:alpha/01")
	lib.write("more.txt", "x\n")
	at := lib.commit(worker, "go on")
	t.Setenv("DESK_ROOTS", "acme/lib="+lib.dir)
	jobRoster(t)
	t.Setenv("ASSAY_ALLOWED_REPOS", "acme/app:public,acme/lib:public")

	r.write("docs/streams/graph-repos.yaml", "schema: graph-repos-v1\ncell: acme\nrepos:\n  app: {cell: acme, repo: acme/app}\n  lib: {cell: acme, repo: acme/lib}\n")
	path := "docs/streams/alpha/brief-01-one.md"
	was := r.read(path)
	from := strings.Index(was, "checks:\n") + len("checks:\n")
	to := from + strings.Index(was[from:], "depends:")
	r.write(path, was[:from]+`  - {id: c1, class: ci, tags: [risk-bearing], repos: [lib], run: "grep -x done ../lib/lib.txt", expect: [{kind: exit, value: "0"}]}
  - {id: c2, class: ci, tags: [risk-bearing], run: "true", expect: [{kind: exit, value: "0"}]}
delivery: [{in: "lib#12", covers: full}]
`+was[to:])
	r.commit(worker, "the brief")
	r.run("reconcile", "--apply")
	r.commit(worker, "record the delivery")
	r.identity(checker)
	code, out, errs := r.run("verifyrun", "alpha/01")
	if code != Yes {
		t.Fatalf("%d %s%s", code, out, errs)
	}
	name, _, _ := strings.Cut(out[strings.Index(out, "record: ")+len("record: "):], "\n")
	var e fact.Event
	if err := json.Unmarshal([]byte(r.read(filepath.ToSlash(name))), &e); err != nil {
		t.Fatal(err)
	}
	reads, alone := e.Run.Checks[0], e.Run.Checks[1]
	if reads.Base != fact.Fail || len(reads.Repos) != 1 || reads.Repos[0].Commit != at || len(reads.BaseRepos) != 1 || reads.BaseRepos[0].Commit != before {
		t.Errorf("work at %s, before it %s: %+v", merge, before, reads)
	}
	if alone.Base != fact.Unknown || !strings.Contains(errs, "c2") {
		t.Errorf("a check that does not read the work: %+v\n%s", alone, errs)
	}
	if code, _, _ := r.run("verifyrun", "alpha/01", "--fail-first"); code != Unchecked {
		t.Errorf("it was to fail first, and c2 cannot: %d", code)
	}
}
