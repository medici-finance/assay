package board

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
)

// Coverage says of each brief whether its recorded runs release it at the commit checked out. A pass counts only while
// the row still asks the same question and nothing it could have read has changed since.

const (
	resultPass       = "pass"
	resultMissing    = "missing"
	resultError      = "error"
	resultUnknown    = "could-not-check"
	resultOldTree    = "wrong-revision"
	shortSHALen      = 12
	landingSearchMax = 1000
	boardSurface     = "docs/streams/** and STATUS.md"
)

// holdingOrder is which result a one-line answer names first.
var holdingOrder = []string{"fail", resultMissing, resultError, resultOldTree, resultUnknown}

var (
	readsTokenRe = regexp.MustCompile(`\s*\(reads (sha256:([0-9a-f]{64})|could-not-check: ((?:[^()]|\([^()]*\))*))\)`)
	treeTokenRe  = regexp.MustCompile(`^[0-9a-fA-F]{12,40}$`)
)

type claimWitness struct {
	Schema        int     `json:"schema"`
	Judgment      string  `json:"judgment"`
	Gap           string  `json:"gap,omitempty"`
	CR            string  `json:"cr,omitempty"`
	Record        string  `json:"record,omitempty"`
	Runner        string  `json:"runner"`
	Independent   bool    `json:"independent"`
	EvidenceActor string  `json:"evidence_actor"`
	LandingCR     *string `json:"landing_cr,omitempty"`
}

type claim struct {
	Claim    string        `json:"claim"`
	Kind     string        `json:"kind"`
	Result   string        `json:"result"`
	Revision string        `json:"revision,omitempty"`
	Released bool          `json:"released"`
	Reason   string        `json:"reason,omitempty"`
	Witness  *claimWitness `json:"witness,omitempty"`
	row      string        // the Verify row it is about
	latest   *witness
	landing  string // the commit that brought its version 2 record to main
}

type briefCoverage struct {
	BriefID  string  `json:"brief"`
	Released bool    `json:"released"`
	Schema   int     `json:"witness_schema_version,omitempty"`
	Claims   []claim `json:"claims"`
}

func (c briefCoverage) line() string {
	verdict := "held"
	if c.Released {
		verdict = "released"
	}
	out := fmt.Sprintf("%s %s %d", c.BriefID, verdict, len(c.Claims))
	for _, result := range holdingOrder {
		if i := slices.IndexFunc(c.Claims, func(cl claim) bool { return cl.Result == result }); i >= 0 {
			return out + " " + c.Claims[i].Claim + ": " + c.Claims[i].Reason
		}
	}
	return out
}

// refusal is why the brief is not released, claim by claim.
func (c briefCoverage) refusal() string {
	var reasons []string
	for _, cl := range c.Claims {
		if !cl.Released {
			reasons = append(reasons, fmt.Sprintf("%s (%s): %s", cl.Claim, cl.Result, cl.Reason))
		}
	}
	if len(reasons) == 0 {
		return "coverage is not released"
	}
	return "coverage is not released — " + strings.Join(reasons, "; ")
}

// Coverage prints every brief's answer.
func (v *View) Coverage() int {
	if err := v.open(true); err != nil {
		return failed(2, err)
	}
	all, paths := v.coverage()
	if v.JSON {
		for i := range all {
			v.witnessFields(&all[i], paths[all[i].BriefID])
		}
		return emitJSON(all)
	}
	for _, c := range all {
		fmt.Println(c.line())
	}
	return 0
}

