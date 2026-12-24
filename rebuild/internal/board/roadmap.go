package board

import (
	"embed"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"text/template"
	"time"
)

// The roadmap: a page over all streams and one per stream, for today or for the week or month that just closed.

//go:embed pages
var pageFiles embed.FS

var (
	htmlEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;")
	pages       = template.Must(template.New("").Funcs(template.FuncMap{
		"esc": htmlEscaper.Replace,
		"seg": func(s string) string { return htmlEscaper.Replace(strings.ReplaceAll(url.PathEscape(s), ":", "%3A")) },
	}).ParseFS(pageFiles, "pages/*.html"))

	briefStages = []string{"todo", "in-progress", "implemented", "verified", "done", "blocked"}
	goalNames   = []goalTag{{"example-app", "Example App", "#3366FF"}, {"example-service", "Example Service", "#8B5CF6"}, {"assay", "Assay", "#10B981"},
		{"platform", "Platform", "#6366F1"}, {untagged, "Untagged", "#64748B"}}
	healthRules = []healthRule{
		{"P0-finding", "red", "P0 stream with an unresolved finding affecting it"},
		{"Stalled-critical", "red", "Brief on the critical path stalled in-stage > 7 days"},
		{"Awaiting-backlog", "amber", ">= 2 briefs implemented-unverified > 3 days"},
		{"Nextup-stale", "amber", "Next-up entry from this stream unpicked > 3 days"},
		{"Green", "green", "No issues detected — green is the default fallback"},
	}
)

type healthRule struct{ Name, Color, Legend string }

type goalTag struct{ key, Label, Color string }

// goalOf is a stream's goal; one nobody knows counts as untagged.
func goalOf(serves string) int {
	if i := slices.IndexFunc(goalNames, func(g goalTag) bool { return g.key == serves }); i >= 0 {
		return i
	}
	return len(goalNames) - 1
}

type servesTag struct{ Serves, Color string }

type stageCount struct {
	Name string
	N    int
}

func stagesOf(count map[string]int) (out []stageCount) {
	for _, st := range briefStages {
		if count[st] > 0 {
			out = append(out, stageCount{st, count[st]})
		}
	}
	return out
}

// roadStream is one stream on both pages.
type roadStream struct {
	Stream               *Stream
	Page, Owner          string
	Tag                  servesTag
	Color, Reason        string
	Stages               []stageCount
	Deltas               []string
	NextWave             int
	Blocker, BlockerFile string
}

func (r roadStream) Health() string {
	if r.Color == "green" {
		return r.Color
	}
	return r.Reason
}

type goalCount struct {
	Label                  string
	Active, NextUp, Merged int
}

type roadPick struct {
	Stream, File, Title, Score string
	Wave                       int
}

type pageNote struct{ Color, Text string }

type pageHead struct {
	Title, Now, SHA, Root string // Root is the way from the page to docs/streams
	Rules                 []healthRule
}

type roadPage struct {
	pageHead
	brand
	Cadence    *cadence
	Stages     []stageCount
	Total      int
	Rows       []*roadStream
	Exceptions []*roadStream
	Goals      []goalCount
	Inverted   string
	Ladder     ladder
	Notes      []pageNote
	Picks      []roadPick
}

type road struct {
	v        *View
	now      time.Time
	head     pageHead
	events   []roadEvent
	moved    map[string]time.Time
	statuses map[string]string
	files    map[string]string // the register file of each finding
}

type roadEvent struct {
	historyEvent
	at          time.Time
	stream, num string
}

