package board

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
)

var (
	commentRe       = regexp.MustCompile(`(?s)<!--.*?-->`)
	boldVerdictRe   = regexp.MustCompile(`\*\*VERIFY: (PASS|FAIL)\b[^*]*\*\*`)
	humanReviewerRe = regexp.MustCompile(`(?:^|\s)human:[0-9A-Za-z_]`)
	runnerRe        = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}\s+(\S+)`)
	humanRunnerRe   = regexp.MustCompile(`^(?i:human:)([0-9A-Za-z_]*)`)
	inlineCodeRe    = regexp.MustCompile("`+[^`\n]*`+")
	unrunMarkerRe   = regexp.MustCompile(`(?i)\b(unrun|not[ -]run|deferred|skipped)\b`)
	botAliasRe      = regexp.MustCompile(`[A-Za-z0-9][A-Za-z0-9-]*\[bot\]`)
	loginShapeRe    = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*-(app|bot)$`)
	loginWordRe     = regexp.MustCompile(`[a-z0-9][a-z0-9-]*`)

	belowFloorModels = []string{"deepseek", "sonnet", "haiku", "mini", "flash", "lite", "hydrogen", "argon"}
)

// stripComments removes closed HTML comments; open is the offset of an opener nothing closes, or -1.
func stripComments(section string) (stripped string, open int) {
	tail := 0
	if m := commentRe.FindAllStringIndex(section, -1); len(m) > 0 {
		tail = m[len(m)-1][1]
	}
	if open = strings.Index(section[tail:], "<!--"); open >= 0 {
		open += tail
	}
	return commentRe.ReplaceAllString(section, ""), open
}

func openComment(verify, evidence string) string {
	for _, sec := range [][2]string{{"Verify", verify}, {"Evidence", evidence}} {
		if at := hiddenFrom(sec[1]); at != "" {
			return fmt.Sprintf("the `## %s` section has an HTML comment opener `<!--` with no closing `-->` (line: %q)", sec[0], at)
		}
	}
	return ""
}

// hiddenFrom shows the line whose comment opener nothing closes, cut to a readable length.
func hiddenFrom(section string) string {
	_, at := stripComments(section)
	if at < 0 {
		return ""
	}
	before := []rune(section[strings.LastIndex(section[:at], "\n")+1 : at])
	line, _, _ := strings.Cut(section[at:], "\n")
	after, pre, post := []rune(line), "", ""
	if n := len(before); n > 40 {
		before, pre = before[n-40:], "…"
	}
	if len(after) > 60 {
		after, post = after[:60], "…"
	}
	return strings.TrimSpace(pre + string(before) + string(after) + post)
}

func openComments(v *View) (r report) {
	for _, s := range v.checked {
		for _, path := range v.briefPaths(s) {
			raw, err := v.read(path)
			if err != nil {
				continue
			}
			if what := openComment(sectionsOf(string(raw))); what != "" {
				r.prob("%s: %s — close it, or quote the literal without a raw opener (outside a code span, write it as `&lt;!--`); the row parsers read past it but a rendered page may hide everything after it, so the two views of the section disagree. An opener inside a code span or fenced block renders literally and is a known false positive: reword it (#1939)", path, what)
			}
		}
	}
	return r.sorted()
}

// blankFences blanks fenced blocks, keeping every offset.
func blankFences(content string) string {
	lines := strings.Split(content, "\n")
	inFence := false
	for i, line := range lines {
		fence := strings.HasPrefix(strings.TrimSpace(line), "```")
		if fence || inFence {
			lines[i] = strings.Repeat(" ", len(line))
		}
		inFence = inFence != fence
	}
	return strings.Join(lines, "\n")
}

func strictPass(evidence string) bool {
	return slices.ContainsFunc(boldVerdictRe.FindAllStringSubmatch(evidence, -1), func(m []string) bool { return m[1] == "PASS" })
}

// failAfterPass is whether a FAIL stands that no later bold PASS answers.
func failAfterPass(evidence string) bool {
	_, open := liveVerdicts(evidence)
	return open
}

// passStanding is whether a live PASS is recorded and no later FAIL reopens it.
func passStanding(evidence string) bool {
	passed, open := liveVerdicts(evidence)
	return passed && !open
}

