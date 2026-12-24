package main

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/outcome"
	"github.com/medici-finance/assay/rebuild/internal/verifier"
)

// record is an outcome record on its way to the branch.
type record struct {
	outcome.Submission // as it was handed in
	final              outcome.Record
	receipt            outcome.Receipt // of final
	target             string
}

func (r *record) change() update { return update{path: r.target, new: r.final.Canonical()} }

// outcome lands a record of how a verification ended, with the board's flip when that is asked for too.
func (l *landing) outcome(f *flags) error {
	if l.root != "" && (!filepath.IsAbs(f.record) || within(l.root, f.record)) {
		return kit.Refused("refused: with --root, --outcome-record must be an absolute file OUTSIDE --root (the verifier home; a record inside it " +
			"refuses admission) — write it to the dispatcher-named outcome directory from the verifier prompt; got " + f.record)
	}
	raw, err := os.ReadFile(f.record)
	if err != nil {
		return kit.Unverifiable("cannot read --outcome-record "+f.record, err)
	}
	r := &record{}
	if r.Submission, err = outcome.Submit(raw, f.flip); err != nil {
		return err
	}
	r.final, r.target = r.Record, r.Target
	l.recheck("the local --outcome-record "+f.record, func() error {
		again, err := os.ReadFile(f.record)
		if err != nil {
			return kit.Unverifiable("cannot re-read it", err)
		}
		if !bytes.Equal(again, raw) {
			return errMoved
		}
		return nil
	})
	if err := l.admit(r.target); err != nil {
		return err
	}
	if tier := trim(l.receipt.Binding.Tier); tier != "" {
		if given, has := r.Fields["verifier_tier"]; has && r.VerifierTier != tier {
			return kit.Refusedf("refused: verifier_tier %s disagrees with the admitted run's tier %q", trim(string(given)), tier)
		}
	}
	if err := l.join(r, f.flip); err != nil {
		return err
	}
	if err := l.checkIdentity(); err != nil {
		return err
	}
	root := l.receipt.EvidenceRoot(l.root)
	if err := l.prepare(root); err != nil {
		return err
	}
	derived, err := l.completed(l.at, r.final.Raw, root, l.branch)
	if err != nil {
		return err
	}
	if err := l.rewrite(r, derived, "derived", "outcome record"); err != nil {
		return err
	}
	if r.receipt, err = outcome.DecodeReceipt(r.final.Raw); err != nil {
		return err
	}
	if r.receipt.FailedOrHeld() || r.receipt.Schema == outcome.ReceiptSchema {
		if err := r.receipt.CheckComplete(r.Fields); err != nil {
			return err
		}
	}
	if there, err := l.alreadyRecorded(r, root, f.flip); there || err != nil {
		return err
	}
	return l.landRecord(r, root, f)
}

// rewrite takes new content for the record, which must stay in its place.
func (l *landing) rewrite(r *record, raw []byte, how, what string) error {
	refuse := func(why string, err error) error { return kit.Refused("refused: " + why + err.Error()) }
	if !bytes.Equal(raw, r.final.Raw) {
		next, err := outcome.Parse(raw)
		if err != nil {
			return refuse(how+" outcome record: ", err)
		}
		target, err := next.Path()
		if err != nil {
			return refuse("cannot name the "+how+" "+what+": ", err)
		}
		if err := outcome.CheckPath(target); err != nil {
			return refuse(how+" "+what+" target failed the path-prefix guard: ", err)
		}
		if how == "derived" && !sameSlot(r.target, target) {
			return kit.Refused("refused: the derived outcome record moved from " + r.target + " to " + target)
		}
		r.final, r.target = next, target
	}
	brief, ts := r.Record.Brief, r.Record.TS
	if r.final.Brief != brief {
		return kit.Refusedf("refused: the rewritten --outcome-record names brief %q, not the admitted %q", r.final.Brief, brief)
	}
	if r.final.TS != ts {
		return kit.Refusedf("refused: the rewritten --outcome-record carries ts %q, not the checked %q", r.final.TS, ts)
	}
	if err := l.receipt.CheckTarget(r.target); err != nil {
		return kit.Refused("refused: the --outcome-record's final target " + r.target + " is not bound to the admitted run: " + err.Error())
	}
	if n := len(r.final.Canonical()); n > maxRecord {
		return kit.Refusedf("refused: outcome record exceeds %d bytes (%d)", maxRecord, n)
	}
	return nil
}

