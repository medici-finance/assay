package main

import (
	"cmp"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/outcome"
	"github.com/medici-finance/assay/rebuild/internal/verifier"
)

// item is one brief that awaits verification.
type item struct {
	id, key string // id is key, <stream>/<NN>, after the repository when the plan spans several roots
	brief   string // its path
	sha     string // what to verify

	repo, root string // set when the plan spans several roots or the deliverable is in another repository
	source     string // that repository, its checkout, and the commit the brief itself was read at
	sourceRoot string
	tracking   string

	status, implementer          string
	human                        bool // no model decides on it
	risk                         string
	blockedUntil, lane, inRepair string
	deferred, residual           string
	unread                       string // why nothing can be said about it
	noEvidence                   bool
	verdict                      briefdoc.Verdict // the last in its Evidence
	rows                         []verifyRow
	outcome                      outcomeLine
	wake                         wake
	recheck                      string // the reason of a trusted request to look again
	awaiting                     string // the open change that holds its Evidence
}

func (it *item) outcomeOnly() bool { return strings.EqualFold(it.status, "verified") }

type outcomeLine struct {
	TS      string `json:"ts"`
	Brief   string `json:"brief"`
	Outcome string `json:"outcome"`
	SHA     string `json:"sha"`
}

func readItem(root, dir, number string) *item {
	it := &item{noEvidence: true}
	rel := func(p string) string {
		if r, err := filepath.Rel(root, p); err == nil {
			return r
		}
		return p
	}
	pattern := filepath.Join(root, "docs", "streams", dir, "brief-"+number+"-*.md")
	files, _ := filepath.Glob(pattern)
	if len(files) == 0 {
		it.unread = "brief file not found: " + rel(pattern)
		return it
	}
	raw, err := os.ReadFile(files[0])
	if err != nil {
		it.unread = "brief file unreadable: " + rel(files[0]) + " (" + err.Error() + ")"
		return it
	}
	text := string(raw)
	it.brief = rel(files[0])
	front, _, err := briefdoc.Split(text)
	var f briefdoc.Fields
	if err == nil {
		f, err = briefdoc.ParseFields(front)
	}
	if err != nil {
		it.human, it.unread = true, "brief frontmatter unreadable: "+err.Error()
		return it
	}
	it.risk = riskReason(f.Risk)
	it.human = f.Risk != briefdoc.Risk{} || f.Values["gate"] == "human"
	for key, to := range map[string]*string{"implementer": &it.implementer, "blocked-until": &it.blockedUntil,
		"verify-lane": &it.lane, "in-repair": &it.inRepair} {
		*to = strings.TrimSpace(f.Values[key])
	}
	it.rows = planRows(text)
	deferred, lane, window := held(it.rows)
	it.deferred, it.lane = deferred, cmp.Or(it.lane, lane)
	if it.blockedUntil == "" && window {
		it.blockedUntil = awaitsWindow
	}
	evidence := briefdoc.Section(text, "Evidence", false)
	if it.noEvidence = !briefdoc.HasContent(evidence); !it.noEvidence {
		if it.verdict = briefdoc.LastVerdict(evidence, true); it.verdict != briefdoc.VerdictPass && it.verdict != briefdoc.VerdictFail {
			it.residual = onlineResidual(evidence, it.rows)
		}
	}
	return it
}

func riskReason(r briefdoc.Risk) string {
	var yes []string
	for i, on := range []bool{r.Regulatory, r.Customer, r.Irreversible, r.SensitiveData} {
		if on {
			yes = append(yes, briefdoc.RiskKeys()[i])
		}
	}
	if len(yes) == 0 {
		return ""
	}
	return "risk: " + strings.Join(yes, ", ")
}

// class puts first what was implemented and never verified.
func (it *item) class() int {
	if strings.EqualFold(it.status, "implemented") && it.noEvidence {
		return 0
	}
	return 1
}

var streamLine = regexp.MustCompile(`(?m)^stream:\s*(\S+)`)

// board gives the briefs of a root that await verification, in order, and what became of earlier runs.
func board(root string) (items []*item, records []outcome.Record, err error) {
	streams := filepath.Join(root, "docs", "streams")
	entries, err := os.ReadDir(streams)
	if err != nil {
		return nil, nil, err
	}
	if records, err = outcome.Read(os.DirFS(cmp.Or(root, ".")), root); err != nil {
		return nil, nil, err
	}
	type place struct{ stream, number string }
	at := map[*item]place{}
	for _, e := range entries {
		raw, err := os.ReadFile(filepath.Join(streams, e.Name(), "README.md"))
		if err != nil || !e.IsDir() {
			continue
		}
		stream := e.Name()
		if m := streamLine.FindSubmatch(raw); m != nil {
			stream = string(m[1])
		}
		for i, cell := range table(strings.Split(string(raw), "\n"), "#", "status") {
			number, status := cell("#"), cell("status")
			if i == 0 || number == "" || !strings.EqualFold(status, "implemented") && !strings.EqualFold(status, "verified") {
				continue
			}
			it := readItem(root, e.Name(), number)
			it.key, it.status = stream+"/"+number, status
			it.id, at[it] = it.key, place{stream, number}
			items = append(items, it)
		}
	}
	slices.SortStableFunc(items, func(a, b *item) int {
		return cmp.Or(a.class()-b.class(), cmp.Compare(at[a].stream, at[b].stream), cmp.Compare(at[a].number, at[b].number))
	})
	return items, records, nil
}