// coverage judges every typed brief at HEAD, sorted by ID, with the file each came from.
func (v *View) coverage() (all []briefCoverage, paths map[string]string) {
	head := v.strict().line("rev-parse", "HEAD")
	byID := map[string]briefCoverage{}
	paths = map[string]string{}
	for _, s := range v.streams {
		for _, file := range v.briefPaths(s) {
			bf, err := v.brief(file)
			num, named := briefNum(file)
			if err != nil || bf == nil || !named {
				continue
			}
			id := s.Name + "/" + num
			byID[id], paths[id] = v.cover(id, bf, head[:min(len(head), shortSHALen)]), file
		}
	}
	all = []briefCoverage{}
	for _, id := range sortedPaths(byID) {
		all = append(all, byID[id])
	}
	return all, paths
}

func crossAttested(evidence string) bool {
	return slices.ContainsFunc(strings.Split(strings.ToLower(evidence), "\n"), func(line string) bool {
		return strings.Contains(line, "verification-attestation:") &&
			(strings.Contains(line, "source-repo=") || strings.Contains(line, "tracking-source="))
	})
}

// cover judges one brief's Verify rows against a revision.
func (v *View) cover(id string, bf *BriefFile, revision string) briefCoverage {
	defer v.readSets().went.drop()
	out := briefCoverage{BriefID: id, Released: true}
	plan, refusal := v.acceptance(bf)
	if refusal != "" {
		out.Claims = append(out.Claims, claim{Claim: "protected acceptance definition", Kind: "command", Result: resultUnknown, Reason: refusal})
		plan.Verify = bf.Verify
	}
	evidence, rows := evidenceRows(plan.Evidence), compileRows(plan.Verify)
	on, tracking, foreign := v, "", false
	if crossAttested(bf.Evidence) {
		switch at, a, tip, err := v.deliveredElsewhere(bf, rows); {
		case err != nil:
			out.Claims = []claim{{Claim: "protected acceptance definition", Kind: "command", Result: resultUnknown, Reason: "cross-repository coverage: " + err.Error()}}
		default:
			on, tracking, revision, foreign = at, a.tracking, tip, true
			if plan.Original == "" {
				plan.Original = tracking
			}
		}
	}
	for _, row := range rows {
		c := claim{Claim: fmt.Sprintf("Verify row #%s: %s", row.ID, row.Command), Kind: "command", row: row.ID, latest: lastWitness(evidence[row.ID])}
		j := rowJudge{v: on, asks: v, id: id, row: row, bf: bf, rel: v.rel(bf.Path), target: revision, original: cmp.Or(plan.Revisions[row.ID], plan.Original), tracking: tracking, foreign: foreign,
			manifest: v.manifests[id]}
		c.Result, c.Reason, c.Revision = j.judge(c.latest)
		if foreign && c.latest != nil && setDigest(c.latest.cells[5]) != "" {
			c.Reason += "; the read-set token is " + noRecorder + ", so the row is judged as it is without one"
		}
		c.Released, c.landing = c.Result == resultPass, j.landing
		out.Claims = append(out.Claims, c)
	}
	out.Claims = append(out.Claims, v.bindings[id].owed(rows, revision)...)
	if len(out.Claims) == 0 {
		out.Claims = []claim{{Claim: "mandatory claims", Kind: "command", Result: resultMissing, Reason: "brief declares no Verify rows and binds no pattern node — nothing to release against"}}
	}
	for _, c := range out.Claims {
		out.Released = out.Released && c.Released
	}
	return out
}

// rowJudge judges one Verify row's latest witness at a target revision.
type rowJudge struct {
	v                *View // the checkout the rows ran in
	asks             *View // the one that keeps the brief
	id               string
	row              VerifyRow
	bf               *BriefFile
	rel              string // the brief's path from the root
	target, original string
	inputs           []string // the only paths the command can have read, when its text tells
	why              string   // why that is not known
	declared         []string
	manifest         *manifest
	deps             []claimDep // the manifest's for this row
	landing          string
	set              *tracedSet
	foreign          bool   // delivered in another repository
	tracking         string // and the commit of this one its brief was read at
}

