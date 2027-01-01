package cli

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// A dry run of the lane writes nothing. Where a person decides, the lane still records the verdict,
// and the record does not move the brief as it does elsewhere.
// regression: #9769
func TestTheVerdictLaneOnlyRecords(t *testing.T) {
	for gate, moves := range map[string]bool{"model": true, "human": false} {
		t.Run(gate, func(t *testing.T) { verdictLane(t, gate, moves) })
	}
}

func verdictLane(t *testing.T, gate string, moves bool) {
	r := newRepo(t)
	jobRoster(t)
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("ASSAY_HOME_REPO", "acme/app")
	t.Setenv("ASSAY_VERIFIER_PUBKEY", string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})))
	r.write("docs/streams/issue-flow/README.md", strings.NewReplacer("alpha", "issue-flow", "Alpha", "Flow").Replace(r.read("docs/streams/alpha/README.md")))
	r.write("docs/streams/issue-flow/rulings.md", "## R-6 Verdicts\n\n**Sign-off:** https://github.com/acme/app/issues/1#issuecomment-5\n")
	r.write(one, strings.Replace(brief("01", "depends: []\n"), "id: c1, class: ci", `id: "1", class: host`, 1))
	r.commit(worker, "the brief")
	r.write("src/01.txt", "x\n")
	if code, out, errs := r.run("move", "alpha/01", "implemented"); code != Yes {
		t.Fatal(out, errs)
	}
	head := r.commit(worker, "do it")
	if gate != "model" {
		r.write(one, strings.Replace(r.read(one), "gate: model", "gate: "+gate+"\ngate-why: a person decides", 1))
		r.commit(worker, "a person decides")
	}
	r.git("update-ref", "refs/remotes/origin/main", "HEAD")

	body := sign(t, key, fmt.Sprintf(`{"schema":"verdict-v1","repo":"acme/app","ts":%q,"head":%q,"entries":[{"brief":%q,"row":1,"class":"host","result":"PASS","evidence":"ran it, exit 0"}]}`, r.now.Format(time.RFC3339), head, one))
	snapshot := func() string {
		return r.snapshot(&tree.Forge{At: *r.now, PRs: map[int]*tree.PR{}, Issues: map[int]*tree.Issue{
			9: {Number: 9, Title: "Verdict", State: "open", History: true, Author: fact.Actor{Login: "checker[bot]", UID: 22, Kind: "app"}, Body: body, Created: clock, Comments: tree.Read[tree.Comment]()},
			1: {Number: 1, Title: "R-6", State: "open", History: true, Comments: tree.Read(tree.Comment{ID: 5, Author: fact.Actor{Login: "ada", UID: 20, Kind: "human"}, Body: "R-6 signed", At: clock})}}})
	}
	lane := func(more ...string) string {
		*r.now = r.now.Add(time.Second)
		code, out := r.under([]string{"STATUSGEN_SCAN_PRIMARY_OK=1"}, append([]string{"--transcribe-verdict", "--forge-snapshot", snapshot()}, more...)...)
		if code != Yes || !strings.Contains(out, "CONSUME acme/app#9") || !strings.Contains(out, "EVIDENCE alpha/01 row 1") {
			t.Fatalf("%q: %d %s", more, code, out)
		}
		return out
	}
	if out := lane("--dry-run"); r.git("status", "--porcelain") != "" {
		t.Errorf("a dry run wrote %s\n%s", r.git("status", "--porcelain"), out)
	}
	lane()
	if got := r.git("status", "--porcelain", "-uall"); strings.Count(got, "\n") != 0 || !strings.Contains(got, "docs/streams/alpha/records/01/") || !strings.Contains(got, "-run-") {
		t.Errorf("the lane wrote more or less than one record:\n%s", got)
	}
	r.commit(checker, "record the verdict")
	r.git("update-ref", "refs/remotes/origin/main", "HEAD")
	_, out, errs := r.run("flip", "--dry-run", "--forge-snapshot", snapshot())
	if ready := strings.Contains(out, "alpha/01 READY implemented→"); ready != moves {
		t.Errorf("gate %s: the verdict moves the brief: %v\n%s%s", gate, ready, out, errs)
	}
	if moves {
		return
	}
	if _, out, errs := r.run("--lint", "--forge-snapshot", snapshot()); !strings.Contains(out+errs, "alpha/01 (decision-issue): a person decides this brief and its last run passed") {
		t.Errorf("the record does not count for the person who decides: %s%s", out, errs)
	}
}
