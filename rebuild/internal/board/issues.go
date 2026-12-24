package board

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Issue figures: how many, how old, raised by whom, and how many were closed without a human's hand.

const (
	issueBanner = "Issue metrics are DIAGNOSTIC, per-project, for continuous improvement — " +
		"never a target, an individual scorecard, or a cross-team comparison (Goodhart's law: a measure " +
		"that becomes a target ceases to be a good measure)."
	healBanner = "Self-improvement metrics are DIAGNOSTIC, per-project, for continuous " +
		"improvement — never a target, an individual scorecard, or a cross-team comparison (Goodhart's " +
		"law: a measure that becomes a target ceases to be a good measure). THE STANDING HUMAN MERGE " +
		"GATE IS NOT A TOUCH: every PR in this flow is merged by a human, but that merge approval is the " +
		"system's standing gate on all writes, orthogonal to who found and fixed the problem — only " +
		"diagnosis, direction, decision, reopening, manual closing, or authoring the fix counts as a " +
		"human touch."
	noDesk = "unattributed"
)

var ageBuckets = []string{"<1d", "1-3d", "3-7d", ">7d"}

type issueRecord struct {
	number                     int
	repo, owner, title, author string // repo as it is shown; owner is owner/name
	closed                     bool
	opened, ended              time.Time
	labels                     []string
}

func (r *issueRecord) labelled(want string) bool {
	return slices.ContainsFunc(r.labels, func(l string) bool { return lower(l) == want })
}

func (r *issueRecord) desk() string {
	for _, l := range r.labels {
		if desk, ok := strings.CutPrefix(lower(l), "raised-by:"); ok && strings.TrimSpace(desk) != "" {
			return strings.TrimSpace(desk)
		}
	}
	return noDesk
}

func (r *issueRecord) critical() bool {
	title := strings.ToUpper(r.title)
	return r.labelled("critical") || r.labelled("high-priority") || r.labelled("high") ||
		strings.Contains(title, "URGENT") || strings.Contains(title, "BLOCKER")
}

// issueRecords reads every issue of the scanned repositories; unread says which could not be.
func (v *View) issueRecords() (all []issueRecord, repos, unread []string) {
	scan := v.cfg.ScanRepos
	if len(scan) == 0 {
		scan = []string{""}
	}
	for _, repo := range scan {
		owner := repo
		if repo == "" {
			repo, owner = "(ambient)", v.cfg.HomeRepo
		}
		repos = append(repos, repo)
		found, err := issuesOf(repo, owner)
		if err != nil {
			unread = append(unread, err.Error())
			continue
		}
		all = append(all, found...)
	}
	return all, repos, unread
}

func issuesOf(repo, owner string) (out []issueRecord, err error) {
	if owner == "" {
		return nil, errors.New("deskread issue-list: could-not-check: no repo to read — ASSAY_SCAN_REPOS names none and no home repo is configured")
	}
	listed, err := forgeIssues(owner, "all", "")
	if err != nil {
		return nil, err
	}
	for _, is := range listed {
		bad := func(key, value string, err error) error {
			return fmt.Errorf("deskread issue-list --repo %s: issue #%d has an unreadable %s %q: %v", owner, is.Number, key, value, err)
		}
		r := issueRecord{number: is.Number, repo: repo, owner: owner, title: is.Title, author: is.AuthorLogin,
			closed: strings.EqualFold(is.State, "closed"), labels: filled(is.Labels)}
		if strings.EqualFold(is.AuthorType, "Bot") && r.author != "" && !strings.HasSuffix(strings.ToLower(r.author), "[bot]") {
			r.author += "[bot]"
		}
		if r.opened, err = time.Parse(time.RFC3339, is.CreatedAt); err != nil {
			return nil, bad("createdAt", is.CreatedAt, err)
		}
		if is.ClosedAt != "" {
			if r.ended, err = time.Parse(time.RFC3339, is.ClosedAt); err != nil {
				return nil, bad("closedAt", is.ClosedAt, err)
			}
		}
		out = append(out, r)
	}
	return out, nil
}

