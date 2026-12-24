package legacy

import "strings"

// Strip takes the Verify and run tables that Facts reads out of a brief's body and returns
// them. Every other line stays as it was.
func Strip(body string) (rest string, tables []string) {
	d := read(Input{Body: strings.ReplaceAll(body, "\r\n", "\n")})
	raw := strings.SplitAfter(body, "\n")
	gone := make([]bool, len(raw))
	take := func(at int, ts []table) {
		for _, t := range ts {
			tables = append(tables, strings.Join(raw[at+t.from:at+t.to], ""))
			for i := t.from; i < t.to; i++ {
				gone[at+i] = true
			}
		}
	}
	take(d.verifyAt, d.verify)
	take(d.evAt, d.runs)
	var b strings.Builder
	for i, l := range raw {
		if !gone[i] {
			b.WriteString(l)
		}
	}
	return b.String(), tables
}
