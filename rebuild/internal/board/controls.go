package board

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
)

// The second form of the adoption: most rows of the adopted brief could never be seen failing, as nothing existed
// before the delivery. Two independent verifiers instead plant eighteen faults in the delivered code and record that
// the rows catch each one. The plan of the faults, the rule for them and a fourth approval are read back here.

const (
	controlsManifest = "docs/acceptance/forge-neutral-51-controls-v2.json"
	controlsContract = "docs/protected-paths.md"
	importCheckDir   = "tools/forge-import-check"
	controlsRule     = "v2;author-added=1-12;historically-unproven=1-9,11,12;parent=10:42;variants=9+5+4;head=12;runs=2;distinct-models;strong>=1"
	originalTableSum = "a7029c3a77d2a677242c3937f54a8f56476b5191f4e2ce38630c7fafab748a4a"
	pinnedTableSum   = "fc2cdb672636dc68b48f7d30d16b4d9907e3e55688c4872f3567c4e5a50f998d"
)

// adoptedEdits are the first changes of the brief after its delivery.
var adoptedEdits = []string{"933e3cbb552db7f8ebc1245312c553e221a32362", "b69887aff66b912c709fd9b6966a891b401ee751",
	"be01bf69eb1949b311405576c0eacedeb81ed163", adoptedPin, "5dd1279d7b1a7add25746ce054064273cb68c379"}

// controlsLine is an adoption with the commits, digests and approval that the planted faults rest on.
type controlsLine struct {
	adoptionLine
	contract, contractReview, head, manifestReview, manifest, mapping, release, fourth string
}

func (c controlsLine) String() string {
	return controlsMark + strings.TrimPrefix(c.adoptionLine.String(), adoptionMark) +
		fmt.Sprintf(" contract=%s contract-review=%s head=%s manifest-review=%s manifest=%s mapping=%s release=%s fourth=%s",
			c.contract, c.contractReview, c.head, c.manifestReview, c.manifest, c.mapping, c.release, c.fourth)
}

func (c controlsLine) links() []string { return append(slices.Clone(c.approvals[:]), c.fourth) }

func readControls(line string) (c controlsLine, err error) {
	f := strings.Fields(line)
	if len(f) != 18 {
		return c, errors.New("incomplete controls descriptor")
	}
	if c.adoptionLine, err = readAdoption(adoptionMark + " " + strings.Join(f[2:10], " ")); err != nil {
		return c, err
	}
	valuesOf(f[10:], &c.contract, &c.contractReview, &c.head, &c.manifestReview, &c.manifest, &c.mapping, &c.release, &c.fourth)
	if line != c.String() || !prefixedSumRe.MatchString(c.release) || !prefixedSumRe.MatchString(c.manifest) || !prefixedSumRe.MatchString(c.mapping) {
		return c, errors.New("invalid controls descriptor")
	}
	seen := map[string]bool{"ruling 0": true}
	again := func(kind string, id any) bool {
		key := fmt.Sprint(kind, " ", id)
		was := seen[key]
		seen[key] = true
		return was
	}
	for _, id := range []string{c.record, c.control, c.contract, c.head} {
		if !fullSHA1Re.MatchString(id) || again("commit", id) {
			return c, errors.New("invalid or duplicate control merge")
		}
	}
	for _, ref := range []string{c.review, c.controlReview, c.contractReview, c.manifestReview} {
		pull, id, _ := strings.Cut(ref, "/")
		if !reviewRefRe.MatchString(ref) || again("pull", pull) || again("review", id) {
			return c, errors.New("invalid or reused review")
		}
	}
	for _, link := range c.links() {
		if again("ruling", ownRuling(link)) {
			return c, errors.New("four distinct canonical ruling links required")
		}
	}
	return c, nil
}

// controls is what a run's planted faults are judged by.
type controls struct {
	*adoption
	line            controlsLine
	plan            faultPlan
	approved        time.Time
	base, delivered declarations
}

func (d *adoption) byControls(mark string) (plan acceptancePlan, err error) {
	c := &controls{adoption: d}
	if c.line, err = readControls(mark); err != nil {
		return plan, err
	}
	if !d.v.Approvals {
		return plan, errors.New("controls require --acceptance-forge")
	}
	for _, step := range []func() error{d.open, d.place, c.defined, c.planned, c.reviewed4, c.credited} {
		if err := step(); err != nil {
			return plan, err
		}
	}
	plan.Verify, plan.Prospective, plan.Controls, plan.Revisions = d.bf.Verify, c.line.record, c.line.head, map[string]string{}
	for _, row := range compileRows(d.bf.Verify) {
		plan.Revisions[row.ID] = c.line.head
	}
	return plan, nil
}

