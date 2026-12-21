package main

import (
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/verifyqueue"
)

// The board's sign-off routing and the close gate share one witness
// predicate (closeWitnessGaps, witnessgate.go). A human-gated or irreversible
// PASS that the close gate would refuse is Evidence work for the verify desk,
// never a driver sign-off ask; with every witness present it still goes to the
// driver.

// regression: #9453
func TestCloseGapsRouteEvidence(t *testing.T) {
	_, rows := flowQueueRows(t, flowQueueRoot)
	by := map[string]flowQueueRow{}
	for _, r := range rows {
		by[r.Brief] = r
	}
	for _, c := range []struct{ brief, path string }{
		{"flowq/11", "docs/streams/flowq/brief-11-human-gate-unwitnessed.md"},
		{"flowq/12", "docs/streams/flowq/brief-12-irreversible-no-base.md"},
	} {
		r := by[c.brief]
		if r.QueueClass != queueClassEvidence || r.QueueOwner != ownerVerifyDesk {
			t.Errorf("%s: class/owner = %q/%q, want %q/%q", c.brief, r.QueueClass, r.QueueOwner, queueClassEvidence, ownerVerifyDesk)
		}
		for _, want := range []string{"statusgen verifyrun --fail-first --brief " + c.path, "#1"} {
			if !strings.Contains(r.QueueNextAct, want) {
				t.Errorf("%s: next act %q does not name %q", c.brief, r.QueueNextAct, want)
			}
		}
	}
	// Witnesses present (flowq/01: execution witness; flowq/10: plus a red
	// Base cell on its risk-bearing row): still the driver's sign-off.
	for _, b := range []string{"flowq/01", "flowq/10"} {
		if r := by[b]; r.QueueClass != queueClassHuman || r.QueueOwner != ownerDriver {
			t.Errorf("%s: class/owner = %q/%q, want %q/%q", b, r.QueueClass, r.QueueOwner, queueClassHuman, ownerDriver)
		}
	}
}

// regression: #9453
func TestCloseGapsMatchLint(t *testing.T) {
	withBase(t, true)
	withAncestry(t, func(string, string, string) (bool, string) { return true, "" })
	red := failFirstCell("bbbbbbbbbbbb", baseRed, 1, "aaaaaaaaaaaa")
	verify := "| # | Command | Expect |\n|---|---------|--------|\n" +
		"| 1 | `grep -q new flag.txt` | exit 0 (live check) |\n" +
		"| 2 | `test -f flag.txt` | exit 0 |\n"
	one := func(base string) string {
		return witnessTable([]witness{{ID: "1", Command: "grep -q new flag.txt", State: statePass, Exit: 0,
			OutHash: "0123456789ab", Date: "2026-10-08", Runner: "human:fixture", Tree: "aaaaaaaaaaaa", Base: base}})
	}
	cases := []struct {
		name, risk, evidence string
		want                 []string
	}{
		{"no witness at all", "no", "**VERIFY: PASS**", []string{"1", "2"}},
		{"witnessed, no Base", "no", ffTable("", ""), []string{"1"}},
		{"witnessed, red Base", "no", ffTable(red, ""), nil},
		{"brief-wide risk", "yes", ffTable(red, ""), []string{"2"}},
		{"row 2 unwitnessed", "no", one(red), []string{"2"}},
	}
	rowRe := regexp.MustCompile(`row\(s\) ((?:#\d+(?:, )?)+)|row #(\d+) (?:has no fail-first|: its latest witness records)`)
	for _, c := range cases {
		root := t.TempDir()
		streams := ffStreamBrief(t, root, ffBriefRaw(c.risk, verify, c.evidence))
		art, ok := loadBriefArtifacts(streams[0], "01")
		if !ok {
			t.Fatalf("%s: brief not found", c.name)
		}
		plan, refusal := protectedAcceptance(art.Verify, art.Evidence, art.Path)
		if refusal != "" {
			t.Fatalf("%s: %s", c.name, refusal)
		}
		// The close gate's own findings for this brief, as it closes.
		lint, _ := failFirstClosureChecks(root, "ff/brief-01", "verified", art, plan)
		absent, _ := witnessAbsenceGateChecks(root, streams)
		lint = append(lint, absent...)
		set := map[string]bool{}
		for _, p := range lint {
			for _, m := range rowRe.FindAllStringSubmatch(p, -1) {
				for _, id := range strings.Split(m[1]+m[2], ",") {
					if id = strings.TrimPrefix(strings.TrimSpace(id), "#"); id != "" {
						set[id] = true
					}
				}
			}
		}
		var fromLint []string
		for id := range set {
			fromLint = append(fromLint, id)
		}
		sort.Strings(fromLint)
		got := closeWitnessGaps(art)
		if strings.Join(got, ",") != strings.Join(c.want, ",") || strings.Join(fromLint, ",") != strings.Join(c.want, ",") {
			t.Errorf("%s: planner gaps %v, close-gate rows %v, want %v", c.name, got, fromLint, c.want)
		}
	}
}

