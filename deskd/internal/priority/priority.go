// Package priority screens the same issues that the local inbox already polls.
// Its in-memory evidence is for reading only, never for granting a capability.
package priority

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"os/exec"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/medici-finance/assay/deskd/internal/adapter"
	"github.com/medici-finance/assay/deskd/internal/domain"
	"github.com/medici-finance/assay/deskd/internal/index"
)

//go:embed screen.jq
var classify string

type Feed struct {
	Source     index.Fetcher
	CellRoster *Roster
	mu         sync.RWMutex
	latest     map[string]adapter.FetchResult
	// clean holds each repo's decisions from its last checked-clean read. A
	// "not modified" answer refers to these, even when a read failed in between.
	clean map[string][]adapter.RawIssue
}

func (f *Feed) RefreshCycle(ctx context.Context) {
	if cycle, ok := f.Source.(index.CycleRefresher); ok {
		cycle.RefreshCycle(ctx)
	}
}
func (f *Feed) FetchEscalations(ctx context.Context, repo adapter.Repo) adapter.FetchResult {
	res := f.Source.FetchEscalations(ctx, repo)
	f.Observe(repo.String(), res)
	return res
}
func (f *Feed) Observe(repo string, res adapter.FetchResult) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.latest == nil {
		f.latest = make(map[string]adapter.FetchResult)
		f.clean = make(map[string][]adapter.RawIssue)
	}
	if res.Health.NotModified {
		issues, ok := f.clean[repo]
		if !ok {
			return
		}
		res.Issues = issues
	} else {
		var decisions []adapter.RawIssue
		for _, iss := range res.Issues {
			if !iss.Closed && slices.Contains(iss.Labels, "needs-decision") {
				decisions = append(decisions, iss)
			}
		}
		res.Issues = decisions
		if res.Health.Assessment.Confidence == domain.CheckedClean {
			f.clean[repo] = decisions
		}
	}
	f.latest[repo] = res
}

type Roster struct {
	ids      map[string]int64
	Ratifier string   `json:"ratifier"`
	Apps     []string `json:"apps"`
	Trusted  []string `json:"trusted"`
}

type Candidate struct {
	ID, URL, Title, Reference, Cell, Repo string
	Gold                                  bool
	Typed                                 []string
}
type Pick struct {
	Impact  Impact
	number  int
	updated time.Time
	markers []string
	Candidate
	Links, Choices []string
	Context        string
	Urgent         bool
	Filed          time.Time
}
type Skipped struct{ ID, Reference, Reason string }
type List struct {
	Coverage                                        Coverage
	Picks                                           []Pick
	Skipped                                         []Skipped
	Ready, Ruled, Single, Default, Prepare, Unknown int
	Checked                                         time.Time
	Partial, Unavailable                            bool
}
type verdict struct {
	URL, Class, Ruling string
	Trusted, Replied   bool
	Choices            []string
}
type author struct {
	Login string `json:"login"`
}
type comment struct {
	Author author `json:"author"`
	Body   string `json:"body"`
	Edited bool   `json:"includesCreatedEdit"`
	URL    string `json:"url"`
}
type detail struct {
	Author   author    `json:"author"`
	Body     string    `json:"body"`
	Comments []comment `json:"comments"`
}

func login(name string, bot bool) author {
	if bot && !strings.HasSuffix(name, "[bot]") {
		name += "[bot]"
	}
	return author{name}
}

// Older briefs use an unheaded "Options:" with the same numbered grammar.
// Normalize this heading only for the walk, never the issue or answer options.
var plainHeading = regexp.MustCompile(`(?im)^[ \t]*(?:\*\*)?options[:.](?:\*\*)?[ \t]*\r?$`)
var hasHeading = regexp.MustCompile(`(?im)^\s*#{1,6}\s*options?\b`)

