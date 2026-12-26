package main

import (
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
)

// D7, #9588. The two hashes deliberately differ. The planner retains the
// original Verify preamble and seven obligations. The mounted source has
// newer explanatory prose and an eighth, execution-only check.
const (
	journalSourceSHA    = "9765b1efdde6e23903ba7e2efc79c0657a7151040086b9011a705d98065fbf54"
	journalEffectiveSHA = "fd64c4b6fcfb273e4f73cd8fba7decfc519fab6d845a8705989ba151528b01bb"
	journalRecordPrefix = "Verification-Table: delivery=" + journalDelivery + " base=" + journalParent + " original=" + journalParent +
		"\nAcceptance-Transition: link=1 amendment=" + journalFirst + " approval=https://github.com/medici-finance/assay/issues/9507#issuecomment-7934464050" +
		"\nAcceptance-Transition: link=2 amendment="
)

var journalSecond = regexp.MustCompile(`^([0-9a-f]{40}) approval=https://github\.com/medici-finance/assay/issues/9588#issuecomment-[1-9][0-9]*$`)

// Match only the transport shape. Determining whether either comment is
// authoritative remains the host planner's job, at both open and close.
func journalAmendment(record string) string {
	tail, ok := strings.CutPrefix(strings.TrimSuffix(record, "\n"), journalRecordPrefix)
	if !ok || len(record) > 16384 {
		return ""
	}
	m := journalSecond.FindStringSubmatch(tail)
	if m == nil || m[1] == journalFirst || m[1] == journalDelivery || m[1] == journalParent || m[1] == strings.Repeat("0", 40) {
		return ""
	}
	return m[1]
}

func journalOpen(source bool, record string, ff openFailFirst) bool {
	if !source || !ff.on || ff.base != journalParent || ff.delivering != journalDelivery {
		return false
	}
	b, err := os.ReadFile(record)
	return err == nil && journalAmendment(string(b)) != ""
}

// Only the approved preamble comes from the original Git object. No old
// command is executed. Both full byte sequences are pinned before use.
func journalProjection(original, current string) (string, error) {
	pre, _, ok := strings.Cut(original, "\n| # |")
	_, table, found := strings.Cut(current, "\n| # |")
	owed, _, grant := strings.Cut(table, "\n| 8 |")
	result := pre + "\n| # |" + owed + "\n"
	if !ok || !found || !grant || acceptanceSHA([]byte(current)) != journalSourceSHA || acceptanceSHA([]byte(result)) != journalEffectiveSHA {
		return "", fmt.Errorf("journal source or original obligation table differs from the approved projection")
	}
	return result, nil
}

func journalSourcePlan(check []byte, a *receiptAcceptance) bool {
	b, err := checkBinding(check)
	if err != nil || baselineBinding(check) != nil || b.TargetChange != 0 || b.TargetHead != "" ||
		b.Repo != "medici-finance/assay" || b.Brief != journalBrief || a == nil || a.Source != b.Source || a.Verify != "" ||
		a.TrackingSource != "" || a.BriefSHA256 != "" || a.SourceVerifySHA != journalSourceSHA || a.VerifySHA != journalEffectiveSHA ||
		a.Original != journalParent || a.Delivery != journalDelivery || a.DeliveryParent != journalParent ||
		a.Changes != journalChanges || !slices.Equal(a.RunSet, []string{"1", "2", "3", "4", "5", "6", "7"}) ||
		!slices.Equal(a.Added, []string{"8"}) || acceptanceSHA([]byte(a.SourceRecord)) != a.DescriptorSHA {
		return false
	}
	link := journalAmendment(a.SourceRecord)
	return link != "" && journalRevisions(a.Revisions, link)
}

func journalRevisions(revs map[string]string, link string) bool {
	if len(revs) != 6 || revs["6"] != journalFirst || !hex40Re.MatchString(link) {
		return false
	}
	for _, id := range []string{"1", "2", "4", "5", "7"} {
		if revs[id] != link {
			return false
		}
	}
	return true
}

