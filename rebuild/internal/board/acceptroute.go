package board

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/git"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// A human-gated brief that passed while its Evidence still shows signals of a hold can be accepted on a route of its own.
// The verifier files a manifest that accounts for every signal, a person approves that exact manifest in a comment, and
// a card then asks for the final acceptance. Everything is read again at each step.

const (
	adjudication = "acceptance-adjudication"
	cardMarkOpen = "<!-- verify-gate-adjudication:"
)

// The types below keep the names they had, which decoding errors print.
type acceptanceManifest struct {
	Source              acceptanceSource        `json:"source"`
	AcceptanceVersion   int                     `json:"acceptanceVersion"`
	Original            string                  `json:"original"`
	ProtectedVerifyHash string                  `json:"protectedVerifyHash"`
	Runs                []acceptanceRun         `json:"runs"`
	Dispositions        []acceptanceDisposition `json:"dispositions"`
}

type acceptanceSource struct {
	Repository string              `json:"repository"`
	Revision   string              `json:"revision"`
	BriefPath  string              `json:"briefPath"`
	BriefBlob  string              `json:"briefBlob"`
	ReadmeBlob string              `json:"readmeBlob"`
	Refusals   []acceptanceRefusal `json:"refusals"`
}

type acceptanceRefusal struct {
	Line   int    `json:"evidenceLine"`
	Digest string `json:"sha256"`
	Reason string `json:"reason"`
}

type acceptanceRun struct {
	Run    string `json:"run"`
	Source string `json:"source"`
}

type acceptanceDisposition struct {
	Line             int    `json:"evidenceLine"`
	Digest           string `json:"sha256"`
	Kind             string `json:"kind"`
	Explanation      string `json:"explanation"`
	EvidenceRevision string `json:"evidenceRevision,omitempty"`
	Owner            string `json:"owner,omitempty"`
}

type acceptancePreparationInput struct {
	Runs         []acceptanceRun         `json:"runs"`
	Dispositions []acceptanceDisposition `json:"dispositions"`
}

// acceptanceCard is what the marker of a final card says it rests on.
type acceptanceCard struct {
	Preparation int    `json:"preparation"`
	Ruling      string `json:"ruling"`
	Manifest    string `json:"manifest"`
}

func (m acceptanceManifest) digest() string {
	raw, _ := json.Marshal(m)
	return kit.Sha256Hex(raw)
}

func adjudicationMarker(brief string) string { return "<!-- " + adjudication + ": " + brief + " -->" }

// body is the text of the issue that carries the manifest.
func (m acceptanceManifest) body() string {
	raw, _ := json.MarshalIndent(m, "", "  ")
	return adjudicationMarker(m.Source.BriefPath) + "\n\nIndependent verifier preparation for human adjudication.\n\n```json\n" + string(raw) + "\n```"
}

// approval is the only comment that approves the manifest.
func (m acceptanceManifest) approval(issue int) string {
	return fmt.Sprintf("Approve %s v1\nrepo=%s\nissue=%d\nbrief=%s\nsource=%s\nmanifest=%s",
		adjudication, m.Source.Repository, issue, m.Source.BriefPath, m.Source.Revision, m.digest())
}

func unadjudicated(format string, a ...any) error {
	return fmt.Errorf("acceptance adjudication: "+format, a...)
}

