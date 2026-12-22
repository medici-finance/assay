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

// A comparison may produce useful diagnostics without being a successful
// Kubernetes run. Never seal an unavailable comparison as a failing assertion.
func journalClose(r bracketReceipt, block containerBlock, observation string) error {
	if !journalReceipt(r) || !sha256DigestRe.MatchString(observation) {
		return fmt.Errorf("journal comparison requires the admitted cache and Kubernetes observation")
	}
	n := 0
	for _, raw := range block.rows {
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
		want := failFirstCell("", baseNotSelected, -1, r.RunnerTree)
		if n < 8 {
			f, ok := failFirstOf(raw)
			if !ok || f.OutputDigest == "" {
				return fmt.Errorf("journal comparison row %s lacks retained parent output", id)
			}
			want = failFirstCell(ffShort(journalParent), baseRed, 1, r.RunnerTree) + " · delivering=" + ffShort(journalDelivery) + " output=" + f.OutputDigest + fmt.Sprintf(" log=row-%06d.log", n)
		}
		if strings.TrimSpace(cells[witnessCellBase]) != want {
			return fmt.Errorf("journal comparison row %s has unexpected parent evidence", id)
		}
	}
	if n != 8 {
		return fmt.Errorf("incomplete journal comparison")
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