// liveVerdicts reads verdicts outside quotes, fences and struck text.
func liveVerdicts(evidence string) (passed, open bool) {
	inFence := false
	for line := range strings.SplitSeq(evidence, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			inFence = !inFence
			continue
		}
		if inFence || strings.HasPrefix(trimmed, ">") {
			continue
		}
		line = briefdoc.StrikethroughRe.ReplaceAllString(line, "")
		at := -1
		for _, re := range []*regexp.Regexp{boldVerdictRe, briefdoc.PassFailVerdictRe} {
			for _, m := range re.FindAllStringSubmatchIndex(line, -1) {
				fail := line[m[2]:m[3]] == "FAIL"
				passed = passed || !fail && re == boldVerdictRe
				if fail == (re != boldVerdictRe) && m[0] > at {
					at, open = m[0], fail
				}
			}
		}
	}
	return passed, open
}

func hasHumanReviewer(stamp string) bool { return humanReviewerRe.MatchString(stamp) }

func humanRunner(token string) (name string, ok bool) {
	m := humanRunnerRe.FindStringSubmatch(token)
	if m == nil {
		return "", false
	}
	return m[1], true
}

func weakModel(token string) bool {
	return slices.ContainsFunc(strings.FieldsFunc(strings.ToLower(token), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}), func(seg string) bool { return in(strings.TrimRight(seg, "0123456789"), belowFloorModels...) })
}

// clearsFloor is whether a runner may verify risk-flagged work.
func (v *View) clearsFloor(runner string) bool {
	if name, human := humanRunner(runner); human {
		return v.cfg.confirmedHumanEver(name)
	}
	return !weakModel(runner)
}

// belowFloor is why a Verified cell's runner may not verify risk-flagged work.
func (v *View) belowFloor(verified string) string {
	m := runnerRe.FindStringSubmatch(verified)
	if m == nil {
		return ""
	}
	name, human := humanRunner(m[1])
	switch {
	case human && v.cfg.confirmedHumanEver(name):
	case human && name != "" && len(name) <= 39:
		return fmt.Sprintf("the runner token %q claims a human, but %q was never a confirmed human (not in ASSAY_HUMAN_LOGIN_MAP now, nor recorded in ASSAY_FORMER_HUMAN_LOGIN_MAP as a departed human) — only a currently- or historically-confirmed human clears the floor; name the runner that actually ran the table, or add the human to the appropriate map (itself a reviewed change)", m[1], name)
	case human:
		return fmt.Sprintf("the runner token %q claims a human, but %q is not a well-formed human login (an empty or confusable name) — a human token that names no real login does not satisfy the floor; name the runner that actually ran the table (a login of the form human:<name>)", m[1], name)
	case weakModel(m[1]):
		return fmt.Sprintf("runner %q is a model family the floor rejects on capability, not price", m[1])
	}
	return ""
}

func (v *View) evidenceBelowFloor(evidence string) string {
	var out []string
	for id, rows := range evidenceRows(evidence) {
		weak := ""
		for _, r := range rows {
			if !r.complete() || !r.runnerColumn {
				continue
			}
			if v.clearsFloor(r.Runner) {
				weak = ""
				break
			}
			if weak == "" && weakModel(r.Runner) {
				weak = r.Runner
			}
		}
		if weak != "" {
			out = append(out, fmt.Sprintf("row %s run only by %q", id, weak))
		}
	}
	slices.Sort(out)
	return strings.Join(out, ", ")
}

// EvidenceRow is one recorded run of a Verify row.
type EvidenceRow struct {
	Text, Date, Runner string
	runnerColumn       bool
}

func (r EvidenceRow) complete() bool {
	return r.Date != "" && r.Runner != "" && !unrunMarkerRe.MatchString(inlineCodeRe.ReplaceAllString(r.Text, ""))
}

// tableRows walks the data rows of every pipe table that has a rule line. Rows before any header have a nil header.
func tableRows(section string, visit func(header, cells []string, ordinal int, line string)) {
	stripped, _ := stripComments(section)
	lines := strings.Split(stripped, "\n")
	var header []string
	ordinal := 0
	for i := 0; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		if !strings.HasPrefix(line, "|") {
			header, ordinal = nil, 0
			continue
		}
		if isRuleLine(line) {
			continue
		}
		cells := briefdoc.SplitRowEscaped(line)
		if i+1 < len(lines) && isRuleLine(strings.TrimSpace(lines[i+1])) {
			header, ordinal = make([]string, len(cells)), 0
			for j, c := range cells {
				header[j] = lower(c)
			}
			i++
			continue
		}
		if len(cells) > 0 {
			ordinal++
			visit(header, cells, ordinal, line)
		}
	}
}