// AcceptanceRoute is `statusgen acceptance-route`.
func AcceptanceRoute(args []string, stdout, stderr io.Writer) int {
	verb := ""
	if len(args) > 0 {
		verb = args[0]
	}
	if !in(verb, "prepare", "issue", "close") {
		fmt.Fprintln(stderr, "usage: statusgen acceptance-route {prepare|issue|close} --root DIR --brief REF")
		return 2
	}
	r := &acceptanceRoute{out: stdout}
	fs := verbFlags("acceptance-route "+verb, stderr)
	root := fs.String("root", ".", "canonical repository checkout")
	usage := "canonical brief reference"
	if verb != "prepare" {
		usage += " (issue: defaults to the brief the preparation binds)"
	}
	fs.StringVar(&r.ref, "brief", "", usage)
	input, markers, card, forge, run := "", "", 0, false, r.close
	switch verb {
	case "prepare":
		fs.StringVar(&input, "input", "", "JSON file with selected runs and proposed dispositions")
	case "issue":
		run = func(int) error { return r.issue(markers) }
		fs.IntVar(&r.preparation, "preparation", 0, "independent preparation issue number")
		fs.StringVar(&r.ruling, "ruling", "", "exact human adjudication comment URL")
		fs.StringVar(&markers, "existing-markers", "", "complete canonical issue-marker inventory")
	case "close":
		fs.IntVar(&card, "card", 0, "canonical final acceptance card issue number")
	}
	if verb != "prepare" {
		fs.BoolVar(&forge, "acceptance-forge", false, forgeFlagHelp)
	}
	if err := fs.Parse(args[1:]); errors.Is(err, flag.ErrHelp) {
		return 0
	} else if err != nil {
		return 2
	}
	switch {
	case verb == "prepare" && (fs.NArg() != 0 || r.ref == "" || input == ""):
		fmt.Fprintln(stderr, "acceptance-route prepare requires --brief and --input")
		return 2
	case verb == "prepare":
	case fs.NArg() != 0 || !forge || verb == "close" && (r.ref == "" || card <= 0) ||
		verb == "issue" && (r.preparation <= 0 || r.ruling == "" || markers == ""):
		fmt.Fprintln(stderr, "acceptance-route workflow: missing brief, target, or --acceptance-forge")
		return 2
	}
	dir, err := filepath.Abs(*root)
	if err == nil {
		r.v = NewView(dir, LoadConfig(verb != "prepare"), Options{Approvals: forge})
		defer r.v.git.close()
		if verb == "prepare" {
			err = r.prepare(input)
		} else if err = r.inWorkflow(); err == nil {
			err = run(card)
		}
	}
	if err != nil {
		fmt.Fprintln(stderr, "statusgen:", err)
		return 1
	}
	return 0
}

type acceptanceRoute struct {
	v           *View
	out         io.Writer
	ref, ruling string
	preparation int
	repo, token string
	records     crediting // how the forge is read: with the CI job's token, except to prepare
	bf          *BriefFile
	id, rel     string // of the brief
}

func (r *acceptanceRoute) prepare(input string) error {
	in, err := os.Open(input)
	if err != nil {
		return err
	}
	defer in.Close()
	dec := json.NewDecoder(in)
	dec.DisallowUnknownFields()
	var asked acceptancePreparationInput
	if err := dec.Decode(&asked); err != nil {
		return oldNames(err)
	}
	if dec.Decode(new(any)) != io.EOF {
		return errors.New("acceptance preparation: expected exactly one input document")
	}
	if err := r.locate(); err != nil {
		return err
	}
	m := acceptanceManifest{Runs: asked.Runs, Dispositions: asked.Dispositions}
	if m.Source, err = r.source(""); err != nil {
		return err
	}
	_, verify, err := r.define(&m)
	if err == nil {
		err = m.accounted(m.Source, false)
	}
	if err == nil {
		err = r.resolved(m)
	}
	if err != nil {
		return err
	}
	p, err := r.v.latestPass(r.bf.Evidence)
	if err == nil {
		err = m.holdsLatest(p.text)
	}
	if err == nil {
		err = r.credited(verify, m.Runs)
	}
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(r.out, m.body())
	return err
}

// locate finds the brief, which must wait for a person's acceptance.
func (r *acceptanceRoute) locate() error {
	id, err := r.v.localRef(r.ref)
	if err == nil {
		err = r.v.open(false)
	}
	if err != nil {
		return err
	}
	stream, num, _ := strings.Cut(id, "/")
	if stream == "" || num == "" {
		return unadjudicated("invalid brief reference %q", r.ref)
	}
	r.id, r.bf = id, nil
	if s := byName(r.v.streams, stream); s != nil {
		if row := s.row(num); row == nil || !in(row.Status, "implemented", "verified") {
			return unadjudicated("%s is neither implemented nor verified", id)
		}
		for _, p := range r.v.briefPaths(s) {
			if n, ok := briefNum(p); !ok || n != num {
				continue
			}
			bf, err := r.v.brief(p)
			if err != nil {
				return err
			}
			if bf == nil || bf.Gate != "human" {
				continue
			}
			if r.bf != nil {
				return unadjudicated("multiple brief files match %s", id)
			}
			r.bf = bf
		}
	}
	if r.bf == nil {
		return unadjudicated("cannot locate human-gated brief %s", id)
	}
	return nil
}