func journalReceipt(r bracketReceipt) bool {
	return journalSourcePlan(r.Check, r.Acceptance) && r.RunnerTree == r.Acceptance.Source &&
		r.ModuleCache != nil && r.ModuleCache.Base == journalParent && receiptModuleCacheProblem(r.ModuleCache) == nil &&
		r.ModuleCache.PublicAssay == nil && r.TrackingTree == "" && r.GitHistory == nil
}

func journalExecution(r bracketReceipt, ff openFailFirst, lane, log, pack string, partial bool) bool {
	return journalReceipt(r) && ff.on && ff.base == journalParent && ff.delivering == journalDelivery &&
		lane == serviceLaneWitnessJob && log != "" && pack == "" && !partial
}

// journalParentSeal checks the wire format only. It cannot grant a row
// credit. The shared reader must reproduce and authenticate the seal on
// both runs. Do not turn an unproven parent into a synthetic exit code.
func journalParentSeal(id, source, cell string) bool {
	if !hex40Re.MatchString(source) {
		return false
	}
	prefix := failFirstCell(ffShort(journalParent), baseUnproven, -1, source) + " · comparison=" + source + ":"
	payload, ok := strings.CutPrefix(cell, prefix)
	digest, rest, found := strings.Cut(payload, " historical=")
	if !ok || !found || !hex64Re.MatchString(digest) || digest == strings.Repeat("0", 64) {
		return false
	}
	history, tail, found := strings.Cut(rest, " · delivering=")
	if !found || tail != ffShort(journalDelivery)+" output=sha256:"+digest+" log=row-00000"+id+".log" {
		return false
	}
	switch id {
	case "1", "2", "3":
		return history == baseGreen
	case "4", "5", "7":
		return history == baseRed
	case "6":
		return history == baseUnproven
	default:
		return false
	}
}

// A comparison may produce useful diagnostics without being a successful
// Kubernetes run. Never seal an unavailable comparison as a failing assertion.
func journalClose(r bracketReceipt, block containerBlock, observation string) error {
	if !journalReceipt(r) || !sha256DigestRe.MatchString(observation) {
		return fmt.Errorf("journal comparison requires the admitted cache and Kubernetes observation")
	}
	return journalTransportRows(r.RunnerTree, block.rows)
}

// The witness process may retain a complete single run before its peer
// exists. It may not upgrade any row or omit the supplemental execution.
func journalTransportRows(source string, lines []string) error {
	seen := map[string]bool{}
	n := 0
	for _, raw := range lines {
		if witnessSeparatorLine(raw) {
			continue
		}
		n++
		id := fmt.Sprint(n)
		cells := witnessCells(raw)
		if n > 8 || len(cells) != witnessCellBase+1 || strings.TrimSpace(cells[0]) != id {
			return fmt.Errorf("journal comparison requires eight ordered executions")
		}
		result := strings.TrimSpace(cells[witnessCellResult])
		if !journalWitness(id, result) || (n < 8 && !strings.HasPrefix(result, "pass ")) {
			return fmt.Errorf("journal comparison row %s lacks its required execution result", id)
		}
		cell := strings.TrimSpace(cells[witnessCellBase])
		if n == 8 {
			if cell != failFirstCell("", baseNotSelected, -1, source) {
				return fmt.Errorf("runtime grants must be supplemental")
			}
		} else {
			m := baseOutputCellRe.FindStringSubmatch(cell)
			if !journalParentSeal(id, source, cell) || m == nil || seen[m[1]] {
				return fmt.Errorf("journal comparison row %s lacks distinct sealed parent evidence", id)
			}
			seen[m[1]] = true
		}
	}
	if n != 8 {
		return fmt.Errorf("incomplete journal comparison")
	}
	return nil
}

