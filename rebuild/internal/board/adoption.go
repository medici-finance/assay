package board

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
)

// One brief of this project was delivered before its acceptance table existed on main. Its table was adopted afterwards
// in a fixed order: a reviewed record of what was delivered, two approvals, a reviewed change of row 10, a third
// approval. Every step is read back from history and from the forge before a run of that brief counts.

const (
	adoptedRepo     = "medici-finance/assay"
	adoptedDelivery = "8d7308e4f8db3c042f29898113694f7a79264511"
	adoptedParent   = "2f2fa9f4bfc475463212e2d8ca2e754432b508c6"
	adoptedBlob     = "a9fc906c787d12b9f5d8f3c4d0819481a8300702"
	adoptedPin      = "9799b72920467e655bffa481b4b09cead435e604"
	adoptionMark    = verificationTable + " adoption-v1"
	controlsMark    = verificationTable + " adoption-v2"
	adoptionRecord  = "docs/acceptance/forge-neutral-51-v1.txt"
	refreshDir      = "forgeread/refresh"
	pinnedAudit     = "statusgen --root . --consumers --brief forge-neutral/51 --delivery " + adoptedDelivery + " --base " + adoptedParent
	declaredCheck   = "if test ! -e forgeread/refresh/coordinator.go && test ! -e forgeread/refresh/gate.go; then exit 42; fi; " +
		"grep -q '^type Coordinator struct {' forgeread/refresh/coordinator.go && grep -q '^type Gate interface {' forgeread/refresh/gate.go && " + pinnedAudit
)

func isCoordinatorBrief(p string) bool {
	return strings.HasSuffix("/"+path.Clean(filepath.ToSlash(p)), "/"+coordinatorBrief)
}

// adoption is a brief being judged by its adopted table.
type adoption struct {
	v                       *View
	bf                      *BriefFile
	run                     string
	forge                   *rulings
	root                    string // the repository's top
	original, pinned, final string // the table as delivered, with the pinned audit in row 10, and with the full check there
}

func (d *adoption) git() *gitReader { return d.v.git }

// adopted judges a run that carries an adoption mark of either version.
func (v *View) adopted(bf *BriefFile, run, mark string) (plan acceptancePlan, refusal string) {
	d := &adoption{v: v, bf: bf, run: run, forge: v.rulings(adoptedRepo)}
	err := error(nil)
	if strings.HasPrefix(mark, controlsMark) {
		if plan, err = d.byControls(mark); err != nil {
			return acceptancePlan{}, "protected table: controls: " + err.Error()
		}
	} else if plan, err = d.byRecord(mark); err != nil {
		return acceptancePlan{}, "protected table: adoption: " + err.Error()
	}
	plan.Evidence = run
	return plan, ""
}

// adoptionLine names the commits, reviews, runner image and approvals of an adoption.
type adoptionLine struct {
	record, review, control, controlReview, image string
	approvals                                     [3]string
}

func (a adoptionLine) String() string {
	return fmt.Sprintf("%s record=%s review=%s control=%s control-review=%s image=%s first=%s second=%s third=%s", adoptionMark,
		a.record, a.review, a.control, a.controlReview, a.image, a.approvals[0], a.approvals[1], a.approvals[2])
}

var (
	reviewRefRe = regexp.MustCompile("^[1-9][0-9]{0,9}/[1-9][0-9]{0,17}$")
	fullSHA1Re  = regexp.MustCompile(`^[0-9a-f]{40}$`)
)

func valuesOf(fields []string, into ...*string) {
	for i, p := range into {
		_, *p, _ = strings.Cut(fields[i], "=")
	}
}

// ownRuling is the comment an approval link names, 0 unless the link is written exactly as this repository's are.
func ownRuling(link string) int64 {
	l, ok := parseRuling(link)
	if !ok || l.host != "" || l.repo != adoptedRepo || l.issue <= 0 || l.comment <= 0 ||
		link != fmt.Sprintf("https://github.com/%s/issues/%d#issuecomment-%d", adoptedRepo, l.issue, l.comment) {
		return 0
	}
	return l.comment
}

