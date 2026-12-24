package board

// board computes the generated view of a repository whose sources are clean.
func (v *View) board(notices []string) int {
	v.try("board-view", func() { v.applyHolds() })
	v.try("board-view", func() { gap("rendering") })
	rep := v.printNotices(notices)
	v.verdict(rep, 0)
	return 0
}
