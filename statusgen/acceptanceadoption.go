package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/medici-finance/assay/gitcore"
	"github.com/medici-finance/assay/statusgen/evaluation"
)

const (
	adoptRepo = "medici-finance/assay"
	adoptPath = "docs/streams/forge-neutral/brief-51-store-injected-mirror-read-through-coordinator-and-shared-refresh-gate-port.md"
)

// The delivered coordinates and the row 10 commands derived from them. They
// are variables only so a test can bind a scripted repository history; no
// production code assigns them (TestAdoptCoordsFixed). adoptBindCoords is
// the test's single rebinding point.
var (
	adoptDelivery = "8d7308e4f8db3c042f29898113694f7a79264511"
	adoptParent   = "2f2fa9f4bfc475463212e2d8ca2e754432b508c6"
	adoptBlob     = "a9fc906c787d12b9f5d8f3c4d0819481a8300702"
	adoptPin      = "9799b72920467e655bffa481b4b09cead435e604"
	adoptAudit    = adoptAuditFor(adoptDelivery, adoptParent)
	adoptControl  = adoptControlFor(adoptAudit)
)

func adoptAuditFor(delivery, parent string) string {
	return "statusgen --root . --consumers --brief forge-neutral/51 --delivery " + delivery + " --base " + parent
}

func adoptControlFor(audit string) string {
	return "if test ! -e forgeread/refresh/coordinator.go && test ! -e forgeread/refresh/gate.go; then exit 42; fi; grep -q '^type Coordinator struct {' forgeread/refresh/coordinator.go && grep -q '^type Gate interface {' forgeread/refresh/gate.go && " + audit
}

// adoptIsCoordinator reports whether a brief path names the coordinator,
// however --root was spelled: absolute, "./"-prefixed or repository-relative.
// Readers pass paths joined under the root as given, so with --root . the path
// is exactly adoptPath with no leading separator. Over-matching a same-named
// path in another tree only adds a refusal; it never grants credit, because
// adoptionPlan still requires the path relative to the repository top.
func adoptIsCoordinator(p string) bool {
	s := path.Clean(filepath.ToSlash(p))
	return s == adoptPath || strings.HasSuffix(s, "/"+adoptPath)
}

// coordinatorHistory authenticates the one delivered definition. The returned
// table is historical input only. It supplies neither an original nor approval.
func coordinatorHistory(root string) (string, error) {
	if gitcore.OriginConfigInjected() {
		return "", fmt.Errorf("injected Git configuration cannot supply repository authority")
	}
	origin, err := gitcore.OriginAuthority(root)
	if err != nil || remoteHost(origin) != "github.com" {
		return "", fmt.Errorf("cannot determine GitHub repository")
	}
	repo := originOwnerRepo(strings.TrimSpace(origin))
	if repo != adoptRepo {
		return "", fmt.Errorf("adoption requires the original Assay repository")
	}
	r := ordinaryGitCore(root)
	if r.err != nil || r.native != "" || r.prefix != "" {
		return "", fmt.Errorf("canonical repository root unavailable")
	}
	if shallow, ok := (coverageRepo{root: root}).IsShallow(); !ok || shallow {
		return "", fmt.Errorf("full delivery history required")
	}
	// Validate the actual merge against its first parent. This calls only the
	// ancestry checker. No table is read from or attributed to that parent.
	parents, why := deliveryBaseCoordinates(root, adoptDelivery, adoptParent)
	if why != "" {
		return "", fmt.Errorf("adoption history: %s", why)
	}
	if len(parents) != 2 || parents[0] != adoptParent {
		return "", fmt.Errorf("unexpected delivery parents")
	}
	tree, err := r.repo.TreeEntries(adoptParent, true, true)
	if err != nil {
		return "", fmt.Errorf("read delivery parent: %w", err)
	}
	for _, entry := range tree {
		if entry.Path == adoptPath {
			return "", fmt.Errorf("existing baseline requires ordinary acceptance")
		}
	}
	id, err := r.repo.TreeishID(adoptDelivery, adoptPath)
	if err != nil || id != adoptBlob {
		return "", fmt.Errorf("delivered brief blob unavailable or different")
	}
	raw, large, err := r.repo.FileAtBounded(adoptDelivery, adoptPath, 1<<20)
	if err != nil || large {
		return "", fmt.Errorf("cannot read delivered brief")
	}
	verify, _ := briefSectionsOf(raw)
	rows := briefVerifyRows(verify)
	if len(rows) != 12 {
		return "", fmt.Errorf("expected twelve delivered obligations")
	}
	for i, row := range rows {
		if row.ID != strconv.Itoa(i+1) {
			return "", fmt.Errorf("wrong delivered obligation at position %d", i+1)
		}
	}
	return verify, nil
}

