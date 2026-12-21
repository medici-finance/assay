package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/medici-finance/assay/deskcore/attestation"
)

// Cross-repository transition admission (desktools-v2/83, DR-crossrepo-transition).
//
// A version-2 binding admits a brief tracked in one repository (binding.Repo,
// checked out as the tracking checkout that holds the brief) and delivered in
// another (binding.SourceRepo, checked out as the deliverable home the rows run
// in). An acceptance record for such a brief is planned exactly as a
// same-repository one is, with the tracking checkout as the brief's
// repository: every coordinate, the history walks and the approval resolve
// there. What this file adds is the binding of that plan to the attested
// coordinates:
//
//   - before planning, crossRepoTransitionAdmission: the binding is a complete
//     version-2 binding for this home and brief (crossRepoBindingProblem, which
//     includes the brief bytes against BriefSHA256), the brief's path in the
//     tracking checkout is binding.Brief, the tracking checkout is clean at
//     binding.TrackingSource, and the deliverable home is clean at
//     binding.Source;
//   - during planning, crossRepoTransitionBinding: the approval read compares
//     the tracking checkout's origin with binding.Repo before any forge read,
//     and reads the approval, and every Evidence-Repair approval, from
//     binding.Repo with brief= binding.Brief (acceptanceStep);
//   - after planning, crossRepoPlanBound: the brief digest, the tracking
//     checkout and the deliverable home again, so a brief or checkout that
//     moved while the plan was computed refuses.
//
// planCrossRepoAcceptance is the one entry point. The host lane, the bracket
// open and the bracket close all plan through it, and any later caller that
// must plan an acceptance record under a version-2 binding is meant to reuse
// it rather than call planAcceptanceRecord directly.

// crossRepoTransitionBinding is the version-2 binding the acceptance plan in
// progress is bound to, or nil when the plan is a same-repository one. It is
// set only by planCrossRepoAcceptance, for the duration of one plan, and read
// only by acceptanceStep's approval read.
var crossRepoTransitionBinding *attestation.Binding

// crossRepoTransitionAdmission is the admission check for an acceptance record
// under a version-2 binding b, for the deliverable home and the tracking brief.
// It contacts no forge. A nil error admits.
func crossRepoTransitionAdmission(b attestation.Binding, home, brief string) error {
	if b.Version != 2 {
		return fmt.Errorf("cross-repository transition admission requires a version-2 binding, got version %d", b.Version)
	}
	if err := crossRepoBindingProblem(b, home, brief); err != nil {
		return err
	}
	return crossRepoPlanBound(b, home, brief)
}

// crossRepoPlanBound is the part of the admission that is checked again after
// planning: the brief digest first, then the tracking checkout, then the
// deliverable home.
func crossRepoPlanBound(b attestation.Binding, home, brief string) error {
	if err := crossRepoBriefDigestProblem(b, brief); err != nil {
		return err
	}
	if err := crossRepoTrackingProblem(b, brief); err != nil {
		return err
	}
	full, ok := (coverageRepo{root: home}).ResolveCommit("HEAD")
	if !ok || !isObjectID(full) || strings.Contains(treeSHA(home), "+") {
		return fmt.Errorf("cross-repository transition admission requires a clean deliverable home at the bound source %s", b.Source)
	}
	if full != b.Source {
		return fmt.Errorf("the deliverable home is at %s, not the bound source %s", full, b.Source)
	}
	return nil
}

// crossRepoBriefDigestProblem compares the brief's bytes with the binding's
// BriefSHA256. Before planning crossRepoBindingProblem makes the same
// comparison; after planning this is the comparison, made before the
// cleanliness check so a brief edited during planning is refused by its bytes.
func crossRepoBriefDigestProblem(b attestation.Binding, brief string) error {
	raw, err := os.ReadFile(brief)
	if err != nil {
		return fmt.Errorf("the cross-repository brief: %w", err)
	}
	if sum := sha256.Sum256(raw); hex.EncodeToString(sum[:]) != b.BriefSHA256 {
		return fmt.Errorf("the brief %s does not hold the bytes the binding admits (sha256 %s, binding %s)", brief, hex.EncodeToString(sum[:]), b.BriefSHA256)
	}
	return nil
}

