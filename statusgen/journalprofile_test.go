package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Synthetic transport only. No live service, credentials or authority calls.
func journalTransport(t *testing.T) (bracketReceipt, []witness) {
	t.Helper()
	table, p, check := journalFixture(t)
	descriptor := journalRecordPrefix + p.Revisions["1"] + " approval=https://github.com/medici-finance/assay/issues/9588#issuecomment-1"
	a := &receiptAcceptance{Source: fixtureSource, SourceRecord: descriptor, DescriptorSHA: acceptanceSHA([]byte(descriptor)),
		VerifySHA: journalEffectiveSHA, SourceVerifySHA: journalSourceSHA, Original: p.Original, Changes: p.Changes, Delivery: p.Delivery, DeliveryParent: p.DeliveryParent,
		Revisions: p.Revisions, RunSet: []string{"1", "2", "3", "4", "5", "6", "7"}, Added: []string{"8"}}
	mc := &receiptModuleCache{Base: journalParent, Digest: "sha256:" + strings.Repeat("c", 64), Roots: []string{"loopadmin"}, BaseRoots: []string{"loopadmin"}}
	r := bracketReceipt{Check: check, RunnerTree: fixtureSource, ModuleCache: mc, Acceptance: a}
	var ws []witness
	for i, row := range briefVerifyRows(table) {
		w := witness{ID: row.ID, Command: row.Command, State: statePass, Sandbox: sandboxContainerNetns, Date: r51Date, Runner: "fixture", Tree: fixtureSource, OutHash: hashOutput(nil), HostOnBehalfOf: true}
		if journalService(w.ID) {
			w.ServiceLane = serviceLaneWitnessJob
		}
		w.Base = failFirstCell(ffShort(journalParent), baseRed, 1, fixtureSource) + " · delivering=" + ffShort(journalDelivery) + fmt.Sprintf(" output=sha256:%s log=row-%06d.log", acceptanceSHA(nil), i+1)
		if w.ID == "8" {
			w.State = stateAuthorAdded
			w.Base = failFirstCell("", baseNotSelected, -1, fixtureSource)
		}
		ws = append(ws, w)
	}
	return r, ws
}

