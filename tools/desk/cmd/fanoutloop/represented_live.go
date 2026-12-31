package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// represented_live.go — the LIVE wiring of `plan`'s already-represented PR-list transport.
//
// represented.go declares `representedPRs` as a nil-by-default package var (the shipped offline
// build performs no forge read and `plan` offers rows as before). #1458 left it deferred behind
// "the typed open+merged-changes op is the cutover work"; that op now exists
// (deskkit.ListChanges / deskkit.RepresentedPRRefs), so main() assigns liveRepresentedPRs to it —
// the same shape deskdispatch's phantom check is wired with. Tests call cmdPlan/run directly (not
// main()) and keep the nil default, so the offline reference build and every test stay inert
// unless they wire their own recorded transport.
//
// The read goes through the typed Forge seam (never a forge CLI), so activating it does not
// re-open the closed forge surface (internal/forgeban; TestNoForgeCLIShellout). The forge is
// resolved through productionForgeResolver — the session's own role, no ambient-credential
// fallback — exactly as the claim-release sink resolves its forge.
func liveRepresentedPRs(repo string) ([]deskkit.PRRef, bool, error) {
	owner, name, ok := strings.Cut(strings.TrimSpace(repo), "/")
	if !ok || owner == "" || name == "" {
		return nil, false, fmt.Errorf("represented-PR read: target repo %q is not owner/name", repo)
	}
	fg, ferr := productionForgeResolver(deskkit.ForgeRepo{Owner: owner, Name: name})
	if ferr != nil {
		return nil, false, ferr
	}
	refs, incomplete, rerr := deskkit.RepresentedPRHistory(fg, deskkit.ForgeRepo{Owner: owner, Name: name})
	if rerr != nil {
		return nil, false, rerr
	}
	if incomplete {
		// The seam read the most-recently-updated window up to its page ceiling and the repo holds
		// more open+merged changes than that. The flag is RETURNED, not just reported: a queued
		// brief whose delivering PR is older than the window is absent from it, and absence from an
		// incomplete list is could-not-check (#5853). representedSourceFor looks each candidate the
		// window missed up by its `Brief:` trailer rather than offering it as IMPLEMENT.
		fmt.Fprintf(os.Stderr, "fanoutloop: NOTICE — %s has more open+merged changes than the "+
			"represented-PR read's recent-window ceiling; candidates the window did not represent "+
			"are looked up by their `Brief:` trailer\n", repo)
	}
	return refs, incomplete, nil
}

// liveBriefChangeLookup is briefChangeLookup's shipped transport: deskkit.ChangesByBriefReader over
// the session's own forge (productionForgeResolver), the same complete body-marker search the
// decision-gate discovery uses. A backend without that search is an error, which the caller turns
// into could-not-check for the brief, never "no PR".
func liveBriefChangeLookup(repo, briefID string) ([]deskkit.PRRef, error) {
	owner, name, ok := strings.Cut(strings.TrimSpace(repo), "/")
	if !ok || owner == "" || name == "" {
		return nil, fmt.Errorf("brief-trailer lookup: target repo %q is not owner/name", repo)
	}
	fr := deskkit.ForgeRepo{Owner: owner, Name: name}
	fg, ferr := productionForgeResolver(fr)
	if ferr != nil {
		return nil, ferr
	}
	lookup := deskkit.ChangesByBriefReader(fg)
	if lookup == nil {
		return nil, fmt.Errorf("this forge backend has no `Brief:` trailer search")
	}
	return lookup(fr, briefID)
}

// liveRepresentedPRFiles is representedPRFiles' shipped transport: one PR's changed-file list, read
// through the typed Forge seam under the session's own role and reconciled against the forge's own
// count (deskkit.CompleteChangedFiles) — a list that cannot be proven complete is an error, never a
// partial answer that could hide the code making the PR a delivery.
func liveRepresentedPRFiles(repo string, number int) ([]deskkit.ChangedFile, error) {
	owner, name, ok := strings.Cut(strings.TrimSpace(repo), "/")
	if !ok || owner == "" || name == "" {
		return nil, fmt.Errorf("changed-file read: target repo %q is not owner/name", repo)
	}
	fr := deskkit.ForgeRepo{Owner: owner, Name: name}
	fg, ferr := productionForgeResolver(fr)
	if ferr != nil {
		return nil, ferr
	}
	return deskkit.CompleteChangedFiles(fg, fr, number)
}

// liveRepresentedPRBatchFiles reuses the admitted shared planning reader. Unsupported
// backends retain native complete reads; no new credential or query owner is introduced.
func liveRepresentedPRBatchFiles(repo string, numbers []int) map[int]deskkit.PendingChangeObservation {
	owner, name, ok := strings.Cut(strings.TrimSpace(repo), "/")
	var fg deskkit.Forge
	var err error
	fr := deskkit.ForgeRepo{Owner: owner, Name: name}
	if !ok || owner == "" || name == "" {
		err = fmt.Errorf("changed-file read: target repo %q is not owner/name", repo)
	} else {
		fg, err = productionForgeResolver(fr)
	}
	if err != nil {
		out := map[int]deskkit.PendingChangeObservation{}
		for _, n := range numbers {
			out[n] = deskkit.PendingChangeObservation{Err: err}
		}
		return out
	}
	return representedFilesBatch(fg, fr, numbers, deskkit.PendingChangeBatchReader(fg))
}

// The compact projection intentionally omits previous paths. A rename/copy cannot
// reach BriefAuthoringOnly until the complete native reader supplies its ancestry,
// bound to the same metadata observation. Errors remain errors, never a second vote.
func representedFilesBatch(fg deskkit.Forge, fr deskkit.ForgeRepo, numbers []int, batch func(deskkit.ForgeRepo, []int) map[int]deskkit.PendingChangeObservation) map[int]deskkit.PendingChangeObservation {
	out := map[int]deskkit.PendingChangeObservation{}
	if batch == nil {
		for _, n := range numbers {
			pr, files, err := deskkit.CompleteChangedFilesOf(fg, fr, n)
			out[n] = deskkit.PendingChangeObservation{PR: pr, Files: files, Err: err}
		}
		return out
	}
	observed := batch(fr, numbers)
	for _, n := range numbers {
		ob, ok := observed[n]
		if !ok {
			ob.Err = fmt.Errorf("complete changed-file observation absent")
		}
		if ob.Err == nil && (ob.PR == nil || ob.PR.Number != n || len(ob.Files) != ob.PR.ChangedFiles) {
			ob.Err = fmt.Errorf("incomplete changed-file observation")
		}
		// Native singleton and overflow reads already preserve previous paths.
		// Only a compact rename/copy with absent ancestry needs supplementation.
		if ob.Err == nil {
			for _, f := range ob.Files {
				if (f.Status != "renamed" && f.Status != "copied") || f.PreviousFilename != "" {
					continue
				}
				pr, files, err := deskkit.CompleteChangedFilesOf(fg, fr, n)
				if err == nil && (pr.HeadSHA != ob.PR.HeadSHA || pr.ChangedFiles != ob.PR.ChangedFiles) {
					err = fmt.Errorf("pending change moved during ancestry fallback")
				}
				ob = deskkit.PendingChangeObservation{PR: pr, Files: files, Err: err}
				break
			}
		}
		out[n] = ob
	}
	return out
}