func readAdoption(line string) (a adoptionLine, err error) {
	f := strings.Fields(line)
	if len(f) != 10 {
		return a, errors.New("expected one complete adoption-v1 descriptor")
	}
	valuesOf(f[2:], &a.record, &a.review, &a.control, &a.controlReview, &a.image, &a.approvals[0], &a.approvals[1], &a.approvals[2])
	if line != a.String() || !fullSHA1Re.MatchString(a.record) || !fullSHA1Re.MatchString(a.control) || a.record == a.control || !prefixedSumRe.MatchString(a.image) ||
		!reviewRefRe.MatchString(a.review) || !reviewRefRe.MatchString(a.controlReview) || a.review == a.controlReview {
		return a, errors.New("invalid adoption coordinates")
	}
	seen := map[int64]bool{0: true}
	for _, link := range a.approvals {
		id := ownRuling(link)
		if seen[id] {
			return a, errors.New("expected three distinct canonical adoption links")
		}
		seen[id] = true
	}
	return a, nil
}

// recordText is what the reviewed record file must say.
func (d *adoption) recordText(image string) string {
	return fmt.Sprintf("acceptance-adoption v1\nrepo=%s\nbrief=%s\ndelivery=%s\nbase=%s\nblob=%s\nverify=%s\nimage=%s\n",
		adoptedRepo, coordinatorBrief, adoptedDelivery, adoptedParent, adoptedBlob, hexSum(d.original), image)
}

// payloads are the exact texts of the three approvals; each repeats the one before it.
func (d *adoption) payloads(a adoptionLine) (texts [3]string) {
	texts[0] = fmt.Sprintf("Approve %srecord=%s\nreview=%s", d.recordText(a.image), a.record, a.review)
	texts[1] = fmt.Sprintf("%s\nfirst=%s\namendment=%s\nrows=10.Command\npinned=%s", texts[0], a.approvals[0], adoptedPin, hexSum(d.pinned))
	texts[2] = fmt.Sprintf("%s\nsecond=%s\ncontrol=%s\ncontrol-review=%s\nfinal=%s", texts[1], a.approvals[1], a.control, a.controlReview, hexSum(d.final))
	return texts
}

func (d *adoption) byRecord(mark string) (plan acceptancePlan, err error) {
	a, err := readAdoption(mark)
	if err != nil {
		return plan, err
	}
	if !d.v.Approvals {
		return plan, errNoForge
	}
	if d.open() != nil {
		return plan, errors.New("repository unavailable")
	}
	if err := d.place(); err != nil {
		return plan, err
	}
	if err := d.replay(a, nil); err != nil {
		return plan, err
	}
	reviewers := d.v.cfg.githubReviewers()
	if len(reviewers) == 0 {
		return plan, errors.New("independent reviewer unavailable")
	}
	recorded, err := d.reviewed(a.review, a.record, adoptionRecord, reviewers)
	if err != nil {
		return plan, err
	}
	controlled, err := d.reviewed(a.controlReview, a.control, coordinatorBrief, reviewers)
	if err != nil {
		return plan, err
	}
	approved, err := d.approved(a, recorded, controlled)
	if err != nil {
		return plan, err
	}
	if err := d.credited(a, approved); err != nil {
		return plan, err
	}
	plan.Verify, plan.Revisions = d.final, map[string]string{}
	for _, row := range compileRows(d.final) {
		plan.Revisions[row.ID] = a.record
	}
	plan.Revisions["10"] = a.control
	return plan, nil
}

// githubReviewers are the logins of the bound reviewer, none when it does not review on GitHub.
func (c *Config) githubReviewers() []string {
	slug := lower(c.RoleBots["reviewer"])
	ident, ok := c.BotIdents[slug]
	if slug == "" {
		return nil
	} else if !ok {
		ident = BotIdentity{Forge: "github", Slug: slug}
	}
	if ident.Forge != "github" {
		return nil
	}
	return ident.acceptedLogins()
}

