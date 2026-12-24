package board

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
)

// Judging a version 2 witness: the record must have come to main with a change request of its own, be about this row as
// it stands, and name every file the row may read with the content the item has now.

const recordedTree = "[w2]"

// recordCell is what a Runner cell says of a record: who ran it, the change request it came with, and its name.
type recordCell struct {
	who, cr, record     string
	recorded, malformed bool
}

func readRecordCell(cell string) (c recordCell) {
	who, rest, _ := strings.Cut(cell, "@")
	c.who = strings.TrimSpace(who)
	rest, c.recorded = strings.CutPrefix(strings.TrimSpace(rest), recordedTree)
	rest, _, _ = strings.Cut(rest, "(")
	for _, f := range strings.Fields(rest) {
		if cr, ok := strings.CutPrefix(f, "cr:"); ok && c.cr == "" {
			c.cr = cr
		} else if record, ok := strings.CutPrefix(f, "rec:"); ok && c.record == "" {
			c.record = record
		} else {
			c.malformed = true
		}
	}
	return c
}

// recordGap is one way a record falls short, by the name reports carry.
type recordGap struct{ name, why string }

func (g *recordGap) Error() string { return g.name + ": " + g.why }

func short(name, format string, a ...any) error {
	return &recordGap{"witness-" + name, fmt.Sprintf(format, a...)}
}

// gapResults are the gaps that say more than that something could not be checked.
var gapResults = map[string]string{
	"witness-input-changed":              resultOldTree,
	"witness-input-set-changed":          resultOldTree,
	"witness-input-undeclared-at-record": resultOldTree,
	"witness-tool-changed":               resultOldTree,
	"witness-command-cell-mismatch":      resultError,
	"witness-command-changed":            resultError,
	"witness-expect-changed":             resultError,
	"witness-class-changed":              resultError,
	"witness-outcome-unparseable":        resultError,
	"witness-outcome-fail":               "fail",
}

// recorded judges a row's version 2 witness.
func (j *rowJudge) recorded(w *witness) (result, reason, revision string) {
	r := recordJudge{rowJudge: j, w: w, cell: readRecordCell(w.cells[5]), git: j.v.strict()}
	err := r.judge()
	if objectIDRe.MatchString(r.rec.commit) && r.landed {
		revision = r.rec.commit
	}
	if g := (*recordGap)(nil); errors.As(err, &g) {
		if result = gapResults[g.name]; result == "" {
			result = resultUnknown
		}
		return result, g.Error(), revision
	}
	j.landing = r.landing
	return resultPass, fmt.Sprintf("v2 witness record %s releases: change request %s verified, and every recorded digest equals the item's revision %s",
		r.cell.record[:shortSHALen], r.rec.text["cr"], r.at[:shortSHALen]), revision
}

type recordJudge struct {
	*rowJudge
	w       *witness
	cell    recordCell
	git     *gitReader
	at      string // the item's commit
	path    string // of the record
	rec     witnessRecord
	landed  bool // the landing was looked at, so what the record tells may be shown
	landing string
}

func (r *recordJudge) judge() error {
	if err := r.item(); err != nil {
		return err
	}
	if err := r.find(); err != nil {
		return err
	}
	r.landed = true
	if err := r.landedWith(); err != nil {
		return err
	}
	if err := r.aboutRow(); err != nil {
		return err
	}
	tree, ok := r.git.treeAt(r.at)
	if !ok {
		return short("unestablished", "the item's tree could not be listed")
	}
	if err := r.inputsHold(tree); err != nil {
		return err
	}
	return r.toolsHold()
}

func (r *recordJudge) item() error {
	no := func(format string, a ...any) error { return short("unestablished", format, a...) }
	if r.target == "" {
		return no("no item revision is known")
	}
	prefix, err := r.git.run("rev-parse", "--show-prefix")
	if err != nil {
		return no("the repository's toplevel could not be read")
	}
	if prefix = strings.TrimSpace(prefix); prefix != "" {
		return no("the evaluated tree is below its repository's toplevel (%s); v2 records are judged at the toplevel only", prefix)
	}
	if r.at = r.git.line("rev-parse", "--verify", "--quiet", "--end-of-options", r.target+"^{commit}"); r.at == "" {
		return no("the item's revision %s does not resolve to a commit", r.target)
	}
	return nil
}