// history opens the repository when nothing in it or around it could show a reader another history. prefix is the root's
// place in it.
func (r *acceptanceRoute) history() (repo *git.Repo, prefix string, err error) {
	unreadable := errors.New("could not open the canonical Git reader")
	if !r.v.settled() {
		return nil, "", unreadable
	}
	repo, top, odd, err := git.OpenPlain(r.v.root)
	if err == nil && odd == "" {
		prefix, err = relUnder(top, r.v.root)
	}
	if err != nil || odd != "" {
		return nil, "", unreadable
	}
	if prefix == "." {
		return repo, "", nil
	}
	return repo, prefix + "/", nil
}

func badSource(format string, a ...any) (acceptanceSource, error) {
	return acceptanceSource{}, fmt.Errorf("acceptance source: "+format, a...)
}

// source is what the brief is and shows at a commit, HEAD unless one is named.
func (r *acceptanceRoute) source(rev string) (acceptanceSource, error) {
	repo, err := r.v.recordRepo()
	if err != nil {
		return acceptanceSource{}, err
	}
	hist, _, err := r.history()
	if err != nil {
		return badSource("%w", err)
	}
	head, err := hist.HeadID()
	if err != nil {
		return badSource("read HEAD: %w", err)
	}
	if rev == "" {
		rev = head
	}
	if !objectIDRe.MatchString(rev) {
		return badSource("bound revision is not a full object id")
	}
	if landed, err := hist.IsAncestor(rev, head); err != nil || !landed {
		return badSource("bound revision is not a committed ancestor of HEAD")
	}
	if r.rel, err = relUnder(r.v.root, r.bf.Path); err != nil {
		return badSource("brief is outside the repository")
	}
	s := acceptanceSource{Repository: repo, Revision: rev, BriefPath: r.rel, Refusals: []acceptanceRefusal{}}
	var raw string
	if s.BriefBlob, raw, err = r.blob(rev, r.rel); err != nil {
		return acceptanceSource{}, err
	}
	if s.ReadmeBlob, _, err = r.blob(rev, path.Join(path.Dir(r.rel), "README.md")); err != nil {
		return acceptanceSource{}, err
	}
	_, evidence := sectionsOf(raw)
	for _, held := range r.v.refusals(evidence, false) {
		span := evidence
		if held.line > 0 {
			span = strings.Split(evidence, "\n")[held.line-1]
		}
		s.Refusals = append(s.Refusals, acceptanceRefusal{held.line, kit.Sha256Hex([]byte(span)), held.text})
	}
	return s, nil
}

// blob reads a file at a commit. The working tree must hold the same.
func (r *acceptanceRoute) blob(rev, rel string) (id, text string, err error) {
	bad := func(format string, a ...any) (string, string, error) {
		return "", "", fmt.Errorf("acceptance source: "+format, a...)
	}
	hist, prefix, err := r.history()
	if err != nil {
		return bad("%w", err)
	}
	if id, err = hist.ObjectAt(rev, prefix+rel); err != nil {
		return bad("resolve %s at %s: %w", rel, rev, err)
	}
	if text, err = hist.FileAt(rev, prefix+rel); err != nil {
		return bad("read %s at %s: %w", rel, rev, err)
	}
	if real, err := relUnder(r.v.root, r.v.path(rel)); err != nil || real != rel {
		return bad("%s does not resolve to its canonical path", rel)
	}
	if now, err := os.ReadFile(r.v.path(rel)); err != nil {
		return bad("read %s: %w", rel, err)
	} else if string(now) != text {
		return bad("%s differs from the committed blob", rel)
	}
	return id, text, nil
}