// Roadmap writes the pages.
func (v *View) Roadmap(period string) int {
	if err := v.open(true); err != nil {
		return failed(1, err)
	}
	r := &road{v: v, moved: v.lastMoves(), statuses: map[string]string{}, files: v.findingFiles()}
	moves, _ := v.statusMoves()
	for _, e := range moves {
		if t, err := time.Parse(time.RFC3339, e.TS); err == nil {
			stream, num, ok := strings.Cut(e.Brief, "/")
			if !ok {
				stream = ""
			}
			r.events = append(r.events, roadEvent{e, t, stream, num})
			if t.After(r.now) {
				r.now = t
			}
		}
	}
	if r.now.IsZero() {
		r.now = v.now
	}
	r.now = r.now.UTC()
	index := roadPage{brand: neutral}
	dir := v.path("docs/reports/roadmap")
	r.head = pageHead{Title: "Portfolio Roadmap", Now: v.now.UTC().Format("2006-01-02 15:04"), SHA: v.git.line("rev-parse", "HEAD"), Root: "../../streams/", Rules: healthRules}
	if period != "" {
		c, err := r.cadence(period)
		if err != nil {
			return failed(1, err)
		}
		index.Cadence, index.brand, r.now, r.head.Root = c, c.brand, c.end, "../../../streams/"
		dir = v.path("docs/reports/" + period + "/" + c.Label)
	}
	if org, _, ok := strings.Cut(v.cfg.HomeRepo, "/"); ok && org != "" {
		r.head.Title = org + " — " + r.head.Title
	}
	r.head.SHA = r.head.SHA[:min(7, len(r.head.SHA))]
	for _, s := range v.streams {
		for _, b := range s.Briefs {
			r.statuses[s.Name+"/"+b.Num] = b.Status
		}
	}
	index.pageHead = r.head
	r.fill(&index)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return failed(1, err)
	}
	write := func(name, page string, data any) error {
		var out strings.Builder
		if err := pages.ExecuteTemplate(&out, page, data); err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dir, name), []byte(out.String()), 0o644)
	}
	if err := write("index.html", "index.html", index); err != nil {
		return failed(1, err)
	}
	fmt.Println("wrote", filepath.Join(dir, "index.html"))
	groups := map[string]doraGroup{}
	for _, g := range v.doraReport(window{r.now.AddDate(0, 0, -28), r.now}, "stream").Groups {
		groups[g.Key] = g
	}
	for _, row := range index.Rows {
		if err := write(row.Page, "stream.html", r.streamPage(row, groups[row.Stream.Name])); err != nil {
			return failed(1, err)
		}
	}
	fmt.Printf("wrote %d stream pages to %s\n", len(index.Rows), dir)
	return 0
}

func (r *road) fill(index *roadPage) {
	v, all := r.v, map[string]int{}
	for _, s := range v.streams {
		row := &roadStream{Stream: s, Page: s.Name + ".html", Owner: orDash(s.Owner), Tag: servesTag{s.Serves, goalNames[goalOf(s.Serves)].Color},
			Stages: stagesOf(countStages(s)), Deltas: r.deltas(s.Name), NextWave: nextWave(s)}
		if s.Serves == "" {
			row.Tag.Serves = untagged
		}
		row.Color, row.Reason = r.health(s)
		row.Blocker, row.BlockerFile = r.blocker(s)
		index.Rows = append(index.Rows, row)
		for st, n := range countStages(s) {
			all[st] += n
			if !isWithdrawn(st) {
				index.Total += n
			}
		}
	}
	index.Stages = stagesOf(all)
	slices.SortFunc(index.Rows, func(a, b *roadStream) int { return strings.Compare(roadOrder(a.Stream), roadOrder(b.Stream)) })
	for _, row := range index.Rows {
		if row.Color != "green" {
			index.Exceptions = append(index.Exceptions, row)
		}
	}
	mergedInSiblings(v)
	v.applyHolds(true)
	next := v.nextUpWith(claims{})
	index.Goals, index.Inverted = r.goals(next)
	now := v.now.UTC()
	index.Ladder = v.climb(v.measured(window{now.AddDate(0, 0, -28), now}))
	note := func(color, format string, a ...any) {
		index.Notes = append(index.Notes, pageNote{color, fmt.Sprintf(format, a...)})
	}
	plain := strings.NewReplacer("> ", "", "**", "", "`", "")
	if next.eligible > v.Overflow {
		note("amber", "%d of %d eligible — %d held back (span cap %d)", len(next.picks), next.eligible, next.heldBack(), v.Span)
	}
	if why := v.drives().reason; why != "" {
		note("amber", "%s", plain.Replace(fmt.Sprintf("> **DRIVE NOT APPLIED.** %s. The board generated normally with **zero** drive boost — a malformed, expired, or over-concurrent drive manifest is fail-neutral by design and can never freeze the board (see `--lint` WARN lines).", why)))
	}
	if next.boosted() {
		note("blue", "%s", plain.Replace(v.driveBanner()))
	}
	for _, n := range next.coverage {
		note("amber", "DRIVE COVERAGE — %s", n)
	}
	for _, k := range next.picks {
		p := roadPick{k.s.Name, r.fileOf(k.s, k.b.Num), k.b.Title, fmt.Sprintf("score %d", k.score), k.b.Wave}
		if p.File == "" {
			p.File = "brief-" + k.b.Num + ".md"
		}
		if k.boost > 0 {
			p.Score = fmt.Sprintf("score %d + %d (drive:%s)", k.score, k.boost, k.drive)
		}
		index.Picks = append(index.Picks, p)
	}
}

