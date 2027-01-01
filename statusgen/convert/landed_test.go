package convert_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/convert"
	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/gate"
	"github.com/medici-finance/assay/statusgen/tree"
)

// An upgrade brings the pins, the CI file and the conversion in one request. However that lands, every
// brief stands where it stood, and that landing is the conversion. A squash, and any merge on GitLab,
// loses one thing: that the merge approves checks which changed after the work. They then wait for the
// usual approval.
func TestAnUpgradeInOneRequest(t *testing.T) {
	const human = "70+ada@users.noreply." + "github.com"
	for name, c := range map[string]struct {
		how      string
		later    bool // main moved, and the branch took it in and converted again
		title    string
		approves bool
	}{
		"merge commit":                             {how: "merge", title: "Merge pull request #60 from o/up", approves: true},
		"merge commit, after main moved":           {how: "merge", later: true, title: "Merge pull request #60 from o/up", approves: true},
		"squash":                                   {how: "squash", title: "Upgrade (#60)"},
		"squash, after main moved":                 {how: "squash", later: true, title: "Upgrade (#60)"},
		"without a merge commit":                   {how: "ff"},
		"without a merge commit, after main moved": {how: "ff", later: true},
		"on GitLab":                                {how: "merge", title: "Merge branch 'up' into 'main'"},
		"squash on GitLab":                         {how: "squash", title: "Upgrade"},
	} {
		t.Run(name, func(t *testing.T) {
			root := worked(t, false, true, "the work (#8)\n\nBrief: demo/01")
			roster := filepath.Join(os.Getenv("HOME"), ".config/assay/roster.env")
			raw, _ := os.ReadFile(roster)
			if err := os.WriteFile(roster, append(raw, "ASSAY_TRUSTED_LOGINS=ada:70\nASSAY_HUMAN_LOGIN_MAP=Ada:ada\n"...), 0o600); err != nil {
				t.Fatal(err)
			}
			git := func(args ...string) string {
				return strings.TrimSpace(run(t, root, "git", append([]string{"-c", "user.name=ada", "-c", "user.email=" + human, "-c", "commit.gpgsign=false"}, args...)...))
			}
			write := func(path, text string) {
				if err := os.WriteFile(filepath.Join(root, path), []byte(text), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			before := load(t, root)
			main := git("symbolic-ref", "--short", "HEAD")
			git("checkout", "-qb", "up")
			write(".assay-versions", "assay v9\n")
			write(".gitlab-ci.yml", "x: 1\n")
			git("add", "-A")
			git("commit", "-qm", "Upgrade")
			turn := func() {
				if _, err := convert.Run(context.Background(), root, convert.Options{}); err != nil {
					t.Fatal(err)
				}
				git("add", "-A")
				git("commit", "-qm", "Keep the results as records")
			}
			turn()
			if c.later {
				git("checkout", "-q", main)
				write("docs/streams/demo/brief-02-b.md", "---\nschema: brief-v2\nbrief: demo/02\ngate: model\n---\n# B, in other words\n")
				git("commit", "-qam", "somebody wrote")
				before = load(t, root)
				first := git("rev-parse", "up")
				git("checkout", "-q", "--detach")
				write(".assay-versions", "assay v9\n")
				write(".gitlab-ci.yml", "x: 1\n")
				git("add", "-A")
				git("commit", "-qm", "Upgrade")
				turn()
				git("branch", "-f", "up", git("commit-tree", "HEAD^{tree}", "-p", "HEAD", "-p", first, "-m", "Upgrade, with the new main"))
			}
			git("checkout", "-q", main)
			switch c.how {
			case "merge":
				git("merge", "-q", "--no-ff", "-m", c.title, "up")
			case "ff":
				git("merge", "-q", "--ff-only", "up")
			default:
				git("merge", "-q", "--squash", "up")
				git("commit", "-qm", c.title)
			}
			after := load(t, root)
			for id, b := range before.ByID {
				if now := after.ByID[id]; now == nil || now.State.Status != b.State.Status {
					t.Errorf("%s was %s: %+v", id, b.State.Status, now)
				}
			}
			head := git("rev-parse", "HEAD")
			if at := after.Git.Converted; at == nil || c.how != "ff" && at.Hash != head {
				t.Errorf("the conversion is %+v, not the landing", at)
			}
			after.Forge = &tree.Forge{PRs: map[int]*tree.PR{60: {Number: 60, State: "closed", Merge: head}}}
			if got := gate.New(after).ApprovedSince(after.ByID["demo/01"], &fact.Event{Kind: fact.KRun, Basis: fact.Imported}); got != c.approves {
				t.Errorf("the merge approves the changed checks: %v", got)
			}
		})
	}
}
