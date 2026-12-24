package board

import (
	"errors"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
)

// Who wrote the latest PASS: every line of it, and every later change of the Evidence, must be the verifier's own or a
// roster human's.

const noSuchFile = "\x00absent"

// evidenceAt is a brief's Evidence section at a commit, or noSuchFile.
func (h *tableHistory) evidenceAt(rev string) string {
	raw, err := h.blob(rev)
	if err != nil {
		return noSuchFile
	}
	return evidenceBody(string(raw))
}

func (h *tableHistory) evidence(rev string) (string, error) {
	if s := h.evidenceAt(rev); s != noSuchFile {
		return s, nil
	}
	return "", errors.New("no such file")
}

func evidenceBody(raw string) string {
	lines := strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")
	start, end, ok := briefdoc.SectionBounds(lines, "Evidence", false)
	if !ok {
		return ""
	}
	return strings.Join(lines[start:end], "\n")
}

// strippedSpans gives, for each line of a section without its comments, the section lines it was made of.
func strippedSpans(section string) (spans [][2]int, ok bool) {
	want, open := stripComments(section)
	if open >= 0 {
		return nil, false
	}
	var got strings.Builder
	line, first, at := 0, 0, 0
	for _, m := range append(commentRe.FindAllStringIndex(section, -1), []int{len(section), len(section)}) {
		for _, c := range []byte(section[at:m[0]]) {
			got.WriteByte(c)
			if c == '\n' {
				spans = append(spans, [2]int{first, line})
				line++
				first = line
			}
		}
		line += strings.Count(section[m[0]:m[1]], "\n")
		at = m[1]
	}
	return append(spans, [2]int{first, line}), got.String() == want
}

// vouched says why the latest PASS cannot be credited to an accepted author.
func (h *tableHistory) vouched(p passRun) error {
	v, base := h.v, path.Base(h.rel)
	a, why := v.cfg.actors()
	if why != "" {
		return fmt.Errorf("provenance: %s", why)
	}
	if !v.git.complete() {
		return fmt.Errorf("provenance: %s is in a shallow clone — blame cannot reach the commits behind the PASS", base)
	}
	raw, err := v.read(h.bf.Path)
	if err != nil {
		return err
	}
	content := normalizeLF(raw)
	lines, evidence := strings.Split(content, "\n"), h.bf.Evidence
	start, end, ok := evidenceLines(content)
	if last := start - 1 + strings.Count(evidence, "\n") + 1; !ok || last > len(lines) || strings.Join(lines[start-1:last], "\n") != evidence {
		return fmt.Errorf("provenance: the Evidence section of %s cannot be mapped to file lines", base)
	}
	spans, ok := strippedSpans(evidence)
	if !ok {
		return fmt.Errorf("provenance: the comment-stripped Evidence of %s cannot be mapped to file lines", base)
	}
	if len(p.marks) == 0 {
		return fmt.Errorf("provenance: no PASS lines to blame")
	}
	first := start + spans[p.start][0]
	blamed, err := v.blame(h.rel, first, end)
	if err != nil {
		return fmt.Errorf("provenance: git blame %s: %v", base, err)
	}
	if len(blamed) != end-first+1 {
		return fmt.Errorf("provenance: blame of %s returned %d line(s) for the %d line(s) of the PASS run and after", base, len(blamed), end-first+1)
	}
	accepted := func(l blamedLine) (string, error) {
		by, err := v.rawAuthor(l.commit)
		if err != nil {
			return "", fmt.Errorf("provenance: %s: %v", base, err)
		}
		if by == (author{}) || l.commit == "" {
			return "", fmt.Errorf("provenance: blame of %s named no author or commit for a line of the PASS run", base)
		}
		kind, why := a.judge(by)
		if kind == actorAccepted {
			return "", nil
		}
		return why, nil
	}
	var verdict []blamedLine
	for _, m := range p.marks {
		verdict = blamed[start+spans[m][0]-first : start+spans[m][1]-first+1]
		for _, l := range verdict {
			if why, err := accepted(l); err != nil {
				return err
			} else if why != "" {
				return refusing("provenance: a line of the latest PASS (the marker or a Date/Runner row) is not owned by the bound verifier or a roster human — %s", why)
			}
		}
	}
	if h.evidenceAt("HEAD") != evidenceBody(content) {
		return refusing("provenance: the Evidence section of %s differs from HEAD — an uncommitted change has no author to judge; commit it as the verifier or discard it", base)
	}
	open := false
	for _, l := range blamed {
		var content bool
		if content, open = bearing(l.text, open); !content {
			continue
		}
		if why, err := accepted(l); err != nil {
			return err
		} else if why != "" {
			return refusing("provenance: a content line of the latest PASS run or after it (%q) is not owned by the bound verifier or a roster human — %s", l.text, why)
		}
	}
	return h.vouchedSince(a, verdict, base)
}