func roadOrder(s *Stream) string {
	urgency := 2
	switch s.Priority {
	case "P0":
		urgency = 0
	case "P1":
		urgency = 1
	}
	return fmt.Sprintf("%d-%d-%s", goalOf(s.Serves), urgency, s.Name)
}

func countStages(s *Stream) map[string]int {
	out := map[string]int{}
	for _, b := range s.Briefs {
		out[b.Status]++
	}
	return out
}

func nextWave(s *Stream) (next int) {
	for _, b := range s.Briefs {
		if !settled(b.Status) && !isWithdrawn(b.Status) && (next == 0 || b.Wave < next) {
			next = b.Wave
		}
	}
	return next
}

// idle is how many days a brief has stood where it is.
func (r *road) idle(s *Stream, b *Brief) int {
	at, ok := r.moved[s.Name+"/"+b.Num]
	if !ok {
		at = s.LastTouch
	}
	return max(int(r.now.Sub(at).Hours()/24), 0)
}

// blocking is the first unresolved finding on something whose name starts with the stream's: a longer name of another stream matches too.
func (r *road) blocking(s *Stream) (Finding, bool) {
	for _, f := range r.v.findings {
		if !f.Resolved && slices.ContainsFunc(f.Affects, func(a string) bool { return strings.HasPrefix(a, s.Name) }) {
			return f, true
		}
	}
	return Finding{}, false
}

func (r *road) ready(b *Brief) bool {
	return in(b.Status, "in-progress", "todo") && b.Schema == "brief-v1" && len(b.Depends) > 0 && len(r.waits(b)) == 0
}

func (r *road) waits(b *Brief) (on []string) {
	for _, d := range b.Depends {
		if !settled(r.statuses[d]) {
			on = append(on, d)
		}
	}
	return on
}

func (r *road) health(s *Stream) (color, reason string) {
	if f, ok := r.blocking(s); ok && s.Priority == "P0" {
		return "red", fmt.Sprintf("red: P0 stream, unresolved finding %s — %s", f.ID, f.Title)
	}
	last := 0
	for _, st := range r.v.streams {
		for i := range st.Briefs {
			if r.ready(&st.Briefs[i]) {
				last = max(last, st.Briefs[i].Wave)
			}
		}
	}
	waiting, oldest := 0, 0
	for i := range s.Briefs {
		b := &s.Briefs[i]
		days := r.idle(s, b)
		if r.ready(b) && b.Wave == last && days > 7 {
			return "red", fmt.Sprintf("red: %s stalled %dd in %s on critical path", s.Name+"/"+b.Num, days, b.Status)
		}
		if in(b.Status, "implemented", "verified") && days > 3 {
			waiting++
		}
		if b.Status == "todo" {
			oldest = max(oldest, days)
		}
	}
	switch {
	case waiting >= 2:
		return "amber", fmt.Sprintf("amber: %d briefs awaiting verification >3d", waiting)
	case oldest > 3:
		return "amber", fmt.Sprintf("amber: Next-up entry unpicked %dd", oldest)
	}
	return "green", ""
}

