package kit

// ScanFinding says which scan rule refused and where, never with the text itself.
type ScanFinding struct {
	Rule   string
	Line   int // from 1
	Length int
	Shape  string // redacted: the ends and the character classes
	// Path and Side are set when Line was mapped back from a diff to a file.
	Path, Side string
}

func (f *ScanFinding) Error() string { return f.Explain() }

func (f *ScanFinding) Explain() string { return "" }