// crossRepoTrackingProblem checks the tracking checkout that holds brief: the
// brief's repository-relative path there is the binding's Brief, and the
// checkout is clean at the binding's TrackingSource.
//
// The tracking checkout is the brief's resolved path with the bound Brief
// removed from its end, and it must be a repository root. It is derived from
// the binding rather than asked of Git, so admission adds no native Git
// seam caller (statusgen/git-launches.json). acceptanceStep still resolves
// the brief's repository top during planning and refuses, before any forge
// read, when the brief's path there is not binding.Brief
// (crossRepoApprovalRepo), so a brief inside a nested repository is refused
// there.
func crossRepoTrackingProblem(b attestation.Binding, brief string) error {
	top, err := crossRepoTrackingTop(b, brief)
	if err != nil {
		return err
	}
	if _, err := os.Lstat(filepath.Join(top, ".git")); err != nil {
		return fmt.Errorf("the brief's path in the tracking checkout is not the bound brief %s: %s is not a repository root", b.Brief, top)
	}
	full, ok := (coverageRepo{root: top}).ResolveCommit("HEAD")
	if !ok || !isObjectID(full) || strings.Contains(treeSHA(top), "+") {
		return fmt.Errorf("cross-repository transition admission requires a clean tracking checkout at the bound tracking source %s", b.TrackingSource)
	}
	if full != b.TrackingSource {
		return fmt.Errorf("the tracking checkout is at %s, not the bound tracking source %s", full, b.TrackingSource)
	}
	return nil
}

// crossRepoTrackingTop is the tracking tree that holds brief under b: the
// brief's resolved path with the bound Brief removed from its end. It is
// derived from the binding, never asked of Git, so it is the same derivation
// on the host, where the tree is a checkout, and inside a container, where it
// is a read-only mount that need not carry the checkout's git directory.
func crossRepoTrackingTop(b attestation.Binding, brief string) (string, error) {
	canonical, err := filepath.EvalSymlinks(brief)
	if err != nil {
		return "", fmt.Errorf("cross-repository transition admission cannot resolve the brief: %w", err)
	}
	suffix := "/" + b.Brief
	slashed := filepath.ToSlash(canonical)
	if b.Brief == "" || !strings.HasSuffix(slashed, suffix) {
		return "", fmt.Errorf("the brief's path in the tracking checkout is not the bound brief %s", b.Brief)
	}
	top := strings.TrimSuffix(slashed, suffix)
	if top == "" {
		return "", fmt.Errorf("the brief %s puts its tracking checkout at the file-system root", canonical)
	}
	return filepath.FromSlash(top), nil
}

// crossRepoApprovalRepo is acceptanceStep's approval repository under a
// version-2 binding: the tracking checkout's origin repository must be
// binding.Repo (owner/name, case-insensitive), and binding.Repo is then the
// repository read and written into the payload's repo=; the brief's path must
// be binding.Brief. Outside a cross-repository plan it returns origin and rel
// unchanged. A non-empty why refuses before any forge read.
func crossRepoApprovalRepo(origin, rel string) (repo, why string) {
	b := crossRepoTransitionBinding
	if b == nil {
		return origin, ""
	}
	if !strings.EqualFold(origin, b.Repo) {
		return "", fmt.Sprintf("the tracking checkout's origin names %s, not the bound tracking repository %s; the approval is read only from the bound repository", origin, b.Repo)
	}
	if rel != b.Brief {
		return "", fmt.Sprintf("the brief %s is not the bound tracking brief %s", rel, b.Brief)
	}
	return b.Repo, ""
}

// planCrossRepoAcceptance plans an acceptance record for a version-2 binding:
// admission, the plan bound to the binding, and admission again after it.
func planCrossRepoAcceptance(b attestation.Binding, home, path, verify, evidence, record string) (protectedPlan, string, bool, string) {
	refuse := func(why string) (protectedPlan, string, bool, string) {
		return protectedPlan{}, "", false, "cross-repository transition admission refused; no row ran: " + why
	}
	// A re-baselined delivery (#8881) has no cross-repository admission: its
	// fresh-witness and payload rules are defined for a run in the tracking
	// repository only, so a Re-Baseline record refuses here, before any forge
	// read, on the host lane and at bracket open and close alike.
	if _, descriptor, _, _ := readAcceptanceRecord(record); len(protectedMarkersNamed(normalizeProtectedEvidence(descriptor), rebaselinePrefix)) > 0 {
		return refuse("a Re-Baseline record is admitted only on a same-repository run")
	}
	if err := crossRepoTransitionAdmission(b, home, path); err != nil {
		return refuse(err.Error())
	}
	bound := b
	previous := crossRepoTransitionBinding
	crossRepoTransitionBinding = &bound
	plan, descriptor, transition, why := planAcceptanceRecord(path, verify, evidence, record)
	crossRepoTransitionBinding = previous
	if why != "" {
		return protectedPlan{}, descriptor, transition, why
	}
	if err := crossRepoPlanBound(b, home, path); err != nil {
		return refuse("changed during planning: " + err.Error())
	}
	return plan, descriptor, transition, ""
}