func (d *adoption) open() error {
	why := alteredGit()
	d.root = d.v.git.line("rev-parse", "--show-toplevel")
	switch {
	case why != "":
	case !d.git().complete():
		why = "shallow metadata is present; preserve native boundary grammar and history policy"
	case d.git().line("config", "--local", "--type=bool", "core.bare") == "true":
		why = "repository declares core.bare"
	case d.git().line("config", "--local", "core.worktree") != "":
		why = "repository declares core.worktree"
	case d.root == "":
		return errors.New("repository does not exist")
	default:
		return nil
	}
	return errors.New("native repository discovery required: " + why)
}

func (d *adoption) place() error {
	root, err1 := filepath.EvalSymlinks(d.root)
	at, err2 := filepath.EvalSymlinks(d.bf.Path)
	if err := errors.Join(err1, err2); err == nil {
		if at, err = filepath.Abs(at); err == nil {
			if rel, err := filepath.Rel(root, at); err == nil && filepath.ToSlash(rel) == coordinatorBrief {
				return nil
			}
		}
	}
	return errors.New("wrong coordinator path")
}

// plainObjects is whether objects read the same with and without git's replacements, grafts and environment.
func (d *adoption) plainObjects() bool {
	for _, name := range append([]string{"GIT_REPLACE_REF_BASE", "GIT_GRAFT_FILE"}, repoEnvironment...) {
		if _, set := os.LookupEnv(name); set {
			return false
		}
	}
	if d.open() != nil || d.git().line("for-each-ref", "--count=1", "refs/replace/") != "" {
		return false
	}
	grafts, err := os.ReadFile(filepath.Join(d.root, d.git().line("rev-parse", "--git-path", "info/grafts")))
	return os.IsNotExist(err) || err == nil && strings.TrimSpace(string(grafts)) == ""
}

var errTooLarge = errors.New("not a file of an accepted size")

// file is an ordinary file's text in a commit, up to a size.
func (d *adoption) file(rev, rel string, limit int) (string, error) {
	raw, err := d.git().show(rev, rel)
	if err == nil && len(raw) > limit {
		err = errTooLarge
	}
	return string(raw), err
}

func (d *adoption) blob(rev, rel string) string {
	if c := d.git().commit(rev); c != nil {
		return d.git().at(c, rel)
	}
	return ""
}

// delivered reads the table as the delivery left it, once the delivery is shown to be the one meant.
func (d *adoption) delivered() error {
	repo, _ := originOnGitHub(d.root)
	switch {
	case injectedConfig():
		return errors.New("injected Git configuration cannot supply repository authority")
	case repo == "":
		return errors.New("cannot determine GitHub repository")
	case repo != adoptedRepo:
		return errors.New("adoption requires the original Assay repository")
	case !d.plainObjects():
		return errors.New("canonical repository root unavailable")
	}
	parents, why := d.v.deliveryParents(coordinates{delivery: adoptedDelivery, base: adoptedParent, original: adoptedParent})
	if why != "" {
		return errors.New("adoption history: " + why)
	}
	if len(parents) != 2 || parents[0] != adoptedParent {
		return errors.New("unexpected delivery parents")
	}
	if d.blob(adoptedParent, coordinatorBrief) != "" {
		return errors.New("existing baseline requires ordinary acceptance")
	}
	if d.blob(adoptedDelivery, coordinatorBrief) != adoptedBlob {
		return errors.New("delivered brief blob unavailable or different")
	}
	raw, err := d.file(adoptedDelivery, coordinatorBrief, 1<<20)
	if err != nil {
		return errors.New("cannot read delivered brief")
	}
	d.original, _ = sectionsOf(raw)
	rows := compileRows(d.original)
	if len(rows) != 12 {
		return errors.New("expected twelve delivered obligations")
	}
	for i, row := range rows {
		if row.ID != strconv.Itoa(i+1) {
			return fmt.Errorf("wrong delivered obligation at position %d", i+1)
		}
	}
	return nil
}

