package board

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
)

const (
	tableBegin = "<!-- statusgen:briefs:begin -->"
	tableEnd   = "<!-- statusgen:briefs:end -->"
	emptyCell  = "—"
	mileBegin  = "<!-- statusgen:milestones:begin -->"
	mileEnd    = "<!-- statusgen:milestones:end -->"
)

// between splits content around a pair of markers, which stay with the outer parts.
func between(content, begin, end string) (before, region, after string, ok bool) {
	i, j := strings.Index(content, begin), strings.Index(content, end)
	if i < 0 || j < i+len(begin) {
		return "", "", "", false
	}
	i += len(begin)
	return content[:i], content[i:j], content[j:], true
}

// tableColumns is where a generated table keeps the cells people edit.
type tableColumns struct {
	status, verified, reviewed, width int
	names                             []string // columns the generator does not know, kept as they are
	at                                []int
}

func readColumns(cells []string) (c tableColumns, ok bool) {
	found := map[string]int{}
	c.width = len(cells)
	for i, cell := range cells {
		name := strings.TrimSpace(cell)
		key := strings.ToLower(name)
		if _, dup := found[key]; !dup && name != "" && !in(key, "#", "brief", "wave", "effort", "status", "verified", "reviewed", "gate") {
			c.names, c.at = append(c.names, name), append(c.at, i)
		}
		found[key] = i
	}
	for _, need := range []string{"brief", "status", "verified", "reviewed"} {
		if _, ok := found[need]; !ok {
			return c, false
		}
	}
	c.status, c.verified, c.reviewed = found["status"], found["verified"], found["reviewed"]
	return c, true
}

// renderTable is a stream's brief table from the briefs' own fields and the hand-kept cells of the current region.
// extra are briefs not on disk yet.
func (v *View) renderTable(s *Stream, region string, extra ...Card) string {
	type kept struct {
		cells []string
		tableColumns
	}
	rows := map[string]kept{}
	cols := tableColumns{status: 4, verified: 5, reviewed: 6, width: 7}
	for line := range strings.SplitSeq(region, "\n") {
		if !isTableRow(line) {
			continue
		}
		cells := splitRow(line)
		if head, ok := readColumns(cells); ok {
			cols = head
			continue
		}
		if len(cells) < cols.width {
			continue
		}
		if num := strings.TrimSpace(cells[0]); num != "" && num != "#" && !strings.HasPrefix(num, "---") {
			rows[num] = kept{cells, cols}
		}
	}
	head, rule := "| # | Brief | Wave | Effort | Status | Verified | Reviewed |", "|---|-------|------|--------|--------|----------|----------|"
	for _, name := range cols.names {
		head += " " + name + " |"
		rule += strings.Repeat("-", len([]rune(name))+2) + "|"
	}
	var b strings.Builder
	b.WriteString(head + "\n" + rule)
	seen := map[string]bool{}
	var cards []Card
	for c := range v.cards([]*Stream{s}) {
		if c.File.Brief != "" && c.Num != "" && !seen[c.Num] {
			seen[c.Num] = true
			cards = append(cards, c)
		}
	}
	cards = append(cards, extra...)
	slices.SortStableFunc(cards, func(a, b Card) int { return strings.Compare(a.Num, b.Num) })
	for _, c := range cards {
		k, had := rows[c.Num]
		cell := func(at int, otherwise string) string {
			if had && at < len(k.cells) {
				if text := strings.TrimSpace(k.cells[at]); text != "" {
					return text
				}
			}
			return otherwise
		}
		title := escapePipes(c.File.Title)
		fmt.Fprintf(&b, "\n| %s | [%s](%s) | %d | %s | %s | %s | %s |", c.Num, title, filepath.Base(c.File.Path), c.File.Wave, c.File.Effort,
			cell(k.status, "todo"), cell(k.verified, emptyCell), cell(k.reviewed, emptyCell))
		for i := range cols.names {
			at := len(k.cells)
			if i < len(k.at) {
				at = k.at[i]
			}
			b.WriteString(" " + cell(at, emptyCell) + " |")
		}
	}
	return b.String()
}

