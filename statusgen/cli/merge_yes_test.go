package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

const ada = "20+ada@users.noreply." + "github.com"

// Whoever made a merge that wrote the checks cannot approve them, however the merge came about. The records
// of the change are another's. Everything here is read from real commits.
func TestWhoeverMergedTheChecksCannotApproveThem(t *testing.T) {
	const script = "docs/streams/alpha/verify.d/01.sh"
	// raw writes HEAD again with another header, and moves the branch there.
	raw := func(r repo, change func(text string) string) {
		r.Helper()
		f := filepath.Join(r.TempDir(), "commit")
		if err := os.WriteFile(f, []byte(change(r.git("cat-file", "commit", "HEAD")+"\n")), 0o644); err != nil {
			r.Fatal(err)
		}
		r.git("update-ref", "HEAD", r.git("hash-object", "-t", "commit", "-w", "--literally", f))
	}
	capitals := func(line int) func(string) string {
		return func(s string) string {
			l := strings.Split(s, "\n")
			name, id, _ := strings.Cut(l[line], " ")
			l[line] = name + " " + strings.ToUpper(id)
			return strings.Join(l, "\n")
		}
	}
	// page: the record of the edit is a commit of the builder, and the merge brings the page itself.
	page := func(r repo) {
		was := r.read(one)
		r.edit("test -f src/01.txt", "test -d src")
		if code, _, errs := r.checkChange("--reason", "c1=x"); code != Yes {
			r.Fatalf("%d %s", code, errs)
		}
		now := r.read(one)
		r.write(one, was)
		r.commit(worker, "the record")
		r.git("checkout", "-q", "main")
		r.write("docs/spec.md", "# Spec, longer\n")
		r.commit(worker, "on main")
		r.git("update-ref", "refs/remotes/origin/main", "HEAD")
		r.git("checkout", "-q", "work")
		r.identity(ada)
		r.git("merge", "-q", "--no-ff", "--no-commit", "main")
		r.write(one, now)
		r.commit(ada, "Merge main")
	}
	for name, c := range map[string]func(r repo){
		"it wrote the page":  page,
		"a tree in capitals": func(r repo) { page(r); raw(r, capitals(0)) },
		"a side in capitals": func(r repo) { page(r); raw(r, capitals(2)) },
		"another name was typed": func(r repo) {
			page(r)
			raw(r, func(s string) string {
				return strings.ReplaceAll(s, " ada <"+ada+">", " zed <30+zed@users.noreply."+"github.com>")
			})
		},
		"nobody can read what it wrote": func(r repo) {
			page(r)
			good := r.git("rev-parse", "HEAD^{tree}")
			raw(r, func(s string) string { return "tree " + strings.Repeat("0a", 20) + s[45:] })
			r.identity(worker)
			r.git("update-ref", "HEAD", r.git("commit-tree", good, "-p", "HEAD", "-p", "main", "-m", "Merge main again"))
		},
		"a script that main took away was kept": func(r repo) {
			r.git("checkout", "-q", "main")
			r.write(script, "test -f src/01.txt\n")
			r.edit("test -f src/01.txt", "bash "+script)
			r.commit(worker, "a script")
			r.git("branch", "-q", "-f", "work")
			r.git("rm", "-q", script)
			r.commit(worker, "take it away")
			r.git("update-ref", "refs/remotes/origin/main", "HEAD")
			r.git("checkout", "-q", "work")
			r.write(script, "true\n")
			r.commit(worker, "another script")
			r.identity(ada)
			m := exec.Command("git", "-C", r.dir, "merge", "-q", "--no-ff", "--no-commit", "main")
			if out, err := m.CombinedOutput(); err == nil || !strings.Contains(string(out), "CONFLICT") {
				r.Fatalf("no conflict: %v %s", err, out)
			}
			r.commit(ada, "Merge main")
			r.identity(worker)
			if code, _, errs := r.checkChange("--reason", "c1=x"); code != Yes {
				r.Fatalf("%d %s", code, errs)
			}
			r.commit(worker, "the record")
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := edited(t, true)
			t.Setenv("ASSAY_TRUSTED_LOGINS", "ada:20,bob:21")
			t.Setenv("ASSAY_HUMAN_LOGIN_MAP", "ada:ada,bob:bob")
			c(r)
			r.identity(worker)
			_, got, errs := r.checkChange()
			if got.Approve == "" {
				t.Fatal(errs)
			}
			delivery := r.git("log", "--format=%H", "--grep", "add it (#7)", "main")
			lint := func(uid int64, login string) (int, string) {
				f := &tree.Forge{At: *r.now, PRs: map[int]*tree.PR{7: {Number: 7, State: "merged", Merge: delivery, HeadSHA: delivery, MergedAt: clock, BodyRead: true, Author: fact.Actor{Login: "worker[bot]", UID: 11, Kind: "app"}, Briefs: []fact.ID{"alpha/01"}}},
					Issues: map[int]*tree.Issue{4: {Number: 4, State: "open", History: true, Comments: tree.Read(tree.Comment{ID: 9, Author: fact.Actor{Login: login, UID: uid, Kind: "human"}, Body: got.Approve, At: *r.now})}}}
				r.snapshot(f)
				for sha, c := range f.Commits { // the forge knows whose it is, whatever name was typed
					if c.Author.Login == "zed" {
						f.Commits[sha].Changes = tree.Read(tree.Change{Number: 900, Opener: fact.Actor{Login: "ada", UID: 20, Kind: "human"}})
					}
				}
				code, _, errs := r.run("lint", "--base", "origin/main", "--forge-snapshot", r.said(f))
				return code, errs
			}
			if code, errs := lint(20, "ada"); code != No || !strings.Contains(errs, "whoever makes this change cannot approve it") {
				t.Errorf("whoever merged approved: %d %s", code, errs)
			}
			if code, errs := lint(21, "bob"); code != Yes {
				t.Errorf("somebody else approved: %d %s", code, errs)
			}
		})
	}
}