func (j *rowJudge) judge(w *witness) (result, reason, revision string) {
	if w == nil {
		return resultMissing, "no execution witness in Evidence — run `statusgen verifyrun --brief <path>`", ""
	}
	tree := w.tree()
	switch {
	case tree == recordedTree:
		return j.recorded(w)
	case strings.HasPrefix(tree, "["):
		return resultUnknown, "witness-schema-unknown: " + fmt.Sprintf("the Runner cell's marker %s names no witness schema this reader knows", tree), ""
	case w.command != oneSpaced(j.row.Command):
		return resultError, "the witness records a different command than the Verify row now carries — its acceptance definition changed after it was run, so the recorded result proves nothing about the row as it stands today", ""
	}
	verdict, credit := w.verdict, ""
	if verdict == "fail" && w.cleanOnForge(j.row) {
		verdict, credit = resultPass, w.cleanLint()+"; "
	}
	switch verdict {
	case "fail":
		return "fail", "the witness records a failure", tree
	case "could-not-run":
		return resultUnknown, "the witness records could-not-run — the row produced no verdict", tree
	case resultPass:
		if result, reason = j.passed(w, tree); result == resultPass {
			reason = credit + reason
		}
		return result, reason, tree
	}
	return resultError, "the witness row's Result cell could not be parsed to a known state", tree
}

func shownRevision(rev string) string {
	if rev == "" {
		return "(none recorded)"
	}
	return rev
}

func cleanTree(token string) string {
	return strings.TrimSuffix(strings.TrimSuffix(token, "+dirty"), "+unknown")
}

// passed says whether a recorded pass still counts.
func (j *rowJudge) passed(w *witness, tree string) (result, reason string) {
	if j.row.ProseLed != "" {
		return resultUnknown, proseNote(j.row)
	}
	if j.set, reason = j.readSet(w, tree); reason != "" {
		return resultUnknown, reason
	}
	exact, fits, detail := j.fits(tree)
	if fits == unsettled {
		if detail != "" {
			return resultUnknown, fmt.Sprintf("the witness ran at %s and cannot be reused at the item's revision %s: %s — a passing result is never credited while its dependencies cannot be established", shownRevision(tree), shownRevision(j.target), detail)
		}
		return resultUnknown, fmt.Sprintf("the witness's revision could not be corroborated against the item's revision (witness=%s, item=%s) — a passing result is never credited without knowing which revision it ran at", shownRevision(tree), shownRevision(j.target))
	}
	if fits == differs {
		reason = fmt.Sprintf("witness ran at revision %s, the item's revision is %s", tree, j.target)
		if detail != "" {
			reason += "; " + detail + ", so the old result cannot release the new revision"
		}
		return resultOldTree, reason
	}
	base := cleanTree(tree)
	asked := base
	if j.original != "" {
		asked = j.original
	}
	expect, there := j.asks.expectAt(asked, j.rel, j.row.ID)
	same := oneSpaced(expect) == oneSpaced(j.row.Expect)
	switch {
	case !there && j.original != "":
		return resultUnknown, fmt.Sprintf("the original acceptance definition for row #%s could not be read at revision %s", j.row.ID, asked)
	case !there:
		return resultUnknown, fmt.Sprintf("the Verify row #%s could not be read as it stood at the witness's revision %s (no git history, or the brief or that row did not exist there) — a pass is never credited without confirming the witness answered the question the row asks today; commit the row, then re-run the check", j.row.ID, shownRevision(base))
	case !same && j.original != "":
		return resultError, fmt.Sprintf("the selected original Expect differs from the acceptance definition at revision %s", asked)
	case !same:
		return resultError, "the row's Expect text changed after the witness ran — its acceptance definition changed, so the recorded result proves nothing about the row as it stands today"
	}
	result, reason, seen := j.fingerprints(tree)
	if result != "" {
		return result, reason
	}
	if seen > 0 {
		detail += fmt.Sprintf("; %d policy, build or environment fingerprint(s) unchanged", seen)
	}
	if exact {
		return resultPass, "witness matches the row and passed" + detail
	}
	return resultPass, fmt.Sprintf("witness ran at %s and is reused at %s: %s; the receipt keeps revision %s", tree, j.target, detail, tree)
}