func screen(ctx context.Context, roster Roster, issues []adapter.RawIssue) ([]verdict, error) {
	var input bytes.Buffer
	batch := make([][2]any, 0, len(issues))
	for _, iss := range issues {
		body := iss.Body
		if !hasHeading.MatchString(body) {
			body = plainHeading.ReplaceAllString(body, "## Options")
		}
		d := detail{Author: login(iss.Author, iss.AuthorBot), Body: body}
		for _, c := range iss.Comments {
			if !c.Minimized {
				d.Comments = append(d.Comments, comment{login(c.Login, c.AuthorBot), c.Body, c.Edited, c.URL})
			}
		}
		batch = append(batch, [2]any{map[string]string{"url": iss.URL}, d})
	}
	if err := json.NewEncoder(&input).Encode(map[string]any{"roster": roster, "issues": batch}); err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, "jq", "-c", classify)
	cmd.Env = []string{}
	cmd.Stdin = &input
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	decoder := json.NewDecoder(bytes.NewReader(out))
	results := make([]verdict, len(issues))
	for i := range results {
		if err := decoder.Decode(&results[i]); err != nil || results[i].URL != issues[i].URL {
			return nil, errors.New("incomplete decision screen")
		}
	}
	return results, nil
}

var gate = regexp.MustCompile(`(?m)^[ \t]*<!--[ \t]*(?:decision-gate|needs-decision):[ \t]*([a-zA-Z0-9_.:/-]{1,110})[ \t]*-->[ \t]*\r?$`)
var impact = regexp.MustCompile(`(?im)^[ \t*]*(?:unblocks|blocks|gates)[*: \t]+([^\n]+)$`)
var linked = regexp.MustCompile(`(?:[a-zA-Z0-9._-]+/[a-zA-Z0-9._-]+)?#[0-9]+\b|\b[a-zA-Z][a-zA-Z0-9_-]+/[0-9]+\b`)
var pending = regexp.MustCompile(`(?i)\b(?:do not (?:answer|decide|close)|(?:keep|leave) (?:this |the )?(?:issue |decision )?open|not (?:yet )?ready (?:to decide|for (?:a )?decision)|after independent verification|only after the merge)\b`)

func links(body string) []string {
	var refs []string
	seen := map[string]bool{}
	add := func(ref string) {
		if !seen[ref] {
			refs = append(refs, ref)
			seen[ref] = true
		}
	}
	for _, m := range gate.FindAllStringSubmatch(body, -1) {
		add(m[1])
	}
	for _, m := range impact.FindAllStringSubmatch(body, -1) {
		for _, ref := range linked.FindAllString(m[1], -1) {
			add(ref)
		}
	}
	return refs
}

// Use only an attributed passage about the decision itself. Ignore metadata,
// quoted blocks, examples and instructions. Do not synthesize a consequence.
var focus = regexp.MustCompile(`(?i)^(?:why (?:now|it matters|this matters)|impact|unblocks|what (?:this )?unblocks|decision needed|what needs a decision|context|situation|problem|ask)(?:$|:\s*(.*)$)`)
var hidden = regexp.MustCompile("(?s)<!--.*?(?:-->|$)|" + "```.*?(?:```|$)")

func excerpt(body string) string {
	body = hidden.ReplaceAllString(body, "")
	for _, part := range strings.Split(strings.ReplaceAll(body, "\r", ""), "\n\n") {
		line := strings.TrimSpace(strings.TrimLeft(part, "# "))
		clean := func(x string) string {
			return strings.Join(strings.Fields(strings.NewReplacer("**", "", "`", "").Replace(x)), " ")
		}
		head, rest, _ := strings.Cut(line, "\n")
		match := focus.FindStringSubmatch(clean(head))
		if match == nil {
			continue
		}
		text := clean(match[1] + " " + rest)
		if text == "" {
			_, tail, _ := strings.Cut(body, part)
			text, _, _ = strings.Cut(strings.TrimSpace(tail), "\n\n")
			text = clean(text)
		}
		first, _, end := strings.Cut(text, ". ")
		if end {
			first += "."
		}
		if len(first) < 18 || len(first) > 200 || strings.Contains(first, "http") || strings.HasPrefix(first, "#") || strings.HasPrefix(first, ">") || strings.HasPrefix(first, "- ") {
			continue
		}
		return first
	}
	return ""
}

