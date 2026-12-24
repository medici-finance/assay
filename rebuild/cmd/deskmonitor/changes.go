package main

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/reviewflow"
)

// snapshot is the open changes of one repository: a line each, "number head draft state merge-state".
type snapshot struct {
	source   string // the forge's kind
	rows     []row
	feedback map[string]forge.Feedback // by change number
	cap      int                       // the forge's own page cap, when it cut the list
}

type row struct {
	number int
	line   string
}

func (s snapshot) lines() (out []string) {
	for _, r := range s.rows {
		out = append(out, r.line)
	}
	return out
}

func orNull(s string) string {
	if s == "" {
		return "null"
	}
	return s
}

func changes(args []string) error {
	limit, pace, most := 100, 2, 0
	err := readKnobs(knob{"PR_MONITOR_LIMIT", "LIMIT", &limit}, knob{"ASSAY_MONITOR_PACE_SECONDS", "PACE", &pace},
		knob{"ASSAY_MONITOR_MAX_REPOS_PER_CYCLE", "MAX_REPOS", &most})
	if err != nil {
		return err
	}
	fromReview := len(args) > 0 && args[0] == "--from-review"
	var files []string
	if fromReview {
		if len(args) < 3 || args[1] == "" || args[2] == "" {
			return refuse("--from-review requires observation and feedback files")
		}
		files, args = args[1:3], args[3:]
	}
	repos, err := repositories(args)
	if err != nil {
		return err
	}
	p := &poll{unit: "PR", pace: pace}
	seen := map[string]snapshot{} // what this pass read
	p.fetch = func(repo string) (answer, error) {
		s, err := openChanges(repo)
		if err != nil {
			return answer{}, err
		}
		s.rows = s.rows[:min(len(s.rows), limit)]
		slices.SortStableFunc(s.rows, func(a, b row) int { return a.number - b.number })
		seen[repo] = s
		got := answer{lines: s.lines()}
		if n := len(s.rows); n >= limit {
			got.cut, got.advice = fmt.Sprintf("%d == --limit %d", n, limit), "raise PR_MONITOR_LIMIT and retry"
		} else if s.cap > 0 && s.cap < limit {
			got.cut = fmt.Sprintf("%d == the forge page cap %d (below --limit %d)", n, s.cap, limit)
			got.advice = fmt.Sprintf("lower PR_MONITOR_LIMIT to at most %d", s.cap)
		}
		return got, nil
	}
	if fromReview {
		if most != 0 {
			return refuse("--from-review requires complete scope")
		}
		review, err := readReview(files[0], files[1], repos)
		if err != nil {
			fmt.Printf("MONITOR-DEGRADED: qualified feedback unavailable: %s\n", diagnostic(err))
			return errDegraded
		}
		p.pace = 0
		p.fetch = func(repo string) (answer, error) {
			seen[repo] = review[strings.ToLower(repo)]
			return answer{lines: seen[repo].lines()}, nil
		}
	}
	if p.state, err = openBaselines("PR_MONITOR_STATE_DIR", "assay-pr-monitor"); err != nil {
		return err
	}
	p.seeded = func(repo string, _ []string) error { return checkpoint(p.state, repo, seen[repo], nil) }
	p.tell = func(repo string, prev, now []string) error {
		if err := checkpoint(p.state, repo, seen[repo], prev); err != nil {
			return err
		}
		events(repo, prev, now)
		return nil
	}

	covers := "all"
	cursor := filepath.Join(string(p.state), ".cursor")
	first, part := 0, repos
	if most > 0 {
		covers = strconv.Itoa(most)
		first = readCursor(cursor, len(repos))
		part = repos[first:min(first+most, len(repos))]
	}
	if err := p.run(part); err != nil {
		return err
	}
	if most > 0 {
		next := first + len(part)
		if p.stopped >= 0 {
			next = first + p.stopped
		}
		if err := os.WriteFile(cursor, []byte(strconv.Itoa(next%len(repos))+"\n"), 0o644); err != nil {
			return refuse("cannot write cursor file '%s': %v", cursor, err)
		}
	}
	return p.result(fmt.Sprintf("%d repos (pace %ds, cap %s)", p.armed, pace, covers))
}

