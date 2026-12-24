package board

import (
	"cmp"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
)

// controlPathRe are the files whose change alters a check: lint sources, desk guards, workflows and verify scripts.
var controlPathRe = regexp.MustCompile(`^(?:statusgen/[^/]+\.go|tools/desk/.+\.go|\.github/workflows/[^/]+\.ya?ml|docs/streams/[^/]+/verify\.d/.+\.sh)$`)

var sharedSurfaceWords = []string{"shared surface", "shared-surface", "cross-component", "cross component", "end-to-end", "end to end"}

var obligationWhy = map[string]string{
	"flow":        "the change spans more than one component (declared paths cross top-level directories, or the task names a shared surface), so a row exercising the cross-component path end to end is owed",
	"dereference": "the brief declares a deliverable that asserts checkable facts, so a row that resolves a claim rather than counting its presence is owed",
}

// branchChanges are the paths this branch and the working tree change from main; false when that cannot be read.
func (v *View) branchChanges() (map[string]bool, bool) {
	set := once(v, "branch changes", func() map[string]bool {
		base := v.git.mergeBase(remoteMain)
		if base == "" {
			return nil
		}
		committed, err := v.git.run("diff", "--name-only", base+"...HEAD")
		if err != nil {
			return nil
		}
		set := map[string]bool{}
		add := func(p string) {
			if p = filepath.ToSlash(strings.TrimSpace(p)); p != "" {
				set[p] = true
			}
		}
		for p := range strings.SplitSeq(committed, "\n") {
			add(p)
		}
		status, _ := v.git.run("status", "--porcelain", "--untracked-files=all")
		for line := range strings.SplitSeq(status, "\n") {
			if len(line) >= 4 {
				for p := range strings.SplitSeq(line[3:], " -> ") {
					add(strings.Trim(strings.TrimSpace(p), `"`))
				}
			}
		}
		return set
	})
	return set, set != nil
}

// owedRows are the kinds of Verify row a changed brief's declared work calls for; control is the changed check that calls for a mutation row.
func owedRows(bf *BriefFile, changed map[string]bool) (owed []string, control string) {
	for _, p := range bf.DeclaredPaths {
		if base := path.Base(p); strings.HasSuffix(p, ".md") && base != "README.md" && !strings.HasPrefix(base, "brief-") {
			owed = []string{"dereference"}
			break
		}
	}
	var tops []string
	for _, p := range bf.DeclaredPaths {
		top, _, _ := strings.Cut(p, "/")
		addOnce(&tops, top)
		for c := range changed {
			if (c == p || strings.HasPrefix(c, strings.TrimSuffix(p, "/")+"/")) && controlPathRe.MatchString(c) && !strings.HasSuffix(c, "_test.go") {
				control = min(cmp.Or(control, c), c)
			}
		}
	}
	task := strings.ToLower(briefdoc.Section(bf.Body, "Task", true))
	if len(tops) > 1 || slices.ContainsFunc(sharedSurfaceWords, func(w string) bool { return strings.Contains(task, w) }) {
		owed = append(owed, "flow")
	}
	if control != "" {
		owed = append(owed, "mutation")
	}
	return owed, control
}

func obligations(v *View) (r report) {
	const tag = "[verify-obligation] "
	changed, ok := v.branchChanges()
	if !ok {
		r.note("%s", tag+"Verify-row obligation derivation COULD-NOT-CHECK — the branch diff against "+remoteMain+
			" is unavailable (no git dir, an unresolvable base, or a shallow clone), so the shape of the "+
			"change cannot be read and no obligation can be derived. This is could-not-check, NOT a pass and NOT "+
			"\"nothing is owed\": a change whose diff cannot be read is not a change that owes nothing. The mutation "+
			"obligation runs DEGRADED here (the same fail-open posture as the UNRUN gate) — if this is CI, fetch "+
			remoteMain+" before the lint step so the gate can evaluate this branch's changes. This line checks the "+
			"PRESENCE of an obligation row, never its adequacy — that stays the reviewer's call (spec §3 D7) — mistake-proofing/06")
		return r
	}
	for c := range v.cards(v.checked) {
		bf := c.File
		if !changed[v.rel(bf.Path)] {
			continue
		}
		owed, control := owedRows(bf, changed)
		for _, kind := range owed {
			if slices.ContainsFunc(verifyRowsOf(bf), func(row VerifyRow) bool { return slices.Contains(row.Obligations, kind) }) {
				continue
			}
			if kind == "mutation" {
				r.prob(tag+"brief %s (%s) changed a check-shaped control (%s) but declares no `+mutation` Verify row. A change that adds or alters a control MUST carry a row that BREAKS the guarded thing and proves the control reddens (spec D1). Add `+mutation` to the relevant Verify row's `Class` cell (e.g. `check +mutation`); the mutation harness at `tools/desk/cmd/muhar` is the recommended way to produce the demonstration. This check verifies the PRESENCE of the row, NOT its adequacy — whether the mutation is real and actually reddens the guard stays the reviewer's call (spec §3 D7), so this floor does NOT replace the reviewer question \"does a row prove this reddens when the guarded thing is broken?\" — mistake-proofing/06", bf.Brief, bf.Path, control)
			} else {
				r.note(tag+"brief %s (%s) owes a `+%s` Verify-row obligation — %s — but no Verify row declares one. Add the obligation token to the relevant row's `Class` cell (e.g. `check +%s`), or if the row genuinely does not apply, say why in review. This checks the PRESENCE of the obligation row, not its ADEQUACY — whether the row actually discharges the obligation stays the reviewer's call (spec §3 D7) — mistake-proofing/03", bf.Brief, bf.Path, kind, obligationWhy[kind], kind)
			}
		}
	}
	return r.sorted()
}

// verifyEdits guards delivered Verify tables against edits, in a pull-request job only.
func verifyEdits(*View) (r report) {
	if in(os.Getenv("GITHUB_EVENT_NAME"), "pull_request", "pull_request_target") {
		gap("the Verify edit guard of a pull-request job")
	}
	return r
}