func (r *road) blocker(s *Stream) (text, file string) {
	if f, ok := r.blocking(s); ok {
		return fmt.Sprintf("⚠ %s — %s", f.ID, f.Title), r.files[f.ID]
	}
	for _, b := range s.Briefs {
		if b.Status == "blocked" {
			return fmt.Sprintf("Blocked: %s — %s", b.Num, b.Title), ""
		}
	}
	return "—", ""
}

func (v *View) findingFiles() map[string]string {
	out := map[string]string{}
	entries, _ := v.readDir(v.path("docs/streams/findings"))
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
			continue
		}
		if raw, err := v.read(v.path("docs/streams/findings/" + e.Name())); err == nil {
			if f, err := readFinding(raw); err == nil && f.ID != "" {
				out[f.ID] = e.Name()
			}
		}
	}
	return out
}

func (r *road) deltas(stream string) (out []string) {
	count := map[string]int{}
	for _, e := range r.events {
		if e.stream != stream || !e.at.After(r.now.Add(-24*time.Hour)) {
			continue
		}
		switch {
		case e.From == "":
			count["new"]++
		case settled(e.To):
			count["done"]++
		case in(e.To, "in-progress", "implemented"):
			count[e.To]++
		}
	}
	for kind, n := range count {
		switch {
		case kind == "new":
			out = append(out, "NEW")
		case kind == "done":
			out = append(out, fmt.Sprintf("+%d done", n))
		case n == 1:
			out = append(out, "1→"+kind)
		default:
			out = append(out, fmt.Sprintf("%d %s", n, kind))
		}
	}
	slices.Sort(out)
	return out
}

func (r *road) goals(next *nextUp) (out []goalCount, inverted string) {
	for _, g := range goalNames {
		out = append(out, goalCount{Label: g.Label})
	}
	serves := map[string]int{}
	latest := time.Time{}
	for _, s := range slices.Backward(r.v.streams) {
		g := goalOf(s.Serves)
		serves[s.Name] = g
		out[g].Active += countStages(s)["in-progress"]
	}
	for _, p := range next.picks {
		out[goalOf(p.s.Serves)].NextUp++
	}
	for _, e := range r.events {
		if e.at.After(latest) {
			latest = e.at
		}
	}
	total := 0
	for _, e := range r.events {
		if _, _, ok := strings.Cut(e.Brief, "/"); ok && settled(e.To) && e.at.After(latest.Add(-24*time.Hour)) {
			g, known := serves[e.stream]
			if !known {
				g = len(goalNames) - 1
			}
			out[g].Merged++
			total++
		}
	}
	if total == 0 || share(out[0].Merged, total) >= 30 {
		return out, ""
	}
	most := slices.MaxFunc(out, func(a, b goalCount) int { return a.Merged - b.Merged })
	return out, fmt.Sprintf("merges today: %.0f%% %s, %.0f%% %s — inverted vs stated priorities",
		share(most.Merged, total), most.Label, share(out[0].Merged, total), out[0].Label)
}

// fileOf is the first file in the stream's directory named for a brief or issue number.
func (r *road) fileOf(s *Stream, num string) string {
	return once(r.v, "brief files "+s.Dir, func() map[string]string {
		out := map[string]string{}
		entries, _ := r.v.readDir(s.Dir)
		for _, e := range entries {
			_, rest, ok := strings.Cut(e.Name(), "-")
			if e.IsDir() || !ok || !strings.HasSuffix(e.Name(), ".md") || !strings.HasPrefix(e.Name(), "brief-") && !strings.HasPrefix(e.Name(), "issue-") {
				continue
			}
			n, _, more := strings.Cut(rest, "-")
			if !more {
				n = strings.TrimSuffix(rest, ".md")
			}
			if _, taken := out[n]; !taken {
				out[n] = e.Name()
			}
		}
		return out
	})[num]
}

type brand struct {
	Wordmark string `json:"wordmark"`
	Bg       string `json:"bg"`
	Surface  string `json:"surface"`
	Accent   string `json:"accent"`
}

var (
	neutral = brand{Bg: "#1a1a2e", Surface: "#16213e", Accent: "#3366FF"}
	colorRe = regexp.MustCompile(`(?i)^#([0-9a-f]{3,4}|[0-9a-f]{6}|[0-9a-f]{8})$`)
)

