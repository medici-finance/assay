package filing

import (
	"regexp"
	"slices"
	"strings"
)

// oneWayLabels keep an item with the human whatever it says.
var oneWayLabels = []string{"human-only", "security", "gate:human", "gate: human"}

type signals []struct {
	category string
	needles  []string
}

func (s signals) find(has func(needle string) bool) (Hit, bool) {
	for _, group := range s {
		for _, n := range group.needles {
			if has(n) {
				return Hit{n, group.category}, true
			}
		}
	}
	return Hit{}, false
}

// humanOnly are words of an item that only a human may settle.
var humanOnly = signals{
	{"irreversible", []string{"irreversible", "cannot be undone", "one-way door", "delete the", "force-push"}},
	{"irreversible (publication is not recallable)", []string{"publish", "public repo", "make it public", "open source"}},
	{"irreversible", []string{"rewrite history"}},
	{"mechanism", []string{"mechanism"}},
	{"mechanism (authority boundary)", []string{"who may", "authority", "delegat"}},
	{"mechanism", []string{"merge to main", "auto-merge", "ruling", "human gate", "gate question", "gate: human"}},
	{"security", []string{"security", "token", "credential", "secret", "permission", "sops", "private key", "rotation", "scope"}},
	{"spend", []string{"spend", "cost", "billing", "licence", "license", "subscription", "budget"}},
	{"irreversible in practice (production)", []string{"production", "prod deploy"}},
	{"irreversible in practice (on-chain)", []string{"on-chain", "mainnet"}},
}

// reversible are words of an item a desk may settle by itself.
var reversible = signals{
	{"docs wording (R-3 example)", []string{"docs wording", "wording", "typo", "phrasing"}},
	{"lint level (R-3 example)", []string{"lint level", "lint severity", "notice or error"}},
	{"port-or-drop (R-3 example)", []string{"port-or-drop", "port or drop"}},
	{"tool default (R-3 example)", []string{"tool default", "default value", "flag default"}},
	{"one-commit reversal (rename)", []string{"rename the"}},
	{"one-commit reversal (report layout)", []string{"table column"}},
}

const controlNouns = `(checks?|scans?|scanners?|gates?|guards?|hooks?|reviews?|reviewers?|requirements?|protections?|lints?|linters?|tests?|ci|verification|verif(y|ies)|assertions?|signing|policy|policies|rules?|controls?|alerts?)`