// define fills in the acceptance table that the brief's record protects, and returns the committed brief with it.
func (r *acceptanceRoute) define(m *acceptanceManifest) (bf *BriefFile, verify string, err error) {
	bad := func(format string, a ...any) (*BriefFile, string, error) {
		return nil, "", fmt.Errorf("acceptance definition: "+format, a...)
	}
	id, raw, err := r.blob(m.Source.Revision, m.Source.BriefPath)
	if err != nil {
		return nil, "", err
	}
	if id != m.Source.BriefBlob {
		return bad("brief blob differs from the bound source")
	}
	if bf, err = parseBrief(r.v.path(m.Source.BriefPath), raw, r.v.pinnedVersion); err != nil {
		return nil, "", err
	}
	if bf == nil || bf.Gate != "human" {
		return bad("expected a canonical human-gated brief")
	}
	plan, refusal := r.v.acceptance(bf)
	if refusal != "" {
		return bad("%s", refusal)
	}
	m.Original = plan.Original
	if plan.Prospective != "" {
		if m.Original != "" || !objectIDRe.MatchString(plan.Prospective) {
			return nil, "", errors.New("ambiguous acceptance origin")
		}
		if m.Original = "adoption-v1:" + plan.Prospective; plan.Controls != "" {
			m.Original = "adoption-v2:" + plan.Controls
		}
	}
	if plan.Prospective == "" && !objectIDRe.MatchString(m.Original) || len(compileRows(plan.Verify)) == 0 {
		return bad("protected original table coordinates are missing")
	}
	m.AcceptanceVersion, m.ProtectedVerifyHash = max(bf.Version, 1), kit.Sha256Hex([]byte(plan.Verify))
	return bf, plan.Verify, nil
}

// accounted is whether the manifest is of this source and disposes of each of its signals in order.
func (m acceptanceManifest) accounted(now acceptanceSource, final bool) error {
	if !reflect.DeepEqual(m.Source, now) {
		return unadjudicated("the recorded source and scan do not match")
	}
	if len(now.Refusals) == 0 || len(m.Dispositions) != len(now.Refusals) {
		return unadjudicated("dispositions must cover every refusal in source order")
	}
	for i, held := range now.Refusals {
		d := m.Dispositions[i]
		switch {
		case d.Line != held.Line || d.Digest != held.Digest:
			return unadjudicated("disposition %d does not bind refusal %d", i+1, i+1)
		case held.Line == 0 && d.Kind != "unresolved" || final && d.Kind == "unresolved":
			return unadjudicated("refusal %d is unresolved", i+1)
		case strings.TrimSpace(d.Explanation) == "":
			return unadjudicated("disposition %d lacks an explanation", i+1)
		case !in(d.Kind, "unresolved", "diagnostic-only", "resolved"):
			return unadjudicated("disposition %d uses an unknown kind", i+1)
		case d.Kind == "resolved" && (!objectIDRe.MatchString(d.EvidenceRevision) || strings.TrimSpace(d.Owner) == ""):
			return unadjudicated("resolved disposition %d needs immutable evidence and an owner", i+1)
		}
	}
	return nil
}

// resolved is whether each resolution rests on a landed commit and an accountable owner.
func (r *acceptanceRoute) resolved(m acceptanceManifest) error {
	for i, d := range m.Dispositions {
		if d.Kind != "resolved" {
			continue
		}
		hist, _, err := r.history()
		if err != nil {
			return unadjudicated("%w", err)
		}
		if landed, err := hist.IsAncestor(d.EvidenceRevision, m.Source.Revision); err != nil || !landed {
			return unadjudicated("resolved disposition %d has no landed evidence at the bound source", i+1)
		}
		known := r.v.cfg.RoleBots[d.Owner]
		if human, ok := strings.CutPrefix(d.Owner, "human:"); ok {
			known = r.v.cfg.HumanLogins[human]
		}
		if known == "" {
			return unadjudicated("resolved disposition %d does not name a rostered accountable owner", i+1)
		}
	}
	return nil
}

// holdsLatest is whether the runs include the one attested in the latest pass.
func (m acceptanceManifest) holdsLatest(run string) error {
	var latest []acceptanceRun
	for line := range strings.SplitSeq(run, "\n") {
		if a, ok := parseAttestation(line); ok {
			latest = append(latest, acceptanceRun{a.run, a.source})
		}
	}
	if len(latest) > 1 {
		return unadjudicated("latest run contains multiple attestations")
	}
	if len(latest) == 0 || !slices.Contains(m.Runs, latest[0]) {
		return unadjudicated("selected runs omit the latest passing attestation")
	}
	return nil
}