// sameSlot reports two records of one brief.
func sameSlot(a, b string) bool {
	number := func(p string) string {
		n, _, _ := strings.Cut(path.Base(p), "-")
		return n
	}
	return path.Dir(a) == path.Dir(b) && number(a) == number(b)
}

// completed turns a failed or held record into a receipt that says when to verify again.
func (l *landing) completed(s site, raw []byte, root, ref string) ([]byte, error) {
	r, err := outcome.DecodeReceipt(raw)
	if err != nil {
		return nil, err
	}
	if !r.FailedOrHeld() {
		return raw, nil
	}
	if r.Schema == outcome.ReceiptSchema {
		return raw, r.Check()
	}
	b := l.receipt.Binding
	brief, source, use, failed := b.Brief, b.TrackingSource, "the outcome receipt's landed brief", ""
	if b.Version != 2 {
		root = orHere(root)
		stream, number, err := outcome.SplitBrief(r.Brief)
		if err != nil {
			return nil, kit.Refused("refused: brief key " + r.Brief + " is invalid: " + err.Error())
		}
		if brief, err = localBrief(root, stream, number); err != nil {
			return nil, kit.Unverifiable("cannot resolve the brief file for "+r.Brief+" under "+root, err)
		}
		source, use, failed = b.Source, "the receipt's brief revision", "cannot read "+brief+" on "+ref+" to hash the receipt's brief revision"
	}
	held, err := s.read(brief, ref, use, true, failed)
	if err != nil {
		return nil, err
	}
	if b.Version != 2 {
		if len(source) != 40 {
			return nil, kit.Refused("refused: outcome receipt needs its admitted observation commit")
		}
		if _, err := hex.DecodeString(source); err != nil {
			return nil, kit.Refused("refused: outcome observation revision is not a full commit SHA")
		}
	}
	tree, err := treeAt(root, source)
	if err != nil {
		return nil, err
	}
	in, err := b.Landing(held.Content, kit.ReleaseTagOrDev())
	if err != nil {
		return nil, err
	}
	in.BriefPath = brief
	return outcome.Build(raw, in, tree)
}

// alreadyRecorded looks for the record on the branch, where one is never changed.
func (l *landing) alreadyRecorded(r *record, root string, flips bool) (bool, error) {
	c := r.change()
	held, err := l.at.read(c.path, l.branch, "whether the outcome record is already recorded", true, "")
	if err != nil {
		if forge.NotFound(err) {
			err = nil
		}
		return false, err
	}
	if !held.Exists {
		return false, nil
	}
	if !bytes.Equal(held.Content, c.new) {
		return false, kit.Refused("refused: " + c.path + " already exists on " + l.branch + " with DIFFERENT bytes — verify-outcome records are immutable; " +
			"a correction is a new record (a fresh ts/digest), never an edit of an existing one")
	}
	if flips {
		c.old, c.exists = held.Content, true
		tree, err := l.pin(orHere(root), c)
		if err != nil {
			return false, err
		}
		defer tree.remove()
		if _, err := l.child.closure(tree.root, r.final.Brief); err != nil {
			return false, err
		}
	}
	l.noop = true
	return true, l.say(fmt.Sprintf("noop: %s already recorded on %s (sha %s)", c.path, l.branch, short(held.SHA)))
}

