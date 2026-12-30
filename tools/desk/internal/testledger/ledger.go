// Package testledger reports which test functions left a tree between two revisions, and
// whether a `Retires-test:` trailer said why (docs/contracts.md, R-retires-test).
//
// WHY. Fail-first evidence proves a regression test can go red on the day it lands; nothing
// held the test in place afterwards. Test functions were deleted, and renamed under Verify
// rows that then ran zero tests (#1306), with no commit naming the function or the reason.
// The ratchet has three parts: a `// regression: #<N>` doc-comment tag that says what a test
// pins, a `Retires-test: <Name> — <why>` commit trailer that says why a test leaves, and this
// report, which lists every departure for the reviewer to judge: an untrailed one as such, a
// trailed one with each trailer's commit and reason. A trailer never hides a departure. A
// `// characterization: <module> <oracle-file>` tag marks a test written to record today's
// behaviour ahead of a redesign; the report also lists each one its oracle's triage table
// (`## 3.`) has no row for (docs/refactor-oracle-template.md). The report is `clean` only when
// nothing departed and every characterization test is triaged.
//
// DEFINITIONS (over every `*_test.go` outside testdata/, vendor/, node_modules/ and dot or
// underscore directories):
//
//	test     — a top-level func with no receiver and one parameter, named Test*, Fuzz* or
//	           Benchmark* under go test's naming rule; TestMain is not a test.
//	package  — the slash path of the file's directory, relative to the tree root.
//	tag      — the refs of every doc-comment line `// regression: <ref>[, <ref>…]`, joined
//	           ", ", where a ref is `#<N>`, `F-<slug>` (slug: lower-case letters and digits
//	           in hyphen-separated runs) or `class #<N>`. A line with anything else after the
//	           prefix is prose that happens to wrap there, and is not a tag.
//	char tag — the doc-comment line `// characterization: <module> <oracle-file>`: exactly
//	           two fields, the second a slash path ending `.md`; otherwise prose, not a tag.
//	triaged  — the oracle's `## 3.` section has a table row whose first cell is the bare name.
//	hash     — the func body's token stream (comments and layout dropped), hashed.
//	deleted  — in base, not in head (same package, same name).
//	renamed  — a deletion paired with an addition in the same package whose hash, or else
//	           non-empty tag, matches, and the match is unique on both sides.
//	dropped  — kept (same package, same name) with a tag ref in base missing from head: the
//	           tag deleted or edited away, made unparseable, or parted from the func.
//	covered  — a departure named by a trailer's old name; a rename-form trailer covers only
//	           when its new name is the rename's new name, or for a deletion a test added in
//	           the same package. Trailers carry no package, so a bare name covers a same-named
//	           test in any package: the line shows the trailer's commit and reason to judge.
//
// BLIND SPOTS. Go tests only. A test kept by name, and by tag, with its body gutted, skipped
// or build-constrained away is not a departure. A move to another package reads as a deletion
// plus an addition. A Verify row is tied to a test only when it spells the whole name, so a
// prefix or regex `-run` selector that once matched the test is not listed. The report is
// read by the code that runs it: a reviewer runs it from a current-main checkout, never the
// tree under review, and names each side by full commit id (a name that is also a directory
// where it runs is could-not-check).
//
// RESIDUE (docs/incident-refactor-run.md). Residue reads an oracle's `## 3.` rows the record
// does not settle, DecisionBody renders the one ask for them, ResidueAsk wraps it in the body
// `deskfile new` files (the class line, evidence and the fork-test block), and ResidueReply returns the
// driver's own `residue:` reply, read by forge author and never from the text.
//
// The report is a rubric, never a gate: nothing here decides that a departure is wrong.
// Every function is pure; the git reads live in ledger_test.go (TestReportTestLedger).
package testledger

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"go/ast"
	"go/parser"
	"go/scanner"
	"go/token"
	"io/fs"
	"path"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/medici-finance/assay/tools/desk/internal/briefstore"
)

