package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// A change answers for what it brings, and main for all it has.
func TestLintAgainstABase(t *testing.T) {
	const one, two, page = "docs/streams/alpha/brief-01-one.md", "docs/streams/alpha/brief-02-two.md", "docs/streams/alpha/README.md"
	r := newRepo(t)
	r.write(one, brief("01", "depends: [alpha/77]\n"))
	r.commit(worker, "a mistake")
	r.run("regen", "--readmes")
	r.commit(worker, "the tables")
	r.trunk()
	lint := func(what string, code, problems, atBase int, args ...string) {
		t.Helper()
		got, out, errs := r.run(append(strings.Fields("--lint --json"), args...)...)
		var v []verdict
		if err := json.Unmarshal([]byte(out), &v); err != nil || got != code || v[0].Problems != problems || v[0].AtBase != atBase {
			t.Errorf("%s: %d %v, want %d with %d problems and %d of the base\n%s%s", what, got, err, code, problems, atBase, out, errs)
		}
	}
	lint("main itself", No, 1, 0, "--base", "origin/main")

	r.write("docs/spec.md", "# Spec\n\nMore.\n")
	r.commit(worker, "something else")
	lint("a change of something else", Yes, 0, 1, "--diff-base", "origin/main")
	lint("the commit alone", No, 1, 0)
	lint("a commit that lands by itself", No, 2, 0, "--base", "origin/main", "--landing")
	if code, out, errs := r.run("--lint", "--base", "origin/main"); code != Yes || !strings.Contains(out, "LINT: PASS") || !strings.Contains(errs, "NOTICE: alpha/01") || strings.Contains(errs, "PROBLEM") {
		t.Errorf("%d %s%s", code, out, errs)
	}

	if code, _, errs := r.run("newbrief", "--stream", "alpha", "--title", "Three", "--effort", "S", "--regulatory", "no", "--customer", "no", "--irreversible", "no", "--sensitive-data", "no", "--verify-command", "ls docs", "--offline"); code != Yes {
		t.Fatal(errs)
	}
	r.commit(worker, "a new brief")
	lint("its row comes with a new brief", Yes, 0, 1, "--base", "origin/main")

	r.write(two, brief("02", "depends: [alpha/78]\n"))
	lint("a mistake of its own", No, 1, 1, "--base", "origin/main")
	r.git("checkout", "-q", "--", two)

	r.write(page, strings.Replace(r.read(page), "| 01 | [", "| 01 | [Mine: ", 1))
	lint("a hand in the table", No, 1, 1, "--base", "origin/main")
}

// The first board is committed as init writes it, and the job that init writes judges it.
func TestLintOfTheFirstBoard(t *testing.T) {
	for forge, job := range map[string]string{"github": ".github/workflows/assay-statusgen.yml", "gitlab": ".gitlab-ci.yml"} {
		r := newRepo(t)
		r.git("update-ref", "-d", "HEAD")
		r.git("rm", "-rq", "--cached", ".")
		for _, name := range []string{"docs", "STATUS.md"} {
			if err := os.RemoveAll(filepath.Join(r.dir, name)); err != nil {
				t.Fatal(err)
			}
		}
		r.git("commit", "-q", "--allow-empty", "-m", "nothing yet")
		r.trunk()
		if code, _, errs := r.run("init", "--forge", forge); code != Yes {
			t.Fatal(errs)
		}
		r.commit(worker, "a board")
		line := regexp.MustCompile(`(?m)^ +(?:- |run: )statusgen (--lint .*)$`).FindStringSubmatch(r.read(job))
		if line == nil {
			t.Fatalf("%s: no lint in the job", forge)
		}
		args := os.Expand(strings.ReplaceAll(line[1], `"`, ""), func(name string) string {
			return map[string]string{"CI_MERGE_REQUEST_TARGET_BRANCH_NAME": "main", "CI_MERGE_REQUEST_PROJECT_PATH": "example-org/app"}[name]
		})
		if code, out, errs := r.run(strings.Fields(args)...); code != Yes || !strings.Contains(out, "LINT: PASS") {
			t.Errorf("%s: %d %s%s", forge, code, out, errs)
		}
	}
}
