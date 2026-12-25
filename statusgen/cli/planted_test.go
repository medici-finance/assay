package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// Each test here holds a condition that could be dropped from a command without any other test
// noticing.

// A job that cannot tell who is trusted decides nothing.
func TestAJobWithoutAUsableRoster(t *testing.T) {
	r := newRepo(t)
	file := r.snapshot(&tree.Forge{})
	at := filepath.Join(os.Getenv("HOME"), ".config/assay/roster.env")
	for roster, bad := range map[string]bool{"ASSAY_TRUSTED_LOGINS=ann:5\n": false, "ASSAY_NO_SUCH_KEY=x\n": true} {
		if err := os.WriteFile(at, []byte(roster), 0o600); err != nil {
			t.Fatal(err)
		}
		code, _, errs := r.run("reconcile", "--ci-workflow-token", "--repo", "acme/app", "--forge-snapshot", file)
		if said := strings.Contains(errs, "nobody counts as anybody"); said != bad || bad && code != Unchecked {
			t.Errorf("%s: %d %s", roster, code, errs)
		}
	}
}

// The scheduled job quotes these lines.
func TestWhatReconcileSaysToItsJob(t *testing.T) {
	r := newRepo(t)
	const wrote, would, held = "reconcile --apply: wrote ", "reconcile (read-only): --apply would write ", "reconcile --apply: held "
	says := func(name string, want []string, args ...string) {
		t.Helper()
		_, out, errs := r.run(append([]string{"reconcile"}, args...)...)
		for _, line := range []string{wrote, would, held} {
			if strings.Contains(out, line) != slices.Contains(want, line) {
				t.Errorf("%s: %q, want %q\n%s", name, out, want, errs)
			}
		}
	}
	says("nothing landed", nil, "--apply")
	r.write("src/01.txt", "done\n")
	r.commit(worker, "add it (#7)\n\nBrief: alpha/01")
	says("one landed", []string{would})
	page := "docs/streams/alpha/brief-01-one.md"
	good := r.read(page)
	r.write(page, strings.Replace(good, "effort: S", "effort: huge", 1))
	says("it does not read well", nil)
	says("nor now", []string{held}, "--apply")
	r.write(page, good)
	says("mended", []string{wrote}, "--apply")
}

func TestWhoseModulesAreOurs(t *testing.T) {
	b := &tree.Brief{ID: "a/01", Checks: []fact.Check{{ID: "1", Repos: []string{"Else/one", "acme/two", "nowhere"}}}}
	tr := &tree.Tree{Root: "/w/app", Repo: "acme/app", Config: &tree.Config{}, ByID: map[fact.ID]*tree.Brief{b.ID: b}}
	if got := owners(tr); !slices.Equal(got, []string{"acme", "else"}) {
		t.Errorf("%q", got)
	}
	tr.Repo = ""
	if got := owners(tr); got != nil {
		t.Errorf("nobody knows whose this is: %q", got)
	}
}

// What the runner is told beforehand is what the gate will ask.
func TestWhatIsSaidBeforeARun(t *testing.T) {
	plain, risky := &tree.Brief{ID: "a/01"}, &tree.Brief{ID: "a/02", Risk: fact.Risk{Customer: true}, RiskSet: true}
	ann := fact.Actor{Login: "ann", UID: 5, Kind: "human"}
	cfg := &tree.Config{Humans: map[string]fact.Actor{"ann": ann}}
	for name, c := range map[string]struct {
		b    *tree.Brief
		by   fact.Actor
		tier string
		want string
	}{
		"no risk":               {plain, fact.Actor{Kind: "app"}, "", ""},
		"a risk":                {risky, fact.Actor{Kind: "app"}, "", "ASSAY_TIER"},
		"a risk, a weak model":  {risky, fact.Actor{Kind: "app"}, "strong", "would not count"},
		"a risk, a person":      {risky, ann, "", ""},
		"a risk, some person":   {risky, fact.Actor{Login: "eve", UID: 6, Kind: "human"}, "", "ASSAY_TIER"},
		"a risk, a person's id": {risky, fact.Actor{Login: "ann", UID: 5, Kind: "app"}, "", "ASSAY_TIER"},
	} {
		var errs bytes.Buffer
		call := &Call{Ctx: t.Context(), Err: &errs, Env: []string{"HOME=" + t.TempDir(), "PATH=" + os.Getenv("PATH")}}
		call.forewarn(&tree.Tree{Root: t.TempDir(), Repo: "acme/app", Config: cfg}, c.b, c.by, c.tier, "some-model")
		said := ""
		for l := range strings.Lines(errs.String()) {
			if !strings.Contains(l, "user.email") { // TestARunHasWhatTheGateAsks holds that one
				said += l
			}
		}
		if !strings.Contains(said, c.want) || c.want == "" && said != "" {
			t.Errorf("%s: %q, want %q", name, said, c.want)
		}
	}
}

func TestWhichTitlesNameABrief(t *testing.T) {
	for text, want := range map[string]bool{
		"alpha/01": true, "x alpha/01: y": true, "alpha/01-more": true, "alpha/010": false, "beta-alpha/01": false, "xalpha/01": false, "_alpha/01": false, "alpha/01_x": false, "alpha/01b": false, "alpha/01B": false,
		"feat/app--alpha--01": true, "alpha-01": true, "feat/alpha-01-more": true, "alpha--011": false, "Zalpha-01": false, "9alpha/01": false, "": false, "alpha/010 and alpha/01": true,
	} {
		if namesBrief(text, "alpha/01") != want {
			t.Errorf("%q: not %v", text, want)
		}
	}
	code := func(h, subject string, pr int, code bool) *tree.Commit {
		return &tree.Commit{Hash: h, Subject: subject, PR: pr, Code: code}
	}
	all := []*tree.Commit{code("5", "alpha/01 more (#5)", 5, true), code("4", "alpha/01 notes (#4)", 4, false), code("3", "other work (#3)", 3, true),
		code("2", "alpha/01 by hand", 0, true), code("1", "alpha/01 it (#1)", 1, true)}
	g := &tree.Git{Head: "5", Commits: all, ByHash: map[string]*tree.Commit{}, Landing: map[*tree.Commit]*tree.Commit{}, Delivered: map[fact.ID][]*tree.Commit{"alpha/01": {all[4]}}}
	for i, c := range all {
		if g.ByHash[c.Hash], g.Landing[c] = c, c; i > 0 {
			all[i-1].Parents = []string{c.Hash}
		}
	}
	tr := &tree.Tree{Git: g}
	hashes := func(known map[int]bool) (out string) {
		for _, c := range alsoChanged(tr, "alpha/01", known) {
			out += c.Hash
		}
		return out
	}
	if a, b := hashes(nil), hashes(map[int]bool{5: true, 0: true}); a != "52" || b != "2" {
		t.Errorf("%s and %s", a, b)
	}
}