// TagPrefix opens the doc-comment line that tags a regression test.
const TagPrefix = "// regression: "

// CharPrefix opens the doc-comment line that marks a characterization test: one written to
// record what code does today, ahead of a redesign, and triaged in a refactor oracle.
const CharPrefix = "// characterization: "

// TestFunc is one test function in a tree.
type TestFunc struct {
	Pkg  string // slash directory path relative to the tree root ("." at the root)
	Name string
	Tag  string // the tag's refs joined ", "; empty when untagged
	Hash string // normalised body hash
	File string // slash path of the declaring file
	// Module and Oracle are the characterization tag's two fields; both empty when untagged.
	Module, Oracle string
}

// Rename pairs a deleted test with the added test that replaced it.
type Rename struct {
	Old, New TestFunc
	By       string // "body identical" or "same tag"
}

// Report is the difference between two trees' test functions.
type Report struct {
	Deleted []TestFunc
	Renamed []Rename
	Added   []TestFunc
	Dropped []Rename // kept tests whose head tag lacks a ref the base tag had; By is empty
}

// Retirement is one parsed `Retires-test:` trailer.
type Retirement struct {
	Commit  string
	Test    string
	NewName string // set by the rename form
	Why     string
}

// Row is one Verify-table row that names a test.
type Row struct {
	File string // slash path of the brief
	Line int    // 1-based line of the row
	ID   string // the row's first cell
}

// Tests returns every test function in fsys, sorted by package then name.
func Tests(fsys fs.FS) ([]TestFunc, error) {
	var out []TestFunc
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p != "." && skipDir(d.Name()) {
				return fs.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(p, "_test.go") {
			return nil
		}
		src, err := fs.ReadFile(fsys, p)
		if err != nil {
			return err
		}
		fns, err := fileTests(p, src)
		if err != nil {
			return err
		}
		out = append(out, fns...)
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool { return key(out[i]) < key(out[j]) })
	return out, nil
}

func skipDir(name string) bool {
	switch name {
	case "testdata", "vendor", "node_modules":
		return true
	}
	return strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_")
}

func key(f TestFunc) string { return f.Pkg + "\x00" + f.Name }

func fileTests(p string, src []byte) ([]TestFunc, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, p, src, parser.ParseComments)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", p, err)
	}
	var out []TestFunc
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Recv != nil || fn.Body == nil || !isTestName(fn.Name.Name) {
			continue
		}
		if ps := fn.Type.Params.List; len(ps) != 1 || len(ps[0].Names) > 1 {
			continue
		}
		body := src[fset.Position(fn.Body.Pos()).Offset:fset.Position(fn.Body.End()).Offset]
		module, oracle := characterization(fn.Doc)
		out = append(out, TestFunc{
			Pkg:    path.Dir(p),
			Name:   fn.Name.Name,
			Tag:    tag(fn.Doc),
			Hash:   bodyHash(body),
			File:   p,
			Module: module,
			Oracle: oracle,
		})
	}
	return out, nil
}

func isTestName(name string) bool {
	if name == "TestMain" {
		return false
	}
	for _, prefix := range []string{"Test", "Fuzz", "Benchmark"} {
		if !strings.HasPrefix(name, prefix) {
			continue
		}
		rest := name[len(prefix):]
		if rest == "" {
			return true
		}
		r, _ := utf8.DecodeRuneInString(rest)
		return !unicode.IsLower(r)
	}
	return false
}

func tag(doc *ast.CommentGroup) string {
	if doc == nil {
		return ""
	}
	var refs []string
	for _, c := range doc.List {
		v, ok := strings.CutPrefix(c.Text, TagPrefix)
		if !ok {
			continue
		}
		line := strings.Split(v, ",")
		for i := range line {
			line[i] = strings.TrimSpace(line[i])
		}
		if allRefs(line) {
			refs = append(refs, line...)
		}
	}
	return strings.Join(refs, ", ")
}

