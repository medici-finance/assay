package board

import (
	"path/filepath"
)

// board computes the generated view of a repository whose sources are clean, and says what its next-up list lacks.
func (v *View) board(notices []string) int {
	code, told := 0, false
	v.try("board-view", func() {
		v.applyHolds()
		v.applyFindings()
		for _, s := range v.streams {
			s.LastTouch = v.lastTouched("docs/streams/" + filepath.Base(s.Dir))
		}
		stamps := v.criticalStamps()
		stale := v.staleImplemented(v.lastMoves())
		next := v.nextUp()
		more, unclaimed := v.nextUpNotices(next)
		for _, r := range []report{stamps, stale, {N: v.drives().warnings}, more} {
			notices = append(notices, r.N...)
		}
		if unclaimed != "" && v.RequireClaims {
			rep := v.printNotices(notices)
			told = true
			printProblems([]string{"claim filtering could not be established and --require-claims is set: " + next.claims.reason})
			code = v.failed(rep, 1)
			return
		}
		rep := v.printNotices(notices)
		told = true
		if v.Mode == "lint" {
			v.verdict(rep, 0)
			return
		}
		gap("rendering")
	})
	if !told {
		v.printNotices(notices)
	}
	return code
}