type fit int

const (
	applies fit = iota
	differs
	unsettled
)

// fits says whether what ran at one tree speaks for the target, and exactly there or by argument.
func (j *rowJudge) fits(tree string) (exact bool, f fit, detail string) {
	w, t := cleanTree(tree), cleanTree(j.target)
	j.declared = declaredEntries(nil, j.bf.DeclaredRaw)
	if j.manifest != nil {
		j.scope()
	}
	if !treeTokenRe.MatchString(w) || !treeTokenRe.MatchString(t) {
		return false, unsettled, ""
	}
	if n := min(len(w), len(t)); strings.EqualFold(w[:n], t[:n]) {
		return true, applies, ""
	}
	var err error
	if j.manifest != nil {
	} else if j.inputs, err = commandInputs(j.row); err != nil {
		j.why = "no dependency manifest, and the row's inputs cannot be derived from its command (" + err.Error() + ")"
	}
	noun := "the witness's tree"
	if edits := strings.TrimPrefix(tree, w); edits != "" {
		j.set = nil
		noun = "the witness's base commit (not the uncommitted edits its " + edits + " token marks)"
		if j.inputs != nil {
			j.inputs, j.why = nil, "no dependency manifest, and the witness ran on a working tree with uncommitted edits ("+edits+"), whose tree no commit holds, so the landing check cannot stand behind a scope narrowed to the row's derived inputs"
		}
	}
	f, detail = j.compare(w, t, noun)
	return false, f, detail
}

const notInClone = "is not in this clone, or is an ambiguous abbreviation"

// commitNamed resolves a token that must spell an object id, not a ref.
func (v *View) commitNamed(token string) (full, why string) {
	id := v.strict().line("rev-parse", "--verify", "--quiet", "--end-of-options", token)
	if id == "" {
		return "", notInClone
	}
	if !strings.HasPrefix(id, strings.ToLower(token)) {
		return "", fmt.Sprintf("resolves through a ref name to %s rather than as an object id, so it does not name the object it spells", id)
	}
	if full = v.strict().line("rev-parse", "--verify", "--quiet", "--end-of-options", token+"^{commit}"); full == "" {
		return "", "names a git object that is not a commit"
	}
	return full, ""
}

