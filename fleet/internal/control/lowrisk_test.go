package control

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/fleet/internal/api"
	"github.com/medici-finance/assay/fleet/internal/brief"
)

// With automatic merging a change that is no low-risk one waits for a person, who is told why. A low-risk one does not.
func TestOnlyLowRiskLandsByItself(t *testing.T) {
	r, c := trainRig(t)
	c.Cfg.Protected, c.Cfg.Scope, c.Cfg.NotLow = brief.CheckPaths, brief.Undeclared, brief.NotLow
	r.queue(t, c, "low", "more", "wait")
	r.sql(t, `UPDATE jobs SET brief=$1`, "---\nfiles: [low.go]\n---\n")
	main, err := c.Main(t.Context())
	ok(t, err)
	for _, k := range []string{"low", "more"} {
		head, bundle := r.work(t, main, func(d string) {
			ok(t, os.WriteFile(filepath.Join(d, k+".go"), []byte("package x\n"), 0o600))
		}, k)
		send := func(kind, subject string, res api.Result) {
			t.Helper()
			res.Outcome, res.Subject = "ok", subject
			raw, err := json.Marshal(res)
			ok(t, err)
			ok(t, c.Accept(t.Context(), r.attempt(t, k, kind, subject), raw))
		}
		r.sql(t, `UPDATE jobs SET state='building', base_sha=$2 WHERE key=$1`, k, main)
		send("build", main, api.Result{Head: head, Bundle: bundle})
		if r.sql(t, `UPDATE jobs SET state='reviewing' WHERE key=$1`, k); k == "more" {
			r.sql(t, `INSERT INTO events (job_id,kind,actor,detail) SELECT id,'brief-changed','intake','The brief changed.' FROM jobs WHERE key=$1`, k)
		}
		send("review", head, api.Result{Rows: []api.RowResult{{ID: "review", Pass: true, OutputSHA: strings.Repeat("a", 64)}, {ID: "security", Pass: true, OutputSHA: strings.Repeat("a", 64)}}})
	}
	r.expect(t, "after the review", "low ready model , more ready human The brief changed. Not low risk: it changes files that its brief does not name: more.go., wait queued model ",
		`SELECT string_agg(key||' '||state||' '||gate||' '||reason,', ' ORDER BY key) FROM jobs`)
	r.train(t, c)
	r.expect(t, "in the train before the reviewer's approval is posted", "0", `SELECT count(*)::text FROM candidates`)
	r.sql(t, `UPDATE effects SET state='done' WHERE kind='approve_pr'`)
	r.train(t, c)
	r.expect(t, "in the train", "low", `SELECT string_agg(j.key,',') FROM candidates k JOIN jobs j ON j.id=k.job_id`)
}

// Who runs the fleet says what may merge without a person. Until somebody has, nothing does; another setting is no answer; and the answer
// can be changed, with effect on what already waits.
func TestTheOperatorSaysWhatMayMerge(t *testing.T) {
	r, c := trainRig(t)
	main := r.head(t)
	r.ready(t, c, "a", main, "a", "a\n")
	set := func(s Settings) { t.Helper(); ok(t, c.Set(t.Context(), "kim", s)) }
	mode := func(m string) Settings { return Settings{MergeMode: &m} }
	const answer, train = `SELECT merge_mode||' '||merge_by||' '||(merge_at IS NOT NULL) FROM control`, `SELECT count(*)::text FROM candidates`
	r.sql(t, `UPDATE control SET merge_mode=DEFAULT, merge_by=DEFAULT, merge_at=DEFAULT`)
	five := 5
	set(Settings{MaxWorkers: &five})
	r.expect(t, "before an answer", "approve  false", answer)
	r.train(t, c)
	r.expect(t, "the train before an answer", "0", train)
	set(mode("approve"))
	r.expect(t, "the first answer", "approve kim true", answer)
	set(mode("auto"))
	r.train(t, c)
	r.expect(t, "the train after a change", "1", train)
	set(mode("approve"))
	r.verdict(t, "a", "pass")
	r.train(t, c)
	r.expect(t, "its checks passed, but the answer was taken back", "ready", `SELECT state FROM jobs`)
	set(mode("auto"))
	r.train(t, c)
	r.expect(t, "and given again", "landing", `SELECT state FROM jobs`)
}

// The repository's own risk paths are looked at in the change itself, as they are on main when the work is done, and nothing is low risk while
// they cannot be read.
func TestRiskPathsOfTheRepositoryWaitForAPerson(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	r, c := trainRig(t)
	c.Cfg.NotLow = brief.NotLow
	const text = "---\nfiles: [money, other]\n---\n"
	base := r.head(t)
	files := func(p string) map[string]string { return map[string]string{p: "x\n"} }
	in, beside := r.change(t, c, base, files("money/inner/a.go")), r.change(t, c, base, files("other/a.go"))
	expect := func(when, head, want string) {
		t.Helper()
		f := c.Forge
		c.Forge = nil // it may be out of reach just then
		defer func() { c.Forge = f }()
		if got, err := c.risk(t.Context(), base, head, text); err != nil || (got == "") != (want == "") || !strings.Contains(got, want) {
			t.Errorf("%s: %q %v, want %q", when, got, err, want)
		}
	}
	expect("no risk paths of its own", in, "")
	rules := func(text string) {
		t.Helper()
		r.push(t, "rules", "", map[string]string{"topology.yaml": text})
		c.mainMu.Lock()
		c.main = ""
		c.mainMu.Unlock()
		_, err := c.Main(t.Context())
		ok(t, err)
	}
	rules("repos:\n  - {slug: o/r, risk_path_triggers: [money/inner/]}\n")
	expect("added since the work began", in, "it changes money/inner/a.go, which is a risk path")
	expect("beside it", beside, "")
	base = r.head(t) // the work begins with that rule, and main loses it meanwhile
	in = r.change(t, c, base, files("money/inner/b.go"))
	rules("repos:\n  - {slug: o/r, risk_path_triggers: [elsewhere/]}\n")
	expect("gone since the work began", in, "it changes money/inner/b.go, which is a risk path")
	rules("repos: [\n")
	expect("not readable", beside, "cannot be read")
}
