package main

// Reconcile uses the same diff classifier as the approval/provenance resolver.
// Evidence and status bookkeeping cannot establish an implementation. Neither
// the PR's author, title nor a VERIFY FAIL string decides this question.

import (
	"fmt"
	"regexp"
	"strings"
)

type shapeResult struct {
	shape prShape
	err   error
}

// notImplementation excludes authoring, Evidence-only and, for a code brief,
// documentation-only carriers. Declared partials stay in the lifecycle input (as
// in-progress); nonDelivery adds that exclusion for the historical backfill reader.
func (a *authoringClassifier) notImplementation(number int, briefID string) (bool, error) {
	only, err := a.authoringOnly(number, briefID)
	if err != nil || only {
		return only, err
	}
	if only, err = a.evidenceOnly(number, briefID); err != nil || only {
		return only, err
	}
	// derived-board/12: a code brief is not delivered by a PR that changed only
	// documentation. The file list was read (and its error returned) above.
	if docsOnlyWitnessRule && a.codeBriefs[canonicalBriefKey(briefID)] && prDocsOnly(a.files(number).files) {
		if a.stderr != nil {
			_, _ = fmt.Fprintf(a.stderr, "reconcile: NOTICE — PR #%d names %s, a brief whose deliverables include code, but changes only documentation "+
				"(docs/, changelog/ and .md files), so it is not a witness that the brief is implemented\n", number, canonicalBriefKey(briefID))
		}
		return true, nil
	}
	return false, nil
}

// evidenceOnly reports whether PR number only changes Evidence or status bookkeeping.
func (a *authoringClassifier) evidenceOnly(number int, briefID string) (bool, error) {
	files := a.files(number).files
	shape := prShape{}
	for _, f := range files {
		shape.Files = append(shape.Files, f.Filename)
		if f.PreviousFilename != "" {
			shape.RenamedFrom = append(shape.RenamedFrom, f.PreviousFilename)
		}
	}
	if !evidencePathsOnly(shape) {
		return false, nil
	}
	// Outcome/status-only paths need no hunk read. Brief/README edits require
	// immutable head content and patches from the existing complete-shape reader.
	only, _ := evidenceOnlyReason(shape)
	if !only {
		r, ok := a.shapes[number]
		if !ok {
			r.shape, r.err = reconcileFlipSource(modelReviewer().Forge, a.client.token).PRShape(a.repo, number)
			a.shapes[number] = r
		}
		if r.err != nil {
			return false, r.err
		}
		shape = r.shape
		if len(shape.Files) == 0 {
			return false, fmt.Errorf("PR #%d shape has no changed files", number)
		}
		if evidencePathsOnly(shape) {
			for _, p := range shape.Files {
				if !isStreamReadmePath(p) && !isStreamBriefPath(p) {
					continue
				}
				patch, _, why := patchAndHead(shape, p)
				if why != "" {
					return false, fmt.Errorf("%s", why)
				}
				if _, err := parsePatchChanges(patch); err != nil {
					return false, fmt.Errorf("unreadable patch for %s: %w", p, err)
				}
			}
		}
		only, _ = evidenceOnlyReason(shape)
	}
	if only && a.stderr != nil {
		_, _ = fmt.Fprintf(a.stderr, "reconcile: NOTICE — PR #%d names %s but only changes Evidence or status bookkeeping, so it is not an implementation witness\n", number, briefID)
	}
	return only, nil
}

// This is only a read-cost filter. evidenceOnlyReason owns the actual decision;
// these are its shared path predicates, not a second hunk classifier.
func evidencePathsOnly(shape prShape) bool {
	if len(shape.Files) == 0 || len(shape.RenamedFrom) != 0 {
		return false
	}
	for _, p := range shape.Files {
		if !isCanonicalRepoPath(p) || !(p == "STATUS.md" || isVerifyOutcomePath(p) || isStreamReadmePath(p) || isStreamBriefPath(p)) {
			return false
		}
	}
	return true
}

// docsOnlyWitnessRule is the derived-board/12 rule's test seam: a test switches it
// off to watch a documentation-only witness of a code brief come back.
var docsOnlyWitnessRule = true

// isDocPath reports whether p is a documentation path: under docs/ or changelog/,
// or ending .md. An absolute or escaping path is not.
func isDocPath(p string) bool {
	p = cleanRepoPath(p)
	if p == "" || p == "." || strings.HasPrefix(p, "/") || p == ".." || strings.HasPrefix(p, "../") {
		return false
	}
	return strings.HasPrefix(p, "docs/") || strings.HasPrefix(p, "changelog/") || strings.HasSuffix(p, ".md")
}

// prDocsOnly reports whether a PR's file list is non-empty and every path, both
// halves of a rename included, is a documentation path.
func prDocsOnly(files []prFile) bool {
	if len(files) == 0 {
		return false
	}
	for _, f := range files {
		if !isDocPath(f.Filename) || (f.PreviousFilename != "" && !isDocPath(f.PreviousFilename)) {
			return false
		}
	}
	return true
}

// deliverableExtRe matches a code span that ends in a file extension.
var deliverableExtRe = regexp.MustCompile(`\.[a-z0-9]{1,5}$`)

// codeBriefBody reports whether a brief body names at least one path outside
// documentation: on its Context `files:` line (read by extractContextDeclaredPaths,
// inline or list form) or as a code span in `## Deliverables` with no spaces that
// contains `/` or ends in a file extension. No path, or documentation paths only,
// is not a code brief.
func codeBriefBody(body string) bool {
	paths, _ := extractContextDeclaredPaths(body)
	for _, p := range paths {
		if !isDocPath(p) {
			return true
		}
	}
	for _, m := range backtickSpanRe.FindAllStringSubmatch(extractSectionByPrefix(body, "Deliverables"), -1) {
		s := strings.TrimSpace(m[1])
		if s == "" || strings.ContainsAny(s, " \t") || strings.Contains(s, "://") {
			continue
		}
		if (strings.Contains(s, "/") || deliverableExtRe.MatchString(s)) && !isDocPath(s) {
			return true
		}
	}
	return false
}

// codeBriefFile classifies the brief at path. A file that cannot be read or parsed,
// or carries no frontmatter, is not classified as a code brief: the PR keeps
// today's answer.
func codeBriefFile(path string) bool {
	bf, ok, err := parseBriefFile(path)
	if err != nil || !ok || bf == nil {
		return false
	}
	return codeBriefBody(bf.Body)
}

// readCodeBriefs lists, by canonical key, the code briefs on the board under
// boardRoot. A board that cannot be read classifies nothing.
func readCodeBriefs(boardRoot string) map[string]bool {
	out := map[string]bool{}
	data, _, err := loadReconcileFoldData(boardRoot)
	if err != nil {
		return out
	}
	for _, d := range data {
		if d.parsed && codeBriefFile(d.path) {
			out[canonicalBriefKey(d.ident.ID)] = true
		}
	}
	return out
}
