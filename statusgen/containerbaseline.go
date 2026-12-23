package main

// The container lane of the protected comparison (#9487). The host
// authenticates the approval, its delivery and first parent, and the clean
// admitted source at the open step, and records them in the receipt. The
// container reads no Git of the host and no forge: it runs the approved table
// at the recorded first parent (from the exported history) and at head, and
// rechecks only what it can see. The host close re-plans the approval and
// holds every Base cell to the recorded delivery and parent.

import (
	"fmt"
	"reflect"
	"strings"
)

type containerBaseline struct {
	receipt                        bracketReceipt
	record, path, descriptor, home string
	plan                           protectedPlan
	logs                           *baseOutputLog
}

func (c *containerBaseline) retain(logs *baseOutputLog) { c.logs = logs }

// recheck re-reads the mounted brief and the descriptor against the receipt:
// no earlier read authorizes a changed table, descriptor or retained output.
func (c *containerBaseline) recheck(ff map[string]failFirst, risky map[string]bool) error {
	resetReadMemo()
	verify, _, err := briefSections(c.path)
	if err != nil {
		return err
	}
	fresh, descriptor, transition, why := containerAcceptance(c.receipt, c.record, verify, c.home)
	if why != "" || !transition || descriptor != c.descriptor || !reflect.DeepEqual(fresh, c.plan) {
		return fmt.Errorf("protected comparison plan or approval changed: %s", why)
	}
	return baselineLogsIntact(c.logs, ff, risky)
}

// containerBaselineWitness holds a container witness that carries Base cells
// to the comparison the receipt authorizes. A witness with no Base cell is an
// ordinary head-only run and passes unchanged. a is the host's fresh re-plan,
// already equal to the receipt's.
func containerBaselineWitness(home, brief string, check []byte, a *receiptAcceptance, descriptor string, block containerBlock) error {
	if a.Delivery == journalDelivery && a.Changes == journalChanges {
		return fmt.Errorf("journal requires the protected source receipt")
	}
	based := false
	for _, raw := range block.rows {
		if !witnessSeparatorLine(raw) && len(witnessCells(raw)) > witnessCellBase {
			based = true
		}
	}
	if !based {
		return nil
	}
	refuse := func(format string, args ...any) error {
		return fmt.Errorf("protected container comparison: "+format, args...)
	}
	if transition, why := acceptanceRecordKind(descriptor); why != "" || !transition || a.SourceRecord != "" {
		return refuse("Base cells require a complete approved transition")
	}
	if err := hostBaselineSource(home, brief, check); err != nil {
		return refuse("%v", err)
	}
	rows, numbered := numberedVerifyRows(a.Verify)
	rows = withRowDeclared(rows, a.Verify)
	plan := protectedPlan{Delivery: a.Delivery, DeliveryParent: a.DeliveryParent, Verify: a.Verify}
	for _, id := range a.Added {
		plan.Added = append(plan.Added, checkFinding{ID: id, State: stateAuthorAdded})
	}
	if err := hostBaselinePlan(plan, a.Delivery, a.DeliveryParent, rows, numbered); err != nil {
		return refuse("%v", err)
	}
	bf, ok, err := parseBriefFile(brief)
	if err != nil || !ok {
		return refuse("cannot determine brief risk %v", err)
	}
	risky := failFirstRiskyIDs(bf.Risk, rows)
	if len(risky) == 0 {
		return refuse("no risk-bearing rows")
	}
	seen := map[string]bool{}
	for _, raw := range block.rows {
		if witnessSeparatorLine(raw) {
			continue
		}
		cells := witnessCells(raw)
		f, ok := failFirstOf(raw)
		if cells == nil || !ok {
			return refuse("every row needs its Base cell")
		}
		id := strings.TrimSpace(cells[0])
		seen[id] = true
		if !risky[id] {
			if f.State != baseNotSelected {
				return refuse("row %s is not risk-bearing but records a base run", id)
			}
			continue
		}
		if f.Base != ffShort(a.DeliveryParent) || (f.State != baseRed && f.State != baseGreen) ||
			f.Delivering != ffShort(a.Delivery) || f.OutputDigest == "" || f.LogName == "" {
			return refuse("row %s lacks the exact first-parent comparison with retained output", id)
		}
	}
	for id := range risky {
		if !seen[id] {
			return refuse("row %s has no comparison", id)
		}
	}
	return nil
}
