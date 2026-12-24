package board

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// Two kinds of run whose result needs more than its verdict: a lint that is red offline and clean with the forge at
// hand, and a row that cites a standing rule.

var (
	forgeStampRe = regexp.MustCompile(`(?:^|\s)rule51=(pass|fail|could-not-run) forge-rc=(-|\d+) forge-out=sha256:([0-9a-f]{12}) pin=(\S+) cred=(\S+) cred-digest=(-|sha256:[0-9a-f]{12}) stamp=sha256:([0-9a-f]{64})(?:\s|$)`)
	releaseRe    = regexp.MustCompile(`^v\d+\.\d+\.\d+(\+.+)?$`)
)

// cleanOnForge is whether a failed run carries a sound stamp that the same lint, given the forge, came out clean.
func (w *witness) cleanOnForge(r VerifyRow) bool {
	result, _, _ := strings.Cut(strings.TrimSpace(w.cells[2]), " — ")
	m := forgeStampRe.FindStringSubmatch(result)
	if m == nil || strings.Count(result, "rule51=") != 1 || !lintsWholeRepo(r.Command) || !strings.HasPrefix(result, "fail exit=") {
		return false
	}
	want := readExpect(r.Expect)
	if want.invalid || want.owed() != 0 || want.undecided() || want.atLeast >= 0 || !in(want.line, "", "LINT: PASS") {
		return false
	}
	state, code, out, pin, cred, sum, digest := m[1], m[2], m[3], m[4], m[5], m[6], m[7]
	exit := exitCellRe.FindStringSubmatch(result)
	if exit == nil {
		return false
	}
	if n, _ := strconv.Atoi(code); code != "-" {
		code = strconv.Itoa(n)
	}
	seal := sha256.Sum256([]byte(strings.Join([]string{"rule51-v1", strings.TrimSpace(w.cells[0]), w.command, "fail", exit[1],
		strings.TrimPrefix(outputCellRe.FindString(w.cells[3]), "sha256:"), w.tree(), strings.TrimSpace(w.cells[4]),
		state, code, out, pin, cred, sum}, "\n")))
	return hex.EncodeToString(seal[:]) == digest && cred == "verifier-run-read" && sum != "-" && state == "pass" && code == "0" &&
		releaseRe.MatchString(pin) && !in(w.tree(), "", "no-git") && !strings.Contains(w.tree(), "+")
}

// lintsWholeRepo is whether a command is a plain lint of the repository it stands in.
func lintsWholeRepo(command string) bool {
	command = strings.ReplaceAll(command, `\|`, "|")
	if strings.ContainsAny(command, "|;<>$`\\()'\"*?{}[]~#!\n\r") {
		return false
	}
	f, root := strings.Fields(command), "."
	if inside := strings.Fields("cd statusgen && go run ."); len(f) >= len(inside) && slices.Equal(f[:len(inside)], inside) {
		f, root = f[len(inside)-1:], ".."
	} else if len(f) == 0 || f[0] != "statusgen" {
		return false
	}
	lints, roots := 0, 0
	for i := 1; i < len(f); i++ {
		switch {
		case f[i] == "--lint":
			lints++
		case f[i] == "--root" && i+1 < len(f) && f[i+1] == root:
			i++
			roots++
		case f[i] == "--root="+root:
			roots++
		default:
			return false
		}
	}
	return lints == 1 && roots <= 1 && (root == "." || roots == 1)
}

var (
	citesRuleRe  = regexp.MustCompile("^holds rule (?:`([^`\\s]+)`|([^`\\s]+))$")
	softCiteRe   = regexp.MustCompile(`^holds.rules?$`)
	hiddenCiteRe = regexp.MustCompile(`holds ?rule`)
	fullCommitRe = regexp.MustCompile(`^register=[0-9a-f]{40}$`)
	ruleCheckRe  = regexp.MustCompile("^([A-Za-z0-9_][A-Za-z0-9_.-]*(?:/[A-Za-z0-9_][A-Za-z0-9_.-]*)*):(Test(?:[A-Z0-9_][A-Za-z0-9_]*)?)$")
	lookalikes   = map[rune]rune{
		'0': 'o', '\u043e': 'o', '\u041e': 'o', '\u03bf': 'o', '\u039f': 'o', '\u0585': 'o', '\u0555': 'o',
		'1': 'l', 'I': 'l', '|': 'l', '\u04cf': 'l', '\u04c0': 'l', '\u01c0': 'l', '\u0399': 'l', '\u0406': 'l',
		'5': 's', '$': 's', '\u0455': 's', '\u0405': 's', '\u04bb': 'h', '\u04ba': 'h', '\u041d': 'h', '\u0397': 'h', '\u0570': 'h',
		'\u0501': 'd', '\u0500': 'd', '\u0433': 'r', '\u03c5': 'u', '\u057d': 'u', '\u1d1c': 'u',
		'\u0435': 'e', '\u0415': 'e', '\u0395': 'e', '\u04bd': 'e',
	}
)

// meetsRule is whether a pass counts for a row that cites a rule: the record must name the register, the rule and its check.
func (w *witness) meetsRule(expect string) bool {
	m := citesRuleRe.FindStringSubmatch(strings.TrimSpace(expect))
	if m == nil {
		return !mentionsRule(expect, false) && !mentionsRule(expect, true)
	}
	f := strings.Fields(w.cells[2])
	return slices.Contains(f, "rule="+m[1]+m[2]) && slices.ContainsFunc(f, fullCommitRe.MatchString) && slices.ContainsFunc(f, func(t string) bool {
		check, ok := strings.CutPrefix(t, "check=")
		return ok && len(check) <= 200 && ruleCheckRe.MatchString(check)
	})
}

// mentionsRule finds "holds rule" however it is disguised: in look-alike letters, or split by marks that do not show.
func mentionsRule(expect string, whole bool) bool {
	var b strings.Builder
	hidden, softened := false, false
	emit := func(r rune, plain bool) bool {
		if unicode.In(r, unicode.Cf, unicode.Mn, unicode.Me) {
			hidden = true
			return false
		}
		if c, ok := lookalikes[r]; plain && ok {
			r = c
		}
		if !unicode.IsLetter(r) {
			b.WriteByte(' ')
			return false
		}
		b.WriteRune(unicode.ToLower(r))
		return true
	}
	for _, r := range expect {
		letter := unicode.IsLetter(r)
		if !whole && !letter {
			emit(r, false)
			continue
		}
		wrote := false
		for _, d := range norm.NFKD.String(string(r)) {
			wrote = emit(d, true) || wrote
		}
		softened = softened || wrote && !letter
	}
	words := strings.Fields(b.String())
	for i, w := range words {
		if w == "holds" && i+1 < len(words) && in(words[i+1], "rule", "rules") || softened && softCiteRe.MatchString(w) {
			return true
		}
	}
	return hidden && hiddenCiteRe.MatchString(strings.Join(words, " "))
}