// adoptRefreshDir is the delivered package's directory in the repository
// tree. It is read through Git as data and is never imported: statusgen links
// only the forgeread root package.
var adoptRefreshDir = path.Join("forgeread", "refresh")

// A zero value is unproven. Only a completed inspection can attest absence.
// These facts are distinct from the network-off routing audit and its exit code.
type adoptFacts struct{ readable, coordinator, gate bool }

func adoptTreeFacts(root, rev string) (adoptFacts, error) {
	if !isObjectID(rev) {
		return adoptFacts{}, fmt.Errorf("expected full commit ID")
	}
	r := ordinaryGitCore(root)
	if r.err != nil || r.native != "" || r.prefix != "" {
		return adoptFacts{}, fmt.Errorf("cannot inspect canonical tree")
	}
	entries, err := r.repo.TreeEntries(rev, true, true)
	if err != nil {
		return adoptFacts{}, fmt.Errorf("read control tree: %w", err)
	}
	var f adoptFacts
	for _, entry := range entries {
		var name string
		var result *bool
		if path.Dir(entry.Path) != adoptRefreshDir {
			continue
		}
		switch path.Base(entry.Path) {
		case "coordinator.go":
			name, result = "Coordinator", &f.coordinator
		case "gate.go":
			name, result = "Gate", &f.gate
		default:
			continue
		}
		src, large, err := r.repo.FileAtBounded(rev, entry.Path, 1<<20)
		if err != nil || large {
			return adoptFacts{}, fmt.Errorf("cannot read production source %s", entry.Path)
		}
		*result, err = adoptDeclared(entry.Path, src, name)
		if err != nil {
			return adoptFacts{}, err
		}
	}
	f.readable = true
	return f, nil
}

func adoptDeclared(path, src, name string) (bool, error) {
	file, err := parser.ParseFile(token.NewFileSet(), path, src, parser.SkipObjectResolution)
	if err != nil || file.Name.Name != "refresh" {
		return false, fmt.Errorf("invalid production source %s", path)
	}
	found := false
	for _, d := range file.Decls {
		decl, ok := d.(*ast.GenDecl)
		if !ok || decl.Tok != token.TYPE {
			continue
		}
		for _, s := range decl.Specs {
			t := s.(*ast.TypeSpec)
			if t.Name.Name != name {
				continue
			}
			_, isStruct := t.Type.(*ast.StructType)
			_, isInterface := t.Type.(*ast.InterfaceType)
			expected := name == "Coordinator" && isStruct || name == "Gate" && isInterface
			if found || t.Assign.IsValid() || !expected {
				return false, fmt.Errorf("ambiguous or unexpected declaration of %s", name)
			}
			found = true
		}
	}
	return found, nil
}

// This format has no optional or unordered fields. The descriptor locates
// records. Nothing in it supplies approval or previously earned credit.
const (
	adoptMarker     = "Verification-Table: adoption-v1"
	adoptRecordPath = "docs/acceptance/forge-neutral-51-v1.txt"
)

type adoptRecord struct {
	record, review, control, controlReview, image string
	approvals                                     [3]string
}

