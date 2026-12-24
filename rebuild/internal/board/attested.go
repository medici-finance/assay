package board

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
)

// A row a human gate's Evidence once refused is settled when it ran again and passed in an attested container run that
// the verifier's own pinned account committed. Several runs may share the rows; each must have seen the same Verify table.

var attestedRe = regexp.MustCompile(`^Verification-Attestation: (\S+)#([0-9]+) run=(\S+) source=(\S+) brief=(\S+) model=(\S+) tier=(\S+)$`)

const attestationLead = "Verification-Attestation:"

// attestedRun is a runner's table with the attestation that closes it; the lines count from 0 in the Evidence.
type attestedRun struct {
	head, trailer            int
	repo, issue, run, source string
}

// attestedRow is a Verify row whose latest run is an attested one.
type attestedRow struct {
	id   string
	line int
	attestedRun
}

// heldUnanswered is whether a passed brief's Evidence still records a refused row nobody has answered.
func (v *View) heldUnanswered(bf *BriefFile, evidence string) bool {
	if len(v.refusals(evidence, false)) == 0 {
		return false
	}
	_, settled := v.settledRows(bf)
	return !settled
}

// settledRows are the attested runs that settle every refusal in a brief's Evidence.
func (v *View) settledRows(bf *BriefFile) (rows []attestedRow, ok bool) {
	if !strings.Contains(bf.Evidence, "\n"+attestationLead) {
		return nil, false
	}
	type result struct {
		rows []attestedRow
		ok   bool
	}
	r := once(v, "settled rows "+bf.Path+"\x00"+bf.Evidence, func() (r result) {
		if holds := v.refusals(bf.Evidence, false); len(holds) > 0 {
			r.rows, r.ok = v.settle(bf, holds)
		}
		return r
	})
	return r.rows, r.ok
}

func (v *View) settle(bf *BriefFile, holds []refusal) (_ []attestedRow, ok bool) {
	stripped, start, end, err := runSpan(bf.Evidence, true)
	spans, mapped := strippedSpans(bf.Evidence)
	count, set := os.LookupEnv("GIT_CONFIG_COUNT")
	injected := set && count != "" && alteredGit() != "" || os.Getenv("GIT_CONFIG_PARAMETERS") != "" || os.Getenv("GIT_CONFIG") != ""
	repo := repoOn(v.git.line("remote", "get-url", "origin"), "github.com")
	a, why := v.cfg.actors()
	if err != nil || !mapped || len(spans) != len(stripped) || injected || alteredGit() != "" || repo == "" || why != "" || a.gitlab || a.id == 0 ||
		!v.git.complete() {
		return nil, false
	}
	rel := v.rel(bf.Path)
	rows, last := attestedRows(bf, rel, repo)
	if rows == nil {
		return nil, false
	}
	sources, scope := map[string]string{}, v.heldScope(bf.Evidence, false)
	for _, r := range rows {
		sources[keyOf(r.id)] = r.source
	}
	for _, h := range holds {
		if h.line == 0 || sources[scope.lines[h.line-1].key] == "" || last[scope.lines[h.line-1].key] <= h.line-1 {
			return nil, false
		}
	}
	head := v.git.line("rev-parse", "HEAD")
	now, err := v.git.show("HEAD", "./"+rel)
	if err != nil {
		return nil, false
	}
	disk, err := os.ReadFile(bf.Path)
	if verify, evidence := sectionsOf(string(now)); err != nil || string(disk) != string(now) || verify != bf.Verify || evidence != bf.Evidence {
		return nil, false
	}
	top, _, found := evidenceLines(string(now))
	if _, err := v.history("cat-file", "-e", "HEAD:"+rel); !found || err != nil || !v.runsInOrder(rows, a, bf, rel, head, top) {
		return nil, false
	}
	lines := strings.Split(bf.Evidence, "\n")
	for _, h := range holds {
		if !v.ranBefore(lines, h.line-1, sources[scope.lines[h.line-1].key]) {
			return nil, false
		}
	}
	return rows, v.vouchedRows(rows, a, bf, stripped, spans, start, end)
}

// attestedRows finds each Verify row's latest run in the Evidence, and is nil unless all of them are attested passes.
func attestedRows(bf *BriefFile, rel, repo string) (rows []attestedRow, last map[string]int) {
	verify := compileRows(bf.Verify)
	if len(verify) == 0 || anchored(bf.Evidence) || openComment(bf.Verify, bf.Evidence) != "" ||
		len((acceptancePlan{Verify: bf.Verify, Evidence: bf.Evidence}).open()) > 0 {
		return nil, nil
	}
	lines := strings.Split(bf.Evidence, "\n")
	live := liveLines(lines)
	rule := func(l string) bool { return strings.Trim(strings.TrimSpace(l), "|-: ") == "" }
	header := func(l string) bool { return runnerHead(strings.TrimSpace(l)) }
	runs := map[int]attestedRun{}
	for i, line := range lines {
		if !live[i] || !header(line) || i+2 >= len(lines) || !rule(lines[i+1]) {
			continue
		}
		seen, sound, j := map[string]bool{}, true, i+2
		for ; j < len(lines) && strings.HasPrefix(lines[j], "|"); j++ {
			w := (EvidenceRow{Text: lines[j]}).witness()
			if !live[j] || w == nil || seen[strings.TrimSpace(w.cells[0])] {
				sound = false
				continue
			}
			seen[strings.TrimSpace(w.cells[0])] = true
		}
		if !sound || j == len(lines) || !live[j] || j+1 < len(lines) && strings.HasPrefix(lines[j+1], attestationLead) {
			continue
		}
		m := attestedRe.FindStringSubmatch(lines[j])
		if m == nil || m[1] != repo || m[5] != rel || !objectIDRe.MatchString(m[4]) {
			continue
		}
		for k := i + 2; k < j; k++ {
			runs[k] = attestedRun{i, j, m[1], m[2], m[3], m[4]}
		}
	}
	last = map[string]int{}
	inTable := false
	for i, line := range lines {
		switch {
		case !live[i] || !strings.HasPrefix(line, "|"):
			inTable = false
		case header(line):
			inTable = true
		case rule(line):
		case inTable || (EvidenceRow{Text: line}).witness() != nil:
			if cells := briefdoc.SplitRowEscaped(line); len(cells) > 0 {
				last[keyOf(cells[0])] = i
			}
		}
	}
	seen := map[string]bool{}
	for _, r := range verify {
		key := keyOf(r.ID)
		i, there := last[key]
		run, attested := runs[i]
		if seen[key] || !there || !attested {
			return nil, nil
		}
		seen[key] = true
		w, want := (EvidenceRow{Text: lines[i]}).witness(), readExpect(r.Expect)
		tree := w.tree()
		if !commitPrefixRe.MatchString(tree) || !strings.HasPrefix(run.source, tree) || w.command != oneSpaced(r.Command) {
			return nil, nil
		}
		switch {
		case w.verdict == "pass" && !want.invalid && !want.undecided() && strings.TrimSpace(w.cells[2]) == fmt.Sprintf("pass exit=%d", want.owed()):
		case w.verdict == "fail" && w.cleanOnForge(r):
		default:
			return nil, nil
		}
		rows = append(rows, attestedRow{r.ID, i, run})
	}
	return rows, last
}