func readmeTables(v *View) (r report) {
	for _, s := range v.checked {
		if s.Board != "generated" {
			continue
		}
		path := s.Dir + "/README.md"
		raw, err := v.read(path)
		if err != nil {
			r.prob("%s: board: generated but the README could not be read: %v", path, err)
			continue
		}
		_, region, _, ok := between(string(raw), tableBegin, tableEnd)
		if !ok {
			r.prob("%s README: board: generated but no %s / %s markers around the Briefs table — add the markers or drop board: generated", s.Name, tableBegin, tableEnd)
			continue
		}
		want := v.renderTable(s, region)
		if strings.TrimSpace(region) == strings.TrimSpace(want) {
			continue
		}
		have := map[string]bool{}
		for line := range strings.SplitSeq(region, "\n") {
			have[strings.TrimSpace(line)] = true
		}
		before := len(r.P)
		for _, line := range strings.Split(want, "\n") {
			cells := splitRow(line)
			if num := strings.TrimSpace(cells[0]); len(cells) >= 7 && num != "" && num != "#" && !have[line] {
				r.prob("%s README: hand edit to a generated table — row %s authoring cells (title/wave/effort) differ from the brief frontmatter; regenerate with `statusgen regen --readmes`", s.Name, num)
			}
		}
		if len(r.P) == before {
			r.prob("%s README: hand edit to a generated table — the marker-wrapped Briefs region differs from a fresh render of the brief frontmatter; regenerate with `statusgen regen --readmes`", s.Name)
		}
	}
	return r
}

// milestoneRegion finds a README's milestone table: whether either marker is there, and whether it is well formed.
func milestoneRegion(text string) (before, region, after string, present, ok bool) {
	begin, end := strings.Index(text, mileBegin), strings.Index(text, mileEnd)
	present = begin >= 0 || end >= 0
	if begin < 0 || strings.Count(text, mileBegin) != 1 || strings.Count(text, mileEnd) != 1 || overlapsTable(text, begin, end+len(mileEnd)) {
		return "", "", "", present, false
	}
	before, region, after, ok = between(text, mileBegin, mileEnd)
	return before, region, after, present, ok
}

// milestoneRegions finds milestone tables that are not what the plan says.
func milestoneRegions(v *View) (r report) {
	for _, s := range v.checked {
		raw, err := v.read(s.Dir + "/README.md")
		if err != nil {
			continue
		}
		_, region, _, present, ok := milestoneRegion(string(raw))
		if present && !ok {
			r.prob("%s README: malformed milestone region — need exactly one %s then one %s, outside the Briefs region", s.Name, mileBegin, mileEnd)
		} else if present && s.plan == nil {
			r.prob("%s README: milestone region on a stream that has not opted in to milestone-v1 — remove the markers; a legacy or outline stream gets no milestones", s.Name)
		} else if present && strings.TrimSpace(region) != strings.TrimSpace(s.plan.region()) {
			r.prob("%s README: hand edit to a generated milestone region — it differs from a fresh render of milestones/; regenerate with `statusgen regen --readmes`", s.Name)
		}
	}
	return r
}

// overlapsTable is whether a span touches a marker of the brief table or starts inside that table.
func overlapsTable(text string, start, end int) bool {
	for _, mark := range []string{tableBegin, tableEnd} {
		for at := 0; ; at += len(mark) {
			i := strings.Index(text[at:], mark)
			if i < 0 {
				break
			}
			if at += i; at < end && at+len(mark) > start {
				return true
			}
		}
	}
	from := strings.Index(text, tableBegin)
	return from >= 0 && start > from && start < from+strings.Index(text[from:], tableEnd)
}

var (
	flagDeclRe   = regexp.MustCompile(`\bflag\.(?:Bool|String|Int|Int64|Uint|Uint64|Float64|Duration)\(\s*"([^"]+)"|\bflag\.Var\([^,]+,\s*"([^"]+)"`)
	usedFlagRe   = regexp.MustCompile(`--[A-Za-z0-9-]+`)
	flagSource   = "statusgen/main.go"
	flagUserDirs = []string{".github/workflows", "plugins/assay/skills", "plugins/assay/scripts", "Makefile", "tools/desk/cmd"}
)

func declaredFlags(src []byte) map[string]bool {
	names := map[string]bool{}
	for _, m := range flagDeclRe.FindAllSubmatch(src, -1) {
		names[string(m[1])+string(m[2])] = true
	}
	return names
}

