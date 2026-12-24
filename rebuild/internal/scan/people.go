package scan

import (
	"regexp"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

var (
	reCitation    = regexp.MustCompile(`#[0-9]+|https?://`)
	reClaimLead   = regexp.MustCompile(`^[\s>#*\-]*(?:[0-9]+[.)]\s+)?\**\s*$`)
	reClaimTail   = regexp.MustCompile(`^[^\n)]*\)\s*\**:`)
	reEmail       = regexp.MustCompile(`[A-Za-z0-9._%+\[\]-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}`)
	rePhone       = regexp.MustCompile(`\+[0-9](?:[ .()-]?[0-9]){5,20}`)
	rePhoneGroups = regexp.MustCompile(`(?:1[-. ])?\(?[0-9]{3}\)?[-. ][0-9]{3}[-. ][0-9]{4}`)
)

// RulingClaim refuses text that states a decision in the voice of a human the roster names.
func RulingClaim(surface string, content []byte) error {
	return refuseRulingClaim(surfaceName(surface), markerText(string(content)))
}

func refuseRulingClaim(surface, text string) error {
	name := claimedHuman(text)
	if name == "" {
		return nil
	}
	disp := strings.ToUpper(name[:1]) + name[1:]
	return kit.Refusedf("refused: %s reads as a RULING/DECISION claim attributed to %q — this write path never "+
		"posts as a human (issue #45: `shared-agent` proves nothing, only the login configured for "+
		"%q in ASSAY_HUMAN_LOGIN_MAP does), so text written in their voice is indistinguishable "+
		"from inventing it, whether or not it is true. Relay it instead: state what you observed "+
		"or were told and LINK where %s actually said it (\"relaying %s's direction from <link>\") "+
		"— never write \"Decision (%s, ...)\", \"Ruling: ... — %s\", or \"I (%s) have decided\" "+
		"from this account.", surface, disp, name, disp, disp, disp, disp, disp)
}

func claimedHuman(text string) string {
	const ruling = `\b(?:decision|ruling)\b`
	for _, name := range kit.SortedKeys(kit.EffectiveConfig().HumanLogins) {
		q := regexp.QuoteMeta(name)
		spoken := regexp.MustCompile(`(?i)\bI\s*(?:\(\s*` + q + `\s*\)|,\s*` + q + `\s*,?)\s*(?:have\s+|has\s+)?(?:decided|ruled?)\b`)
		named := regexp.MustCompile(`(?i)` + ruling + `[^\n]{0,60}\(\s*` + q + `\b`)
		signed := regexp.MustCompile(`(?im)` + ruling + `[^\n]{0,200}[-\x{2013}\x{2014}]{1,2}\s*` + q + `\s*$`)
		uncited := func(loc []int) bool { return !reCitation.MatchString(lineAround(text, loc[0], loc[0])) }
		if spoken.MatchString(text) ||
			slices.ContainsFunc(named.FindAllStringIndex(text, -1), func(loc []int) bool {
				lead := text[strings.LastIndexByte(text[:loc[0]], '\n')+1 : loc[0]]
				return uncited(loc) && (reClaimLead.MatchString(lead) || reClaimTail.MatchString(text[loc[1]:]))
			}) || slices.ContainsFunc(signed.FindAllStringIndex(text, -1), uncited) {
			return name
		}
	}
	return ""
}

type personal struct {
	rule string
	at   int
	text string
}

func personalData(s string) (out []personal) {
	emails := reEmail.FindAllStringIndex(s, -1)
	for _, loc := range emails {
		if text := s[loc[0]:loc[1]]; !emailAllowed(strings.ToLower(text)) && !isRemoteUserinfo(s, loc[0], loc[1]) {
			out = append(out, personal{RuleEmail, loc[0], text})
		}
	}
	embedded := func(loc []int) bool {
		return loc[0] > 0 && isAlnum(s[loc[0]-1]) || loc[1] < len(s) && isAlnum(s[loc[1]])
	}
	var phones [][]int
	for _, loc := range rePhone.FindAllStringIndex(s, -1) {
		text, digits := s[loc[0]:loc[1]], 0
		for i := range len(text) {
			if isDigit(text[i]) {
				digits++
			}
		}
		if !embedded(loc) && digits >= 8 && digits <= 15 {
			phones = append(phones, loc)
			out = append(out, personal{RulePhone, loc[0], text})
		}
	}
	for _, loc := range rePhoneGroups.FindAllStringIndex(s, -1) {
		if !embedded(loc) && !(loc[0] > 0 && s[loc[0]-1] == '+') &&
			!slices.ContainsFunc(phones, func(p []int) bool { return loc[0] < p[1] && p[0] < loc[1] }) {
			out = append(out, personal{RulePhoneAmbiguous, loc[0], s[loc[0]:loc[1]]})
		}
	}
	return out
}

func emailAllowed(addr string) bool {
	if addr == "noreply"+"@"+"github.com" {
		return true
	}
	domain := addr[strings.LastIndexByte(addr, '@')+1:]
	for _, d := range []string{"users.noreply.github.com", "noreply.gitlab.com", "example.com", "example.org", "example.net"} {
		if domain == d || strings.HasSuffix(domain, "."+d) {
			return true
		}
	}
	if slices.Contains([]string{"example", "invalid", "test"}, domain[strings.LastIndexByte(domain, '.')+1:]) {
		return true
	}
	for _, b := range kit.EffectiveConfig().BotIdents {
		if b.AcceptsCommitEmail(addr) {
			return true
		}
	}
	return false
}

// isRemoteUserinfo reports whether the address is the user part of a git remote, as in git@host:path or ssh://git@host.
func isRemoteUserinfo(s string, start, end int) bool {
	word := func(c byte) bool { return strings.IndexByte(" \t\n\r\"'(<`,;)>]}", c) < 0 }
	tok := startOf(s, start, word)
	scheme := strings.Index(s[tok:start], "://")
	if scheme < 0 {
		return end+1 < len(s) && s[end] == ':' && (isAlnum(s[end+1]) || strings.IndexByte("/~_.-", s[end+1]) >= 0)
	}
	lo := tok + scheme + 3
	hi := spanOf(s, lo, func(c byte) bool { return word(c) && strings.IndexByte("/?#", c) < 0 })
	return start >= lo && end <= hi && strings.Count(s[lo:hi], "@") == 1 &&
		lo+strings.IndexByte(s[lo:hi], '@') == start+strings.LastIndexByte(s[start:end], '@')
}