func lastIndex(header []string, names ...string) int {
	for i, h := range slices.Backward(header) {
		if in(h, names...) {
			return i
		}
	}
	return -1
}

func evidenceRows(section string) map[string][]EvidenceRow {
	out := map[string][]EvidenceRow{}
	tableRows(section, func(header, cells []string, ordinal int, line string) {
		cell := func(col, fromEnd int) (string, bool) {
			if col >= 0 && col < len(cells) {
				return strings.TrimSpace(cells[col]), true
			}
			if len(cells) >= fromEnd {
				return strings.TrimSpace(cells[len(cells)-fromEnd]), false
			}
			return "", false
		}
		id := strconv.Itoa(ordinal)
		if n := lastIndex(header, "#", "item", "row"); n >= 0 && n < len(cells) {
			if named := briefdoc.NormalizeRowID(cells[n]); named != "" {
				id = named
			}
		}
		date, _ := cell(lastIndex(header, "date"), 2)
		runner, fromColumn := cell(lastIndex(header, "runner"), 1)
		out[id] = append(out[id], EvidenceRow{line, unmark(date), unmark(runner), fromColumn})
	})
	return out
}

func rowOrder(rows map[string][]EvidenceRow) []string {
	ids := slices.Collect(maps.Keys(rows))
	slices.SortFunc(ids, func(a, b string) int {
		x, errX := strconv.Atoi(a)
		y, errY := strconv.Atoi(b)
		if errX == nil && errY == nil {
			return x - y
		}
		return strings.Compare(a, b)
	})
	return ids
}

func byImplementer(runner string) bool {
	return strings.Contains(strings.ToLower(runner), "implementer")
}

func independentRow(evidence string) (found bool) {
	tableRows(evidence, func(header, cells []string, _ int, _ string) {
		idx := len(cells) - 1
		if col := lastIndex(header, "runner"); col >= 0 {
			if len(cells) != len(header) {
				return
			}
			idx = col
		}
		runner := strings.TrimSpace(cells[idx])
		found = found || runner != "" && !byImplementer(runner)
	})
	return found
}

func runnerKey(s string) string {
	s, _, _ = strings.Cut(lower(s), "(")
	return strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(s), "[bot]"))
}

func leadingLogin(label string) string {
	f := strings.Fields(strings.ToLower(label))
	if len(f) == 0 {
		return ""
	}
	w, _, _ := strings.Cut(strings.TrimRight(f[0], ",;:"), "(")
	login, bot := strings.CutSuffix(w, "[bot]")
	if !bot && !loginShapeRe.MatchString(login) {
		return ""
	}
	return login
}

// botAliases are the keys of the bot logins a label names, when it names one bot only.
func botAliases(label string) (aliases []string) {
	joined := func(i int) bool {
		if i < 0 || i >= len(label) {
			return false
		}
		b := label[i]
		return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9' || strings.IndexByte("_./-", b) >= 0
	}
	seen := map[string]bool{}
	for _, m := range botAliasRe.FindAllStringIndex(label, -1) {
		if !joined(m[0]-1) && !joined(m[1]) {
			key := runnerKey(label[m[0]:m[1]])
			seen[key] = true
			aliases = append(aliases, key)
		}
	}
	for _, w := range loginWordRe.FindAllString(strings.ToLower(label), -1) {
		if loginShapeRe.MatchString(w) {
			seen[w] = true
		}
	}
	if len(seen) > 1 {
		return nil
	}
	return aliases
}

func runnersAgree(cell, evidence string) bool {
	a, b := runnerKey(cell), runnerKey(evidence)
	if a == "" || b == "" {
		return true
	}
	if x, y := leadingLogin(cell), leadingLogin(evidence); x != "" && y != "" && x != y {
		return false
	}
	if strings.Contains(a, b) || strings.Contains(b, a) {
		return true
	}
	ours, theirs := botAliases(cell), botAliases(evidence)
	return slices.Contains(ours, b) || slices.Contains(theirs, a) ||
		slices.ContainsFunc(ours, func(x string) bool { return slices.Contains(theirs, x) })
}

