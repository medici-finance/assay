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
	"github.com/medici-finance/assay/tools/desk/internal/cli"
)

// Copy the enrolled briefs into a disposable repository. The test exercises
// an actual remote-tracking ref without needing a network or the user's Git state.
func openShellFixture(t *testing.T) (dispatchOpts, string) {
	t.Helper()
	f := gittest.NewFixture(t)
	for _, path := range []string{openShellProducer, openShellConsumer} {
		b, err := os.ReadFile(filepath.Join("../../../..", path))
		if err != nil {
			t.Fatal(err)
		}
		pickupWrite(t, f.Dir, path, string(b))
	}
	for _, args := range [][]string{{"add", "docs"}, {"commit", "-qm", "enrolled briefs"}, {"update-ref", "refs/remotes/origin/main", "HEAD"}} {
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
	o := dispatchOpts{kit: "worker", item: "forge-neutral/54", root: f.Dir, brief: openShellConsumer,
		openShellProof: filepath.Join(t.TempDir(), "proof.json"), openShellBundle: strings.Repeat("b", 64)}
	raw, err := json.Marshal(map[string]any{
		"schema": "assay-openshell-observation-v1", "revision": revision,
		"producer": "forge-neutral/53", "row": 4, "consumer": "forge-neutral/54",
		"command_sha256": openShellCommand, "bundle_sha256": o.openShellBundle,
		"image":  "example.invalid/verify:v1@sha256:" + strings.Repeat("a", 64),
		"output": openShellSummary, "artifact_sha256": "4e17e8b2ebc1b813dc786f54319d9d361e05cfa87e37ce395ea2c29efa872344",
		"observed_at": 1899999999, "expires_at": 1900000899,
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
	args := []string{"assay--forge-neutral--54", "--root", o.root, "--brief", o.brief}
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
	calls := useReceiptEligibility(t, `[{"id":"forge-neutral/54","handoffs":[{"producer":"forge-neutral/53","consumer":"forge-neutral/54","hold":"receipt-stale"}]}]`, nil)
	if _, _, err := pickupAdmit(o, o); err == nil || !strings.Contains(err.Error(), "receipt-stale") || *calls != 1 {
		t.Fatalf("receipt gate calls %d: %v", *calls, err)
	}
}

// regression: #8694
func TestOpenShellProof(t *testing.T) {
	o, raw := openShellFixture(t)
	for _, tc := range [][2]string{
		{"}", "} {}"}, {"observation-v1", "observation-v2"}, {"forge-neutral/53", "forge-neutral/52"}, {"forge-neutral/54", "forge-neutral/55"},
		{`"row":4`, `"row":3`}, {`"row":4`, `"row":"4"`}, {`"row":4`, `"row":1,"row":4`},
		{`"row":4`, `"Row":4`}, {`"row":4`, `"row":4,"extra":true`}, {`"row":4`, `"row":null`},
		{`"revision":"`, `"revision":"a`}, {openShellCommand, strings.Repeat("d", 64)}, {o.openShellBundle, strings.Repeat("B", 64)},
		{"11 coordinator", "10 coordinator"}, {"4e17e8b2", "ffffffff"}, {"@sha256:", "@"},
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
	producer, err := os.ReadFile(filepath.Join(o.root, openShellProducer))
	if err != nil {
		t.Fatal(err)
	}
	changed := strings.Replace(string(producer), "^TestRefreshSourceReceiptFlow$", "^TestOther$", 1)
	if openShellRow(changed) {
		t.Fatal("changed command accepted")
	}
	for _, line := range strings.Split(string(producer), "\n") {
		if strings.HasPrefix(line, "| 4 | check +flow +mutation |") && openShellRow(strings.Replace(string(producer), line, line+"\n"+line, 1)) {
			t.Fatal("ambiguous Verify row accepted")
		}
	}
	pickupWrite(t, o.root, openShellProducer, changed)
	if err := openShellPickupAdmit(o); err != nil {
		t.Fatalf("read dirty producer instead of main: %v", err)
	}
	other := o
	other.item = "forge-neutral/55"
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
	next := f.CommitFile(t, openShellProducer, changed, "different check")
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
	pickupWrite(t, o.root, openShellConsumer, "changed consumer")
	if openShellPickupAdmit(o) == nil {
		t.Fatal("accepted changed consumer")
	}
}
