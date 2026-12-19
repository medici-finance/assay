package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Static source data only. No verifier invocation, authority lookup or row command.
func contractFixture(t *testing.T) (bracketReceipt, containerBlock) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", contractBrief))
	if err != nil {
		t.Fatal(err)
	}
	table, _ := briefSectionsOf(string(raw))
	if acceptanceSHA([]byte(table)) != contractVerifySHA {
		t.Fatal("unexpected table revision")
	}
	descriptor := "Verification-Table: delivery=" + contractDelivery + " base=" + contractOriginal + " original=" + contractOriginal +
		"\nAcceptance-Transition: link=1 amendment=d152c18c9d3bc22eee414e889b5467290f7d0045 approval=https://github.com/medici-finance/assay/issues/8341#issuecomment-7719555696" +
		"\nAcceptance-Transition: link=2 amendment=cd202b14c5118956ae491ccd0b99fe8d3d387cca approval=https://github.com/medici-finance/assay/issues/8341#issuecomment-7719556015" +
		"\nAcceptance-Transition: link=3 amendment=" + contractAmendment + " approval=https://github.com/medici-finance/assay/issues/8341#issuecomment-7719556388"
	if !contractRecord(descriptor) {
		t.Fatal("unexpected coordinates")
	}
	source := strings.Repeat("b", 40)
	check, err := json.Marshal(map[string]any{"Binding": map[string]any{"Version": 1, "Brief": contractBrief, "Source": source, "Repo": "medici-finance/assay", "Tier": "strong"}})
	if err != nil {
		t.Fatal(err)
	}
	a := &receiptAcceptance{Source: source, SourceRecord: descriptor, DescriptorSHA: acceptanceSHA([]byte(descriptor)), VerifySHA: acceptanceSHA([]byte(table)), Original: contractOriginal, Changes: "4=Command", Revisions: map[string]string{"4": contractAmendment}, RunSet: []string{"1", "2", "3", "4", "5"}}
	mc := &receiptModuleCache{Base: contractParent, Digest: "sha256:" + strings.Repeat("f", 64), Roots: []string{"forgeread"}, BaseRoots: []string{"forgeread"}}
	r := bracketReceipt{Acceptance: a, RunnerTree: source, Check: check, ModuleCache: mc}
	b := containerBlock{}
	for i, cmd := range briefVerifyRows(table) {
		base := failFirstCell(ffShort(contractParent), baseRed, 1, source) + " · delivering=" + ffShort(contractDelivery)
		base += fmt.Sprintf(" output=sha256:%s log=row-%06d.log", acceptanceSHA(nil), i+1)
		b.rows = append(b.rows, fmt.Sprintf("| %s | %s | pass exit=0 sandbox=container-netns | sha256:000000000000 | 2026-12-16 | tester @ %s | %s |", cmd.ID, cmd.CommandCell, source, base))
	}
	return r, b
}

func TestContractBaselinePlan(t *testing.T) {
	r, _ := contractFixture(t)
	path := filepath.Join(t.TempDir(), "record")
	if err := os.WriteFile(path, []byte(r.Acceptance.SourceRecord+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	ff := openFailFirst{on: true, base: contractParent, delivering: contractDelivery}
	if !contractOpen(true, path, ff) || contractOpen(false, path, ff) {
		t.Fatal("wrong open mode")
	}
	if !contractExecution(r, ff, serviceLaneWitnessJob, "log", "", false) {
		t.Fatal("exact candidate refused")
	}
	if contractExecution(r, ff, "", "log", "", false) || contractExecution(r, ff, serviceLaneWitnessJob, "", "", false) || contractExecution(r, ff, serviceLaneWitnessJob, "log", "pack", false) || contractExecution(r, ff, serviceLaneWitnessJob, "log", "", true) {
		t.Fatal("unbound execution")
	}
	for _, m := range []openFailFirst{{}, {true, contractOriginal, contractDelivery}, {true, contractParent, contractAmendment}} {
		if contractOpen(true, path, m) || contractExecution(r, m, serviceLaneWitnessJob, "log", "", false) {
			t.Fatal("unbound coordinates")
		}
	}
	for name, mutate := range map[string]func(*bracketReceipt){
		"table": func(r *bracketReceipt) { r.Acceptance.VerifySHA = strings.Repeat("a", 64) },
		"transition": func(r *bracketReceipt) {
			a := r.Acceptance
			a.SourceRecord = strings.Replace(a.SourceRecord, "link=1", "link=2", 1)
			a.DescriptorSHA = acceptanceSHA([]byte(a.SourceRecord))
		},
		"source":    func(r *bracketReceipt) { r.RunnerTree = contractDelivery },
		"amendment": func(r *bracketReceipt) { r.Acceptance.Revisions["4"] = contractParent },
		"rows":      func(r *bracketReceipt) { r.Acceptance.RunSet = r.Acceptance.RunSet[:4] },
		"added":     func(r *bracketReceipt) { r.Acceptance.Added = []string{"3"} },
		"cross-repo": func(r *bracketReceipt) {
			r.Check = []byte(strings.Replace(string(r.Check), "\"Version\":1", "\"Version\":2", 1))
		},
		"tier":       func(r *bracketReceipt) { r.Check = []byte(strings.Replace(string(r.Check), "strong", "fast", 1)) },
		"no-cache":   func(r *bracketReceipt) { r.ModuleCache = nil },
		"head-only":  func(r *bracketReceipt) { r.ModuleCache.Base = ""; r.ModuleCache.BaseRoots = nil },
		"table-base": func(r *bracketReceipt) { r.ModuleCache.Base = contractOriginal },
	} {
		t.Run(name, func(t *testing.T) {
			r, _ := contractFixture(t)
			mutate(&r)
			if contractReceipt(r) {
				t.Fatal("altered receipt admitted")
			}
		})
	}
}

func TestContractBaselineClose(t *testing.T) {
	r, b := contractFixture(t)
	observed := "sha256:" + strings.Repeat("a", 64)
	if err := contractWitness(r, b, observed); err != nil {
		t.Fatal(err)
	}
	if contractWitness(r, b, "") == nil {
		t.Fatal("missing observation")
	}
	for name, mutate := range map[string]func([]string) []string{
		"missing":   func(x []string) []string { return x[:4] },
		"duplicate": func(x []string) []string { return append(x, x[0]) },
		"swapped":   func(x []string) []string { x[0], x[1] = x[1], x[0]; return x },
		"head-only": func(x []string) []string { x[3] = strings.Split(x[3], "base=")[0]; return x },
	} {
		t.Run(name, func(t *testing.T) {
			c := b
			c.rows = mutate(append([]string(nil), b.rows...))
			if contractWitness(r, c, observed) == nil {
				t.Fatal("altered table sealed")
			}
		})
	}
	for _, pair := range [][2]string{{"red rc=1", "red rc=2"}, {"red rc=1", "green rc=0"}, {"red rc=1", "unproven"}, {"pass exit=0", "fail exit=1"}, {"base=" + ffShort(contractParent), "base=" + ffShort(contractOriginal)}, {"head=" + r.RunnerTree, "head=" + contractDelivery}, {"delivering=" + ffShort(contractDelivery), "delivering=" + ffShort(contractOriginal)}, {"log=row-000004", "log=row-000003"}, {acceptanceSHA(nil), strings.Repeat("a", 64)}} {
		c := b
		c.rows = append([]string(nil), b.rows...)
		c.rows[3] = strings.Replace(c.rows[3], pair[0], pair[1], 1)
		if contractWitness(r, c, observed) == nil {
			t.Errorf("accepted %s", pair[1])
		}
	}
}
