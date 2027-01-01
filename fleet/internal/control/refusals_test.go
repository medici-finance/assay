package control

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/fleet/internal/api"
)

// Each way in which a result can be wrong, with the words that end up in the worker's log and the history: they are all that whoever looks
// for the cause has.
func TestWordsAboutARefusedResult(t *testing.T) {
	r, c := trainRig(t)
	ctx := context.Background()
	main, err := c.Main(ctx)
	ok(t, err)
	c.Cfg.Protected = func(p []string, own string) string { return "protected " + strings.Join(p, " ") + " beside " + own }
	r.queue(t, c, "a", "b")
	r.sql(t, `UPDATE jobs SET state='building', base_sha=$1, brief_path='docs/a.md', brief='narrow' WHERE key='a'`, main)
	r.sql(t, `UPDATE jobs SET state='ready', checks='[{"id":"1","class":"ci","run":"grep one","expect":[{"kind":"exit","op":"==","value":"0"}]},{"id":"2","class":"ci","run":"grep two","expect":[{"kind":"exit","op":"==","value":"0"}]},{"id":"3","class":"human","text":"nice?"}]' WHERE key='b'`)
	write := func(name string) func(string) {
		return func(d string) { ok(t, os.WriteFile(filepath.Join(d, name), []byte("x"), 0o644)) }
	}
	head, good := r.work(t, main, write("new"))
	twice, two := r.work(t, main, func(d string) {
		write("one")(d)
		git(t, d, "add", "-A")
		git(t, d, "commit", "-qm", "one")
		write("two")(d)
	})
	other := strings.Repeat("b", 40)
	build := func(h string, b []byte) api.Result { return api.Result{Outcome: "ok", Head: h, Bundle: b} }
	check := func(outcome string, rows ...api.RowResult) api.Result {
		return api.Result{Outcome: outcome, Subject: "c", Rows: rows}
	}
	one, two2 := api.RowResult{ID: "1", Command: "grep one", Pass: true}, api.RowResult{ID: "2", Command: "grep two", Pass: true}
	fails := api.RowResult{ID: "2", Command: "grep two"}
	ids := map[string]int64{"a": r.attempt(t, "a", "build", main), "b": r.attempt(t, "b", "check", "c")}
	for _, k := range []struct {
		job  string
		res  api.Result
		want string
	}{
		{"a", api.Result{}, `bad result: outcome ""`},
		{"a", build(other, good), "bad result: bundle holds " + head + ", not " + other},
		{"a", build(twice, two), "bad result: " + twice + " must be one commit on " + main + ", not on [" + git(t, r.dir+"/seed", "rev-parse", twice+"^") + "]"},
		{"b", api.Result{Outcome: "ok", Subject: "d"}, "bad result: examined d, not c"},
		{"b", check("ok", one), "bad result: 1 rows are missing"},
		{"b", check("ok", one, fails), "bad result: claims ok with failing rows [2]"},
		{"b", check("wrong", one, two2), "bad result: claims wrong with every row passing"},
		{"b", check("ok", one, two2, api.RowResult{ID: "3", Pass: true}), `bad result: row "3" was not asked for`},
		{"b", check("ok", one, one), `bad result: row "1" was not asked for`},
		{"b", check("ok", api.RowResult{ID: "1", Command: "grep two", Pass: true}), `bad result: row "1" was not asked for`},
		{"b", check("ok", api.RowResult{ID: "1", Command: "grep one", Pass: true, OutputSHA: "xyz"}), `bad result: row "1" has an output hash that is none`},
		{"b", check("ok", api.RowResult{ID: "1", Command: "grep one", Pass: true, OutputSHA: strings.Repeat("a", 65)}), `bad result: row "1" has an output hash that is none`},
		{"b", check("ok", api.RowResult{ID: "1", Command: "grep one", Pass: true, Unknown: true}), `bad result: row "1" cannot pass and be unknown`},
	} {
		raw, err := json.Marshal(k.res)
		ok(t, err)
		if err := c.Accept(ctx, ids[k.job], raw); !errors.Is(err, ErrBad) || err.Error() != k.want {
			t.Errorf("%s: %v, want %s", k.job, err, k.want)
		}
	}
	if err := c.Accept(ctx, ids["a"], []byte("{")); !errors.Is(err, ErrBad) || err.Error() != "bad result: unexpected end of JSON input" {
		t.Error(err)
	}
	if c.Mirror.Has(ctx, headRef(1)) {
		t.Error("what was refused is the job's work now")
	}
	r.expect(t, "attempts that go on", "2", `SELECT count(*)::text FROM attempts WHERE live`)
	// Work that the owner has to see first says why, all of it.
	_, linked := r.work(t, main, func(d string) {
		ok(t, os.Symlink("README", filepath.Join(d, "link")))
		write("README")(d)
	})
	ok(t, c.Accept(ctx, ids["a"], func() []byte {
		b, _ := json.Marshal(build(git(t, r.dir+"/seed", "rev-parse", "refs/heads/result"), linked))
		return b
	}()))
	r.expect(t, "held", "held protected README link beside docs/a.md; not named: [README link] [README]; the change makes links, not files: link", `SELECT state||' '||reason FROM jobs WHERE key='a'`)
	// Whoever says "wrong" need not have run everything.
	raw, err := json.Marshal(check("wrong", one))
	ok(t, err)
	ok(t, c.Accept(ctx, ids["b"], raw))
}