// openIssueDebt is lint's one line on stale open issues. An offline run, or one repository unread, says nothing.
func openIssueDebt(v *View) (r report) {
	if !v.Forge {
		return r
	}
	scan, args := v.cfg.ScanRepos, []string{"issues"}
	if len(scan) == 0 {
		scan = []string{""}
	}
	for _, repo := range scan {
		args = append(args, "--repo", repo)
	}
	out, err := exec.Command("deskread", args...).Output()
	var a deskAnswer[struct {
		Repo   string
		Issues []forgeIssue
	}]
	if err != nil || json.Unmarshal(out, &a) != nil || a.Schema != 1 || !in(a.Kind, "", "issues") {
		return r
	}
	answers := map[string][]forgeIssue{}
	for _, e := range a.Repos {
		if _, twice := answers[e.Repo]; twice && e.Repo != "" && in(e.Repo, scan...) {
			return r
		}
		answers[e.Repo] = e.Issues
	}
	for _, p := range a.Partial {
		if p.Repo != "" && in(p.Repo, scan...) {
			return r
		}
	}
	var all []issueRecord
	for _, repo := range scan {
		issues, answered := answers[repo]
		if repo == "" {
			continue
		}
		if !answered {
			return r
		}
		for _, is := range issues {
			opened, _ := time.Parse(time.RFC3339, is.CreatedAt)
			all = append(all, issueRecord{number: is.Number, repo: repo, title: is.Title, opened: opened, labels: is.Labels})
		}
	}
	if s := v.issueReport(all, issueAuthors{}, v.StaleIssueDays).Stale; s.Over > 0 {
		r.N = append(r.N, fmt.Sprintf("issue debt: %d open, %d over %dd, oldest #%d at %s", s.Open, s.Over, s.Days, s.OldestNumber, s.OldestAge))
	}
	return r
}

// issueAuthors tells an agent from a person, and the team from everyone else.
type issueAuthors struct {
	org  string
	team map[string]bool
}

func (v *View) issueAuthors(more string) issueAuthors {
	w := issueAuthors{team: map[string]bool{}}
	if at := strings.Index(v.cfg.HomeRepo, "/"); at > 0 {
		w.org = strings.ToLower(v.cfg.HomeRepo[:at])
	}
	for login := range v.cfg.Logins {
		w.team[strings.ToLower(login)] = true
	}
	for _, login := range filled(strings.Split(more, ",")) {
		w.team[strings.ToLower(login)] = true
	}
	return w
}

func (w issueAuthors) agent(login string) bool {
	l := lower(login)
	return strings.HasSuffix(l, "[bot]") || strings.HasPrefix(l, "app/") || w.org != "" && l == w.org
}

func shortDur(d time.Duration) string {
	if days := d.Hours() / 24; days >= 1 {
		return fmt.Sprintf("%.1fd", days)
	}
	return fmt.Sprintf("%.1fh", d.Hours())
}

type oldIssue struct {
	Number  int    `json:"number"`
	Repo    string `json:"repo"`
	AgeDays int    `json:"ageDays"`
	Age     string `json:"age"`
	Title   string `json:"title"`
}