// Row 0 routes a close-gap brief to the witness run over nothing recorded or a
// human-action hold (the sign-off wait), and over nothing else: a hold of any
// other kind, or a fail, keeps the driver's held sign-off act.

// regression: #9453
func TestRowZeroBlockerKinds(t *testing.T) {
	rows := awaitRowsOf(bucketVerifySection("check:ci|`go test ./...`|exit 0"))
	pass := awaitEvidence{Text: settledCI + "\n### Re-verify 2026-10-02\n\n**VERIFY: PASS**\n"}
	const after = "2026-10-05T08:00:00Z"
	for _, b := range []awaitBrief{
		{Status: "implemented", Gate: "human", CloseGaps: []string{"1"}, BriefPath: "b.md"},
		{Status: "implemented", Gate: "model", Irreversible: true, CloseGaps: []string{"1"}, BriefPath: "b.md"},
	} {
		cases := []struct {
			name string
			rec  *awaitOutcome
			want awaitingBucket
		}{
			{"none recorded", nil, bucketDeskActionable},
			{"human-action hold", &awaitOutcome{Outcome: "blocked", BlockerKind: "human-action", BlockerRef: "#41", TS: after}, bucketDeskActionable},
			{"environment hold", &awaitOutcome{Outcome: "blocked", BlockerKind: "environment", BlockerRef: "#41", TS: after}, bucketHumanGate},
			{"implementation hold", &awaitOutcome{Outcome: "needs-context", BlockerKind: "implementation", BlockerRef: "#41", TS: after}, bucketHumanGate},
			{"unnamed hold", &awaitOutcome{Outcome: "blocked", TS: after}, bucketHumanGate},
			{"human-action fail", &awaitOutcome{Outcome: "verify-fail", BlockerKind: "human-action", BlockerRef: "#41", TS: after}, bucketHumanGate},
		}
		for _, c := range cases {
			got, owner, next := bucketAwaiting(b, rows, pass, awaitOutcomes{Latest: c.rec})
			if got != c.want {
				t.Errorf("gate %s irreversible %v, %s: bucket %v owner %q (%s), want %v", b.Gate, b.Irreversible, c.name, got, owner, next, c.want)
			}
			if run := strings.HasPrefix(next, nextActCloseWitnessPrefix); run != (c.want == bucketDeskActionable) {
				t.Errorf("gate %s, %s: next act %q, witness run named = %v", b.Gate, c.name, next, run)
			}
		}
	}
}

// regression: #9453
// TestRowZeroExclusions: row 0 applies the dispatch exclusions. A close-gap
// PASS that an offline run cannot witness (each of row 4's environment
// markers, an in-flight table repair, an online verify lane) keeps row 1's
// driver route; with no marker it is verify-desk work.
func TestRowZeroExclusions(t *testing.T) {
	const ci = "check:ci|`go test ./...`|exit 0"
	pass := "\n### Re-verify 2026-10-02\n\n**VERIFY: PASS**\n"
	cases := []struct {
		name  string
		brief awaitBrief
		rows  []string
		ev    string
		want  awaitingBucket
	}{
		{"no marker", awaitBrief{}, []string{ci}, settledCI, bucketDeskActionable},
		{"cluster row", awaitBrief{}, []string{ci, "check:cluster|`kubectl exec p -- probe.sh`|exit 0"}, settledCI, bucketHumanGate},
		{"cluster-pending row", awaitBrief{}, []string{ci, "check|`probe.sh`|exit 0"},
			settledCI + "| 2 | `probe.sh` | — | cluster-row (pod-runner-pending, probe=probe.sh) | 2026-10-01 | verifier-model |\n", bucketHumanGate},
		{"billed probe row", awaitBrief{}, []string{ci, "check|`./probe.sh` (billed, needs the API key)|200"}, settledCI, bucketHumanGate},
		{"could-not-check row", awaitBrief{}, []string{ci, "check|`probe-live.sh --env staging`|exit 0"},
			settledCI + "| 2 | `probe-live.sh` | — | could-not-check: needs `$STAGING_TOKEN` offline | 2026-10-01 | verifier-model |\n", bucketHumanGate},
		{"blocked-by env", awaitBrief{BlockedBy: "env"}, []string{ci}, settledCI, bucketHumanGate},
		{"in-repair", awaitBrief{InRepair: "table-repair-7"}, []string{ci}, settledCI, bucketHumanGate},
		{"online verify-lane", awaitBrief{VerifyLane: "online"}, []string{ci}, settledCI, bucketHumanGate},
	}
	for _, shape := range []awaitBrief{{Gate: "human"}, {Gate: "model", Irreversible: true}} {
		for _, c := range cases {
			b := c.brief
			b.Status, b.Gate, b.Irreversible = "implemented", shape.Gate, shape.Irreversible
			b.CloseGaps, b.BriefPath = []string{"1"}, "b.md"
			got, owner, next := bucketAwaiting(b, awaitRowsOf(bucketVerifySection(c.rows...)), awaitEvidence{Text: c.ev + pass}, awaitOutcomes{})
			if got != c.want {
				t.Errorf("gate %s irreversible %v, %s: bucket %v owner %q (%s), want %v", b.Gate, b.Irreversible, c.name, got, owner, next, c.want)
			}
			if run := strings.HasPrefix(next, nextActCloseWitnessPrefix); run != (c.want == bucketDeskActionable) {
				t.Errorf("gate %s, %s: next act %q, witness run named = %v", b.Gate, c.name, next, run)
			}
		}
	}
}