// find reads the record the cell names.
func (r *recordJudge) find() error {
	switch {
	case r.cell.malformed:
		return short("record-mismatch", "the v2 Runner cell carries a token other than one cr: and one rec:")
	case r.cell.record == "":
		return short("record-missing", "the v2 cell names no record (rec:)")
	case !hexDigestRe.MatchString(r.cell.record):
		return short("record-mismatch", "the cell's rec:%s is not a full 64-hex record id", r.cell.record)
	}
	r.path = recordDir + r.id + "/" + r.cell.record + ".json"
	if r.foreign { // records are bound to this repository's storage only
		return short("unestablished", "the record %s could not be read at %s", r.path, r.at)
	}
	kind, raw, err := r.git.object(r.at + ":" + r.path)
	if err != nil && err != errNoObject {
		return short("unestablished", "the record %s could not be read at %s", r.path, r.at)
	}
	if err != nil || kind != "blob" {
		return short("record-missing", "%s is not in the item's revision", r.path)
	}
	rec, id, err := parseWitnessRecord(string(raw))
	if err != nil {
		return short("record-mismatch", "%s: %v", r.path, err)
	}
	if id != r.cell.record {
		return short("record-mismatch", "the record's canonical id is %s, the cell names %s", id, r.cell.record)
	}
	r.rec = rec
	return nil
}

var requestRe = regexp.MustCompile(`^[#!]?([0-9]+)$`)

// adders is the commit of the first-parent line that added each record.
func (g *gitReader) adders(tip string) (at map[string]string, ok bool) {
	out, err := g.run("-c", "core.quotePath=false", "log", "-z", "--first-parent", "--diff-merges=first-parent", "--diff-filter=A", "--no-renames",
		"--format=%H", "--name-only", "--end-of-options", tip, "--", recordDir)
	if err != nil {
		return nil, false
	}
	at = map[string]string{}
	commit := ""
	for _, f := range nulFields(out) {
		switch f = strings.TrimPrefix(f, "\n"); {
		case f == "":
		case objectIDRe.MatchString(f):
			commit = f
		case commit == "" || !strings.HasPrefix(f, recordDir):
			return nil, false
		case at[f] == "":
			at[f] = commit
		}
	}
	return at, true
}

// shallowEdge are the commits whose parents this clone lacks.
func (g *gitReader) shallowEdge() (string, bool) {
	file, err := g.run("rev-parse", "--git-path", "shallow")
	if err != nil {
		return "", false
	}
	if file = strings.TrimSpace(file); !filepath.IsAbs(file) {
		file = filepath.Join(g.root, file)
	}
	raw, err := os.ReadFile(file)
	return string(raw), err == nil || errors.Is(err, os.ErrNotExist)
}