type issueReport struct {
	Note        string   `json:"note"`
	Generated   string   `json:"generated"`
	Repos       []string `json:"repos"`
	Open        int      `json:"open"`
	Closed      int      `json:"closed"`
	Total       int      `json:"total"`
	CloseRate   string   `json:"closeRate"`
	TimeToClose struct {
		N      int    `json:"n"`
		Median string `json:"median"`
		P90    string `json:"p90"`
	} `json:"timeToClose"`
	ByLabel map[string]int `json:"byLabel"`
	ByType  struct {
		States  int            `json:"states"`
		Defects int            `json:"defects"`
		Other   map[string]int `json:"other"`
	} `json:"byType"`
	Defects struct {
		Total    int `json:"total"`
		Critical int `json:"critical"`
		Normal   int `json:"normal"`
	} `json:"defects"`
	AgeBuckets map[string]int `json:"ageBuckets"`
	Oldest     []oldIssue     `json:"oldest"`
	Stale      struct {
		Days         int    `json:"days"`
		Open         int    `json:"open"`
		Over         int    `json:"over"`
		OldestNumber int    `json:"oldestNumber"`
		OldestRepo   string `json:"oldestRepo"`
		OldestAge    string `json:"oldestAge"`
	} `json:"stale"`
	Agent    int            `json:"agent"`
	Human    int            `json:"human"`
	Internal int            `json:"internal"`
	External int            `json:"external"`
	ByDesk   map[string]int `json:"byDesk"`
	Unread   []string       `json:"couldNotCheck,omitempty"`
}

func ratio(part, whole int) string {
	if whole == 0 {
		return "n/a"
	}
	return fmt.Sprintf("%.2f", float64(part)/float64(whole))
}

func (v *View) issueReport(all []issueRecord, who issueAuthors, days int) (rep issueReport) {
	if days <= 0 {
		days = 7
	}
	rep = issueReport{Note: issueBanner, Generated: v.now.Format(time.RFC3339), Total: len(all),
		ByLabel: map[string]int{}, AgeBuckets: map[string]int{}, ByDesk: map[string]int{}}
	rep.ByType.Other, rep.Stale.Days = map[string]int{}, days
	for _, b := range ageBuckets {
		rep.AgeBuckets[b] = 0
	}
	var took []time.Duration
	for i := range all {
		r := &all[i]
		for _, l := range r.labels {
			rep.ByLabel[l]++
		}
		rep.ByDesk[r.desk()]++
		agent := who.agent(r.author)
		if agent {
			rep.Agent++
		} else {
			rep.Human++
		}
		if agent || who.team[lower(r.author)] {
			rep.Internal++
		} else {
			rep.External++
		}
		switch {
		case slices.ContainsFunc(systemLabels, r.labelled):
			rep.ByType.States++
		case r.labelled("bug"):
			rep.ByType.Defects++
			rep.Defects.Total++
			if r.critical() {
				rep.Defects.Critical++
			} else {
				rep.Defects.Normal++
			}
		case len(r.labels) == 0:
			rep.ByType.Other["unlabeled"]++
		default:
			for _, l := range r.labels {
				rep.ByType.Other[l]++
			}
		}
		if !r.closed {
			rep.Open++
			v.openIssue(&rep, r)
			continue
		}
		rep.Closed++
		if !r.ended.IsZero() && !r.opened.IsZero() && !r.ended.Before(r.opened) {
			took = append(took, r.ended.Sub(r.opened))
		}
	}
	rep.CloseRate, rep.Stale.Open = ratio(rep.Closed, rep.Total), rep.Open
	t := &rep.TimeToClose
	t.N, t.Median, t.P90 = len(took), "n/a", "n/a"
	if slices.Sort(took); len(took) > 0 {
		t.Median, t.P90 = shortDur(took[len(took)/2]), shortDur(took[int(float64(len(took))*0.9)])
	}
	v.oldestIssues(&rep, all)
	return rep
}

func (v *View) openIssue(rep *issueReport, r *issueRecord) {
	if r.opened.IsZero() {
		return
	}
	days := max(v.now.Sub(r.opened), 0).Hours() / 24
	bucket := ">7d"
	switch {
	case days < 1:
		bucket = "<1d"
	case days < 3:
		bucket = "1-3d"
	case days < 7:
		bucket = "3-7d"
	}
	rep.AgeBuckets[bucket]++
	if int(days) > rep.Stale.Days {
		rep.Stale.Over++
	}
}

