package rules

import (
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

func digits(s string) bool { return s != "" && strings.Trim(s, "0123456789") == "" }

func alnum(c byte) bool { return c >= 'a' && c <= 'z' || c >= '0' && c <= '9' }

// word is lower-case letters, digits and inner dashes.
func word(s string) bool {
	if s == "" || !alnum(s[0]) {
		return false
	}
	for i := range len(s) {
		if !alnum(s[i]) && s[i] != '-' {
			return false
		}
	}
	return true
}

// slug is <PREFIX>-<10 to 20 characters>, the id form of every register.
func slug(prefixes ...string) func(string) bool {
	return func(s string) bool {
		for _, p := range prefixes {
			if r, ok := strings.CutPrefix(s, p+"-"); ok {
				return len(r) >= 10 && len(r) <= 20 && word(r) && alnum(r[len(r)-1])
			}
		}
		return false
	}
}

// oldNumeric is the frozen F-01, I-12-b form of register ids.
func oldNumeric(s string) bool {
	p, r, _ := strings.Cut(s, "-")
	n, tail, more := strings.Cut(r, "-")
	return len(p) == 1 && digits(n) && (!more || len(tail) == 1 && alnum(tail[0]))
}

// briefNum is 07 or 07b, or issue-12 for a brief that stands in for an issue.
func briefNum(s string) bool {
	if n := len(s); n > 1 && s[n-1] >= 'a' && s[n-1] <= 'z' && digits(s[:n-1]) {
		return true
	}
	i := strings.LastIndex(s, "issue-")
	return digits(s) || i >= 0 && digits(s[i+len("issue-"):])
}

func isDate(s string) bool { _, err := time.Parse(time.DateOnly, s); return err == nil }
func isTime(s string) bool { _, err := time.Parse(time.RFC3339, s); return err == nil }
func isLine(s string) bool { return strings.TrimSpace(s) != "" && !strings.ContainsAny(s, "\r\n") }

func dateOrTime(s string) bool { return isDate(s) || isTime(s) }

func leadsWithDate(s string) bool { return len(s) >= 10 && isDate(s[:10]) }

// ownerRepo is <owner>/<name>.
func ownerRepo(s string) bool {
	o, r, ok := strings.Cut(s, "/")
	return ok && o != "" && r != "" && !strings.ContainsAny(s, " \t\r\n") && !strings.Contains(r, "/")
}

func uuid4(s string) bool {
	if len(s) != 36 || s[14] != '4' || !strings.ContainsRune("89ab", rune(s[19])) {
		return false
	}
	for i := range len(s) {
		dash := i == 8 || i == 13 || i == 18 || i == 23
		if dash != (s[i] == '-') || !dash && !strings.ContainsRune("0123456789abcdef", rune(s[i])) {
			return false
		}
	}
	return true
}

// commentURL is a link to one comment on an issue, where a ruling that counts as proof is given.
func commentURL(s string) bool { return commentOn(s, "issues") }

// threadURL also takes a comment on a pull or merge request: it says who asked, and proves nothing.
func threadURL(s string) bool { return commentOn(s, "issues", "pull", "merge_requests") }

func commentOn(s string, kinds ...string) bool {
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return false
	}
	_, comment, gh := strings.Cut(u.Fragment, "issuecomment-")
	_, note, gl := strings.Cut(u.Fragment, "note_")
	return slices.ContainsFunc(kinds, func(k string) bool {
		repo, n, ok := strings.Cut(u.Path, "/"+k+"/")
		return ok && repo != "" && digits(n)
	}) && (gh && digits(comment) || gl && digits(note))
}

// amount is "<number>[k|M] <unit>", the unit being tokens or a currency code.
func amount(s string) bool {
	n, unit, _ := strings.Cut(strings.TrimSpace(s), " ")
	v, err := strconv.ParseFloat(strings.TrimRight(n, "kM"), 64)
	unit = strings.TrimSpace(unit)
	return err == nil && v > 0 && (unit == "tokens" || len(unit) == 3 && strings.ToUpper(unit) == unit)
}

// human is "human:<name>", with an optional remark after it. It only names who is said to
// have decided; the proof is the approval record, which package gate checks.
func human(s string) bool {
	n, ok := strings.CutPrefix(strings.TrimSpace(s), "human:")
	return ok && n != "" && (alnum(n[0]|0x20) || n == "<name>") // the placeholder is filled by the ruling
}

func humanName(s string) string {
	n, _ := strings.CutPrefix(strings.TrimSpace(s), "human:")
	end := strings.IndexFunc(n, func(r rune) bool { return r == ' ' || r == ',' || r == ';' })
	if end < 0 {
		end = len(n)
	}
	return n[:end]
}

// text is a scalar as written; ok is false for a list, a mapping or nothing.
func text(v any) (string, bool) {
	switch x := v.(type) {
	case string:
		return x, true
	case time.Time:
		if x.Equal(x.Truncate(24 * time.Hour)) {
			return x.Format(time.DateOnly), true
		}
		return x.Format(time.RFC3339), true
	case int, int64, uint64, float64, bool:
		return fmt.Sprint(x), true
	}
	return "", false
}

func list(v any) ([]any, bool) {
	switch x := v.(type) {
	case nil:
		return nil, true
	case []any:
		return x, true
	case []string:
		out := make([]any, len(x))
		for i, s := range x {
			out[i] = s
		}
		return out, true
	}
	return nil, false
}

// texts is a list of strings; a value that is not one yields what of it is.
func texts(v any) []string {
	l, _ := list(v)
	var out []string
	for _, it := range l {
		if s, ok := it.(string); ok && strings.TrimSpace(s) != "" {
			out = append(out, strings.TrimSpace(s))
		}
	}
	return out
}

type meta map[string]any

func (m meta) str(k string) string { s, _ := text(m[k]); return strings.TrimSpace(s) }
func (m meta) has(k string) bool   { _, ok := m[k]; return ok }

func (m meta) yes(k string) bool {
	s := m.str(k)
	return s == "yes" || s == "true"
}

func oneOf(s ...string) []string { return s }

func quoteList(s []string) string { return strings.Join(s, ", ") }

func in(s string, set []string) bool { return slices.Contains(set, s) }