func (l *landing) landRecord(r *record, root string, f *flags) error {
	c, home := r.change(), orHere(root)
	tree, err := l.landed(root, c)
	if err != nil {
		return err
	}
	defer tree.remove()
	ref := tree.ref(l.branch)
	if err := l.fetchEvidence(root, r.receipt.SHA); err != nil {
		return err
	}
	bound := func(s site) error {
		if f.only {
			return l.onlyOutcome(s, tree, r)
		}
		if _, stated := r.withheld(); stated {
			return kit.Refused("refused: the outcome record states " + withheldKey + " but was not landed with --outcome-only; every other outcome " +
				"record names its landed Evidence")
		}
		return l.namesEvidence(s, root, ref, r.receipt.SHA)
	}
	observed := func(s site) error { return l.describesRun(s, root, ref, r.receipt) }
	if err := bound(l.at); err != nil {
		return err
	}
	if err := observed(l.at); err != nil {
		return err
	}
	if tree.head == "" {
		l.recheck("the outcome record's Evidence binding", func() error { return bound(l.fresh) })
		l.recheck("the outcome record's observation binding", func() error { return observed(l.fresh) })
	}
	if err := l.scanned(c.path, c.new, c.new); err != nil {
		return err
	}
	if err := l.checkVisibility(); err != nil {
		return err
	}
	l.digest = kit.Sha256Hex(c.new)
	if err := l.renew(); err != nil {
		return err
	}
	d := delivery{in: forge.WriteFileInput{File: c.path, Branch: l.branch, Content: c.new, ExpectedHead: tree.head},
		what: "Verify-outcome record for `" + r.final.Brief + "`", flips: f.flip}
	subject, mode, does := "Evidence: verify-outcome record for ", "outcome record", "create "+c.path
	if f.only {
		mode = "outcome-only record"
	}
	if f.flip {
		if d.in, err = l.pairFlip(tree, c, r); err != nil {
			return err
		}
		d.files = d.in.File + " and " + c.path
		subject, mode, does = "Evidence: verified transition and outcome for ", "atomic verified flip and outcome record", "write "+d.files
	} else if err := l.checkRecord(home, tree, c); err != nil {
		return err
	}
	if r.receipt.Schema == outcome.ReceiptSchema {
		if err := l.renew(); err != nil {
			return err
		}
		if err := l.at.checkReceipt(home, ref, r.receipt); err != nil {
			return err
		}
	}
	signed, err := l.signature()
	if err != nil {
		return err
	}
	if l.dry {
		l.noop = true
		l.detail = fmt.Sprintf("dry-run: would %s on %s via conditional forge write for %s (%s, sha256 %s)", does, l.branch, l.slug, mode, l.digest)
		l.plan(does, l.destination(c.path, c.new)+" ("+mode+" for "+r.final.Brief+")", "; sha256 "+l.digest)
		return nil
	}
	if err := l.open(); err != nil {
		return err
	}
	d.in.Message = subject + r.final.Brief + signed
	return l.deliver(d)
}

func (l *landing) checkRecord(home string, tree landedTree, c update) error {
	if err := l.guardVerified(home, tree, c); err != nil {
		return err
	}
	added, err := l.child.lintChange(tree.root, c)
	if err != nil {
		return err
	}
	if err := refuseAdded(c, home, added); err != nil {
		return err
	}
	return l.child.gateVerified(tree.root, c)
}

