package trust

import (
	"fmt"
	"strings"
)

// The CI form of the effective-config echo (the `assay-config:` block).
//
// The echo exists so a configuration change is visible in the run that uses it. On a CI runner
// the run's log is often readable by anyone (every Actions log of a public repository is), and
// the configured values are adopter identity data: logins, the name-to-login maps, App slugs,
// repo sets, paths. So in CI the block keeps every line and every KEY, and masks every VALUE.
// What stays visible is what a reader of a public log needs and nothing an adopter configured:
//
//   - the header line (class, source, configured);
//   - each key, with an entry count in place of its value, so a set that widened or narrowed
//     still shows a different count;
//   - a value that is one of the echo's own fixed sentinels — "(unset…", "(none bound…",
//     "(EMPTY…" — verbatim: it is text the tool wrote, never a configured value;
//   - the unrecognised-keys and DROPPED lines, which name keys only;
//   - every REFUSED and NOTICE line, with each double-quoted span (the form every roster
//     problem uses to quote the offending entry) replaced by a mask.
//
// A line of any other shape is masked whole: the rule fails toward printing less.

const (
	echoPrefix = "assay-config: "
	// EchoMask is what stands in for a masked value or quoted span.
	EchoMask = "masked in CI"
)

// EchoRunsInCI reports whether an environment is a CI runner's, for the echo's masking: CI=true
// (or 1), or GITHUB_ACTIONS=true. A wrong yes only makes the echo print less. getenv is the
// caller's environment lookup (os.Getenv in a binary): this package stays pure and never reads
// the process environment itself.
func EchoRunsInCI(getenv func(string) string) bool {
	ci := strings.ToLower(strings.TrimSpace(getenv("CI")))
	return ci == "true" || ci == "1" ||
		strings.EqualFold(strings.TrimSpace(getenv("GITHUB_ACTIONS")), "true")
}

// MaskEchoLines returns the CI form of an effective-config block: the same lines, in the same
// order, with every configured value masked (see the file comment). The input is not modified.
func MaskEchoLines(lines []string) []string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = maskEchoLine(l)
	}
	return out
}

func maskEchoLine(l string) string {
	body, ok := strings.CutPrefix(l, echoPrefix)
	if !ok {
		return "(line " + EchoMask + ")"
	}
	switch {
	case strings.HasPrefix(body, "class="):
		return l
	case strings.HasPrefix(body, "unrecognised-keys="), strings.HasPrefix(body, "DROPPED "):
		return l
	case strings.HasPrefix(body, "REFUSED — "), strings.HasPrefix(body, "NOTICE — "):
		return echoPrefix + MaskQuotedSpans(body)
	}
	key, val, ok := strings.Cut(body, "=")
	if !ok || !isEchoKey(key) {
		return echoPrefix + "(line " + EchoMask + ")"
	}
	return echoPrefix + key + "=" + maskEchoValue(val)
}

func isEchoKey(k string) bool {
	if k == "" {
		return false
	}
	for _, r := range k {
		if r != '_' && r != '-' && (r < 'A' || r > 'Z') && (r < 'a' || r > 'z') && (r < '0' || r > '9') {
			return false
		}
	}
	return true
}

// echoSentinels are the fixed texts the echo prints for an unset or empty key. They carry no
// configured value, so they stay visible: "unset" and "set" must remain distinguishable.
var echoSentinels = []string{"(unset — ", "(none bound — ", "(EMPTY — "}

func maskEchoValue(v string) string {
	if v == "" {
		return ""
	}
	if v == "(unset)" {
		return v
	}
	if strings.HasSuffix(v, ")") {
		for _, s := range echoSentinels {
			if strings.HasPrefix(v, s) {
				return v
			}
		}
	}
	if strings.HasPrefix(v, "(INVALID") {
		return "(INVALID — detail " + EchoMask + ")"
	}
	n := 0
	for _, part := range strings.Split(v, ",") {
		if strings.TrimSpace(part) != "" {
			n++
		}
	}
	return fmt.Sprintf("(%d entr(ies), %s)", n, EchoMask)
}

// MaskQuotedSpans replaces each double-quoted span, backslash escapes honoured, with a quoted
// mask. An unterminated span masks the rest of the text. Roster problems quote the offending
// entry this way (%q), so it is the CI form of a REFUSED or NOTICE text wherever it is printed.
func MaskQuotedSpans(s string) string {
	var b strings.Builder
	for {
		i := strings.IndexByte(s, '"')
		if i < 0 {
			b.WriteString(s)
			return b.String()
		}
		b.WriteString(s[:i])
		b.WriteString(`"` + EchoMask + `"`)
		end := -1
		for j := i + 1; j < len(s); j++ {
			if s[j] == '\\' {
				j++
				continue
			}
			if s[j] == '"' {
				end = j
				break
			}
		}
		if end < 0 {
			return b.String()
		}
		s = s[end+1:]
	}
}
