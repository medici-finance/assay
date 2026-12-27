package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/gitcore"
	"github.com/medici-finance/assay/statusgen/briefdoc"
	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/tools/desk/internal/briefstore"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/verifycmd"
)

// brief.go — load a brief, read its OWN risk declaration, and parse its `## Verify` table
// into rows. The risk read reuses the audited deskkit.RiskFromBriefContent (the same
// frontmatter predicate the ready-flip risk gate uses), so the verb's risk refusal cannot
// drift from the rest of the fleet's notion of "risk-bearing".

// verifyRow is one parsed `## Verify` row: its number, Class, Command and Expect cells.
// Columns are located by header NAME, never position, mirroring the runner's parser
// (cmd/verifyloop/verifyrows.go) and the statusgen table reader.
//
// Command is the command the probe runs: lifted by verifycmd.Lift, then with its GFM-escaped
// pipes (`\|`) un-escaped. Expect is the cell for display and rewrite (one wrapping code span
// unwrapped); ExpectCell is the raw cell the Expect judge reads, as statusgen reads it (#1953).
type verifyRow struct {
	Num        int
	Class      string
	Command    string
	Expect     string
	ExpectCell string
	// Refused is verifycmd.Refused of the raw cell: why the row's command must not
	// run (a shell comment, a no-op, a prose mention, a blank lift), or "".
	// gatherRowFacts never probes such a row, neither as rename proof nor as
	// behaviour (#2684, #3147).
	Refused string
	// BriefPath is the file the row was read from (set by loadBrief). The safe:count history
	// proof blames the row and its Evidence line in that file; "" means no proof (#5529).
	BriefPath string
	// Check is the typed check behind the row, nil for a row of a table (native.go).
	Check *fact.Check
}

// loadedBrief is a brief resolved to a file, with its risk declaration and Verify rows.
type loadedBrief struct {
	Path         string
	Content      string
	RiskBearing  bool
	RiskReason   string
	Unverifiable bool // true when the brief has no parseable frontmatter fence (fail closed)
	Rows         []verifyRow
}

// row returns the Verify row with the given 1-based number, or ok=false when the table has
// no such row.
func (b loadedBrief) row(k int) (verifyRow, bool) {
	for _, r := range b.Rows {
		if r.Num == k {
			return r, true
		}
	}
	return verifyRow{}, false
}

// loadBrief resolves brief (a path, or a `<stream>/<NN>` id resolved under repo's configured
// stream root) to a file, reads its risk declaration, and parses its Verify table. An
// unresolvable id, an unreadable file or a brief with no frontmatter fence is UNVERIFIABLE —
// fail closed, treated as risk-bearing so the verb refuses rather than re-baselining a brief
// it could not read (mirrors deskkit.BriefRiskFromBody's fail-closed contract).
func loadBrief(repo, repoRoot, brief string) (loadedBrief, error) {
	path, err := resolveBriefPath(repo, repoRoot, brief)
	if err != nil {
		return loadedBrief{}, err
	}
	// Both preview and publication execute the row. Resolve the path and verify
	// the exact bytes being parsed against a regular blob on the fetched base.
	root, err := canonicalPath(repoRoot)
	if err != nil {
		return loadedBrief{}, err
	}
	path, err = canonicalPath(path)
	if err != nil {
		return loadedBrief{}, err
	}
	rel, err := filepath.Rel(root, path)
	if err != nil || !filepath.IsLocal(rel) || rel == "." {
		return loadedBrief{}, fmt.Errorf("brief resolves outside --root")
	}
	fi, err := os.Lstat(path)
	if err != nil || !fi.Mode().IsRegular() {
		return loadedBrief{}, fmt.Errorf("expected a regular brief in --root")
	}
	checkout, err := gitcore.Open(root)
	if err != nil {
		return loadedBrief{}, err
	}
	base, found, err := checkout.LocalRefHash(baseRef)
	if err != nil || !found {
		return loadedBrief{}, fmt.Errorf("cannot establish fetched base %s", baseRef)
	}
	head, err := checkout.HeadID()
	if err != nil || head != base {
		return loadedBrief{}, fmt.Errorf("expected HEAD at %s", baseRef)
	}
	status, ok := gitOutput(root, "--literal-pathspecs", "status", "--porcelain", "--untracked-files=all", "--", filepath.ToSlash(rel))
	if !ok || status != "" {
		return loadedBrief{}, fmt.Errorf("expected a clean, tracked brief at %s", rel)
	}
	raw, rerr := os.ReadFile(path)
	if rerr != nil {
		return loadedBrief{}, fmt.Errorf("owning brief %q resolved to %s but could not be read: %w", brief, path, rerr)
	}
	content, oversized, err := checkout.FileAtBounded(base, filepath.ToSlash(rel), int64(len(raw)))
	if err != nil || oversized || content != string(raw) {
		return loadedBrief{}, fmt.Errorf("brief %s must match its tracked contents at %s", rel, baseRef)
	}
	checks, native, err := briefstore.Checks(content)
	if err != nil {
		return loadedBrief{}, fmt.Errorf("the checks of %s do not read: %w", rel, err)
	}
	classed, reason, hasFrontmatter := deskkit.RiskFromBriefContent(content)
	lb := loadedBrief{Path: path, Content: content, Rows: parseVerifyRows(content)}
	if native {
		lb.Rows = nativeRows(checks)
	}
	for i := range lb.Rows {
		lb.Rows[i].BriefPath = path
	}
	if !hasFrontmatter {
		lb.RiskBearing = true
		lb.Unverifiable = true
		lb.RiskReason = "brief " + path + " has no parseable frontmatter fence — its gate/risk declaration cannot be read (unverifiable, fail closed)"
		return lb, nil
	}
	lb.RiskBearing = classed
	lb.RiskReason = reason
	return lb, nil
}