// characterization reads the doc-comment line `// characterization: <module> <oracle-file>`:
// exactly two fields, the second a valid slash path ending `.md`. Anything else after the
// prefix is prose that happens to wrap there, and is not a tag.
func characterization(doc *ast.CommentGroup) (module, oracle string) {
	if doc == nil {
		return "", ""
	}
	for _, c := range doc.List {
		v, ok := strings.CutPrefix(c.Text, CharPrefix)
		if !ok {
			continue
		}
		f := strings.Fields(v)
		if len(f) == 2 && strings.HasSuffix(f[1], ".md") && fs.ValidPath(f[1]) {
			return f[0], f[1]
		}
	}
	return "", ""
}

// allRefs reports whether every element is a tag ref: `#<N>`, `F-<slug>` or `class #<N>`.
func allRefs(refs []string) bool {
	for _, r := range refs {
		if !isRef(r) {
			return false
		}
	}
	return len(refs) > 0
}

func isRef(r string) bool {
	if n, ok := strings.CutPrefix(r, "class #"); ok {
		return isNumber(n)
	}
	if slug, ok := strings.CutPrefix(r, "F-"); ok {
		return isSlug(slug)
	}
	n, ok := strings.CutPrefix(r, "#")
	return ok && isNumber(n)
}

// isNumber: an issue number, digits with no leading zero.
func isNumber(s string) bool {
	if s == "" || s[0] == '0' {
		return false
	}
	return strings.Trim(s, "0123456789") == ""
}

// isSlug: lower-case letters and digits in non-empty runs separated by single hyphens.
func isSlug(s string) bool {
	for _, run := range strings.Split(s, "-") {
		if run == "" || strings.ContainsFunc(run, notSlugRune) {
			return false
		}
	}
	return true
}

func notSlugRune(r rune) bool {
	return !('a' <= r && r <= 'z' || '0' <= r && r <= '9')
}

// bodyHash hashes the body's tokens, so a comment, a blank line or a gofmt re-indent leaves
// the hash unchanged and a changed statement changes it.
func bodyHash(body []byte) string {
	fset := token.NewFileSet()
	var s scanner.Scanner
	s.Init(fset.AddFile("", fset.Base(), len(body)), body, nil, 0)
	h := sha256.New()
	for {
		_, tok, lit := s.Scan()
		if tok == token.EOF {
			break
		}
		switch {
		case tok == token.SEMICOLON:
			lit = ";"
		case lit == "":
			lit = tok.String()
		}
		fmt.Fprintf(h, "%s\x00", lit)
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}

// Diff compares two trees' tests. Renames pair by body hash first, then by tag; a pairing
// is made only when exactly one deletion and one addition in the package share the key, so
// two tests that happen to share a tag stay a deletion and an addition.
func Diff(base, head []TestFunc) Report {
	inHead, inHeadFunc := map[string]bool{}, map[string]TestFunc{}
	for _, f := range head {
		inHead[key(f)], inHeadFunc[key(f)] = true, f
	}
	inBase := map[string]bool{}
	var deleted, added []TestFunc
	for _, f := range base {
		inBase[key(f)] = true
		if !inHead[key(f)] {
			deleted = append(deleted, f)
		}
	}
	for _, f := range head {
		if !inBase[key(f)] {
			added = append(added, f)
		}
	}
	var r Report
	for _, f := range base {
		if h, ok := inHeadFunc[key(f)]; ok && lostRef(f.Tag, h.Tag) {
			r.Dropped = append(r.Dropped, Rename{Old: f, New: h})
		}
	}
	deleted, added = pair(deleted, added, func(f TestFunc) string { return f.Hash }, "body identical", &r)
	deleted, added = pair(deleted, added, func(f TestFunc) string { return f.Tag }, "same tag", &r)
	r.Deleted, r.Added = deleted, added
	sort.Slice(r.Renamed, func(i, j int) bool { return key(r.Renamed[i].Old) < key(r.Renamed[j].Old) })
	return r
}

// lostRef reports whether a ref of the base tag is missing from the head tag.
func lostRef(baseTag, headTag string) bool {
	if baseTag == "" {
		return false
	}
	have := map[string]bool{}
	for _, r := range strings.Split(headTag, ", ") {
		have[r] = true
	}
	for _, r := range strings.Split(baseTag, ", ") {
		if !have[r] {
			return true
		}
	}
	return false
}

func pair(deleted, added []TestFunc, k func(TestFunc) string, by string, r *Report) ([]TestFunc, []TestFunc) {
	count := func(fs []TestFunc) map[string][]int {
		m := map[string][]int{}
		for i, f := range fs {
			if v := k(f); v != "" {
				m[f.Pkg+"\x00"+v] = append(m[f.Pkg+"\x00"+v], i)
			}
		}
		return m
	}
	dk, ak := count(deleted), count(added)
	usedD, usedA := map[int]bool{}, map[int]bool{}
	for kv, ds := range dk {
		if as := ak[kv]; len(ds) == 1 && len(as) == 1 {
			r.Renamed = append(r.Renamed, Rename{Old: deleted[ds[0]], New: added[as[0]], By: by})
			usedD[ds[0]], usedA[as[0]] = true, true
		}
	}
	return without(deleted, usedD), without(added, usedA)
}

func without(fs []TestFunc, used map[int]bool) []TestFunc {
	var out []TestFunc
	for i, f := range fs {
		if !used[i] {
			out = append(out, f)
		}
	}
	return out
}

// ParseTrailers reads the output of
// `git log --format='%H%n%(trailers:key=Retires-test,valueonly,unfold)%n--'`: blocks ended
// by a `--` line, each a commit hash followed by one trailer value per line. A value that
// does not parse is dropped, so a malformed trailer never excuses a departure.
func ParseTrailers(log string) []Retirement {
	var out []Retirement
	commit := ""
	sc := bufio.NewScanner(strings.NewReader(log))
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		switch {
		case line == "--":
			commit = ""
		case line == "":
		case commit == "":
			commit = line
		default:
			if r, ok := ParseRetirement(line); ok {
				r.Commit = commit
				out = append(out, r)
			}
		}
	}
	return out
}