// oneWay are the same as humanOnly, as patterns over the lower-case text. The order decides which one a refusal names.
var oneWay = []struct {
	re       *regexp.Regexp
	category string
}{
	{regexp.MustCompile(`\bmerg(e|es|ed|ing)\b`),
		"merge authority"},
	{regexp.MustCompile(`\bready[- ]?flip\w*|\bgh pr ready\b|\bready for (review|merge|human)\b|\bmark\w* (it |the pr |this pr )?(as )?ready\b`),
		"ready-flip authority"},
	{regexp.MustCompile(`\bpush\w* (\w+ ){0,4}to (main|master|the default branch)\b|\b(main|master) push\b|\bforce[- ]push\w*`),
		"main push"},
	{regexp.MustCompile(`\breleas(e|es|ed|ing)\b|\btag(s|ged|ging)?\b|\bv\d+\.\d+\b|\bship(s|ped|ping)?\b`),
		"tag/release"},
	{regexp.MustCompile(`\bdisabl\w*|\bweaken\w*|\bbypass\w*|\bloosen\w*|\bbranch[- ]protection\b|\brulesets?\b|\bleak[- ]?sweep\b|\bguardrails?\b|\bvulnerab\w*|\bexploit\w*`),
		"security control"},
	{regexp.MustCompile(`\bkeys?\b|\bsigning\b|\bcustody\b|\bpii\b|\bpersonal (data|information)\b|\bpasswords?\b|\bcertificates?\b|\bpem\b|\brotat\w*|\bencrypt\w*|\bdecrypt\w*`),
		"secrets, credentials, keys or PII"},
	{regexp.MustCompile(`\bmoney\b|\bfund(s|ed|ing)?\b|\bpay(s|ing|ment|ments)?\b|\bpaid\b|\bvaults?\b|\bsettle\w*|\bpric(e|es|ing)\b|\binvoic\w*|\bfees?\b|\bcommissions?\b|\brefund\w*|\$\s?\d`),
		"money or funds"},
	{regexp.MustCompile(`\bidentit(y|ies)\b|\bauth(n|z)?\b|\bauthenticat\w*|\bauthori[sz]\w*|\blog ?ins?\b|\bsign[- ]?ins?\b|\bsso\b|\boauth\w*|\boidc\b|\bsaml\b|\brealms?\b|\bidp\b|\bimpersonat\w*`),
		"identity or auth"},
	{regexp.MustCompile(`\bdelet\w*|\boverwrit\w*|\bwip(e|es|ed|ing)\b|\bpurg\w*|\btruncat\w*|\bdestr(oy|uct)\w*|\berase\w*|\bdrop (the |a |an )?(table|database|db|schema|column|index|bucket|volume|data)\w*`),
		"deleting or overwriting durable data"},
	{regexp.MustCompile(`\bpublic\w*|\bpublish\w*|\bexternal\w*|\bvendors?\b|\bthird[- ]part(y|ies)\b|\bsen(d|ds|ding|t)\b|\be-?mail\w*|\bannounc\w*|\bcustomers?\b|\bpartners?\b|\bupload\w*|\bexport\w*|\bblog\b`),
		"sending or publishing outside"},
	{regexp.MustCompile(`\binfra\w*|\bdeploy\w*|\bprod\b|\blive\b|\bclusters?\b|\bdns\b|\bdatabases?\b|\bmigrat\w*|\bservers?\b|\brunners?\b|\bkubernetes\b|\bk8s\b|\bkubectl\b|\bterraform\b`),
		"live-infrastructure mutation"},
	{regexp.MustCompile(`\bgithub apps?\b|\bapps? permissions?\b|\bactions:\s*(write|read)\b|\b(read|write|admin) access\b|\bgrant\w*|\binstallations?\b|\badmins?\b|\bprivileg\w*|\bapprov\w*|\bself[- ]review\w*|\bsign[- ]?off\w*|\bratif\w*|\bveto\w*|\bcodeowners?\b`),
		"App permissions or approval authority"},
	{regexp.MustCompile(`\bgate:\s*human\b|\bhuman[- ]gated?\b|\bhuman[- ]only\b`),
		"human gate"},
	{regexp.MustCompile(`\b(commit|write|land|push|merg)\w* (\w+ ){0,4}(straight|directly|direct) (to|on|onto|into) (main|master|the default branch)\b|\b(straight|directly|direct) (to|on|onto|into) (main|master|the default branch)\b|\bwithout (a |an |the |any )?(pr|prs|pull requests?|merge requests?|mrs?|reviews?)\b`),
		"main push"},
	{regexp.MustCompile(`\bout of draft\b|\bundraft\w*|\bdraft (to|->|→) ready\b|\bfrom draft\b`),
		"ready-flip authority"},
	{regexp.MustCompile(`\brequired[- _]?(approving[- _])?reviews?\w*|\breviews? required\b|\breviewers? required\b|\bdismiss\w*`),
		"App permissions or approval authority"},
	{regexp.MustCompile(`\b2fa\b|\bmfa\b|\btwo[- ]factor\b|\bmulti[- ]factor\b|\btotp\b|\bpasskeys?\b`),
		"identity or auth"},
	{regexp.MustCompile(`\bno[- ]verify\b|\bhooks?\b|\bunsigned\b|\bsignatures?\b|\bgpg\b|\bsigned[- ]commits?\b|\bcommit signing\b`),
		"security control"},
	{regexp.MustCompile(`\btrust\w*|\brosters?\b|\bany(one|body)\b|\bany (commenter|author|user|login|account)s?\b|\bcommenters?\b|\ballow[- ]?lists?\b|\bdeny[- ]?lists?\b`),
		"identity or auth"},
	{regexp.MustCompile(`\bowner\w*|\broles?\b|\bmaintainers?\b|\bcollaborators?\b|\bmembers?(hip)?\b|\bteams? (access|membership|permissions?)\b`),
		"App permissions or approval authority"},
	{regexp.MustCompile(`\barchiv\w*|\btransfer\w*|\bvisib\w*|\bprivate\b|\b(other|another|different|new|separate|sibling) org(s|ani[sz]ations?)?\b|\borgani[sz]ations?\b|\bmov\w* (\w+ ){0,4}(under|to|into|between) (\w+ ){0,2}orgs?\b|\brenam\w* (the |this |a )?(repo|repository|org|organi[sz]ation)\b`),
		"deleting or overwriting durable data"},
	{regexp.MustCompile(`\bauto[- ]?(clos|resolv)\w*|\bclos(e|es|ed|ing) (\w+ ){0,4}(needs-decision|human-only|gate)\b|\bneeds-decision (issues? )?(\w+ ){0,3}(clos\w*|older|stale|expir\w*)\b`),
		"human-only-close authority"},
	{regexp.MustCompile(`\bcharg(e|es|ed|ing)\b|\bcards?\b|\bcredit\b|\bpurchas\w*|\bbuy(s|ing)?\b|\bbought\b|\bsubscri\w*|\bbilling\b`),
		"money or funds"},
	{regexp.MustCompile(`\b(turn(s|ed|ing)? off|switch(es|ed|ing)? off|stop(s|ped|ping)? (requir|enforc|check|run)\w*|no longer (requir|enforc|check|run)\w*|skip\w*|opt(s|ed|ing)? out( of)?|remov\w*|relax\w*|waiv\w*|suppress\w*|silenc\w*|allow\w* (\S+ ){0,6}?without)\W+(\S+\W+){0,5}?` + controlNouns + `\b` +
		`|\b` + controlNouns + `\W+(\S+\W+){0,4}?(turned off|switched off|skipped|waived|removed|relaxed|suppressed|dropped|no longer (required|enforced|run))\b` +
		`|\bdrop\w* (the |a |an )?(\S+ ){0,3}?requirements?\b`),
		"security control"},
}