// darkFlags finds flags of the old program that nothing in the repository passes and that are over a month old.
func darkFlags(v *View) (r report) {
	if !exists(v.path(flagSource)) {
		return r
	}
	src, err := v.read(v.path(flagSource))
	if err != nil {
		r.note("[dark-instrument] could-not-check the statusgen instrument audit: %v", fmt.Errorf("cannot read the flag source %s: %w", v.path(flagSource), err))
		return r
	}
	names := declaredFlags(src)
	for _, dir := range flagUserDirs {
		_ = filepath.WalkDir(v.path(dir), func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			if text, err := v.read(p); err == nil {
				for _, used := range usedFlagRe.FindAll(text, -1) {
					for i := range used {
						if name, ok := strings.CutPrefix(string(used[i:]), "--"); ok {
							delete(names, name)
						}
					}
				}
			}
			return nil
		})
	}
	if len(names) == 0 {
		return r
	}
	declared := v.firstDeclared(slices.Sorted(maps.Keys(names)))
	for _, name := range slices.Sorted(maps.Keys(declared)) {
		if days := int(v.now.Sub(declared[name]).Hours() / 24); days > 30 {
			r.note("[dark-instrument] statusgen flag --%s is DARK: 0 consumers across the audited roots and declared %dd ago — retirement candidate (run `statusgen --root . --instrument-audit`); nothing is retired by the tool", name, days)
		}
	}
	return r
}

// firstDeclared is when each quoted name's count in the flag source first changed.
func (v *View) firstDeclared(names []string) map[string]time.Time {
	const mark = "\x00commit "
	out := map[string]time.Time{}
	oneByOne := func() map[string]time.Time { // slower, but git itself counts through renames, merges and binary patches
		clear(out)
		for _, n := range names {
			log, _ := v.git.run("log", "-S", `"`+n+`"`, "--format=%ct", "--", flagSource)
			if at := strings.Fields(log); len(at) > 0 {
				if unix, err := strconv.ParseInt(at[len(at)-1], 10, 64); err == nil {
					out[n] = time.Unix(unix, 0)
				}
			}
		}
		return out
	}
	log, err := v.git.run("log", "-p", "--no-color", "--no-ext-diff", "--format=%x00commit %ct", "--", flagSource)
	if err != nil {
		return out
	}
	for _, patch := range strings.Split(log, mark)[1:] {
		head, body, _ := strings.Cut(patch, "\n")
		unix, err := strconv.ParseInt(strings.TrimSpace(head), 10, 64)
		if err != nil {
			return oneByOne()
		}
		net := map[string]int{}
		inHunk := false
		for line := range strings.SplitSeq(body, "\n") {
			sign := 0
			switch {
			case strings.HasPrefix(line, "diff --git "):
				inHunk = false
			case strings.HasPrefix(line, "@@ "):
				inHunk = true
			case !inHunk && (strings.HasPrefix(line, "rename from ") || strings.HasPrefix(line, "copy from ") || strings.HasPrefix(line, "Binary ")),
				strings.HasPrefix(line, "diff --c"):
				return oneByOne()
			case inHunk && strings.HasPrefix(line, "+"):
				sign = 1
			case inHunk && strings.HasPrefix(line, "-"):
				sign = -1
			}
			if sign != 0 && strings.Contains(line, `"`) {
				for _, n := range names {
					net[n] += sign * strings.Count(line[1:], `"`+n+`"`)
				}
			}
		}
		for n, change := range net {
			if change != 0 {
				out[n] = time.Unix(unix, 0)
			}
		}
	}
	return out
}

// witnessInputs holds the rows of a brief that bounds what its witnesses may read.
func witnessInputs(v *View) (r report) {
	for c := range v.cards(v.checked) {
		if c.Num == "" {
			continue
		}
		declared, found, problem := declaredInputs(briefdoc.Section(c.File.Body, "Context", true))
		if problem != "" {
			r.prob("%s: %s — inputs-undeclared", c.id(), problem)
		}
		if !found {
			continue
		}
		for _, row := range verifyRowsOf(c.File) {
			for _, p := range undeclared(declared, row, func(p string) (file, dir bool) {
				fi, err := os.Stat(v.path(p))
				return err == nil && !fi.IsDir(), err == nil && fi.IsDir()
			}) {
				r.prob("%s: Verify row %s names %s, which lies outside the declared `inputs:` — a witness for it would not bind that path (witness-input-undeclared); add it to `inputs:` or drop the field", c.id(), row.ID, p)
			}
		}
	}
	return r.sorted()
}

