package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// TestPairedFlipOrder pins the one ordering rule for the verified flip and its
// verified outcome record (docs/witness-readers.md, "Flip and outcome record
// ordering"; statusgen/49). An implemented brief whose newest landed record is
// an older run's blocked record reaches verified in one paired landing; the
// same verified record outside the paired landing refuses; and a blocked
// record at the credited source refuses even inside it.
// regression: #7048
// regression: #6734
func TestPairedFlipOrder(t *testing.T) {
	landedStatusgenOnPath(t)
	older := strings.Repeat("0", 39) + "1"
	for _, tc := range []struct {
		name, refusal string
		blockedAt     string // "older" (an earlier run's source) or "credited"
		paired        bool
	}{
		{name: "older blocked record, paired landing", blockedAt: "older", paired: true},
		{name: "older blocked record, outside the paired landing", blockedAt: "older", refusal: "verified outcome requires status verified or done"},
		{name: "blocked record at the credited source", blockedAt: "credited", paired: true, refusal: "outcome record disagrees at the credited source"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, errOut := setupFake(t)
			for _, line := range strings.Split(fixtureRoster, "\n") {
				if key, value, ok := strings.Cut(line, "="); ok && strings.HasPrefix(key, "ASSAY_") {
					t.Setenv(key, value)
				}
			}
			root, source, head, files := landedFixtureRow(t, false, "true", func(string) string { return "pass exit=0" })
			const brief = "docs/streams/vf/brief-01-check.md"
			const readme = "docs/streams/vf/README.md"
			receipt := deskkit.VerifierReceipt{
				Issue: 41,
				Binding: deskkit.VerifierBinding{
					Brief: brief, Repo: fixtureRepo, Source: source, Run: strings.Repeat("a", 64),
					Model: "fixture-model", Tier: "strong",
				},
			}
			verifierEvidenceAdmissionFn = func(string, string, string, deskkit.Forge) (deskkit.VerifierReceipt, error) {
				return receipt, nil
			}
			landedClosureFn = landedClosureTree
			verifiedClosureCheckFn = verifiedClosureCheckAt
			outcomeEvidenceBindingFn = productionOutcomeEvidenceBinding
			files[readme] = strings.Replace(files[readme], "| verified | 2026-09-22 assay-verifier-app[bot] @ "+source[:12]+" |", "| implemented | — |", 1)
			files[brief] = strings.Replace(files[brief], "**VERIFY: PASS**", receipt.EvidenceBinding()+"\n\n**VERIFY: PASS**", 1)
			plan, _, _ := strings.Cut(files[brief], "\n## Evidence\n")
			_, review, _ := strings.Cut(files[brief], "\n## Review\n")
			receipt.Binding.PlanSHA256 = planDigest(strings.TrimSpace(plan + "\n## Review\n" + review))
			flGit(t, root, "checkout", "-q", "-f", "--detach", head)
			for rel, content := range files {
				if err := os.WriteFile(filepath.Join(root, rel), []byte(content), 0o644); err != nil {
					t.Fatal(err)
				}
				f.setFile(rel, content)
			}
			flGit(t, root, "add", "--", readme, brief)
			blockedSource := older
			if tc.blockedAt == "credited" {
				blockedSource = source
			}
			// The blocked record is older than the candidate, so the candidate
			// is the latest record either way.
			blocked := []byte(fmt.Sprintf(`{"brief":"vf/01","ts":"2026-09-21T03:00:00Z","outcome":"blocked","sha":%q,"source_sha":%q}`, blockedSource, blockedSource))
			name, err := deskkit.RecordName(blocked)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.MkdirAll(filepath.Dir(filepath.Join(root, name)), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(root, name), deskkit.CanonicalBytes(blocked), 0o644); err != nil {
				t.Fatal(err)
			}
			f.setFile(name, string(deskkit.CanonicalBytes(blocked)))
			flGit(t, root, "add", "--", name)
			flGit(t, root, "commit", "-q", "-m", "land PASS Evidence and an earlier blocked record")
			parent := flGit(t, root, "rev-parse", "HEAD")
			f.commitSHAs = map[string]string{"main": parent}
			f.commitAuthorLogin = "assay-verifier-app[bot]"
			raw := fmt.Sprintf(`{"brief":"vf/01","ts":"2026-09-22T03:00:00Z","outcome":"verified","sha":%q,"source_sha":%q}`, parent, source)
			args := []string{fixtureRepo, "main", "--root", root, "--outcome-record", writeRepoFile(t, "record.json", raw+"\n"), "--dry-run"}
			if tc.paired {
				args = append(args, "--flip-verified")
			}
			code := run(args)
			if tc.refusal != "" {
				t.Logf("refusal: %s", strings.ReplaceAll(errOut.String(), "\n", " | "))
				if code == deskkit.ExitOK || !strings.Contains(errOut.String(), tc.refusal) || len(f.writes) != 0 {
					t.Fatalf("exit=%d writes=%v stderr=%s; want refusal %q and no write", code, f.writes, errOut, tc.refusal)
				}
				return
			}
			if code != deskkit.ExitOK {
				t.Fatalf("exit=%d stderr=%s", code, errOut)
			}
			if len(f.writes) != 0 {
				t.Fatalf("dry run wrote: %v", f.writes)
			}
		})
	}
}