// vouchedSince judges every commit that changed the Evidence section from the ones that wrote the verdict line on.
func (h *tableHistory) vouchedSince(a actors, verdict []blamedLine, base string) error {
	var commits []string
	for _, l := range verdict {
		if strings.Trim(l.commit, "0") == "" {
			return fmt.Errorf("provenance: the PASS marker of %s has no commit to walk history from", base)
		}
		if h.evidenceAt(l.commit) == noSuchFile {
			return fmt.Errorf("provenance: %s is not at this path in commit %.12s, which wrote the PASS marker — history across a move cannot be judged", base, l.commit)
		}
		later, err := h.v.history("rev-list", "--full-history", l.commit+"..HEAD", "--", h.rel)
		if err != nil {
			return fmt.Errorf("provenance: git rev-list %s..HEAD %s: %v", l.commit, base, err)
		}
		for _, id := range append([]string{l.commit}, strings.Fields(later)...) {
			addOnce(&commits, id)
		}
	}
	for _, id := range commits {
		by, err := h.v.rawAuthor(id)
		if err != nil {
			return fmt.Errorf("provenance: %s: %v", base, err)
		}
		now := h.evidenceAt(id)
		if now == noSuchFile {
			return fmt.Errorf("provenance: %s is not at this path in commit %.12s, after the latest PASS — history across a move or removal cannot be judged", base, id)
		}
		if !h.changedEvidence(id, now) {
			continue
		}
		if kind, why := a.judge(by); kind != actorAccepted {
			return refusing("provenance: commit %.12s changed the Evidence section of %s, writing the latest PASS or after it, and is not the bound verifier's or a roster human's — %s", id, base, why)
		}
	}
	return nil
}

// changedEvidence is whether a commit did more to the section than take one parent's text over sides that brought none.
func (h *tableHistory) changedEvidence(id, now string) bool {
	parents := h.v.git.commit(id).parents
	for _, kept := range parents {
		if h.evidenceAt(kept) != now {
			continue
		}
		if !slices.ContainsFunc(parents, func(other string) bool {
			theirs := h.evidenceAt(other)
			if theirs == now {
				return false
			}
			unmoved, both := false, false
			for _, base := range strings.Fields(h.v.git.line("merge-base", "--all", "--end-of-options", kept, other)) {
				was := h.evidenceAt(base)
				unmoved, both = unmoved || was == theirs, both || was == now
			}
			return !unmoved || both
		}) {
			return false
		}
	}
	return true
}

// An Evidence-Repair line names an approved commit that set the shape of old Evidence right without changing what it says.

const repairMark = "Evidence-Repair:"

var (
	repairURLRe       = regexp.MustCompile(`^https://github\.com/([A-Za-z0-9_.-]+)/([A-Za-z0-9_.-]+)/(issues|pull)/([1-9][0-9]*)#issuecomment-([1-9][0-9]*)$`)
	repairPrincipalRe = regexp.MustCompile(` \(on-behalf-of human:[0-9A-Za-z_]+\)$`)
	repairHTMLRe      = regexp.MustCompile(`<[A-Za-z/?!]`)
	repairDefRe       = regexp.MustCompile(`^[ \t]{0,3}\[[^\]]+\]:`)
	repairKeeps       = []string{verificationTable, transitionMark, repairMark, "Verification-Attestation:"}
)

// repairs maps each repair commit to the number of the issue or pull request that approved it.
func repairs(live string) (approved map[string]string, order []string, err error) {
	approved, seen := map[string]string{}, map[int64]bool{}
	for _, m := range markers(live, repairMark) {
		f := strings.Fields(m.text)
		if !m.literal || len(f) != 3 || !strings.HasPrefix(f[1], "commit=") || !strings.HasPrefix(f[2], "approval=") {
			return nil, nil, errors.New("evidence repair: expected Evidence-Repair: commit=<full-sha> approval=<comment-url>")
		}
		id := f[1][len("commit="):]
		if !objectIDRe.MatchString(id) {
			return nil, nil, errors.New("evidence repair: a full immutable repair commit is required")
		}
		url := repairURLRe.FindStringSubmatch(f[2][len("approval="):])
		var comment int64
		if url != nil {
			_, err = strconv.Atoi(url[4])
			if err == nil {
				comment, err = strconv.ParseInt(url[5], 10, 64)
			}
		}
		if url == nil || err != nil {
			return nil, nil, errors.New("evidence repair: a valid issue or pull-request comment approval URL is required")
		}
		if approved[id] != "" || seen[comment] {
			return nil, nil, errors.New("evidence repair: a repair commit or approval cannot appear twice")
		}
		approved[id], seen[comment] = url[4], true
		order = append(order, id)
	}
	return approved, order, nil
}

