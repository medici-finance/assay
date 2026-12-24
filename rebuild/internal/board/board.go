package board

// board computes the generated view of a repository whose sources are clean.
func (v *View) board(notices, offBoard []string) int {
	v.try("board-view", func() { gap("rendering") })
	rep := v.printNotices(notices)
	printProblems(offBoard)
	v.verdict(rep, len(offBoard))
	return 0
}