func sameTag(v *View) (r report) {
	raw, err := v.read(v.path(".assay-versions"))
	if err != nil {
		return r
	}
	tags := map[string][]string{}
	for line := range strings.SplitSeq(string(raw), "\n") {
		pin, comment, _ := strings.Cut(line, "#")
		if f := strings.Fields(pin); len(f) >= 2 && f[0] != "assay" && !strings.Contains(comment, "same-tag: exempt") {
			tags[f[1]] = append(tags[f[1]], f[0])
		}
	}
	if len(tags) < 2 {
		return r
	}
	var parts []string
	for tag, artifacts := range tags {
		parts = append(parts, fmt.Sprintf("%s (%s)", tag, strings.Join(artifacts, ", ")))
	}
	slices.Sort(parts)
	r.prob(".assay-versions: artifact tags differ across pinned artifacts — %s. statusgen and desk-tools read one tree and must be pinned to the SAME tag (one tag, one tree; see the derived-board bundle-versioning rule)", strings.Join(parts, "; "))
	return r
}

// boardIgnored finds rules that would stop the scheduled job from staging what it regenerates.
func boardIgnored(v *View) (r report) {
	if v.hasNoGitDir() {
		return r
	}
	hits, err := ignoredBoard(v.root)
	if err != nil {
		r.note("could-not-check: whether .gitignore stops the regen job staging STATUS.md and docs/streams (%v) — not a pass", err)
	}
	for _, h := range hits {
		r.prob("%s", h+" — the scaffolded regen job stages it on every push to main, and git refuses an ignored path (statusgen never force-adds over your ignore rules)")
	}
	return r
}

var errNoWorkTree = errors.New("not a git work tree")

// ignoredBoard says why git would refuse to stage a board path, for each it would.
func ignoredBoard(root string) (hits []string, err error) {
	for _, p := range []string{"STATUS.md", "docs/streams"} {
		err := exec.Command("git", "-C", root, "add", "--dry-run", "--ignore-missing", "--", p).Run()
		var exit *exec.ExitError
		switch {
		case err == nil:
			continue
		case !errors.As(err, &exit):
			return nil, err
		case exit.ExitCode() == 128:
			return nil, errNoWorkTree
		case exit.ExitCode() != 1:
			return nil, fmt.Errorf("git add --dry-run -- %s exited %d", p, exit.ExitCode())
		}
		out, _ := exec.Command("git", "-C", root, "check-ignore", "-v", "--no-index", "--", p).Output()
		first, _, _ := strings.Cut(string(out), "\n")
		rule, _, _ := strings.Cut(first, "\t")
		text := fmt.Sprintf("%s is ignored by %s; add \"!%s\" to .gitignore", p, rule, p)
		if rule == "" {
			text = fmt.Sprintf(`%s cannot be staged: git add refuses it, but git check-ignore names no rule; run "git add --dry-run -- %s" to see why`, p, p)
		} else if strings.Contains(p, "/") {
			text += ", or narrow that rule if it ignores a parent directory (git cannot re-include a path under an ignored directory)"
		}
		hits = append(hits, text)
	}
	return hits, nil
}

func freshness(v *View) (r report) {
	for c := range v.cards(v.checked) {
		bf := c.File
		day := bf.Authored[:min(len(bf.Authored), 10)]
		when, ok := isoDate(day)
		if !strings.Contains(c.Name, "hardening") || !ok || !when.After(time.Date(2026, 7, 11, 0, 0, 0, 0, time.UTC)) ||
			slices.ContainsFunc(bf.Sources, func(s string) bool { return strings.HasPrefix(s, "freshness-checked") }) {
			continue
		}
		r.note("%s: brief %s in hardening stream %s, authored %s, lacks a freshness-checked token in sources — add `freshness-checked YYYY-MM-DD @ <short-sha>` per the author-brief skill", bf.Path, bf.Brief, c.Name, day)
	}
	return r.sorted()
}

const briefRulesDoc = "docs/brief-rules.md"

var numberedRuleRe = regexp.MustCompile(`(?m)^(\d+)\.[ \t]+\*\*(.*)$`)

