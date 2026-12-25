package cli

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"strings"
	"testing"
	"time"

	signing "github.com/medici-finance/assay/deskcore/verdict"
	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/gate"
	"github.com/medici-finance/assay/statusgen/tree"
)

func sign(t *testing.T, k *rsa.PrivateKey, payload string) string {
	t.Helper()
	text, err := signing.CanonicalizeJSON([]byte(payload))
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(text)
	sig, err := rsa.SignPKCS1v15(rand.Reader, k, crypto.SHA256, sum[:])
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("```verdict-payload\n%s\n```\n<!-- deskverdict-signature role=verifier sig=%s -->\n", text, base64.StdEncoding.EncodeToString(sig))
}

// A verdict that the verifier signed in an issue verifies a brief, whoever puts its record on the
// board, and only as long as the issue says it.
func TestASignedVerdictVerifies(t *testing.T) {
	r := newRepo(t)
	jobRoster(t)
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	other, _ := rsa.GenerateKey(rand.Reader, 2048)
	der, _ := x509.MarshalPKIXPublicKey(&key.PublicKey)
	public := base64.StdEncoding.EncodeToString(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}))
	t.Setenv("ASSAY_HOME_REPO", "acme/app")
	t.Setenv("ASSAY_VERIFIER_PUBKEY", public)
	const job = "31+job[bot]@users.noreply." + "github.com" // an account that the roster does not list

	r.write("docs/streams/issue-flow/README.md", strings.NewReplacer("alpha", "issue-flow", "Alpha", "Flow").Replace(r.read("docs/streams/alpha/README.md")))
	r.write("docs/streams/issue-flow/rulings.md", "## R-6 Verdicts\n\n**Sign-off:** https://github.com/acme/app/issues/1#issuecomment-5\n")
	r.write(one, strings.Replace(brief("01", "depends: []\n"), `id: c1, class: ci`, `id: "1", class: host`, 1))
	early := r.commit(worker, "the brief")
	r.write("src/01.txt", "x\n")
	if code, out, errs := r.run("move", "alpha/01", "implemented"); code != Yes {
		t.Fatal(out, errs)
	}
	head := r.commit(worker, "do it")
	r.git("update-ref", "refs/remotes/origin/main", "HEAD")

	about := one
	payload := func(head, result string) string {
		return fmt.Sprintf(`{"schema":"verdict-v1","repo":"acme/app","ts":%q,"head":%q,"entries":[{"brief":%q,"row":1,"class":"host","result":%q,"evidence":"ran it, exit 0"}]}`, r.now.Format(time.RFC3339), head, about, result)
	}
	checks := fact.Actor{Login: "checker[bot]", UID: 22, Kind: "app"}
	said := func(change func(*tree.Issue), body string) string {
		i := &tree.Issue{Number: 9, Title: "Verdict", State: "open", History: true, Author: checks, Body: body, Created: clock, Comments: tree.Read[tree.Comment]()}
		if change != nil {
			change(i)
		}
		return r.snapshot(&tree.Forge{At: *r.now, PRs: map[int]*tree.PR{}, Issues: map[int]*tree.Issue{9: i,
			1: {Number: 1, Title: "R-6", State: "open", History: true, Comments: tree.Read(tree.Comment{ID: 5, Author: fact.Actor{Login: "ada", UID: 20, Kind: "human"}, Body: "R-6 signed", At: clock})}}})
	}
	t.Setenv("STATUSGEN_SCAN_PRIMARY_OK", "1")
	lane := func(snapshot string) string {
		*r.now = r.now.Add(time.Second)
		code, out := r.under([]string{"STATUSGEN_SCAN_PRIMARY_OK=1"}, "--transcribe-verdict", "--forge-snapshot", snapshot)
		if code != Yes {
			t.Fatalf("%d %s", code, out)
		}
		return out
	}
	moves := func(snapshot string) (bool, string) {
		_, out, errs := r.run("flip", "--dry-run", "--forge-snapshot", snapshot)
		return strings.Contains(out, "alpha/01 READY implemented→verified"), out + errs
	}
	clean := func() {
		r.git("checkout", "-q", "-B", "main", head)
		r.git("update-ref", "refs/remotes/origin/main", head)
	}
	land := func() {
		r.commit(job, "record the verdict")
		r.git("update-ref", "refs/remotes/origin/main", "HEAD")
	}

	good := sign(t, key, payload(head, "PASS"))
	edited := func(i *tree.Issue) { i.BodyEdited = clock.Add(time.Second) }
	stranger := func(i *tree.Issue) { i.Author = fact.Actor{Login: "worker[bot]", UID: 11, Kind: "app"} }
	unknown := func(i *tree.Issue) { i.History = false }
	forged := sign(t, other, payload(head, "PASS"))
	for name, s := range map[string]string{
		"signed with another key": said(nil, forged), "the issue was edited": said(edited, good), "somebody else wrote it": said(stranger, good),
		"edits are not known": said(unknown, good), "one row failed": said(nil, sign(t, key, payload(head, "FAIL"))),
	} {
		if out := lane(s); !strings.Contains(out, "REFUSE acme/app#9") || r.git("status", "--porcelain") != "" {
			t.Errorf("%s, and it is recorded: %s", name, out)
		}
	}

	if out := lane(said(nil, good)); !strings.Contains(out, "CONSUME acme/app#9") {
		t.Fatal(out)
	}
	land()
	if out := lane(said(nil, good)); !strings.Contains(out, "no changes") || r.git("status", "--porcelain") != "" {
		t.Errorf("it is recorded twice: %s", out)
	}
	if ok, out := moves(said(nil, good)); !ok {
		t.Errorf("it does not move the brief: %s", out)
	}
	if code, out, errs := r.run("--lint", "--forge-snapshot", said(nil, good)); code != Yes {
		t.Errorf("lint: %s%s", out, errs)
	}
	for name, s := range map[string]string{
		"signed with another key": said(nil, forged), "the issue was edited": said(edited, good), "somebody else wrote it": said(stranger, good),
		"edits are not known": said(unknown, good), "another verdict stands there": said(nil, sign(t, key, payload(early, "PASS"))),
		"it says that it failed": said(nil, sign(t, key, payload(head, "FAIL"))), "no verdict stands there": said(nil, "Hello"),
	} {
		if ok, out := moves(s); ok {
			t.Errorf("%s, and the record still counts: %s", name, out)
		}
	}
	t.Setenv("ASSAY_VERIFIER_PUBKEY", "")
	if ok, _ := moves(said(nil, good)); ok {
		t.Error("it counts where nobody can check the signature")
	}
	t.Setenv("ASSAY_VERIFIER_PUBKEY", public)

	// A record that says more than was signed.
	name := r.git("diff", "--name-only", head, "HEAD", "--", "docs/streams/alpha/records")
	var e fact.Event
	if err := json.Unmarshal([]byte(r.read(name)), &e); err != nil {
		t.Fatal(err)
	}
	for what, change := range map[string]func(*fact.Event){
		"":              func(*fact.Event) {},
		"tier":          func(e *fact.Event) { e.Run.Tier, e.Run.Model = "strong", "best-1" },
		"seen to fail":  func(e *fact.Event) { e.Run.Checks[0].Base = fact.Fail },
		"output":        func(e *fact.Event) { e.Run.Checks[0].Output = "sha256:0" },
		"later":         func(e *fact.Event) { e.At = e.At.Add(time.Second) },
		"another issue": func(e *fact.Event) { e.Run.Signed = "acme/app#1" },
		"no issue":      func(e *fact.Event) { e.Run.Signed = "" },
		"a person ran it": func(e *fact.Event) {
			e.By = fact.Actor{Login: "ada", UID: 20, Kind: "human"}
		},
	} {
		clean()
		x := e
		run := *e.Run
		run.Checks = []fact.CheckResult{e.Run.Checks[0]}
		x.Run = &run
		change(&x)
		raw, _ := json.Marshal(x)
		r.write("docs/streams/alpha/records/01/"+x.FileName(), string(raw))
		land()
		if ok, out := moves(said(nil, good)); ok != (what == "") {
			t.Errorf("a record with another %q counts: %v\n%s", what, ok, out)
		}
	}

	// A page of that name was signed, and the record is about the brief.
	for _, page := range []string{one, "examples/alpha/brief-01-easy.md", "docs/streams/alpha/brief-01-other.md", "docs/streams/alpha/brief-01.md"} {
		clean()
		raw, _ := json.Marshal(e)
		r.write("docs/streams/alpha/records/01/"+e.FileName(), string(raw))
		land()
		about = page
		*r.now = e.At
		if ok, out := moves(said(nil, sign(t, key, payload(head, "PASS")))); ok != (about == one) {
			t.Errorf("a verdict about %s counts: %v\n%s", about, ok, out)
		}
	}
	about = one
	clean()
	raw, _ := json.Marshal(e)
	r.write("docs/streams/alpha/records/01/"+e.FileName(), string(raw))
	r.git("mv", one, "docs/streams/alpha/brief-01-new.md")
	land()
	if ok, out := moves(said(nil, good)); !ok {
		t.Errorf("the page has another title since, and the verdict is lost: %s", out)
	}
	if none := (&gate.Statement{Said: []gate.Said{{Brief: "docs/streams/beta/brief-01-b.md", Row: 1}}}).Run("acme/app#9", checks, &tree.Brief{ID: "alpha/01"}, one, nil); none != nil {
		t.Errorf("a verdict about another brief gives a record: %v", none)
	}

	// The verifier found a fault after it signed, and the verdict is recorded only then.
	clean()
	late := e
	late.At, late.Run = e.At.Add(time.Minute), &fact.Run{Verdict: fact.Fail, Checks: []fact.CheckResult{{ID: "1", Hash: e.Run.Checks[0].Hash, Result: fact.Fail, Output: "sha256:0"}}}
	raw, _ = json.Marshal(late)
	r.write("docs/streams/alpha/records/01/"+late.FileName(), string(raw))
	r.commit(checker, "it fails")
	r.git("update-ref", "refs/remotes/origin/main", "HEAD")
	if out := lane(said(nil, good)); !strings.Contains(out, "CONSUME acme/app#9") {
		t.Error(out)
	}
	land()
	if ok, out := moves(said(nil, good)); ok {
		t.Errorf("an older pass outranks a later failure: %s", out)
	}

	// A verdict on code from before the delivery.
	clean()
	old := said(nil, sign(t, key, payload(early, "PASS")))
	if out := lane(old); !strings.Contains(out, "CONSUME acme/app#9") {
		t.Error(out)
	}
	land()
	if ok, out := moves(old); ok {
		t.Errorf("another commit counts: %s", out)
	}
}