func (v *View) oldestIssues(rep *issueReport, all []issueRecord) {
	open := slices.DeleteFunc(slices.Clone(all), func(r issueRecord) bool { return r.closed || r.opened.IsZero() })
	age := func(r issueRecord) time.Duration { return max(v.now.Sub(r.opened), 0) }
	slices.SortStableFunc(open, func(a, b issueRecord) int { return cmp.Compare(age(b), age(a)) })
	for _, r := range open[:min(len(open), 5)] {
		rep.Oldest = append(rep.Oldest, oldIssue{r.number, r.repo, int(age(r).Hours() / 24), shortDur(age(r)), r.title})
	}
	if len(open) > 0 {
		rep.Stale.OldestNumber, rep.Stale.OldestRepo, rep.Stale.OldestAge = open[0].number, open[0].repo, shortDur(age(open[0]))
	}
}

func (p *page) counts(indent string, m map[string]int) {
	for _, k := range slices.Sorted(maps.Keys(m)) {
		p.line("%s%s: %d", indent, k, m[k])
	}
}

func (rep *issueReport) text(p *page) {
	p.line("Issue metrics — %s", strings.Join(rep.Repos, ", "))
	p.para("%s", issueBanner)
	p.line("Standard")
	p.line("  open: %d   closed: %d   total: %d   close-rate: %s", rep.Open, rep.Closed, rep.Total, rep.CloseRate)
	p.line("  time-to-close: median %s   p90 %s   (n=%d closed)", rep.TimeToClose.Median, rep.TimeToClose.P90, rep.TimeToClose.N)
	p.line("\nBy type & severity")
	p.line("  process-states (verify-gate/live-verify/needs-decision, NOT bugs): %d", rep.ByType.States)
	p.line("  defects (bug): %d   of which critical/high: %d   normal: %d", rep.Defects.Total, rep.Defects.Critical, rep.Defects.Normal)
	if len(rep.ByType.Other) > 0 {
		p.line("  other:")
		p.counts("    ", rep.ByType.Other)
	}
	p.line("\nBy label")
	if len(rep.ByLabel) == 0 {
		p.line("  (none)")
	}
	p.counts("  ", rep.ByLabel)
	p.line("\nAge / sitting-time (open)")
	for _, b := range ageBuckets {
		p.line("  %-5s %d", b, rep.AgeBuckets[b])
	}
	if len(rep.Oldest) > 0 {
		p.line("  oldest:")
	}
	for _, o := range rep.Oldest {
		p.line("    #%d (%s) %s — %s", o.Number, o.Repo, o.Age, o.Title)
	}
	oldest := ""
	if rep.Stale.Over > 0 {
		oldest = fmt.Sprintf(", oldest #%d at %s", rep.Stale.OldestNumber, rep.Stale.OldestAge)
	}
	p.line("  stale-issue alarm: %d open, %d over %dd%s", rep.Stale.Open, rep.Stale.Over, rep.Stale.Days, oldest)
	p.line("\nInternal vs external / agent vs human")
	p.line("  agent: %d   human: %d", rep.Agent, rep.Human)
	p.line("  internal: %d   external: %d", rep.Internal, rep.External)
	p.line("\nBy raising desk (raised-by:<desk>; unattributed until mm/29)")
	if len(rep.ByDesk) == 0 {
		p.line("  (no issues)")
	}
	p.counts("  ", rep.ByDesk)
	p.unread("COULD-NOT-CHECK (per-repo gh failure — these repos are not in the counts above):", rep.Unread)
}

func (p *page) unread(title string, what []string) {
	if len(what) > 0 {
		p.line("\n%s\n  %s", title, strings.Join(what, "\n  "))
	}
}

// IssueQuery is what --issues was asked for.
type IssueQuery struct {
	Heal, JSON, Series bool
	Team               string
}

type issueWeek struct {
	Period string `json:"period"`
	Opened int    `json:"opened"`
	Closed int    `json:"closed"`
}