// mainRunner is who ran most rows, by each row's latest dated run.
func mainRunner(evidence string) (runner string, count, total int) {
	counts, names := map[string]int{}, map[string]string{}
	all := evidenceRows(evidence)
	for _, id := range slices.Sorted(maps.Keys(all)) {
		var latest []EvidenceRow
		for _, r := range all[id] {
			if !r.complete() || !r.runnerColumn || len(latest) > 0 && r.Date < latest[0].Date {
				continue
			}
			if len(latest) > 0 && r.Date > latest[0].Date {
				latest = nil
			}
			latest = append(latest, r)
		}
		if len(latest) == 0 {
			continue
		}
		total++
		split := false
		for i, r := range latest {
			split = split || slices.ContainsFunc(latest[:i], func(o EvidenceRow) bool { return !runnersAgree(r.Runner, o.Runner) })
		}
		if key := runnerKey(latest[0].Runner); !split && key != "" {
			counts[key]++
			if names[key] == "" {
				names[key] = strings.TrimSpace(latest[0].Runner)
			}
		}
	}
	best := ""
	for _, k := range slices.Sorted(maps.Keys(counts)) {
		if counts[k] > counts[best] {
			best = k
		}
	}
	return names[best], counts[best], total
}

func runnerDisagreement(v *View) (r report) {
	for c := range v.settledCards(v.checked) {
		m := runnerRe.FindStringSubmatch(c.Row.Verified)
		runner, count, total := mainRunner(c.File.Evidence)
		if m == nil || count*2 <= total || runnersAgree(m[1], runner) {
			continue
		}
		hint := ""
		if p, err := v.latestPass(c.File.Evidence); err == nil && p.stampErr == nil && p.stamp != "" {
			hint = fmt.Sprintf(" The accepted run record derives the cell as %q.", p.stamp)
		}
		r.note("verified-runner-attribution: %s/brief-%s Verified cell credits %q, but its ## Evidence records %q as the runner on %d of %d rows — the register cell and the Evidence table disagree about who (re-)ran the Verify rows, and the disagreement points the unsafe way (the cell names one actor; the rows record another, e.g. after a shepherd re-ran the table to fix review findings). A re-run is legitimate, but its attribution must travel with it: update the Verified cell to name the actor who actually (re-)ran the rows so the cell matches the Evidence (F-verify-self-attest family).%s", c.Name, c.Num, m[1], runner, count, total, hint)
	}
	return r.sorted()
}

func authorToken(authored string) string {
	_, after, _ := strings.Cut(authored, " by ")
	if f := strings.Fields(after); len(f) > 0 {
		return strings.ToLower(f[0])
	}
	return ""
}

func selfVerified(authored, verified string) string {
	m := runnerRe.FindStringSubmatch(verified)
	if m == nil {
		return ""
	}
	switch runner := strings.ToLower(m[1]); {
	case runner == authorToken(authored):
		return fmt.Sprintf("verifier %q matches the brief's author %q", runner, runner)
	case byImplementer(runner):
		return fmt.Sprintf(`verifier %q contains the token "implementer" — it names the implementer (a self-labelled "non-implementer" is still a self-assertion), not an independent runner`, runner)
	case runner == "self":
		return fmt.Sprintf("verifier %q is literally \"self\"", runner)
	}
	return ""
}

type pathAuthors struct{ first, last string }

// briefAuthors maps each path under docs/streams to the first and the latest author address that committed it.
func (v *View) briefAuthors() map[string]pathAuthors {
	return once(v, "briefAuthors", func() map[string]pathAuthors {
		out, _ := v.git.run("-c", "core.quotePath=false", "log", "--format=%x01%ae", "--name-only", "--", "docs/streams")
		idx := map[string]pathAuthors{}
		who := ""
		for line := range strings.SplitSeq(out, "\n") {
			if rest, ok := strings.CutPrefix(line, "\x01"); ok {
				who = lower(rest)
				continue
			}
			if p := strings.TrimSpace(line); p != "" && who != "" {
				e := idx[p]
				if e.last == "" {
					e.last = who
				}
				e.first = who
				idx[p] = e
			}
		}
		return idx
	})
}

func (v *View) authorsOf(rel string) (first, last string, ok bool) {
	if e := v.briefAuthors()[rel]; e.first != "" {
		return e.first, e.last, true
	}
	out, err := v.git.run("log", "--format=%ae", "--", rel)
	who := strings.Fields(strings.ToLower(out))
	if err != nil || len(who) == 0 {
		return "", "", false
	}
	return who[len(who)-1], who[0], true
}

