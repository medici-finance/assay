package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/gitcore"
	"github.com/medici-finance/assay/statusgen/briefdoc"
	"github.com/medici-finance/assay/statusgen/evaluation"
)

// This is a closed historical prefix, not an allowance for other deliveries.
// The v1 record, pin and declaration control remain cumulative obligations.
type controlPins struct {
	original, pinned string
	changes          [5]string
}

// Only the offline test binary substitutes its in-memory history and blobs.
var controlsPrefix = deliveredControlPins()
var controlsInputs = controlInputs()

func deliveredControlPins() controlPins {
	return controlPins{
		original: "a7029c3a77d2a677242c3937f54a8f56476b5191f4e2ce38630c7fafab748a4a",
		pinned:   "fc2cdb672636dc68b48f7d30d16b4d9907e3e55688c4872f3567c4e5a50f998d",
		changes: [5]string{
			"933e3cbb552db7f8ebc1245312c553e221a32362",
			"b69887aff66b912c709fd9b6966a891b401ee751",
			"be01bf69eb1949b311405576c0eacedeb81ed163",
			adoptPin,
			"5dd1279d7b1a7add25746ce054064273cb68c379",
		},
	}
}

// Use the parser's section boundaries, retaining the original bytes for
// Evidence. Only the Verify digest uses normalized line endings.
func controlEvidence(raw string) (string, error) {
	_, body, err := splitFrontmatter(raw)
	if err != nil {
		return "", err
	}
	lines := strings.Split(body, "\n")
	start, end, ok := evidenceSectionSpan(lines)
	if !ok || start == end {
		return "", fmt.Errorf("missing historical Evidence")
	}
	checks := 0
	for i, line := range lines {
		if briefdoc.IsVerify(line) {
			checks++
		}
		if level, name := briefdoc.Heading(line); level == 2 && name == "Evidence" && i != start-1 {
			return "", fmt.Errorf("duplicate Evidence section")
		}
	}
	if checks != 1 {
		return "", fmt.Errorf("expected exactly one Verify section")
	}
	original := strings.Split(raw, "\n")
	offset := len(original) - len(lines)
	return strings.Join(original[offset+start:offset+end], "\n"), nil
}

func (p controlPins) definition(path, verify, full string, a adoptRecord) (adoptDefinition, error) {
	root, err := adoptRepoTop(filepath.Dir(path))
	if err != nil {
		return adoptDefinition{}, err
	}
	rel, ok := relWithin(root, path)
	if !ok || filepath.ToSlash(rel) != adoptPath {
		return adoptDefinition{}, fmt.Errorf("wrong coordinator path")
	}
	var previous string
	count := 0
	check := func(rev, raw string) error {
		if count > 0 && count <= len(p.changes) && rev != p.changes[count-1] {
			return fmt.Errorf("unexpected historical edit %d", count)
		}
		evidence, err := controlEvidence(raw)
		if err != nil {
			return fmt.Errorf("control definition at %s: %w", rev, err)
		}
		if count > 0 && !strings.HasPrefix(evidence, previous) {
			return fmt.Errorf("historical Evidence bytes changed at %s", rev)
		}
		previous = evidence
		count++
		return nil
	}
	d, err := replayAdoptHistory(root, verify, full, a, check)
	if err != nil {
		return adoptDefinition{}, err
	}
	if count <= len(p.changes) || verifyTableSHA256(d.original) != p.original || verifyTableSHA256(d.pinned) != p.pinned {
		return adoptDefinition{}, fmt.Errorf("control definition does not match the delivered and pinned tables")
	}
	return d, nil
}

const (
	controlsMarker   = "Verification-Table: adoption-v2"
	controlsPath     = "docs/acceptance/forge-neutral-51-controls-v2.json"
	controlsContract = "docs/protected-paths.md"
	controlRule      = "v2;author-added=1-12;historically-unproven=1-9,11,12;parent=10:42;variants=9+5+4;head=12;runs=2;distinct-models;strong>=1"
)