// weeks lists the Monday of each week between two times.
func weeks(from, to time.Time) (out []time.Time) {
	for w, end := periodStart(from, false), periodStart(to, false); !w.After(end); w = w.AddDate(0, 0, 7) {
		out = append(out, w)
	}
	return out
}

// Issues reports on the issues of the scanned repositories, as a sum or week by week.
func (v *View) Issues(q IssueQuery) int {
	all, repos, unread := v.issueRecords()
	if q.Heal {
		return v.selfImprovement(q, all, repos, unread)
	}
	p := &page{}
	if !q.Series {
		rep := v.issueReport(all, v.issueAuthors(q.Team), v.StaleIssueDays)
		rep.Repos, rep.Unread = repos, unread
		if q.JSON {
			return emitIndented(rep)
		}
		rep.text(p)
		fmt.Print(p.String())
		return 0
	}
	var points []issueWeek
	if len(all) > 0 {
		first, at := v.now, map[string]*issueWeek{}
		for _, r := range all {
			if !r.opened.IsZero() && r.opened.Before(first) {
				first = r.opened
			}
		}
		span := weeks(first, v.now)
		points = make([]issueWeek, len(span))
		for i, w := range span {
			points[i].Period = day(w)
			at[points[i].Period] = &points[i]
		}
		for _, r := range all {
			if w := at[day(periodStart(r.opened, false))]; w != nil {
				w.Opened++
			}
			if w := at[day(periodStart(r.ended, false))]; w != nil {
				w.Closed++
			}
		}
	}
	if q.JSON {
		return emitIndented(struct {
			Note   string      `json:"note"`
			Points []issueWeek `json:"points"`
		}{issueBanner, points})
	}
	p.para("Issue metrics — weekly time series\n%s", issueBanner)
	if len(points) == 0 {
		p.line("no issues found")
	} else {
		p.line("  %-12s %8s %8s", "week", "opened", "closed")
	}
	for _, w := range points {
		p.line("  %-12s %8d %8d", w.Period, w.Opened, w.Closed)
	}
	fmt.Print(p.String())
	return 0
}

const touchQuery = `query($owner:String!,$name:String!,$number:Int!){` +
	`repository(owner:$owner,name:$name){issue(number:$number){` +
	`comments(first:100){pageInfo{hasNextPage} nodes{author{login __typename}}} ` +
	`timelineItems(first:100,itemTypes:[REOPENED_EVENT,CLOSED_EVENT]){nodes{__typename ` +
	`...on ReopenedEvent{actor{login __typename}} ...on ClosedEvent{actor{login __typename}}}} ` +
	`closedByPullRequestsReferences(first:10,includeClosedPrs:true){nodes{merged author{login __typename}}}` +
	`}}}`

// touches is who had a hand in one closed issue.
type touches struct {
	commented, reopened, closed []string
	fixer                       string
	fixed                       bool
}

