package board

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/workref"
)

// `lifecycle-preflight` judges, before the merge, the status move a pull request's Brief: trailer asks for: the lint hold,
// the design and decision gates and the recorded rulings. Exit code 0 is a pass, 1 a problem, 3 not checked.

var (
	preflightRepoRe = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)
	anyCaseSHARe    = regexp.MustCompile(`^[0-9a-fA-F]{40}$`)
)

type preflightBrief struct {
	ID       string   `json:"id"`
	Class    string   `json:"classification"`
	From     string   `json:"from,omitempty"`
	To       string   `json:"to,omitempty"`
	Problems []string `json:"problems,omitempty"`
	file     *BriefFile
}

func (b *preflightBrief) delivered() bool { return b.Class == "delivery" }

type preflightResult struct {
	Schema   string            `json:"schema"`
	Repo     string            `json:"repo"`
	PR       int               `json:"pr"`
	Head     string            `json:"headSha"`
	LookedAt bool              `json:"lookedAt"`
	Passed   bool              `json:"passed"`
	Briefs   []*preflightBrief `json:"briefs"`
	Reason   string            `json:"reason,omitempty"`
}

type preflight struct {
	v         *View
	repo      string
	pr        int
	head      string
	base      string // the commit the change is judged against
	gate      gateJudge
	token     string
	rest      *restClient
	stderr    io.Writer
	briefs    []*preflightBrief
	delivered []lifecycleCell
}

func LifecyclePreflight(args []string, stdout, stderr io.Writer) int {
	fs := verbFlags("lifecycle-preflight", stderr)
	root := fs.String("root", ".", "materialized PR tree to evaluate (read only)")
	repo := fs.String("repo", "", "GitHub owner/name")
	pr := fs.Int("pr", 0, "pull request number")
	head := fs.String("expected-head", "", "required immutable PR head SHA")
	base := fs.String("base-rev", "", "judged base commit (default: HEAD^1 of a --root merge checkout whose HEAD^2 is --expected-head)")
	tokenFile := fs.String("token-file", "", "GitHub read token file (else GITHUB_TOKEN)")
	asJSON := fs.Bool("json", false, "emit lifecycle-preflight-v1 JSON")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() != 0 || !preflightRepoRe.MatchString(*repo) || *pr <= 0 || !anyCaseSHARe.MatchString(*head) {
		fmt.Fprintln(stderr, "lifecycle-preflight requires --repo owner/name --pr N --expected-head SHA")
		return 2
	}
	p := &preflight{v: NewView(*root, LoadConfig(inCI()), Options{}), repo: *repo, pr: *pr, head: *head, stderr: stderr}
	defer p.v.git.close()
	res := preflightResult{Schema: "lifecycle-preflight-v1", Repo: *repo, PR: *pr, Head: *head}
	var tokenErr, baseErr, err error
	p.token, tokenErr = readToken(*tokenFile)
	p.base, baseErr = p.v.judgedBase(*head, *base)
	if tokenErr != nil {
		res.Reason = tokenErr.Error()
	} else {
		if err = baseErr; err == nil {
			p.rest = newRest(p.token)
			err = p.run()
		}
		if err != nil {
			res.Reason = "could-not-check: " + err.Error()
		} else {
			res.LookedAt = true
			res.Passed = !slices.ContainsFunc(p.briefs, func(b *preflightBrief) bool { return len(b.Problems) > 0 })
		}
	}
	if res.Briefs = p.briefs; res.Briefs == nil {
		res.Briefs = []*preflightBrief{}
	}
	if !res.print(*asJSON, stdout, stderr) || !res.LookedAt {
		return 3
	}
	if !res.Passed {
		return 1
	}
	return 0
}

func (res *preflightResult) print(asJSON bool, stdout, stderr io.Writer) bool {
	if asJSON {
		if err := json.NewEncoder(stdout).Encode(res); err != nil {
			fmt.Fprintln(stderr, err)
			return false
		}
		return true
	}
	fmt.Fprintf(stdout, "lifecycle-preflight: passed=%t lookedAt=%t PR #%d head %s\n", res.Passed, res.LookedAt, res.PR, res.Head)
	for _, b := range res.Briefs {
		fmt.Fprintf(stdout, "  %s: %s %s -> %s\n", b.ID, b.Class, b.From, b.To)
		for _, p := range b.Problems {
			fmt.Fprintf(stdout, "    %s\n", p)
		}
	}
	if res.Reason != "" {
		fmt.Fprintln(stdout, res.Reason)
	}
	return true
}