// ParseRetirement parses one trailer value: `<TestName> — <why>`, or for a rename
// `<Old> — renamed <New>; <why>`. ` -- ` is accepted for the em dash. The name must be an
// identifier and the reason non-empty.
func ParseRetirement(v string) (Retirement, bool) {
	name, why, ok := strings.Cut(v, " — ")
	if !ok {
		name, why, ok = strings.Cut(v, " -- ")
	}
	name, why = strings.TrimSpace(name), strings.TrimSpace(why)
	if !ok || !isIdent(name) || why == "" {
		return Retirement{}, false
	}
	r := Retirement{Test: name, Why: why}
	if rest, ok := strings.CutPrefix(why, "renamed "); ok {
		nn, reason, ok := strings.Cut(rest, ";")
		nn, reason = strings.TrimSpace(nn), strings.TrimSpace(reason)
		if !ok || !isIdent(nn) || reason == "" {
			return Retirement{}, false
		}
		r.NewName, r.Why = nn, reason
	}
	return r, true
}

func isIdent(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		if !(r == '_' || unicode.IsLetter(r) || (i > 0 && unicode.IsDigit(r))) {
			return false
		}
	}
	return true
}

// RowsNaming returns the Verify rows and typed checks in docs/streams/**/brief-*.md that name the
// test: the name appears as a whole identifier in the row (a `-run` selector or a bare name).
func RowsNaming(fsys fs.FS, name string) ([]Row, error) {
	var out []Row
	err := fs.WalkDir(fsys, "docs/streams", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasPrefix(d.Name(), "brief-") || !strings.HasSuffix(d.Name(), ".md") {
			return nil
		}
		b, err := fs.ReadFile(fsys, p)
		if err != nil {
			return err
		}
		if checks, native, err := briefstore.Rows(string(b)); err != nil {
			return fmt.Errorf("%s: %w", p, err)
		} else if native {
			for _, c := range checks {
				if namesIdent(c.Cell+" "+c.Expect, name) {
					out = append(out, Row{File: p, Line: lineNaming(string(b), name), ID: c.ID})
				}
			}
			return nil
		}
		inVerify := false
		for i, line := range strings.Split(string(b), "\n") {
			if strings.HasPrefix(line, "## ") {
				inVerify = strings.HasPrefix(line, "## Verify")
				continue
			}
			if !inVerify || !strings.HasPrefix(line, "|") || !namesIdent(line, name) {
				continue
			}
			id := strings.TrimSpace(strings.SplitN(strings.TrimPrefix(line, "|"), "|", 2)[0])
			out = append(out, Row{File: p, Line: i + 1, ID: id})
		}
		return nil
	})
	if err != nil {
		if _, statErr := fs.Stat(fsys, "docs/streams"); statErr != nil {
			return nil, nil // a tree without docs/streams has no rows to name
		}
		return nil, err
	}
	return out, nil
}

