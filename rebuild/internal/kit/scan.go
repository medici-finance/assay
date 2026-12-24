package kit

import (
	"errors"
	"fmt"
	"io"
	"strconv"
)

// ScanFinding says which scan rule refused and where, never with the text itself.
type ScanFinding struct {
	Rule   string
	Line   int // from 1
	Length int
	Shape  string // redacted: the ends and the character classes
	// Path and Side are set when Line was mapped back from a diff to a file; Line is then 0 when unknown.
	Path, Side string
}

func (f *ScanFinding) Error() string { return f.Explain() }

func (f *ScanFinding) Explain() string {
	if f.Path == "" && f.Side == "" {
		return fmt.Sprintf("scan-explain: rule=%s line=%d length=%d shape=%s", f.Rule, f.Line, f.Length, f.Shape)
	}
	line := "unknown"
	if f.Line > 0 {
		line = strconv.Itoa(f.Line)
	}
	return fmt.Sprintf("scan-explain: rule=%s line=%s path=%s side=%s length=%d shape=%s",
		f.Rule, line, or(DisplayPath(f.Path), "unknown"), or(f.Side, "unknown"), f.Length, f.Shape)
}

// MaybeExplain prints the finding behind err when --explain was given.
func MaybeExplain(w io.Writer, explain bool, err error) {
	var f *ScanFinding
	if explain && errors.As(err, &f) {
		fmt.Fprintln(w, f.Explain())
	}
}

// DisplayPath quotes a path that holds anything but plain graphic characters.
func DisplayPath(p string) string {
	if q := strconv.QuoteToGraphic(p); q != `"`+p+`"` {
		return q
	}
	return p
}