func (a adoptRecord) line() string {
	return fmt.Sprintf("%s record=%s review=%s control=%s control-review=%s image=%s first=%s second=%s third=%s", adoptMarker, a.record, a.review, a.control, a.controlReview, a.image, a.approvals[0], a.approvals[1], a.approvals[2])
}

var adoptReviewRE = regexp.MustCompile("^[1-9][0-9]{0,9}/[1-9][0-9]{0,17}$")

func parseAdoption(line string) (adoptRecord, error) {
	var a adoptRecord
	fields := strings.Fields(line)
	if len(fields) != 10 {
		return a, fmt.Errorf("expected one complete adoption-v1 descriptor")
	}
	for i, p := range []*string{&a.record, &a.review, &a.control, &a.controlReview, &a.image, &a.approvals[0], &a.approvals[1], &a.approvals[2]} {
		_, *p, _ = strings.Cut(fields[i+2], "=")
	}
	if line != a.line() || len(a.record) != 40 || len(a.control) != 40 || !isObjectID(a.record) || !isObjectID(a.control) || a.record == a.control ||
		!sha256DigestRe.MatchString(a.image) || !adoptReviewRE.MatchString(a.review) || !adoptReviewRE.MatchString(a.controlReview) || a.review == a.controlReview {
		return a, fmt.Errorf("invalid adoption coordinates")
	}
	seen := map[int64]bool{}
	for _, u := range a.approvals {
		l, ok := parseRulingURL(u)
		if !ok || l.GitLab || l.Repo != adoptRepo || l.CommentID <= 0 || l.Issue <= 0 || seen[l.CommentID] || u != fmt.Sprintf("https://github.com/%s/issues/%d#issuecomment-%d", adoptRepo, l.Issue, l.CommentID) {
			return a, fmt.Errorf("expected three distinct canonical adoption links")
		}
		seen[l.CommentID] = true
	}
	return a, nil
}

type adoptDefinition struct {
	original, pinned, final string
}

func (d adoptDefinition) recordText(image string) string {
	return fmt.Sprintf("acceptance-adoption v1\nrepo=%s\nbrief=%s\ndelivery=%s\nbase=%s\nblob=%s\nverify=%s\nimage=%s\n", adoptRepo, adoptPath, adoptDelivery, adoptParent, adoptBlob, verifyTableSHA256(d.original), image)
}
func (d adoptDefinition) payloads(a adoptRecord) [3]string {
	first := fmt.Sprintf("Approve %srecord=%s\nreview=%s", d.recordText(a.image), a.record, a.review)
	second := fmt.Sprintf("%s\nfirst=%s\namendment=%s\nrows=10.Command\npinned=%s", first, a.approvals[0], adoptPin, verifyTableSHA256(d.pinned))
	third := fmt.Sprintf("%s\nsecond=%s\ncontrol=%s\ncontrol-review=%s\nfinal=%s", second, a.approvals[1], a.control, a.controlReview, verifyTableSHA256(d.final))
	return [3]string{first, second, third}
}

// Only the code span of command 10 can change. Whole-section equality
// preserves whitespace, shell, classes, ordering, prose and expectations.
func amendAdoptCommand(table, next string) (string, error) {
	rows := briefVerifyRows(table)
	if len(rows) != 12 || rows[9].ID != "10" {
		return "", fmt.Errorf("expected twelve ordered obligations")
	}
	old := "`" + rows[9].Command + "`"
	if strings.Count(table, old) != 1 {
		return "", fmt.Errorf("ambiguous row 10 command")
	}
	updated := strings.Replace(table, old, "`"+next+"`", 1)
	got := briefVerifyRows(updated)
	if len(got) != 12 || got[9].Command != next {
		return "", fmt.Errorf("invalid amended command")
	}
	return updated, nil
}

func adoptPreserved(old, next string) bool {
	return next == old || strings.HasPrefix(next, old+"\n")
}

