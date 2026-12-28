package main

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/statusgen/briefdoc"
	"github.com/medici-finance/assay/statusgen/evaluation"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

type outcomeFlipPlan struct {
	Record  string // the file that carries the new state: here, the README of the stream
	Updated []byte
}

// verifyOutcomeFlipPlanFn plans the paired landing: the verified outcome record
// and the flip to verified land together. `statusgen verifyflip --plan-outcome` is asked
// in a checkout of a commit that holds the candidate record, so that is the brief's latest run.
// It is the one sanctioned order (docs/witness-readers.md, "Flip and outcome record ordering").
var verifyOutcomeFlipPlanFn = statusgenOutcomeFlipPlan

func statusgenOutcomeFlipPlan(root, brief, source, runner, binding string, options childOptions) (outcomeFlipPlan, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := statusgenAudit(ctx, auditFlip, root, options, "--brief", brief, "--sha", source, "--runner", runner,
		"--dry-run", "--plan-outcome", binding)
	var errout bytes.Buffer
	cmd.Stderr = &errout
	b, err := cmd.Output()
	if err != nil {
		if exit, ok := err.(*exec.ExitError); ok && exit.ExitCode() == 1 {
			return outcomeFlipPlan{}, deskkit.Refused("cannot plan verified transition: " + strings.TrimSpace(errout.String()))
		}
		return outcomeFlipPlan{}, deskkit.Unverifiable("cannot plan verified transition: "+strings.TrimSpace(errout.String()), err)
	}
	var plan outcomeFlipPlan
	if err := json.Unmarshal(b, &plan); err != nil {
		return outcomeFlipPlan{}, deskkit.Unverifiable("invalid statusgen outcome flip plan", err)
	}
	return plan, nil
}

// planOutcomeFlip judges the exact pinned target tree with both edits on top
// of it. The forge must commit that same pair on that same parent as the verifier App, or refuse
// the entire write.
func planOutcomeFlip(root, head, branch, target, repoSlug string, record []byte, fg deskkit.Forge, fr deskkit.ForgeRepo, receipt deskkit.VerifierReceipt, outcome deskkit.WakeReceipt, options childOptions) (deskkit.WriteFileInput, error) {
	if head == "" {
		return deskkit.WriteFileInput{}, deskkit.Unverifiable("a verified flip requires an exact landed parent", nil)
	}
	runner, ok := deskkit.RoleAppLogin("verifier")
	if !ok {
		return deskkit.WriteFileInput{}, deskkit.Unverifiable("a verified flip requires a bound verifier identity", nil)
	}
	var ran struct {
		Source string `json:"source_sha"`
	}
	if err := json.Unmarshal(record, &ran); err != nil || ran.Source != receipt.Binding.Source {
		return deskkit.WriteFileInput{}, deskkit.Refused("a verified flip requires a record whose source_sha is the admitted source " + receipt.Binding.Source)
	}
	if err := noContraryRecord(root, outcome.Brief, receipt.Binding.Source); err != nil {
		return deskkit.WriteFileInput{}, err
	}
	landed, err := gitShowAt(root, "HEAD", receipt.Binding.Brief)
	if err != nil {
		return deskkit.WriteFileInput{}, deskkit.Unverifiable("cannot read the landed Evidence for the verified flip", err)
	}
	if !passOf(landed, receipt.EvidenceBinding()) {
		return deskkit.WriteFileInput{}, deskkit.Refused("the latest verdict in the Evidence must be a PASS that names this dispatch's attestation and no other")
	}
	pending, err := landingCommit(root, "HEAD", []boardEdit{{Path: target, Content: record}})
	if err != nil {
		return deskkit.WriteFileInput{}, err
	}
	with, err := os.MkdirTemp("", "deskevidence-flip-")
	if err != nil {
		return deskkit.WriteFileInput{}, deskkit.Unverifiable("cannot create the checkout for the verified flip", err)
	}
	defer func() { _ = os.RemoveAll(with) }()
	defer func() { _ = outcomeGit(root, "worktree", "remove", "--force", with).Run() }()
	if err := outcomeGit(root, "worktree", "add", "-q", "--detach", with, pending).Run(); err != nil {
		return deskkit.WriteFileInput{}, deskkit.Unverifiable("cannot check out the verified flip's candidate record", err)
	}
	plan, err := verifyOutcomeFlipPlanFn(with, outcome.Brief, receipt.Binding.Source, runner, receipt.EvidenceBinding(), options)
	if err != nil {
		return deskkit.WriteFileInput{}, err
	}
	readme := path.Join(path.Dir(receipt.Binding.Brief), "README.md")
	if plan.Record != readme || len(plan.Updated) == 0 {
		return deskkit.WriteFileInput{}, deskkit.Unverifiable("statusgen plan did not name the admitted brief's board", nil)
	}
	if err := refuseLinkedHomePath(root, readme); err != nil {
		return deskkit.WriteFileInput{}, err
	}
	prior, err := fg.ReadFile(fr, deskkit.ReadFileInput{File: readme, Ref: head})
	if err != nil {
		return deskkit.WriteFileInput{}, err
	}
	if err := plainFileRead(prior, fr, readme, head, "the verified flip's pinned board", false); err != nil {
		return deskkit.WriteFileInput{}, err
	}
	original, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(readme)))
	if err != nil {
		return deskkit.WriteFileInput{}, deskkit.Unverifiable("cannot read the pinned board for the verified flip", err)
	}
	if !prior.Exists || prior.SHA == "" || !bytes.Equal(prior.Content, original) || bytes.Equal(original, plan.Updated) {
		return deskkit.WriteFileInput{}, deskkit.Refused("verified flip requires a change to the exact pinned board")
	}
	if err := evidenceOutboundCheck(repoSlug, readme, addedLines(original, plan.Updated), plan.Updated); err != nil {
		return deskkit.WriteFileInput{}, err
	}
	if err := checkPairedClosure(root, target, readme, plan.Updated, record, outcome.Brief, options); err != nil {
		return deskkit.WriteFileInput{}, err
	}
	return deskkit.WriteFileInput{
		File: readme, Branch: branch, Content: plan.Updated, ExpectedSHA: prior.SHA, ExpectedHead: head,
		Companions: []deskkit.CompanionFile{{File: target, Content: record}},
	}, nil
}