// pairFlip has statusgen write the board on which the brief is verified, to land in one commit with the record.
func (l *landing) pairFlip(tree landedTree, c update, r *record) (in forge.WriteFileInput, err error) {
	if tree.head == "" {
		return in, kit.Unverifiable("a verified flip requires an exact landed parent", nil)
	}
	runner, ok := kit.RoleAppLogin(role)
	if !ok {
		return in, kit.Unverifiable("a verified flip requires a bound verifier identity", nil)
	}
	b, brief := l.receipt.Binding, r.final.Brief
	plan, err := l.child.planFlip(tree.root, brief, b.Source, runner, l.receipt.EvidenceLine(), c.new)
	if err != nil {
		return in, err
	}
	readme := path.Join(path.Dir(b.Brief), "README.md")
	if plan.Readme != readme || len(plan.Updated) == 0 {
		return in, kit.Unverifiable("statusgen plan did not name the admitted brief's board", nil)
	}
	if err := refuseLinked(tree.root, readme); err != nil {
		return in, err
	}
	held, err := l.at.read(readme, tree.head, "the verified flip's pinned board", false, "")
	if err != nil {
		return in, err
	}
	local, err := os.ReadFile(filepath.Join(tree.root, filepath.FromSlash(readme)))
	if err != nil {
		return in, kit.Unverifiable("cannot read the pinned board for the verified flip", err)
	}
	if !held.Exists || held.SHA == "" || !bytes.Equal(held.Content, local) || bytes.Equal(local, plan.Updated) {
		return in, kit.Refused("verified flip requires a change to the exact pinned board")
	}
	if err := l.scanned(readme, addedLines(local, plan.Updated), plan.Updated); err != nil {
		return in, err
	}
	if err := l.child.closes(tree.root, brief, edit{Path: readme, Content: plan.Updated}, c); err != nil {
		return in, err
	}
	return forge.WriteFileInput{File: readme, Branch: l.branch, Content: plan.Updated, ExpectedSHA: held.SHA, ExpectedHead: tree.head,
		Companions: []forge.CompanionFile{{File: c.path, Content: c.new}}}, nil
}

// closes checks that the board and the record together verify the brief and break nothing.
func (a *auditor) closes(root, brief string, board edit, c update) error {
	before, err := a.lint(root)
	if err != nil {
		return err
	}
	s := &stage{root: root}
	defer s.restore()
	if err := s.board([]edit{board, {Path: c.path, Content: c.new}}); err != nil {
		return err
	}
	if _, err := a.closure(root, brief); err != nil {
		return err
	}
	if err := a.gateVerified(root, c); err != nil {
		return err
	}
	after, err := a.lint(root)
	if err != nil {
		return err
	}
	if err := requireClean(after, brief); err != nil {
		return err
	}
	if added := introduced(board.Path, before, after, flipScope(board.Path, brief)); added != nil {
		return kit.Refused("verified flip would introduce statusgen PROBLEM(s):\n" + strings.Join(added, "\n"))
	}
	return nil
}

// checkRun refuses an admission that does not name a whole run.
func (l *landing) checkRun() error {
	b := l.receipt.Binding
	if b.Repo != l.slug || b.Brief == "" || len(b.Source) != 40 || len(b.Run) != 64 || l.receipt.Issue < 1 {
		return kit.Refused("refused: outcome record has no complete admitted Evidence run")
	}
	for _, id := range []string{b.Source, b.Run} {
		if _, err := hex.DecodeString(id); err != nil {
			return kit.Refused("refused: outcome record has an invalid Evidence revision or run")
		}
	}
	return l.receipt.CheckTarget(b.Brief)
}

// fetchEvidence makes sure that the Evidence commit of a run over two repositories can be read here.
func (l *landing) fetchEvidence(root, sha string) error {
	if _, err := hex.DecodeString(sha); err != nil || l.receipt.Binding.Version != 2 || len(sha) != 40 || hasCommit(root, sha) == nil {
		return nil
	}
	if _, err := l.baseline(root); err != nil {
		return err
	}
	if hasCommit(root, sha) != nil {
		return kit.Unverifiable("could-not-check: the outcome record's Evidence commit "+sha+" is not on "+l.slug+" main or "+l.branch, nil)
	}
	return nil
}

