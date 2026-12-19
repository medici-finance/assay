package main

// A source receipt with a baseline is deliberately narrower than ordinary
// fail-first. These pins identify the only supported table and ordered chain.
// They do not authorize it: hostAcceptance still reads all approvals at both
// ends of the bracket. The original table base is NOT the delivery parent.
import (
	"fmt"
	"os"
	"slices"
	"strings"
)

const (
	contractBrief     = "docs/streams/forge-neutral/brief-39-typed-forge-service-contract-and-scoped-client-sdk.md"
	contractDelivery  = "322a0f6d7cc67497d89ddae29557d4a039462f2b"
	contractParent    = "933e3cbb552db7f8ebc1245312c553e221a32362"
	contractOriginal  = "c2a42d69402f96ec7a1812f4996197452e57344c"
	contractAmendment = "1e51edd781ce472ffd39198152ce62643466c27f"
	contractVerifySHA = "89930016c9f35c5526c022c231576ab4c7f81ad18e7479431b0928a9f5bca70b"
	contractRecordSHA = "c57cf361dc0c8f0841e00331990294bb14bb1354d3cad203a1c2872fc96951ef"
)

func contractRecord(record string) bool {
	return acceptanceSHA([]byte(strings.TrimSuffix(record, "\n"))) == contractRecordSHA
}

// Preliminary routing only. Repeat against the authenticated plan after the
// host has read the descriptor, before preparing any historical modules.
func contractOpen(source bool, path string, ff openFailFirst) bool {
	if !source || !ff.on || ff.base != contractParent || ff.delivering != contractDelivery {
		return false
	}
	data, err := os.ReadFile(path)
	return err == nil && contractRecord(string(data))
}

func contractPlan(check []byte, a *receiptAcceptance) bool {
	b, err := checkBinding(check)
	return err == nil && b.Version == 1 && b.TargetChange == 0 && b.TargetHead == "" &&
		b.Repo == "medici-finance/assay" && b.Brief == contractBrief && b.Tier == "strong" &&
		a != nil && b.Source == a.Source && isObjectID(a.Source) &&
		a.Verify == "" && a.VerifySHA == contractVerifySHA && contractRecord(a.SourceRecord) &&
		acceptanceSHA([]byte(a.SourceRecord)) == a.DescriptorSHA &&
		a.Original == contractOriginal && a.Changes == "4=Command" &&
		len(a.Revisions) == 1 && a.Revisions["4"] == contractAmendment &&
		len(a.Added) == 0 && slices.Equal(a.RunSet, []string{"1", "2", "3", "4", "5"})
}

func contractReceipt(r bracketReceipt) bool {
	return r.ModuleCache != nil && r.ModuleCache.Base == contractParent &&
		receiptModuleCacheProblem(r.ModuleCache) == nil &&
		contractPlan(r.Check, r.Acceptance) && r.RunnerTree == r.Acceptance.Source
}

// The dedicated witness uses its source-proved, full Git checkout. Resolution
// of the actual parent still goes through failFirstBaseRev. Never combine an
// external pack, a partial run, or an alternate base with the source receipt.
func contractExecution(r bracketReceipt, ff openFailFirst, lane, log, pack string, partial bool) bool {
	return contractReceipt(r) && ff.on && ff.base == contractParent &&
		ff.delivering == contractDelivery && lane == serviceLaneWitnessJob &&
		log != "" && pack == "" && !partial
}

// The ordinary host close also checks commands, actor, full source, approval
// chain, cache digest and the exact table. Require all five comparisons here.
// A diagnostic can be retained, but never sealed as a successful comparison.
func contractWitness(r bracketReceipt, block containerBlock, observation string) error {
	if !contractReceipt(r) || !sha256DigestRe.MatchString(observation) {
		return fmt.Errorf("protected baseline requires the admitted Kubernetes observation and cache")
	}
	n := 0
	for _, raw := range block.rows {
		if witnessSeparatorLine(raw) {
			continue
		}
		n++
		cells := witnessCells(raw)
		if len(cells) != witnessCellBase+1 || n > 5 || strings.TrimSpace(cells[0]) != fmt.Sprint(n) ||
			strings.TrimSpace(cells[witnessCellResult]) != "pass exit=0 sandbox=container-netns" {
			return fmt.Errorf("protected baseline requires five ordered head passes")
		}
		f, ok := failFirstOf(raw)
		want := failFirstCell(ffShort(contractParent), baseRed, 1, r.RunnerTree) +
			" · delivering=" + ffShort(contractDelivery) + " output=" + f.OutputDigest + fmt.Sprintf(" log=row-%06d.log", n)
		if !ok || f.OutputDigest == "" || strings.TrimSpace(cells[witnessCellBase]) != want ||
			(n == 4 && f.OutputDigest != "sha256:"+acceptanceSHA(nil)) {
			return fmt.Errorf("protected baseline row %d lacks the exact first-parent comparison", n)
		}
	}
	if n != 5 {
		return fmt.Errorf("incomplete protected baseline table")
	}
	return nil
}