func adoptHistory(root, verify, full string, a adoptRecord) (adoptDefinition, error) {
	return replayAdoptHistory(root, verify, full, a, nil)
}

// The optional v2 check can only reject a revision. All v1 requirements
// remain in force, including replay of transient edits and deletions.
func replayAdoptHistory(root, verify, full string, a adoptRecord, check func(string, string) error) (adoptDefinition, error) {
	var d adoptDefinition
	original, err := coordinatorHistory(root)
	if err != nil {
		return d, err
	}
	d.original = original
	d.pinned, err = amendAdoptCommand(original, adoptAudit)
	if err != nil {
		return d, err
	}
	d.final, err = amendAdoptCommand(d.pinned, adoptControl)
	if err != nil {
		return d, err
	}
	if verify != d.final {
		return d, fmt.Errorf("current Verify differs from the exact control")
	}
	r := ordinaryGitCore(root)
	if r.err != nil || r.native != "" {
		return d, fmt.Errorf("unreadable adoption history")
	}
	// Follow every change to either object, including deletions and reverts.
	// A deletion makes the blob lookup fail closed.
	log, err := adoptChanges(root, r, adoptDelivery, adoptPath, adoptRecordPath)
	if err != nil {
		return d, fmt.Errorf("cannot inspect adoption history")
	}
	raw, large, err := r.repo.FileAtBounded(adoptDelivery, adoptPath, 1<<20)
	if err != nil || large {
		return d, fmt.Errorf("delivery unavailable")
	}
	_, prior := briefSectionsOf(raw)
	if check != nil {
		if err := check(adoptDelivery, raw); err != nil {
			return d, err
		}
	}
	pinned, recorded, controlled := false, false, false
	for _, rev := range log {
		raw, large, err := r.repo.FileAtBounded(rev, adoptPath, 1<<20)
		if err != nil || large {
			return d, fmt.Errorf("missing brief at %s", rev)
		}
		if check != nil {
			if err := check(rev, raw); err != nil {
				return d, err
			}
		}
		v, e := briefSectionsOf(raw)
		if !adoptPreserved(prior, e) {
			return d, fmt.Errorf("historical Evidence changed at %s", rev)
		}
		prior = e
		switch rev {
		case adoptPin:
			pinned = true
		case a.record:
			if !pinned {
				return d, fmt.Errorf("record precedes pinned audit")
			}
			if recorded {
				return d, fmt.Errorf("duplicate adoption record")
			}
			recorded = true
		case a.control:
			if !recorded {
				return d, fmt.Errorf("control precedes record")
			}
			controlled = true
		}
		expected := original
		if pinned {
			expected = d.pinned
		}
		if controlled {
			expected = d.final
		}
		if v != expected {
			return d, fmt.Errorf("unexpected table change at %s", rev)
		}
		if !recorded {
			tree, err := r.repo.TreeEntries(rev, true, true)
			if err != nil {
				return d, fmt.Errorf("cannot inspect pre-adoption tree")
			}
			for _, entry := range tree {
				if entry.Path == adoptRecordPath {
					return d, fmt.Errorf("unreviewed record precedes adoption")
				}
			}
		} else {
			record, large, err := r.repo.FileAtBounded(rev, adoptRecordPath, 16384)
			if err != nil || large || record != d.recordText(a.image) {
				return d, fmt.Errorf("adoption record drift at %s", rev)
			}
		}
	}
	if !controlled || !adoptPreserved(prior, full) {
		return d, fmt.Errorf("incomplete adoption sequence or altered Evidence")
	}
	return d, nil
}