func ruleNumbers(v *View) (r report) {
	raw, err := v.read(v.path(briefRulesDoc))
	if err != nil {
		if !os.IsNotExist(err) {
			r.note("could-not-check: the rule-number space in %s could not be read — %v. No conclusion about numbering collisions is drawn from this run.", briefRulesDoc, err)
		}
		return r
	}
	for _, clash := range numberClashes(string(raw)) {
		r.note("%s", clash)
	}
	if n := len(r.N); n > 0 {
		r.note("the %d numbering collision(s) above are read from the WORKING TREE, which on a branch contains only that branch's rules — this reading cannot see a collision with a parallel branch before it merges. `statusgen mergecheck` runs the same detector against the trial-merged tree, which can.", n)
	}
	return r
}

// numberClashes are the rule numbers a copy of the brief rules gives to more than one rule.
func numberClashes(rules string) (out []string) {
	content := blankFences(rules)
	where := map[int][]string{}
	for _, m := range numberedRuleRe.FindAllStringSubmatchIndex(content, -1) {
		n, err := strconv.Atoi(content[m[2]:m[3]])
		if err != nil {
			continue
		}
		title := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(content[m[4]:m[5]]), "**"))
		if len(title) > 72 {
			title = title[:72] + "…"
		}
		where[n] = append(where[n], fmt.Sprintf("L%d %q", 1+strings.Count(content[:m[0]], "\n"), title))
	}
	for _, n := range slices.Sorted(maps.Keys(where)) {
		if at := where[n]; len(at) > 1 {
			out = append(out, fmt.Sprintf(`rule number %d is allocated %d times in %s — %s. A citation of "brief-rule %d" is ambiguous and cannot be resolved. The numbering is append-only because other files cite by number: give the later allocation the next number above the current maximum and update anything citing it.`, n, len(at), briefRulesDoc, strings.Join(at, " and "), n))
		}
	}
	return out
}

// adopterDocs are the pages that tell people how to get the tools.
var adopterDocs = []string{"README.md", "docs/adopting-assay.md", "docs/distribution.md", "statusgen/README.md", "tools/README.md", "tools/desk/README.md"}

// staleChannel is a way of getting a tool that is no longer offered, and how a page teaching it reads.
type staleChannel struct {
	id, channel string
	re          *regexp.Regexp
}

const pinSpec = "docs/distribution.md, section: The .assay-versions pin file"

var (
	channelWhy = map[string]string{
		"A": "channel A (vendor the tool's source into the consumer repo) — " + "a vendored copy is an unpinned fork and forks rot silently — the live instance is a statusgen fork frozen at its landing commit, with no pin and no newer flags, still gating another repo's PRs. A `go run` against a vendored path is this channel wearing a command",
		"C": "channel C (published Go module — `go run`/`go install`/`go get` the module path at a version) — " + "rebuilds from source per run, so it verifies no artifact by hash and nothing is reproducible",
	}
	staleChannels = func() []staleChannel {
		out := []staleChannel{{"vendored-go-run", "A", regexp.MustCompile(`go run \./tools/statusgen`)}}
		for _, t := range [][2]string{{"", "statusgen"}, {"qualgen-", "qualgen"}} {
			out = append(out,
				staleChannel{t[0] + "go-install", "C", regexp.MustCompile(`go (?:install|get|run) [A-Za-z0-9_-]+\.[A-Za-z0-9_.-]+/[^\s]*` + t[1])},
				staleChannel{t[0] + "vendor-copy-command", "A", regexp.MustCompile(`cp -R[^\n]*` + t[1])},
				staleChannel{t[0] + "vendor-copy-prose", "A", regexp.MustCompile("(?i)copy `?" + t[1] + "/`? into")})
		}
		return out
	}()
	retiredRe = regexp.MustCompile(`(?i)\bretired\b|\bnot sanctioned\b|\bnon-sanctioned\b|\bdo not vendor\b|\bdon't vendor\b`)
)

// acceptedDrift is one entry of the register of channel uses already decided on.
type acceptedDrift struct {
	ID       string `yaml:"id"`
	Scope    string `yaml:"scope"`
	Where    string `yaml:"where"`
	Channel  string `yaml:"channel"`
	Why      string `yaml:"why"`
	Tracking string `yaml:"tracking"`
	ReviewBy string `yaml:"review-by"`
}

