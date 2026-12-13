package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/gitcore/gittest"
	"github.com/medici-finance/assay/statusgen/evaluation"
	"github.com/medici-finance/assay/tools/desk/internal/cli"
)

const (
	testOpenShellRow      = "| 2 | check +flow | `go test -count=1 ./example` | pass |"
	testOpenShellProducer = "---\nbrief: example:project:example-stream:11\n---\n## Verify\n\n| # | Class | Command | Expect |\n|---|---|---|---|\n" + testOpenShellRow + "\n"
	testOpenShellConsumer = "---\nbrief: example:project:example-stream:12\ndepends: [example-stream/11]\n---\n"
)

func testOpenShellEnrollment() evaluation.OpenShellEnrollment {
	return evaluation.OpenShellEnrollment{
		Schema: "assay-openshell-enrollment-v1", Namespace: "example:project",
		Producer: "example-stream/11", ProducerPath: "docs/streams/example-stream/brief-11-producer.md",
		Consumer: "example-stream/12", ConsumerPath: "docs/streams/example-stream/brief-12-consumer.md",
		Row: 2, Class: "check +flow", Command: "abd5eb19fd72f872ceeff387f7d159416582681851ab8d7f2b458d9c96a791ba", Output: "all example checks passed",
	}
}

// Exercise the actual local tracking ref in a disposable repository.
func openShellFixture(t *testing.T) (dispatchOpts, string) {
	t.Helper()
	f := gittest.NewFixture(t)
	e := testOpenShellEnrollment()
	enrollment, err := json.Marshal(e)
	if err != nil {
		t.Fatal(err)
	}
	pickupWrite(t, f.Dir, openShellEnrollmentPath, string(enrollment))
	pickupWrite(t, f.Dir, e.ProducerPath, testOpenShellProducer)
	pickupWrite(t, f.Dir, e.ConsumerPath, testOpenShellConsumer)
	for _, args := range [][]string{{"add", "docs", openShellEnrollmentPath}, {"commit", "-qm", "enrolled briefs"}, {"update-ref", "refs/remotes/origin/main", "HEAD"}} {
		if _, err := f.Git(args...); err != nil {
			t.Fatal(err)
		}
	}
	revision, err := f.Git("rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	before := dispatchClock
	dispatchClock = func() time.Time { return time.Unix(1900000000, 0) }
	t.Cleanup(func() { dispatchClock = before })
	o := dispatchOpts{kit: "worker", item: e.Consumer, root: f.Dir, brief: e.ConsumerPath,
		openShellProof: filepath.Join(t.TempDir(), "proof.json"), openShellBundle: strings.Repeat("b", 64)}
	raw, err := json.Marshal(evaluation.OpenShellObservation{
		Schema: "assay-openshell-observation-v1", Revision: revision, Producer: e.Producer, Row: e.Row, Consumer: e.Consumer,
		Command: e.Command, Bundle: o.openShellBundle, Image: "example.invalid/verify:v1@sha256:" + strings.Repeat("a", 64),
		Output: e.Output, Artifact: "7219778a647598e26e273d3311a40e8cba1ece7cd090e4d63ef81d5dd70cc434", Observed: 1899999999, Expires: 1900000899,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(o.openShellProof, raw, 0600); err != nil {
		t.Fatal(err)
	}
	return o, string(raw)
}

// regression: #8694
func TestOpenShellCLI(t *testing.T) {
	o, _ := openShellFixture(t)
	args := []string{"example--example-stream--12", "--root", o.root, "--brief", o.brief}
	check := func(want bool, extra ...string) {
		t.Helper()
		var out bytes.Buffer
		ran := false
		env := dispatchCLI{handle: func(_ string, got dispatchOpts, _ string) error {
			ran = true
			_, _, err := pickupAdmit(got, got)
			return err
		}}
		code := parseDispatchCLI(append(args, extra...), env, cli.IO{Out: &out, Err: &out})
		if (code == 0) != want || (want && !ran) {
			t.Fatalf("args %v code %d ran %v: %s", extra, code, ran, &out)
		}
	}
	both := []string{"--openshell-proof", o.openShellProof, "--openshell-bundle-sha256", o.openShellBundle}
	check(true, both...)
	check(false, both[:2]...)
	check(false, both[2:]...)
	check(false, "--openshell-proof=", "--openshell-bundle-sha256=")
	check(false, "--openshell-proof", o.openShellProof, "--openshell-bundle-sha256", strings.Repeat("c", 64))
	check(false, append(both, "--pr", "12")...)
	check(false, append(both, "--kit", "review")...)
	check(false, append(both, "--cross-repo")...)
	check(true)
	// A valid observation cannot discharge a context or consumer receipt hold.
	o.contextReceipt = "missing-pair"
	if _, _, err := pickupAdmit(o, o); err == nil || !strings.Contains(err.Error(), "--context-snapshot") {
		t.Fatalf("context gate: %v", err)
	}
	o.contextReceipt = ""
	plantReceiptTree(t, o.root, true)
	calls := useReceiptEligibility(t, `[{"id":"example-stream/12","handoffs":[{"producer":"example-stream/11","consumer":"example-stream/12","hold":"receipt-stale"}]}]`, nil)
	if _, _, err := pickupAdmit(o, o); err == nil || !strings.Contains(err.Error(), "receipt-stale") || *calls != 1 {
		t.Fatalf("receipt gate calls %d: %v", *calls, err)
	}
}

// regression: #8694
func TestOpenShellProof(t *testing.T) {
	o, raw := openShellFixture(t)
	for _, tc := range [][2]string{
		{"}", "} {}"}, {"observation-v1", "observation-v2"}, {"example-stream/11", "example-stream/10"}, {"example-stream/12", "example-stream/13"},
		{`"row":2`, `"row":3`}, {`"row":2`, `"row":"2"`}, {`"row":2`, `"row":1,"row":2`},
		{`"row":2`, `"Row":2`}, {`"row":2`, `"row":2,"extra":true`}, {`"row":2`, `"row":null`},
		{`"revision":"`, `"revision":"a`}, {testOpenShellEnrollment().Command, strings.Repeat("d", 64)}, {o.openShellBundle, strings.Repeat("B", 64)},
		{"all example", "some example"}, {"7219778a", "ffffffff"}, {"@sha256:", "@"},
		{`"row":2`, `"row":2.0`}, {`"row":2`, `"row":2e0`},
		{"1899999999", `"1899999999"`}, {"1900000899", "9223372036854775808"},
		{"1899999999", "1900000001"}, {"1900000899", "1900000900"}, {`"expires_at":1900000899,`, ""},
	} {
		bad := strings.Replace(raw, tc[0], tc[1], 1)
		if bad == raw {
			t.Fatalf("unused replacement %q", tc[0])
		}
		if err := os.WriteFile(o.openShellProof, []byte(bad), 0600); err != nil {
			t.Fatal(err)
		}
		if _, _, err := pickupAdmit(o, o); err == nil {
			t.Errorf("accepted %q -> %q", tc[0], tc[1])
		}
	}
	if err := os.WriteFile(o.openShellProof, []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	for _, sec := range []int64{1899999998, 1899999999, 1900000898, 1900000899} {
		dispatchClock = func() time.Time { return time.Unix(sec, 0) }
		if err := openShellPickupAdmit(o); (err == nil) != (sec >= 1899999999 && sec < 1900000899) {
			t.Errorf("at %d: %v", sec, err)
		}
	}
}

// regression: #8694
func TestOpenShellSource(t *testing.T) {
	o, raw := openShellFixture(t)
	e := testOpenShellEnrollment()
	changed := strings.Replace(testOpenShellProducer, "./example", "./other", 1)
	pickupWrite(t, o.root, openShellEnrollmentPath, "{}")
	pickupWrite(t, o.root, e.ProducerPath, changed)
	if err := openShellPickupAdmit(o); err != nil {
		t.Fatalf("read dirty enrollment or producer instead of main: %v", err)
	}
	other := o
	other.item = "example-stream/13"
	if openShellPickupAdmit(other) == nil {
		t.Fatal("accepted another item")
	}
	other = o
	other.brief = filepath.Join(t.TempDir(), o.brief)
	if openShellPickupAdmit(other) == nil {
		t.Fatal("accepted another root")
	}
	// Move origin/main to the changed row. The old observation must fail,
	// as must an observation relabelled with the new commit.
	f := gittest.Fixture{Dir: o.root}
	old, err := f.Git("rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	next := f.CommitFile(t, e.ProducerPath, changed, "different check")
	if _, err := f.Git("update-ref", "refs/remotes/origin/main", next); err != nil {
		t.Fatal(err)
	}
	if openShellPickupAdmit(o) == nil {
		t.Fatal("accepted stale revision")
	}
	if err := os.WriteFile(o.openShellProof, []byte(strings.Replace(raw, old, next, 1)), 0600); err != nil {
		t.Fatal(err)
	}
	if openShellPickupAdmit(o) == nil {
		t.Fatal("accepted changed Verify row at main")
	}
	if _, err := f.Git("update-ref", "refs/remotes/origin/main", old); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(o.openShellProof, []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	if err := openShellPickupAdmit(o); err != nil {
		t.Fatal(err)
	}
	pickupWrite(t, o.root, e.ConsumerPath, "changed consumer")
	if openShellPickupAdmit(o) == nil {
		t.Fatal("accepted changed consumer")
	}
}

// regression: #8694
func TestOpenShellEnrollment(t *testing.T) {
	e := testOpenShellEnrollment()
	o, raw := openShellFixture(t)
	proof, err := evaluation.DecodeOpenShellObservation([]byte(raw))
	if err != nil || !openShellMatchesEnrollment(e, proof) {
		t.Fatal("fixture mismatch")
	}
	wire, err := json.Marshal(e)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range [][2]string{
		{"enrollment-v1", "enrollment-v2"},
		{`"row":2`, `"row":0`}, {`"row":2`, `"row":1,"row":2`},
		{`"row":2`, `"Row":2`}, {`"row":2`, `"row":2,"extra":false`},
		{`"row":2`, `"row":null`}, {"example:project", "example:../project"},
		{e.ConsumerPath, e.ProducerPath}, {e.Output, ""}, {e.Command, "invalid"},
	} {
		bad := strings.Replace(string(wire), tc[0], tc[1], 1)
		if bad == string(wire) {
			t.Fatalf("unused replacement %q", tc[0])
		}
		candidate, err := evaluation.DecodeOpenShellEnrollment([]byte(bad))
		if err == nil && openShellMatchesEnrollment(candidate, proof) {
			t.Errorf("accepted enrollment %q -> %q", tc[0], tc[1])
		}
	}
	for _, bad := range []string{
		"docs/streams/example-stream/brief-12-producer.md",
		"docs/streams/other/brief-11-producer.md",
		"docs/streams/example-stream/../example-stream/brief-11-producer.md",
		"docs/streams/example-stream/brief-11-sub/name.md",
		"/" + e.ProducerPath, e.ProducerPath + ".txt",
	} {
		mismatch := e
		mismatch.ProducerPath = bad
		if openShellMatchesEnrollment(mismatch, proof) {
			t.Errorf("accepted path %q", bad)
		}
	}
	for _, bad := range []string{
		strings.Replace(testOpenShellProducer, "project:", "other:", 1),
		strings.Replace(testOpenShellProducer, "| 2 |", "| 3 |", 1),
		strings.Replace(testOpenShellProducer, "| 2 |", "|   |", 1),
		strings.Replace(testOpenShellProducer, "check +flow", "manual", 1),
		strings.Replace(testOpenShellProducer, "go test", "go  test", 1),
		testOpenShellProducer + testOpenShellRow + "\n",
	} {
		if openShellRow(e, bad) {
			t.Errorf("accepted wrong row in %q", bad)
		}
	}
	for _, bad := range []string{
		strings.Replace(testOpenShellConsumer, "project:", "other:", 1),
		strings.Replace(testOpenShellConsumer, "/11", "/13", 1),
		strings.Replace(testOpenShellConsumer, "]", ", example-stream/11]", 1),
		strings.Replace(testOpenShellConsumer, "]", ", 11]", 1),
	} {
		if openShellDependency(e, bad) {
			t.Errorf("accepted wrong consumer in %q", bad)
		}
	}
	// Matching the hash of a substituted result is insufficient.
	proof.Output = "different result"
	proof.Artifact = "157f542ef9856dee00aa16c1817efbe5ca7e801a93666d90a77228ec28cab575"
	forged, err := json.Marshal(proof)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(o.openShellProof, forged, 0600); err != nil {
		t.Fatal(err)
	}
	if err := openShellPickupAdmit(o); err == nil {
		t.Fatal("accepted unlisted result")
	}
}
