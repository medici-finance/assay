package main

import (
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/forge"
)

const (
	rowsBegin = "<!-- repohardenguard:rows:begin -->"
	rowsEnd   = "<!-- repohardenguard:rows:end -->"
	reposMark = "<!-- repohardenguard:repos:"
)

// row is one required setting. An admin-gated value reads as absent to anyone who is not an admin.
type row struct {
	id, repo, setting, gated, read, field, required string

	line       int
	kind, file string // what read names: a settings document or a file
}

func (r *row) admin() bool { return strings.EqualFold(r.gated, "admin") }
func (r *row) notAvailable() bool {
	return strings.HasPrefix(strings.ToLower(r.required), "not available")
}

func (r *row) parseRead() error {
	fail := func(format string, a ...any) error {
		return fmt.Errorf("row %q (line %d): "+format, append([]any{r.id, r.line}, a...)...)
	}
	f := strings.Fields(r.read)
	switch {
	case len(f) >= 2 && f[0] == "gh" && f[1] == "api":
		return fail("Read cell %q uses the retired `gh api <endpoint>` form — the guard now reads "+
			"`read <kind>` (kinds: %s) or `read file <path>`", r.read, strings.Join(forge.HardeningKinds(""), ", "))
	case len(f) < 2 || f[0] != "read":
		return fail("Read cell %q is not a `read <kind>` or `read file <path>` command", r.read)
	case f[1] == "file" && len(f) < 3:
		return fail("`read file` needs a path")
	case f[1] == "file":
		r.file = strings.Join(f[2:], " ")
	case len(f) != 2:
		return fail("Read cell %q has trailing tokens after the kind", r.read)
	default:
		r.kind = f[1]
	}
	return nil
}

func declaredRepos(lines []string) (repos []string, err error) {
	found := 0
	for i, ln := range lines {
		body, ok := strings.CutPrefix(strings.TrimSpace(ln), reposMark)
		if !ok {
			continue
		}
		if found > 0 {
			return nil, fmt.Errorf("checklist has two %s directives (lines %d and %d) — which set of repos the document covers is undecidable", reposMark, found, i+1)
		}
		found = i + 1
		for f := range strings.SplitSeq(strings.TrimSuffix(body, "-->"), ",") {
			switch f = strings.Trim(strings.TrimSpace(f), "`"); {
			case f == "":
				continue
			case !strings.Contains(f, "/"):
				return nil, fmt.Errorf("checklist line %d: declared repo %q is not in owner/name form", found, f)
			case slices.Contains(repos, f):
				return nil, fmt.Errorf("checklist line %d: repo %q is declared twice", found, f)
			}
			repos = append(repos, f)
		}
	}
	if found == 0 {
		return nil, fmt.Errorf("checklist is missing the %s … --> directive — without a declared set of repos the guard cannot tell a typo'd Repo cell from a legitimate one, and an unrecognised cell would silently drop its row", reposMark)
	}
	if len(repos) == 0 {
		return nil, fmt.Errorf("checklist line %d: the %s directive declares no repos", found, reposMark)
	}
	return repos, nil
}

// markedLines finds the lines, counted from one, that open and close the table.
func markedLines(lines []string) (start, end int, err error) {
	for i, ln := range lines {
		switch strings.TrimSpace(ln) {
		case rowsBegin:
			if start > 0 {
				return 0, 0, fmt.Errorf("checklist has two %s markers (lines %d and %d) — which table is authoritative is undecidable", rowsBegin, start, i+1)
			}
			start = i + 1
		case rowsEnd:
			if end > 0 {
				return 0, 0, fmt.Errorf("checklist has two %s markers (lines %d and %d)", rowsEnd, end, i+1)
			}
			end = i + 1
		}
	}
	if start == 0 || end == 0 {
		return 0, 0, fmt.Errorf("checklist is missing the %s / %s markers — the guard reads only the marked table and refuses to guess which table is the rows", rowsBegin, rowsEnd)
	}
	if end < start {
		return 0, 0, fmt.Errorf("checklist markers are inverted: %s at line %d comes after %s at line %d", rowsEnd, end, rowsBegin, start)
	}
	return start, end, nil
}

func readChecklist(path string) (repos []string, rows []row, err error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, fmt.Errorf("cannot read the checklist %q: %w — the guard has no compiled-in fallback and will not guess", path, err)
	}
	lines := strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n")
	if repos, err = declaredRepos(lines); err != nil {
		return nil, nil, err
	}
	start, end, err := markedLines(lines)
	if err != nil {
		return nil, nil, err
	}
	seen := map[string]int{}
	for n := start + 1; n < end; n++ {
		raw := strings.TrimSpace(lines[n-1])
		if raw == "" {
			continue
		}
		if !strings.HasPrefix(raw, "|") {
			return nil, nil, fmt.Errorf("checklist line %d inside the marked table is not a table row: %q", n, raw)
		}
		c := strings.Split(strings.TrimSuffix(raw[1:], "|"), "|")
		for i := range c {
			c[i] = strings.Trim(strings.TrimSpace(c[i]), "`")
		}
		if len(c) != 8 {
			return nil, nil, fmt.Errorf("checklist line %d has %d columns, want 8 (ID, Repo, Setting, Gated, Read, Field, Required, Set)", n, len(c))
		}
		if c[0] == "ID" || strings.Trim(strings.Join(c, ""), "-: ") == "" {
			continue
		}
		r := row{id: c[0], repo: c[1], setting: c[2], gated: c[3], read: c[4], field: c[5], required: c[6], line: n}
		if err := r.check(repos); err != nil {
			return nil, nil, err
		}
		if prev, dup := seen[r.id]; dup {
			return nil, nil, fmt.Errorf("checklist row id %q appears twice (lines %d and %d) — ids name rows in evidence and must be unique", r.id, prev, n)
		}
		seen[r.id] = n
		rows = append(rows, r)
	}
	if len(rows) == 0 {
		return nil, nil, fmt.Errorf("checklist has no rows between the markers — an empty checklist would exit 0 and certify nothing")
	}
	return repos, rows, nil
}

func (r *row) check(declared []string) error {
	fail := func(format string, a ...any) error {
		return fmt.Errorf("checklist line %d: "+format, append([]any{r.line}, a...)...)
	}
	for _, c := range [][2]string{{"ID", r.id}, {"Repo", r.repo}, {"Gated", r.gated}, {"Read", r.read}, {"Required", r.required}} {
		if c[1] == "" {
			return fail("the %s cell is empty", c[0])
		}
	}
	switch {
	case !strings.Contains(r.repo, "/"):
		return fail("Repo %q is not in owner/name form", r.repo)
	case !slices.Contains(declared, r.repo):
		return fail("row %q names repo %q, which the %s directive does not declare (declared: %s) — a Repo cell that matches no declared repo would never be checked by any run, so it is an error rather than a silent skip",
			r.id, r.repo, reposMark, strings.Join(declared, ", "))
	case !r.admin() && !strings.EqualFold(r.gated, "public"):
		return fail("Gated is %q, want admin or public — the value decides whether an absent field is could-not-check or wrong, so there is no safe default", r.gated)
	}
	if err := r.parseRead(); err != nil {
		return err
	}
	if !r.notAvailable() && r.file == "" && (r.field == "" || r.field == "-") {
		return fail("row %q is checkable but names no Field to read", r.id)
	}
	return nil
}