func readTouches(repo string, number int) (t touches, err error) {
	owner, name, ok := strings.Cut(repo, "/")
	if !ok || owner == "" || name == "" {
		return t, fmt.Errorf("bad repo %q", repo)
	}
	out, err := gh("api", "graphql", "-f", "query="+touchQuery, "-f", "owner="+owner, "-f", "name="+name,
		"-F", "number="+strconv.Itoa(number)).Output()
	if err != nil {
		detail := ""
		if exit := (*exec.ExitError)(nil); errors.As(err, &exit) {
			detail = strings.TrimSpace(string(exit.Stderr))
		}
		return t, fmt.Errorf("gh api graphql self-improvement detail %s#%d: %v %s", repo, number, err, detail)
	}
	type person struct {
		Login string `json:"login"`
		Type  string `json:"__typename"`
	}
	type node struct {
		Type   string  `json:"__typename"`
		Merged bool    `json:"merged"`
		Author *person `json:"author"`
		Actor  *person `json:"actor"`
	}
	type nodes struct {
		PageInfo struct {
			More bool `json:"hasNextPage"`
		} `json:"pageInfo"`
		Nodes []node `json:"nodes"`
	}
	var answer struct {
		Data struct {
			Repository struct {
				Issue *struct {
					Comments nodes `json:"comments"`
					Timeline nodes `json:"timelineItems"`
					Fixes    nodes `json:"closedByPullRequestsReferences"`
				} `json:"issue"`
			} `json:"repository"`
		} `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(out, &answer); err != nil {
		return t, fmt.Errorf("parsing self-improvement detail response: %w", err)
	}
	if len(answer.Errors) > 0 {
		return t, fmt.Errorf("self-improvement detail GraphQL error: %s", answer.Errors[0].Message)
	}
	is := answer.Data.Repository.Issue
	if is == nil {
		return t, errors.New("self-improvement detail query returned no issue")
	}
	if is.Comments.PageInfo.More {
		return t, errors.New("self-improvement detail: >100 comments — could-not-check rather than a truncated read")
	}
	add := func(to *[]string, by *person) {
		if by != nil && by.Type == "Bot" {
			*to = append(*to, by.Login+"[bot]")
		} else if by != nil {
			*to = append(*to, by.Login)
		}
	}
	for _, n := range is.Comments.Nodes {
		add(&t.commented, n.Author)
	}
	for _, n := range is.Timeline.Nodes {
		switch n.Type {
		case "ReopenedEvent":
			add(&t.reopened, n.Actor)
		case "ClosedEvent":
			add(&t.closed, n.Actor)
		}
	}
	var fixers []string
	for _, n := range is.Fixes.Nodes {
		if n.Merged {
			add(&fixers, n.Author)
		}
	}
	if len(fixers) > 0 {
		t.fixer, t.fixed = fixers[0], true
	}
	return t, nil
}

type touchCounts struct {
	Raised    int `json:"raised"`
	Commented int `json:"steeredByComment"`
	Decided   int `json:"decided"`
	Reopened  int `json:"reopened"`
	Fixed     int `json:"fixedByHuman"`
}

// judge is whether an issue went from raised to fixed with no human's hand, or which hands there were.
func (w issueAuthors) judge(r *issueRecord, t touches) (healed bool, by touchCounts) {
	human := func(logins []string) bool {
		return slices.ContainsFunc(logins, func(l string) bool { return !w.agent(l) })
	}
	if !w.agent(r.author) {
		by.Raised = 1
	}
	if human(t.commented) {
		if r.labelled(decisionLabel) {
			by.Decided = 1
		} else {
			by.Commented = 1
		}
	}
	if human(t.reopened) || !t.fixed && human(t.closed) {
		by.Reopened = 1
	}
	if t.fixed && !w.agent(t.fixer) {
		by.Fixed = 1
	}
	return by == touchCounts{} && t.fixed, by
}

type healWeek struct {
	Period string `json:"period"`
	Healed int    `json:"selfHealed"`
	Human  int    `json:"humanTouched"`
	Rate   string `json:"selfImprovementRate"`
}

type healReport struct {
	Note         string      `json:"note"`
	Generated    string      `json:"generated"`
	Repos        []string    `json:"repos"`
	Resolved     int         `json:"resolved"`
	Healed       int         `json:"selfHealed"`
	Human        int         `json:"humanTouched"`
	Rate         string      `json:"selfImprovementRate"`
	Unclassified int         `json:"unclassified"`
	By           touchCounts `json:"humanTouchedByType"`
	Unread       []string    `json:"couldNotCheck,omitempty"`
}

func (v *View) selfImprovement(q IssueQuery, all []issueRecord, repos, unread []string) int {
	who := v.issueAuthors(q.Team)
	rep := healReport{Note: healBanner, Generated: v.now.Format(time.RFC3339), Repos: repos}
	perWeek := map[string]*healWeek{}
	var first, last time.Time
	for i := range all {
		r := &all[i]
		if !r.closed {
			continue
		}
		var t touches
		err := errors.New("no resolvable owner/repo for the detail fetch")
		if r.owner != "" {
			t, err = readTouches(r.owner, r.number)
		}
		if err != nil {
			unread = append(unread, fmt.Sprintf("#%d (%s): %v", r.number, r.repo, err))
			continue
		}
		rep.Resolved++
		healed, by := who.judge(r, t)
		rep.By.Raised += by.Raised
		rep.By.Commented += by.Commented
		rep.By.Decided += by.Decided
		rep.By.Reopened += by.Reopened
		rep.By.Fixed += by.Fixed
		if !healed && by == (touchCounts{}) {
			rep.Unclassified++
			continue
		}
		w := &healWeek{}
		if at := day(periodStart(r.ended, false)); !r.ended.IsZero() {
			if perWeek[at] == nil {
				perWeek[at] = w
			}
			w = perWeek[at]
			if first.IsZero() || r.ended.Before(first) {
				first = r.ended
			}
			if r.ended.After(last) {
				last = r.ended
			}
		}
		if healed {
			rep.Healed++
			w.Healed++
		} else {
			rep.Human++
			w.Human++
		}
	}
	rep.Rate, rep.Unread = ratio(rep.Healed, rep.Healed+rep.Human), unread
	if q.Series {
		return healSeries(q, perWeek, first, last, unread)
	}
	if q.JSON {
		return emitIndented(rep)
	}
	p := &page{}
	p.line("Self-improvement metric — %s", strings.Join(rep.Repos, ", "))
	p.para("%s", healBanner)
	p.para("Resolved (closed) issues examined: %d", rep.Resolved)
	p.line("self-healed (agent-raised + agent-fixed + no human touch): %d", rep.Healed)
	p.line("human-touched (human diagnosis/direction/decision/fix at any point): %d", rep.Human)
	p.line("self_improvement_rate: %s   (self-healed / (self-healed + human-touched))", rep.Rate)
	if rep.Unclassified > 0 {
		p.line("unclassified (neither bucket — e.g. closed with no linked fixing PR and no human signal): %d", rep.Unclassified)
	}
	p.line("\nHuman-touched by type (an issue may land in more than one bucket)")
	p.line("  raised: %d\n  steered-by-comment: %d\n  decided (needs-decision answered): %d", rep.By.Raised, rep.By.Commented, rep.By.Decided)
	p.line("  reopened / manual-close: %d\n  fixed-by-human: %d", rep.By.Reopened, rep.By.Fixed)
	p.unread("COULD-NOT-CHECK (per-issue gh failure — these issues are excluded from the counts above):", unread)
	fmt.Print(p.String())
	return 0
}

func healSeries(q IssueQuery, perWeek map[string]*healWeek, first, last time.Time, unread []string) int {
	var points []healWeek
	if !first.IsZero() {
		for _, at := range weeks(first, last) {
			w := healWeek{}
			if got := perWeek[day(at)]; got != nil {
				w = *got
			}
			w.Period, w.Rate = day(at), ratio(w.Healed, w.Healed+w.Human)
			points = append(points, w)
		}
	}
	if q.JSON {
		return emitIndented(struct {
			Note   string     `json:"note"`
			Points []healWeek `json:"points"`
			Unread []string   `json:"couldNotCheck,omitempty"`
		}{healBanner, points, unread})
	}
	p := &page{}
	p.para("Self-improvement metric — weekly time series\n%s", healBanner)
	if len(points) == 0 {
		p.line("no resolved issues found")
	} else {
		p.line("  %-12s %10s %12s %6s", "week", "self-healed", "human-touched", "rate")
	}
	for _, w := range points {
		p.line("  %-12s %10d %12d %6s", w.Period, w.Healed, w.Human, w.Rate)
	}
	p.unread(fmt.Sprintf("COULD-NOT-CHECK (%d per-issue gh failure(s) — these issues are excluded from every bucket above):", len(unread)), unread)
	fmt.Print(p.String())
	return 0
}