// landedWith proves the record came to main in the change request it names, together with a change of the brief.
func (r *recordJudge) landedWith() error {
	g, cr := r.git, r.rec.text["cr"]
	lost := func(format string, a ...any) error { return short("unestablished", format, a...) }
	unproven := func(format string, a ...any) error { return short("cr-unverified", format, a...) }
	if in(r.cell.cr, "", "pending") || in(cr, "", "pending") {
		return short("cr-unbound", "the record's change request is %q and the cell's %q — a record binds only to a delivering change request, never to pending", cr, r.cell.cr)
	}
	if r.cell.cr != cr {
		return short("cr-mismatch", "the cell names cr:%s, the record cr:%s", r.cell.cr, cr)
	}
	m := requestRe.FindStringSubmatch(cr)
	if m == nil {
		return short("cr-unbound", "%q is not a change-request id", cr)
	}
	number := m[1]
	added, ok := g.adders(r.at)
	if !ok {
		return lost("the first-parent log of witness additions could not be read")
	}
	r.landing = added[r.path]
	at := r.landing
	if at == "" {
		return unproven("no first-parent commit on the item's history added %s", r.path)
	}
	refs, err := g.run("for-each-ref", "--format=%(refname)", "refs/replace/")
	replaced := strings.Fields(refs)
	if err != nil {
		return lost("the replace refs could not be listed")
	}
	if slices.Contains(replaced, "refs/replace/"+at) {
		return lost("replace ref: a refs/replace/ ref names the landing commit %s, so its parent shape is not judged", at)
	}
	edge, ok := g.shallowEdge()
	if !ok {
		return lost("the shallow boundary could not be read")
	}
	if slices.Contains(strings.Fields(edge), at) {
		return lost("shallow — the landing commit %s is at the clone's shallow boundary; fetch the full history", at)
	}
	land := g.commit(at)
	if land == nil {
		return lost("the landing commit %s could not be read", at)
	}
	for _, p := range land.parents {
		if slices.Contains(replaced, "refs/replace/"+p) {
			return lost("replace ref: a refs/replace/ ref names the landing commit's parent %s", p)
		}
		if g.commit(p) == nil {
			return lost("shallow — the landing commit's parent %s is not in the object store", p)
		}
	}
	_, raw, _ := g.object(at)
	_, message, _ := strings.Cut(string(raw), "\n\n")
	message = strings.ReplaceAll(message, "\r\n", "\n")
	i := slices.IndexFunc(landingForms, func(f landingForm) bool { return f.re.MatchString(message) })
	if i < 0 {
		return unproven("the commit %s that added the record lands in no recognised form (a fast-forward or rebase landing is verifiable only with --forge)", at)
	}
	form := landingForms[i]
	if named := form.re.FindStringSubmatch(message)[1]; named != number {
		return unproven("the landing commit %s names change request %s, not %s", at, named, number)
	}
	if len(land.parents) != form.parents {
		return unproven("the landing commit %s matches the %s form but has %d parent(s), not %d", at, form.name, len(land.parents), form.parents)
	}
	if form.parents == 2 {
		if g.at(g.commit(land.parents[0]), r.path) != "" {
			return unproven("the merge commit's first parent %s already holds the record", land.parents[0])
		}
		if g.at(g.commit(land.parents[1]), r.path) == "" {
			return unproven("the merge commit's second parent %s does not hold the record (the merge itself added it)", land.parents[1])
		}
	}
	if g.at(g.commit(land.parents[0]), r.rel) == g.at(land, r.rel) {
		return unproven("the landing commit %s does not change the citing brief %s", at, r.rel)
	}
	tip := g.mainTip()
	if tip == "" {
		return unproven("no default branch resolves (refs/remotes/origin/HEAD, refs/remotes/origin/main, main); run `git remote set-head origin --auto`")
	}
	line, err := g.run("rev-list", "--first-parent", "--end-of-options", tip)
	if err != nil {
		return lost("the default branch's first-parent history could not be read")
	}
	if !slices.Contains(strings.Fields(line), at) {
		return unproven("the landing commit %s is not on the default branch's first-parent history", at)
	}
	return nil
}

