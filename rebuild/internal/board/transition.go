package board

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
)

// An Acceptance-Transition line records an approved change of the acceptance table after its delivery: one line, or a
// chain of numbered links. Each amendment is replayed on the original table, so only what was approved is judged.

// amendment is one such line; number is 0 outside a chain.
type amendment struct {
	number            int
	commit, approval  string
	predecessor       string // the change of acceptance before it
	delivered, amends string // the table before it and the one it makes
}

func (a amendment) fault(format string, args ...any) error {
	why := fmt.Sprintf(format, args...)
	if a.number > 0 {
		why = fmt.Sprintf("link %d: ", a.number) + why
	}
	return errors.New("acceptance transition: " + why)
}

// transitionLinks reads a chain, or nothing when no line numbers itself.
func transitionLinks(live string) (links []amendment, err error) {
	marks := markers(live, transitionMark)
	if !slices.ContainsFunc(marks, func(m markedLine) bool {
		f := strings.Fields(m.text)
		return len(f) > 1 && strings.HasPrefix(f[1], "link")
	}) {
		return nil, nil
	}
	seen := map[string]bool{}
	for i, m := range marks {
		link := amendment{number: i + 1}
		f := strings.Fields(m.text)
		if !m.literal || len(f) != 4 || f[1] != fmt.Sprintf("link=%d", i+1) || !strings.HasPrefix(f[2], "amendment=") || !strings.HasPrefix(f[3], "approval=") {
			return nil, link.fault("expected contiguous literal chain markers in link order")
		}
		link.commit, link.approval = f[2][len("amendment="):], f[3][len("approval="):]
		if !objectIDRe.MatchString(link.commit) {
			return nil, link.fault("a separate immutable amendment is required")
		}
		url, ok := parseRuling(link.approval)
		if !ok || url.host != "" {
			return nil, link.fault("a valid approval URL is required")
		}
		key := fmt.Sprintf("%s/%d", strings.ToLower(url.repo), url.comment)
		if seen[key] {
			return nil, link.fault("an approval URL cannot serve two links")
		}
		seen[key] = true
		links = append(links, link)
	}
	return links, nil
}

// transition returns the original table with the approved amendments made to it, and the commit that changed each row.
// A chain is replayed twice: first as if all of it were approved, so that nothing is asked of a forge in vain.
func (h *tableHistory) transition(live string, at coordinates, baseline, delivered string, links []amendment) (string, map[string]string, error) {
	single := amendment{delivered: delivered, amends: h.bf.Verify}
	revisions := map[string]string{}
	if len(links) > 0 {
		if err := h.follow(links, at, delivered); err != nil {
			return "", nil, err
		}
		for _, asking := range []bool{false, true} {
			table, err := baseline, error(nil)
			for i, link := range links {
				if table, err = h.amend(link, live, at, table, i == len(links)-1, asking, revisions); err != nil {
					return "", nil, err
				}
			}
			if asking {
				return table, revisions, nil
			}
		}
	}
	marks := markers(live, transitionMark)
	if len(marks) != 1 || !marks[0].literal {
		return "", nil, single.fault("one literal live Acceptance-Transition marker is required")
	}
	f := strings.Fields(marks[0].text)
	if len(f) != 3 || !strings.HasPrefix(f[1], "amendment=") || !strings.HasPrefix(f[2], "approval=") {
		return "", nil, single.fault("expected Acceptance-Transition: amendment=<full-sha> approval=<ruling-url>")
	}
	single.commit, single.approval, single.predecessor = f[1][len("amendment="):], f[2][len("approval="):], at.delivery
	if !objectIDRe.MatchString(single.commit) || single.commit == at.delivery {
		return "", nil, single.fault("a separate immutable amendment is required")
	}
	table, err := h.amend(single, live, at, baseline, true, true, revisions)
	return table, revisions, err
}

var errNoVersion = errors.New("transition requires a versioned brief-v2 definition")

// version is the acceptance version the brief declared at a commit.
func (h *tableHistory) version(rev string) (n int, declared bool, err error) {
	raw, err := h.blob(rev)
	if err != nil {
		return 0, false, err
	}
	bf, err := parseBrief(h.bf.Path, string(raw), h.v.pinnedVersion)
	if err != nil || bf == nil {
		return 0, false, errNoVersion
	}
	return bf.Version, bf.versioned, nil
}

