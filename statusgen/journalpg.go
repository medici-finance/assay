package main

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
)

// DR-verifyrun-pg-lane D7 (#8271). These pins restrict the execution
// exception. They never replace either approval read or the source receipt.
const (
	journalBrief       = "docs/streams/graph-execution/brief-41-persist-loop-admin-journal-and-recovery-in-postgresql.md"
	journalDelivery    = "c390a492abceafc7b6d8ac993296216cbf3ca8c5"
	journalParent      = "802417f24038d39f96854886bfaf1fa852e76304"
	journalFirst       = "2e231c5fabb610a176875bd01015df38c18d45a4"
	journalVerify      = "3fa1a36d74348c82db5f81e0c7de0012c60b9580b729cb32c99e3f9ce0f89f61"
	journalChanges     = "1=Env,2=Env,4=Env,5=Env,6=Command+Expect,7=Env,8=Env"
	journalGrantResult = "author-added; execution exit=0 sandbox=container-netns service-lane=witness-job; no acceptance credit"
)

func journalTable(verify string) bool {
	return acceptanceSHA([]byte(strings.TrimSpace(verify))) == journalVerify
}

func journalLink(delivery, base, original string, link *transitionLink, amended string) bool {
	return link != nil && link.number == 2 && link.predecessor == journalFirst &&
		delivery == journalDelivery && base == journalParent && original == journalParent && journalTable(amended)
}

// Derive the run set from the approved obligations, then append only
// supplemental executions from the current table. Never grant them credit.
func protectedRows(p protectedPlan, current string) ([]verifyRow, []bool) {
	rows, numbered := numberedVerifyRows(p.Verify)
	rows = withRowDeclared(rows, p.Verify)
	if len(p.Added) == 0 {
		return rows, numbered
	}
	now, nums := numberedVerifyRows(current)
	for i, r := range withRowDeclared(now, current) {
		for _, a := range p.Added {
			if a.ID == r.ID {
				rows = append(rows, r)
				numbered = append(numbered, nums[i])
				break
			}
		}
	}
	return rows, numbered
}

// Both execution and host close must validate the exception before the
// shared row checks. Ordinary comparisons keep the complete host policy.
func comparisonPlan(p protectedPlan, delivery, base string, rows []verifyRow, numbered []bool, current string, check []byte) error {
	if !journalTable(current) {
		return hostBaselinePlan(p, delivery, base, rows, numbered)
	}
	if err := journalPlan(check, p, current, rows); err != nil {
		return err
	}
	return baselineRowChecks(p, delivery, base, rows, numbered)
}

func journalPlan(check []byte, p protectedPlan, current string, rows []verifyRow) error {
	b, err := checkBinding(check)
	if err != nil || baselineBinding(check) != nil || b.TargetChange != 0 || b.TargetHead != "" ||
		b.Repo != "medici-finance/assay" || b.Brief != journalBrief ||
		p.Delivery != journalDelivery || p.DeliveryParent != journalParent || p.Original != journalParent ||
		p.Changes != journalChanges || len(p.Added) != 1 || p.Added[0].ID != "8" || p.Added[0].State != stateAuthorAdded ||
		len(p.Revisions) != 6 || p.Revisions["6"] != journalFirst || !isObjectID(p.Revisions["1"]) ||
		!journalTable(current) || len(briefVerifyRows(p.Verify)) != 7 || len(rows) != 8 || !reflect.DeepEqual(rows, withRowDeclared(briefVerifyRows(current), current)) {
		return fmt.Errorf("require the exact approved graph-execution/41 journal comparison")
	}
	for _, id := range []string{"2", "4", "5", "7"} {
		if p.Revisions[id] != p.Revisions["1"] {
			return fmt.Errorf("journal Env approvals must share one amendment")
		}
	}
	for _, r := range rows {
		if journalService(r.ID) {
			if !slices.Equal(r.declared, []string{rowEnvPostgresDSN}) || r.service != rowEnvService+":"+rowEnvPostgresService {
				return fmt.Errorf("journal row %s needs its disposable PostgreSQL service", r.ID)
			}
		} else if r.service != "" || len(r.declared) != 0 {
			return fmt.Errorf("unexpected journal environment for row %s", r.ID)
		}
	}
	return nil
}

func journalService(id string) bool {
	switch id {
	case "1", "2", "4", "5", "8":
		return true
	}
	return false
}

// Selection must not depend on mutable risk metadata. Only original rows
// compare with the parent, including the checks that run without a DSN.
func journalComparisons() map[string]bool {
	return map[string]bool{"1": true, "2": true, "3": true, "4": true, "5": true, "6": true, "7": true}
}

func journalWitness(id, result string) bool {
	if id == "8" {
		return result == journalGrantResult
	}
	lane := " sandbox=container-netns"
	if journalService(id) {
		lane += " service-lane=witness-job"
	}
	return result == "pass exit=0"+lane || result == "fail exit=1"+lane
}