// evidenceBytes is the Evidence section exactly as it stands in a brief that has one of it and one Verify section.
func evidenceBytes(raw string) (string, error) {
	_, body, err := briefdoc.Split(raw)
	if err != nil {
		return "", err
	}
	lines := strings.Split(body, "\n")
	first, last, ok := briefdoc.SectionBounds(lines, "Evidence", false)
	if !ok || first == last {
		return "", errors.New("missing historical Evidence")
	}
	checks := 0
	for i, line := range lines {
		if briefdoc.IsVerify(line) {
			checks++
		}
		if level, name := briefdoc.Heading(line); level == 2 && name == "Evidence" && i != first-1 {
			return "", errors.New("duplicate Evidence section")
		}
	}
	if checks != 1 {
		return "", errors.New("expected exactly one Verify section")
	}
	return strings.Join(lines[first:last], "\n"), nil
}

// defined replays the adoption, holding the first edits of the brief to the known ones and its Evidence to growth only.
func (c *controls) defined() error {
	before, count := "", 0
	err := c.replay(c.line.adoptionLine, func(rev, raw string) error {
		if count > 0 && count <= len(adoptedEdits) && rev != adoptedEdits[count-1] {
			return fmt.Errorf("unexpected historical edit %d", count)
		}
		now, err := evidenceBytes(raw)
		if err != nil {
			return fmt.Errorf("control definition at %s: %w", rev, err)
		}
		if count > 0 && !strings.HasPrefix(now, before) {
			return fmt.Errorf("historical Evidence bytes changed at %s", rev)
		}
		before = now
		count++
		return nil
	})
	if err == nil && (count <= len(adoptedEdits) || hexSum(c.original) != originalTableSum || hexSum(c.pinned) != pinnedTableSum) {
		err = errors.New("control definition does not match the delivered and pinned tables")
	}
	return err
}

// files are the blobs of a commit by path, which must all be ordinary ones.
func (d *adoption) files(rev string) (map[string]treeEntry, error) {
	c := d.git().commit(rev)
	if c == nil {
		return nil, errNoObject
	}
	all := map[string]treeEntry{}
	var walk func(tree, at string)
	walk = func(tree, at string) {
		for name, e := range d.git().entries(tree) {
			if e.dir {
				walk(e.id, at+name+"/")
			} else {
				all[at+name] = e
			}
		}
	}
	walk(c.tree, "")
	return all, nil
}

// mapped is the digest of the refresh package and the import check at a commit.
func (c *controls) mapped(rev string) (string, error) {
	files, err := c.files(rev)
	if err != nil {
		return "", err
	}
	for rel := range files {
		if !strings.HasPrefix(rel, refreshDir+"/") && !strings.HasPrefix(rel, importCheckDir+"/") {
			delete(files, rel)
		}
	}
	for _, in := range faultInputs {
		if _, ok := files[in.Path]; !ok {
			return "", fmt.Errorf("head lacks %s", in.Path)
		}
	}
	sum, err := treeSum(files)
	return "sha256:" + sum, err
}

// planned derives the faults from the delivered code, and holds the reviewed manifest, contract and tests to it, both
// at the commit that was approved and now.
func (c *controls) planned() (err error) {
	if c.plan, err = c.faults(adoptedDelivery); err != nil {
		return err
	}
	now := c.git().line("rev-parse", "--verify", "--quiet", "HEAD^{commit}")
	if now == "" {
		return errors.New("missing control head")
	}
	line := c.v.mainlineAfter(adoptedDelivery)
	at := slices.Index(line, c.line.head)
	for _, rev := range []string{c.line.contract, c.line.control, c.line.record} {
		if i := slices.Index(line, rev); i < 0 || i >= at {
			return errors.New("control ancestry mismatch")
		}
	}
	contract := c.blob(c.line.contract, controlsContract)
	if contract == "" {
		return errors.New("entry not found")
	}
	for _, rev := range []string{c.line.head, now} {
		if c.blob(rev, controlsContract) != contract {
			return errors.New("reviewed contract changed")
		}
		if mapping, err := c.mapped(rev); err != nil || mapping != c.line.mapping {
			return errors.New("reviewed test inventory changed")
		}
		if raw, err := c.file(rev, controlsManifest, 1<<20); err != nil || "sha256:"+hexSum(raw) != c.line.manifest || !c.plan.is([]byte(raw)) {
			return errors.New("unreviewed or changed control manifest")
		}
	}
	parents := c.git().commit(c.line.head).parents
	if len(parents) != 2 {
		return errors.New("controls require a reviewed two-parent head")
	}
	if mapping, err := c.mapped(parents[1]); err != nil || mapping != c.line.mapping {
		return errors.New("head mapping differs from reviewed files")
	}
	return nil
}