// repaired is the Evidence a later record must still open with, once the approved repairs after a commit are made.
func (h *tableHistory) repaired(past, live, since string, strict bool) (string, error) {
	approved, order, err := repairs(live)
	if err != nil || len(order) == 0 {
		return past, err
	}
	line := h.v.mainlineAfter(since)
	if strict {
		for _, id := range order {
			if !slices.Contains(line, id) {
				return "", fmt.Errorf("evidence repair: %.12s is not after the amendment's parent on the observed first-parent chain", id)
			}
		}
	}
	for i, id := range line {
		if approved[id] == "" {
			continue
		}
		fault := func(why string) (string, error) { return "", fmt.Errorf("evidence repair %.12s: %s", id, why) }
		if i == 0 {
			return fault("a repair cannot be the amendment commit itself")
		}
		before, after := h.evidenceAt(line[i-1]), h.evidenceAt(id)
		if before == noSuchFile || after == noSuchFile {
			return fault("cannot read Evidence around the repair")
		}
		if !strings.HasPrefix(strings.TrimSpace(before), strings.TrimSpace(past)) {
			return fault("historical Evidence was not preserved before the repair")
		}
		was, bad := h.table(line[i-1])
		if now, err := h.table(id); bad != nil || err != nil || was != now {
			return fault("a repair cannot touch any Verify row")
		}
		if before == after {
			return fault("the repair does not change Evidence")
		}
		why := repairedRows(before, after)
		if why == "" {
			why = repairedText(before, after)
		}
		if why != "" {
			return fault(why)
		}
		_, raw, err := h.v.git.object(id)
		if err != nil {
			return fault("could-not-check the repair commit message: " + err.Error())
		}
		if _, message, _ := strings.Cut(string(raw), "\n\n"); !standsAlone(message, "#"+approved[id]) {
			return fault("the repair commit does not name its approval's issue or pull request")
		}
		past = after
	}
	return past, nil
}

// standsAlone is whether an id appears in a text other than as part of a longer one.
func standsAlone(text, id string) bool {
	part := func(b byte) bool {
		return b == '-' || b == '_' || b >= '0' && b <= '9' || b >= 'A' && b <= 'Z' || b >= 'a' && b <= 'z'
	}
	for from := 0; ; {
		i := strings.Index(text[from:], id)
		if i < 0 {
			return false
		}
		i += from
		if end := i + len(id); (i == 0 || !part(text[i-1])) && (end == len(text) || !part(text[end])) {
			return true
		}
		from = i + 1
	}
}

type repairRow struct {
	line  string
	first bool // of its table
}

func splitRows(section string) (rows []repairRow, text []string) {
	in := false
	for l := range strings.SplitSeq(section, "\n") {
		row := isTableRow(l)
		if row {
			rows = append(rows, repairRow{l, !in})
		} else {
			text = append(text, l)
		}
		in = row
	}
	return rows, text
}

func isRuleCells(cells []string) bool {
	return len(cells) > 0 && !slices.ContainsFunc(cells, func(c string) bool { return c == "" || strings.Trim(c, ":-") != "" })
}