// acceptedVersion is the version at a commit, counting an unversioned table as the first when a later commit did no
// more than say so.
func (h *tableHistory) acceptedVersion(rev string) (int, error) {
	delivery := h.delivery
	n, declared, err := h.version(rev)
	if err != nil || declared || n > 0 {
		return n, err
	}
	table, err := h.table(delivery)
	if _, declared, bad := h.version(delivery); err != nil || bad != nil || declared {
		return n, nil
	}
	reached := rev == delivery
	for _, id := range h.v.mainlineAfter(delivery) {
		now, err := h.table(id)
		if err != nil || now != table {
			return n, nil
		}
		first, declared, err := h.version(id)
		if err != nil || declared {
			if err == nil && first == 1 && reached {
				return 1, nil
			}
			return n, nil
		}
		reached = reached || id == rev
	}
	return n, nil
}

// mainlineAfter are the commits of HEAD's first-parent line after one of them, oldest first.
func (v *View) mainlineAfter(id string) []string {
	line := v.firstParents(v.strict().line("rev-parse", "--verify", "--quiet", "HEAD^{commit}"))
	at := slices.Index(line, id)
	if at < 0 {
		return nil
	}
	after := slices.Clone(line[:at])
	slices.Reverse(after)
	return after
}

// follow walks the history since delivery and checks that the links account for every change of acceptance in it.
func (h *tableHistory) follow(links []amendment, at coordinates, delivered string) error {
	version := func(rev string) (int, error) {
		n, err := h.acceptedVersion(rev)
		if err == nil && n < 1 {
			err = errNoVersion
		}
		return n, err
	}
	last := at.delivery
	lastTable := delivered
	lastVersion, err := version(at.delivery)
	if err != nil {
		return links[0].fault("%v", err)
	}
	accepted, acceptedVersion := delivered, lastVersion
	stray, open, n := "", false, 0
	here := func(format string, a ...any) error { return amendment{number: n + 1}.fault(format, a...) }
	for _, rev := range h.v.mainlineAfter(at.delivery) {
		table, err := h.table(rev)
		if err != nil {
			return here("cannot read acceptance history")
		}
		ver, err := version(rev)
		if err != nil {
			return here("%v", err)
		}
		if strings.TrimSpace(table) != strings.TrimSpace(lastTable) || ver != lastVersion {
			switch {
			case !open && n < len(links) && links[n].commit == rev:
				links[n].predecessor, links[n].amends = last, table
				last, stray, accepted, acceptedVersion = rev, "", table, ver
				n++
			case open && table == accepted && ver == acceptedVersion:
				open = false
			case !open:
				stray, open = rev, true
			case slices.ContainsFunc(links[n:], func(l amendment) bool { return l.commit == rev }):
				return here("link %d missing at %.12s", n+1, stray)
			}
		}
		lastTable, lastVersion = table, ver
	}
	if stray != "" {
		return here("link %d missing at %.12s", n+1, stray)
	}
	if n != len(links) {
		return here("amendment is not an ordered first-parent acceptance change")
	}
	final := links[n-1]
	if strings.TrimSpace(h.bf.Verify) != strings.TrimSpace(final.amends) {
		return final.fault("current Verify differs from the approved amendment")
	}
	if bf, err := h.v.brief(h.bf.Path); err != nil || bf == nil || bf.Version != lastVersion {
		return final.fault("current acceptance version differs from amendment")
	}
	for i := range links {
		if links[i].delivered = delivered; i > 0 {
			links[i].delivered = links[i-1].amends
		}
	}
	return nil
}