// credited is whether two models, one of them strong, each passed the whole protected table in a run that is on record.
func (r *acceptanceRoute) credited(verify string, runs []acceptanceRun) error {
	bad := func(format string, a ...any) error { return fmt.Errorf("acceptance credit: "+format, a...) }
	if len(runs) < 2 {
		return bad("two independent verifier runs are required")
	}
	if len(compileRows(verify)) == 0 {
		return bad("protected Verify definition is empty")
	}
	raw, err := os.ReadFile(r.bf.Path)
	if err != nil {
		return bad("read witness: %w", err)
	}
	c := r.v.credit(r.bf.Path, "", string(raw))
	c.workflowToken = r.records.workflowToken
	if c.place.verdict != credited {
		return bad("%s: %s", c.place.verdict, c.place.why)
	}
	type sealed struct {
		bracket
		attestation
	}
	found := map[string]sealed{}
	for _, b := range readBrackets(string(raw)) {
		if b.head < 0 {
			continue
		}
		_, line, fault := oneRun(c.lines[b.head:b.at])
		a, ok := parseAttestation(line)
		if fault != "" || !ok {
			continue
		}
		id := strings.ToLower(a.run)
		if _, twice := found[id]; twice {
			return bad("duplicate witness run %s", id)
		}
		found[id] = sealed{b, a}
	}
	seen, models, strong := map[string]bool{}, map[string]bool{}, false
	for _, want := range runs {
		got, ok := found[want.Run]
		if !ok || got.source != want.Source {
			return bad("selected run %q and source do not match the landed witness", want.Run)
		}
		if seen[want.Run] {
			return bad("selected run %s more than once", want.Run)
		}
		seen[want.Run], models[got.model], strong = true, true, strong || got.tier == "strong"
		if got.verdict != "match" {
			return bad("selected run %s has no matching bracket", want.Run)
		}
		span := strings.Join(c.lines[got.head:got.at], "\n")
		refusal := openComment(verify, span)
		var plan acceptancePlan
		if refusal == "" {
			plan, refusal = r.v.acceptance(&BriefFile{Verify: verify, Evidence: span})
		}
		if refusal != "" {
			return bad("run %s: %s", want.Run, refusal)
		}
		for _, row := range plan.states(verify) {
			if row.state != statePass {
				return bad("run %s original row %s: %s", want.Run, row.id, row.detail)
			}
		}
	}
	if len(models) < 2 || !strong {
		return bad("need two distinct verifier models and a strong tier")
	}
	for _, want := range runs {
		c.source = want.Source
		if got := c.of(found[want.Run].bracket); got.verdict != credited {
			return bad("run %s: %s: %s", want.Run, got.verdict, got.why)
		}
	}
	return nil
}

// inWorkflow admits only a job on the main branch that hands over its own token.
func (r *acceptanceRoute) inWorkflow() (err error) {
	if r.repo, err = r.v.recordRepo(); err != nil {
		return err
	}
	r.token, r.records.workflowToken = strings.TrimSpace(os.Getenv("DESKREAD_CI_WORKFLOW_TOKEN")), true
	if !strings.EqualFold(strings.TrimSpace(os.Getenv("GITHUB_ACTIONS")), "true") || !strings.EqualFold(r.repo, os.Getenv("GITHUB_REPOSITORY")) ||
		os.Getenv("GITHUB_REF") != "refs/heads/main" || os.Getenv("GITHUB_EVENT_NAME") == "pull_request_target" ||
		!strings.HasPrefix(r.token, "ghs_") || os.Getenv("GH_TOKEN") != r.token {
		return errors.New("acceptance-route workflow: requires the main checkout and its explicit CI workflow token")
	}
	if len(r.v.cfg.Problems) != 0 {
		return errors.New("acceptance-route workflow: could-not-check roster")
	}
	return nil
}

func (r *acceptanceRoute) read(issue int) (*creditIssue, error) {
	return askRecord(&r.records, "issue", "issue", fmt.Sprintf("%s#%d", r.repo, issue), func(i creditItem) *creditIssue { return i.Issue })
}

func (r *acceptanceRoute) edited(issue int) (string, error) {
	return r.records.edited(fmt.Sprintf("%s#%d", r.repo, issue))
}

var onBehalfRe = regexp.MustCompile(`\n\nOn-behalf-of: human:[A-Za-z0-9_-]+(?: mode:unattended)?\n?$`)

// unsigned is an issue's text without the line that says for whom it was filed.
func unsigned(body string) string {
	return strings.TrimSuffix(onBehalfRe.ReplaceAllString(body, ""), "\n")
}

func unprepared(format string, a ...any) error {
	return fmt.Errorf("acceptance preparation: "+format, a...)
}