func (v *View) brand() (b brand) {
	raw, err := os.ReadFile(v.path("docs/brand/brand.json"))
	if err != nil || json.Unmarshal(raw, &b) != nil {
		return neutral
	}
	for _, c := range [][2]*string{{&b.Bg, &neutral.Bg}, {&b.Surface, &neutral.Surface}, {&b.Accent, &neutral.Accent}} {
		if !colorRe.MatchString(*c[0]) {
			*c[0] = *c[1]
		}
	}
	return b
}

type effortShare struct {
	Label, Tier string
	Active      int
}

// cadence is a closed week or month.
type cadence struct {
	brand
	Cadence, Label, From, To string
	start, end               time.Time
	Churn                    int
	Effort                   []effortShare
	Outweighed               string
	Themes                   []string
}

func (r *road) cadence(period string) (*cadence, error) {
	now := r.v.now.UTC()
	c := &cadence{brand: r.v.brand(), Cadence: period}
	switch period {
	case "weekly":
		c.end = time.Date(now.Year(), now.Month(), now.Day()-(int(now.Weekday())+6)%7, 0, 0, 0, 0, time.UTC)
		c.start = c.end.AddDate(0, 0, -7)
		y, w := c.start.ISOWeek()
		c.Label = fmt.Sprintf("%d-W%02d", y, w)
	case "monthly":
		c.end = time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
		c.start = c.end.AddDate(0, -1, 0)
		c.Label = c.start.Format("2006-01")
		c.effort(r.v)
	default:
		return nil, fmt.Errorf("unknown cadence %q (want weekly|monthly)", period)
	}
	c.From, c.To = c.start.Format(time.DateOnly), c.end.Format(time.DateOnly)
	opened, closed := map[string]bool{}, map[string]bool{}
	for _, e := range r.events {
		if !e.at.Before(c.start) && e.at.Before(c.end) {
			opened[e.Brief] = opened[e.Brief] || e.From == ""
			closed[e.Brief] = closed[e.Brief] || settled(e.To)
		}
	}
	for b := range opened {
		if opened[b] && closed[b] {
			c.Churn++
		}
	}
	for _, s := range r.v.streams {
		if t := strings.TrimSpace(s.Theme); !in(t, "", "default", "highlight", "muted") {
			c.Themes = append(c.Themes, s.Name+": unmapped theme: "+t)
		}
	}
	slices.Sort(c.Themes)
	return c, nil
}

// effort is the work under way for each goal. The first half of the priority order, when there is one, is the revenue tier.
func (c *cadence) effort(v *View) {
	var order, goals []string
	raw, _ := os.ReadFile(v.path("docs/brand/priority-order"))
	for line := range strings.SplitSeq(string(raw), "\n") {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			order = append(order, line)
		}
	}
	active := map[string]int{}
	for _, s := range v.streams {
		addOnce(&goals, s.Serves)
		active[s.Serves] += countStages(s)["in-progress"]
	}
	listed := func(goal string) bool { return slices.Contains(order, goal) }
	known := func(goal string) bool { return slices.Contains(goals, goal) }
	ranked := slices.Concat(slices.DeleteFunc(slices.Clone(order), func(g string) bool { return !known(g) }), slices.DeleteFunc(slices.Clone(goals), listed))
	tiers := map[string]int{}
	for _, g := range ranked {
		tier := ""
		if len(order) > 0 {
			if tier = "supporting"; slices.Contains(order[:(len(order)+1)/2], g) {
				tier = "revenue"
			}
		}
		tiers[tier] += active[g]
		c.Effort = append(c.Effort, effortShare{goalNames[goalOf(g)].Label, tier, active[g]})
	}
	if tiers["supporting"] > tiers["revenue"] {
		c.Outweighed = fmt.Sprintf("supporting-tier work (%d in-progress) outweighed revenue-tier work (%d) this window", tiers["supporting"], tiers["revenue"])
	}
}

type roadBlocker struct{ Issue, Effect, Action, File string }

type roadBrief struct {
	Num, File, Title, Effort, Status, Waits string
	Days                                    int
	Touched                                 bool
}