// Hit is what marked a text as the human's.
type Hit struct{ Match, Category string }

func (h Hit) String() string { return h.Category + " (`" + h.Match + "`)" }

func OneWay(title, body string, labels []string) (Hit, bool) {
	for _, l := range labels {
		for _, own := range oneWayLabels {
			if strings.EqualFold(strings.TrimSpace(l), own) {
				return Hit{"label " + own, "one-way label"}, true
			}
		}
	}
	return OneWayText(title + "\n" + body)
}

func OneWayText(text string, exempt ...string) (Hit, bool) {
	text = strings.ToLower(text)
	if hit, ok := humanOnly.find(func(n string) bool { return !slices.Contains(exempt, n) && strings.Contains(text, n) }); ok {
		return hit, true
	}
	for _, p := range oneWay {
		if m := p.re.FindString(text); m != "" {
			return Hit{m, p.category}, true
		}
	}
	return Hit{}, false
}

// shapeOnly are reversible signals that name the shape of a change and not what it governs.
var shapeOnly = []string{"tool default", "default value", "flag default", "rename the",
	"lint level", "lint severity", "notice or error", "port-or-drop", "port or drop"}

var (
	hyphens    = regexp.MustCompile("[‐‑‒–—−－﹣\u00ad⁃]")
	separators = regexp.MustCompile(`[\s_./-]+`)
	ciName     = regexp.MustCompile(`(?i)\b\w+[- ](?:sweep|check)\b|\b(?:checks?|jobs?|workflows?|pipelines?)\b`)
)

// hasWords looks for the needle as whole words, whatever separates them.
func hasWords(text, needle string) bool {
	flat := func(s string) string { return separators.ReplaceAllString(s, " ") }
	return regexp.MustCompile(`(^|\W)` + regexp.QuoteMeta(flat(needle)) + `($|\W)`).MatchString(flat(text))
}

// NoticeLane says whether a desk may take the decision itself and only give notice, and why. The declared subject must
// say so; anything it does not place stays with the human.
func NoticeLane(title, body, subject string, labels []string) (admit bool, why string) {
	if hit, ok := OneWay(title, body, labels); ok {
		return false, "one-way: " + hit.String()
	}
	subject = hyphens.ReplaceAllString(strings.ToLower(strings.TrimSpace(subject)), "-")
	if subject == "" {
		return false, "no declared subject (fails closed: the reversible signal is read only from the fork-test " +
			"block's `subject:` line, and none was given)"
	}
	if strings.ContainsFunc(subject, func(r rune) bool { return r >= 0x80 }) {
		return false, "the subject contains a non-ASCII character (fails closed: a look-alike or " +
			"invisible character could otherwise change what a check/keyword scan reads — stays with the human)"
	}
	if ciName.MatchString(subject) || ciName.MatchString(separators.ReplaceAllString(subject, " ")) {
		return false, "the subject names a CI check or job: an R-3 reversible example applied to it is a " +
			"classification decision about that check, not a reversible edit to it (fails closed: stays with the human)"
	}
	if !slices.ContainsFunc(shapeOnly, func(n string) bool {
		plural, y := strings.CutSuffix(n, "y")
		return hasWords(subject, n) || hasWords(subject, n+"s") || hasWords(subject, n+"es") || y && hasWords(subject, plural+"ies")
	}) {
		if hit, ok := reversible.find(func(n string) bool { return hasWords(subject, n) }); ok {
			return true, "reversible: " + hit.String()
		}
	}
	if hit, ok := reversible.find(func(n string) bool { return strings.Contains(subject, n) }); ok {
		return false, "only a shape-only R-3 signal (`" + hit.Match + "`), which names the shape of the change, " +
			"not what it governs (fails closed: stays with the human)"
	}
	return false, "no R-3 reversible signal in the subject (fails closed: an item the lists cannot place stays with the human)"
}