// load reads the manifest from its issue, which must hold it exactly as it is written.
func (r *acceptanceRoute) load() (none acceptanceManifest, err error) {
	if !repoSlugRe.MatchString(r.repo) || r.preparation <= 0 {
		return none, unprepared("invalid issue coordinate")
	}
	issue, err := r.read(r.preparation)
	if err != nil {
		return none, err
	}
	_, section, ok := strings.Cut(unsigned(issue.Body), "\n\n```json\n")
	raw, tail, ended := strings.Cut(section, "\n```")
	if !ok || !ended || strings.TrimSpace(tail) != "" {
		return none, unprepared("issue does not contain a single manifest")
	}
	var m acceptanceManifest
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		return none, unprepared("decode manifest: %w", oldNames(err))
	}
	if !strings.EqualFold(m.Source.Repository, r.repo) {
		return none, unprepared("manifest names another repository")
	}
	if unsigned(issue.Body) != m.body() {
		return none, unprepared("issue is not the canonical manifest rendering")
	}
	return m, nil
}

// prepared is whether the verifier, and not the worker, filed this manifest and nobody has touched it since.
func (r *acceptanceRoute) prepared(m acceptanceManifest) error {
	cfg := r.v.cfg
	a, why := cfg.actors()
	worker := cfg.RoleBots["worker"]
	if why != "" || a.gitlab || a.id == 0 || worker == "" || cfg.Bots[worker] == 0 || strings.EqualFold(worker, a.login) || cfg.Bots[worker] == a.id {
		return unprepared("could-not-check distinct verifier authority")
	}
	if !repoSlugRe.MatchString(m.Source.Repository) || m.Source.BriefPath == "" {
		return unprepared("expected a canonical repository, brief and issue number")
	}
	at := *r
	at.repo = m.Source.Repository
	read := func() error {
		issue, err := at.read(r.preparation)
		if err != nil {
			return unprepared("could-not-check issue: %w", err)
		}
		if by := issue.Author; by == nil || !strings.EqualFold(by.Type, "Bot") || !strings.EqualFold(by.Login, a.login+"[bot]") || by.ID != a.id {
			return unprepared("issue is not authored by the pinned verifier App")
		}
		if issue.Title != "Acceptance preparation: "+m.Source.BriefPath || unsigned(issue.Body) != m.body() {
			return unprepared("issue does not carry the exact manifest")
		}
		return nil
	}
	if err := read(); err != nil {
		return err
	}
	if why, err := at.edited(r.preparation); err != nil {
		return unprepared("could-not-check issue history: %w", err)
	} else if why != "" {
		return unprepared("%s", why)
	}
	return read()
}

// ruled is whether a person approved this very manifest on its issue.
func (r *acceptanceRoute) ruled(m acceptanceManifest) error {
	link, ok := parseRuling(r.ruling)
	if !ok || link.host != "" || link.issue != r.preparation || !strings.EqualFold(link.repo, m.Source.Repository) {
		return unadjudicated("ruling must link to the preparation's GitHub issue")
	}
	forge := r.v.rulings(m.Source.Repository)
	forge.rest = newRest(r.token)
	found := forge.find(rulingAsk{id: adjudication, link: r.ruling, what: "acceptance adjudication for " + m.Source.BriefPath,
		asks: func(issue string) bool {
			return slices.Contains(strings.Split(unixLines(issue), "\n"), adjudicationMarker(m.Source.BriefPath))
		},
		says: func(comment string) string {
			if strings.TrimSuffix(unixLines(comment), "\n") != m.approval(r.preparation) {
				return "does not approve this exact acceptance adjudication"
			}
			return ""
		}})
	if !found.stands() {
		return unadjudicated("%s: %s", found.reason, found.detail)
	}
	return nil
}

