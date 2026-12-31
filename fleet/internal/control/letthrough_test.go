package control

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/medici-finance/assay/fleet/internal/api"
	"github.com/medici-finance/assay/fleet/internal/brief"
	"github.com/medici-finance/assay/fleet/internal/store"
)

// A person who let a job go on is not asked about the very same files after each review: they are said again before the merge, which then needs
// a person. A file that is new, that holds something else or that is asked about for another reason holds the job anew, and is named.
func TestTheSameHoldIsAskedOnce(t *testing.T) {
	r := newRig(t)
	r.idle()
	c := r.still(t)
	c.Cfg.Protected, c.Cfg.Scope, c.Cfg.NotLow = brief.CheckPaths, brief.Undeclared, brief.NotLow
	ctx := context.Background()
	set(t, c, "auto", 5, 1000)
	_, err := c.Main(ctx)
	ok(t, err)
	base := r.head(t)
	r.queue(t, c, "s/0", "s/1")
	const (
		x, y    = "a/testdata/x.go", "a/testdata/y.go"
		fixture = " (a golden fixture)"
		touches = "the change touches "
		still   = "still to look at, the rest is as you let it go on: "
	)
	job, text := 1, "---\nfiles: [a, .github, link, new.go, '3 more']\n---\n"
	// Each file is given as name=content. want is the state, and what the person is told in it or before the merge.
	build := func(what, want string, files ...string) {
		t.Helper()
		r.sql(t, `UPDATE jobs SET state='building', gate='model', reason='', base_sha=$1, brief=$2 WHERE id=$3`, base, text, job)
		key := r.text(t, `SELECT key FROM jobs WHERE id=$1`, job)
		head, bundle := r.work(t, base, func(d string) {
			for _, f := range files {
				name, holds, _ := strings.Cut(f, "=")
				p := filepath.Join(d, name)
				ok(t, os.MkdirAll(filepath.Dir(p), 0o755))
				mode := os.FileMode(0o644)
				if holds == "run" {
					mode = 0o755
				}
				if strings.HasPrefix(name, "link") {
					ok(t, os.Symlink(holds, p))
				} else {
					ok(t, os.WriteFile(p, []byte("same"+strings.TrimSuffix(holds, "run")), mode))
				}
			}
		}, key)
		raw, err := json.Marshal(api.Result{Outcome: "ok", Head: head, Bundle: bundle})
		ok(t, err)
		ok(t, c.Accept(ctx, r.attempt(t, key, "build", base), raw))
		r.expect(t, what, want, `SELECT state||' '||gate||' '||coalesce(nullif(reason,''),(SELECT detail FROM events WHERE job_id=jobs.id AND kind='not-low-risk'
			AND attempt_id=(SELECT max(id) FROM attempts WHERE job_id=jobs.id)),'') FROM jobs WHERE id=$1`, job)
	}
	let := func() { t.Helper(); ok(t, c.Release(ctx, "kim", int64(job))) }
	const known = "publishing human "

	build("the first time", "held human "+touches+x+fixture, x)
	build("nobody let it go on", "held human "+touches+x+fixture, x)
	ok(t, r.db.Tx(ctx, func(tx pgx.Tx) error {
		return store.Log(ctx, tx, store.Event{Job: 1, Kind: "state", From: "held", To: "queued", Actor: "kim", Detail: "another way out"})
	}))
	build("it went on another way", "held human "+touches+x+fixture, x)
	let()
	build("the same", known+touches+x+fixture, x)
	job = 2
	build("another job", "held human "+touches+x+fixture, x)
	job = 1
	build("other content", "held human "+touches+x+fixture, x+"=1")
	build("another mode", "held human "+touches+x+fixture, x+"=run")
	build("one more", "held human "+still+y+"; "+touches+x+fixture+", "+y+fixture, x, y)
	let()
	build("both", known+touches+x+fixture+", "+y+fixture, x, y)
	build("one of the two", known+touches+y+fixture, y)
	build("one of the two with other content", "held human "+still+x+"; "+touches+x+fixture+", "+y+fixture, x+"=1", y)

	// What can act before the merge is asked about each time, and teaches nothing about itself.
	const ci = ".github/w.yml"
	build("a workflow", "held human "+still+ci+"; "+touches+ci+" (continuous integration), "+x+fixture, ci, x)
	let()
	build("the same workflow", "held human "+still+ci+"; "+touches+ci+" (continuous integration), "+x+fixture, ci, x)
	const links = "the change makes links, not files: "
	build("a link", "held human "+links+"link", "link=x")
	let()
	build("the same link", "held human "+links+"link", "link=x")
	six := []string{"a/testdata/1", "a/testdata/2", "a/testdata/3", "a/testdata/4", "a/testdata/5", "a/testdata/6"}
	many := "held human " + touches + strings.Join(six[:5], fixture+", ") + fixture + ", and more"
	build("more than are named", many, six...)
	let()
	build("the same ones", many, six...)
	build("one of them, which had been let go on without a word about it", "held human "+touches+six[5]+fixture, six[5])
	let()
	build("more than are named, and one of them is known", many, six...)

	// regression: #10406
	// All five names fit the file count. The stored reason still loses the last one.
	dir := "a/testdata/" + strings.Repeat(strings.Repeat("d", 100)+"/", 5)
	long := []string{dir + "1", dir + "2", dir + "3", dir + "4", dir + "5"}
	cut := func(reason string) string { return "held human " + reason[:2000] } // ASCII
	build("long list", cut(touches+strings.Join(long, fixture+", ")+fixture), long...)
	let()
	build("last file alone", "held human "+touches+long[4]+fixture, long[4])
	// Without the prefix these three fit. Only x was already released.
	a, b := dir+"a", dir+"b"
	prefix := still + a + ", " + b + "; "
	build("long prefix", cut(prefix+touches+strings.Join([]string{a, b, x}, fixture+", ")+fixture), a, b, x)
	let()
	build("first file alone", "held human "+touches+a+fixture, a)

	// PostgreSQL counts characters. These names fit even though their UTF-8 bytes would not.
	unicodeDir := "a/testdata/" + strings.Repeat(strings.Repeat("界", 60)+"/", 4)
	wide := []string{unicodeDir + "1", unicodeDir + "2", unicodeDir + "3"}
	reason := touches + strings.Join(wide, fixture+", ") + fixture
	build("multibyte names", "held human "+reason, wide...)
	let()
	build("same multibyte names", known+reason, wide...)

	// The person who is held for one file hears of all others too, also of those that would have held nothing.
	text = "---\nfiles: [a]\n---\n"
	const unnamed, low = "the change touches files that its brief does not name: ", "Not low risk: it changes files that its brief does not name: "
	build("program source beside a fixture", "held human "+touches+"a/testdata/z.go"+fixture+"; "+low+"auth.go.", "a/testdata/z.go", "auth.go")
	let()
	r.expect(t, "it still needs a person", "human", `SELECT gate FROM jobs WHERE id=1`)
	// Another reason is another question.
	text = "---\nfiles: [b]\n---\n"
	build("a fixture that the brief does not name any more", "held human "+touches+"a/testdata/z.json"+fixture+"; "+unnamed+"a/testdata/z.json; "+low+"a/testdata/z.json.", "a/testdata/z.json")
	let()
	text = "---\nfiles: [a]\n---\n"
	build("a fixture, and nothing else", "held human "+touches+"a/testdata/z.json"+fixture, "a/testdata/z.json")

	// A name is one name, whatever stands in it, and what a worker says in other words is no file.
	text = "---\nfiles: [b]\n---\n"
	odd := func(l ...string) string {
		return unnamed + strings.Join(l, ", ") + "; " + low + strings.Join(l, ", ") + "."
	}
	build("a name with a comma", "held human "+odd(`"p.json, q.json"`), "p.json, q.json")
	let()
	build("a part of that name", "held human "+odd("q.json"), "q.json")
	r.sql(t, `UPDATE jobs SET state='building' WHERE id=1`)
	ok(t, r.db.Tx(ctx, func(tx pgx.Tx) error {
		return store.Move(ctx, tx, 1, "building", "held", "worker", "lost: x; "+unnamed+"q.json")
	}))
	let()
	build("named in another hold", "held human "+odd("q.json"), "q.json")
	let()
	build("let go on itself", known+odd("q.json"), "q.json")

	if runtime.GOOS == "linux" { // the file system has to accept a non-UTF-8 name
		build("invalid byte", "held human "+odd(`"p\xff.json"`), "p\xff.json")
		let()
		build("same bytes", known+odd(`"p\xff.json"`), "p\xff.json")
	}
}