// namesEvidence checks that sha is where this run's Evidence landed.
func (l *landing) namesEvidence(s site, root, ref, sha string) error {
	if err := l.checkRun(); err != nil {
		return err
	}
	if err := checkCommit(sha); err != nil {
		return err
	}
	brief := l.receipt.Binding.Brief
	then, err := commitTree{root: root, commit: sha}.Read(brief)
	if err != nil {
		return kit.Unverifiable("cannot read the outcome record's Evidence commit", err)
	}
	held, err := s.read(brief, ref, "the outcome record's landed Evidence", true, "cannot read landed Evidence for the outcome record")
	if err != nil {
		return err
	}
	if !held.Exists || !bytes.Equal(then, held.Content) {
		return kit.Refused("refused: outcome record does not name the Evidence as landed on its target branch")
	}
	if err := l.receipt.CheckContent(brief, then, nil); err != nil {
		return err
	}
	if !slices.Contains(verifier.EvidenceLines(then), l.receipt.EvidenceLine()) {
		return kit.Refused("refused: outcome record has no landed Evidence for the current admitted run; land the Evidence successfully before " +
			"writing its outcome")
	}
	return nil
}

// describesRun checks that the inputs of a receipt are those that the run saw.
func (l *landing) describesRun(s site, root, ref string, r outcome.Receipt) error {
	if !r.FailedOrHeld() || r.Wake != outcome.WakeInputChanged {
		return nil
	}
	if err := l.sameShape(root, r.SHA); err != nil {
		return err
	}
	bare := r
	bare.Schema = ""
	raw, err := json.Marshal(bare)
	if err != nil {
		return err
	}
	if raw, err = l.completed(s, raw, root, ref); err != nil {
		return err
	}
	want, err := outcome.DecodeReceipt(raw)
	if err != nil {
		return err
	}
	want.Inputs[outcome.KeyTool] = r.ToolVersion
	if !maps.Equal(r.Inputs, want.Inputs) {
		return kit.Refused("refused: outcome receipt inputs do not describe the admitted observation and landed Evidence")
	}
	return nil
}

const changelogDir = "changelog"

// sameShape refuses when what the brief declares resolves to other files at the Evidence commit than the run saw. New
// records of other briefs, and new changelog fragments, do not count.
func (l *landing) sameShape(root, sha string) error {
	source, err := treeAt(root, l.receipt.BriefSource())
	if err != nil {
		return err
	}
	landed, err := treeAt(root, sha)
	if err != nil {
		return err
	}
	brief := l.receipt.Binding.Brief
	was, err := source.Read(brief)
	if err != nil {
		return kit.Unverifiable("cannot read observed input declarations", err)
	}
	is, err := landed.Read(brief)
	if err != nil {
		return kit.Unverifiable("cannot read Evidence input declarations", err)
	}
	wasLocal, wasSiblings, err := outcome.Declared(string(was))
	if err != nil {
		return err
	}
	isLocal, isSiblings, err := outcome.Declared(string(is))
	if err != nil {
		return err
	}
	before, err := outcome.Resolve(wasLocal, source)
	if err != nil {
		return err
	}
	own := briefRecords(brief)
	after, err := outcome.Resolve(isLocal, landed.without(source, func(f string) (bool, error) {
		key := recordKey(f)
		return own != "" && key != "" && key != own, nil
	}))
	if err != nil {
		return err
	}
	if slices.Contains(isLocal, changelogDir) {
		log, err := outcome.Resolve([]string{changelogDir}, landed.without(source, landed.isFragment))
		if err != nil {
			return err
		}
		maps.Copy(after.Shapes, log.Shapes)
	}
	slices.Sort(wasSiblings)
	slices.Sort(isSiblings)
	if !maps.Equal(before.Shapes, after.Shapes) || !slices.Equal(wasSiblings, isSiblings) {
		return kit.Refused("refused: declared deliverables changed shape between admitted Source and Evidence; fresh independent verification on the " +
			"current target branch is required before recording an outcome")
	}
	return nil
}