// judgedBase is the commit asked for, or the first parent of a merge checkout whose second parent is the head.
func (v *View) judgedBase(head, asked string) (string, error) {
	commit := func(rev string) (string, error) {
		args := []string{"rev-parse", "--verify", "--quiet", rev + "^{commit}"}
		out, err := v.git.run(args...)
		if err != nil {
			why := strings.TrimSpace(stderrOf(err))
			if why == "" {
				why = err.Error()
			}
			return "", fmt.Errorf("git %s: %s", strings.Join(args, " "), why)
		}
		return strings.TrimRight(out, "\n"), nil
	}
	if strings.HasPrefix(asked, "-") {
		return "", fmt.Errorf("--base-rev %q is not a revision", asked)
	} else if asked != "" {
		return commit(asked)
	}
	merged, err := commit("HEAD^2")
	if err != nil {
		return "", fmt.Errorf("judged base unknown: --root is not a PR merge checkout and no --base-rev was given (%v)", err)
	}
	if !strings.EqualFold(merged, head) {
		return "", fmt.Errorf("judged base unknown: merge checkout HEAD^2 is %s, not the expected head %s", merged, head)
	}
	return commit("HEAD^1")
}

func (p *preflight) pull() (pull listedPull, err error) {
	body, status, err := p.rest.get(fmt.Sprintf("/repos/%s/pulls/%d", p.repo, p.pr))
	if err != nil {
		return pull, err
	}
	if status != http.StatusOK {
		return pull, errors.New(httpReason(status, body))
	}
	if err := json.Unmarshal(body, &pull); err != nil {
		return pull, fmt.Errorf("unreadable pull response: %w", oldNames(err))
	}
	if pull.Number != p.pr || !anyCaseSHARe.MatchString(pull.Head.SHA) {
		return pull, errors.New("pull response lacks matching number or head SHA")
	}
	return pull, nil
}

// declaredBriefs are the briefs a body delivers; what cannot be told apart is refused.
func declaredBriefs(body string) (refs []string, err error) {
	declared, elsewhere := 0, false
	for _, l := range workref.OutsideFences(body) {
		line := strings.TrimSpace(l.Text)
		if value, ok := strings.CutPrefix(line, "Brief:"); ok {
			if declared++; strings.TrimSpace(value) == "" {
				return nil, errors.New("empty Brief: declaration")
			}
		}
		value, ok := strings.CutPrefix(line, "Cross-repo-brief:")
		elsewhere = elsewhere || ok && strings.TrimSpace(value) != ""
	}
	if declared > 1 {
		return nil, errors.New("ambiguous delivery: more than one unfenced Brief: declaration")
	}
	for _, t := range workref.ScanTrailers(body) {
		if t.Kind == workref.TrailerBrief {
			refs = append(refs, canonicalKey(strings.TrimRight(t.Value, ".,;:")))
		}
	}
	if declared != len(refs) {
		return nil, errors.New("malformed Brief: declaration")
	}
	for _, ref := range refs {
		if _, _, ok := briefKey(ref); !ok {
			return nil, fmt.Errorf("invalid Brief: reference %q", ref)
		}
	}
	if elsewhere {
		return nil, errors.New("a Cross-repo-brief: delivery is not evaluated by this repository's lifecycle check; " +
			"a maintainer confirms its lifecycle in the brief's own repository (maintainer lane)")
	}
	return refs, nil
}

func (p *preflight) run() error {
	pull, err := p.pull()
	if err != nil {
		return err
	}
	if pull.Head.SHA != p.head {
		return fmt.Errorf("PR head changed: expected %s, observed %s", p.head, pull.Head.SHA)
	}
	refs, err := declaredBriefs(pull.Body)
	if err != nil {
		return err
	}
	changed := "PR head or declaration changed during preflight of a non-delivery"
	if len(refs) > 0 {
		changed = "PR head or delivery trailers changed during preflight of a delivery"
		if err := p.judge(refs); err != nil {
			return err
		}
	}
	latest, err := p.pull()
	if err != nil {
		return err
	}
	if latest.Head.SHA != p.head || latest.Body != pull.Body {
		return errors.New(changed)
	}
	return nil
}

func (p *preflight) judge(refs []string) error {
	if err := p.v.load(); err != nil {
		return err
	}
	c := p.v.newClassifier(p.rest, p.repo, p.token, p.stderr)
	c.parts = p.v.partials(p.repo)
	p.v.attachPlaceholders()
	for _, id := range refs {
		b, err := p.classify(c, id)
		if err != nil {
			return err
		}
		p.briefs = append(p.briefs, b)
	}
	for _, step := range []func() error{p.lintHold, p.designGate, p.decisionGate, p.designRuling} {
		if err := step(); err != nil {
			return err
		}
	}
	return nil
}

// row finds a brief's row and stream.
func (p *preflight) row(id string) (*Stream, *Brief) {
	stream, num, _ := briefKey(id)
	for _, s := range p.v.streams {
		if in(stream, filepath.Base(s.Dir), s.Name) && s.row(num) != nil {
			return s, s.row(num)
		}
	}
	return nil, nil
}