// repairedRows allows two repairs of a table: its Date / Runner column split in two, and a principal added to a Runner.
func repairedRows(before, after string) string {
	was, _ := splitRows(before)
	now, _ := splitRows(after)
	if len(was) != len(now) {
		return "a repair cannot add or remove table rows"
	}
	var header []string
	split := false
	for i := range was {
		if was[i].first != now[i].first {
			return "a repair cannot split or join a table"
		}
		if was[i].first {
			header, split = nil, false
		}
		o, n := trimmedCells(was[i].line), trimmedCells(now[i].line)
		head := isTableHeader(o) && len(o) > 1 && i+1 < len(was) && !was[i+1].first && isRuleCells(trimmedCells(was[i+1].line))
		at := slices.Index(header, "Date / Runner")
		switch {
		case was[i].line == now[i].line && head:
			header, split = o, false
		case was[i].line == now[i].line:
			if split {
				return "a repair must split every row of a split table"
			}
		case isRuleCells(o):
			if !isRuleCells(n) || len(n) != len(o)+1 || !split {
				return "a repair changed a table separator"
			}
		case head:
			if at = slices.Index(o, "Date / Runner"); at < 0 || !slices.Equal(n, slices.Replace(slices.Clone(o), at, at+1, "Date", "Runner")) {
				return "a repair may only split the Date / Runner header"
			}
			header, split = o, true
		case header == nil:
			return "a repair changed a row outside any table"
		case split:
			if len(o) != len(header) || len(n) != len(o)+1 {
				return "a repair changed a row's shape"
			}
			if j := firstOther(o, slices.Delete(slices.Clone(n), at, at+1), at); j >= 0 {
				return fmt.Sprintf("a repair changed the %s cell of row %s", header[j], o[0])
			}
			day := strings.IndexAny(o[at], " \t")
			if day <= 0 || n[at] != o[at][:day] || !dayRe.MatchString(n[at]) || strings.TrimSpace(o[at][day:]) == "" ||
				!addsPrincipal(strings.TrimSpace(o[at][day:]), n[at+1]) {
				return fmt.Sprintf("a repair changed the Date / Runner text of row %s", o[0])
			}
		default:
			runner := slices.Index(header, "Runner")
			if runner < 0 || len(o) != len(n) {
				return "a repair changed a row outside the Date/Runner split"
			}
			if j := firstOther(o, n, runner); j >= len(header) {
				return fmt.Sprintf("a repair changed the unnamed cell of row %s", o[0])
			} else if j >= 0 {
				return fmt.Sprintf("a repair changed the %s cell of row %s", header[j], o[0])
			}
			if !addsPrincipal(o[runner], n[runner]) {
				return fmt.Sprintf("a repair changed the Runner text of row %s", o[0])
			}
		}
	}
	return ""
}

// firstOther is the first place two rows differ, but for one column, or -1.
func firstOther(o, n []string, but int) int {
	for i := range o {
		if i != but && o[i] != n[i] {
			return i
		}
	}
	return -1
}

func addsPrincipal(old, next string) bool {
	added, ok := strings.CutPrefix(next, old)
	return ok && (added == "" || repairPrincipalRe.FindString(added) == added && !strings.Contains(old, "(on-behalf-of "))
}

// repairedText allows a repair to add lines of plain text that no reader would take for part of the record.
func repairedText(before, after string) string {
	_, was := splitRows(before)
	_, now := splitRows(after)
	var added []string
	i := 0
	for _, l := range now {
		if i < len(was) && l == was[i] {
			i++
		} else {
			added = append(added, l)
		}
	}
	if i != len(was) {
		return "a repair removed or altered historical Evidence text"
	}
	for _, l := range added {
		if slices.ContainsFunc(repairKeeps, func(m string) bool { return strings.Contains(l, m) }) {
			return "a repair cannot add a marker"
		}
	}
	if len(verdictWords(added)) > 0 {
		return "a repair cannot add a verdict"
	}
	for _, l := range added {
		t := strings.TrimSpace(l)
		switch {
		case strings.Contains(l, "<!--") || strings.Contains(l, "-->") || strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~"):
			return "a repair cannot add a comment or fence line"
		case repairHTMLRe.MatchString(l):
			return "a repair cannot add an HTML line"
		case repairDefRe.MatchString(l):
			return "a repair cannot add a link-reference or footnote definition"
		}
	}
	if !slices.Equal(tableSizes(before), tableSizes(after)) {
		return "a repair cannot split or join a table"
	}
	wasLive, wasOpen := stripComments(before)
	nowLive, nowOpen := stripComments(after)
	for _, m := range repairKeeps {
		if len(markers(wasLive, m)) != len(markers(nowLive, m)) {
			return "a repair cannot add a marker"
		}
	}
	if (wasOpen < 0) != (nowOpen < 0) {
		return "a repair cannot open an unterminated comment"
	}
	if !slices.EqualFunc(verdictWords(strings.Split(wasLive, "\n")), verdictWords(strings.Split(nowLive, "\n")), func(a, b verdictWord) bool {
		return a.word == b.word && a.strict == b.strict && a.struck == b.struck
	}) {
		return "a repair cannot add a verdict"
	}
	rows := evidenceRows(after)
	for id, had := range evidenceRows(before) {
		if len(rows[id]) != len(had) {
			return "a repair cannot hide an Evidence row"
		}
	}
	return ""
}

func tableSizes(section string) (sizes []int) {
	rows, _ := splitRows(section)
	for _, r := range rows {
		if r.first {
			sizes = append(sizes, 0)
		}
		sizes[len(sizes)-1]++
	}
	return sizes
}