// readCursor is where the last capped pass ended, or the start when the file does not say.
func readCursor(path string, repos int) int {
	raw, err := os.ReadFile(path)
	line, _, _ := strings.Cut(string(raw), "\n")
	n, bad := strconv.Atoi(line)
	if err != nil || bad != nil || strings.Trim(line, "0123456789") != "" || n >= repos {
		return 0
	}
	return n
}

func openChanges(repo string) (s snapshot, err error) {
	f, err := reader(repo, nil)
	if err != nil {
		return s, err
	}
	queue, err := f.ReviewQueueSnapshot(forge.RepoOf(repo))
	if err != nil {
		return s, err
	}
	res, err := forge.KindFor(forge.RepoOf(repo))
	if err != nil {
		return s, err
	}
	s = snapshot{source: string(res.Kind), feedback: map[string]forge.Feedback{}}
	if queue.TruncatedAtCap {
		s.cap = queue.Cap
	}
	reviewer := kit.RoleAppLoginOrEmpty("reviewer")
	for _, c := range queue.Changes {
		s.add(c.Number, orNull(c.HeadSHA), c.Draft, orNull(c.State), c.MergeStateStatus, c.Feedback(reviewer))
	}
	return s, nil
}

func (s *snapshot) add(number int, head string, draft bool, state, merge string, fb forge.Feedback) {
	ready := "ready"
	if draft {
		ready = "draft"
	}
	s.feedback[strconv.Itoa(number)] = fb
	s.rows = append(s.rows, row{number, fmt.Sprintf("%d %s %s %s %s", number, head, ready, state, merge)})
}

// fields reads a line, with empty fields where it is short.
func fields(line string) (f [5]string) {
	copy(f[:], strings.Fields(line))
	return f
}

func events(repo string, prev, now []string) {
	say := func(num, kind, from, to string) {
		fmt.Printf("PR-EVENT: %s#%s %s %s -> %s\n", repo, num, kind, from, to)
	}
	base, gone := map[string][5]string{}, []string(nil)
	for _, l := range prev {
		f := fields(l)
		if _, again := base[f[0]]; !again {
			gone = append(gone, f[0])
		}
		base[f[0]] = f
	}
	open := map[string]bool{}
	for _, l := range now {
		f := fields(l)
		open[f[0]] = true
		old, known := base[f[0]]
		if !known {
			say(f[0], "opened", "-", f[1])
			continue
		}
		for i, kind := range []string{"pushed", "draft-flip", "state", "merge-state"} {
			if old[i+1] != f[i+1] {
				say(f[0], kind, old[i+1], f[i+1])
			}
		}
	}
	slices.SortStableFunc(gone, func(a, b string) int {
		x, notA := strconv.Atoi(a)
		y, notB := strconv.Atoi(b)
		if notA == nil && notB == nil {
			return x - y
		}
		return strings.Compare(a, b)
	})
	for _, num := range gone {
		if !open[num] {
			say(num, "closed", base[num][1], "-")
		}
	}
}