// compare asks what changed between the witness's commit and the target, and whether that tree ever landed.
func (j *rowJudge) compare(witnessed, target, noun string) (fit, string) {
	v := j.v
	if v.strict().line("rev-parse", "--git-dir") == "" {
		return differs, ""
	}
	t, why := v.commitNamed(target)
	if why != "" {
		return unsettled, fmt.Sprintf("the item's revision %s %s", target, why)
	}
	w, why := v.commitNamed(witnessed)
	if why == notInClone {
		why += " (a squash merge discards the branch commit a witness names; fetch it, e.g. the pull request's head ref), so the tree the check ran against cannot be compared"
	}
	if why != "" {
		return unsettled, fmt.Sprintf("the witness's commit %s %s", witnessed, why)
	}
	switch v.strict().line("rev-parse", "--is-shallow-repository") {
	case "false":
	case "":
		return unsettled, "whether this clone is shallow could not be read (git rev-parse failed)"
	default:
		return unsettled, "this clone is shallow, so the history between the witness and the item's revision cannot all be read; fetch the full history"
	}
	bases, err := v.strict().run("merge-base", "--all", "--end-of-options", w, t)
	if none := (*exec.ExitError)(nil); errors.As(err, &none) && none.ExitCode() == 1 {
		return differs, fmt.Sprintf("the witness's commit %s shares no history with the item's revision %s (no common ancestor), so it is not a witness for this work", witnessed, target)
	}
	if err != nil {
		return unsettled, "the witness's commit and the item's revision could not be related (git merge-base failed)"
	}
	if j.set != nil {
		if f, detail, ok := j.bySet(w, t, strings.Fields(bases)); ok {
			return f, detail
		}
	}
	if j.inputs != nil {
		if why = j.widen(w, t); why != "" {
			return unsettled, why
		}
	}
	if j.inputs == nil {
		at := w
		if j.foreign {
			at = j.tracking
		}
		raw, err := j.asks.git.show(at, "./"+j.rel)
		var then []string
		if err == nil {
			_, then = contextFiles(briefBody(string(raw)))
			j.declared = declaredEntries(j.declared, then)
		}
		j.rescope(err == nil, len(then) > 0, w, t)
	}
	changed, ok := v.changedBetween(w, t)
	if !ok {
		return unsettled, "the witness's tree and the item's could not be compared (git diff failed)"
	}
	if i := slices.IndexFunc(changed, j.speaksFor); i >= 0 {
		reach := j.why + ", so the witness speaks for every path outside " + boardSurface
		if j.inputs != nil {
			reach = "the row's command reads only " + strings.Join(j.inputs, ", ") + " (derived from its text)"
		} else if j.why == "" {
			reach = "a complete dependency manifest scopes the witness to " + strings.Join(j.declared, ", ")
		}
		return differs, fmt.Sprintf("%s differs between the witness's tree and the item's and the witness speaks for it (%s)", changed[i], reach)
	}
	at, why := v.landedAs(w, t, strings.Fields(bases))
	if why != "" {
		return unsettled, why
	}
	if at == "" {
		return differs, fmt.Sprintf(notLanded, target)
	}
	detail := "no path outside " + boardSurface + " differs between the witness's tree and the item's (" + j.why + ", so that whole surface is the input)"
	if j.inputs != nil {
		detail = "none of the paths the row's command reads (" + strings.Join(j.inputs, ", ") + "; derived from its text) differs between the witness's tree and the item's"
	} else if j.why == "" {
		detail = "applicability derived from a complete dependency manifest: none of " + strings.Join(j.declared, ", ") +
			" differs between the witness's tree and the item's"
	}
	return applies, fmt.Sprintf("%s; %s landed at %s", detail, noun, at[:shortSHALen])
}

func bookkeeping(p string) bool { return p == "STATUS.md" || strings.HasPrefix(p, "docs/streams/") }

// verifyWritten is whether recording a run rewrites the path.
func verifyWritten(p string) bool {
	return p == "STATUS.md" || slices.ContainsFunc([]string{"verify-outcomes*.jsonl", "*/README.md", "*/brief-*.md"}, func(pattern string) bool {
		ok, _ := path.Match("docs/streams/"+pattern, p)
		return ok
	})
}

func covers(in, p string) bool { return p == in || strings.HasPrefix(p, in+"/") }

// speaksFor is whether the witness's result could hang on a changed path.
func (j *rowJudge) speaksFor(p string) bool {
	switch {
	case p == j.rel:
		return false
	case j.inputs != nil:
		return slices.ContainsFunc(j.inputs, func(in string) bool { return covers(in, p) })
	case j.why != "" && !bookkeeping(p):
		return true
	case verifyWritten(p):
		return false
	}
	return slices.ContainsFunc(j.declared, func(d string) bool { return declares(d, p) })
}

// declares is whether a declared path, directory or pattern takes a path in.
func declares(d, p string) bool {
	if dir := strings.TrimSuffix(d, "/"); dir != "" && covers(dir, p) {
		return true
	}
	for q := p; !in(q, "", ".", "/"); q = path.Dir(q) {
		if ok, _ := path.Match(d, q); ok {
			return true
		}
	}
	return false
}