// regression: #9453
// TestRowZeroReadsExclusions: awaitInputs carries the brief's own
// `in-repair:` and `verify-lane:` values to the bucketing.
func TestRowZeroReadsExclusions(t *testing.T) {
	s, br, _ := segFixture(t, segFixtureOpts{
		gate:     "human",
		extra:    "in-repair: table-repair-7\nverify-lane: online\n",
		evidence: "Nothing run yet.",
	})
	b, _, _, _ := awaitInputs(s, br)
	if b.InRepair != "table-repair-7" || b.VerifyLane != "online" {
		t.Errorf("awaitInputs in-repair %q verify-lane %q, want table-repair-7 / online", b.InRepair, b.VerifyLane)
	}
}

// regression: #9453
// TestRowZeroWholeTable: row 0's act re-runs every Verify row, so an
// environment-bound row excludes the brief even once it has been run.
func TestRowZeroWholeTable(t *testing.T) {
	const ci = "check:ci|`go test ./...`|exit 0"
	pass := "\n### Re-verify 2026-10-02\n\n**VERIFY: PASS**\n"
	ranProbe := "| 2 | `./probe.sh` | 0 | ok | 2026-10-01 | verifier-model |\n"
	cases := []struct {
		name  string
		shape awaitBrief
		gaps  []string
		rows  []string
		ev    string
		want  awaitingBucket
	}{
		{"run billed row, other row gap", awaitBrief{Gate: "human"}, []string{"1"},
			[]string{ci, "check|`./probe.sh` (billed, needs the API key)|200"}, settledCI + ranProbe, bucketHumanGate},
		{"run billed row, no base cells", awaitBrief{Gate: "model", Irreversible: true}, []string{"1", "2"},
			[]string{ci, "check|`./probe.sh` (billed, needs the API key)|200"}, settledCI + ranProbe, bucketHumanGate},
		{"run cluster row, no base cells", awaitBrief{Gate: "model", Irreversible: true}, []string{"1", "2"},
			[]string{ci, "check:cluster|`./probe.sh`|exit 0"}, settledCI + ranProbe, bucketHumanGate},
		{"run plain row, no base cells", awaitBrief{Gate: "model", Irreversible: true}, []string{"1", "2"},
			[]string{ci, "check|`./probe.sh`|exit 0"}, settledCI + ranProbe, bucketDeskActionable},
	}
	for _, c := range cases {
		b := c.shape
		b.Status, b.CloseGaps, b.BriefPath = "implemented", c.gaps, "b.md"
		got, owner, next := bucketAwaiting(b, awaitRowsOf(bucketVerifySection(c.rows...)), awaitEvidence{Text: c.ev + pass}, awaitOutcomes{})
		if got != c.want {
			t.Errorf("%s: bucket %v owner %q (%s), want %v", c.name, got, owner, next, c.want)
		}
	}
}

// regression: #9453
// TestRowZeroUnreadableFM: frontmatter the shared reader refuses reads as in
// repair, so row 0 never routes a brief whose exclusions it cannot read: a
// close-gap PASS with such frontmatter stays with the driver.
func TestRowZeroUnreadableFM(t *testing.T) {
	const body = "**VERIFY: PASS**\n\n## Verify\n\n| # | Class | Command | Expect |\n|---|---|---|---|\n| 1 | check:ci | `go test ./...` | exit 0 |\n"
	for _, c := range []struct{ name, extra string }{
		{"readable", ""},
		{"top-level risk key", "irreversible: no\n"},
		{"decorated policy key", "Gate_: human\n"},
		{"list in-repair", "in-repair: [a, b]\n"},
		{"map verify-lane", "verify-lane: {lane: online}\n"},
	} {
		s, br, _ := segFixture(t, segFixtureOpts{gate: "human", extra: c.extra, evidence: body})
		b, _, _, _ := awaitInputs(s, br)
		if len(b.CloseGaps) == 0 {
			t.Fatalf("%s: fixture has no close gap; the test proves nothing", c.name)
		}
		want := bucketHumanGate
		if c.extra == "" {
			want = bucketDeskActionable
		} else if !verifyqueue.InRepair(b.InRepair) {
			t.Errorf("%s: in-repair %q, want an in-repair value", c.name, b.InRepair)
		}
		if got := placeAwaiting(s, br); got.bucket != want {
			t.Errorf("%s: bucket %v, want %v", c.name, got.bucket, want)
		}
	}
}