// adoptChanges lists, oldest first, the first-parent commits after from that
// change any of paths against their first parent: the commits a path-limited
// first-parent log selects. It reuses the recorded first-parent walk and
// compares object IDs through the typed reader, so it adds no Git launch.
// Absence is a state; any other read error fails closed.
func adoptChanges(root string, r gitCoreRead, from string, paths ...string) ([]string, error) {
	walk, err := transitionFirstParents(root, from)
	if err != nil {
		return nil, err
	}
	idAt := func(rev, path string) (string, error) {
		id, err := r.repo.TreeishID(rev, path)
		if errors.Is(err, object.ErrEntryNotFound) || errors.Is(err, object.ErrDirectoryNotFound) {
			return "", nil
		}
		return id, err
	}
	var out []string
	for _, rev := range strings.Fields(string(walk)) {
		parents, err := r.repo.ParentHashes(rev)
		if err != nil || len(parents) == 0 {
			return nil, fmt.Errorf("no first parent for %s", rev)
		}
		for _, path := range paths {
			now, err := idAt(rev, path)
			if err != nil {
				return nil, err
			}
			before, err := idAt(parents[0], path)
			if err != nil {
				return nil, err
			}
			if now != before {
				out = append(out, rev)
				break
			}
		}
	}
	return out, nil
}

// The independent review must cover the exact content merged. A merge
// resolution that changed it cannot borrow approval of the branch head.
// Only a true two-parent merge qualifies: a squash or rebase merge of the
// record or control PR leaves no reviewed head as a parent, so it is refused
// and that PR must be merged again with a merge commit. Reviewer independence
// is from the PR author; the record and control PRs may share a reviewer.
func adoptReview(c *ghClient, root, ref, merge, path string, reviewers []string) (time.Time, error) {
	var zero time.Time
	pr, id, _ := strings.Cut(ref, "/")
	repo := ordinaryGitCore(root)
	if repo.err != nil || repo.native != "" {
		return zero, fmt.Errorf("review tree unreadable")
	}
	parents, err := repo.repo.ParentHashes(merge)
	if err != nil || len(parents) != 2 {
		return zero, fmt.Errorf("expected reviewed two-parent merge")
	}
	before, err := repo.repo.TreeishID(parents[1], path)
	after, e := repo.repo.TreeishID(merge, path)
	if err != nil || e != nil || before == "" || before != after {
		return zero, fmt.Errorf("reviewed blob differs from merge")
	}
	endpoint := c.base + "/repos/" + adoptRepo + "/pulls/" + pr
	var pull struct {
		Merged   bool
		Merge    string    `json:"merge_commit_sha"`
		MergedAt time.Time `json:"merged_at"`
		User     struct{ Login string }
		Head     struct{ SHA string }
	}
	raw, status, err := c.get(endpoint)
	if err != nil || status != 200 || json.Unmarshal(raw, &pull) != nil || !pull.Merged || pull.Merge != merge || pull.Head.SHA != parents[1] || pull.User.Login == "" {
		return zero, fmt.Errorf("cannot corroborate reviewed merge")
	}
	var review struct {
		ID        int64
		State     string
		Commit    string    `json:"commit_id"`
		Submitted time.Time `json:"submitted_at"`
		User      struct{ Login string }
	}
	raw, status, err = c.get(endpoint + "/reviews/" + id)
	if err != nil || status != 200 || json.Unmarshal(raw, &review) != nil || strconv.FormatInt(review.ID, 10) != id || review.State != "APPROVED" || review.Commit != parents[1] || review.Submitted.IsZero() || review.Submitted.After(pull.MergedAt) || strings.EqualFold(review.User.Login, pull.User.Login) || !slices.Contains(reviewers, review.User.Login) {
		return zero, fmt.Errorf("missing independent approval of %s", path)
	}
	return pull.MergedAt, nil
}

// adoptRepoTop selects the repository through the canonical typed discovery
// only. Where provenanceRepoTop would fall back to a native launch, adoption
// refuses instead: every later read here already requires the typed reader.
func adoptRepoTop(dir string) (string, error) {
	read := gitCoreFor(dir)
	if read.err != nil {
		return "", read.err
	}
	if read.native != "" {
		return "", fmt.Errorf("native repository discovery required: %s", read.native)
	}
	why, err := read.repo.NativeDiscoveryReason()
	if err != nil {
		return "", err
	}
	if why != "" || configCountNative() || os.Getenv("GIT_CONFIG_PARAMETERS") != "" {
		return "", fmt.Errorf("native repository discovery required")
	}
	return read.top, nil
}