// evidenceTouchedByOther asks git's line history whether anyone but id ever changed the Evidence section.
func (v *View) evidenceTouchedByOther(rel, id string) (touched, known bool) {
	content, err := v.git.show("HEAD", rel)
	if err != nil {
		return false, false
	}
	lines := strings.Split(string(content), "\n")
	start := slices.IndexFunc(lines, func(l string) bool { return strings.TrimRight(l, "\r") == "## Evidence" }) + 1
	if start == 0 {
		return false, false
	}
	end := start
	for end < len(lines) && !strings.HasPrefix(lines[end], "## ") {
		end++
	}
	if touched, ok := v.git.sectionTouched(rel, id, lines[start:end], start); ok {
		return touched, true
	}
	out, err := v.git.run("log", "-L", fmt.Sprintf("%d,%d:%s", start, end, rel), "--format=%x01%ae")
	if err != nil {
		return false, false
	}
	for line := range strings.SplitSeq(out, "\n") {
		if who, ok := strings.CutPrefix(line, "\x01"); ok && lower(who) != "" {
			known = true
			if lower(who) != id {
				return true, true
			}
		}
	}
	return false, known
}

func attribution(v *View) (r report) {
	type pair struct {
		Card
		id, rel     string
		independent bool
		forced      bool // only looked at because it carries an override
	}
	var same []pair
	identities := map[string]bool{}
	for c := range v.settledCards(v.checked) {
		label, bf := c.label(), c.File
		if !datedRe.MatchString(c.Row.Verified) {
			r.prob(`%s: Verified cell must name a dated runner ("YYYY-MM-DD <runner>")`, label)
			continue
		}
		why := selfVerified(bf.Authored, c.Row.Verified)
		if why != "" {
			r.prob("%s: Verified runner looks like self-verification (%s)", label, why)
		}
		independent := independentRow(bf.Evidence)
		if !independent {
			r.prob("%s: verified requires an independent (non-implementer) Evidence row", label)
		}
		independent = independent && why == ""
		if v.hasNoGitDir() {
			continue
		}
		rel := v.rel(bf.Path)
		first, last, ok := v.authorsOf(rel)
		if !ok {
			r.note("%s: could not cross-check verification independence against commit history (brief file untracked or its history unavailable) — token-level attribution is the only independence signal for this brief", label)
			continue
		}
		identities[first], identities[last] = true, true
		if first == last || bf.IndependenceOverride != "" && independent {
			same = append(same, pair{c, first, rel, independent, first != last})
		}
	}
	if len(identities) == 1 {
		for only := range identities {
			r.note("verification-independence: committer-identity cross-check is inconclusive for this repository — every checked brief's authoring and Evidence commits are under one git identity (%q), so commit metadata cannot corroborate cross-session independence; token-level attribution is the only independence signal here", only)
		}
		return r.sorted()
	}
	var unconfirmed, unjudged, corroborating []string
	for _, p := range same {
		named := fmt.Sprintf("%s (%s)", p.label(), p.id)
		if !p.independent {
			corroborating = append(corroborating, named)
			continue
		}
		touched, known := v.evidenceTouchedByOther(p.rel, p.id)
		switch {
		case !known && p.forced:
			unjudged = append(unjudged, p.label())
		case !known:
			unconfirmed = append(unconfirmed, named)
		case !touched:
			note := ""
			if raw := p.File.IndependenceOverride; raw != "" {
				ov, sha, why := v.checkOverride(p.rel, p.id, raw, p.File.Authored)
				if why == "" {
					r.note("%s: committer-identity cross-check FAILS (authoring and every Evidence commit share one git identity, %q) but is OVERRIDDEN by a recorded independence-override naming human:%s, dated %s, committed under a different git author identity in %s (lint does not corroborate that the named human authorized it); reason: %s", p.label(), p.id, ov.name, ov.date, shortSHA(sha), ov.reason)
					continue
				}
				note = "; its recorded independence-override is NOT honored: " + why
			}
			r.prob("%s: verification independence FAILS the committer-identity cross-check — the authoring commit and every commit that ever touched this brief's Evidence section share one git identity (%q), even though the Verified/Evidence tokens self-label as independent; this repo's brief history carries more than one git identity, so identity IS discriminating here — this is the security-hardening/27 selfVerification failure (same identity + self-labeled independence): confirm the Evidence was genuinely run by someone other than the author, or correct the runner/author token, or have a human record an independence-override (measured-status/05)%s", p.label(), p.id, note)
		}
	}
	list := func(names []string) string {
		slices.Sort(names)
		return strings.Join(names, ", ")
	}
	if n := len(unconfirmed); n > 0 {
		r.note(`verification-independence: committer-identity cross-check — could not precisely identify the commit that landed the Evidence content for %d brief(s) whose whole-file authoring and most-recent commit share one identity (no "## Evidence" heading found, or its history was unreadable); token-level attribution is the only independence signal for these until that resolves: %s`, n, list(unconfirmed))
	}
	if n := len(unjudged); n > 0 {
		r.note(`verification-independence: committer-identity cross-check — the recorded independence-override of %d brief(s) could not be judged: each is in the precise Evidence-section pass only because it carries an override (its whole-file authoring and most-recent commit are under different identities), and its Evidence section's own history could not be read (no "## Evidence" heading found, or its history was unreadable); the override is neither honored nor refused until that resolves: %s`, n, list(unjudged))
	}
	if n := len(corroborating); n > 0 {
		suffix := ""
		slices.Sort(corroborating)
		if n > 8 {
			corroborating, suffix = corroborating[:8], fmt.Sprintf(", +%d more", n-8)
		}
		r.note("verification-independence: committer-identity cross-check — %d already-flagged verified/done brief(s) also have their authoring and most-recent (Evidence-adding) commit under one git identity, corroborating the token-level finding already reported as a PROBLEM above: %s%s", n, list(corroborating), suffix)
	}
	return r.sorted()
}