// aboutRow holds the record to the row that cites it and to the row the brief asks today.
func (r *recordJudge) aboutRow() error {
	rec, w, row := r.rec.text, r.w, r.row
	cell := func(i int) string { return strings.TrimSpace(w.cells[i]) }
	switch {
	case rec["brief"] != r.id || rec["row"] != row.ID:
		return short("record-replayed", "the record is for %s row #%s, cited from %s row #%s", rec["brief"], rec["row"], r.id, row.ID)
	case cell(2) != rec["result"] || cell(3) != rec["output_sha256"] || cell(4) != rec["date"]:
		return short("record-replayed", "the citing row's Result, output digest or Date differs from the record's")
	case textSum(w.command) != rec["command_sha256"]:
		return short("command-cell-mismatch", "the citing Evidence row's Command cell is not the command the record ran")
	case rec["runner"] != r.cell.who:
		return short("runner-mismatch", "the cell names %q, the record's runner is %q", r.cell.who, rec["runner"])
	case textSum(row.Command) != rec["command_sha256"]:
		return short("command-changed", "the Verify row's Command changed after the run")
	case textSum(row.Expect) != rec["expect_sha256"]:
		return short("expect-changed", "the Verify row's Expect changed after the run")
	case textSum(row.ClassCell) != rec["class_sha256"]:
		return short("class-changed", "the Verify row's Class changed after the run")
	}
	if r.original != "" {
		if expect, there := r.v.expectAt(r.original, r.rel, row.ID); !there {
			return short("unestablished", "the original acceptance definition for row #%s could not be read at revision %s", row.ID, r.original)
		} else if oneSpaced(expect) != oneSpaced(row.Expect) {
			return short("expect-changed", "the selected original Expect differs from the acceptance definition at revision %s", r.original)
		}
	}
	switch w.verdict {
	case resultPass:
	case stateFail:
		return short("outcome-fail", "the bound record records a failure")
	case "could-not-run":
		return short("outcome-could-not-run", "the bound record records could-not-run — the row produced no verdict")
	default:
		return short("outcome-unparseable", "the witness row's Result cell could not be parsed to a known state")
	}
	if row.ProseLed != "" {
		return short("prose-led", "%s", proseNote(row))
	}
	if rec["origin"] == "run" && rec["runner_class"] == "harness-container" && rec["network"] == "none" {
		return nil
	}
	reaches, readable := false, false
	if in(row.Shell, "", "sh") {
		reaches, readable = usesNetwork(strings.ReplaceAll(row.Command, `\|`, `|`), 0)
	}
	if !readable {
		return short("rerun-owed", "a host or back-filled run whose command the library cannot read")
	}
	if reaches {
		return short("rerun-owed", "a host or back-filled run whose command names a network tool")
	}
	return nil
}

// sameNames is whether a record names exactly the paths it must today.
func sameNames(required []string, recorded map[string]string, note string) error {
	for _, p := range required {
		if _, there := recorded[p]; !there {
			return short("input-undeclared-at-record", "%s", p+note)
		}
	}
	for _, p := range sortedPaths(recorded) {
		if !slices.Contains(required, p) {
			return short("input-set-changed", "%s", p+note)
		}
	}
	return nil
}

func (r *recordJudge) inputsHold(tree fileTree) error {
	declared, found, _ := declaredInputs(briefdoc.Section(r.bf.Body, "Context", true))
	scope := scopeDeclared
	if !found {
		scope = scopeWhole
	}
	if got := r.rec.text["scope"]; got != scope {
		return short("input-set-changed", "scope — the record is %s, the brief's declaration now gives %s", got, scope)
	}
	inputs, implicit := tree.heldPaths(declared)
	sets := r.rec.sets
	if err := sameNames(inputs, sets["inputs"], ""); err != nil {
		return err
	}
	if err := sameNames(implicit, sets["implicit"], ""); err != nil {
		return err
	}
	if err := sameNames(sortedPaths(sets["inputs"]), sets["attributes"], " (attributes)"); err != nil {
		return err
	}
	all := maps.Clone(sets["implicit"])
	maps.Copy(all, sets["inputs"])
	if found {
		if stray := undeclared(declared, r.row, tree.has); len(stray) > 0 {
			return short("input-undeclared", "%s — the Command names it, but `inputs:` does not declare it", stray[0])
		}
		for _, p := range r.rec.dirty {
			if _, held := all[p]; !held {
				return short("dirty-outside-inputs", "%s", p)
			}
		}
	}
	for _, p := range sortedPaths(all) {
		if all[p] == absentInput {
			return short("input-absent", "%s (recorded absent)", p)
		}
		if _, there := tree[p]; !there {
			return short("input-absent", "%s (missing at the item's revision)", p)
		}
	}
	for _, p := range sortedPaths(all) {
		switch tree[p].mode {
		case linkFile:
			return short("input-symlink", "%s — declare the link's target instead", p)
		case moduleFile:
			return short("unestablished", "%s is a submodule; its content is not in this repository's tree", p)
		}
	}
	for _, p := range sortedPaths(all) {
		if tree[p].id != all[p] {
			return short("input-changed", "%s", p)
		}
	}
	attrs, ok := r.git.attributes(r.at, inputs)
	if !ok {
		return short("unestablished", "the item's attributes could not be resolved")
	}
	for _, p := range inputs {
		if attributeSum(attrs[p]) != sets["attributes"][p] {
			return short("input-changed", "%s (attributes)", p)
		}
	}
	if !found && tree.sum() != r.rec.text["tree_digest"] {
		return short("input-changed", "whole tree — the tree digest differs")
	}
	return nil
}