// withRow10 is a table with another command in its tenth row.
func withRow10(table, next string) (string, error) {
	rows := compileRows(table)
	if len(rows) != 12 || rows[9].ID != "10" {
		return "", errors.New("expected twelve ordered obligations")
	}
	was := "`" + rows[9].Command + "`"
	if strings.Count(table, was) != 1 {
		return "", errors.New("ambiguous row 10 command")
	}
	table = strings.Replace(table, was, "`"+next+"`", 1)
	if rows = compileRows(table); len(rows) != 12 || rows[9].Command != next {
		return "", errors.New("invalid amended command")
	}
	return table, nil
}

func extends(was, now string) bool { return now == was || strings.HasPrefix(now, was+"\n") }

func (d *adoption) tables() (err error) {
	if d.pinned, err = withRow10(d.original, pinnedAudit); err == nil {
		d.final, err = withRow10(d.pinned, declaredCheck)
	}
	return err
}

// replay follows the brief and the record through main's history: the table may change only at the pin and the control,
// the Evidence may only grow, and the record stands unchanged from the commit named for it. check sees every version.
func (d *adoption) replay(a adoptionLine, check func(rev, raw string) error) error {
	if err := d.delivered(); err != nil {
		return err
	}
	if err := d.tables(); err != nil {
		return err
	}
	if d.bf.Verify != d.final {
		return errors.New("current Verify differs from the exact control")
	}
	raw, err := d.file(adoptedDelivery, coordinatorBrief, 1<<20)
	if err == nil && check != nil {
		err = check(adoptedDelivery, raw)
	}
	if err != nil {
		return err
	}
	_, evidence := sectionsOf(raw)
	pinned, recorded, controlled := false, false, false
	for _, rev := range d.v.mainlineAfter(adoptedDelivery) {
		c := d.git().commit(rev)
		if c == nil || len(c.parents) == 0 {
			return errors.New("cannot inspect adoption history")
		}
		if before := c.parents[0]; d.blob(rev, coordinatorBrief) == d.blob(before, coordinatorBrief) && d.blob(rev, adoptionRecord) == d.blob(before, adoptionRecord) {
			continue
		}
		raw, err := d.file(rev, coordinatorBrief, 1<<20)
		if err != nil {
			return fmt.Errorf("missing brief at %s", rev)
		}
		if check != nil {
			if err := check(rev, raw); err != nil {
				return err
			}
		}
		verify, now := sectionsOf(raw)
		if !extends(evidence, now) {
			return fmt.Errorf("historical Evidence changed at %s", rev)
		}
		evidence = now
		switch {
		case rev == adoptedPin:
			pinned = true
		case rev == a.record && !pinned:
			return errors.New("record precedes pinned audit")
		case rev == a.record && recorded:
			return errors.New("duplicate adoption record")
		case rev == a.record:
			recorded = true
		case rev == a.control && !recorded:
			return errors.New("control precedes record")
		case rev == a.control:
			controlled = true
		}
		expected := d.original
		if pinned {
			expected = d.pinned
		}
		if controlled {
			expected = d.final
		}
		if verify != expected {
			return fmt.Errorf("unexpected table change at %s", rev)
		}
		if !recorded && d.blob(rev, adoptionRecord) != "" {
			return errors.New("unreviewed record precedes adoption")
		}
		if recorded {
			if text, err := d.file(rev, adoptionRecord, 16384); err != nil || text != d.recordText(a.image) {
				return fmt.Errorf("adoption record drift at %s", rev)
			}
		}
	}
	if !controlled || !extends(evidence, d.bf.Evidence) {
		return errors.New("incomplete adoption sequence or altered Evidence")
	}
	return nil
}