// The predecessor's canonical descriptor is embedded verbatim except for
// the version. It still identifies exactly the same three human decisions.
type controlsRecord struct {
	adoptRecord
	contract, contractReview, head, manifestReview, manifest, mapping, release, fourth string
}

func (a controlsRecord) line() string {
	return controlsMarker + strings.TrimPrefix(a.adoptRecord.line(), adoptMarker) + fmt.Sprintf(" contract=%s contract-review=%s head=%s manifest-review=%s manifest=%s mapping=%s release=%s fourth=%s", a.contract, a.contractReview, a.head, a.manifestReview, a.manifest, a.mapping, a.release, a.fourth)
}
func parseControls(s string) (controlsRecord, error) {
	var a controlsRecord
	fields := strings.Fields(s)
	if len(fields) != 18 {
		return a, fmt.Errorf("incomplete controls descriptor")
	}
	pred, err := parseAdoption(adoptMarker + " " + strings.Join(fields[2:10], " "))
	if err != nil {
		return a, err
	}
	a.adoptRecord = pred
	for i, p := range []*string{&a.contract, &a.contractReview, &a.head, &a.manifestReview, &a.manifest, &a.mapping, &a.release, &a.fourth} {
		_, *p, _ = strings.Cut(fields[i+10], "=")
	}
	if s != a.line() || !sha256DigestRe.MatchString(a.release) || !sha256DigestRe.MatchString(a.manifest) || !sha256DigestRe.MatchString(a.mapping) {
		return a, fmt.Errorf("invalid controls descriptor")
	}
	seen := map[string]bool{}
	for _, v := range []string{a.record, a.control, a.contract, a.head} {
		if len(v) != 40 || !isObjectID(v) || seen[v] {
			return a, fmt.Errorf("invalid or duplicate control merge")
		}
		seen[v] = true
	}
	for _, v := range []string{a.review, a.controlReview, a.contractReview, a.manifestReview} {
		pr, id, _ := strings.Cut(v, "/")
		if !adoptReviewRE.MatchString(v) || seen["pr"+pr] || seen["r"+id] {
			return a, fmt.Errorf("invalid or reused review")
		}
		seen["pr"+pr], seen["r"+id] = true, true
	}
	for _, url := range []string{a.approvals[0], a.approvals[1], a.approvals[2], a.fourth} {
		l, ok := parseRulingURL(url)
		if !ok || l.GitLab || l.Repo != adoptRepo || l.Issue <= 0 || l.CommentID <= 0 || seen[fmt.Sprint(l.CommentID)] || url != fmt.Sprintf("https://github.com/%s/issues/%d#issuecomment-%d", adoptRepo, l.Issue, l.CommentID) {
			return a, fmt.Errorf("four distinct canonical ruling links required")
		}
		seen[fmt.Sprint(l.CommentID)] = true
	}
	return a, nil
}
func (a controlsRecord) payload(d adoptDefinition, contractBlob string) string {
	bodies := d.payloads(a.adoptRecord)
	var b strings.Builder
	b.WriteString(bodies[2])
	for i, body := range bodies {
		_, _ = fmt.Fprintf(&b, "\npredecessor-%d=%s sha256:%s", i+1, a.approvals[i], verifyTableSHA256(body))
	}
	_, _ = fmt.Fprintf(&b, "\ncontract=%s %s %s\nmanifest=%s %s %s\nmapping=%s\nrelease=%s\nreaders=adoption-v2/controls-v2\nrule=%s", a.contract, a.contractReview, contractBlob, a.head, a.manifestReview, a.manifest, a.mapping, a.release, controlRule)
	return b.String()
}