// regression: #9588
func TestJournalSourceExecution(t *testing.T) {
	r, _ := journalTransport(t)
	ff := openFailFirst{on: true, base: journalParent, delivering: journalDelivery}
	file := filepath.Join(t.TempDir(), "record")
	record := r.Acceptance.SourceRecord
	if err := os.WriteFile(file, []byte(record+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if !journalOpen(true, file, ff) || journalOpen(false, file, ff) || contractOpen(true, file, ff) {
		t.Fatal("wrong source route")
	}
	if !journalExecution(r, ff, serviceLaneWitnessJob, "log", "", false) || journalExecution(r, ff, serviceLaneWitnessJob, "log", "external", false) ||
		journalExecution(r, ff, "", "log", "", false) || journalExecution(r, ff, serviceLaneWitnessJob, "log", "", true) ||
		journalExecution(r, openFailFirst{on: true, base: journalFirst, delivering: journalDelivery}, serviceLaneWitnessJob, "log", "", false) {
		t.Fatal("journal comparison mode")
	}
	for _, bad := range []string{record + "\n\n", record + " ", strings.Replace(record, "9588", "9507", 1), strings.Replace(record, "link=2", "link=3", 1), strings.Replace(record, r.Acceptance.Revisions["1"], journalFirst, 1)} {
		if journalAmendment(bad) != "" {
			t.Fatal("accepted altered descriptor")
		}
	}
	for name, edit := range map[string]func(*bracketReceipt){
		"draft": func(r *bracketReceipt) {
			r.Check = []byte(strings.Replace(string(r.Check), `"Version":1`, `"Version":1,"TargetChange":41`, 1))
		},
		"cache":          func(r *bracketReceipt) { r.ModuleCache = nil },
		"parent":         func(r *bracketReceipt) { r.ModuleCache.Base = journalFirst },
		"source":         func(r *bracketReceipt) { r.RunnerTree = journalDelivery },
		"effective":      func(r *bracketReceipt) { r.Acceptance.VerifySHA = journalSourceSHA },
		"current":        func(r *bracketReceipt) { r.Acceptance.SourceVerifySHA = journalEffectiveSHA },
		"commands":       func(r *bracketReceipt) { r.Acceptance.Verify = "not coordinates" },
		"omitted":        func(r *bracketReceipt) { r.Acceptance.Added = nil },
		"promoted":       func(r *bracketReceipt) { r.Acceptance.RunSet = append(r.Acceptance.RunSet, "8") },
		"revision":       func(r *bracketReceipt) { r.Acceptance.Revisions["8"] = journalFirst },
		"different link": func(r *bracketReceipt) { r.Acceptance.Revisions["5"] = fixtureSource },
		"partial":        func(r *bracketReceipt) { r.Acceptance.RunSet = r.Acceptance.RunSet[:6] },
		"transport":      func(r *bracketReceipt) { r.Acceptance.SourceRecord += "\n" },
	} {
		t.Run(name, func(t *testing.T) {
			x, _ := journalTransport(t)
			edit(&x)
			if journalReceipt(x) {
				t.Fatal("altered receipt admitted")
			}
		})
	}
}

// regression: #9588
func TestJournalSourceClose(t *testing.T) {
	r, ws := journalTransport(t)
	obs := "sha256:" + strings.Repeat("a", 64)
	block := containerBlock{}
	for _, w := range ws {
		block.rows = append(block.rows, w.row())
	}
	if err := journalClose(r, block, obs); err != nil {
		t.Fatal(err)
	}
	if journalClose(r, block, "") == nil || journalClose(r, containerBlock{rows: block.rows[:7]}, obs) == nil {
		t.Fatal("closed incomplete comparison")
	}
	for _, bad := range []struct {
		i        int
		from, to string
	}{
		{2, "red rc=1", "green rc=0"}, {5, "red rc=1", "red rc=2"}, {5, "red rc=1", "unproven"},
		{4, "log=row-000005", "log=row-000007"}, {7, "not-selected", "red rc=1"},
		{7, "execution exit=0", "execution exit=1"}, {7, "author-added; execution", "pass"},
		{6, "sandbox=container-netns", "sandbox=container-netns service-lane=witness-job"},
		{0, " service-lane=witness-job", ""}, {3, "head=" + fixtureSource, "head=" + journalFirst},
	} {
		c := containerBlock{rows: append([]string(nil), block.rows...)}
		c.rows[bad.i] = strings.Replace(c.rows[bad.i], bad.from, bad.to, 1)
		if c.rows[bad.i] == block.rows[bad.i] || journalClose(r, c, obs) == nil {
			t.Fatalf("failed negative control %+v", bad)
		}
	}
	ff := map[string]failFirst{"3": {State: baseGreen}, "6": {State: baseRed, Exit: 2}, "7": {State: baseRed, Exit: 1}}
	ws[5].State, ws[5].Exit = stateFail, 2
	journalDiagnostics(ff, ws)
	if ws[5].State != stateCouldNotRun {
		t.Fatal("unavailable head reported as assertion failure")
	}
	if ff["3"].State != baseGreen || ff["6"].State != baseUnproven || ff["7"].State != baseRed {
		t.Fatal(ff)
	}
}

// regression: #9588
func TestJournalProjection(t *testing.T) {
	table, _, _ := journalFixture(t)
	current := "\n" + table
	original := getFile(t, "testdata/journal-original-intro.txt") + "\n| # | original"
	projected, err := journalProjection(original, current)
	if err != nil || len(briefVerifyRows(projected)) != 7 || strings.Contains(projected, "| 8 |") {
		t.Fatal("invalid obligation projection", err)
	}
	if _, err = journalProjection(original, current+" "); err == nil {
		t.Fatal("changed source bytes accepted")
	}
	if _, err = journalProjection("extra"+original, current); err == nil {
		t.Fatal("changed historical context accepted")
	}
}