// resolveBriefPath treats brief as a file path when one exists, else as a `<stream>/<NN>` id
// resolved by the same glob deskkit.BriefRiskFromBody uses.
//
// A `<stream>/<NN>` id resolves under repoRoot (--root) FIRST, and only falls back to repo's
// configured stream root when --root holds no such brief. --root is the tree the row's facts
// are gathered against and the checkout --open writes to, so the brief must come from that
// same tree. Preferring the configured root map sent a --root A run to a brief in checkout B,
// and --open then rewrote B's brief (F-sec-open-write-outside-root, PR #1511). Resolution
// order alone is not the write guard. openRebaselinePR still refuses any brief that resolves
// outside --root (a fallback hit or an explicit file path), before it mutates anything.
func resolveBriefPath(repo, repoRoot, brief string) (string, error) {
	if fi, err := os.Stat(brief); err == nil && !fi.IsDir() {
		return brief, nil
	}
	stream, nn, ok := splitStreamNN(brief)
	if !ok {
		return "", fmt.Errorf("brief %q is neither an existing file nor a resolvable <stream>/<NN> id", brief)
	}
	// --root first (see above); the configured stream root for repo is the fallback.
	roots := []string{}
	if repoRoot != "" {
		roots = append(roots, repoRoot)
	}
	if r := deskkit.RootForRepo(repo); r != "" {
		roots = append(roots, r)
	}
	for _, root := range roots {
		matches, _ := filepath.Glob(filepath.Join(root, "docs", "streams", stream, "brief-"+nn+"-*.md"))
		if len(matches) > 0 {
			return matches[0], nil
		}
	}
	return "", fmt.Errorf("brief %s/%s does not resolve under any configured stream root for %s", stream, nn, repo)
}

// splitStreamNN reduces a `<stream>/<NN>` (or colon-form) brief id to (stream, NN). NN must
// be numeric. Mirrors deskkit's splitBriefRef, kept local so this command imports no
// unexported helper.
func splitStreamNN(v string) (stream, nn string, ok bool) {
	v = strings.TrimSpace(v)
	var parts []string
	if strings.Contains(v, ":") {
		parts = strings.Split(v, ":")
	} else {
		parts = strings.Split(v, "/")
	}
	if len(parts) < 2 {
		return "", "", false
	}
	stream, nn = strings.TrimSpace(parts[len(parts)-2]), strings.TrimSpace(parts[len(parts)-1])
	if stream == "" || nn == "" {
		return "", "", false
	}
	for _, c := range nn {
		if c < '0' || c > '9' {
			return "", "", false
		}
	}
	return stream, nn, true
}