func controlsRulings(c *ghClient, logins map[string]string, a controlsRecord, d adoptDefinition, blob string, dates [4]time.Time) (time.Time, error) {
	strict := *c
	comments := controlsComments{httpDoer: c.doer, bodies: make(map[string]*bytes.Buffer)}
	strict.doer = comments
	c = &strict
	prior, err := adoptRulings(c, logins, d, a.adoptRecord, dates[0], dates[1])
	if err != nil {
		return time.Time{}, err
	}
	var at time.Time
	decision := resolveRulingOn(c, adoptRepo, decisionRecordStamp{ID: "acceptance-adoption", Ruling: a.fourth}, logins, rulingIssueBinding{
		what: "coordinator controls", rules: func(iss rulingIssue, _ rulingLink) bool {
			body := strings.ReplaceAll(iss.Body, "\r\n", "\n")
			return strings.Count(body, "<!-- acceptance-adoption:") == 1 && slices.Contains(strings.Split(body, "\n"), "<!-- acceptance-adoption: "+adoptPath+" -->")
		},
		subject: func(body, created, _ string) (rulingReason, string) {
			at, _ = time.Parse(time.RFC3339, created)
			if strings.TrimSuffix(strings.ReplaceAll(body, "\r\n", "\n"), "\n") != a.payload(d, blob) {
				return rulingRecordNotNamed, "controls payload mismatch"
			}
			return rulingOK, ""
		},
	})
	if !decision.Present || decision.Reason != rulingOK || !at.After(prior) || !at.After(dates[3]) || !dates[3].After(dates[2]) || !dates[3].After(dates[1]) || dates[2].IsZero() {
		return time.Time{}, fmt.Errorf("missing, stale or out-of-order fourth approval: %s", decision.Detail)
	}
	for _, url := range []string{a.approvals[0], a.approvals[1], a.approvals[2], a.fourth} {
		if err := comments.check(url); err != nil {
			return time.Time{}, err
		}
	}
	return at, nil
}

type controlAuthority struct {
	record     controlsRecord
	definition adoptDefinition
	plan       controlPlan
	approved   time.Time
	base, head adoptFacts
}

// The fourth review covers the complete canonical manifest plus the head
// test inventory. The reviewed merge itself is H, avoiding a self-reference.
// Bind every production and test blob of both packages, including additions.
func controlMapping(root, rev string) (string, error) {
	r := ordinaryGitCore(root)
	if r.err != nil || r.native != "" {
		return "", fmt.Errorf("missing mapping repository")
	}
	entries, err := r.repo.TreeEntries(rev, true, false)
	if err != nil {
		return "", err
	}
	var mapped []gitcore.TreeEntry
	found := map[string]bool{}
	for _, e := range entries {
		if strings.HasPrefix(e.Path, controlPackage) || strings.HasPrefix(e.Path, "tools/forge-import-check/") {
			mapped = append(mapped, e)
			found[e.Path] = true
		}
	}
	for _, in := range controlInputs() {
		if !found[in.Path] {
			return "", fmt.Errorf("head lacks %s", in.Path)
		}
	}
	digest, err := controlTree(mapped)
	return "sha256:" + digest, err
}

func controlMaterials(root string, a controlsRecord, plan controlPlan) (string, error) {
	r := ordinaryGitCore(root)
	if r.err != nil || r.native != "" {
		return "", fmt.Errorf("unavailable control materials")
	}
	current, ok := (coverageRepo{root: root}).ResolveCommit("HEAD")
	if !ok {
		return "", fmt.Errorf("missing control head")
	}
	walk, err := transitionFirstParents(root, adoptDelivery)
	if err != nil {
		return "", err
	}
	chain := strings.Fields(string(walk))
	h := slices.Index(chain, a.head)
	for _, rev := range []string{a.contract, a.control, a.record} {
		i := slices.Index(chain, rev)
		if i < 0 || i >= h {
			return "", fmt.Errorf("control ancestry mismatch")
		}
	}
	blob, err := r.repo.TreeishID(a.contract, controlsContract)
	if err != nil {
		return "", err
	}
	for _, rev := range []string{a.head, current} {
		live, err := r.repo.TreeishID(rev, controlsContract)
		if err != nil || live != blob {
			return "", fmt.Errorf("reviewed contract changed")
		}
		mapping, err := controlMapping(root, rev)
		if err != nil || mapping != a.mapping {
			return "", fmt.Errorf("reviewed test inventory changed")
		}
		raw, large, err := r.repo.FileAtBounded(rev, controlsPath, 1<<20)
		if err != nil || large || "sha256:"+verifyTableSHA256(raw) != a.manifest || !plan.matches([]byte(raw)) {
			return "", fmt.Errorf("unreviewed or changed control manifest")
		}
	}
	// A resolution that changes the tests cannot reuse the branch review.
	parents, err := r.repo.ParentHashes(a.head)
	if err != nil || len(parents) != 2 {
		return "", fmt.Errorf("controls require a reviewed two-parent head")
	}
	mapping, err := controlMapping(root, parents[1])
	if err != nil || mapping != a.mapping {
		return "", fmt.Errorf("head mapping differs from reviewed files")
	}
	return blob, nil
}