// amend checks one amendment and makes its approved changes to the table as it stood. current is whether the run in hand
// must have been made on it; unless asking, every change counts as approved.
func (h *tableHistory) amend(a amendment, live string, at coordinates, baseline string, current, asking bool, revisions map[string]string) (string, error) {
	v, chained := h.v, a.number > 0
	if !slices.Contains(v.mainlineAfter(a.predecessor), a.commit) {
		return "", a.fault("amendment is not after delivery on the observed first-parent chain")
	}
	parents := v.strict().commit(a.commit).parents
	if len(parents) != 1 && len(parents) != 2 {
		return "", a.fault("amendment must have one or two parents")
	}
	before, err := h.table(parents[0])
	if err != nil || strings.TrimSpace(before) != strings.TrimSpace(a.delivered) {
		return "", a.fault("acceptance changed between delivery and amendment")
	}
	fork := before
	if len(parents) == 2 {
		base := v.onlyBase(parents[0], parents[1])
		if base == "" {
			return "", a.fault("amendment has no unique merge base")
		}
		if fork, err = h.table(base); err != nil || !sameRows(fork, before) || chained && strings.TrimSpace(fork) != strings.TrimSpace(before) {
			return "", a.fault("amendment divergence differs from pre-merge main acceptance")
		}
	}
	amended, err := h.table(a.commit)
	if err != nil || strings.TrimSpace(amended) != strings.TrimSpace(a.amends) {
		return "", a.fault("current Verify differs from the approved amendment")
	}
	c := change{a: a, baseline: baseline, amended: amended, delivery: at.delivery, cells: map[string]rowChange{}}
	if err := c.compare(); err != nil {
		return "", err
	}
	c.onlyVersion = chained && a.delivered == amended && before == amended && fork == amended
	if len(c.cells) == 0 && !c.onlyVersion {
		return "", a.fault("no changed original command or Expect")
	}
	if c.addsEnv && !c.changesEnv() {
		return "", a.fault("table-layout changes are unsupported")
	}
	was, err := h.acceptedVersion(parents[0])
	now := 0
	if err == nil {
		now, err = h.acceptedVersion(a.commit)
	}
	switch {
	case err != nil && !errors.Is(err, errNoVersion):
		return "", a.fault("cannot read acceptance version")
	case err != nil || was < 1 || now < 1:
		return "", a.fault("%v", errNoVersion)
	case now != was+1:
		return "", a.fault("amendment must increment the acceptance version exactly once")
	}
	if !chained {
		if bf, err := v.brief(h.bf.Path); err != nil || bf == nil || bf.Version != now {
			return "", a.fault("current acceptance version differs from amendment")
		}
	}
	repairs, err := h.evidenceKept(a, live, at.delivery, parents[0])
	if err != nil {
		return "", err
	}
	if current {
		if why := h.staleRun(a.commit, live, baseline); why == staleWitness {
			return "", a.fault("every original row needs a fresh witness at or after amendment")
		} else if why != "" {
			return "", a.fault("%s", why)
		}
	}
	if asking {
		if err := h.approve(&c, at, repairs); err != nil {
			return "", err
		}
	}
	if c.onlyVersion {
		return baseline, nil
	}
	for id := range c.cells {
		revisions[id] = a.commit
	}
	return c.apply()
}

// evidenceKept checks that the Evidence written before the amendment still opens the section, but for approved repairs.
func (h *tableHistory) evidenceKept(a amendment, live, delivery, parent string) ([]evidenceRepair, error) {
	past, err := h.evidence(parent)
	if err != nil {
		return nil, a.fault("cannot read historical Evidence")
	}
	first, err := h.evidence(delivery)
	if err != nil || !keepsEvidence(past, first) {
		return nil, a.fault("pre-amendment history lost delivered Evidence")
	}
	if then, err := h.evidence(a.commit); err != nil || then != past {
		return nil, a.fault("amendment changed historical Evidence")
	}
	kept, repairs, err := h.repaired(past, live, parent, a.number <= 1)
	if err != nil {
		return nil, a.fault("%v", err)
	}
	if !strings.HasPrefix(strings.TrimSpace(h.bf.Evidence), strings.TrimSpace(kept)) {
		return nil, a.fault("historical Evidence was not preserved")
	}
	return repairs, nil
}

func keepsEvidence(past, delivered string) bool {
	if strings.HasPrefix(strings.TrimSpace(past), strings.TrimSpace(delivered)) {
		return true
	}
	const placeholder = "<!-- Independent verifier appends one row per Verify command after implementation. -->"
	return strings.TrimSpace(delivered) == placeholder && slices.ContainsFunc(strings.Split(past, "\n"), func(l string) bool {
		l = strings.TrimSpace(l)
		quoted := strings.HasPrefix(l, ">")
		for strings.HasPrefix(l, ">") {
			l = strings.TrimSpace(l[1:])
		}
		return quoted && l == placeholder
	})
}

