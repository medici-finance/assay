package board

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
	"github.com/medici-finance/assay/rebuild/internal/issueflow"
)

// A placeholder stands on the board for one open issue, whose text is the brief.

type Placeholder struct {
	Path, Brief, Repo                  string
	Issue, Wave                        int
	Effort, Gate, Status, Value        string
	Labels                             []string
	Blocked, BlockedAt, CloseCandidate string
	Handoff, HandoffOpened             string
	intake                             issueflow.Assessment
}

var (
	placeholderRe = regexp.MustCompile(`^(?:[a-z0-9][a-z0-9-]*-)?issue-([0-9]+)\.md$`)
	systemLabels  = []string{"verify-gate", "live-verify", "needs-decision", "review-request", "needs-human"}
	riskLabels    = []string{"funds", "security", "risk:high"}
	closeVerdicts = []string{"FIXED-NOT-CLOSED", "WONTFIX", "DUPLICATE", "STALE"}
)

func readLabels(labels []string) issueflow.Labels {
	return issueflow.ReadLabels(labels, func(l string) bool { return in(l, systemLabels...) })
}

// placeholderGate is human for an issue whose labels or title name something risky.
func (v *View) placeholderGate(labels []string, title string) string {
	var extra []string
	for _, t := range v.cfg.RiskExtra {
		word, _, _ := strings.Cut(strings.Trim(strings.TrimSpace(t), "/"), "/")
		if word = strings.ToLower(word); word != "" {
			extra = append(extra, word)
		}
	}
	for _, l := range labels {
		if l = strings.ToLower(strings.TrimSpace(l)); in(l, riskLabels...) || in(l, extra...) {
			return "human"
		}
	}
	word := regexp.MustCompile(`(?i)\b(` + strings.Join(append(extra, "auth", "funds", "security"), "|") + `)\b`)
	if word.MatchString(strings.ToLower(title + " " + strings.Join(labels, " "))) {
		return "human"
	}
	return "model"
}

// readPlaceholder returns nil for a file that is something else.
func (v *View) readPlaceholder(path string) (*Placeholder, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	content := strings.ReplaceAll(string(raw), "\r\n", "\n")
	if first, _, _ := strings.Cut(content, "\n"); strings.TrimSpace(first) != "---" {
		return nil, nil
	}
	front, _, err := briefdoc.Split(content)
	if err != nil {
		return nil, fmt.Errorf("%s: %v", path, err)
	}
	var data map[string]any
	if err := yaml.Unmarshal([]byte(front), &data); err != nil {
		return nil, fmt.Errorf("%s: frontmatter: %w", path, err)
	}
	if data["schema"] != placeholderV1 {
		return nil, nil
	}
	p := &Placeholder{Path: path, Status: "todo"}
	var bad []string
	text := func(key string, into *string, wrong string) {
		if given, ok := data[key]; ok {
			if s, ok := given.(string); ok {
				*into = s
			} else {
				bad = append(bad, key+" must be a "+wrong)
			}
		}
	}
	if s, ok := data["brief"].(string); ok {
		p.Brief = s
	} else {
		bad = append(bad, "brief must be a string")
	}
	var ok bool
	if p.Issue, ok = data["issue"].(int); !ok {
		bad = append(bad, "issue must be an integer")
	}
	if s, _ := data["repo"].(string); strings.TrimSpace(s) != "" {
		p.Repo = strings.TrimSpace(s)
	} else {
		bad = append(bad, "repo must be a non-empty string (owner/name)")
	}
	if wave, given := data["wave"]; given {
		if p.Wave, ok = wave.(int); !ok {
			bad = append(bad, "wave must be an integer")
		}
	}
	text("status", &p.Status, "string")
	if labels, given := data["labels"]; given {
		if p.Labels, err = stringList(labels); err != nil {
			bad = append(bad, fmt.Sprintf("labels: %v", err))
		}
	}
	text("value", &p.Value, "string")
	text("blocked", &p.Blocked, "string")
	text("close-candidate", &p.CloseCandidate, "string")
	if at, ok := data["blockedAt"].(time.Time); ok {
		p.BlockedAt = at.Format(time.RFC3339)
	} else {
		text("blockedAt", &p.BlockedAt, "string (ISO 8601) or an unquoted timestamp")
	}
	for _, field := range []*string{&p.Status, &p.Blocked, &p.CloseCandidate, &p.BlockedAt} {
		*field = strings.TrimSpace(*field)
	}
	p.Status = strings.ToLower(p.Status)
	if p.Gate, _ = data["gate"].(string); p.Gate == "" {
		p.Gate = v.placeholderGate(p.Labels, "")
	}
	if p.Effort, _ = data["effort"].(string); p.Effort == "" {
		p.Effort = "M"
	}
	if len(bad) > 0 {
		return nil, fmt.Errorf("%s: %s", path, strings.Join(bad, "; "))
	}
	p.Handoff, _ = data["handoff"].(string)
	p.HandoffOpened, _ = data["handoff-opened"].(string)
	h, err := issueflow.Read(path, p.Handoff)
	p.intake = h.Assess(fmt.Sprintf("%s#%d", p.Repo, p.Issue), p.HandoffOpened, readLabels(p.Labels), err == nil)
	return p, nil
}

func (p *Placeholder) num() string { return strings.TrimSuffix(filepath.Base(p.Path), ".md") }