// noContraryRecord refuses when a landed record of this brief says, of the very source the flip
// credits, anything but a pass. A later record never replaces that one.
func noContraryRecord(root, brief, source string) error {
	records, err := deskkit.ReadVerifyOutcomes(root)
	if err != nil {
		return deskkit.Unverifiable("cannot read the landed outcome records for the verified flip", err)
	}
	for _, r := range records {
		var ran struct {
			Outcome string
			Source  string `json:"source_sha"`
		}
		if r.Brief != brief || json.Unmarshal(r.Raw, &ran) != nil || len(ran.Source) < 7 ||
			!strings.HasPrefix(source, strings.ToLower(ran.Source)) || evaluation.ClassifyOutcome(ran.Outcome) == evaluation.OutcomePass {
			continue
		}
		return deskkit.Refused(cmp.Or(r.Path, r.Source) + " records " + ran.Outcome + " at " + ran.Source + ", the source this flip credits; verify a later source")
	}
	return nil
}

// passOf: the last verdict in the brief's Evidence is a PASS, and between the verdict before it and
// this one the only attestation is binding.
func passOf(brief []byte, binding string) bool {
	_, evidence, _ := strings.Cut(string(brief), "\n## Evidence\n")
	evidence, _, _ = strings.Cut(evidence, "\n## ")
	var since, named []string // of the run now read, and of the last run with a verdict
	last := briefdoc.VerdictNone
	briefdoc.WalkVerdictLines(evidence, func(line string, tokens []briefdoc.Verdict) {
		if line = strings.TrimSpace(line); strings.HasPrefix(line, "Verification-Attestation: ") {
			since = append(since, line)
		}
		if len(tokens) > 0 {
			last, named, since = tokens[len(tokens)-1], since, nil
		}
	})
	return last == briefdoc.VerdictPass && len(named) > 0 && !slices.ContainsFunc(named, func(l string) bool { return l != binding })
}

func checkPairedClosure(root, target, readme string, updated, record []byte, brief string, options childOptions) error {
	pair := []boardEdit{{Path: readme, Content: updated}, {Path: target, Content: record}}
	before, after, err := lintPair(root, pair, options, func(options childOptions) error {
		if _, err := closureCheckFn(root, brief, options); err != nil {
			return err
		}
		return gateVerifiedSidecarLanding(target, root, nil, record, false, options)
	})
	if err != nil {
		return err
	}
	if err := requireCleanClosure(after, map[string]bool{brief: true}); err != nil {
		return err
	}
	introduced, excused := attributeIntroduced(before, after, flipScope(readme, brief))
	printExcused(stderr, readme, excused)
	if len(introduced) > 0 {
		return deskkit.Refused("verified flip would introduce statusgen PROBLEM(s):\n" + strings.Join(introduced, "\n"))
	}
	return nil
}