const staleWitness = "a witness is older than the commit"

// staleRun is why the latest PASS is not the verifier's own run of every row of a table on a tree that has the commit.
func (h *tableHistory) staleRun(commit, live, table string) string {
	p, err := h.v.latestPass(h.bf.Evidence)
	if err != nil {
		return "a fresh completed independent run is required"
	}
	if err := h.vouched(p); err != nil {
		return err.Error()
	}
	evidence := evidenceRows(live)
	for _, r := range compileRows(table) {
		tree := ""
		if w := lastWitness(evidence[r.ID]); w != nil {
			tree = w.tree()
		}
		if !objectIDRe.MatchString(tree) && objectIDRe.MatchString(p.sha) && len(tree) >= 12 && strings.HasPrefix(p.sha, tree) &&
			h.v.strict().line("rev-parse", "--verify", "--quiet", tree+"^{commit}") == p.sha {
			tree = p.sha
		}
		if !objectIDRe.MatchString(tree) {
			return "fresh witnesses must name full immutable execution revisions"
		}
		if !h.v.isAncestor(commit, tree) {
			return staleWitness
		}
	}
	return ""
}

// rowChange is what an amendment does to one original row.
type rowChange struct {
	columns   string // the name an approval gives it
	next      VerifyRow
	mustAgree bool // whether an approval may not leave it out
}

// change replays an amendment on the table as it stood.
type change struct {
	a                           amendment
	baseline, amended, delivery string
	addsEnv                     bool
	cells                       map[string]rowChange
	order                       []string // the changed rows as the table has them
	onlyVersion                 bool     // whether the version alone went up
	pinned                      bool     // whether it leans on the one pinned exception
	source                      map[string]VerifyRow
}

func (c *change) changesEnv() bool {
	for _, r := range c.cells {
		if r.columns == "Env" {
			return true
		}
	}
	return false
}

func rowsByID(rows []VerifyRow) map[string]VerifyRow {
	by := map[string]VerifyRow{}
	for _, r := range rows {
		by[r.ID] = r
	}
	return by
}

// compare names the change made to each original row, refusing one no approval can cover.
func (c *change) compare() error {
	a, chained := c.a, c.a.number > 0
	if was, now := tableHeader(a.delivered), tableHeader(c.amended); chained && !slices.Equal(was, now) {
		if !addsEnvColumn(was, now) || !slices.Equal(tableHeader(c.baseline), was) {
			return a.fault("table-layout changes are unsupported")
		}
		c.addsEnv = true
	}
	was, now := compileRows(a.delivered), compileRows(c.amended)
	if len(was) != len(now) {
		return a.fault("row addition, deletion or renumbering is unsupported")
	}
	c.source = rowsByID(compileRows(c.baseline))
	mixed := ""
	for i, old := range was {
		next := now[i]
		if old.ID != next.ID {
			return a.fault("row order or identity changed")
		}
		source, original := c.source[old.ID]
		unchanged := sameRow(old, next)
		if old.EnvCell != next.EnvCell {
			switch {
			case !chained:
				return a.fault("Env changes require a v2 approval chain")
			case !original:
				return a.fault("supplemental rows cannot be amended or promoted")
			}
			prior := rowCells(a.delivered, old.ID, "env")
			if unchanged && prior != nil && slices.Equal(prior, rowCells(c.amended, next.ID, "env")) {
				if !sameRow(source, old) || source.EnvCell != old.EnvCell {
					return a.fault("a changed Env must still carry its complete prior definition")
				}
				c.cells[old.ID] = rowChange{"Env", next, true}
				continue
			}
			if mixed == "" {
				mixed = old.ID
			}
		}
		if original && next.Expect != source.Expect && sameRow(source, withExpect(next, source)) {
			c.cells[old.ID] = rowChange{"Expect", next, false}
			continue
		}
		if unchanged {
			continue
		}
		if !original {
			return a.fault("supplemental rows cannot be amended or promoted")
		}
		columns, why := c.columns(source, old, next)
		if why != "" {
			return a.fault("%s", why)
		}
		c.cells[old.ID] = rowChange{columns, next, true}
	}
	for _, r := range was {
		if _, ok := c.cells[r.ID]; ok {
			c.order = append(c.order, r.ID)
		}
	}
	if mixed != "" {
		return a.fault("an Env change cannot combine with another cell change in one link: row %s", mixed)
	}
	return nil
}