func declaredEntries(have, more []string) []string {
	for _, d := range more {
		d = strings.TrimPrefix(strings.TrimSpace(d), "./")
		if dir, ok := strings.CutSuffix(d, "/**"); ok && !strings.Contains(dir, "**") {
			d = dir + "/"
		}
		if d != "" {
			addOnce(&have, d)
		}
	}
	return have
}

// expectAt is a Verify row's Expect as a revision's brief had it.
func (v *View) expectAt(rev, rel, id string) (string, bool) {
	rows := once(v, "verify rows "+rev+":"+rel, func() []VerifyRow {
		raw, err := v.strict().show(rev, "./"+rel)
		if err != nil {
			return nil
		}
		return compileRows(briefdoc.Section(briefBody(string(raw)), "Verify", true))
	})
	i := slices.IndexFunc(rows, func(r VerifyRow) bool { return r.ID == id })
	if i < 0 {
		return "", false
	}
	return rows[i].Expect, true
}

// changedBetween lists the paths two commits differ in, in git's order; ok is false when a tree cannot be read.
func (v *View) changedBetween(a, b string) (changed []string, ok bool) {
	type result struct {
		changed []string
		ok      bool
	}
	r := once(v, "diff "+a+" "+b, func() (r result) {
		x, y := v.strict().commit(a), v.strict().commit(b)
		if x == nil || y == nil {
			return r
		}
		r.ok = !v.strict().damaged(func() { v.strict().differing(x.tree, y.tree, "", func(p string) { r.changed = append(r.changed, p) }) })
		slices.Sort(r.changed)
		return r
	})
	return r.changed, r.ok
}

// differing visits every path that is not the same file in two trees; "" is the empty tree.
func (g *gitReader) differing(a, b, under string, visit func(string)) {
	if a == b {
		return
	}
	var x, y map[string]treeEntry
	if a != "" {
		x = g.entries(a)
	}
	if b != "" {
		y = g.entries(b)
	}
	all := func(e treeEntry, name string, was bool) {
		if e.dir && was {
			g.differing(e.id, "", under+name+"/", visit)
		} else if e.dir {
			g.differing("", e.id, under+name+"/", visit)
		} else {
			visit(under + name)
		}
	}
	for name, e := range x {
		n, there := y[name]
		switch {
		case !there || e.dir != n.dir:
			all(e, name, true)
		case e.dir:
			g.differing(e.id, n.id, under+name+"/", visit)
		case e != n:
			visit(under + name)
		}
	}
	for name, n := range y {
		if e, there := x[name]; !there || e.dir != n.dir {
			all(n, name, false)
		}
	}
}

// sameCode is whether two trees hold the same files outside the board's own.
func (g *gitReader) sameCode(a, b string) bool {
	if a == b {
		return true
	}
	x, y := maps.Clone(g.entries(a)), maps.Clone(g.entries(b))
	if x["docs"].dir && y["docs"].dir {
		p, q := maps.Clone(g.entries(x["docs"].id)), maps.Clone(g.entries(y["docs"].id))
		for _, m := range []map[string]treeEntry{p, q} {
			if m["streams"].dir {
				delete(m, "streams")
			}
		}
		if !maps.Equal(p, q) {
			return false
		}
		delete(x, "docs")
		delete(y, "docs")
	}
	if x["STATUS.md"].dir || y["STATUS.md"].dir || x["docs"].dir != y["docs"].dir {
		same := true
		g.differing(a, b, "", func(p string) { same = same && bookkeeping(p) })
		return same
	}
	delete(x, "STATUS.md")
	delete(y, "STATUS.md")
	return maps.Equal(x, y)
}