// runsInOrder is whether there are at least two runs, each later than the one above it, on the present Verify table, and
// written by the verifier alone.
func (v *View) runsInOrder(rows []attestedRow, a actors, bf *BriefFile, rel, head string, top int) bool {
	runs := map[int]attestedRun{}
	for _, r := range rows {
		runs[r.head] = r.attestedRun
	}
	seen, before := map[string]bool{}, ""
	for _, at := range slices.Sorted(maps.Keys(runs)) {
		run := runs[at]
		if seen[run.run] || !v.byVerifier(a, rel, top+run.head+2, top+run.trailer) {
			return false
		}
		seen[run.run] = true
		if !v.isAncestor(run.source, head) || before != "" && !v.isAncestor(before, run.source) {
			return false
		}
		before = run.source
		then, err := v.git.show(run.source, "./"+rel)
		if err != nil {
			return false
		}
		if verify, _ := sectionsOf(string(then)); verify != bf.Verify {
			return false
		}
	}
	return len(runs) > 1
}

// byVerifier is whether the verifier's pinned account, not another accepted one, committed every line.
func (v *View) byVerifier(a actors, rel string, first, last int) bool {
	lines, err := v.blame(rel, first, last)
	return err == nil && len(lines) == last-first+1 && !slices.ContainsFunc(lines, func(l blamedLine) bool {
		by, err := v.rawAuthor(l.commit)
		kind, _ := a.judge(by)
		m := githubNoreplyRe.FindStringSubmatch(strings.TrimSpace(by.email))
		return err != nil || kind != actorAccepted || m == nil || strings.TrimLeft(m[1], "0") != fmt.Sprint(a.id)
	})
}

// ranBefore is whether the refused row is part of a sound run on a commit the later run's source contains.
func (v *View) ranBefore(lines []string, at int, source string) bool {
	from, to := at, at+1
	for from > 0 && isTableRow(lines[from-1]) {
		from--
	}
	for to < len(lines) && isTableRow(lines[to]) {
		to++
	}
	p, err := v.readRun(lines[from:to])
	if err != nil || !slices.Contains(p.rows, at-from) {
		return false
	}
	m := runnerCellRe.FindStringSubmatch(p.cell)
	if m == nil || readRunnerCell(m).tree != "" || !commitPrefixRe.MatchString(p.sha) && !objectIDRe.MatchString(p.sha) {
		return false
	}
	commit := v.git.line("rev-parse", "--verify", "--quiet", p.sha+"^{commit}")
	return commit != "" && v.isAncestor(commit, source)
}

// vouchedRows holds the rows, their attestations and the verdict to the same proof of authorship as a plain PASS.
func (v *View) vouchedRows(rows []attestedRow, a actors, bf *BriefFile, stripped []string, spans [][2]int, start, end int) bool {
	marked := map[int]bool{}
	for _, r := range rows {
		marked[r.line], marked[r.trailer] = true, true
	}
	lines := strings.Split(bf.Evidence, "\n")
	var marks []int
	for i, span := range spans {
		if !marked[span[0]] {
			continue
		}
		if span[0] != span[1] || stripped[i] != lines[span[0]] {
			return false
		}
		marks = append(marks, i)
		if w := (EvidenceRow{Text: stripped[i]}).witness(); w != nil {
			m := runnerCellRe.FindStringSubmatch(strings.TrimSpace(w.cells[5]))
			if m == nil || strings.TrimSuffix(m[1], "[bot]") != strings.TrimSuffix(a.login, "[bot]") {
				return false
			}
		}
	}
	if len(marks) != len(marked) || marks[len(marks)-1] < start || marks[len(marks)-1] >= end {
		return false
	}
	h := &tableHistory{v: v, bf: bf, rel: filepath.ToSlash(v.rel(bf.Path))}
	return h.vouched(passRun{marks: append(marks, end), start: marks[0]}) == nil
}

func settledSummary(rows []attestedRow) string {
	if len(rows) == 0 {
		return ""
	}
	out := "\n### Execution witnesses by row\n\n"
	for _, r := range rows {
		out += fmt.Sprintf("- Row %s — %s#%s at `%s`\n", r.id, r.repo, r.issue, r.source)
	}
	return out
}