func channels(v *View) (r report) {
	var clean, absent, found int
	var blind [][2]string
	cannot := func(rel, format string, a ...any) { blind = append(blind, [2]string{rel, fmt.Sprintf(format, a...)}) }
	for _, rel := range adopterDocs {
		st, err := os.Stat(v.path(rel))
		switch {
		case os.IsNotExist(err):
			absent++
			continue
		case err != nil:
			cannot(rel, "stat failed: %v", err)
			continue
		case st.IsDir():
			cannot(rel, "is a directory, not a readable document")
			continue
		}
		raw, err := v.read(v.path(rel))
		if err != nil {
			cannot(rel, "open failed: %v", err)
			continue
		}
		before := found
		lines := bufio.NewScanner(bytes.NewReader(raw))
		lines.Buffer(nil, 4<<20)
		for n := 1; lines.Scan(); n++ {
			for _, c := range staleChannels {
				if c.re.MatchString(lines.Text()) && !retiredRe.MatchString(lines.Text()) {
					found++
					r.note("channel-conformance: %s:%d teaches a non-sanctioned channel [%s]: %s. Sanctioned today: %s. Declared source: statusgen/channels.go; pin spec: %s", rel, n, c.id, channelWhy[c.channel], "D, E", pinSpec)
				}
			}
		}
		if err := lines.Err(); err != nil {
			cannot(rel, "read failed after %d line(s): %v", found-before, err)
		} else if found == before {
			clean++
		}
	}
	accepted := v.acceptedDrift(cannot)
	for _, b := range blind {
		r.note("channel-conformance COULD-NOT-CHECK: %s — %s. This path was NOT judged clean; the sweep's coverage is %d of %d in-scope surface(s)", b[0], b[1], clean+found, len(adopterDocs)-absent)
	}
	for _, a := range accepted {
		review := a.ReviewBy
		if strings.TrimSpace(review) == "" {
			review = emptyCell
		}
		r.note("channel-conformance KNOWN-ACCEPTED [%s]: %s (%s) sits on channel %s — %s. Tracking: %s; review-by: %s. Recorded as an already-taken decision, not a new finding", a.ID, a.Where, a.Scope, a.Channel, strings.TrimRight(strings.TrimSpace(a.Why), "."), a.Tracking, review)
	}
	r.note("channel-conformance summary: %d clean, %d off-channel instruction(s), %d could-not-check, %d absent, %d known-accepted, out of a DECLARED scope of %d adopter-facing surface(s) [%s]. Scope is bounded and this is the bound: brief files, triage records and research notes under docs/streams/ and docs/triage/ are NOT scanned — they quote the retired channels verbatim as the defect they describe", clean, found, len(blind), absent, len(accepted), len(adopterDocs), strings.Join(adopterDocs, ", "))
	return r
}

func (v *View) acceptedDrift(cannot func(rel, format string, a ...any)) (out []acceptedDrift) {
	rel := strings.TrimSpace(os.Getenv("ASSAY_CHANNEL_DRIFT_TARGET"))
	if rel == "" {
		return nil
	}
	raw, err := v.read(v.path(rel))
	var file struct {
		Accepted []acceptedDrift `yaml:"accepted"`
	}
	if os.IsNotExist(err) {
		return nil
	} else if err != nil {
		cannot(rel, "accepted-drift register unreadable: %v — no entry was treated as accepted", err)
		return nil
	} else if err := yaml.Unmarshal(raw, &file); err != nil {
		cannot(rel, "accepted-drift register does not parse: %v — no entry was treated as accepted", err)
		return nil
	}
	for i, a := range file.Accepted {
		var missing []string
		for _, f := range [][2]string{{"id", a.ID}, {"why", a.Why}, {"tracking", a.Tracking}, {"where", a.Where}} {
			if strings.TrimSpace(f[1]) == "" {
				missing = append(missing, f[0])
			}
		}
		if len(missing) == 0 {
			out = append(out, a)
			continue
		}
		label := a.ID
		if label == "" {
			label = fmt.Sprintf("entry #%d", i+1)
		}
		cannot(rel, "accepted-drift entry %s is missing %s — recorded but not auditable, so it is NOT counted as an accepted exception", label, strings.Join(missing, "+"))
	}
	return out
}