func adoptionPlan(path, verify, full, run, line string, audit bool) (protectedPlan, string) {
	fail := func(why string) (protectedPlan, string) { return protectedPlan{}, "protected table: adoption: " + why }
	a, err := parseAdoption(line)
	if err != nil {
		return fail(err.Error())
	}
	if !transitionForge {
		return fail("could-not-check human authority: --acceptance-forge is required")
	}
	root, err := adoptRepoTop(filepath.Dir(path))
	if err != nil {
		return fail("repository unavailable")
	}
	rel, ok := relWithin(root, path)
	if !ok || filepath.ToSlash(rel) != adoptPath {
		return fail("wrong coordinator path")
	}
	d, err := adoptHistory(root, verify, full, a)
	if err != nil {
		return fail(err.Error())
	}
	client := transitionClient
	if client == nil {
		client = rulingForgeClient
	}
	c := client()
	reviewers := modelReviewer()
	if c == nil || !reviewers.configured() || reviewers.Forge != forgeGitHub {
		return fail("independent reviewer unavailable")
	}
	recordAt, err := adoptReview(c, root, a.review, a.record, adoptRecordPath, reviewers.Logins)
	if err != nil {
		return fail(err.Error())
	}
	controlAt, err := adoptReview(c, root, a.controlReview, a.control, adoptPath, reviewers.Logins)
	if err != nil {
		return fail(err.Error())
	}
	approved, err := adoptRulings(c, scanEffectiveConfig().HumanLogins, d, a, recordAt, controlAt)
	if err != nil {
		return fail(err.Error())
	}
	if audit {
		if err := adoptCredit(root, path, run, full, d, a, approved); err != nil {
			return fail(err.Error())
		}
	}
	revisions := make(map[string]string)
	for _, row := range briefVerifyRows(d.final) {
		revisions[row.ID] = a.record
	}
	revisions["10"] = a.control
	return protectedPlan{Verify: d.final, Evidence: run, Prospective: a.record, Revisions: revisions}, ""
}

func adoptRunKey(a adoptRecord, source, run string) string {
	return verifyTableSHA256(a.line() + "\n" + source + "\n" + run)
}

func adoptStep(id string) string {
	if id == "10" {
		return "declarations-absent/declarations-present+pinned-audit"
	}
	return "test-failure/pass"
}

func adoptPair(row string, expected verifyRow, key, source, runner string) error {
	cells := witnessCells(row)
	if len(cells) != witnessCellBase+1 {
		return fmt.Errorf("row %s has malformed witness cells", expected.ID)
	}
	actor := evaluation.ParseRunnerCell(cells[witnessCellRunner])
	if strings.TrimSpace(cells[0]) != expected.ID || witnessCommandOf(row) != expected.Command ||
		actor.Schema != evaluation.WitnessSchemaV1 || actor.Tree != source || actor.Identity != runner ||
		witnessStateOf(row) != statePass || witnessSandboxOf(row) != sandboxContainerNetns || strings.TrimSpace(cells[witnessCellResult]) != "pass exit=0 sandbox=container-netns" {
		return fmt.Errorf("row %s lacks the bound head pass", expected.ID)
	}
	f, ok := failFirstOf(row)
	exit := 1
	if expected.ID == "10" {
		exit = 42
	}
	want := failFirstCell(ffShort(adoptParent), baseRed, exit, source) + " · delivering=" + ffShort(adoptDelivery) + " · adoption=" + key + " step=" + adoptStep(expected.ID) + " output=" + f.OutputDigest + " log=" + f.LogName
	if !ok || f.OutputDigest == "" || f.LogName == "" || strings.TrimSpace(cells[witnessCellBase]) != want {
		return fmt.Errorf("row %s has no bound substantive failure", expected.ID)
	}
	if (f.OutputDigest == "sha256:"+verifyTableSHA256("")) != (expected.ID == "10") {
		return fmt.Errorf("row %s has no bound substantive failure", expected.ID)
	}
	return nil
}