// The standard fail-first exit describes credit. For a journal Job the
// transport exit describes retention only. Require the native reader to
// recognize each unproven record, with its exact retained output, before
// handing the Job back to the host. Older readers cannot complete this path.
func journalRetention(source string, ws []witness, ff map[string]failFirst) error {
	var lines []string
	for _, w := range ws {
		line := w.row()
		lines = append(lines, line)
		if w.ID == "8" {
			continue
		}
		parsed, ok := failFirstOf(line)
		if !ok || parsed.State != baseUnproven || parsed.OutputDigest == "" || parsed != ff[w.ID] {
			return fmt.Errorf("journal row %s has no matching retained comparison", w.ID)
		}
	}
	return journalTransportRows(source, lines)
}

func journalProofTables(p protectedPlan, source string) bool {
	return p.Delivery == journalDelivery && p.DeliveryParent == journalParent &&
		p.Changes == journalChanges && acceptanceSHA([]byte(source)) == journalSourceSHA &&
		acceptanceSHA([]byte(p.Verify)) == journalEffectiveSHA
}

// The original command and the controlled comparison are both mandatory.
// A plain shell failure, an unselected row or a missing runner is never
// a replacement comparison. The transport reader checks the full cell.
func journalPrograms(ff map[string]failFirst) error {
	for id := range journalComparisons() {
		f := ff[id]
		if f.State != baseUnproven || f.Base != ffShort(journalParent) || f.Delivering != ffShort(journalDelivery) || f.OutputDigest == "" || f.LogName == "" || !hex40Re.MatchString(f.Head) {
			return fmt.Errorf("journal row %s requires an enrolled comparison before dispatch", id)
		}
	}
	return nil
}

// Actual parent execution is a veto only. Never manufacture historical
// proof from the status of a shell wrapper. Keep raw bytes separate from
// the deterministic comparison log which the closure reader reproduces.
func journalObserved(rows map[string]failFirst, logs *baseOutputLog, ws []witness) error {
	if logs == nil || len(logs.rows) != 7 || len(ws) != 8 {
		return fmt.Errorf("incomplete journal parent execution")
	}
	if err := baselineDirIntact(logs); err != nil {
		return err
	}
	for i, w := range ws[:7] {
		id := fmt.Sprint(i + 1)
		f, ok := rows[id]
		if w.ID != id || !ok || f.Base != ffShort(journalParent) || f.OutputDigest == "" {
			return fmt.Errorf("journal parent row %s unavailable", id)
		}
		// The pinned consumer check cannot see the later delivery from
		// its parent. Only the replayed range evaluator identifies why.
		if id == "6" {
			if f.State != baseUnproven || f.Exit != 2 {
				return fmt.Errorf("unexpected journal range observation")
			}
		} else if strings.Contains(w.Base, " historical=green ") {
			if f.State != baseGreen || f.Exit != 0 {
				return fmt.Errorf("journal preservation row %s did not pass at parent", id)
			}
		} else if f.Exit != 1 || f.State == baseGreen || f.State == baseNotSelected {
			return fmt.Errorf("journal row %s contradicts its change comparison", id)
		}
		entry := logs.rows[id]
		if err := baselineLogIntact(logs, entry, f); err != nil {
			return fmt.Errorf("journal row %s: %w", id, err)
		}
	}
	return nil
}

// Only an executed assertion can count as red. Keep the underlying
// private logs and report the diagnostic after head execution.
func journalDiagnostics(ff map[string]failFirst, ws []witness) {
	for i, w := range ws {
		if w.State == stateFail && w.Exit != 1 {
			ws[i].State = stateCouldNotRun
			ws[i].Note = "journal check returned a non-assertion exit status"
		}
	}
	for id, f := range ff {
		if f.State == baseRed && f.Exit != 1 {
			ff[id] = failFirst{State: baseUnproven, Base: f.Base, Exit: f.Exit}
		}
	}
}