// toolsHold compares the tools of the run with the ones the item pins.
func (r *recordJudge) toolsHold() error {
	if source := r.rec.text["tools_source"]; in(source, "none", "") {
		return short("rerun-owed", "the record's tools are unknown (tools_source %q)", source)
	}
	kind, raw, err := r.git.object(r.at + ":" + pinFile)
	if err != nil || kind != "blob" {
		return short("unestablished", "the pin file could not be read at the item's revision")
	}
	pins := toolPins(string(raw))
	tools := []string{"statusgen", "desk-tools", "harness"}
	if r.rec.text["runner_class"] == "host" {
		tools = tools[:2]
	}
	for _, tool := range tools {
		got, pin := r.rec.sets["tools"][tool], pins[tool]
		switch {
		case got == "":
			return short("rerun-owed", "the record does not name its %s", tool)
		case pin == "":
			return short("rerun-owed", "the recorded tool %s has no pin at the item's revision", tool)
		case pin != got:
			return short("tool-changed", "%s %s, pinned %s at the item's revision", tool, got, pin)
		}
	}
	return nil
}

// toolPins reads the few lines of the pin file that count: each tool's tag and the harness image's digest.
func toolPins(text string) map[string]string {
	pins, section := map[string]string{}, ""
	for _, l := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		bare := strings.TrimSpace(l)
		if bare == "" || bare[0] == '#' {
			continue
		}
		if l[0] != ' ' && l[0] != '\t' {
			name, _, _ := strings.Cut(bare, "#")
			section = strings.TrimSuffix(strings.TrimSpace(name), ":")
			continue
		}
		key, val, ok := strings.Cut(bare, ":")
		if !ok || strings.HasPrefix(l, "    ") || strings.HasPrefix(l, "\t\t") {
			continue
		}
		val, _, _ = strings.Cut(val, " #")
		if in(section+"."+key, "statusgen.tag", "desk-tools.tag", "harness.digest") {
			pins[section] = strings.Trim(strings.TrimSpace(val), `"'`)
		}
	}
	return pins
}

func (t fileTree) has(p string) (file, dir bool) {
	_, file = t[p]
	return file, !file && t.isDir(p)
}

// undeclared are the files of the tree a command names that the declaration leaves out.
func undeclared(declared []string, row VerifyRow, there func(string) (file, dir bool)) (stray []string) {
	words, err := inputWords(strings.ReplaceAll(row.Command, `\|`, `|`))
	if err != nil || !in(row.Shell, "", "sh") {
		return nil
	}
	literal := func(dir, word string) (string, bool) {
		if word == "" || strings.HasPrefix(word, "-") || strings.HasPrefix(word, "/") || strings.ContainsAny(word, "\\:*?[]=$") {
			return "", false
		}
		p := path.Join(dir, word)
		return p, !in(p, ".", "..") && !strings.HasPrefix(p, "../") && !covers(".git", p)
	}
	var named []string
	dir := ""
	isOp := func(i int) bool { return i < 0 || strings.HasPrefix(words[i], "\x00") }
	for i := 0; i < len(words); i++ {
		word := words[i]
		if isOp(i) {
			continue
		}
		if word == "cd" && i+2 < len(words) && !isOp(i+1) && words[i+2] == "\x00&&" && isOp(i-1) {
			i++
			if d, ok := literal(dir, words[i]); ok {
				dir = d
				addOnce(&named, d)
			}
			continue
		}
		word = strings.TrimSuffix(strings.TrimSuffix(word, "..."), "/")
		if p, ok := literal(dir, word); ok && word != "." {
			addOnce(&named, p)
		}
	}
	for _, p := range named {
		file, isDir := there(p)
		declares := func(d string) bool {
			return d == p || isDir && strings.HasPrefix(d, p+"/") || strings.HasSuffix(d, "/") && strings.HasPrefix(p+"/", d)
		}
		if (file || isDir) && !bookkeeping(p) && !slices.ContainsFunc(declared, declares) {
			stray = append(stray, p)
		}
	}
	return stray
}