func controlsAuthority(path, verify, full, line string) (controlAuthority, error) {
	var z controlAuthority
	a, err := parseControls(line)
	if err != nil {
		return z, err
	}
	if !transitionForge {
		return z, fmt.Errorf("controls require --acceptance-forge")
	}
	d, err := controlsPrefix.definition(path, verify, full, a.adoptRecord)
	if err != nil {
		return z, err
	}
	root, err := adoptRepoTop(filepath.Dir(path))
	if err != nil {
		return z, err
	}
	plan, err := controlDelivery(root)
	if err != nil {
		return z, err
	}
	blob, err := controlMaterials(root, a, plan)
	if err != nil {
		return z, err
	}
	client := transitionClient
	if client == nil {
		client = rulingForgeClient
	}
	c := client()
	reviewers := modelReviewer()
	if c == nil || !reviewers.configured() || reviewers.Forge != forgeGitHub {
		return z, fmt.Errorf("independent control reviewer unavailable")
	}
	var dates [4]time.Time
	for i, v := range [][3]string{{a.review, a.record, adoptRecordPath}, {a.controlReview, a.control, adoptPath}, {a.contractReview, a.contract, controlsContract}, {a.manifestReview, a.head, controlsPath}} {
		dates[i], err = adoptReview(c, root, v[0], v[1], v[2], reviewers.Logins)
		if err != nil || dates[i].IsZero() {
			return z, fmt.Errorf("review %s unavailable: %v", v[0], err)
		}
	}
	approved, err := controlsRulings(c, scanEffectiveConfig().HumanLogins, a, d, blob, dates)
	if err != nil {
		return z, err
	}
	base, err := adoptTreeFacts(root, adoptParent)
	if err != nil {
		return z, err
	}
	head, err := adoptTreeFacts(root, a.head)
	if err != nil {
		return z, err
	}
	return controlAuthority{a, d, plan, approved, base, head}, nil
}

// ghClient remains the sole reader of the HTTP response. Bound the stream
// before it reaches that client and retain the exact bytes the ruling reader
// consumed, so corroborating the returned ID and URL needs no second request.
type controlsComments struct {
	httpDoer
	bodies map[string]*bytes.Buffer
}

const controlsCommentLimit = (1 << 20) - 1

func (r controlsComments) Do(req *http.Request) (*http.Response, error) {
	resp, err := r.httpDoer.Do(req)
	if err != nil {
		return nil, err
	}
	bounded := http.MaxBytesReader(nil, resp.Body, controlsCommentLimit)
	resp.Body = bounded
	const prefix = "/repos/" + adoptRepo + "/issues/comments/"
	if id, ok := strings.CutPrefix(req.URL.Path, prefix); ok && resp.StatusCode == http.StatusOK {
		body := new(bytes.Buffer)
		r.bodies[id] = body
		resp.Body = struct {
			io.Reader
			io.Closer
		}{io.TeeReader(bounded, body), bounded}
	}
	return resp, nil
}