// readRoot is board with everything that bears on whether an item may be dispatched now.
func (p *planner) readRoot(repo, root string) ([]*item, error) {
	items, records, err := board(root)
	if err != nil {
		return nil, err
	}
	latest, ahead := outcome.Latest(records, time.Now())
	inputs := &remembered{Inputs: verifier.Inputs{Root: root, ToolVersion: kit.ReleaseTagOrDev()}}
	for _, it := range items {
		it.sha = p.sha
		if repo != "" {
			it.id, it.repo, it.root = repo+":"+it.key, repo, root
		}
		if it.unread == "" && ahead[it.key] {
			it.unread = "verify-outcome record for " + it.key +
				" carries a ts more than the clock-skew tolerance ahead of now — could-not-check, never let win (#1803 SR-1803-2)"
		}
		if rec, ok := latest[it.key]; ok {
			p.readOutcome(it, rec, cmp.Or(repo, p.home), inputs)
		}
		if it.unread == "" {
			if err := p.associate(it, root); err != nil {
				it.unread = "verifier association: " + err.Error()
			}
		}
	}
	return items, nil
}

func (p *planner) readOutcome(it *item, rec outcome.Record, repo string, inputs outcome.Inputs) {
	var line outcomeLine
	if json.Unmarshal(rec.Raw, &line) == nil && line.Brief != "" {
		it.outcome = line
	}
	r, ok := outcome.ParseReceipt(rec.Raw)
	if !ok {
		var head struct {
			Schema string `json:"wake_schema"`
		}
		if json.Unmarshal(rec.Raw, &head) == nil && head.Schema == outcome.ReceiptSchema && it.unread == "" {
			it.unread = "latest wake receipt for " + it.key + " could not decode — could-not-check, never fall back to an older receipt"
		}
		return
	}
	if !r.FailedOrHeld() {
		return
	}
	it.wake = wakeOf(r, rowIDs(it.rows), it.deferred, inputs, p.states, cmp.Or(r.Repo, repo), p.now)
	it.recheck = trustedRecheck(r, repo)
}

// associate finds the checkout of the one repository a brief delivers to, when that is not its own.
func (p *planner) associate(it *item, root string) error {
	raw, err := os.ReadFile(filepath.Join(root, it.brief))
	if err != nil {
		return err
	}
	text := string(raw)
	if !strings.Contains(text, "deliverable_repo:") && !strings.Contains(text, "homed-in:") && len(briefdoc.BriefFilesTags(text)) == 0 {
		return nil
	}
	repo, head, err := p.pass.Head(root)
	if err != nil {
		return err
	}
	to, err := p.pass.Deliverables(root, head, it.brief)
	switch {
	case err != nil:
		return err
	case len(to) == 0 || len(to) == 1 && strings.EqualFold(to[0], repo):
		return nil
	case len(to) != 1:
		return kit.Unverifiable("verifier queue requires one unambiguous declared deliverable", nil)
	}
	_, tracking, err := p.pass.Snapshot(root)
	if err != nil {
		return err
	}
	at, err := verifier.Checkout(to[0], root)
	if err != nil {
		return err
	}
	source, sha, err := p.pass.Snapshot(at)
	if err != nil {
		return err
	}
	if !strings.EqualFold(source, to[0]) {
		return kit.Refused("configured verifier deliverable root has the wrong origin")
	}
	it.repo, it.root, it.tracking, it.source, it.sourceRoot, it.sha = repo, root, tracking, source, at, sha
	return nil
}

// remembered reads each input once.
type remembered struct {
	verifier.Inputs
	seen map[string]func() (string, bool)
}

func (r *remembered) Revision(key string) (string, bool) {
	if _, ok := r.seen[key]; !ok {
		v, known := r.Inputs.Revision(key)
		if r.seen == nil {
			r.seen = map[string]func() (string, bool){}
		}
		r.seen[key] = func() (string, bool) { return v, known }
	}
	return r.seen[key]()
}

// firstLine is an error on one line.
func firstLine(err error) string {
	line, _, _ := strings.Cut(strings.TrimSpace(err.Error()), "\n")
	return line
}

func refer(number int) string { return fmt.Sprintf("#%d", number) }