// ready is whether the manifest still holds of the brief, its record and the forge.
func (r *acceptanceRoute) ready(m acceptanceManifest) error {
	rel, err := relUnder(r.v.root, r.bf.Path)
	if err != nil {
		rel = ""
	}
	if rel == "" || m.Source.BriefPath != rel {
		return unadjudicated("the preparation binds brief %q, not %q", m.Source.BriefPath, rel)
	}
	source, err := r.source(m.Source.Revision)
	if err == nil {
		err = m.accounted(source, true)
	}
	if err == nil {
		err = r.resolved(m)
	}
	if err != nil {
		return err
	}
	now := acceptanceManifest{Source: source}
	bf, verify, err := r.define(&now)
	if err != nil {
		return err
	}
	if m.AcceptanceVersion != now.AcceptanceVersion || m.Original != now.Original || m.ProtectedVerifyHash != now.ProtectedVerifyHash {
		return unadjudicated("recorded acceptance definition no longer matches")
	}
	p, err := r.v.latestPass(bf.Evidence)
	if err != nil {
		return unadjudicated("latest verification is not a strict passing run: %w", err)
	}
	if err := failStands(r.id, "verified", bf.Evidence); err != nil {
		return err
	}
	date, runner := r.v.verifier(bf.Evidence)
	if date == "" || runner == "" {
		return unadjudicated("latest verification has no coherent date and runner")
	}
	for _, step := range []func() error{
		func() error { return r.v.floorRefusal(r.id, bf, date+" "+runner) },
		func() error { return m.holdsLatest(p.text) },
		func() error { return r.prepared(m) },
		func() error { return r.ruled(m) },
		func() error { return r.credited(verify, m.Runs) },
	} {
		if err := step(); err != nil {
			return err
		}
	}
	return nil
}

// plan is the stream's table with the brief accepted, once the manifest is found ready.
func (r *acceptanceRoute) plan(m acceptanceManifest) (readme string, text []byte, err error) {
	if err := r.ready(m); err != nil {
		return "", nil, err
	}
	readme, text, err = r.v.signedOff(r.ref, func(string, string, *BriefFile) error {
		if now, err := r.source(m.Source.Revision); err != nil {
			return err
		} else if len(now.Refusals) == 0 || !reflect.DeepEqual(now, m.Source) {
			return unadjudicated("close no longer matches the adjudicated hold scan")
		}
		return nil
	})
	if err == nil {
		err = r.v.gateClosing(r.v.rel(readme), text)
	}
	return readme, text, err
}

// issue prints the final card, or nothing when it is filed already.
func (r *acceptanceRoute) issue(markers string) error {
	if _, err := os.Stat(markers); err != nil {
		return fmt.Errorf("acceptance card: read complete issue inventory: %w", err)
	}
	filed, err := filedGates(markers)
	if err != nil {
		return errors.Unwrap(err) // without the words "reading markers"
	}
	if r.ref == "" {
		m, err := r.load()
		if err != nil {
			return err
		}
		num, ok := briefNum(m.Source.BriefPath)
		if r.ref = path.Base(path.Dir(m.Source.BriefPath)) + "/" + num; !ok || !refInRepoBrief.MatchString(r.ref) {
			return unprepared("manifest does not name a canonical brief file")
		}
	}
	if err := r.locate(); err != nil {
		return err
	}
	m, err := r.load()
	if err == nil {
		_, _, err = r.plan(m)
	}
	if err != nil {
		return err
	}
	it, err := r.card(m)
	if err != nil {
		return err
	}
	issues := []gateIssue{}
	if !filed[it.Marker] {
		issues = append(issues, it)
	}
	return json.NewEncoder(r.out).Encode(issues)
}

// filedGates are the briefs that have a card already, whichever id its marker uses.
func filedGates(path string) (map[string]bool, error) {
	found, err := marked(path, "", gateMarkerRe)
	filed := map[string]bool{}
	for m := range found {
		filed[ownMarker(m)] = true
	}
	return filed, err
}

func ownMarker(marker string) string {
	return gateMarker(strings.TrimSuffix(strings.TrimPrefix(marker, "<!-- verify-gate:"), "-->"))
}

func badCard(format string, a ...any) error { return fmt.Errorf("acceptance card: "+format, a...) }

var manifestDigestRe = regexp.MustCompile(`^[a-f0-9]{64}$`)

func (c acceptanceCard) marker() (string, error) {
	link, ok := parseRuling(c.Ruling)
	if !ok || link.host != "" || link.issue != c.Preparation || !manifestDigestRe.MatchString(c.Manifest) {
		return "", badCard("invalid preparation, ruling or manifest coordinate")
	}
	raw, err := json.Marshal(c)
	return cardMarkOpen + " " + string(raw) + " -->", err
}