func shortSHA(sha string) string { return sha[:min(len(sha), 7)] }

var overrideRe = regexp.MustCompile(`^human:([0-9A-Za-z_]+)\s+(\d{4}-\d{2}-\d{2})\s+(.*)$`)

type override struct{ name, date, reason string }

// checkOverride is why a recorded independence override does not count, or "" and the commit that recorded it.
func (v *View) checkOverride(rel, excused, raw, authored string) (ov override, sha, why string) {
	refuse := func(format string, a ...any) (override, string, string) { return ov, "", fmt.Sprintf(format, a...) }
	m := overrideRe.FindStringSubmatch(raw)
	if m == nil {
		return refuse("the value %q does not read as \"human:<name> YYYY-MM-DD <reason>\"", raw)
	}
	authorized, ok := isoDate(m[2])
	if !ok {
		return refuse("the date %q is not a calendar date", m[2])
	}
	ov = override{strings.ToLower(m[1]), m[2], strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(m[3]), "—–-: "))}
	if ov.reason == "" {
		return refuse("the value %q gives no reason", raw)
	}
	if _, current := v.cfg.humanLogin(ov.name); !current {
		if v.cfg.confirmedHumanEver(ov.name) {
			return refuse("human:%s is a former human, not in the current human-login map — a departed human cannot authorize an override today", ov.name)
		}
		return refuse("human:%s does not resolve through the current human-login map, so no human is named", ov.name)
	}
	if authorToken(authored) == ov.name {
		return refuse("human:%s is the brief's own author — the author does not excuse the verification of their own work", ov.name)
	}
	if v.fixturePath(rel) {
		return refuse("the brief lies in a declared fixture corpus, whose human:<name> stamps --corroborate skips, so the override could never be corroborated online")
	}
	value, sha, who, day := v.overrideLine(rel)
	switch recorded, dated := isoDate(day); {
	case who == "" || day == "":
		return refuse("the override line is not committed at HEAD (or git cannot attribute it), so who recorded it is unknown")
	case value != raw:
		return refuse("the committed override is not a single-line value matching the working tree, so the line git attributes is not the override being judged")
	case who == excused:
		return refuse("it was recorded by the same git identity it would excuse (%q) — the override line must be committed under a different git author identity", who)
	case !dated:
		return refuse("the date of the commit that recorded the override (%s) could not be read", shortSHA(sha))
	case authorized.After(recorded.AddDate(0, 0, 1)):
		return refuse("it is dated %s, later than the commit that recorded it (%s, %s) — an authorization cannot postdate its own record", ov.date, shortSHA(sha), day)
	}
	then, err := v.git.show(sha, rel)
	seen, ok := evidenceText(then)
	if err != nil || !ok {
		return refuse("the Evidence section as committed with the override (%s) could not be read, so the override cannot be shown to cover today's Evidence", shortSHA(sha))
	}
	cur, err := os.ReadFile(filepath.Join(v.root, rel))
	if err != nil {
		return refuse("the brief's current Evidence section could not be read, so the override cannot be shown to cover it")
	}
	if now, ok := evidenceText(cur); !ok || now != seen {
		return refuse("it is stale — the Evidence section differs from what it said when the override was recorded in %s; a human must record it again", shortSHA(sha))
	}
	return ov, sha, ""
}