// row is the board line of a placeholder.
func (p *Placeholder) row() Brief {
	ref := fmt.Sprintf("%s#%d", p.Repo, p.Issue)
	b := Brief{Num: p.num(), Title: fmt.Sprintf("%s — see issue (gate:%s, effort:%s)", ref, p.Gate, p.Effort), Wave: p.Wave, Effort: p.Effort,
		Status: p.Status, Schema: placeholderV1, Value: p.Value, Blocked: p.Blocked, IssueRefs: []string{ref}}
	if p.CloseCandidate != "" {
		b.Title = "[close:" + p.CloseCandidate + "] " + b.Title
	}
	if p.Blocked != "" {
		b.Title = "[blocked:" + p.Blocked + "] " + b.Title
	}
	if !p.intake.Settled() {
		b.IntakeOpen = p.intake.State
		b.Title = "[intake:" + p.intake.State + "] " + b.Title
	}
	return b
}

func (v *View) placeholderFiles(dir string) (out []string) {
	entries, _ := v.readDir(dir)
	for _, e := range entries {
		if placeholderRe.MatchString(e.Name()) {
			out = append(out, filepath.Join(dir, e.Name()))
		}
	}
	return out
}

// attachPlaceholders puts every placeholder on its stream's table.
func (v *View) attachPlaceholders() {
	for _, s := range v.streams {
		for _, path := range v.placeholderFiles(s.Dir) {
			if p, _ := v.readPlaceholder(path); p != nil {
				s.Placeholders = append(s.Placeholders, p)
				s.Briefs = append(s.Briefs, p.row())
			}
		}
	}
}

func placeholders(v *View) (r report) {
	for _, s := range v.checked {
		for _, path := range v.placeholderFiles(s.Dir) {
			p, err := v.readPlaceholder(path)
			if err != nil {
				r.prob("%s", err.Error())
			}
			if p == nil {
				continue
			}
			bad := func(format string, a ...any) { r.prob("%s: "+format, append([]any{path}, a...)...) }
			if num := placeholderRe.FindStringSubmatch(filepath.Base(path))[1]; strconv.Itoa(p.Issue) != num {
				bad("frontmatter issue %d != filename issue %s", p.Issue, num)
			}
			if want := s.Name + "/" + p.num(); p.Brief != want {
				bad("brief %q does not match filename-derived id %q", p.Brief, want)
			}
			if !in(p.Effort, "S", "M", "L") {
				bad("invalid effort %q (want S, M or L)", p.Effort)
			}
			if !in(p.Gate, "model", "human") {
				bad("invalid gate %q (want model or human)", p.Gate)
			}
			if !in(p.Status, "todo", "in-progress", "implemented", "verified", "done", "blocked") {
				bad("invalid status %q", p.Status)
			}
			if !in(p.Value, "", "low", "med", "high") {
				bad("invalid value %q (want low, med or high)", p.Value)
			}
			if !in(p.Blocked, "", "awaiting-issue-response") {
				bad("invalid blocked %q (want \"awaiting-issue-response\" or omit)", p.Blocked)
			}
			if p.CloseCandidate != "" && !in(p.CloseCandidate, closeVerdicts...) {
				bad("invalid close-candidate %q (want FIXED-NOT-CLOSED, WONTFIX, DUPLICATE or STALE)", p.CloseCandidate)
			}
			if p.Blocked != "" && p.BlockedAt == "" {
				bad("blocked is set but blockedAt is missing — blockedAt must be an ISO 8601 timestamp")
			}
			if _, err := time.Parse(time.RFC3339, p.BlockedAt); p.BlockedAt != "" && err != nil {
				bad("blockedAt %q is not a valid RFC 3339 timestamp", p.BlockedAt)
			}
		}
	}
	return r.sorted()
}

// archivedPlaceholders finds work moved out of sight, under done/, before it was done.
func archivedPlaceholders(v *View) (r report) {
	const done = "done"
	for _, s := range v.checked {
		for _, p := range s.Placeholders {
			if p.Status == done {
				r.note("%s: retired placeholder (status: done) at the stream root — archive candidate, "+
					"run `statusgen --scan-issues` to move it into %s/", p.Path, done)
			}
		}
		dir := filepath.Join(s.Dir, done)
		for _, path := range v.placeholderFiles(dir) {
			if p, err := v.readPlaceholder(path); err != nil {
				r.prob("%s", err.Error())
			} else if p != nil && p.Status != done {
				r.prob("%s: placeholder under %s/ has status %q — only `status: done` work may be archived (no parking active work out of sight)",
					path, done, p.Status)
			}
		}
		entries, _ := v.readDir(dir)
		for _, e := range entries {
			num, ok := briefNum(e.Name())
			if !ok || !isBriefPath(e.Name()) {
				continue
			}
			if row := s.row(num); row != nil && row.Status != done && !isWithdrawn(row.Status) {
				r.prob("%s: brief under %s/ has README-row status %q — only `status: done` (or `withdrawn`) work may be archived (no parking active work out of sight)", filepath.Join(dir, e.Name()), done, row.Status)
			}
		}
	}
	return r.sorted()
}

// issueClaims are the placeholders a branch for an issue takes.
func (v *View) issueClaims(branch string, held map[string]bool) {
	if m := issueBranchRe.FindStringSubmatch(branch); m != nil {
		n, err := strconv.Atoi(m[1])
		for _, s := range v.streams {
			for _, p := range s.Placeholders {
				if err == nil && p.Issue == n {
					held[s.Name+"/"+p.num()] = true
				}
			}
		}
	}
}
