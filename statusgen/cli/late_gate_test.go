package cli

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// allUnder is every file in a folder of the repository, with what is in it.
func (r repo) allUnder(dir string) string {
	r.Helper()
	var out strings.Builder
	err := filepath.WalkDir(filepath.Join(r.dir, dir), func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		text, err := os.ReadFile(p)
		out.WriteString(p + "\n" + string(text) + "\n")
		return err
	})
	if err != nil {
		r.Fatal(err)
	}
	return out.String()
}

// A late label is said once and changes nothing: not the exit code, not the file, not the folder.
func TestALateGateWritesNothing(t *testing.T) {
	r := newRepo(t)
	repo{T: t, dir: os.Getenv("HOME")}.write(".config/assay/roster.env", "ASSAY_BLESS_LOGIN=ada:20\nASSAY_TRUSTED_LOGINS=ada:20\nASSAY_HOME_REPO=acme/app\nASSAY_SCAN_REPOS=acme/app\n")
	const file = "docs/streams/issue-loop/issue-601.md"
	r.write("docs/streams/issue-loop/README.md", "---\nstream: issue-loop\ntitle: Issues\nserves: app\nstatus: active\npriority: P1\nrepo: acme/app\n---\n# Issues\n")
	r.write(file, "---\nschema: placeholder-v1\nbrief: issue-loop/issue-601\nissue: 601\nrepo: acme/app\nwave: 0\nstatus: todo\ngate: model\nlabels: [bug]\n---\nSee the issue.\n")
	r.commit(checker, "a placeholder (#5)")
	linked := filepath.Join(t.TempDir(), "linked") // a scan refuses the checkout that others share
	r.git("worktree", "add", "-q", linked)
	r.dir = linked
	snapshot := func(labels ...string) string {
		return r.snapshot(&tree.Forge{At: clock, Issues: map[int]*tree.Issue{601: {Number: 601, Title: "plain bug", State: "open", Author: fact.Actor{Login: "ada", UID: 20, Kind: "human"},
			Labels: labels, Created: clock, History: true, Comments: tree.Read[tree.Comment](), LabelLog: tree.Read[tree.LabelEvent]()}}})
	}
	was := r.allUnder("docs/streams")
	for name, c := range map[string]struct {
		labels []string
		more   []string
		want   int
	}{
		"a late label, tried": {[]string{"bug", "risk:high"}, []string{"--dry-run"}, 1},
		"a late label":        {[]string{"bug", "risk:high"}, nil, 1},
		"the labels it had":   {[]string{"bug"}, nil, 0},
	} {
		code, out, errs := r.run(append([]string{"--scan-issues", "--forge-snapshot", snapshot(c.labels...)}, c.more...)...)
		if code != Yes || strings.Count(errs, "NOTICE:") != c.want || strings.Count(errs, "acme/app#601 now asks for a person, but "+file+" says gate: model") != c.want {
			t.Errorf("%s: exit %d, want %d notices\n%s%s", name, code, c.want, out, errs)
		}
		if now := r.allUnder("docs/streams"); now != was {
			t.Errorf("%s: the folder changed\n%s", name, now)
		}
	}
}