func (r *acceptanceRoute) card(m acceptanceManifest) (it gateIssue, err error) {
	rests := acceptanceCard{r.preparation, r.ruling, m.digest()}
	mark, err := rests.marker()
	if err != nil {
		return it, err
	}
	_, num, _ := strings.Cut(r.id, "/")
	c := Card{File: r.bf, Num: num}
	card := r.v.gateCard(c, cardAcceptance)
	if card.Unavailable != "" {
		return it, badCard("%s", card.Unavailable)
	}
	shown := func(list any) string {
		raw, _ := json.MarshalIndent(list, "", "  ")
		return string(raw)
	}
	s, p := m.Source, &page{}
	p.para("%s\n%s", gateMarker(r.bf.Brief), mark)
	p.para("## Final acceptance for %s", card.Brief)
	p.para("The ordinary hold scan still reports the signals listed below. The [exact adjudication](%s) supports this separate route.", r.ruling)
	p.para("Source `%s` · brief blob `%s` · README blob `%s` · manifest `%s`.", s.Revision, s.BriefBlob, s.ReadmeBlob, rests.Manifest)
	p.para("[Original Evidence and advisories](%s%s/blob/%s/%s#evidence)", onGitHub, s.Repository, s.Revision, s.BriefPath)
	p.para("### Full hold scan\n\n```json\n%s\n```", shown(s.Refusals))
	p.para("### Adjudicated dispositions\n\n```json\n%s\n```", shown(m.Dispositions))
	p.line("Close this issue to accept the brief. The close workflow rechecks the source, verification credit and adjudication.")
	if p.Len() > 60_000 {
		return it, badCard("the full scan and dispositions exceed the issue body limit")
	}
	return newGateIssue(card, c, "verify-gate", gateMarker(r.bf.Brief), p.String()), nil
}

// readCard is what a card rests on, when GitHub Actions filed it for the brief and the blessed person closed it.
func (r *acceptanceRoute) readCard(issue *creditIssue) (rests acceptanceCard, err error) {
	is := func(a *creditAccount, kind string, id int64) bool { return a != nil && a.Type == kind && a.ID == id }
	owner, by := r.v.cfg.BlessID, issue.ClosedBy
	switch {
	case issue.State != "closed" || !is(issue.Author, "Bot", 41898282) || issue.Author.Login != "github-actions[bot]":
		return rests, badCard("expected a closed card issued by GitHub Actions")
	case owner <= 0 || !is(by, "User", owner) || !strings.EqualFold(by.Login, r.v.cfg.BlessLogin):
		return rests, badCard("final close is not from the pinned human")
	case !slices.ContainsFunc(issue.Labels, func(l string) bool { return strings.EqualFold(l, "verify-gate") }):
		return rests, badCard("missing verify-gate label")
	}
	if marks := gateMarkerRe.FindAllString(issue.Body, -1); len(marks) != 1 || ownMarker(marks[0]) != gateMarker(r.id) {
		return rests, badCard("wrong or ambiguous brief marker")
	}
	found := false
	for line := range strings.SplitSeq(unixLines(issue.Body), "\n") {
		if !strings.Contains(line, cardMarkOpen) {
			continue
		}
		raw, ok := strings.CutPrefix(line, cardMarkOpen+" ")
		raw, whole := strings.CutSuffix(raw, " -->")
		if !found && ok && whole && json.Unmarshal([]byte(raw), &rests) == nil {
			if want, err := rests.marker(); err == nil && want == line {
				found = true
				continue
			}
		}
		return rests, badCard("no valid adjudication marker")
	}
	if !found {
		return rests, badCard("no valid adjudication marker")
	}
	return rests, nil
}

// close accepts the brief of a card that the person closed.
func (r *acceptanceRoute) close(card int) error {
	if err := r.locate(); err != nil {
		return err
	}
	first, err := r.read(card)
	if err != nil {
		return err
	}
	rests, err := r.readCard(first)
	if err != nil {
		return err
	}
	if link, _ := parseRuling(rests.Ruling); !strings.EqualFold(link.repo, r.repo) {
		return badCard("adjudication is outside the card's repository")
	}
	if why, err := r.edited(card); err != nil {
		return err
	} else if why != "" {
		return badCard("%s", why)
	}
	r.preparation, r.ruling = rests.Preparation, rests.Ruling
	m, err := r.load()
	if err != nil {
		return err
	}
	if m.digest() != rests.Manifest {
		return badCard("preparation does not match the card's manifest digest")
	}
	readme, text, err := r.plan(m)
	if err != nil {
		return err
	}
	again, err := r.read(card)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(first, again) {
		return badCard("issue changed during close revalidation")
	}
	return os.WriteFile(readme, text, 0o644)
}