func lineNaming(text, name string) int {
	for i, line := range strings.Split(text, "\n") {
		if namesIdent(line, name) {
			return i + 1
		}
	}
	return 0
}

func namesIdent(s, name string) bool {
	for i := 0; ; {
		j := strings.Index(s[i:], name)
		if j < 0 {
			return false
		}
		start, end := i+j, i+j+len(name)
		before, _ := utf8.DecodeLastRuneInString(s[:start])
		after, _ := utf8.DecodeRuneInString(s[end:])
		if !identRune(before) && !identRune(after) {
			return true
		}
		i = start + 1
	}
}

func identRune(r rune) bool {
	return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r)
}

// Lines renders the report: one line per departure, then one line per Verify row naming any
// departed test. A departure no trailer covers is `retired-untrailed` or `renamed-untrailed`;
// a covered one is `retired-trailed` or `renamed-trailed` and carries each covering trailer's
// commit and reason, so a trailer shows a departure to the reviewer and never hides it. A kept
// test that lost a tag ref is `tag-dropped`. at names the commit a departure landed in; rows
// returns the rows naming a test. Every departure yields exactly one line, so an empty report
// (`clean`) means nothing departed.
func Lines(r Report, retired []Retirement, at func(TestFunc) string, rows func(string) []Row) []string {
	var out, rowLines []string
	addRows := func(name string) {
		for _, row := range rows(name) {
			rowLines = append(rowLines, fmt.Sprintf("verify-rows-naming: %s → %s:%s", name, row.File, row.ID))
		}
	}
	addedIn := map[string]bool{}
	for _, f := range r.Added {
		addedIn[f.Pkg+"\x00"+f.Name] = true
	}
	for _, f := range r.Deleted {
		bracket := ""
		if f.Tag != "" {
			bracket = " [regression " + f.Tag + "]"
		}
		by := covering(retired, f.Name, func(nn string) bool { return addedIn[f.Pkg+"\x00"+nn] })
		if by == "" {
			out = append(out, fmt.Sprintf("retired-untrailed: %s.%s%s deleted in %s", f.Pkg, f.Name, bracket, at(f)))
		} else {
			out = append(out, fmt.Sprintf("retired-trailed: %s.%s%s deleted in %s%s", f.Pkg, f.Name, bracket, at(f), by))
		}
		addRows(f.Name)
	}
	for _, rn := range r.Renamed {
		by := covering(retired, rn.Old.Name, func(nn string) bool { return nn == rn.New.Name })
		if by == "" {
			out = append(out, fmt.Sprintf("renamed-untrailed: %s.%s → %s (%s) in %s", rn.Old.Pkg, rn.Old.Name, rn.New.Name, rn.By, at(rn.Old)))
		} else {
			out = append(out, fmt.Sprintf("renamed-trailed: %s.%s → %s (%s) in %s%s", rn.Old.Pkg, rn.Old.Name, rn.New.Name, rn.By, at(rn.Old), by))
		}
		addRows(rn.Old.Name)
	}
	for _, d := range r.Dropped {
		now := "untagged"
		if d.New.Tag != "" {
			now = "[regression " + d.New.Tag + "]"
		}
		out = append(out, fmt.Sprintf("tag-dropped: %s.%s [regression %s] → %s", d.Old.Pkg, d.Old.Name, d.Old.Tag, now))
	}
	return append(out, rowLines...)
}