func (t commitTree) isFragment(file string) (bool, error) {
	name, ok := strings.CutPrefix(file, changelogDir+"/")
	if !ok || strings.Contains(name, "/") || !strings.HasSuffix(name, ".md") || name == "README.md" || name[0] == '.' {
		return false, nil
	}
	mode, _, err := t.entry(file)
	return mode == "100644" || mode == "100755", err
}

var (
	landedRecord = regexp.MustCompile(`^([0-9]+[a-z]?)-[0-9]{8}T[0-9]{6}Z-[0-9a-f]{12}\.json$`)
	briefNumber  = regexp.MustCompile(`^brief-([0-9]+[a-z]?)(?:-.*)?\.md$`)
)

func recordKey(p string) string {
	m := landedRecord.FindStringSubmatch(path.Base(p))
	if m == nil || path.Clean(p) != p || path.Dir(path.Dir(p)) != outcome.Dir {
		return ""
	}
	return briefKey(path.Base(path.Dir(p)) + "/" + m[1])
}

// briefRecords is the key that the records of a brief have.
func briefRecords(brief string) string {
	m := briefNumber.FindStringSubmatch(path.Base(brief))
	if m == nil || !isBrief(brief) {
		return ""
	}
	return briefKey(path.Base(path.Dir(brief)) + "/" + m[1])
}

const (
	withheldKey    = "evidence_withheld"
	withheldReason = "non-decisive-verdict-on-verified-brief"
)

func (r *record) withheld() (reason string, stated bool) {
	var fields map[string]json.RawMessage
	_ = json.Unmarshal(r.final.Raw, &fields)
	v, stated := fields[withheldKey]
	if stated && json.Unmarshal(v, &reason) != nil {
		reason = string(v)
	}
	return reason, stated
}

// onlyOutcome admits a record without Evidence: of a run that decided nothing about a brief that takes no such verdict.
func (l *landing) onlyOutcome(s site, tree landedTree, r *record) error {
	board, err := s.branchBoard(tree.root, tree.ref(l.branch), r.target)
	if err != nil {
		return err
	}
	if err := l.checkRun(); err != nil {
		return err
	}
	refuse := func(why string) error {
		return kit.Refused("refused: --outcome-only records a non-decisive re-run of a verified or done brief, whose Evidence append is refused; " + why)
	}
	if reason, _ := r.withheld(); reason != withheldReason {
		return refuse(`the record must state "` + withheldKey + `":"` + withheldReason + `"`)
	}
	word := map[string]string{"blocked": "BLOCKED", "needs_context": "NEEDS-CONTEXT", "needs-context": "NEEDS-CONTEXT"}[strings.ToLower(trim(r.receipt.Outcome))]
	if word == "" {
		return refuse(`outcome "` + r.receipt.Outcome + `" is decisive or unknown — a verify-fail or verified outcome lands its Evidence first`)
	}
	if source := l.receipt.BriefSource(); source == "" || !strings.EqualFold(r.receipt.SHA, source) {
		return refuse("the record names no Evidence, so its sha must be the admitted observation commit " + source + ", got " + r.receipt.SHA)
	}
	brief := l.receipt.Binding.Brief
	yes, why, err := l.verdictAt(tree.root, brief, word, update{}, board)
	if err != nil {
		return err
	}
	if yes {
		if why != "" {
			why = " (" + why + ")"
		}
		return refuse("an Evidence append of VERIFY: " + word + " to " + brief + " is not refused here" + why + " — land the Evidence first, then its " +
			"outcome record")
	}
	return nil
}