// readReview takes one finished collection of the review queue in place of asking the forge.
func readReview(observation, feedback string, repos []string) (map[string]snapshot, error) {
	raw, err := os.ReadFile(observation)
	if err != nil {
		return nil, err
	}
	o, err := reviewflow.DecodeObservation(raw)
	if err != nil {
		return nil, err
	}
	if raw, err = os.ReadFile(feedback); err != nil {
		return nil, err
	}
	var batch forge.FeedbackBatch
	if err := json.Unmarshal(raw, &batch); err != nil {
		return nil, kit.OldNames(err, "FeedbackBatch", "MonitorBatch", "forge.Feedback", "deskkit.MonitorFeedback")
	}
	in, now := o.Inputs, time.Now().UTC()
	if err := o.Check(reviewflow.ObservationPolicy{Now: now, Oldest: now.Add(-5 * time.Minute), Policy: in.Policy}); err != nil {
		return nil, err
	}
	if batch.Rows == nil || batch.Policy != in.Policy || batch.Generation != in.Collection.Start.Format(time.RFC3339Nano) {
		return nil, fmt.Errorf("inapplicable feedback generation")
	}
	out := map[string]snapshot{}
	for _, r := range in.Admitted {
		if r.Provider != "github" || r.Host != "github.com" {
			return nil, fmt.Errorf("unsupported observation source")
		}
		out[r.Repository] = snapshot{source: r.Provider, feedback: map[string]forge.Feedback{}}
	}
	if len(repos) != len(out) {
		return nil, fmt.Errorf("incomplete feedback scope")
	}
	seen := map[string]bool{}
	for _, repo := range repos {
		key := strings.ToLower(repo)
		if _, ok := out[key]; !ok || seen[key] {
			return nil, fmt.Errorf("missing or duplicate feedback repository")
		}
		seen[key] = true
	}
	for _, c := range in.Changes {
		id := c.Identity
		s, ok := out[id.Repository.Repository]
		key := forge.FeedbackKey(id.Repository.String(), id.Number, id.Head)
		fb, found := batch.Rows[key]
		if !ok || !found || !validToken(fb.Reviews) || !validToken(fb.Checks) {
			return nil, fmt.Errorf("missing feedback for observed change")
		}
		delete(batch.Rows, key)
		s.add(id.Number, id.Head, c.Facts.Change.IsDraft, "OPEN", c.Facts.Change.MergeStateStatus, fb)
		out[id.Repository.Repository] = s
	}
	if len(batch.Rows) != 0 {
		return nil, fmt.Errorf("feedback includes unobserved changes")
	}
	for _, s := range out {
		slices.SortStableFunc(s.rows, func(a, b row) int { return a.number - b.number })
	}
	return out, nil
}

func validToken(v string) bool {
	_, err := hex.DecodeString(v)
	return v == "" || len(v) == 64 && err == nil
}

// checkpoint compares the feedback tokens of each open head with those of the last pass and keeps the new ones.
// primary is the baseline that this pass replaces.
func checkpoint(state baselines, repo string, s snapshot, primary []string) error {
	if s.source == "" {
		return nil
	}
	side := baselines(filepath.Join(string(state), "feedback-v1"))
	if err := advance(side, repo, s, primary); err != nil {
		return refuse("monitor feedback checkpoint '%s': %s; restore or remove that file to reseed %s", side.path(repo), diagnostic(err), repo)
	}
	return nil
}

func advance(side baselines, repo string, s snapshot, primary []string) error {
	lines, err := side.read(repo)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	old, heads := map[string][]string{}, map[string]string{}
	for i, l := range lines {
		f := strings.Fields(l)
		if len(f) != 5 || f[3] != "-" && !validToken(f[3]) || f[4] != "-" && !validToken(f[4]) {
			return fmt.Errorf("invalid baseline entry %d", i+1)
		}
		old[f[0]] = f
	}
	for _, l := range primary {
		f := fields(l)
		heads[f[0]] = f[1]
	}
	var next, said []string
	for _, r := range s.rows {
		f := fields(r.line)
		num, head := f[0], f[1]
		if head == "null" || head == "" {
			continue
		}
		now := []string{s.feedback[num].Reviews, s.feedback[num].Checks}
		prev := old[num]
		same := prev != nil && prev[1] == s.source && prev[2] == head && heads[num] == head
		for i, kind := range []string{"review", "checks"} {
			if now[i] == "" {
				now[i] = "-"
			}
			if !same {
				continue
			}
			known := prev[i+3]
			if now[i] == "-" {
				now[i] = known
			} else if known != "-" && known != now[i] {
				said = append(said, fmt.Sprintf("PR-EVENT: %s#%s %s %s -> %s", repo, num, kind, known, now[i]))
			}
		}
		if now[0] != "-" || now[1] != "-" {
			next = append(next, strings.Join([]string{num, s.source, head, now[0], now[1]}, " "))
		}
	}
	slices.Sort(next)
	if slices.Equal(lines, next) {
		return nil
	}
	if err := os.MkdirAll(string(side), 0o700); err != nil {
		return err
	}
	if err := side.write(repo, next); err != nil {
		return err
	}
	for _, l := range said {
		fmt.Println(l)
	}
	return nil
}
