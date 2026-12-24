package main

import (
	"cmp"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/change"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	rf "github.com/medici-finance/assay/rebuild/internal/reviewflow"
)

type FindingRecord struct {
	Seq     int    `json:"seq"`
	Kind    string `json:"kind"`
	Role    string `json:"role"`
	Actor   string `json:"actor"`
	Lane    string `json:"lane,omitempty"`
	Head    string `json:"head"`
	Verdict string `json:"verdict"`
	Body    string `json:"body"`
}

type FindingRecordsReport struct {
	Repo        string          `json:"repo"`
	PR          int             `json:"pr"`
	CurrentHead string          `json:"currentHead"`
	Records     []FindingRecord `json:"records"`
}

func showFindings(raw []byte) error {
	if strings.TrimSpace(string(raw)) == "" {
		return kit.Unverifiable("reviewloop: the --records payload is empty — BLIND, not an empty finding set", nil)
	}
	var report FindingRecordsReport
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&report); err != nil {
		return kit.Unverifiable("reviewloop: cannot decode the --records JSON — BLIND, not an empty finding set", err)
	}
	var records []rf.ReviewRecord
	for _, r := range report.Records {
		findings, present, err := change.ParseFindings(r.Body)
		if err != nil {
			return kit.Unverifiable(fmt.Sprintf("reviewloop: record seq %d carries a malformed finding block — "+
				"a corrupt record poisons the derivation, fail closed: %v", r.Seq, err), err)
		}
		records = append(records, rf.ReviewRecord{Seq: r.Seq, Role: r.Role, Head: r.Head, Lane: r.Lane, Block: present, Findings: findings})
	}
	head := report.CurrentHead
	if strings.TrimSpace(head) == "" {
		head = rf.HeadUnresolved
	}
	fmt.Printf("\nREVIEW-FINDING CONTINUITY (%s#%d, current head %s) — derived from durable forge records, survives agent replacement:\n",
		report.Repo, report.PR, rf.Short(head))
	showLedger(rf.DeriveLedger(records))
	return nil
}

func showLedger(l *rf.FindingLedger) {
	open := l.OpenBlocking()
	fmt.Printf("  outstanding blocking findings: %d\n", len(open))
	for _, key := range open {
		f, note := l.Findings[key], ""
		if f.Blocker == "external-prerequisite" {
			shared := "shared prerequisite — a shared repair,"
			if f.SharedRepair != "" {
				shared = "shared repair " + f.SharedRepair + " —"
			}
			note = " (" + shared + " not a per-PR content defect; ready-flip still requires the applicable checks)"
		}
		fmt.Printf("    - %-10s %sclass=%-16s state=%-22s rounds=%d/%d%s\n", f.ID, laneField(f.Lane), f.Class, f.State, f.Rounds(), rf.RoundCap, note)
	}
	if repairs := l.SharedRepairs(); len(repairs) > 0 {
		fmt.Printf("  shared repairs cited (one repair, however many PRs cite it): %s\n", strings.Join(repairs, ", "))
	}
	if len(l.Arbiter) > 0 {
		fmt.Printf("  ARBITER PACKETS (one per class at the %d-round cap — filed to the human decision lane, never an auto-overrule):\n", rf.RoundCap)
	}
	for _, p := range l.Arbiter {
		var ids []string
		for _, key := range p.FindingIDs {
			ids = append(ids, cmp.Or(l.Findings[key].ID, key))
		}
		fmt.Printf("    - %sclass=%s rounds=%d findings=%s\n      %s\n", laneField(p.Lane), p.Class, p.Rounds, strings.Join(ids, ","), p.Summary)
	}
	if len(l.Blind) > 0 {
		fmt.Printf("  COULD-NOT-CHECK (reported as itself — never rounded to a resolution or a clean set):\n")
	}
	for _, r := range l.Blind {
		fmt.Printf("    - %s\n", r)
	}
}

func laneField(lane string) string {
	if lane == "" {
		return ""
	}
	return "lane=" + lane + " "
}
