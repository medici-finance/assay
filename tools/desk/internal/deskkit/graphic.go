package deskkit

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// GraphicText is s with every character that is not graphic (strconv.IsGraphic) written as its Go
// escape: control characters, C1 and bidi characters among them, and bytes that are not UTF-8. The
// rest stays as it is, where DisplayPath quotes the whole text. A message that names something read
// from disk cannot move the cursor, reorder its line or start another.
func GraphicText(s string) string {
	var b strings.Builder
	for len(s) > 0 {
		r, n := utf8.DecodeRuneInString(s)
		if (r == utf8.RuneError && n == 1) || !strconv.IsGraphic(r) {
			q := strconv.QuoteToGraphic(s[:n])
			b.WriteString(q[1 : len(q)-1])
		} else {
			b.WriteString(s[:n])
		}
		s = s[n:]
	}
	return b.String()
}

// GraphicJSON is the JSON document b for a terminal: the same value, with every character that is
// not graphic written as a JSON escape. encoding/json escapes only those below a space and leaves
// DEL, C1 and bidi characters. The white space between values stays.
func GraphicJSON(b []byte) []byte {
	out := make([]byte, 0, len(b))
	for _, r := range string(b) {
		switch {
		case strconv.IsGraphic(r) || r == '\n' || r == '\r' || r == '\t':
			out = utf8.AppendRune(out, r)
		case r > 0xffff:
			hi, lo := utf16.EncodeRune(r)
			out = fmt.Appendf(out, `\u%04x\u%04x`, hi, lo)
		default:
			out = fmt.Appendf(out, `\u%04x`, r)
		}
	}
	return out
}