// covering renders every trailer that covers a departure of the test named name, as
// `; Retires-test in <commit>: [renamed <New>, ]"<why>"`, or "" when none does. A delete-form
// trailer covers by name; a rename-form one only when newName accepts its new name. The
// reason is quoted: it is the committer's text, shown to the reviewer as data.
func covering(retired []Retirement, name string, newName func(string) bool) string {
	var b strings.Builder
	for _, x := range retired {
		if x.Test != name || (x.NewName != "" && !newName(x.NewName)) {
			continue
		}
		c := x.Commit
		if len(c) > 12 {
			c = c[:12]
		}
		renamed := ""
		if x.NewName != "" {
			renamed = "renamed " + x.NewName + ", "
		}
		fmt.Fprintf(&b, "; Retires-test in %s: %s%q", c, renamed, x.Why)
	}
	return b.String()
}

// Untriaged returns one `characterization-untriaged` line per characterization test in head
// whose oracle's triage table has no row for it. A row counts only inside the oracle's
// `## 3.` section, with the test's bare name (backticks and spaces trimmed) as its first
// cell: a name anywhere else in the oracle is prose, not a triage. An oracle that cannot be
// read lists each of its tests with the read error, never as triaged.
func Untriaged(head []TestFunc, fsys fs.FS) []string {
	var out []string
	rows := map[string]map[string]bool{}
	errs := map[string]error{}
	for _, f := range head {
		if f.Oracle == "" {
			continue
		}
		if _, seen := rows[f.Oracle]; !seen {
			rows[f.Oracle], errs[f.Oracle] = triageRows(fsys, f.Oracle)
		}
		switch {
		case errs[f.Oracle] != nil:
			out = append(out, fmt.Sprintf("characterization-untriaged: %s.%s (%s could not be read: %v)", f.Pkg, f.Name, f.Oracle, errs[f.Oracle]))
		case !rows[f.Oracle][f.Name]:
			out = append(out, fmt.Sprintf("characterization-untriaged: %s.%s (%s has no row for it)", f.Pkg, f.Name, f.Oracle))
		}
	}
	return out
}

// triageRows returns the first cells of the table rows in the oracle's `## 3.` section.
func triageRows(fsys fs.FS, oracle string) (map[string]bool, error) {
	b, err := fs.ReadFile(fsys, oracle)
	if err != nil {
		return nil, err
	}
	names, in := map[string]bool{}, false
	for _, line := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(line, "## ") {
			in = strings.HasPrefix(line, "## 3.")
			continue
		}
		if in && strings.HasPrefix(line, "|") {
			names[strings.Trim(strings.SplitN(line[1:], "|", 2)[0], " `")] = true
		}
	}
	return names, nil
}

// placeholderCell holds the maps-to spellings that name no source. A cell that reads as one
// of them is unsourced, like an empty cell, so its row reaches the ask.
var placeholderCell = map[string]bool{"—": true, "–": true, "-": true, "n/a": true, "na": true}

// TriageRow is one row of an oracle's `## 3.` triage table: `| test | verdict | reason | maps to |`.
type TriageRow struct {
	Test, Verdict, Reason, MapsTo string
}