func (p *preflight) classify(c *classifier, id string) (*preflightBrief, error) {
	stream, num, _ := briefKey(id)
	s, row := p.row(id)
	if row == nil {
		return nil, fmt.Errorf("Brief: %s has no readable board row", id)
	}
	b := &preflightBrief{ID: id, Class: "delivery", From: row.Status, To: row.Status}
	if in(row.Status, "todo", "in-progress") {
		b.To = cellImplemented
	}
	found := false
	for _, path := range p.v.briefPaths(s) {
		if !isFileOf(p.v.rel(path), stream, num) {
			continue
		}
		bf, err := p.v.brief(path)
		if err != nil {
			return nil, err
		}
		b.file, found = bf, true
	}
	if !found {
		return nil, fmt.Errorf("Brief: %s has no readable brief file", id)
	}
	for key, why := range c.parts.doubts {
		if canonicalKey(key) == id {
			return nil, errors.New(why)
		}
	}
	files := c.files(p.pr)
	if files.err != nil {
		return nil, files.err
	}
	if len(files.files) == 0 {
		return nil, fmt.Errorf("PR #%d file list is empty", p.pr)
	}
	if c.parts.has(p.pr, id) {
		b.Class, b.To = "partial", b.From
		return b, nil
	}
	only, err := c.notDelivery(p.pr, id)
	if err != nil {
		return nil, err
	}
	if only {
		b.Class, b.To = "authoring-or-evidence", b.From
		return b, nil
	}
	p.delivered = append(p.delivered, lifecycleCell{ID: id, Cell: cellImplemented, Source: sourcePull,
		Witness: fmt.Sprintf("prospective PR #%d head %s", p.pr, p.head)})
	return b, nil
}

func (p *preflight) tell(id string, problems ...string) {
	for _, b := range p.briefs {
		if b.ID == canonicalKey(id) {
			b.Problems = append(b.Problems, problems...)
		}
	}
}

func (p *preflight) lintHold() error {
	r := &reconciler{stderr: io.Discard, v: p.v, onBoard: true, reconcileResult: reconcileResult{Briefs: p.delivered}}
	if _, err := r.writeRows(); err != nil {
		return err
	}
	for _, h := range r.Held {
		p.tell(h.ID, h.Problems...)
	}
	return nil
}

func (p *preflight) designGate() error {
	all, err := p.v.decisions()
	if err != nil {
		return errors.New("design register could not be read")
	}
	for _, b := range p.briefs {
		if !b.delivered() || !in(b.To, designedStatuses...) {
			continue
		}
		s, row := p.row(b.ID)
		for c := range p.v.cards([]*Stream{s}) {
			if c.Num == row.Num && c.File.designDue() {
				if fault := c.designFault(fmt.Sprintf("%q", b.To), all); fault != "" {
					addOnce(&b.Problems, fault)
				}
			}
		}
	}
	return nil
}

func (p *preflight) decisionGate() error {
	was, err := p.v.gatesAt(p.base)
	if err != nil {
		return err
	}
	p.gate = p.v.gateJudge(p.repo, p.base)
	p.gate.rest = p.rest
	p.gate.aliases()
	head := p.v.gatesOnDisk("", nil)
	for _, c := range p.delivered {
		for _, g := range head {
			if canonicalKey(g.board) == c.ID && in(g.status, "todo", "in-progress") {
				g.status = cellImplemented
			}
		}
	}
	for _, verdict := range p.gate.judge(judgeGates(was, head)) {
		if verdict.refused {
			p.tell(verdict.board, verdict.detail)
		}
	}
	return nil
}

// designRuling checks the decision record a delivered brief's design cites, and the ruling it links.
func (p *preflight) designRuling() error {
	all, err := p.v.decisions()
	if err != nil {
		return err
	}
	var register report
	decisionFaults(&register, all)
	for _, b := range p.briefs {
		if !b.delivered() || b.file == nil || !b.file.riskGated() || strings.TrimSpace(b.file.Design) == "" {
			continue
		}
		if !leadingDayRe.MatchString(b.file.Authored) {
			return fmt.Errorf("Brief: %s authored: %q does not parse; its design record could not be checked", b.ID, b.file.Authored)
		}
		if !b.file.designDue() {
			continue
		}
		for _, d := range all {
			if d.ID != b.file.Design {
				continue
			}
			for _, fault := range register.P {
				if strings.HasPrefix(fault, d.file+":") {
					b.Problems = append(b.Problems, fault)
				}
			}
			ask := p.v.decisionAsk(d.file)
			if strings.TrimSpace(ask.link) == "" {
				continue
			}
			p.v.askForRecord(&ask, p.repo, p.gate.aliases())
			switch found := p.gate.find(ask); {
			case in(found.reason, rulingUnresolvable, rulingUnreadable):
				return fmt.Errorf("%s: %s", ask.id, found.detail)
			case !found.stands():
				b.Problems = append(b.Problems, fmt.Sprintf("%s: ruling %s: %s", ask.id, found.reason, found.detail))
			}
		}
	}
	return nil
}