func evidenceText(content []byte) (string, bool) {
	lines := strings.Split(normalizeLF(content), "\n")
	start, end, ok := briefdoc.SectionBounds(lines, "Evidence", false)
	if !ok {
		return "", false
	}
	return strings.TrimRight(strings.Join(lines[start:end], "\n"), "\n"), true
}

// overrideLine blames the committed independence-override frontmatter line.
func (v *View) overrideLine(rel string) (value, sha, who, day string) {
	content, err := v.git.show("HEAD", rel)
	lines := strings.Split(string(content), "\n")
	if err != nil || strings.TrimRight(lines[0], "\r") != "---" {
		return
	}
	for i, l := range lines[1:] {
		l = strings.TrimRight(l, "\r")
		if l == "---" {
			return
		}
		rest, ok := strings.CutPrefix(l, "independence-override:")
		if !ok {
			continue
		}
		value = strings.TrimSpace(rest)
		if n := len(value); n >= 2 && (value[0] == '"' || value[0] == '\'') && value[n-1] == value[0] {
			value = value[1 : n-1]
		}
		at := fmt.Sprintf("%d,%d", i+2, i+2)
		out, err := v.history("blame", "--porcelain", "-L", at, "HEAD", "--", rel)
		if sha, _, _ = strings.Cut(out, " "); err == nil && sha != "" {
			out, _ = v.history("log", "-1", "--no-use-mailmap", "--format=%ae%x00%cs", sha, "--")
			mail, date, _ := strings.Cut(strings.TrimSpace(out), "\x00")
			who, day = lower(mail), strings.TrimSpace(date)
		}
		return
	}
	return
}

const principalCutover = "2026-09-17"

// principals requires an App-run row to say which human it ran for.
func principals(v *View) (r report) {
	for c := range v.cards(v.checked) {
		if c.Num == "" {
			continue
		}
		rows := evidenceRows(c.File.Evidence)
		for _, id := range rowOrder(rows) {
			for _, row := range rows[id] {
				runner, _, _ := strings.Cut(strings.ReplaceAll(strings.TrimSpace(row.Runner), "(", " "), " ")
				if _, human := humanRunner(row.Runner); human || !strings.HasSuffix(runner, "[bot]") {
					continue
				}
				who := onBehalfOf(row.Runner)
				if who == "" {
					msg := fmt.Sprintf("%s: Evidence row #%s was run by an App identity (%s) with no on-behalf-of principal — every App-authored Evidence row must carry the on-behalf-of annotation the write path stamps (see docs/on-behalf-of.md)", c.label(), id, row.Runner)
					if row.Date >= principalCutover {
						r.prob("%s", msg)
					} else {
						r.note("%s", msg+fmt.Sprintf(" — NOTICE, not a PROBLEM: dated %q, before the on-behalf-of write path landed (%s); no write path could have stamped this row, so it is grandfathered rather than condemned (flip to PROBLEM applies automatically once the row's own date reaches the cutover)", row.Date, principalCutover))
					}
				} else if v.cfg.Configured() && !v.cfg.isHuman(who) {
					r.prob("%s: Evidence row #%s's on-behalf-of principal %q is not in this repo's roster human map — a principal must be a login the roster recognises as human, or the neutral name the human-login map carries for one", c.label(), id, who)
				}
			}
		}
	}
	return r.sorted()
}

// isHuman takes a trusted login or the neutral name of one.
func (c *Config) isHuman(who string) bool {
	_, direct := c.Humans[who]
	_, mapped := c.Humans[c.HumanLogins[who]]
	return direct || mapped
}

func onBehalfOf(cell string) string {
	const marker = "on-behalf-of human:"
	at := strings.LastIndex(strings.ToLower(cell), marker)
	if at < 0 {
		return ""
	}
	who := cell[at+len(marker):]
	if end := strings.IndexAny(who, ") \t\n|"); end >= 0 {
		who = who[:end]
	}
	return lower(who)
}
