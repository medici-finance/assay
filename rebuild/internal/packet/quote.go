package packet

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/medici-finance/assay/rebuild/internal/scan"
)

const quoted = "[quoted] "

// quote shows invisible characters and unusual line breaks as escapes, and marks every line that looks like a boundary.
func quote(body []byte) string {
	var b strings.Builder
	for _, r := range scan.EscapeUntrusted(body) {
		if r != '\n' && (r >= '\n' && r <= '\r' || r == 0x85 || unicode.In(r, unicode.Zl, unicode.Zp)) {
			fmt.Fprintf(&b, `\u%04X`, r)
			continue
		}
		b.WriteRune(r)
	}
	return guard(b.String())
}

func guard(s string) string {
	var b strings.Builder
	for line := range strings.SplitAfterSeq(s, "\n") {
		for line != "" {
			seg := line[:breakEnd(line)]
			line = line[len(seg):]
			lead := leadLen(seg)
			core := seg[lead:]
			for strings.HasPrefix(core, quoted) {
				core = core[len(quoted):]
			}
			b.WriteString(seg[:lead])
			if likeBoundary(core) {
				b.WriteString(quoted)
			}
			b.WriteString(seg[lead:])
		}
	}
	return b.String()
}

// Characters that can be read as "<", and how many of them each stands for.
var (
	lessThan = map[rune]int{
		'<': 1, 0xFF1C: 1, 0xFE64: 1, 0x2039: 1, 0x3008: 1, 0x2329: 1, 0x27E8: 1, 0x276C: 1,
		0x276E: 1, 0x2770: 1, 0x02C2: 1, 0x1438: 1, 0x16B2: 1, 0x29FC: 1, 0x227A: 1,
		0x226A: 2, 0x00AB: 2, 0x300A: 2, 0x27EA: 2,
		0x22D8: 3,
	}
	lessThanEntity = regexp.MustCompile(`^(?i:&lt|&#0*60|&#x0*3c);?`)
	escape         = regexp.MustCompile(`^\\[uU][0-9a-fA-F]{4,6}`)
	breakEscape    = regexp.MustCompile(`\\[uU](?i:000b|000c|000d|0085|2028|2029)`)
)

// breakEnd is where the first shown line break ends, or the whole of s.
func breakEnd(s string) int {
	if m := breakEscape.FindStringIndex(s); m != nil {
		return m[1]
	}
	return len(s)
}

func unseen(r rune) bool {
	switch r {
	case 0x2800, 0x3164, 0x115F, 0x1160, 0xFFA0:
		return true
	}
	return unicode.IsSpace(r) || unicode.In(r, unicode.Zs, unicode.Mn, unicode.Me, unicode.Cf, unicode.Cc)
}

// leadLen measures what a reader does not see at the start of a line: blanks, escapes and list or quote marks.
func leadLen(s string) (n int) {
	for n < len(s) {
		if e := len(escape.FindString(s[n:])); e > 0 {
			n += e
			continue
		}
		r, size := utf8.DecodeRuneInString(s[n:])
		if r == utf8.RuneError && size == 1 || !unseen(r) && !strings.ContainsRune(">+-*#`_~|", r) {
			break
		}
		n += size
	}
	return n
}

func likeBoundary(s string) bool {
	count := 0
	for count < 3 && s != "" {
		if e := len(escape.FindString(s)); e > 0 {
			s = s[e:]
			continue
		}
		if m := lessThanEntity.FindString(s); m != "" {
			count++
			s = s[len(m):]
			continue
		}
		r, size := utf8.DecodeRuneInString(s)
		if r == utf8.RuneError && size == 1 || lessThan[r] == 0 && r != '\\' && !unseen(r) {
			return false
		}
		count += lessThan[r]
		s = s[size:]
	}
	return count >= 3
}

const inlineMax = 240

// Inline shows a value on one line, Code in a code span.
func Inline(s string) string { return shown(s, "%s") }

func Code(s string) string {
	if out := shown(s, "`%s`"); out != "``" {
		return out
	}
	return "(empty)"
}

func shown(s, format string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '\n' || r == '\r' || r == '\t':
			b.WriteByte(' ')
		case r == '`':
			b.WriteByte('\'')
		case r == utf8.RuneError || unicode.In(r, unicode.Zl, unicode.Zp):
			fmt.Fprintf(&b, `\u%04X`, r)
		default:
			b.WriteRune(r)
		}
	}
	out := strings.TrimSpace(scan.EscapeUntrusted([]byte(b.String())))
	if n := utf8.RuneCountInString(out); n > inlineMax {
		return fmt.Sprintf(format+"… (cut; %d more characters)", strings.TrimSpace(string([]rune(out)[:inlineMax])), n-inlineMax)
	}
	return fmt.Sprintf(format, out)
}