// reviewed is when a merge that brought a file in as reviewed was made; ref is the pull request and the review.
func (d *adoption) reviewed(ref, merge, file string, reviewers []string) (at time.Time, err error) {
	number, id, _ := strings.Cut(ref, "/")
	c := d.git().commit(merge)
	if c == nil || len(c.parents) != 2 {
		return at, errors.New("expected reviewed two-parent merge")
	}
	if blob := d.blob(c.parents[1], file); blob == "" || blob != d.blob(merge, file) {
		return at, errors.New("reviewed blob differs from merge")
	}
	read := func(path string, into any) bool {
		raw, status, err := d.forge.github().get("/repos/" + adoptedRepo + "/pulls/" + number + path)
		return err == nil && status == 200 && json.Unmarshal(raw, into) == nil
	}
	var pull struct {
		Merged   bool
		Merge    string    `json:"merge_commit_sha"`
		MergedAt time.Time `json:"merged_at"`
		User     struct{ Login string }
		Head     struct{ SHA string }
	}
	if !read("", &pull) || !pull.Merged || pull.Merge != merge || pull.Head.SHA != c.parents[1] || pull.User.Login == "" {
		return at, errors.New("cannot corroborate reviewed merge")
	}
	var review struct {
		ID        int64
		State     string
		Commit    string    `json:"commit_id"`
		Submitted time.Time `json:"submitted_at"`
		User      struct{ Login string }
	}
	if !read("/reviews/"+id, &review) || strconv.FormatInt(review.ID, 10) != id || review.State != "APPROVED" || review.Commit != c.parents[1] ||
		review.Submitted.IsZero() || review.Submitted.After(pull.MergedAt) || strings.EqualFold(review.User.Login, pull.User.Login) || !slices.Contains(reviewers, review.User.Login) {
		return at, fmt.Errorf("missing independent approval of %s", file)
	}
	return pull.MergedAt, nil
}

// adoptionRuling reads one approval, whose comment must say exactly what is wanted, and when it was given.
func adoptionRuling(r *rulings, link, what, wanted, mismatch string) (found rulingFound, at time.Time) {
	found = r.find(rulingAsk{id: "acceptance-adoption", link: link, what: what,
		asks: func(issue string) bool {
			issue = unixLines(issue)
			return strings.Count(issue, "<!-- acceptance-adoption:") == 1 && slices.Contains(strings.Split(issue, "\n"), "<!-- acceptance-adoption: "+coordinatorBrief+" -->")
		},
		about: func(comment, created, _ string) (reason, why string) {
			at, _ = time.Parse(time.RFC3339, created)
			if strings.TrimSuffix(unixLines(comment), "\n") != wanted {
				return rulingUnnamed, mismatch
			}
			return "", ""
		}})
	return found, at
}

// approved is when the third approval was given, each after what it approves.
func (d *adoption) approved(a adoptionLine, recorded, controlled time.Time) (last time.Time, err error) {
	last = recorded
	for i, wanted := range d.payloads(a) {
		found, at := adoptionRuling(d.forge, a.approvals[i], "coordinator adoption", wanted, "adoption payload mismatch")
		if !found.stands() {
			return at, fmt.Errorf("adoption approval %d: %s", i+1, found.detail)
		}
		if !at.After(last) || i == 2 && (!controlled.After(last) || !at.After(controlled)) {
			return at, fmt.Errorf("adoption approval %d out of order", i+1)
		}
		last = at
	}
	return last, nil
}

// declarations says which of the two refresh types a commit declares.
type declarations struct{ coordinator, gate bool }

func (d *adoption) declared(rev string) (found declarations, err error) {
	if !objectIDRe.MatchString(rev) {
		return found, errors.New("expected full commit ID")
	}
	if !d.plainObjects() {
		return found, errors.New("cannot inspect canonical tree")
	}
	if d.git().commit(rev) == nil {
		return found, errors.New("read control tree: object not found")
	}
	for _, f := range []struct {
		file, name string
		found      *bool
	}{{"coordinator.go", "Coordinator", &found.coordinator}, {"gate.go", "Gate", &found.gate}} {
		rel := refreshDir + "/" + f.file
		if d.blob(rev, rel) == "" {
			continue
		}
		src, err := d.file(rev, rel, 1<<20)
		if err != nil {
			return declarations{}, fmt.Errorf("cannot read production source %s", rel)
		}
		if *f.found, err = declaresType(rel, src, f.name); err != nil {
			return declarations{}, err
		}
	}
	return found, nil
}