// Inspect the exact, single admitted table. No row or metadata can be
// borrowed from an older run, even when the older run has the same commands.
func adoptWitness(run string, d adoptDefinition, a adoptRecord, approved time.Time, base, head adoptFacts, verifier string) (containerAttestation, error) {
	var zero containerAttestation
	if !base.readable || base.coordinator || base.gate || !head.readable || !head.coordinator || !head.gate {
		return zero, fmt.Errorf("declaration control is unproven")
	}
	checks := bracketChecks(run)
	if len(checks) != 1 || checks[0].verdict != "match" || checks[0].header < 1 {
		return zero, fmt.Errorf("one closed matching admission bracket required")
	}
	check := checks[0]
	lines := strings.Split(run, "\n")
	span := lines[check.header-1 : check.bracket-1]
	if spanImage(span) != a.image {
		return zero, fmt.Errorf("runner release image mismatch")
	}
	_, line, why := spanOwnLines(span)
	att, ok := parseContainerAttestation(line)
	if !ok || why != "" || att.version != 1 || att.repo != adoptRepo || att.brief != adoptPath || att.tier != "strong" || !isObjectID(att.source) || verifier == "" {
		return zero, fmt.Errorf("wrong verification admission")
	}
	m := bracketLineRe.FindStringSubmatch(lines[check.bracket-1])
	if len(m) != 7 {
		return zero, fmt.Errorf("invalid admission bracket")
	}
	opened, err := parseBracketTime(m[5])
	if err != nil || !opened.After(approved) {
		return zero, fmt.Errorf("admission predates final approval")
	}
	rows := briefVerifyRows(d.final)
	if len(rows) != 12 || len(span) < 14 || strings.Join(span[:2], "\n") != witnessHeaderFailFirst {
		return zero, fmt.Errorf("expected twelve ordered pairs")
	}
	key := adoptRunKey(a, att.source, att.run)
	seen := map[string]bool{}
	for i, row := range rows {
		text := span[i+2]
		if err := adoptPair(text, row, key, att.source, verifier); err != nil {
			return zero, err
		}
		f, _ := failFirstOf(text)
		if seen[f.LogName] || f.LogName != fmt.Sprintf("row-%06d.log", i+1) {
			return zero, fmt.Errorf("repeated base evidence")
		}
		seen[f.LogName] = true
	}
	for i, s := range lines {
		if isWitnessRow(s) && !isWitnessHeaderLine(s) && !witnessSeparatorLine(s) && (i < check.header+1 || i >= check.header+13) {
			return zero, fmt.Errorf("unexpected witness outside bound table")
		}
	}
	return att, nil
}

// The descriptor is a type discriminator only. The host always re-plans
// against the forge and the admitted source on both sides of the bracket.
func adoptionFile(path string) bool {
	if path == "" {
		return false
	}
	_, line, _, why := readAcceptanceRecord(path)
	if why != "" {
		return false
	}
	if strings.HasPrefix(line, controlsMarker) {
		_, err := parseControls(line)
		return err == nil
	}
	_, err := parseAdoption(line)
	return err == nil
}

func adoptExecution(line, attestation, image, base, delivery string) (string, error) {
	a, err := parseAdoption(line)
	if err != nil {
		return "", err
	}
	att, ok := parseContainerAttestation(attestation)
	if !ok || att.version != 1 || att.repo != adoptRepo || att.brief != adoptPath || att.tier != "strong" || image != a.image || base != adoptParent || delivery != adoptDelivery {
		return "", fmt.Errorf("adoption requires the reviewed runner, coordinator admission and exact delivery")
	}
	return adoptRunKey(a, att.source, att.run), nil
}