// Residue returns the rows of the oracle's `## 3.` triage table that the record does not
// settle: every row whose verdict is not `keep` or `drop`, and every `keep` or `drop` whose
// maps-to cell is empty, reads `none`, or holds only a placeholder (`—`, `-`, `n/a`): an
// unsourced verdict is an `unknown` (docs/refactor-oracle-template.md §3). Only rows whose
// test cell starts `Test` count, so the header, the separator and tables outside §3 never do.
// Zero rows means zero asks.
func Residue(oracle string) []TriageRow {
	var out []TriageRow
	section := false
	for _, line := range strings.Split(strings.ReplaceAll(oracle, "\r", ""), "\n") {
		if strings.HasPrefix(line, "## ") {
			section = strings.HasPrefix(line, "## 3.")
			continue
		}
		if !section || !strings.HasPrefix(line, "|") {
			continue
		}
		c := strings.Split(strings.TrimSuffix(strings.TrimSpace(line[1:]), "|"), "|")
		for i := range c {
			c[i] = strings.TrimSpace(c[i])
		}
		if len(c) < 4 || !strings.HasPrefix(strings.Trim(c[0], "`"), "Test") {
			continue
		}
		r := TriageRow{Test: strings.Trim(c[0], "`"), Verdict: c[1], Reason: c[2], MapsTo: c[3]}
		mapsTo := strings.ToLower(strings.Trim(r.MapsTo, "`"))
		unsourced := mapsTo == "" || strings.HasPrefix(mapsTo, "none") || placeholderCell[mapsTo]
		if (r.Verdict != "keep" && r.Verdict != "drop") || unsourced {
			out = append(out, r)
		}
	}
	return out
}

// Recommendation is the verdict the session recommends for a residue row: `drop` when its
// reason cell carries `recommend: drop`, otherwise `keep` (the behaviour stays until the
// driver says it was an accident).
func (r TriageRow) Recommendation() string {
	if strings.Contains(r.Reason, "recommend: drop") {
		return "drop"
	}
	return "keep"
}