// payload is the exact text of the fourth approval.
func (c *controls) payload() string {
	texts := c.payloads(c.line.adoptionLine)
	var b strings.Builder
	b.WriteString(texts[2])
	for i, text := range texts {
		fmt.Fprintf(&b, "\npredecessor-%d=%s sha256:%s", i+1, c.line.approvals[i], hexSum(text))
	}
	l := c.line
	fmt.Fprintf(&b, "\ncontract=%s %s %s\nmanifest=%s %s %s\nmapping=%s\nrelease=%s\nreaders=adoption-v2/controls-v2\nrule=%s",
		l.contract, l.contractReview, c.blob(l.contract, controlsContract), l.head, l.manifestReview, l.manifest, l.mapping, l.release, controlsRule)
	return b.String()
}

// reviewed4 reads the four reviews and the four approvals, in the order they must have happened.
func (c *controls) reviewed4() (err error) {
	reviewers := c.v.cfg.githubReviewers()
	if len(reviewers) == 0 {
		return errors.New("independent control reviewer unavailable")
	}
	l := c.line
	var at [4]time.Time
	for i, r := range [][3]string{{l.review, l.record, adoptionRecord}, {l.controlReview, l.control, coordinatorBrief},
		{l.contractReview, l.contract, controlsContract}, {l.manifestReview, l.head, controlsManifest}} {
		if at[i], err = c.reviewed(r[0], r[1], r[2], reviewers); err != nil || at[i].IsZero() {
			return fmt.Errorf("review %s unavailable: %v", r[0], err)
		}
	}
	rest := *c.forge.github()
	rest.limit, rest.seen = 1<<20-1, map[string][]byte{}
	c.forge = &rulings{v: c.v, repo: adoptedRepo, rest: &rest}
	third, err := c.approved3(at)
	if err != nil {
		return err
	}
	found, fourth := adoptionRuling(c.forge, l.fourth, "coordinator controls", c.payload(), "controls payload mismatch")
	if !found.stands() || !fourth.After(third) || !fourth.After(at[3]) || !at[3].After(at[2]) || !at[3].After(at[1]) {
		return fmt.Errorf("missing, stale or out-of-order fourth approval: %s", found.detail)
	}
	c.approved = fourth
	for _, link := range l.links() {
		var comment struct {
			ID  int64
			URL string `json:"html_url"`
		}
		id := ownRuling(link)
		if json.Unmarshal(rest.seen[fmt.Sprintf("/repos/%s/issues/comments/%d", adoptedRepo, id)], &comment) != nil || comment.ID != id || comment.URL != link {
			return errors.New("ruling identity mismatch")
		}
	}
	if c.base, err = c.declared(adoptedParent); err == nil {
		c.delivered, err = c.declared(l.head)
	}
	return err
}

func (c *controls) approved3(at [4]time.Time) (time.Time, error) {
	return c.adoption.approved(c.line.adoptionLine, at[0], at[1])
}

// admits is whether a run was dispatched on the approved commit and says all of who ran it.
func (c controlsLine) admits(a attestation) bool {
	return !a.crosses() && a.repo == adoptedRepo && a.brief == coordinatorBrief && a.source == c.head &&
		a.model != "" && a.issue != "" && a.run != "" && in(a.tier, "strong", "any")
}

// baseCell is what the Base cell of a row in such a run must say.
func baseCell(row int, binding, head string) string {
	if row == 10 {
		return fmt.Sprintf("base=%.12s red rc=42 · head=%s · delivering=%.12s · controls=%s output=sha256:%s log=row-000001.log", adoptedParent, head, adoptedDelivery, binding, hexSum(""))
	}
	return fmt.Sprintf("base=%.12s unproven · head=%s · controls=%s historical=author-added", adoptedParent, head, binding)
}