type roadWave struct {
	Wave    int
	AllDone bool
	Briefs  []roadBrief
}

type changeList struct {
	Kind  string
	Items []string
}

type doraCell struct{ What, Value string }

type streamPage struct {
	pageHead
	*roadStream
	Outcome, Gate string
	Done, Total   int
	Changes       []changeList
	Blockers      []roadBlocker
	Asks          []string
	Waves         []roadWave
	Counted       string
	Dora          []doraCell
}

func (r *road) streamPage(row *roadStream, g doraGroup) streamPage {
	s := row.Stream
	p := streamPage{pageHead: r.head, roadStream: row, Blockers: r.blockers(s), Gate: r.waveGate(s, row.NextWave), Counted: fmt.Sprintf("n=%d", g.N)}
	p.Title = s.Name + " — " + p.Title
	if raw, err := os.ReadFile(filepath.Join(s.Dir, "README.md")); err == nil {
		lines := strings.Split(string(raw), "\n")
		p.Outcome, p.Asks = outcomeLine(lines), asksIn(lines)
	}
	for _, b := range s.Briefs {
		if !isWithdrawn(b.Status) {
			p.Total++
		}
		if settled(b.Status) {
			p.Done++
		}
	}
	touched := r.changes(s, &p)
	for i := range s.Briefs {
		b := &s.Briefs[i]
		at := slices.IndexFunc(p.Waves, func(w roadWave) bool { return w.Wave == b.Wave })
		if at < 0 {
			at, p.Waves = len(p.Waves), append(p.Waves, roadWave{Wave: b.Wave, AllDone: true})
		}
		w, waits := &p.Waves[at], r.waits(b)
		if b.BlockedBy == "env" {
			waits = append(waits, "env")
		}
		w.AllDone = w.AllDone && settled(b.Status)
		w.Briefs = append(w.Briefs, roadBrief{b.Num, r.fileOf(s, b.Num), b.Title, orDash(b.Effort), b.Status, orDash(strings.Join(waits, ", ")), r.idle(s, b), touched[b.Num]})
	}
	slices.SortStableFunc(p.Waves, func(a, b roadWave) int { return a.Wave - b.Wave })
	if g.Metrics == nil {
		return p
	}
	if g.SmallN {
		p.Counted += " · small-n: an anecdote, not a metric"
	}
	p.Dora = []doraCell{{"Lead time (median / p90)", g.Metrics[changeLead].Value}, {"Deploy frequency", g.Metrics[deployRate].Value},
		{"Change-failure rate (proxy)", g.Metrics[changeFailures].Value}}
	return p
}

func affectsStream(f Finding, stream string) bool {
	return slices.ContainsFunc(f.Affects, func(a string) bool { return a == stream || strings.HasPrefix(a, stream+"/") })
}

// changes fills in what the last day brought and returns the briefs that moved.
func (r *road) changes(s *Stream, p *streamPage) map[string]bool {
	since, touched := r.now.Add(-24*time.Hour), map[string]bool{}
	var moves, fresh, opened []string
	for _, e := range r.events {
		if e.stream != s.Name || !strings.Contains(e.Brief, "/") || !e.at.After(since) || e.at.After(r.now) {
			continue
		}
		touched[e.num] = true
		if e.From == "" {
			fresh = append(fresh, e.num)
			continue
		}
		move := fmt.Sprintf("%s: %s → %s", e.num, e.From, e.To)
		if settled(e.To) && e.SHA != "" {
			move += " (" + e.SHA[:min(7, len(e.SHA))] + ")"
		}
		moves = append(moves, move)
	}
	for _, f := range r.v.findings {
		if at, ok := isoDate(f.Date); ok && affectsStream(f, s.Name) && at.After(since.Add(-24*time.Hour)) && !at.After(r.now) {
			opened = append(opened, f.ID+" — "+f.Title)
		}
	}
	for _, c := range []changeList{{"Stage transitions", moves}, {"New briefs", fresh}, {"Findings opened", opened}} {
		if len(c.Items) > 0 {
			p.Changes = append(p.Changes, c)
		}
	}
	return touched
}