// checkReceipt checks what a receipt waits for, on the forge and in the brief as it lands.
func (s site) checkReceipt(root, ref string, r outcome.Receipt) error {
	stream, number, err := outcome.SplitBrief(r.Brief)
	if err != nil {
		return kit.Refused("refused: receipt brief key " + r.Brief + " is invalid: " + err.Error())
	}
	sha := trim(r.SHA)
	if sha == "" {
		return kit.Unverifiable("receipt for "+r.Brief+" carries no sha to read its declared deliverables at", nil)
	}
	brief, err := localBrief(root, stream, number)
	if err != nil {
		return kit.Unverifiable("cannot resolve the brief file for "+r.Brief+" under "+root+": "+err.Error(), err)
	}
	then, err := commitTree{root: root, commit: sha}.Read(brief)
	if err != nil {
		return kit.Unverifiable("cannot read "+brief+" at "+sha+" (the record's own sha): "+err.Error(), err)
	}
	local, siblings, err := outcome.Declared(string(then))
	if err != nil {
		return err
	}
	tree, err := treeAt(root, sha)
	if err != nil {
		return err
	}
	declared, err := outcome.Resolve(local, tree)
	if err != nil {
		return err
	}
	if missing := declared.Uncovered(r.Inputs); len(missing) > 0 {
		return kit.Refused("refused: receipt inputs omits declared deliverable file:" + missing[0] + " for " + r.Brief +
			" (declared in ## Context files: at " + sha + ")")
	}
	if err := outcome.CheckSiblings(siblings, r.Inputs); err != nil {
		return err
	}
	if err := s.checkBlocker(r); err != nil {
		return err
	}
	return s.checkRevision(brief, ref, r.Inputs)
}

func (s site) checkBlocker(r outcome.Receipt) error {
	raw, on := trim(r.BlockerRef), s.repo
	if raw == "" {
		return kit.Refused("refused: receipt blocker_ref is empty — must be #<N>, <owner>/<repo>#<N>, or a forge issue/PR/run URL")
	}
	if owner, name, ok := strings.Cut(r.Repo, "/"); ok && owner != "" && name != "" && !strings.Contains(name, "/") {
		on = forge.Repo{Owner: owner, Name: name}
	}
	b, err := outcome.ParseBlocker(raw, on.Owner, on.Name)
	if err != nil {
		return err
	}
	switch b.Kind {
	case "run":
		_, err = s.RunStatus(b.Repo, forge.RunRef{ID: b.ID})
	case "change":
		_, err = s.GetIssueTyped(b.Repo, b.Number, forge.TargetChange)
	case "issue":
		_, err = s.GetIssueTyped(b.Repo, b.Number, forge.TargetIssue)
	default:
		_, err = s.GetIssue(b.Repo, b.Number)
	}
	if forge.NotFound(err) {
		return kit.Refused("refused: receipt blocker_ref " + raw + " does not exist on the forge")
	}
	if err != nil {
		return kit.Unverifiable("could not verify receipt blocker_ref "+raw, err)
	}
	return nil
}

func (s site) checkRevision(brief, ref string, inputs map[string]string) error {
	key := outcome.KeyFile + brief
	want, ok := inputs[key]
	if !ok {
		return kit.Refused("refused: receipt inputs has no " + key + " to compare against the brief as it lands on " + ref)
	}
	held, err := s.read(brief, ref, "the receipt's brief revision", true, "cannot read "+brief+" on "+ref+" to check the receipt's brief revision")
	if err != nil {
		return err
	}
	if got := kit.Sha256Hex(held.Content); !strings.EqualFold(trim(want), got) {
		return kit.Refusedf("refused: receipt %s does not match %s AS IT LANDS on %s (receipt=%s, landed=%s) — the brief's file: revision must be "+
			"hashed AFTER this landing's own Evidence append; re-issue the record", key, brief, ref, want, got)
	}
	key = outcome.KeyBrief + brief
	if want, ok := inputs[key]; ok {
		if got := outcome.BriefDigest(held.Content); !strings.EqualFold(trim(want), got) {
			return kit.Refusedf("refused: receipt %s does not match %s AS IT LANDS on %s (receipt=%s, landed=%s) — re-issue the record",
				key, brief, ref, want, got)
		}
	}
	return nil
}