// inspected judges one sealed span: its admission, its proof, and its twelve rows against what the proof recorded.
func (c *controls) inspected(span []string, opened time.Time) (att attestation, err error) {
	images := labelled(span, imageLine)
	if len(span) < 19 || strings.Join(span[:2], "\n") != failFirstTable || !opened.After(c.approved) || len(images) == 0 || images[0] != c.line.image {
		return att, errors.New("wrong or stale controls span")
	}
	_, line, fault := oneRun(span)
	att, ok := parseAttestation(line)
	if !ok || fault != "" || !c.line.admits(att) {
		return att, errors.New("unbound controls admission")
	}
	proof, err := unpackProof(span[14])
	if err != nil {
		return att, err
	}
	cache := ""
	for _, l := range span[15:] {
		if sum, ok := strings.CutPrefix(l, modulesLine); ok {
			if cache != "" {
				return att, errors.New("duplicate cache")
			}
			cache = sum
		}
		if strings.HasPrefix(l, proofLine) || strings.HasPrefix(l, "|") {
			return att, errors.New("extra controls or witnesses")
		}
	}
	if err := c.proven(att, cache, proof); err != nil {
		return att, err
	}
	for i, row := range compileRows(c.final) {
		w := EvidenceRow{Text: span[i+2]}.witness()
		if w == nil || len(w.cells) != 7 {
			return att, errors.New("malformed control cells")
		}
		out := proof.Logs[len(proof.Logs)-12+i].Stdout
		if !w.ranAs(c.v.cfg.verifierLogin(), att.source) || strings.TrimSpace(w.cells[0]) != row.ID || w.command != row.Command ||
			strings.TrimSpace(w.cells[2]) != "pass exit=0 sandbox=container-netns" || strings.TrimSpace(w.cells[3]) != "sha256:"+hexSum(string(out))[:12] ||
			strings.TrimSpace(w.cells[6]) != baseCell(i+1, proof.Binding, att.source) {
			return att, fmt.Errorf("unbound control row %s", row.ID)
		}
	}
	return att, nil
}

// independent is whether two runs were made by different models, at least one of them a strong one.
func independent(a, b attestation) bool {
	return (a.tier == "strong" || b.tier == "strong") && in(a.tier, "strong", "any") && in(b.tier, "strong", "any") &&
		a.run != "" && b.run != "" && a.run != b.run && a.issue != b.issue && !strings.EqualFold(a.model, b.model) && a.source == b.source
}

// credited requires exactly two such runs since the approved commit, both sealed, committed by the verifier and
// independent of each other, the latest being the one under judgment.
func (c *controls) credited() error {
	head, raw, err := c.committed()
	if head == "" {
		return errors.New("missing committed control evidence")
	}
	if err != nil {
		return err
	}
	_, evidence := sectionsOf(raw)
	if evidence != c.bf.Evidence {
		return errors.New("controls require the complete committed Evidence")
	}
	prior, err := c.file(c.line.head, coordinatorBrief, 1<<20)
	if err != nil {
		return errors.New("missing frozen head brief")
	}
	verify, before := sectionsOf(prior)
	if verify != c.final || !extends(before, evidence) {
		return errors.New("head definition or history differs")
	}
	since := strings.TrimPrefix(evidence, before)
	if strings.Count(since, controlsMark) != 2 || strings.Count(since, proofLine) != 2 || strings.Count(since, bracketLine) != 2 {
		return errors.New("exactly two new controls runs required")
	}
	if c.v.cfg.verifierLogin() == "" {
		return errors.New("missing verifier role")
	}
	credit := c.v.credit(c.bf.Path, c.line.head, raw)
	var runs []attestation
	for _, b := range readBrackets(raw) {
		if b.head < 2 {
			continue
		}
		span := credit.lines[b.head:b.at]
		if len(span) < 15 || !strings.HasPrefix(span[14], proofLine) {
			continue
		}
		block := strings.Join(credit.lines[b.head:b.at+1], "\n")
		if !strings.Contains(since, c.line.String()+"\n\n"+block) || b.verdict != "match" {
			return errors.New("controls require matching sealed spans")
		}
		if is := credit.of(b); is.verdict != credited {
			return fmt.Errorf("controls verifier identity or admission: %s", is.why)
		}
		m := bracketRe.FindStringSubmatch(credit.lines[b.at])
		if m == nil {
			return errors.New("invalid controls bracket")
		}
		opened, err := utcTime(m[5])
		if err != nil {
			return err
		}
		att, err := c.inspected(span, opened)
		if err != nil {
			return err
		}
		if strings.Contains(before, att.run) || len(runs) == 1 && !strings.Contains(c.run, block) {
			return errors.New("replayed or noncurrent control run")
		}
		runs = append(runs, att)
	}
	if len(runs) != 2 || !independent(runs[0], runs[1]) {
		return errors.New("two independent complete controls runs required")
	}
	return nil
}

// is whether a manifest is this plan's exact JSON.
func (p faultPlan) is(raw []byte) bool {
	expected, err := json.Marshal(p)
	return err == nil && bytes.Equal(raw, expected)
}

// unprovable are the rows of the adopted brief that such a proof excuses from failing without the delivery.
var unprovable = []string{"1", "2", "3", "4", "5", "6", "7", "8", "9", "11", "12"}
