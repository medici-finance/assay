package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"reflect"
)

// A baseline belongs to the effective approved table. The table's merge
// base is NOT necessarily the tree immediately before the delivery.
func hostBaselinePlan(p protectedPlan, delivery, base string, rows []verifyRow, numbered []bool) error {
	if len(p.Added) != 0 {
		return fmt.Errorf("require one complete protected table without supplemental rows")
	}
	for _, r := range rows {
		if r.service != "" {
			return fmt.Errorf("row %q needs a unique number and a runnable host command", r.ID)
		}
	}
	return baselineRowChecks(p, delivery, base, rows, numbered)
}

func baselineRowChecks(p protectedPlan, delivery, base string, rows []verifyRow, numbered []bool) error {
	if !isObjectID(delivery) || delivery != p.Delivery || !isObjectID(base) || base != p.DeliveryParent {
		return fmt.Errorf("require the protected delivery and its exact first parent")
	}
	if len(verifyUnplacedRows(p.Verify)) != 0 || len(rows) == 0 || len(rows) != len(numbered) {
		return fmt.Errorf("require one complete protected table without supplemental rows")
	}
	seen := make(map[string]bool)
	for i, r := range rows {
		if !numbered[i] || r.ID == "" || seen[r.ID] || r.Class == classCheckCluster || r.Command == "" || r.ProseLed != "" {
			return fmt.Errorf("row %q needs a unique number and a runnable host command", r.ID)
		}
		seen[r.ID] = true
		for _, f := range rowFindings(r.CommandCell, r.Expect) {
			switch f.rule {
			case ruleCmdMarkerAmbiguous, ruleCmdMarkerOverrides, ruleCmdMarkerNotHonoured, ruleCmdMarkerVacuous:
				return fmt.Errorf("row %s: %s", r.ID, f.rule)
			}
		}
	}
	return nil
}

// protectedComparison is the admission a protected fail-first run holds
// across its base and head runs, on the host or in the container.
type protectedComparison interface {
	retain(logs *baseOutputLog)
	recheck(ff map[string]failFirst, risky map[string]bool) error
}

// baselineBinding is the binding half of hostBaselineSource, which the
// container lane checks without Git.
func baselineBinding(check []byte) error {
	b, err := checkBinding(check)
	if err != nil || b.Version != 1 || b.Tier != "strong" || !hex64Re.MatchString(b.Run) || !hex40Re.MatchString(b.Source) || b.SourceRepo != "" || b.TrackingSource != "" {
		return fmt.Errorf("require strong same-repository verifier admission")
	}
	return nil
}

func hostBaselineSource(root, path string, check []byte) error {
	if err := baselineBinding(check); err != nil {
		return err
	}
	b, _ := checkBinding(check)
	repo, rel, why := approvalAuthority(path)
	if why != "" {
		return fmt.Errorf("protected source: %s", why)
	}
	if repo != b.Repo || rel != b.Brief {
		return fmt.Errorf("admission does not match protected repository and brief")
	}
	if name, ok := relWithin(root, path); !ok || name != b.Brief {
		return briefBindingProblem(root, path, b.Brief)
	}
	head, err := resolveCommit(root, "HEAD")
	if err != nil || head != b.Source {
		return fmt.Errorf("require the clean admitted source: HEAD is not the admitted source commit")
	}
	if treeSHA(root) != ffShort(head) {
		return fmt.Errorf("require the clean admitted source: the checkout has uncommitted or untracked changes")
	}
	return nil
}

// Check both boundaries. No earlier successful admission or approval
// authorizes a changed HEAD, descriptor, approval, or retained output.
type hostBaseline struct {
	root, path, named, record, descriptor, line, staging string
	check                                                []byte
	plan                                                 protectedPlan
	logs                                                 *baseOutputLog
}

func (h *hostBaseline) retain(logs *baseOutputLog) { h.logs = logs }

func (h *hostBaseline) recheck(ff map[string]failFirst, risky map[string]bool) error {
	line, _, home, staging, raw, err := verifierAdmission(h.root, h.named)
	if err != nil {
		return fmt.Errorf("verifier admission changed during protected comparison: %w", err)
	}
	original, _ := checkBinding(h.check)
	current, bindErr := checkBinding(raw)
	switch {
	case bindErr != nil:
		return fmt.Errorf("verifier admission changed during protected comparison: unreadable binding: %w", bindErr)
	case line != h.line:
		return fmt.Errorf("verifier admission changed during protected comparison: attestation line differs")
	case home != "":
		return fmt.Errorf("verifier admission changed during protected comparison: admission now names a separate home")
	case staging != h.staging:
		return fmt.Errorf("verifier admission changed during protected comparison: npm staging differs")
	case !reflect.DeepEqual(original, current):
		return fmt.Errorf("verifier admission changed during protected comparison: binding differs")
	}
	if err := hostBaselineSource(h.root, h.path, raw); err != nil {
		return err
	}
	resetReadMemo()
	verify, evidence, err := briefSections(h.path)
	if err != nil {
		return err
	}
	fresh, descriptor, transition, why := planAcceptanceRecord(h.path, verify, evidence, h.record)
	if why != "" || !transition || descriptor != h.descriptor || !reflect.DeepEqual(fresh, h.plan) {
		return fmt.Errorf("protected comparison plan or approval changed: %s", why)
	}
	if pg27Pinned(*h) {
		return pg27Intact(*h, ff, risky)
	}
	return baselineLogsIntact(h.logs, ff, risky)
}

// baselineLogsIntact requires every risk-bearing row to hold a decided base
// state whose retained private output is still the file and digest recorded.
func baselineLogsIntact(logs *baseOutputLog, ff map[string]failFirst, risky map[string]bool) error {
	if err := baselineDirIntact(logs); err != nil {
		return err
	}
	for id := range risky {
		f := ff[id]
		entry, ok := logs.rows[id]
		if !ok || (f.State != baseRed && f.State != baseGreen) || entry.digest != f.OutputDigest || entry.name != f.LogName {
			return fmt.Errorf("row %s lacks a completed comparison with retained output", id)
		}
		if err := baselineLogIntact(logs, entry, f); err != nil {
			return fmt.Errorf("row %s: %w", id, err)
		}
	}
	return nil
}

// baselineLogIntact checks the private bytes without interpreting a verdict.
func baselineLogIntact(logs *baseOutputLog, entry baseOutputRecord, f failFirst) error {
	if entry.name == "" || entry.digest != f.OutputDigest || entry.name != f.LogName {
		return fmt.Errorf("baseline log binding changed")
	}
	info, err := logs.dir.Lstat(entry.name)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm() != 0600 {
		return fmt.Errorf("lost its private baseline log")
	}
	data, err := logs.dir.ReadFile(entry.name)
	if err != nil || fmt.Sprintf("sha256:%x", sha256.Sum256(data)) != entry.digest {
		return fmt.Errorf("baseline output changed")
	}
	return nil
}

func baselineDirIntact(logs *baseOutputLog) error {
	dir, err := logs.dir.Stat(".")
	currentDir, pathErr := os.Lstat(logs.dir.Name())
	if err != nil || pathErr != nil || !os.SameFile(dir, currentDir) || dir.Mode().Perm() != 0700 {
		return fmt.Errorf("protected baseline log directory changed")
	}
	return nil
}
