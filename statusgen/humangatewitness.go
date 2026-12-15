package main

import (
	"bytes"
	"fmt"
	"github.com/medici-finance/assay/statusgen/briefdoc"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// humanGateRun names a real witness table and the admission recorded directly
// after it. Table boundaries are independent of the surrounding prose headings.
type humanGateRun struct {
	header, trailer int
	att             containerAttestation
}

type humanGateRow struct {
	id   string
	line int
	run  humanGateRun
}

// humanGateRows selects the newest occurrence of each row, even when the
// newest witness is malformed or has lost its attestation. It cannot silently
// fall back to an older success. Other Evidence layouts retain the ordinary
// hold scan's refusal.
func humanGateRows(verify, evidence, rel, repo string, holds []heldRefusalSignal) ([]humanGateRow, bool) {
	rows := briefVerifyRows(verify)
	if len(rows) == 0 || len(holds) == 0 || hasProtectedTableMarker(evidence) {
		return nil, false
	}
	lines := strings.Split(evidence, "\n")
	live := heldRender(lines)
	scope := heldScanScope(evidence, false)
	// The closure audit's one witness entry point: an unterminated comment
	// opener that could hide a row on the rendered page refuses.
	if findings, refusal := closureWitnesses(verify, evidence); refusal != "" || checkExitCode(findings) != verifyrunExitPass {
		return nil, false
	}
	// Index only literal canonical witness tables followed by their own
	// attestation. A second attestation makes that run ambiguous.
	byLine := map[int]humanGateRun{}
	for i, line := range lines {
		if !live[i] || !isWitnessHeaderLine(line) || i+2 >= len(lines) || !witnessSeparatorLine(lines[i+1]) {
			continue
		}
		j := i + 2
		seen := map[string]bool{}
		valid := true
		for ; j < len(lines) && strings.HasPrefix(lines[j], "|"); j++ {
			cells := witnessCells(lines[j])
			if !live[j] || cells == nil || seen[strings.TrimSpace(cells[0])] {
				valid = false
				continue
			}
			seen[strings.TrimSpace(cells[0])] = true
		}
		if !valid || j == len(lines) || !live[j] || (j+1 < len(lines) && strings.HasPrefix(lines[j+1], "Verification-Attestation:")) {
			continue
		}
		att, ok := parseContainerAttestation(lines[j])
		if !ok || att.version != 1 || att.repo != repo || att.brief != rel {
			continue
		}
		for k := i + 2; k < j; k++ {
			byLine[k] = humanGateRun{i, j, att}
		}
	}
	// Count every newer canonical-table row, including a malformed result.
	// Also count an actual execution witness beneath a noncanonical header.
	last := map[string]int{}
	canonical := false
	for i, line := range lines {
		if !live[i] || !strings.HasPrefix(line, "|") {
			canonical = false
			continue
		}
		if isWitnessHeaderLine(line) {
			canonical = true
			continue
		}
		if witnessSeparatorLine(line) {
			continue
		}
		if canonical || isWitnessRow(line) {
			cells := briefdoc.SplitRowEscaped(line)
			if len(cells) > 0 {
				last[heldRowKey("#", briefdoc.NormalizeRowID(cells[0]))] = i
			}
		}
	}
	var selected []humanGateRow
	seenRows := map[string]bool{}
	for _, row := range rows {
		key := heldRowKey("#", row.ID)
		i, exists := last[key]
		run, admitted := byLine[i]
		if seenRows[key] || !exists || !admitted {
			return nil, false
		}
		seenRows[key] = true
		text := lines[i]
		tree := witnessTreeOf(text)
		if tree == "" || !strings.HasPrefix(run.att.source, tree) || !hexSHARe.MatchString(tree) ||
			normalizeCommandText(witnessCommandOf(text)) != normalizeCommandText(row.Command) {
			return nil, false
		}
		cells := witnessCells(text)
		switch witnessStateOf(text) {
		case statePass:
			spec := parseExpect(row.Expect)
			// An Expect number too large to read (an exit code or a count
			// floor) leaves the row undecided, and a prose-only exit leaves the
			// owed exit unknown: either way exitCode is 0 by default only.
			if spec.invalid || spec.exitUndecided() || strings.TrimSpace(cells[witnessCellResult]) != fmt.Sprintf("pass exit=%d", spec.exitCode) {
				return nil, false
			}
		case stateFail:
			if _, credited, _ := rule51Credit(row, text); !credited {
				return nil, false
			}
		default:
			return nil, false
		}
		selected = append(selected, humanGateRow{row.ID, i, run})
	}
	for _, hold := range holds {
		if hold.line <= 0 || hold.line > len(lines) {
			return nil, false
		}
		key := scope.lines[hold.line-1].key
		if !seenRows[key] || last[key] <= hold.line-1 {
			return nil, false
		}
	}
	return selected, true
}

// resolvedHumanGateRows grants the narrower alternative to a historical keyed
// hold only after every selected source is landed, its acceptance definition
// still agrees, and the native verifier provenance check authenticates the
// selected witnesses, their admission statements, and the latest PASS.
func humanGateHoldDecision(root string, bf *BriefFile) ([]humanGateRow, bool) {
	holds := scanHeldRefusals(bf.Evidence, false)
	if len(holds) == 0 {
		return nil, true
	}
	return resolvedHumanGateRows(root, bf, holds)
}

func resolvedHumanGateRows(root string, bf *BriefFile, holds []heldRefusalSignal) ([]humanGateRow, bool) {
	lines, start, end, err := latestPassSpan(bf.Evidence)
	spans, ok := flipStrippedSpans(bf.Evidence)
	if err != nil || !ok || len(spans) != len(lines) {
		return nil, false
	}
	rel, inside := relWithin(root, bf.Path)
	if !inside {
		return nil, false
	}
	repo, err := attestationTrackingRepo(root)
	if err != nil {
		return nil, false
	}
	selected, ok := humanGateRows(bf.Verify, bf.Evidence, filepath.ToSlash(rel), repo, holds)
	if !ok {
		return nil, false
	}
	// The canonical typed reader, as the acceptance source reads it; a
	// checkout whose ordinary reads need the native profile refuses.
	reader := ordinaryGitCore(root)
	if reader.err != nil || reader.native != "" {
		return nil, false
	}
	head, err := reader.repo.HeadID()
	if err != nil {
		return nil, false
	}
	slashRel := filepath.ToSlash(rel)
	committed, err := reader.repo.FileAt(head, reader.prefix+slashRel)
	if err != nil {
		return nil, false
	}
	raw := []byte(committed)
	working, err := os.ReadFile(bf.Path)
	if err != nil || !bytes.Equal(working, raw) {
		return nil, false
	}
	verify, ev := briefSectionsOf(string(raw))
	if verify != bf.Verify || ev != bf.Evidence {
		return nil, false
	}
	fileStart, _, found := evidenceLineRange(string(raw))
	credit := creditContext{dir: filepath.Dir(bf.Path), base: filepath.Base(bf.Path), rel: rel}
	credit.prov = credit.provenanceSetup()
	if !found || credit.prov.verdict != creditCredited {
		return nil, false
	}
	marked := map[int]bool{}
	runs := map[int]humanGateRun{}
	for _, s := range selected {
		runs[s.run.header] = s.run
		marked[s.line] = true
		marked[s.run.trailer] = true
	}
	var headers []int
	for h := range runs {
		headers = append(headers, h)
	}
	slices.Sort(headers)
	// Two or more distinct admitted runs: this alternative is for rows settled
	// by separate runs. A single later run that settles every row is left to
	// the ordinary latest-run read, so one run here refuses (not an off-by-one).
	if len(headers) < 2 {
		return nil, false
	}
	var previous string
	seenRuns := map[string]bool{}
	for _, h := range headers {
		run := runs[h]
		// Blame from the first witness row through the admission line; the
		// header and separator carry no witness content, so they are not read.
		if seenRuns[run.att.run] || credit.provenanceLines(fileStart+run.header+2, fileStart+run.trailer).verdict != creditCredited {
			return nil, false
		}
		seenRuns[run.att.run] = true
		source := run.att.source
		ancestor, err := gitIsAncestor(root, source, head)
		if err != nil || !ancestor {
			return nil, false
		}
		if previous != "" {
			ordered, err := gitIsAncestor(root, previous, source)
			if err != nil || !ordered {
				return nil, false
			}
		}
		previous = source
		content, err := reader.repo.FileAt(source, reader.prefix+slashRel)
		if err != nil {
			return nil, false
		}
		atVerify, _ := briefSectionsOf(content)
		if atVerify != verify {
			return nil, false
		}
	}
	rawLines := strings.Split(bf.Evidence, "\n")
	scope := heldScanScope(bf.Evidence, false)
	sources := map[string]string{}
	for _, row := range selected {
		sources[heldRowKey("#", row.id)] = row.run.att.source
	}
	// Document position cannot turn an execution on an older or unrelated
	// product revision into the repair for a newer held execution.
	// The held row lies in an earlier run, outside the latest PASS span, so it
	// is read through the shared run reader over its own Date/Runner table:
	// that table's rows must agree on one date and one `<login> @ <sha>`, and
	// the held line must be one of its rows.
	for _, hold := range holds {
		line := hold.line - 1
		from, to := line, line+1
		for from > 0 && strings.HasPrefix(strings.TrimSpace(rawLines[from-1]), "|") {
			from--
		}
		for to < len(rawLines) && strings.HasPrefix(strings.TrimSpace(rawLines[to]), "|") {
			to++
		}
		held, err := flipReadRun(rawLines, from, from, to, nil)
		if err != nil || !slices.Contains(held.Marks[:len(held.Marks)-1], line) {
			return nil, false
		}
		old, ok := readRunnerCell(held.Cell)
		if !ok || old.tree != "" {
			return nil, false
		}
		commit, why := witnessCommit(root, old.sha)
		if why != "" {
			return nil, false
		}
		ordered, err := gitIsAncestor(root, commit, sources[scope.lines[line].key])
		if err != nil || !ordered {
			return nil, false
		}
	}
	var marks []int
	for i, span := range spans {
		if !marked[span[0]] {
			continue
		}
		if span[0] != span[1] || lines[i] != rawLines[span[0]] {
			return nil, false
		}
		marks = append(marks, i)
		if cells := witnessCells(lines[i]); cells != nil {
			login, _, _, err := runnerCellsAgree([]string{strings.TrimSpace(cells[witnessCellRunner])})
			if err != nil || strings.TrimSuffix(login, "[bot]") != strings.TrimSuffix(credit.policy.Verifier.Login, "[bot]") {
				return nil, false
			}
		}
	}
	if len(marks) != len(marked) || marks[len(marks)-1] < start || marks[len(marks)-1] >= end {
		return nil, false
	}
	marks = append(marks, end)
	if err := flipProvenance(bf.Path, bf.Evidence, marks, marks[0]); err != nil {
		return nil, false
	}
	return selected, true
}

func humanGateWitnessSummary(rows []humanGateRow) string {
	var b strings.Builder
	if len(rows) > 0 {
		b.WriteString("\n### Execution witnesses by row\n\n")
		for _, r := range rows {
			fmt.Fprintf(&b, "- Row %s — %s#%s at `%s`\n", r.id, r.run.att.repo, r.run.att.issue, r.run.att.source)
		}
	}
	return b.String()
}