func declaresType(rel, src, name string) (found bool, err error) {
	file, err := parser.ParseFile(token.NewFileSet(), rel, src, parser.SkipObjectResolution)
	if err != nil || file.Name.Name != "refresh" {
		return false, fmt.Errorf("invalid production source %s", rel)
	}
	for _, decl := range file.Decls {
		g, ok := decl.(*ast.GenDecl)
		if !ok || g.Tok != token.TYPE {
			continue
		}
		for _, s := range g.Specs {
			t := s.(*ast.TypeSpec)
			if t.Name.Name != name {
				continue
			}
			_, isStruct := t.Type.(*ast.StructType)
			_, isInterface := t.Type.(*ast.InterfaceType)
			if found || t.Assign.IsValid() || !(name == "Coordinator" && isStruct || name == "Gate" && isInterface) {
				return false, fmt.Errorf("ambiguous or unexpected declaration of %s", name)
			}
			found = true
		}
	}
	return found, nil
}

// committed is the brief at HEAD, which must be the file on disk.
func (d *adoption) committed() (head, raw string, err error) {
	head = d.git().line("rev-parse", "--verify", "--quiet", "HEAD^{commit}")
	if head == "" {
		return "", "", errNoObject
	}
	const source = "acceptance source: "
	if !d.plainObjects() {
		return head, "", errors.New(source + "could not open the canonical Git reader")
	}
	raw, err = d.file(head, coordinatorBrief, 1<<30)
	if err != nil {
		return head, "", fmt.Errorf(source+"resolve %s at %s: %w", coordinatorBrief, head, err)
	}
	if d.place() != nil {
		return head, "", fmt.Errorf(source+"%s does not resolve to its canonical path", coordinatorBrief)
	}
	now, err := os.ReadFile(d.bf.Path)
	if err != nil {
		return head, "", fmt.Errorf(source+"read %s: %w", coordinatorBrief, err)
	}
	if string(now) != raw {
		return head, "", fmt.Errorf(source+"%s differs from the committed blob", coordinatorBrief)
	}
	return head, raw, nil
}

// verifierLogin is the bound verifier's name as its runs write it.
func (c *Config) verifierLogin() string {
	if slug := c.RoleBots["verifier"]; slug != "" {
		return strings.TrimSuffix(slug, "[bot]") + "[bot]"
	}
	return ""
}

// credited holds the run itself to the adoption: committed, on a source that had the final table, in the reviewed image,
// after the last approval, and written by the verifier.
func (d *adoption) credited(a adoptionLine, approved time.Time) error {
	head, raw, err := d.committed()
	if head == "" {
		return errors.New("cannot resolve adoption source")
	}
	if err != nil {
		return err
	}
	if _, evidence := sectionsOf(raw); evidence != d.bf.Evidence {
		return errors.New("credit requires committed evidence")
	}
	_, line, fault := oneRun(strings.Split(d.run, "\n"))
	att, ok := parseAttestation(line)
	if !ok || fault != "" || !objectIDRe.MatchString(att.source) {
		return errors.New("missing run source")
	}
	src, err := d.file(att.source, coordinatorBrief, 1<<20)
	if err != nil {
		return errors.New("source brief unavailable")
	}
	if verify, evidence := sectionsOf(src); verify != d.final || !extends(evidence, d.bf.Evidence) || strings.Contains(evidence, att.run) {
		return errors.New("source is not the prospective definition before this run")
	}
	if !d.v.isAncestor(a.control, att.source) || !d.v.isAncestor(att.source, head) {
		return errors.New("wrong source ancestry")
	}
	base, err := d.declared(adoptedParent)
	if err != nil {
		return err
	}
	delivered, err := d.declared(att.source)
	if err != nil {
		return err
	}
	verifier := d.v.cfg.verifierLogin()
	if verifier == "" {
		return errors.New("verifier role missing")
	}
	if err := d.witnessed(a, approved, base, delivered, verifier); err != nil {
		return err
	}
	credit, matches := d.v.credit(d.bf.Path, att.source, raw), 0
	for _, b := range readBrackets(raw) {
		if b.verdict != "match" || !strings.Contains(credit.lines[b.at], "run="+att.run+" ") {
			continue
		}
		matches++
		if !strings.Contains(d.run, strings.Join(credit.lines[b.head:b.at+1], "\n")) || credit.of(b).verdict != credited {
			return errors.New("verifier identity, admission or span credit unavailable")
		}
	}
	if matches != 1 {
		return errors.New("missing or replayed admission")
	}
	return nil
}