var sepRe = regexp.MustCompile(`^\s*\|?[\s:|-]+\|?\s*$`)

// parseVerifyRows extracts the rows of the `## Verify` pipe table. Columns are located by
// header NAME (#, class, command, expect), so a re-ordered or extended table parses the
// same. A table with no Class column defaults every row to `check`.
func parseVerifyRows(content string) []verifyRow {
	section := extractSection(content, "## Verify")
	if section == "" {
		return nil
	}
	lines := strings.Split(section, "\n")
	for i, line := range lines {
		if !strings.HasPrefix(strings.TrimSpace(line), "|") {
			continue
		}
		idx := headerIndex(line)
		numCol, hasNum := idx["#"]
		cmdCol, hasCmd := idx["command"]
		if !hasNum || !hasCmd {
			continue
		}
		classCol, hasClass := idx["class"]
		expectCol, hasExpect := idx["expect"]
		var rows []verifyRow
		for _, row := range lines[i+2:] {
			if !strings.HasPrefix(strings.TrimSpace(row), "|") {
				break
			}
			if sepRe.MatchString(row) {
				continue
			}
			cells := verifycmd.SplitRow(row)
			cell := func(j int) string {
				if j >= 0 && j < len(cells) {
					return strings.TrimSpace(cells[j])
				}
				return ""
			}
			num, err := strconv.Atoi(cell(numCol))
			if err != nil {
				continue
			}
			class := "check"
			if hasClass {
				if c := cell(classCol); c != "" {
					class = c
				}
			}
			expect, expectCell := "", ""
			if hasExpect {
				expectCell = cell(expectCol)
				expect = stripInlineCode(expectCell)
			}
			// verifycmd.Lift honours the `cmd:` marker (spec §4.4, #1805) and
			// otherwise lifts the first code span, exactly as statusgen does (#3147).
			// The split kept `\|` inside the cell, so the lifted command is
			// un-escaped before anything runs it (#1953). verifycmd.Refused judges
			// the RAW cell: what statusgen refuses as a comment, a no-op, a prose
			// mention or a blank lift is never probed.
			rows = append(rows, verifyRow{
				Num:        num,
				Class:      class,
				Command:    verifycmd.UnescapePipes(verifycmd.Lift(cell(cmdCol))),
				Expect:     expect,
				ExpectCell: expectCell,
				Refused:    verifycmd.Refused(cell(cmdCol)),
			})
		}
		return rows
	}
	return nil
}

// verifySectionBounds returns the [lo, hi) line-index window of the `## Verify` section within
// lines — lo is the first line after the `## Verify` heading, hi is the next `## ` heading (or
// len(lines)). It returns lo=-1 when there is no `## Verify` section. It is the index-preserving
// twin of extractSection: applyRebaseline needs the section's bounds in the FULL line slice so
// its in-place rewrite lands on the right line, not a copy of just the section.
func verifySectionBounds(lines []string) (lo, hi int) {
	lo, hi, ok := briefdoc.SectionBounds(lines, "Verify", true)
	if !ok {
		return -1, -1
	}
	return lo, hi
}

// extractSection returns the body between an exact `## <heading>` line and the next `## `.
func extractSection(content, heading string) string {
	return briefdoc.Section(content, strings.TrimPrefix(heading, "## "), heading == "## Verify")
}

// headerIndex maps lower-cased header cell names to their column positions.
func headerIndex(headerLine string) map[string]int {
	idx := map[string]int{}
	for j, c := range verifycmd.SplitRow(headerLine) {
		name := strings.ToLower(strings.TrimSpace(c))
		if name != "" {
			idx[name] = j
		}
	}
	return idx
}

// stripInlineCode unwraps a single `…` inline-code span from a cell.
func stripInlineCode(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && strings.HasPrefix(s, "`") && strings.HasSuffix(s, "`") {
		return strings.TrimSpace(strings.Trim(s, "`"))
	}
	return s
}
