package cli

import (
	"strings"
	"testing"
)

// TestAnOldRecordWithMoreKeys: what newer tools added to the old record of a run changes nothing on the board.
func TestAnOldRecordWithMoreKeys(t *testing.T) {
	const base = `{"ts":"2030-01-01T14:20:00Z","brief":"beta/01","outcome":"verify-fail","sha":"0123456789abcdef0123456789abcdef01234567","blocker_kind":"implementation","blocker_ref":"acme/app#7"`
	const joined = base + `,"prs":[{"repo":"acme/app","number":7,"merge_sha":"89abcdef0123456789abcdef0123456789abcdef"},{"withheld":"0000000000000000000000000000000000000000000000000000000000000000"}],"prs_unknown_reason":"no-pr-delivery",` +
		`"verifier_tier":"strong","started":"2030-01-01T14:00:00Z","finished":"2030-01-01T14:10:00Z","rows_passed":0,"rows_total":1,"row_results":[{"row":1,"result":"fail"}],` +
		`"dispatch_ref":"assay--x--1@20300101T141502Z.3fa9c01b7d2e","dispatch_ref_sha256":"1111111111111111111111111111111111111111111111111111111111111111"`
	const attempts = `,"attempts":[{"attempt":1,"disposition":"discarded","reason":"env-fault","cause_ref":"acme/app#8","started":"2030-01-01T14:00:00Z","finished":"2030-01-01T14:04:00Z","rows_run":1},` +
		`{"attempt":2,"disposition":"uncredited","reason":"not-credited","started":"2030-01-01T14:05:00Z","finished":"2030-01-01T14:10:00Z","rows_run":1}]`
	board := func(record string) string {
		r := newRepo(t)
		r.write("docs/streams/beta/README.md", "---\nstream: beta\ntitle: Beta\nserves: app\nstatus: active\npriority: P1\nrepo: acme/app\n---\n# Beta\n"+
			"\n| # | Brief | Wave | Effort | Status | Verified | Reviewed |\n|---|---|---|---|---|---|---|\n| 01 | [One](brief-01-one.md) | 1 | S | implemented | — | — |\n")
		r.write("docs/streams/beta/brief-01-one.md", strings.Replace(brief("01", "depends: []\n"), "app:alpha", "app:beta", 1))
		if record != "" {
			r.write("docs/streams/verify-outcomes/beta/01-20300101T142000Z-aaaaaaaaaaaa.json", record+"}\n")
		}
		r.commit(checker, "the old board")
		out := ""
		for _, ask := range []string{"", "--gate-scores", "--next-up", "--eligibility"} {
			code, o, errs := r.run(strings.Fields(ask)...)
			if code != Yes {
				t.Fatalf("%q: exit %d\n%s%s", ask, code, o, errs)
			}
			out += o
		}
		return strings.ReplaceAll(out+r.read("STATUS.md"), r.dir, "")
	}
	none, bare, rich, all := board(""), board(base), board(joined), board(joined+attempts)
	if bare == none || !strings.Contains(bare, "acme/app#7") {
		t.Fatalf("the board does not show the record:\n%s", bare)
	}
	if rich != bare {
		t.Errorf("the keys of the join change the board from\n%s\nto\n%s", bare, rich)
	}
	if all != rich {
		t.Errorf("the list of attempts changes the board from\n%s\nto\n%s", rich, all)
	}
}