func withExpect(r, from VerifyRow) VerifyRow {
	r.Expect, r.RiskText = from.Expect, from.RiskText
	return r
}

func withCommand(r, from VerifyRow) VerifyRow {
	r.Command, r.CommandCell, r.ProseLed, r.RiskText = from.Command, from.CommandCell, from.ProseLed, from.RiskText
	return r
}

// columns says which cells of an original row an amendment changed, or why it may not.
func (c *change) columns(source, old, next VerifyRow) (columns, why string) {
	chained, whole := c.a.number > 0, sameRow(source, old)
	if chained && source.Class != next.Class && source.CommandCell == next.CommandCell && old.EnvCell == next.EnvCell {
		same := withExpect(next, source)
		same.Class = source.Class
		_, was := briefdoc.SplitRowClassCell(source.ClassCell)
		_, now := briefdoc.SplitRowClassCell(next.ClassCell)
		switch {
		case !sameRow(source, same) || !slices.Equal(was, now):
			return "", "a Class change must retain the row's command, shell and obligations"
		case !slices.Contains(rowClasses, next.Class):
			return "", "a Class change must name a known row class"
		case source.Class == gateHuman:
			return "", "a gate:human row cannot change class: a human decides it"
		case !whole:
			return "", "a changed class must still carry its complete prior definition"
		case next.Expect != source.Expect:
			return "Class+Expect", ""
		}
		return "Class", ""
	}
	if chained && source.CommandCell != next.CommandCell && source.Expect != next.Expect {
		if same := withCommand(next, source); !sameRow(source, withExpect(same, source)) {
			return "", "combined changes must retain row identity, class, shell and obligations"
		}
		if !whole {
			return "", "a changed command must still carry its complete prior definition"
		}
		return "Command+Expect", ""
	}
	if chained && (old.Command == "" || old.ProseLed != "") && next.ProseLed == "" && !checksNothing(next.Command) &&
		briefdoc.OnlyCommandMarkerAdded(old.CommandCell, next.CommandCell, next.Command) {
		if !c.sameAround(source, old, next) || !onlyCellReplaced(c.a.delivered, c.amended, old, next) {
			return "", "command marker must retain the prior definition and all other cells"
		}
		if !whole {
			if !c.isDrill(source, old, next) {
				return "", "command marker must retain the prior definition and all other cells"
			}
			if c.a.number != 2 {
				return "", "the pinned command marker exception is bound to another link"
			}
			c.pinned = true
		}
		return "CommandMarker", ""
	}
	columns = "Command"
	if chained && plainCommand(old) && plainCommand(next) {
		if columns = "PlainCommand"; !c.sameAround(source, old, next) {
			return "", "plain-shell replacement must retain every other original row cell"
		}
	} else if was, now := aroundSpan(old), aroundSpan(next); was == nil || now == nil || *was != *now {
		return "", "changed commands require one unambiguous code span and identical surrounding context"
	}
	same := withCommand(next, old)
	same.ProseLed = next.ProseLed
	if next.Command == old.Command || !sameRow(old, same) {
		return "", "only command-only or Expect-only original-row changes are supported"
	}
	if !whole {
		return "", "a changed command must still carry its complete original delivered definition"
	}
	return columns, ""
}

// sameAround is whether the row kept every cell but its command in all three tables.
func (c *change) sameAround(source, old, next VerifyRow) bool {
	was := commandRowCells(c.baseline, source)
	return was != nil && slices.Equal(was, commandRowCells(c.a.delivered, old)) && slices.Equal(was, commandRowCells(c.amended, next))
}

func onlyCellReplaced(before, after string, old, next VerifyRow) bool {
	line := func(table string, r VerifyRow) string {
		for l := range strings.SplitSeq(table, "\n") {
			if f := briefdoc.SplitRowEscaped(l); len(f) > 0 && strings.TrimSpace(f[0]) == r.ID && strings.Count(l, r.CommandCell) == 1 {
				return l
			}
		}
		return ""
	}
	was := line(before, old)
	return was != "" && strings.Replace(was, old.CommandCell, next.CommandCell, 1) == line(after, next)
}

