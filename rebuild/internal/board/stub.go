package board

type recordOwed struct{}

func (v *View) intakeView() string    { return "" }
func (v *View) findingsView() string  { return "" }
func (v *View) intakeFiles() []string { return nil }
func latestPass(string) (p struct {
	stamp    string
	stampErr error
}, err error) {
	gap("latest pass")
	return
}
