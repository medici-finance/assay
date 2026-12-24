package board

import (
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// noticeFamilies are the rules whose findings on records already closed at the merge base are only counted.
var noticeFamilies = map[string]string{
	"ere-literal-pipe": "A", "grep-zero-count": "A", "pipeline-exit-sunk": "A", "rE2-literal-pipe": "A",
	"unsubstituted-metavar": "A", "gorun-exit": "A", "bre-alternation": "A", "shredded-cell": "A", "moving-ref": "A",
	"gnu-only": "A", "gotest-run-vacuous": "A", "prose-led-command": "A", "cmd-marker-ambiguous": "A",
	"cmd-marker-overrides-command": "A", "cmd-marker-not-honoured": "A", "cmd-marker-vacuous": "A",
	"grep-pipe-zero-count": "A", "verify-row-portability": "A", "exit-in-prose": "A",
	"trivially-green": "B", "no-output-assertion": "B", "table-touches-no-files": "B", "id-dereference": "B",
	"risk-files-crossread": "B", "why-absent": "B", "why-substance-invalid": "B", "exec-tier-why-absent": "B",
	"ordering-gate": "B", "security-review-absent": "B", "consumers-prose": "B", "consumers-missing-list": "B",
	"consumers-no-verify-row": "B", "consumers-unrouted": "B", "consumers-followup-no-target": "B",
	"consumers-followup-one-way": "B", "consumers-out-of-scope-no-reason": "B",
}

// untaggedNotices find the rule of a message that carries no [tag].
var untaggedNotices = [][2]string{
	{"why-absent", " has no why:"},
	{"why-substance-invalid", " fails the substance floor"},
	{"exec-tier-why-absent", "has exec-tier: strong but no exec-tier-why"},
	{"security-review-absent", "records no security-review"},
	{"consumers-prose", "consumers: is a prose paragraph"},
	{"consumers-missing-list", "enumerates no consumers:"},
	{"consumers-no-verify-row", "carries consumers: but no Verify row"},
	{"consumers-unrouted", "names no routing"},
	{"consumers-followup-no-target", "routes to a follow-up but names no"},
	{"consumers-followup-one-way", "the coverage claim is one-way"},
	{"consumers-out-of-scope-no-reason", "is routed out-of-scope with no substantive reason"},
}

var (
	noticeTagRe     = regexp.MustCompile(`\[([A-Za-z0-9-]+)\]`)
	noticeSubjectRe = regexp.MustCompile(`^(?:ordering-gate: )?(?:\[[A-Za-z0-9-]+\] )?(\S+?\.md)(?::\d+)?(?::|\s|$)`)
	noticeBriefRe   = regexp.MustCompile(`^(?:.*/)?([A-Za-z0-9._-]+)/(brief-[0-9]+[A-Za-z0-9._-]*\.md)$`)
	quotedRe        = regexp.MustCompile("\"(?:[^\"\\\\]|\\\\.)*\"|`[^`]*`")
)

func noticeRule(line string) string {
	head := line
	if i := strings.IndexAny(line, "`\""); i >= 0 {
		head = line[:i]
	}
	for _, m := range noticeTagRe.FindAllStringSubmatch(head, -1) {
		if noticeFamilies[m[1]] != "" {
			return m[1]
		}
	}
	if strings.HasPrefix(line, "ordering-gate: ") {
		return "ordering-gate"
	}
	bare := quotedRe.ReplaceAllString(line, " ")
	for _, f := range untaggedNotices {
		if strings.Contains(bare, f[1]) {
			return f[0]
		}
	}
	return ""
}

// standing says which brief files were closed before this change; "" for the status of a file with no row.
type standing struct {
	status map[string]string // stream directory/file name
	old    map[string]bool
	baseOK bool
	closed int
}

func (v *View) standing() *standing {
	base := v.RecordBase
	if base == "" {
		base = v.git.mergeBase(remoteMain)
	}
	closed, ok := v.closedAt(base)
	st := &standing{status: map[string]string{}, old: map[string]bool{}, baseOK: ok}
	var changed map[string]string
	if ok {
		var err error
		if changed, err = v.changedBriefs(base); err != nil {
			st.baseOK = false
		}
	}
	for _, s := range v.streams {
		for _, path := range v.briefPaths(s) {
			num, ok := briefNum(path)
			if !ok {
				continue
			}
			key := filepath.Base(s.Dir) + "/" + filepath.Base(path)
			if row := s.row(num); row != nil {
				st.status[key] = row.Status
			}
			if settled(st.status[key]) {
				st.closed++
				st.old[key] = st.baseOK && closed[s.Name+"/"+num]
			}
		}
	}
	for now, was := range changed {
		a, okA := briefNum(now)
		b, okB := briefNum(was)
		same := now == was || okA && okB && a == b && filepath.Base(filepath.Dir(now)) == filepath.Base(filepath.Dir(was))
		if was == "" || !same {
			delete(st.old, filepath.Base(filepath.Dir(now))+"/"+filepath.Base(now))
		}
	}
	return st
}

// closedAt is the briefs whose row read verified or done at a commit.
func (v *View) closedAt(commit string) (map[string]bool, bool) {
	if !exists(v.path(".git")) || !objectIDRe.MatchString(commit) {
		return nil, false
	}
	return once(v, "closedAt "+commit, func() map[string]bool {
		set := map[string]bool{}
		for _, s := range v.streams {
			raw, err := v.git.show(commit, v.rel(s.Dir)+"/README.md")
			if err != nil {
				continue
			}
			rows, err := parseBriefTable(briefBody(string(raw)))
			for _, b := range rows {
				if err == nil && settled(b.Status) {
					set[s.Name+"/"+b.Num] = true
				}
			}
		}
		return set
	}), true
}

// changedBriefs maps each brief file the working tree changed since base to its old path, "" for a new one.
func (v *View) changedBriefs(base string) (map[string]string, error) {
	out, err := v.git.run("diff", "--name-status", "-M", "-z", "--relative", "--no-color", base, "--", ".")
	if err != nil {
		return nil, fmt.Errorf("git diff --name-status %s: %w", short12(base), err)
	}
	changed := map[string]string{}
	add := func(now, was string) {
		if name := filepath.Base(now); strings.HasPrefix(name, "brief-") && strings.HasSuffix(name, ".md") {
			changed[now] = was
		}
	}
	tok := strings.Split(strings.TrimRight(out, "\x00"), "\x00")
	for i := 0; i+1 < len(tok); i += 2 {
		switch status := tok[i]; status[:min(1, len(status))] {
		case "D":
		case "R", "C":
			if i+2 >= len(tok) {
				return nil, fmt.Errorf("git diff --name-status: truncated record %q", status)
			}
			if status[0] == 'R' {
				add(tok[i+2], tok[i+1])
			} else {
				add(tok[i+2], "")
			}
			i++
		case "A":
			add(tok[i+1], "")
		default:
			add(tok[i+1], tok[i+1])
		}
	}
	out, err = v.git.run("ls-files", "--others", "--exclude-standard", "-z")
	if err != nil {
		return nil, fmt.Errorf("git ls-files --others: %w", err)
	}
	for p := range strings.SplitSeq(out, "\x00") {
		add(p, "")
	}
	return changed, nil
}

type noticeEntry struct {
	Rule          string `json:"rule"`
	Family        string `json:"family,omitempty"`
	Status        string `json:"status"`
	Path          string `json:"path,omitempty"`
	CouldNotCheck bool   `json:"could_not_check,omitempty"`
	Line          string `json:"line"`
}

type noticeLimit struct {
	Scope  string `json:"scope"`
	Reason string `json:"reason"`
}

type ruleCount struct {
	Rule          string `json:"rule"`
	Family        string `json:"family,omitempty"`
	Actionable    int    `json:"actionable"`
	Historical    int    `json:"historical"`
	Records       int    `json:"historical_records"`
	CouldNotCheck int    `json:"could_not_check"`
}

type statusCount struct {
	Status     string `json:"status"`
	Actionable int    `json:"actionable"`
	Historical int    `json:"historical"`
}

type noticeReport struct {
	Schema   string `json:"schema"`
	Verdict  string `json:"verdict"`
	Problems int    `json:"problems"`
	Totals   struct {
		Notices    int `json:"notices"`
		Actionable int `json:"actionable"`
		Historical int `json:"historical"`
	} `json:"totals"`
	ByRule        []ruleCount   `json:"by_rule"`
	ByStatus      []statusCount `json:"by_status"`
	CouldNotCheck []noticeLimit `json:"could_not_check"`
	Actionable    []noticeEntry `json:"actionable"`
	Historical    []noticeEntry `json:"historical"`
}

const oldRecord = "-pre-existing"

func (st *standing) classify(line string) noticeEntry {
	e := noticeEntry{Rule: noticeRule(line), Status: "not-a-record", Line: line,
		CouldNotCheck: strings.Contains(line, "COULD-NOT-CHECK") || strings.Contains(line, "could-not-check")}
	if e.Family = noticeFamilies[e.Rule]; e.Rule == "" {
		e.Rule = "(unclassified)"
	}
	subject := noticeSubjectRe.FindStringSubmatch(line)
	if subject == nil {
		return e
	}
	brief := noticeBriefRe.FindStringSubmatch(filepath.ToSlash(subject[1]))
	if brief == nil {
		return e
	}
	e.Status = "unknown"
	if st == nil {
		return e
	}
	e.Path = brief[1] + "/" + brief[2]
	switch status := st.status[e.Path]; {
	case status == "":
	case !settled(status):
		e.Status = "active"
	case st.old[e.Path]:
		e.Status = status + oldRecord
	case !st.baseOK:
		e.Status = "closed-base-unknown"
	default:
		e.Status = "closed-this-branch"
	}
	return e
}

func buildNotices(notices []string, st *standing) *noticeReport {
	rep := &noticeReport{Schema: "statusgen.lint-notice-report/v1", ByRule: []ruleCount{}, ByStatus: []statusCount{},
		CouldNotCheck: []noticeLimit{}, Actionable: []noticeEntry{}, Historical: []noticeEntry{}}
	rules, statuses, seen := map[string]*ruleCount{}, map[string]*statusCount{}, map[string]bool{}
	for _, n := range notices {
		e := st.classify(n)
		rc, sc := rules[e.Rule], statuses[e.Status]
		if rc == nil {
			rc = &ruleCount{Rule: e.Rule, Family: e.Family}
			rules[e.Rule] = rc
		}
		if sc == nil {
			sc = &statusCount{Status: e.Status}
			statuses[e.Status] = sc
		}
		if e.CouldNotCheck {
			rc.CouldNotCheck++
		}
		// security-review-absent has no agreed closure date yet, so it always stays visible.
		if e.Family != "" && e.Rule != "security-review-absent" && strings.HasSuffix(e.Status, oldRecord) {
			rc.Historical++
			sc.Historical++
			if key := e.Rule + "\x00" + e.Path; !seen[key] {
				seen[key] = true
				rc.Records++
			}
			rep.Historical = append(rep.Historical, e)
		} else {
			rc.Actionable++
			sc.Actionable++
			rep.Actionable = append(rep.Actionable, e)
		}
	}
	byLine := func(a, b noticeEntry) int { return strings.Compare(a.Line, b.Line) }
	slices.SortStableFunc(rep.Actionable, byLine)
	slices.SortStableFunc(rep.Historical, byLine)
	for _, k := range slices.Sorted(maps.Keys(rules)) {
		rep.ByRule = append(rep.ByRule, *rules[k])
	}
	for _, k := range slices.Sorted(maps.Keys(statuses)) {
		rep.ByStatus = append(rep.ByStatus, *statuses[k])
	}
	rep.Totals.Notices, rep.Totals.Actionable, rep.Totals.Historical = len(notices), len(rep.Actionable), len(rep.Historical)
	limit := func(scope, reason string) { rep.CouldNotCheck = append(rep.CouldNotCheck, noticeLimit{scope, reason}) }
	if st == nil {
		limit("record-standing", "no record index was built for this run, so no finding could be placed against a closed record; every finding is reported as actionable")
	} else if !st.baseOK && st.closed > 0 {
		limit("closure-baseline", fmt.Sprintf("the closed-at-base lookup failed, so none of %d closed record(s) is treated as historical: their findings are listed one by one, and a closure made on this branch cannot be told apart from older history in this run", st.closed))
	}
	for _, rc := range rep.ByRule {
		if rc.CouldNotCheck > 0 {
			limit("rule:"+rc.Rule, fmt.Sprintf("%d finding(s) state could-not-check (counted in the totals above, never reported as a clean)", rc.CouldNotCheck))
		}
	}
	return rep
}

func (rep *noticeReport) summaries() (out []string) {
	for _, rc := range rep.ByRule {
		if rc.Historical == 0 {
			continue
		}
		done, unknown := 0, 0
		for _, e := range rep.Historical {
			if e.Rule == rc.Rule && e.Status == "done"+oldRecord {
				done++
			}
			if e.Rule == rc.Rule && e.CouldNotCheck {
				unknown++
			}
		}
		line := fmt.Sprintf("%s %s: %d finding(s) on %d closed record(s) (%s: %d, %s: %d)", "[historical-notices]", rc.Rule,
			rc.Historical, rc.Records, "done"+oldRecord, done, "verified"+oldRecord, rc.Historical-done)
		if unknown > 0 {
			line += fmt.Sprintf("; %d of them could-not-check", unknown)
		}
		out = append(out, line+" — closed records are not rewritten; --all lists each finding")
	}
	return out
}

func (rep *noticeReport) text(w io.Writer, all bool) {
	var lines []string
	for _, e := range rep.Actionable {
		lines = append(lines, e.Line)
	}
	if all {
		for _, e := range rep.Historical {
			lines = append(lines, e.Line)
		}
	} else {
		lines = append(lines, rep.summaries()...)
	}
	slices.Sort(lines)
	for _, l := range lines {
		fmt.Fprintln(w, "NOTICE:", l)
	}
	fmt.Fprintf(w, "statusgen: notices: %d actionable, %d historical (%d total); historical = findings on records already closed at the merge-base — counted, never hidden\n", rep.Totals.Actionable, rep.Totals.Historical, rep.Totals.Notices)
	for _, c := range rep.CouldNotCheck {
		if !strings.HasPrefix(c.Scope, "rule:") {
			fmt.Fprintf(w, "NOTICE: %s %s: %s\n", "[notice-report-could-not-check]", c.Scope, c.Reason)
		}
	}
}

// verdictJSON prints the --lint --json report; rep is nil when the run stopped before its notices.
func (rep *noticeReport) verdictJSON(w io.Writer, problems int) {
	if rep == nil {
		rep = buildNotices(nil, nil)
		rep.CouldNotCheck = append(rep.CouldNotCheck, noticeLimit{"notice-report", "the run ended before it produced its notices; the counts above are empty because nothing was checked, not because nothing was found"})
	}
	rep.Problems, rep.Verdict = problems, "PASS"
	if problems > 0 {
		rep.Verdict = "FAIL"
	}
	b, err := json.MarshalIndent(rep, "", "  ")
	if err != nil {
		fmt.Fprintln(os.Stderr, "statusgen: notice report could not be encoded:", err)
		return
	}
	fmt.Fprintln(w, string(b))
}
