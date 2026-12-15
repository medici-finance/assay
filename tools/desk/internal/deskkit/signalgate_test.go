package deskkit

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const sgSource = "example-org/example-app#ci-main"

func sgFixture(name string) string {
	return filepath.Join("testdata", "signalgate", name+".yaml")
}

func sgDigestOf(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

// sgVariant writes good-signal.yaml with one edit to a temp file and returns its path.
func sgVariant(t *testing.T, old, new string) string {
	t.Helper()
	b, err := os.ReadFile(sgFixture("good-signal"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), old) {
		t.Fatalf("variant edit %q does not apply", old)
	}
	p := filepath.Join(t.TempDir(), "variant.yaml")
	if err := os.WriteFile(p, []byte(strings.Replace(string(b), old, new, 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func sgRun(class, trigger, ref, node, culprit string) SignalRun {
	return SignalRun{
		Class:        class,
		Origin:       SignalOrigin{Trigger: trigger, Ref: ref},
		Node:         node,
		CulpritClass: culprit,
		Liveness:     SignalLiveness{Source: sgSource, State: "live"},
	}
}

func sgGate(t *testing.T, path string, r SignalRun) SignalVerdict {
	t.Helper()
	return SignalGate(path, sgDigestOf(t, path), r)
}

func sgExpect(t *testing.T, label string, v SignalVerdict, verdict, reason string) {
	t.Helper()
	if v.Verdict != verdict || v.Reason != reason {
		t.Errorf("%s: got %s/%s (%s), want %s/%s", label, v.Verdict, v.Reason, v.Detail, verdict, reason)
	}
}

// regression: #5147 — a run whose origin its class does not admit is refused.
func TestSignalGateAdmission(t *testing.T) {
	good := sgFixture("good-signal")
	cases := []struct {
		label, class, trigger, ref, verdict, reason string
	}{
		{"schedule admits", "example-alert", "schedule", "", SignalAdmit, ""},
		{"push to main admits", "example-gate-red", "push", "refs/heads/main", SignalAdmit, ""},
		{"pull_request", "example-gate-red", "pull_request", "refs/heads/main", SignalRefuse, SignalReasonAdmissionTrigger},
		{"push not admitted by class", "example-alert", "push", "refs/heads/main", SignalRefuse, SignalReasonAdmissionTrigger},
		{"empty trigger", "example-alert", "", "", SignalRefuse, SignalReasonAdmissionTrigger},
		{"push to a feature branch", "example-gate-red", "push", "refs/heads/feature", SignalRefuse, SignalReasonAdmissionRef},
		{"bare main", "example-gate-red", "push", "main", SignalRefuse, SignalReasonAdmissionRef},
		{"tag named main", "example-gate-red", "push", "refs/tags/main", SignalRefuse, SignalReasonAdmissionRef},
		{"empty push ref", "example-gate-red", "push", "", SignalRefuse, SignalReasonAdmissionRef},
		{"undeclared class", "example-outage", "schedule", "", SignalRefuse, SignalReasonClassUnknown},
	}
	for _, c := range cases {
		v := sgGate(t, good, sgRun(c.class, c.trigger, c.ref, "judge", ""))
		sgExpect(t, c.label, v, c.verdict, c.reason)
	}

	// A declared class the signal input does not list is refused like an undeclared one.
	unlisted := sgVariant(t, "classes: [example-alert, example-gate-red]", "classes: [example-gate-red]")
	sgExpect(t, "unlisted class", sgGate(t, unlisted, sgRun("example-alert", "schedule", "", "judge", "")), SignalRefuse, SignalReasonClassUnknown)
	sgExpect(t, "listed class beside it", sgGate(t, unlisted, sgRun("example-gate-red", "schedule", "", "judge", "")), SignalAdmit, "")
}

// regression: #5147 — the gate refuses each lint-refused pattern with no lint run.
func TestSignalGateLintBypassed(t *testing.T) {
	cases := []struct {
		fixture string
		run     SignalRun
		reason  string
	}{
		// The pattern itself lists pull_request; only the compiled floor refuses the run.
		{"lint-bad-pull-request", sgRun("example-alert", "pull_request", "", "judge", ""), SignalReasonAdmissionFloor},
		{"lint-bad-branch-ref", sgRun("example-gate-red", "push", "refs/heads/feature", "judge", ""), SignalReasonAdmissionFloor},
		{"lint-bad-no-admission", sgRun("example-alert", "schedule", "", "judge", ""), SignalReasonAdmissionMissing},
		{"lint-bad-two-inputs", sgRun("example-alert", "schedule", "", "judge", ""), SignalReasonPatternInvalid},
		{"lint-bad-exit-unknown", sgRun("example-gate-red", "schedule", "", "judge", ""), SignalReasonPatternInvalid},
	}
	for _, c := range cases {
		sgExpect(t, c.fixture, sgGate(t, sgFixture(c.fixture), c.run), SignalRefuse, c.reason)
	}
}

// regression: #5147 — a node off its class's route is refused.
func TestSignalGateRoute(t *testing.T) {
	good := sgFixture("good-signal")
	cases := []struct {
		label, class, node, culprit, verdict, reason string
	}{
		{"alert at intake", "example-alert", "intake", "", SignalAdmit, ""},
		{"alert at contain", "example-alert", "contain", "", SignalAdmit, ""},
		{"alert at judge", "example-alert", "judge", "", SignalAdmit, ""},
		{"alert at propose", "example-alert", "propose", "", SignalRefuse, SignalReasonRouteOff},
		{"alert at root-cause", "example-alert", "root-cause", "", SignalRefuse, SignalReasonRouteOff},
		{"alert at review", "example-alert", "review", "", SignalRefuse, SignalReasonRouteOff},
		{"gate-red judgement at root-cause", "example-gate-red", "root-cause", "", SignalRefuse, SignalReasonRouteOff},
		{"gate-red mechanical at root-cause", "example-gate-red", "root-cause", "mechanical", SignalAdmit, ""},
		{"gate-red mechanical past its exit", "example-gate-red", "review", "mechanical", SignalAdmit, ""},
		{"gate-red mechanical at judge", "example-gate-red", "judge", "mechanical", SignalRefuse, SignalReasonRouteOff},
		{"undeclared node", "example-alert", "elsewhere", "", SignalRefuse, SignalReasonRouteOff},
		{"empty node", "example-alert", "", "", SignalRefuse, SignalReasonRouteOff},
	}
	for _, c := range cases {
		v := sgGate(t, good, sgRun(c.class, "schedule", "", c.node, c.culprit))
		sgExpect(t, c.label, v, c.verdict, c.reason)
	}

	// A cycle in edges terminates and does not widen the route.
	cyclic := sgVariant(t, "  - {from: contain, to: judge}\n", "  - {from: contain, to: judge}\n  - {from: judge, to: judge}\n  - {from: propose, to: root-cause}\n  - {from: review, to: propose}\n")
	sgExpect(t, "cycle off route", sgGate(t, cyclic, sgRun("example-alert", "schedule", "", "propose", "")), SignalRefuse, SignalReasonRouteOff)
	sgExpect(t, "cycle on route", sgGate(t, cyclic, sgRun("example-gate-red", "schedule", "", "review", "mechanical")), SignalAdmit, "")

	// An edge to an undeclared node does not put that node on the route.
	ghost := sgVariant(t, "  - {from: contain, to: judge}\n", "  - {from: contain, to: judge}\n  - {from: judge, to: ghost}\n")
	sgExpect(t, "undeclared node past the exit", sgGate(t, ghost, sgRun("example-alert", "schedule", "", "ghost", "")), SignalRefuse, SignalReasonRouteOff)
}

// regression: #5147 — only the exact culprit class `mechanical` reaches mechanical-exit.
func TestSignalGateExitSelect(t *testing.T) {
	good := sgFixture("good-signal")
	for _, culprit := range []string{"", "judgement", "Mechanical", "mechanical ", "mech", "unknown"} {
		at := sgGate(t, good, sgRun("example-gate-red", "schedule", "", "propose", culprit))
		sgExpect(t, "culprit "+culprit+" at propose", at, SignalRefuse, SignalReasonRouteOff)
		v := sgGate(t, good, sgRun("example-gate-red", "schedule", "", "judge", culprit))
		sgExpect(t, "culprit "+culprit+" at judge", v, SignalAdmit, "")
		if v.Exit != "judge" {
			t.Errorf("culprit %q selected exit %q, want judge", culprit, v.Exit)
		}
	}
	v := sgGate(t, good, sgRun("example-gate-red", "schedule", "", "propose", "mechanical"))
	sgExpect(t, "mechanical at propose", v, SignalAdmit, "")
	if v.Exit != "propose" {
		t.Errorf("mechanical selected exit %q, want propose", v.Exit)
	}
	// A class naming one exit uses it whatever the culprit class.
	v = sgGate(t, good, sgRun("example-alert", "schedule", "", "judge", "mechanical"))
	sgExpect(t, "single exit", v, SignalAdmit, "")
	if v.Exit != "judge" {
		t.Errorf("single-exit class selected %q, want judge", v.Exit)
	}
}

// regression: #5147 — a dead or unchecked source holds.
func TestSignalGateLiveness(t *testing.T) {
	good := sgFixture("good-signal")
	cases := []struct {
		label    string
		liveness SignalLiveness
		verdict  string
		reason   string
	}{
		{"live", SignalLiveness{Source: sgSource, State: "live"}, SignalAdmit, ""},
		{"dead", SignalLiveness{Source: sgSource, State: "dead"}, SignalHold, SignalReasonLivenessDead},
		{"absent", SignalLiveness{}, SignalHold, SignalReasonLivenessUnchecked},
		{"state only", SignalLiveness{State: "live"}, SignalHold, SignalReasonLivenessUnchecked},
		{"unknown state", SignalLiveness{Source: sgSource, State: "stale"}, SignalHold, SignalReasonLivenessUnchecked},
		{"Live capitalised", SignalLiveness{Source: sgSource, State: "Live"}, SignalHold, SignalReasonLivenessUnchecked},
		{"live other source", SignalLiveness{Source: "example-org/other#ci-main", State: "live"}, SignalHold, SignalReasonLivenessUnchecked},
		{"dead other source", SignalLiveness{Source: "example-org/other#ci-main", State: "dead"}, SignalHold, SignalReasonLivenessUnchecked},
	}
	for _, c := range cases {
		r := sgRun("example-alert", "schedule", "", "judge", "")
		r.Liveness = c.liveness
		sgExpect(t, c.label, sgGate(t, good, r), c.verdict, c.reason)
	}
}

// regression: #5147 — a refusal beats a hold.
func TestSignalGateOrder(t *testing.T) {
	good := sgFixture("good-signal")
	dead := func(r SignalRun) SignalRun { r.Liveness.State = "dead"; return r }
	sgExpect(t, "inadmissible trigger, dead source", sgGate(t, good, dead(sgRun("example-alert", "pull_request", "", "judge", ""))), SignalRefuse, SignalReasonAdmissionTrigger)
	sgExpect(t, "inadmissible ref, dead source", sgGate(t, good, dead(sgRun("example-gate-red", "push", "main", "judge", ""))), SignalRefuse, SignalReasonAdmissionRef)
	sgExpect(t, "undeclared class, dead source", sgGate(t, good, dead(sgRun("example-outage", "schedule", "", "judge", ""))), SignalRefuse, SignalReasonClassUnknown)
	sgExpect(t, "off route, dead source", sgGate(t, good, dead(sgRun("example-alert", "schedule", "", "propose", ""))), SignalRefuse, SignalReasonRouteOff)
	unchecked := sgRun("example-alert", "schedule", "", "propose", "")
	unchecked.Liveness = SignalLiveness{}
	sgExpect(t, "off route, unchecked source", sgGate(t, good, unchecked), SignalRefuse, SignalReasonRouteOff)
	// Admission is decided before the route.
	sgExpect(t, "inadmissible and off route", sgGate(t, good, sgRun("example-alert", "push", "refs/heads/main", "propose", "")), SignalRefuse, SignalReasonAdmissionTrigger)
	// A load refusal is decided before everything else.
	sgExpect(t, "invalid pattern, dead source", sgGate(t, sgFixture("empty-source"), dead(sgRun("example-alert", "pull_request", "", "propose", ""))), SignalRefuse, SignalReasonPatternInvalid)
}

// regression: #5147 — a run reads only the revision its caller expected.
func TestSignalGatePatternPin(t *testing.T) {
	good := sgFixture("good-signal")
	digest := sgDigestOf(t, good)
	r := sgRun("example-alert", "schedule", "", "judge", "")
	missing := filepath.Join(t.TempDir(), "missing.yaml")

	sgExpect(t, "absent digest", SignalGate(good, "", r), SignalRefuse, SignalReasonPatternRevision)
	sgExpect(t, "absent digest, missing file", SignalGate(missing, "", r), SignalRefuse, SignalReasonPatternRevision)
	sgExpect(t, "upper-case digest", SignalGate(good, strings.ToUpper(digest), r), SignalRefuse, SignalReasonPatternRevision)
	sgExpect(t, "short digest", SignalGate(good, digest[:63], r), SignalRefuse, SignalReasonPatternRevision)
	sgExpect(t, "non-hex digest", SignalGate(good, "z"+digest[1:], r), SignalRefuse, SignalReasonPatternRevision)
	other := strings.Repeat("0", 64)
	sgExpect(t, "differing digest", SignalGate(good, other, r), SignalRefuse, SignalReasonPatternRevision)
	sgExpect(t, "missing file, well-formed digest", SignalGate(missing, digest, r), SignalHold, SignalReasonPatternUnreadable)
	v := SignalGate(good, digest, r)
	sgExpect(t, "right digest", v, SignalAdmit, "")
	if v.Digest != digest || v.Pattern != "signal-example" || v.Version != 1 {
		t.Errorf("record = %+v, want pattern signal-example, version 1, digest %s", v, digest)
	}
	if _, err := LoadSignalPattern(good, other); ExitCodeOf(err) != ExitRefused {
		t.Errorf("LoadSignalPattern on a differing digest: exit %d, want %d", ExitCodeOf(err), ExitRefused)
	}

	// The same expected digest across two calls: a rewrite between them is refused.
	b, err := os.ReadFile(good)
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "pinned.yaml")
	if err := os.WriteFile(p, b, 0o600); err != nil {
		t.Fatal(err)
	}
	pin := sgDigestOf(t, p)
	offRoute := sgRun("example-alert", "schedule", "", "propose", "")
	sgExpect(t, "first call, off route", SignalGate(p, pin, offRoute), SignalRefuse, SignalReasonRouteOff)
	sgExpect(t, "first call, on route", SignalGate(p, pin, r), SignalAdmit, "")
	rewritten := strings.Replace(string(b), "  - {from: contain, to: judge}\n", "  - {from: contain, to: judge}\n  - {from: judge, to: propose}\n", 1)
	if err := os.WriteFile(p, []byte(rewritten), 0o600); err != nil {
		t.Fatal(err)
	}
	sgExpect(t, "second call after rewrite", SignalGate(p, pin, offRoute), SignalRefuse, SignalReasonPatternRevision)
	sgExpect(t, "second call, on route", SignalGate(p, pin, r), SignalRefuse, SignalReasonPatternRevision)
}

// regression: #5147 — the shapes the lint does not refuse, or reads differently, fail closed.
func TestSignalGateUnlintedEdges(t *testing.T) {
	sgExpect(t, "no-effects-no-admission", sgGate(t, sgFixture("no-effects-no-admission"), sgRun("example-alert", "schedule", "", "judge", "")), SignalRefuse, SignalReasonAdmissionMissing)
	for _, f := range []string{
		"half-pair", "empty-source", "duplicate-key", "two-documents", "unknown-class-key",
		"merge-key-class", "merge-key-node", "merge-key-aliased-edge", "merge-key-unread",
	} {
		v := sgGate(t, sgFixture(f), sgRun("example-alert", "schedule", "", "judge", ""))
		sgExpect(t, f, v, SignalRefuse, SignalReasonPatternInvalid)
	}
	// The closed lists cover admission and the signal input too, and a trailing empty document counts.
	for label, edit := range map[string][2]string{
		"unknown admission key":  {"admission: {triggers: [schedule]}", "admission: {triggers: [schedule], branches: [main]}"},
		"unknown input key":      {"classes: [example-alert, example-gate-red]}", "classes: [example-alert, example-gate-red], probe: none}"},
		"trailing empty doc":     {"join: review\n", "join: review\n---\n"},
		"other schema":           {"schema: workflow-pattern-v1", "schema: workflow-pattern-v2"},
		"duplicate class id":     {"  - id: example-gate-red\n", "  - id: example-alert\n    exit: judge\n    admission: {triggers: [schedule]}\n  - id: example-gate-red\n"},
		"duplicate node id":      {"  - id: judge\n", "  - id: contain\n    kind: check\n  - id: judge\n"},
		"no exit":                {"    exit: judge\n", ""},
		"mechanical half only":   {"    mechanical-exit: propose\n", ""},
		"exit beside mechanical": {"    judgement-exit: judge\n", "    exit: judge\n"},
		"exit beside judgement":  {"    mechanical-exit: propose\n", "    exit: judge\n"},
		"exit beside both":       {"    judgement-exit: judge\n", "    judgement-exit: judge\n    exit: judge\n"},
		"exit names no node":     {"    judgement-exit: judge\n", "    judgement-exit: nowhere\n"},
		"no signal input":        {"      - signal: {source: \"example-org/example-app#ci-main\", liveness-check: \"the source reported within the last hour\", classes: [example-alert, example-gate-red]}\n", "      - {artifact: trigger}\n"},
		"blank source":           {"source: \"example-org/example-app#ci-main\"", "source: \"  \""},
	} {
		sgExpect(t, label, sgGate(t, sgVariant(t, edit[0], edit[1]), sgRun("example-alert", "schedule", "", "judge", "")), SignalRefuse, SignalReasonPatternInvalid)
	}
	for label, edit := range map[string][2]string{
		"two push refs": {"push-refs: [refs/heads/main]", "push-refs: [refs/heads/main, refs/heads/release]"},
		"push, no refs": {"admission: {triggers: [schedule, push], push-refs: [refs/heads/main]}", "admission: {triggers: [schedule, push]}"},
		"workflow_run":  {"admission: {triggers: [schedule]}", "admission: {triggers: [workflow_run]}"},
		"bare main ref": {"push-refs: [refs/heads/main]", "push-refs: [main]"},
	} {
		sgExpect(t, label, sgGate(t, sgVariant(t, edit[0], edit[1]), sgRun("example-alert", "schedule", "", "judge", "")), SignalRefuse, SignalReasonAdmissionFloor)
	}
	// A duplicate under a key the gate does not read is not refused (the documented limit).
	sgExpect(t, "duplicate under an unread key", sgGate(t, sgVariant(t, "join: review\n", "join: review\nx-unread: {a: 1, a: 2}\n"), sgRun("example-alert", "schedule", "", "judge", "")), SignalAdmit, "")
	// A file over the size bound is refused.
	big := filepath.Join(t.TempDir(), "big.yaml")
	b, _ := os.ReadFile(sgFixture("good-signal"))
	b = append(b, []byte("# "+strings.Repeat("x", admissionMaxPatternLen)+"\n")...)
	if err := os.WriteFile(big, b, 0o600); err != nil {
		t.Fatal(err)
	}
	sgExpect(t, "over the size bound", sgGate(t, big, sgRun("example-alert", "schedule", "", "judge", "")), SignalRefuse, SignalReasonPatternInvalid)
}