// DecisionBody renders the one `needs-decision` ask for the residue in the ask-decision shape:
// one `## Question k of n` block per row (the test, what it observes, the recommendation, the
// default, the two options, recommended first), the immutable-options line and the reply
// grammar. No rows renders "": nothing is asked.
func DecisionBody(rows []TriageRow) string {
	if len(rows) == 0 {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Residue of a refactor oracle: %d behaviour(s) no brief, DR, incident, finding or test settles. One reply answers all of them.\n", len(rows))
	opt := map[string]string{
		"keep": "keep: intent; the test stays and the refactor must preserve it",
		"drop": "drop: accident; the test leaves with `Retires-test: TEST — accident per oracle §3`",
	}
	for i, r := range rows {
		rec := r.Recommendation()
		other := map[string]string{"keep": "drop", "drop": "keep"}[rec]
		fmt.Fprintf(&b, "\n## Question %d of %d: %s\n\n", i+1, len(rows), r.Test)
		fmt.Fprintf(&b, "Observes: %s\n", r.Reason)
		fmt.Fprintf(&b, "Recommended: %s\nDefault: %s\n\n", rec, rec)
		fmt.Fprintf(&b, "- A. %s (recommended)\n", strings.ReplaceAll(opt[rec], "TEST", r.Test))
		fmt.Fprintf(&b, "- B. %s\n", strings.ReplaceAll(opt[other], "TEST", r.Test))
	}
	b.WriteString("\nOptions are immutable at filing: a new option is a new decision, never an edit to this one.\n\n")
	b.WriteString("Reply with one line, as a comment from the driver's own login: " +
		"`residue: default`, `residue: keep <test…>; drop rest` or `residue: drop <test…>; keep rest`.\n")
	return b.String()
}

// ResidueAsk renders the whole body of the one `needs-decision` issue, in the shape
// `deskfile new` files: the class line (the class issue's number and title), DecisionBody(rows),
// an `### Evidence` section fencing evidence verbatim (a command run this tick: its command
// line first, then its output), and a `### Fork test` block in deskfile's grammar
// (tools/desk/README.md). The block says `caught-by: nothing` and has no `subject:` line, so the
// filing stays on `needs-decision`: the residue is what no record settles, and only the driver's
// reply catches a wrong default. No rows renders "", nil: nothing is asked. A class line that is
// empty or spans lines, or empty evidence, is an error: deskfile refuses a blocker claim with
// nothing to quote.
func ResidueAsk(class string, rows []TriageRow, evidence string) (string, error) {
	if len(rows) == 0 {
		return "", nil
	}
	class = strings.TrimSpace(class)
	if class == "" || strings.ContainsAny(class, "\r\n") {
		return "", fmt.Errorf("the class line must be one non-empty line naming the class issue, got %q", class)
	}
	evidence = strings.TrimRight(strings.ReplaceAll(evidence, "\r", ""), "\n")
	if strings.TrimSpace(evidence) == "" {
		return "", fmt.Errorf("no evidence: give the command line and the output of a read run this tick")
	}
	fence := "```"
	for strings.Contains(evidence, fence) {
		fence += "`"
	}
	var b strings.Builder
	b.WriteString(class + "\n\n")
	b.WriteString(DecisionBody(rows))
	fmt.Fprintf(&b, "\n### Evidence\n\n%s\n%s\n%s\n", fence, evidence, fence)
	b.WriteString("\n### Fork test\n\n")
	b.WriteString("option: A — every row takes its recommendation (`residue: default`) | " +
		"works-because: each question above states its recommendation | " +
		"consequence: each row's test is kept or retired as recommended\n")
	b.WriteString("option: B — the named rows take the other verdict (`residue: keep <test…>; drop rest` or " +
		"`residue: drop <test…>; keep rest`) | works-because: the reply grammar names any subset of the rows | " +
		"consequence: the named rows take the verdict given and every other row the inverse\n")
	b.WriteString("default: A\n")
	b.WriteString("caught-by: nothing — no record settles these rows, so only the driver's reply catches a wrong default\n")
	fmt.Fprintf(&b, "ruled-check: Residue over the oracle's §3 table → %d row(s) no brief, DR, incident, finding or test settles\n", len(rows))
	return b.String(), nil
}

// Comment is one issue comment as the forge records it: Author is the forge's login, never
// a name read from the body.
type Comment struct {
	Author, Body, URL string
}

// Reply is a parsed `residue:` line. Default applies every recommendation; otherwise Named
// get Verdict and every other residue row gets the inverse.
type Reply struct {
	Comment
	Default bool
	Verdict string
	Named   []string
}

// ParseResidue reads a comment body in the reply grammar: exactly one line, `residue: default`,
// `residue: keep <test…>; drop rest` or `residue: drop <test…>; keep rest`, names separated by
// spaces or commas.
func ParseResidue(body string) (Reply, bool) {
	body = strings.TrimSpace(strings.ReplaceAll(body, "\r", ""))
	v, ok := strings.CutPrefix(body, "residue: ")
	if !ok || strings.Contains(body, "\n") {
		return Reply{}, false
	}
	if strings.TrimSpace(v) == "default" {
		return Reply{Default: true}, true
	}
	for verb, inverse := range map[string]string{"keep": "drop", "drop": "keep"} {
		names, ok := strings.CutPrefix(v, verb+" ")
		if !ok {
			continue
		}
		names, ok = strings.CutSuffix(strings.TrimSpace(names), "; "+inverse+" rest")
		f := strings.Fields(strings.ReplaceAll(names, ",", " "))
		if !ok || len(f) == 0 {
			return Reply{}, false
		}
		for _, n := range f {
			if !isIdent(n) {
				return Reply{}, false
			}
		}
		return Reply{Verdict: verb, Named: f}, true
	}
	return Reply{}, false
}

// ResidueReply returns the first comment whose forge author is exactly driver and whose body
// parses in the reply grammar. A `residue:` line from any other login is never returned, and
// an empty driver matches no one: the author check is the one control that turns a reply into
// applied verdicts.
func ResidueReply(comments []Comment, driver string) (Reply, bool) {
	for _, c := range comments {
		if driver == "" || c.Author != driver {
			continue
		}
		if r, ok := ParseResidue(c.Body); ok {
			r.Comment = c
			return r, true
		}
	}
	return Reply{}, false
}