// The commit of a build says who made it and for which job, in the words that a worker writes.
func TestTheWordsOfABuildsCommit(t *testing.T) {
	r, c := trainRig(t)
	ctx := context.Background()
	main, err := c.Main(ctx)
	ok(t, err)
	r.queue(t, c, "a")
	r.sql(t, `UPDATE jobs SET state='building', base_sha=$1, title='Say "ä"'`, main)
	id, seed := r.attempt(t, "a", "build", main), filepath.Join(r.dir, "seed")
	tree := git(t, seed, "commit-tree", git(t, seed, "rev-parse", r.change(t, c, main, map[string]string{"new": "x"})+"^{tree}"), "-p", main, "-m", "x") + "^{tree}"
	const good, me = "Say \"ä\"\n\nFleet-Job: a", "Assay fleet"
	for _, k := range []struct {
		what, author, mail, committer, message string
		ok                                     bool
	}{
		{"another author", "Kim", "fleet@localhost", me, good, false},
		{"another address", me, "kim@localhost", me, good, false},
		{"another committer", me, "fleet@localhost", "Kim", good, false},
		{"another job", me, "fleet@localhost", me, good + "b", false},
		{"another title", me, "fleet@localhost", me, "x" + good, false},
		{"one more line", me, "fleet@localhost", me, good + "\nSigned-off-by: Kim <kim@localhost>", false},
		{"as a worker writes it", me, "fleet@localhost", me, good, true},
		{"a second author", "Kim", "fleet@localhost", me, good, false},
		{"a second committer", me, "fleet@localhost", "Kim", good, false},
		{"a second author without an address", me, "fleet@localhost", me, good, false},
		{"a second committer without an address", me, "fleet@localhost", me, good, false},
		{"a second author who says nothing", me, "fleet@localhost", me, good, false},
		{"a second tree", me, "fleet@localhost", me, good, false},
		{"a header of another kind", me, "fleet@localhost", me, good, false},
		{"a parent after the author", me, "fleet@localhost", me, good, false},
	} {
		cmd := exec.Command("git", "-C", seed, "commit-tree", tree, "-p", main, "-m", k.message)
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME="+k.author, "GIT_AUTHOR_EMAIL="+k.mail, "GIT_COMMITTER_NAME="+k.committer, "GIT_COMMITTER_EMAIL=fleet@localhost")
		out, err := cmd.Output()
		ok(t, err)
		head := strings.TrimSpace(string(out))
		if more := map[string]string{"a second author": "author Assay fleet <fleet@localhost> 1 +0000\n", "a second committer": "committer Assay fleet <fleet@localhost> 1 +0000\n", "a header of another kind": "says Kim\n", "a parent after the author": "parent Kim\n",
			"a second author without an address": "author Kim\n", "a second committer without an address": "committer Kim\n", "a second author who says nothing": "author\n",
			"a second tree": "tree " + strings.Repeat("1", 40) + "\n"}[k.what]; more != "" {
			said := git(t, seed, "cat-file", "commit", head) + "\n"
			at := strings.Index(said, "\n\n") + 1 // git itself refuses one that stands before these
			cmd := exec.Command("git", "-C", seed, "hash-object", "-t", "commit", "-w", "--stdin", "--literally")
			cmd.Stdin = strings.NewReader(said[:at] + more + said[at:])
			out, err := cmd.Output()
			ok(t, err)
			head = strings.TrimSpace(string(out))
		}
		git(t, seed, "update-ref", "refs/heads/result", head)
		git(t, seed, "bundle", "create", "-q", "../said", main+"..result")
		b, err := os.ReadFile(filepath.Join(r.dir, "said"))
		ok(t, err)
		_, _, err = c.takeBundle(ctx, 1, id, main, "", "x", &api.Result{Head: head, Bundle: b})
		if k.ok && err != nil || !k.ok && (!errors.Is(err, ErrBad) || !strings.Contains(err.Error(), "author, committer or message")) {
			t.Errorf("%s: %v", k.what, err)
		}
	}
}