func (r controlsComments) check(url string) error {
	link, ok := parseRulingURL(url)
	if !ok || link.GitLab || link.Repo != adoptRepo {
		return fmt.Errorf("ruling URL mismatch")
	}
	b := r.bodies[strconv.FormatInt(link.CommentID, 10)]
	var comment struct {
		ID  int64
		URL string `json:"html_url"`
	}
	if b == nil || json.Unmarshal(b.Bytes(), &comment) != nil || comment.ID != link.CommentID || comment.URL != url {
		return fmt.Errorf("ruling identity mismatch")
	}
	return nil
}

// A single authenticated v2 run is only a candidate. independentControls
// requires a distinct model and at least one strong admission before credit.
func (a controlsRecord) admits(att containerAttestation) bool {
	return att.version == 1 && att.repo == adoptRepo && att.brief == adoptPath && att.source == a.head &&
		att.model != "" && att.issue != "" && att.run != "" && (att.tier == "strong" || att.tier == "any")
}

func controlsCell(row int, key, head string) string {
	if row == 10 {
		return failFirstCell(ffShort(adoptParent), baseRed, 42, head) + " · delivering=" + ffShort(adoptDelivery) + " · controls=" + key + " output=sha256:" + verifyTableSHA256("") + " log=row-000001.log"
	}
	return failFirstCell(ffShort(adoptParent), baseUnproven, -1, head) + " · controls=" + key + " historical=author-added"
}

// Evaluate both a pending close and a credited span with identical rules.
func (c controlAuthority) inspect(span []string, opened time.Time, runner string) (controlFacts, error) {
	var zero controlFacts
	if len(span) < 19 || strings.Join(span[:2], "\n") != witnessHeaderFailFirst || !opened.After(c.approved) || spanImage(span) != c.record.image || runner == "" {
		return zero, fmt.Errorf("wrong or stale controls span")
	}
	_, line, why := spanOwnLines(span)
	att, ok := parseContainerAttestation(line)
	if !ok || why != "" || !c.record.admits(att) {
		return zero, fmt.Errorf("unbound controls admission")
	}
	proof, err := unpackControls(span[14])
	if err != nil {
		return zero, err
	}
	var cache string
	for _, l := range span[15:] {
		if strings.HasPrefix(l, moduleCachePrefix) {
			if cache != "" {
				return zero, fmt.Errorf("duplicate cache")
			}
			cache = strings.TrimPrefix(l, moduleCachePrefix)
		}
		if strings.HasPrefix(l, controlProofPrefix) || strings.HasPrefix(l, "|") {
			return zero, fmt.Errorf("extra controls or witnesses")
		}
	}
	facts, err := c.evaluate(att, cache, proof)
	if err != nil {
		return zero, err
	}
	for i, r := range briefVerifyRows(c.definition.final) {
		text := span[i+2]
		cells := witnessCells(text)
		if len(cells) != witnessCellBase+1 {
			return zero, fmt.Errorf("malformed control cells")
		}
		actor := evaluation.ParseRunnerCell(cells[witnessCellRunner])
		out := proof.Logs[len(proof.Logs)-12+i].Stdout
		if actor.Schema != evaluation.WitnessSchemaV1 || actor.Tree != att.source || actor.Identity != runner || strings.TrimSpace(cells[0]) != r.ID || witnessCommandOf(text) != r.Command ||
			strings.TrimSpace(cells[witnessCellResult]) != "pass exit=0 sandbox=container-netns" || strings.TrimSpace(cells[witnessCellOutput]) != "sha256:"+hashOutput(out) ||
			strings.TrimSpace(cells[witnessCellBase]) != controlsCell(i+1, proof.Binding, att.source) {
			return zero, fmt.Errorf("unbound control row %s", r.ID)
		}
	}
	return facts, nil
}

func independentControls(a, b controlFacts) bool {
	x, y := a.verifier, b.verifier
	admissiblePair := x.tier == "strong" && (y.tier == "strong" || y.tier == "any") ||
		y.tier == "strong" && x.tier == "any"
	if !admissiblePair || x.run == "" || y.run == "" || x.run == y.run || x.issue == y.issue || strings.EqualFold(x.model, y.model) || x.source != y.source {
		return false
	}
	for _, f := range []controlFacts{a, b} {
		for i, pass := range f.head {
			want := baseUnproven
			if i == 9 {
				want = baseRed
			}
			if !pass || f.parent[i] != want {
				return false
			}
		}
		for i, detected := range f.detected {
			if !detected || !f.clean[i] {
				return false
			}
		}
	}
	return true
}