// plainCommand is whether a row's command stands in its cell as plain text that nothing could read another way.
func plainCommand(r VerifyRow) bool {
	return r.Classed && in(r.Class, classCheck, classCI) && r.Shell == "sh" && r.ProseLed == "" && r.Command != "" && r.Command == r.CommandCell &&
		!strings.ContainsAny(r.Command, "`#") && !strings.ContainsFunc(r.Command, func(c rune) bool {
		return unicode.IsControl(c) || unicode.Is(unicode.Cf, c) || c == '\u2028' || c == '\u2029'
	})
}

// aroundSpan is the text on either side of a cell's only code span, nil when the command is not exactly that span.
func aroundSpan(r VerifyRow) *[2]string {
	spans, plain := briefdoc.RenderedCodeSpans(r.CommandCell)
	if !plain || len(spans) != 1 || !spans[0].CleanEnd || spans[0].Text != r.Command || r.ProseLed != "" {
		return nil
	}
	before, after, found := strings.Cut(r.CommandCell, codeSpan(r.Command))
	if !found || strings.Contains(before+after, "`") {
		return nil
	}
	return &[2]string{before, after}
}

// codeSpan writes a command as Markdown code, fenced by one backtick more than it holds in a row.
func codeSpan(cmd string) string {
	longest, n := 0, 0
	for i := range len(cmd) {
		if n++; cmd[i] != '`' {
			n = 0
		}
		longest = max(longest, n)
	}
	if longest > 0 && (strings.HasPrefix(cmd, "`") || strings.HasSuffix(cmd, "`")) {
		cmd = " " + cmd + " "
	}
	fence := strings.Repeat("`", longest+1)
	return fence + cmd + fence
}

func trimmedCells(line string) []string {
	cells := briefdoc.SplitRowEscaped(strings.TrimSpace(line))
	for i := range cells {
		cells[i] = strings.TrimSpace(cells[i])
	}
	return cells
}

func isTableHeader(cells []string) bool { return len(cells) > 0 && cells[0] == "#" }

// tableHeader is the first header row keyed by #.
func tableHeader(table string) []string {
	for l := range strings.SplitSeq(table, "\n") {
		if cells := trimmedCells(l); isTableHeader(cells) {
			return cells
		}
	}
	return nil
}

// columnNamed is the only column of that name in any case, or -1.
func columnNamed(header []string, name string) int {
	at := -1
	for i, c := range header {
		if strings.EqualFold(c, name) {
			if at >= 0 {
				return -1
			}
			at = i
		}
	}
	return at
}

func addsEnvColumn(was, now []string) bool {
	col := columnNamed(now, "env")
	return len(was) > 0 && col >= 0 && len(now) == len(was)+1 && slices.Equal(was, slices.Delete(slices.Clone(now), col, col+1))
}

// rowCells are the named cells of a table's one row with an id, but for one column; nil when it is not the only one.
func rowCells(table, id, but string) (out []string) {
	header := tableHeader(table)
	skip := columnNamed(header, but)
	for l := range strings.SplitSeq(table, "\n") {
		cells := trimmedCells(l)
		if len(cells) == 0 || cells[0] != id {
			continue
		}
		if out != nil || len(cells) != len(header) {
			return nil
		}
		out = []string{}
		for i, c := range cells {
			if i != skip {
				out = append(out, header[i]+"="+c)
			}
		}
	}
	return out
}

func commandRowCells(table string, r VerifyRow) []string {
	header := tableHeader(table)
	col := slices.Index(header, "Command")
	if col < 0 || slices.Contains(header[col+1:], "Command") {
		return nil
	}
	var row []string
	for l := range strings.SplitSeq(table, "\n") {
		cells := trimmedCells(l)
		if len(cells) == 0 || cells[0] != r.ID {
			continue
		}
		if row != nil || len(cells) != len(header) || cells[col] != r.CommandCell {
			return nil
		}
		cells[col] = strings.Join(header, "|")
		row = cells
	}
	return row
}

