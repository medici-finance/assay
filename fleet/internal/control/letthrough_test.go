package control

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/medici-finance/assay/fleet/internal/api"
	"github.com/medici-finance/assay/fleet/internal/brief"
)

// A person who let a job go on is not asked the same after each review: it is said again before the merge. Anything else holds it anew.
func TestTheSameHoldIsAskedOnce(t *testing.T) {
	r := newRig(t)
	r.idle()
	c := r.still(t)
	c.Cfg.Protected = brief.CheckPaths
	ctx := context.Background()
	set(t, c, "auto", 5, 1000)
	_, err := c.Main(ctx)
	ok(t, err)
	base := r.head(t)
	const (
		fixture = "the change touches a/testdata/x.go (a golden fixture)"
		both    = "the change touches a/testdata/x.go (a golden fixture), a/testdata/y.go (a golden fixture)"
		ci      = "the change touches .github/workflows/w.yml (continuous integration)"
	)
	n := 0
	build := func(want string, names ...string) {
		t.Helper()
		n++
		r.sql(t, `UPDATE jobs SET state='building', gate='model', base_sha=$1`, base)
		files := map[string]string{}
		for _, f := range names {
			files[f] = string(rune('a' + n))
		}
		head, bundle := r.work(t, base, func(d string) {
			for f, text := range files {
				p := filepath.Join(d, f)
				ok(t, os.MkdirAll(filepath.Dir(p), 0o755))
				ok(t, os.WriteFile(p, []byte(text), 0o644))
			}
		})
		raw, err := json.Marshal(api.Result{Outcome: "ok", Head: head, Bundle: bundle})
		ok(t, err)
		ok(t, c.Accept(ctx, r.attempt(t, "s/0", "build", base), raw))
		r.expect(t, "build", want, `SELECT state||' '||gate||' '||reason FROM jobs`)
	}
	let := func() { t.Helper(); ok(t, c.Release(ctx, "kim", 1)) }
	r.queue(t, c, "s/0")

	build("held model "+fixture, "a/testdata/x.go")
	build("held model "+fixture, "a/testdata/x.go") // nobody let it go on
	let()
	build("publishing human ", "a/testdata/x.go")
	r.expect(t, "what is said before the merge", fixture, `SELECT detail FROM events WHERE kind='not-low-risk' ORDER BY id DESC LIMIT 1`)
	build("held model "+both+". New since you let it go on: a/testdata/y.go", "a/testdata/x.go", "a/testdata/y.go")
	let()
	build("publishing human ", "a/testdata/x.go", "a/testdata/y.go")
	build("publishing human ", "a/testdata/y.go") // one of them alone
	build("held model the change touches a/testdata/y.go (a golden fixture), a/testdata/z.go (a golden fixture). New since you let it go on: a/testdata/z.go", "a/testdata/y.go", "a/testdata/z.go")
	build("held model the change touches a/testdata/z.go (a golden fixture)", "a/testdata/z.go") // nobody let that one go on
	build("held model "+ci, ".github/workflows/w.yml")
	let()
	build("held model "+ci, ".github/workflows/w.yml") // a workflow can run as soon as it is pushed
}

func TestAskAgain(t *testing.T) {
	many := []string{"testdata/1", "testdata/2", "testdata/3", "testdata/4", "testdata/5", "testdata/6"}
	for hold, want := range map[string]bool{
		brief.CheckPaths(many[:5], ""):             false,
		brief.CheckPaths(many, ""):                 true,
		brief.CheckPaths(many, "") + "; and so on": true,
		brief.CheckPaths([]string{"docs/streams/s/brief-01-x.md"}, "docs/streams/s/brief-01-x.md"):                                  true,
		brief.CheckPaths([]string{"verify.d/x.sh"}, ""):                                                                             true,
		brief.CheckPaths([]string{".gitignore"}, ""):                                                                                true,
		brief.Undeclared("---\nfiles:\n  - a.go\n---\n", []string{"b.json"}, nil):                                                   false,
		brief.Undeclared("---\nfiles:\n  - a.go\n---\n", []string{"b.json", "c.json", "d.json", "e.json", "f.json", "g.json"}, nil): true,
		brief.Undeclared("no list", []string{"b.json"}, nil):                                                                        true,
		"the change makes links, not files: a":                                                                                      true,
	} {
		if hold == "" || askAgain(hold) != want {
			t.Errorf("askAgain(%q) is not %v", hold, want)
		}
	}
}