func isRunRow(line string) bool { return (EvidenceRow{Text: line}).witness() != nil }

// witnessed checks the run's one sealed span: twelve rows in order, each red without the delivery and passing with it.
func (d *adoption) witnessed(a adoptionLine, approved time.Time, base, delivered declarations, verifier string) error {
	if base.coordinator || base.gate || !delivered.coordinator || !delivered.gate {
		return errors.New("declaration control is unproven")
	}
	brackets := readBrackets(d.run)
	if len(brackets) != 1 || brackets[0].verdict != "match" {
		return errors.New("one closed matching admission bracket required")
	}
	b, lines := brackets[0], strings.Split(d.run, "\n")
	span := lines[b.head:b.at]
	if images := labelled(span, imageLine); len(images) == 0 || images[0] != a.image {
		return errors.New("runner release image mismatch")
	}
	_, line, fault := oneRun(span)
	att, ok := parseAttestation(line)
	if !ok || fault != "" || att.crosses() || att.repo != adoptedRepo || att.brief != coordinatorBrief || att.tier != "strong" || !objectIDRe.MatchString(att.source) {
		return errors.New("wrong verification admission")
	}
	m := bracketRe.FindStringSubmatch(lines[b.at])
	if m == nil {
		return errors.New("invalid admission bracket")
	}
	if opened, err := utcTime(m[5]); err != nil || !opened.After(approved) {
		return errors.New("admission predates final approval")
	}
	rows := compileRows(d.final)
	if len(rows) != 12 || len(span) < 14 || strings.Join(span[:2], "\n") != failFirstTable {
		return errors.New("expected twelve ordered pairs")
	}
	key := hexSum(a.String() + "\n" + att.source + "\n" + att.run)
	for i, row := range rows {
		w := EvidenceRow{Text: span[i+2]}.witness()
		if w == nil || len(w.cells) != 7 {
			return fmt.Errorf("row %s has malformed witness cells", row.ID)
		}
		if strings.TrimSpace(w.cells[0]) != row.ID || w.command != row.Command || !w.ranAs(verifier, att.source) || strings.TrimSpace(w.cells[2]) != "pass exit=0 sandbox=container-netns" {
			return fmt.Errorf("row %s lacks the bound head pass", row.ID)
		}
		exit, step := 1, "test-failure/pass"
		if row.ID == "10" {
			exit, step = 42, "declarations-absent/declarations-present+pinned-audit"
		}
		cell := strings.TrimSpace(w.cells[6])
		_, gap := withoutChange([]EvidenceRow{{Text: span[i+2]}}, w.command)
		out := baseOutputRe.FindStringSubmatch(cell)
		if gap != "" || out == nil || cell != fmt.Sprintf("base=%.12s red rc=%d · head=%s · delivering=%.12s · adoption=%s step=%s output=%s log=%s",
			adoptedParent, exit, att.source, adoptedDelivery, key, step, out[1], out[2]) || (out[1] == "sha256:"+hexSum("")) != (row.ID == "10") {
			return fmt.Errorf("row %s has no bound substantive failure", row.ID)
		}
		if out[2] != fmt.Sprintf("row-%06d.log", i+1) {
			return errors.New("repeated base evidence")
		}
	}
	for i, l := range lines {
		if isRunRow(l) && !isWitnessHead(l) && !isRuleLine(l) && (i < b.head+2 || i >= b.head+14) {
			return errors.New("unexpected witness outside bound table")
		}
	}
	return nil
}

// ranAs is whether the row's runner cell names exactly this account and commit.
func (w *witness) ranAs(login, source string) bool {
	who, _, _ := strings.Cut(w.cells[5], "@")
	return strings.TrimSpace(who) == login && w.tree() == source
}