// apply writes the changed cells into the table as it stood, and checks that nothing else moved.
func (c *change) apply() (string, error) {
	lines, ok := strings.Split(c.baseline, "\n"), true
	if c.addsEnv {
		if lines, ok = withEnvColumn(lines, tableHeader(c.amended)); !ok {
			return "", c.a.fault("cannot add the Env column to the original table")
		}
	}
	var header []string
	written := map[string]bool{}
	for i, line := range lines {
		cells := trimmedCells(line)
		if len(cells) < 2 {
			continue
		}
		if isTableHeader(cells) {
			header = cells
			continue
		}
		id := cells[0]
		now, ok := c.cells[id]
		if !ok {
			continue
		}
		source := c.source[id]
		command := lastIndex(header, "Command")
		if command < 0 || command >= len(cells) {
			return "", c.a.fault("cannot locate the original command cell")
		}
		if strings.HasSuffix(now.columns, "Expect") {
			col := lastIndex(header, "Expect")
			if col < 0 || col >= len(cells) || cells[col] != source.Expect {
				return "", c.a.fault("cannot locate the original Expect cell")
			}
			cells[col] = now.next.Expect
		}
		if now.columns == "Env" {
			col := columnNamed(header, "env")
			if col < 0 || col >= len(cells) || cells[col] != source.EnvCell {
				return "", c.a.fault("cannot locate the original Env cell")
			}
			cells[col] = now.next.EnvCell
		}
		if strings.HasPrefix(now.columns, "Class") {
			col := columnNamed(header, "class")
			if col < 0 || col >= len(cells) || cells[col] != source.ClassCell {
				return "", c.a.fault("cannot locate the original Class cell")
			}
			cells[col] = now.next.ClassCell
		}
		switch now.columns {
		case "Command+Expect", "PlainCommand", "CommandMarker":
			cells[command] = now.next.CommandCell
		case "Command":
			if cells[command] != source.CommandCell {
				return "", c.a.fault("original command cell does not match its parsed definition")
			}
			cells[command] = strings.Replace(source.CommandCell, codeSpan(source.Command), codeSpan(now.next.Command), 1)
		}
		written[id] = true
		lines[i] = "| " + strings.Join(cells, " | ") + " |"
	}
	if len(written) != len(c.cells) {
		return "", c.a.fault("initial transitions require an explicit first-column # header and every changed row ID")
	}
	table := strings.Join(lines, "\n")
	rows := compileRows(table)
	if len(rows) != len(c.source) {
		return "", c.a.fault("effective table lost original obligations")
	}
	for _, r := range rows {
		want, ok := c.source[r.ID]
		if !ok {
			return "", c.a.fault("effective table added an obligation")
		}
		if now, ok := c.cells[r.ID]; ok {
			want = now.next
		}
		if !sameRow(r, want) {
			return "", c.a.fault("effective table changed an unchanged obligation or command context")
		}
	}
	for _, r := range rows {
		want := c.source[r.ID].EnvCell
		if now, ok := c.cells[r.ID]; ok && now.columns == "Env" {
			want = now.next.EnvCell
		}
		if r.EnvCell != want {
			return "", c.a.fault("effective table changed an unnamed Env cell")
		}
	}
	if c.addsEnv && !slices.Equal(tableHeader(table), tableHeader(c.amended)) {
		return "", c.a.fault("effective table layout differs from the approved amendment")
	}
	return table, nil
}

// withEnvColumn adds an empty Env column to the one table keyed by #.
func withEnvColumn(lines, header []string) ([]string, bool) {
	col, out := columnNamed(header, "env"), slices.Clone(lines)
	found, inTable := false, false
	for i, line := range out {
		if !isTableRow(line) {
			inTable = false
			continue
		}
		cells := trimmedCells(line)
		head := isTableHeader(cells)
		if !head && !inTable {
			continue
		}
		if head && found || len(cells) != len(header)-1 {
			return nil, false
		}
		add, open, sep, shut := "", "| ", " | ", " |"
		if head {
			found, inTable, add = true, true, header[col]
		} else if strings.Trim(strings.Join(cells, ""), ":-") == "" {
			add, open, sep, shut = "---", "|", "|", "|"
		}
		if cells = slices.Insert(cells, col, add); head && !slices.Equal(cells, header) {
			return nil, false
		}
		out[i] = open + strings.Join(cells, sep) + shut
	}
	return out, found
}