func (r *road) blockers(s *Stream) (out []roadBlocker) {
	for i := range s.Briefs {
		b := &s.Briefs[i]
		if settled(b.Status) {
			continue
		}
		for _, d := range r.waits(b) {
			state, known := r.statuses[d]
			if !known {
				state = "not yet started"
			}
			out = append(out, roadBlocker{Issue: b.Num + " depends on " + d, Effect: fmt.Sprintf("%s is %s — brief %s cannot reach verified", d, state, b.Num),
				Action: "advance " + d + " to verified"})
		}
		if b.BlockedBy == "env" {
			out = append(out, roadBlocker{Issue: b.Num + " blocked on environment", Effect: "waiting on infrastructure/environment outside this repo",
				Action: "resolve the env dependency, then unblock"})
		}
	}
	for _, f := range r.v.findings {
		if f.Resolved || !affectsStream(f, s.Name) {
			continue
		}
		scope := "the stream"
		for _, a := range f.Affects {
			if num, ok := strings.CutPrefix(a, s.Name+"/"); ok {
				scope = "brief " + strings.TrimPrefix(num, "brief-")
				break
			}
		}
		out = append(out, roadBlocker{fmt.Sprintf("finding %s affects %s", f.ID, scope), f.Title, "resolve the finding, then re-verify", r.files[f.ID]})
	}
	return out
}

func (r *road) waveGate(s *Stream, wave int) string {
	if wave == 0 {
		return "All waves complete."
	}
	var on []string
	for i := range s.Briefs {
		if b := &s.Briefs[i]; b.Wave == wave && !settled(b.Status) {
			for _, d := range r.waits(b) {
				addOnce(&on, d)
			}
		}
	}
	if len(on) == 0 {
		return fmt.Sprintf("Wave %d is unblocked — no outstanding dependencies; its briefs can proceed now.", wave)
	}
	slices.Sort(on)
	return fmt.Sprintf("Wave %d unlocks when %s reach verified.", wave, strings.Join(on, ", "))
}

// outcomeLine is what the stream is for: what its title says after a dash, else its first line of prose.
func outcomeLine(lines []string) string {
	for _, l := range lines {
		head, ok := strings.CutPrefix(strings.TrimSpace(l), "# ")
		if !ok {
			continue
		}
		for _, dash := range []string{" — ", " - ", "—", " – "} {
			if _, after, ok := strings.Cut(strings.TrimSpace(head), dash); ok {
				return firstSentence(plainText(after))
			}
		}
		break
	}
	front := false
	for i, l := range lines {
		switch l = strings.TrimSpace(l); {
		case i == 0 && l == "---":
			front = true
		case front:
			front = l != "---"
		case l != "" && !strings.HasPrefix(l, "#") && !strings.HasPrefix(l, "**"):
			return firstSentence(plainText(l))
		}
	}
	return ""
}

func firstSentence(s string) string {
	s = strings.TrimSpace(s)
	for i := range len(s) {
		if strings.IndexByte(".!?", s[i]) >= 0 && (i+1 >= len(s) || s[i+1] == ' ') {
			return s[:i+1]
		}
	}
	return s
}

var inlineLinkRe = regexp.MustCompile(`(?s)\[([^\]]*)\]\([^)]*\)`)

func plainText(s string) string {
	return strings.TrimSpace(strings.NewReplacer("*", "", "`", "", "_", "").Replace(inlineLinkRe.ReplaceAllString(s, "$1")))
}

// asksIn are the list items under the README's heading on asks or blockers.
func asksIn(lines []string) (out []string) {
	inside := false
	for _, l := range lines {
		l = strings.TrimSpace(l)
		if strings.HasPrefix(l, "#") {
			if inside {
				break
			}
			low := strings.ToLower(l)
			inside = strings.HasPrefix(low, "## ") && (strings.Contains(low, "asks") || strings.Contains(low, "blockers"))
		} else if inside && (strings.HasPrefix(l, "- ") || strings.HasPrefix(l, "* ")) {
			out = append(out, plainText(l[2:]))
		}
	}
	return out
}