// Eligible contains only rows already authorized for this viewer and cell.
func (f *Feed) Rank(ctx context.Context, now time.Time, roster Roster, eligible map[string]Candidate, scope ...string) List {
	var list List
	if roster.Ratifier == "" || len(roster.Trusted) == 0 {
		return List{Unavailable: true}
	}
	var issues []adapter.RawIssue
	seen := map[string]bool{}
	f.mu.RLock()
	for _, res := range f.latest {
		h := res.Health
		age := now.Sub(h.CheckedAt)
		if h.Assessment.Confidence != domain.CheckedClean || age < 0 || age > 5*index.DefaultInterval {
			continue
		}
		for _, iss := range res.Issues {
			row, ok := eligible[iss.URL]
			if !ok || seen[iss.URL] || iss.Title != row.Title || iss.CreatedAt.IsZero() || iss.CommentCount != len(iss.Comments) {
				continue
			}
			if list.Checked.IsZero() || list.Checked.After(h.CheckedAt) {
				list.Checked = h.CheckedAt
			}
			seen[iss.URL] = true
			issues = append(issues, iss)
		}
	}
	f.mu.RUnlock()
	list.Unknown = len(eligible) - len(issues)
	for url, row := range eligible {
		if !seen[url] {
			list.Skipped = append(list.Skipped, Skipped{row.ID, row.Reference, "The latest check did not cover the full issue and thread."})
		}
	}
	if len(issues) == 0 {
		return list
	}
	results, err := screen(ctx, roster, issues)
	if err != nil {
		return List{Unavailable: true}
	}
	for i, v := range results {
		iss := issues[i]
		row := eligible[iss.URL]
		skip := func(reason string) { list.Skipped = append(list.Skipped, Skipped{row.ID, row.Reference, reason}) }
		switch v.Class {
		case "already-ruled":
			list.Ruled++
			skip("A ruling follows the latest request in the discussion.")
			continue
		case "no-fork":
			list.Single++
			skip("The issue offers only one option.")
			continue
		case "reversible-default":
			list.Default++
			skip("The desk can proceed with a reversible default.")
			continue
		case "genuine":
		default:
			list.Unknown++
			continue
		}
		choices := v.Choices
		if len(row.Typed) > 0 {
			choices = row.Typed
		}
		reason := ""
		switch {
		case !v.Trusted:
			reason = "The roster could not confirm the author."
		case slices.Contains(iss.Labels, "human-decided"):
			reason = "The issue already carries the human-decided label."
		case v.Replied:
			reason = "The desk needs to review your latest reply."
		case len(choices) < 2:
			reason = "The desk needs to spell out the alternatives."
		case pending.MatchString(strings.Join(strings.Fields(iss.Body), " ")):
			reason = "The issue names a prerequisite or asks to stay open."
		}
		if reason != "" {
			list.Prepare++
			skip(reason)
			continue
		}
		var markers []string
		for _, m := range gate.FindAllStringSubmatch(iss.Body, -1) {
			markers = append(markers, m[1])
		}
		list.Picks = append(list.Picks, Pick{Candidate: row, markers: markers, number: iss.Number, updated: iss.UpdatedAt, Context: excerpt(iss.Body), Links: links(iss.Body), Choices: choices, Urgent: slices.Contains(iss.Labels, "urgent"), Filed: iss.CreatedAt})
	}
	if src, ok := f.Source.(adapter.DeliveryReader); ok && len(scope) > 0 {
		list.inspect(ctx, src, scope)
	}
	sort.Slice(list.Skipped, func(i, j int) bool { return list.Skipped[i].Reference < list.Skipped[j].Reference })
	order(&list)
	return list
}
func order(list *List) {
	sort.Slice(list.Picks, func(i, j int) bool {
		a, b := list.Picks[i], list.Picks[j]
		if a.Impact.count() != b.Impact.count() {
			return a.Impact.count() > b.Impact.count()
		}
		if a.Impact.count() == 0 && len(a.Links) != len(b.Links) {
			return len(a.Links) > len(b.Links)
		}
		// Only when impact is unknown, use the walk's urgent-then-age default.
		if a.Impact.count() == 0 && len(a.Links) == 0 && a.Urgent != b.Urgent {
			return a.Urgent
		}
		if !a.Filed.Equal(b.Filed) {
			return a.Filed.Before(b.Filed)
		}
		return a.URL < b.URL
	})
	list.Ready = len(list.Picks)
	if list.Ready > 5 {
		list.Picks = list.Picks[:5]
	}
}
