package cli

import (
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// Whoever pressed the merge button wrote nothing, unless the merge commit holds something of its own. Then it
// is their work: they cannot review it, and what it changed on the page of a delivered brief needs a review
// like the change of a commit. Everything here is read from real commits.
func TestWhoeverPressedTheButton(t *testing.T) {
	const judge, passer = "13+judge[bot]@users.noreply." + "github.com", "33+passer[bot]@users.noreply." + "github.com"
	actor := map[string]fact.Actor{judge: {Login: "judge[bot]", UID: 13, Kind: "bot"}, passer: {Login: "passer[bot]", UID: 33, Kind: "bot"}}
	nothing := func(repo) {}
	fields := func(r repo) {
		r.write(one, strings.Replace(r.read(one), "effort: S\n", "effort: S\nfiles: [src/01.txt, src/more.txt]\n", 1))
	}
	for name, c := range map[string]struct {
		press       string
		first, then func(r repo) // what the merge of the work, and one that comes later, hold of their own
		reviewed    bool         // the later one by the judge too
		says        string       // "" when the brief can be closed
		squash      bool         // both came in as one commit, which the forge writes for the author of the change
	}{
		"it wrote nothing":                         {judge, nothing, nil, false, "", false},
		"the reviewer wrote work in it":            {judge, func(r repo) { r.write("src/01.txt", "done, and more\n") }, nil, false, "review", false},
		"somebody else did":                        {passer, func(r repo) { r.write("src/01.txt", "done, and more\n") }, nil, false, "", false},
		"a later one wrote nothing":                {judge, nothing, nothing, false, "", false},
		"a later one changed the page":             {passer, nothing, fields, false, "the page of the brief was changed after the delivery, in #8 (files)", false},
		"and that was reviewed":                    {passer, nothing, fields, true, "", false},
		"and that was reviewed by who changed it":  {judge, nothing, fields, true, "nobody but its author reviewed that", false},
		"a squash of the work":                     {judge, nothing, nil, false, "", true},
		"a later squash changed the page":          {passer, nothing, fields, false, "the page of the brief was changed after the delivery, in #8 (files)", true},
		"and the judge reviewed it":                {judge, nothing, fields, true, "", true},
		"a later one wrote a file beside the page": {judge, nothing, func(r repo) { r.write("docs/more.md", "x\n") }, false, "", false},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRepo(t)
			jobRoster(t)
			merges, heads := map[int]string{}, map[int]string{}
			land := func(number int, file, body string, more func(repo)) {
				r.git("checkout", "-q", "-b", "work")
				r.write(file, "done\n")
				heads[number] = r.commit(worker, "the work"+body)
				r.git("checkout", "-q", "main")
				r.write("docs/spec.md", r.read("docs/spec.md")+"more\n")
				r.commit(worker, "on main")
				who, how := c.press, []string{"--no-ff", "--no-commit"}
				if c.squash {
					who, how = worker, []string{"--squash"}
				}
				r.identity(who)
				r.git(append(append([]string{"merge", "-q"}, how...), "work")...)
				more(r)
				merges[number] = r.commit(who, "Merge pull request #"+string(rune('0'+number))+" from acme/work\n\nadd it"+body)
				r.git("branch", "-q", "-D", "work")
			}
			land(7, "src/01.txt", "\n\nBrief: alpha/01", c.first)
			r.run("reconcile", "--apply")
			r.commit(worker, "record the delivery")
			if c.then != nil {
				land(8, "src/other.txt", "", c.then)
			}
			r.passed()
			r.git("update-ref", "refs/remotes/origin/main", "HEAD")

			pr := func(number int, reviewed bool) *tree.PR {
				p := &tree.PR{Number: number, State: "merged", Merge: merges[number], HeadSHA: heads[number], MergedAt: clock, BodyRead: true,
					Author: fact.Actor{Login: "worker[bot]", UID: 11, Kind: "bot"}, Reviews: tree.Read[tree.Review]()}
				if reviewed {
					p.Reviews = tree.Read(tree.Review{Author: actor[judge], State: "APPROVED", Commit: p.HeadSHA, At: clock})
				}
				return p
			}
			f := &tree.Forge{At: clock, PRs: map[int]*tree.PR{7: pr(7, true)}}
			f.PRs[7].Briefs = []fact.ID{"alpha/01"}
			if c.then != nil {
				f.PRs[8] = pr(8, c.reviewed)
			}
			read := func() string {
				r.snapshot(f)
				for number, sha := range merges { // the forge lists the commits of the branch, and not the merge itself
					part := tree.Signed{SHA: heads[number], Verified: true, Author: fact.Actor{Login: "worker[bot]", UID: 11}, Changes: f.Commits[sha].Changes}
					f.Commits[part.SHA], f.Commits[sha].Parts = &part, tree.Read(part)
				}
				return r.said(f)
			}
			_, out, errs := r.run("--auto-flip-model", "--forge-snapshot", read())
			if ready := strings.Contains(out, "alpha/01 FLIPPED verified→done"); ready != (c.says == "") || !strings.Contains(out+errs, c.says) {
				t.Errorf("ready: %t, want %q\n%s%s", ready, c.says, out, errs)
			}
		})
	}
}