// landedAs finds a commit of the target's history, the merge bases on, whose code is the witness's.
func (v *View) landedAs(w, t string, bases []string) (at, why string) {
	type result struct{ at, why string }
	r := once(v, "landed "+w+" "+t, func() (r result) {
		tree := v.strict().commit(w).tree
		search := func(ids []string) bool {
			for _, id := range ids {
				same, c := false, v.strict().commit(id)
				if c == nil || v.strict().damaged(func() { same = v.strict().sameCode(tree, c.tree) }) {
					r.why = "the witness's tree could not be compared with " + id + " (git diff failed)"
				}
				if same {
					r.at = id
				}
				if r.at+r.why != "" {
					return true
				}
			}
			return false
		}
		if search(append(slices.Clone(bases), t)) {
			return r
		}
		args := []string{"rev-list", fmt.Sprintf("--max-count=%d", landingSearchMax+1), "--end-of-options", t}
		for _, b := range bases {
			args = append(args, "^"+b)
		}
		out, err := v.strict().run(args...)
		more := strings.Fields(out)
		switch {
		case err != nil:
			r.why = "the commits between the witness and the item's revision could not be listed (git rev-list failed)"
		case len(more) > landingSearchMax:
			r.why = fmt.Sprintf("more than %d commits lie between the witness's merge base and the item's revision, past the bound this search compares", landingSearchMax)
		default:
			search(more)
		}
		return r
	})
	return r.at, r.why
}

// CoverageReplay prints one brief's answer at HEAD and at an ancestor of it.
func (v *View) CoverageReplay(id, revision string) int {
	fail := func(text string) int {
		fmt.Fprintln(os.Stderr, "statusgen: coverage replay:", text)
		return 2
	}
	stream, num, ok := strings.Cut(id, "/")
	if !ok || stream == "" || num == "" || strings.Trim(num, "0123456789") != "" || strings.Contains(id, ":") {
		return fail("--brief must be in <stream>/<NN> form")
	}
	if !objectIDRe.MatchString(revision) {
		return fail("--coverage-replay-at requires a full local commit SHA")
	}
	head := v.strict().line("rev-parse", "--verify", "--quiet", "--end-of-options", "HEAD^{commit}")
	if head == "" {
		return fail("checkout HEAD could not be read")
	}
	if v.strict().line("rev-parse", "--verify", "--quiet", "--end-of-options", revision+"^{commit}") != revision {
		return fail("replay commit does not resolve to that commit in local history")
	}
	if !v.isAncestor(revision, head) {
		return fail("replay commit must exist in local history and be an ancestor of checkout HEAD")
	}
	if err := v.open(false); err != nil {
		return fail(err.Error())
	}
	var found []string
	for _, s := range v.streams {
		if s.Name == stream {
			found = slices.DeleteFunc(v.briefPaths(s), func(p string) bool { n, ok := briefNum(p); return !ok || n != num })
		}
	}
	if len(found) == 0 {
		return fail("brief not found in the checkout")
	}
	if len(found) > 1 {
		return fail("brief resolves to multiple files")
	}
	bf, err := v.brief(found[0])
	if err != nil || bf == nil {
		return fail("brief could not be read as structured coverage input")
	}
	if crossAttested(bf.Evidence) {
		return fail("cross-repository Evidence requires a separate source revision")
	}
	type side struct {
		Revision string        `json:"revision"`
		Coverage briefCoverage `json:"coverage"`
	}
	at := func(rev string) side { return side{rev, v.cover(id, bf, rev)} }
	now, then := at(head), at(revision)
	if v.JSON {
		return emitJSON(struct {
			Advisory bool `json:"advisory"`
			Head     side `json:"head"`
			Replay   side `json:"replay"`
		}{true, now, then})
	}
	fmt.Print("Coverage replay uses the checkout's Verify and Evidence sections. Results are advisory and grant no closure credit.\n")
	for i, s := range []side{now, then} {
		fmt.Printf("%s %s  %s\n", []string{"HEAD", "Replay"}[i], s.Revision, s.Coverage.line())
		for _, c := range s.Coverage.Claims {
			fmt.Printf("  %s  %s  %s\n", c.Claim, c.Result, c.Reason)
		}
	}
	return 0
}
