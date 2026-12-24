package kit

import (
	"crypto/sha256"
	"encoding/hex"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

func in[T comparable](v T, allowed ...T) bool { return slices.Contains(allowed, v) }

func lower(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

// SortedPairs renders a map as sorted key/value items.
func SortedPairs[V any](m map[string]V, render func(string, V) string) []string {
	out := make([]string, 0, len(m))
	for k, v := range m {
		out = append(out, render(k, v))
	}
	slices.Sort(out)
	return out
}

func SortedKeys[V any](m map[string]V) []string { return slices.Sorted(maps.Keys(m)) }

var controlSeq = regexp.MustCompile("\x1b\\[[0-9;?]*[ -/]*[@-~]|[\x00-\x08\x0b-\x1f\x7f]")

// StripControl removes terminal escapes and control characters other than tab and newline.
func StripControl(s string) string { return controlSeq.ReplaceAllString(s, "") }

func Sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func ArgsDigest(args []string) string { return Sha256Hex([]byte(strings.Join(args, "\x00"))) }

func firstLine(s string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(line)
}

var (
	reGitHubToken = regexp.MustCompile(`(ghp_|github_pat_|ghs_|gho_|ghu_|ghr_)[A-Za-z0-9_]+`)
	reAWSKeyID    = regexp.MustCompile(`AKIA[0-9A-Z]{16}`)
	reJWT         = regexp.MustCompile(`eyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+`)

	scrubRules = []struct {
		re *regexp.Regexp
		to string
	}{
		{regexp.MustCompile(`://([^:/@\s]*):([^@\s]+)@`), "://$1:" + redacted + "@"},
		{regexp.MustCompile(`(?i)(authorization\s*[:=]\s*)(token |bearer |basic )?\S+`), "${1}${2}" + redacted},
		{regexp.MustCompile(`(?i)\b([A-Za-z0-9_-]*(?:TOKEN|SECRET|PASSWORD|PASSWD|APIKEY|API_KEY|PRIVATE_KEY|CREDENTIAL|PAT)` +
			`[A-Za-z0-9_-]*\s*=)\s*\S+`), "${1}" + redacted},
		{reGitHubToken, redacted}, {reJWT, redacted}, {reAWSKeyID, redacted},
	}
)

const redacted = "<redacted>"

// Scrub hides credentials in text that is about to be shown or logged.
func Scrub(s string) string {
	s = StripControl(s)
	for _, r := range scrubRules {
		s = r.re.ReplaceAllString(s, r.to)
	}
	return s
}

var shellSafe = regexp.MustCompile(`^[A-Za-z0-9_./@%+=:,-]+$`)

func ShellSingleQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

func ShellQuote(s string) string {
	if shellSafe.MatchString(s) {
		return s
	}
	return ShellSingleQuote(s)
}

func ExpandHome(p string) string {
	if rest, ok := strings.CutPrefix(p, "~/"); ok {
		if h, err := os.UserHomeDir(); err == nil {
			return filepath.Join(h, rest)
		}
	}
	return p
}

// PathInside reports whether p is base or lies below it; both must be resolved already.
func PathInside(p, base string) bool {
	rel, err := filepath.Rel(base, p)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

// ParseKeyValues reads KEY=value lines: comments, "export " and one layer of quotes are dropped, as are empty values.
func ParseKeyValues(s string) map[string]string {
	m := map[string]string{}
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(line)
		key, val, ok := strings.Cut(strings.TrimSpace(strings.TrimPrefix(line, "export ")), "=")
		if !ok || strings.HasPrefix(line, "#") {
			continue
		}
		if val = strings.TrimSpace(strings.Trim(strings.TrimSpace(val), `"'`)); val != "" {
			m[strings.TrimSpace(key)] = val
		}
	}
	return m
}

// SplitList splits on commas, semicolons and blanks.
func SplitList(raw string) []string {
	return strings.FieldsFunc(raw, func(r rune) bool { return strings.ContainsRune(",; \t\n\r", r) })
}

// splitCommas splits on commas only, lower-cases, and drops empty items.
func splitCommas(raw string) []string {
	var out []string
	for p := range strings.SplitSeq(raw, ",") {
		if p = lower(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// OneLine folds blanks into single spaces and spells out the separators some readers break a line at.
func OneLine(s string) string {
	s = strings.Join(strings.FieldsFunc(s, func(r rune) bool { return strings.ContainsRune(" \t\n\v\f\r", r) }), " ")
	return strings.NewReplacer("\u0085", `\u0085`, "\u2028", `\u2028`, "\u2029", `\u2029`).Replace(string([]rune(s)))
}