func (c controlAuthority) credit(path, run, full string) error {
	root, err := adoptRepoTop(filepath.Dir(path))
	if err != nil {
		return err
	}
	current, ok := (coverageRepo{root: root}).ResolveCommit("HEAD")
	if !ok {
		return fmt.Errorf("missing committed control evidence")
	}
	_, raw, err := readAcceptanceBlob(root, current, adoptPath)
	if err != nil {
		return err
	}
	_, e := briefSectionsOf(string(raw))
	if full != e {
		return fmt.Errorf("controls require the complete committed Evidence")
	}
	reader := ordinaryGitCore(root)
	if reader.err != nil || reader.native != "" {
		return fmt.Errorf("missing committed history")
	}
	prior, large, err := reader.repo.FileAtBounded(c.record.head, adoptPath, 1<<20)
	if err != nil || large {
		return fmt.Errorf("missing frozen head brief")
	}
	v, before := briefSectionsOf(prior)
	if v != c.definition.final || !adoptPreserved(before, e) {
		return fmt.Errorf("head definition or history differs")
	}
	tail := strings.TrimPrefix(e, before)
	if strings.Count(tail, controlsMarker) != 2 || strings.Count(tail, controlProofPrefix) != 2 || strings.Count(tail, admissionBracketPrefix) != 2 {
		return fmt.Errorf("exactly two new controls runs required")
	}
	runner := scanEffectiveConfig().RoleBots["verifier"]
	if runner == "" {
		return fmt.Errorf("missing verifier role")
	}
	runner = strings.TrimSuffix(runner, "[bot]") + "[bot]"
	cc := newCreditContext(path, c.record.head, string(raw))
	var runs []controlFacts
	for _, b := range bracketChecks(string(raw)) {
		if b.header < 3 || b.bracket <= b.header {
			continue
		}
		span := cc.lines[b.header-1 : b.bracket-1]
		if len(span) < 15 || !strings.HasPrefix(span[14], controlProofPrefix) {
			continue
		}
		block := strings.Join(cc.lines[b.header-1:b.bracket], "\n")
		if !strings.Contains(tail, c.record.line()+"\n\n"+block) || b.verdict != "match" {
			return fmt.Errorf("controls require matching sealed spans")
		}
		if result := cc.credit(b); result.verdict != creditCredited {
			return fmt.Errorf("controls verifier identity or admission: %s", result.why)
		}
		m := bracketLineRe.FindStringSubmatch(cc.lines[b.bracket-1])
		if len(m) != 7 {
			return fmt.Errorf("invalid controls bracket")
		}
		opened, err := parseBracketTime(m[5])
		if err != nil {
			return err
		}
		f, err := c.inspect(span, opened, runner)
		if err != nil {
			return err
		}
		if strings.Contains(before, f.verifier.run) || len(runs) == 1 && !strings.Contains(run, block) {
			return fmt.Errorf("replayed or noncurrent control run")
		}
		runs = append(runs, f)
	}
	if len(runs) != 2 || !independentControls(runs[0], runs[1]) {
		return fmt.Errorf("two independent complete controls runs required")
	}
	return nil
}

func controlsPlan(path, verify, full, run, descriptor string, audit bool) (protectedPlan, string) {
	c, err := controlsAuthority(path, verify, full, descriptor)
	if err == nil && audit {
		err = c.credit(path, run, full)
	}
	if err != nil {
		return protectedPlan{}, "protected table: controls: " + err.Error()
	}
	revisions := map[string]string{}
	for _, row := range briefVerifyRows(verify) {
		revisions[row.ID] = c.record.head
	}
	return protectedPlan{Verify: verify, Evidence: run, Revisions: revisions, Prospective: c.record.record, Controls: c.record.head}, ""
}
