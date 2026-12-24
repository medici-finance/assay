package board

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
)

// Stream is one docs/streams directory.
type Stream struct {
	Name, Dir, Repo, Status, Spec, Priority, Track, External string
	Issues                                                   []int
	Tiering                                                  *string
	MaxConcurrent                                            *int
	Serves, Theme, Owner, Board                              string
	Traced, Archived                                         bool
	Mission                                                  *Mission
	plan                                                     *milestonePlan // nil unless the README asks for one
	missionFaults                                            []string
	Briefs                                                   []Brief
	Placeholders                                             []*Placeholder
	LastTouch                                                time.Time
}

// Brief is one row of a stream's table, joined with what its file declares.
type Brief struct {
	Num, Title, RawCell                 string
	Wave                                int
	Effort, Status, Verified, Reviewed  string
	StaleRef                            string // the unresolved finding that covers it
	Depends, Unblocks                   []string
	Schema                              string
	Gates, Feathers                     []GraphEdge
	Handoffs                            []Handoff
	Value, Blocked, ExecTier, Gate      string
	BlockedBy, HomedIn, DeliverableRepo string
	IssueRefs, TrackedIn                []string
	Measures                            *string
	Evidence                            string
	Delivery                            []DeliveryClaim
	MergedInSibling, PhantomHeld        string
	PhantomFlip                         int
	RecordOwed                          *recordOwed
	WithdrawnDate, WithdrawnReason      string
	SupersededBy                        []string
	IntakeOpen                          string
}

type DeliveryClaim struct{ In, Covers, Note string }

type Finding struct {
	ID                string   `yaml:"id"`
	Date              string   `yaml:"date"`
	Title             string   `yaml:"title"`
	Affects           []string `yaml:"affects"`
	Ack               string   `yaml:"ack,omitempty"`
	Resolved          bool     `yaml:"resolved"`
	ParkedUntil       string   `yaml:"parked-until,omitempty"`
	ParkedBy          string   `yaml:"parked-by,omitempty"`
	ParkedReason      string   `yaml:"parked-reason,omitempty"`
	Class             string   `yaml:"class,omitempty"`
	Control           string   `yaml:"control,omitempty"`
	Effectiveness     string   `yaml:"effectiveness,omitempty"`
	EffectivenessDate string   `yaml:"effectiveness-date,omitempty"`
	EffectivenessBy   string   `yaml:"effectiveness-by,omitempty"`
	Body              string   `yaml:"-"`
}

const (
	statusWithdrawn = "withdrawn"
	perStreamCap    = 4
	placeholderV1   = "placeholder-v1"
)

func isWithdrawn(status string) bool { return status == statusWithdrawn }

func (s *Stream) row(num string) *Brief {
	for i := range s.Briefs {
		if s.Briefs[i].Num == num {
			return &s.Briefs[i]
		}
	}
	return nil
}

func settled(status string) bool { return status == "verified" || status == "done" }

func (v *View) load() error {
	defer clocked("discover")()
	dir := v.path("docs/streams")
	entries, err := v.readDir(dir)
	if err != nil {
		return fmt.Errorf("reading %s: %w", dir, err)
	}
	for _, e := range entries {
		if !e.IsDir() || briefdoc.ReservedRegisterNames[e.Name()] {
			continue
		}
		readme := filepath.Join(dir, e.Name(), "README.md")
		if _, err := os.Stat(readme); os.IsNotExist(err) {
			return fmt.Errorf("stream directory %s has no README.md", e.Name())
		}
		s, err := v.parseStream(readme)
		if err != nil {
			if raw, rerr := v.read(readme); rerr == nil && briefdoc.RegisterDeclaration.Match(raw) {
				continue
			}
			return err
		}
		v.streams = append(v.streams, s)
	}
	byName := func(a, b *Stream) int { return strings.Compare(a.Name, b.Name) }
	slices.SortFunc(v.streams, byName)
	v.attachMilestones()
	v.findings, err = v.loadFindings()
	return err
}

// loadArchive reads docs/archive leniently: it only makes references into finished streams resolvable.
func (v *View) loadArchive() error {
	defer clocked("discover")()
	v.universe = append([]*Stream{}, v.streams...)
	dir := v.path("docs/archive")
	entries, err := v.readDir(dir)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("reading %s: %w", dir, err)
	}
	for _, e := range entries {
		readme := filepath.Join(dir, e.Name(), "README.md")
		if !e.IsDir() || briefdoc.ReservedRegisterNames[e.Name()] || !exists(readme) {
			continue
		}
		if s, err := v.parseStream(readme); err == nil {
			s.Archived = true
			v.archived = append(v.archived, s)
		}
	}
	slices.SortFunc(v.archived, func(a, b *Stream) int { return strings.Compare(a.Name, b.Name) })
	for _, a := range v.archived {
		if !slices.ContainsFunc(v.streams, func(s *Stream) bool { return s.Name == a.Name }) {
			v.universe = append(v.universe, a)
		}
	}
	return nil
}

// streamFront is the frontmatter of a stream's README.
type streamFront struct {
	Stream        string    `yaml:"stream"`
	Status        string    `yaml:"status"`
	Priority      string    `yaml:"priority"`
	Track         string    `yaml:"track"`
	Issues        []int     `yaml:"issues"`
	External      string    `yaml:"external"`
	Tiering       *string   `yaml:"tiering"`
	MaxConcurrent *int      `yaml:"max-concurrent"`
	Serves        string    `yaml:"serves"`
	Theme         string    `yaml:"theme"`
	Owner         string    `yaml:"owner"`
	Repo          string    `yaml:"repo"`
	Board         string    `yaml:"board"`
	Traced        *bool     `yaml:"traced"`
	Spec          string    `yaml:"spec"`
	Mission       yaml.Node `yaml:"mission"`
}

// boardRows reads a README as it stood at some commit; not ok when it was no stream then.
func boardRows(raw string) (stream string, rows []Brief, ok bool) {
	front, body, err := briefdoc.Split(raw)
	var fm streamFront
	if err != nil || yaml.Unmarshal([]byte(front), &fm) != nil {
		return "", nil, false
	}
	rows, err = parseBriefTable(body)
	return fm.Stream, rows, err == nil
}

func (v *View) parseStream(path string) (*Stream, error) {
	defer clocked("parse")()
	raw, err := v.read(path)
	if err != nil {
		return nil, err
	}
	front, body, err := briefdoc.Split(string(raw))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	var fm streamFront
	if err := yaml.Unmarshal([]byte(front), &fm); err != nil {
		return nil, fmt.Errorf("%s: frontmatter: %w", path, err)
	}
	briefs, err := parseBriefTable(body)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	s := &Stream{Name: fm.Stream, Dir: filepath.Dir(path), Status: fm.Status, Priority: fm.Priority, Track: fm.Track,
		Issues: fm.Issues, External: fm.External, Tiering: fm.Tiering, MaxConcurrent: fm.MaxConcurrent, Serves: fm.Serves,
		Theme: strings.TrimSpace(fm.Theme), Owner: fm.Owner, Repo: strings.TrimSpace(fm.Repo), Board: strings.TrimSpace(fm.Board),
		Traced: fm.Traced != nil && *fm.Traced, Spec: strings.TrimSpace(fm.Spec), Briefs: briefs}
	s.Mission, s.missionFaults = parseMission(&fm.Mission)
	return s, nil
}

// unlinkTitle takes the text of the first complete markdown link in a cell.
func unlinkTitle(cell string) string {
	for i := 0; ; {
		j := strings.Index(cell[i:], "](")
		if j < 0 {
			return cell
		}
		j += i
		open, close := -1, -1
		for k, depth := j-1, 0; k >= 0 && open < 0; k-- {
			switch {
			case cell[k] == ']':
				depth++
			case cell[k] == '[' && depth == 0:
				open = k
			case cell[k] == '[':
				depth--
			}
		}
		for k, depth := j+1, 0; k < len(cell) && close < 0; k++ {
			switch cell[k] {
			case '(':
				depth++
			case ')':
				if depth--; depth == 0 {
					close = k
				}
			}
		}
		if open >= 0 && close >= 0 {
			return cell[open+1 : j]
		}
		i = j + 2
	}
}

// splitRow splits a table row, keeping escaped pipes escaped.
func splitRow(line string) []string {
	cells := strings.Split(strings.ReplaceAll(strings.TrimSpace(line), `\|`, "\x00"), "|")
	for i := range cells {
		cells[i] = strings.ReplaceAll(cells[i], "\x00", `\|`)
	}
	for len(cells) > 0 && cells[0] == "" {
		cells = cells[1:]
	}
	for len(cells) > 0 && cells[len(cells)-1] == "" {
		cells = cells[:len(cells)-1]
	}
	if len(cells) == 0 {
		return []string{""}
	}
	return cells
}

// unmark reads a lone dash as an empty cell.
func unmark(s string) string {
	if s == "—" || s == "-" || s == "–" {
		return ""
	}
	return s
}

func isTableRow(line string) bool { return strings.HasPrefix(strings.TrimSpace(line), "|") }

func parseBriefTable(body string) ([]Brief, error) {
	lines := strings.Split(body, "\n")
	for i, line := range lines {
		if !isTableRow(line) {
			continue
		}
		col := map[string]int{}
		cols := splitRow(line)
		for j, c := range cols {
			col[lower(c)] = j
		}
		has := func(name string) bool { _, ok := col[name]; return ok }
		if !has("brief") || !has("status") {
			continue
		}
		for _, req := range []string{"#", "brief", "wave", "status", "verified", "reviewed"} {
			if !has(req) {
				return nil, fmt.Errorf("briefs table missing required column %q", req)
			}
		}
		var briefs []Brief
		for _, row := range lines[i+2:] {
			if !isTableRow(row) {
				break
			}
			cells := splitRow(row)
			if len(cells) != len(cols) {
				return nil, fmt.Errorf("row has %d cells, header has %d: %q — a briefs-table row must have exactly one cell per column. The usual cause of extra cells is a PR reference written into the Status cell (e.g. `implemented (#80)`) or a stray `||`, which prepends a cell and shifts every column right. The Status cell takes ONLY a bare lifecycle token (todo / in-progress / implemented / verified / done / blocked); the PR association belongs in the PR body or the `Brief:` trailer, never in the cell", len(cells), len(cols), row)
			}
			get := func(name string) string { return strings.TrimSpace(cells[col[name]]) }
			wave, err := strconv.Atoi(get("wave"))
			if err != nil {
				return nil, fmt.Errorf("brief %s: wave %q is not an integer", get("#"), get("wave"))
			}
			b := Brief{Num: get("#"), RawCell: get("brief"), Title: unlinkTitle(get("brief")), Wave: wave,
				Status: strings.ToLower(get("status")), Verified: unmark(get("verified")), Reviewed: unmark(get("reviewed"))}
			if has("effort") {
				b.Effort = get("effort")
			}
			briefs = append(briefs, b)
		}
		return briefs, nil
	}
	return nil, nil
}

// Mission is a stream README's typed statement of what it is for.
type Mission struct {
	Outcome                 string
	Success                 []Criterion
	Commitments, Exclusions []string
}

type Criterion struct {
	Text     string
	Evidence []EvidenceRef
}

func parseMission(n *yaml.Node) (*Mission, []string) {
	if n.Kind == 0 {
		return nil, nil
	}
	if n.Kind != yaml.MappingNode {
		return nil, []string{"mission: must be a mapping with version, outcome and optional success/commitments/exclusions"}
	}
	var faults []string
	bad := func(format string, a ...any) { faults = append(faults, fmt.Sprintf(format, a...)) }
	text := func(where string, n *yaml.Node) string {
		t := strings.TrimSpace(n.Value)
		if n.Kind != yaml.ScalarNode || n.Tag == "!!null" {
			bad("%s: must be text", where)
			return ""
		}
		if t == "" {
			bad("%s: is empty", where)
		}
		return t
	}
	list := func(where string, n *yaml.Node) (out []string) {
		if n.Kind != yaml.SequenceNode {
			bad("%s: must be a list of text", where)
			return nil
		}
		for i, item := range n.Content {
			if t := text(fmt.Sprintf("%s[%d]", where, i), item); t != "" {
				out = append(out, t)
			}
		}
		return out
	}
	each := func(where string, n *yaml.Node, visit func(key string, val *yaml.Node)) {
		seen := map[string]bool{}
		for i := 0; i+1 < len(n.Content); i += 2 {
			key := n.Content[i].Value
			if seen[key] {
				bad("%s: duplicate key %q", where, key)
				continue
			}
			seen[key] = true
			visit(key, n.Content[i+1])
		}
	}
	m := &Mission{}
	version, outcome := false, false
	each("mission", n, func(key string, val *yaml.Node) {
		switch key {
		case "version":
			version = true
			n, err := strconv.Atoi(strings.TrimSpace(val.Value))
			if val.Kind != yaml.ScalarNode || val.ShortTag() != "!!int" || err != nil {
				bad("mission.version: must be the integer %d", 1)
			} else if n != 1 {
				bad("mission.version: unsupported mission version %d (this statusgen reads version %d)", n, 1)
			}
		case "outcome":
			outcome = true
			m.Outcome = text("mission.outcome", val)
		case "success":
			if val.Kind != yaml.SequenceNode {
				bad("mission.success: must be a list of {criterion, evidence}")
				return
			}
			for i, c := range val.Content {
				where := fmt.Sprintf("mission.success[%d]", i)
				if c.Kind != yaml.MappingNode {
					bad("%s: must be a mapping with criterion and optional evidence", where)
					continue
				}
				var item Criterion
				stated := false
				each(where, c, func(key string, val *yaml.Node) {
					switch {
					case key == "criterion":
						stated = true
						item.Text = text(where+".criterion", val)
					case key != "evidence":
						bad("%s: unknown key %q (want criterion, evidence)", where, key)
					case val.Kind != yaml.SequenceNode:
						bad("%s.evidence: must be a list", where)
					default:
						for i, n := range val.Content {
							if ref, err := readEvidenceRef(n); err != nil {
								bad("%s.evidence[%d]%v", where, i, err)
							} else {
								item.Evidence = append(item.Evidence, ref)
							}
						}
					}
				})
				if !stated {
					bad("%s.criterion: is required", where)
				}
				m.Success = append(m.Success, item)
			}
		case "commitments":
			m.Commitments = list("mission.commitments", val)
		case "exclusions":
			m.Exclusions = list("mission.exclusions", val)
		default:
			bad("mission: unknown key %q (want version, outcome, success, commitments, exclusions)", key)
		}
	})
	if !version {
		bad("mission.version: is required (version: %d)", 1)
	}
	if !outcome {
		bad("mission.outcome: is required")
	}
	if len(faults) > 0 {
		return nil, faults
	}
	return m, nil
}

// readRegister reads the *.md entries of a register directory; nil when there is no directory.
func readRegister[T any](v *View, name string, parse func(file, front, body string) (T, error)) ([]T, error) {
	dir := v.path("docs/streams/" + name)
	entries, err := v.readDir(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []T
	for _, f := range entries {
		if f.IsDir() || !strings.HasSuffix(f.Name(), ".md") || f.Name() == "README.md" {
			continue
		}
		raw, err := v.read(filepath.Join(dir, f.Name()))
		if err != nil {
			return nil, fmt.Errorf("reading %s/%s: %w", name, f.Name(), err)
		}
		front, body, err := briefdoc.Split(string(raw))
		if err == nil {
			var e T
			if e, err = parse(f.Name(), front, strings.TrimSpace(body)); err == nil {
				out = append(out, e)
				continue
			}
		}
		return nil, fmt.Errorf("parsing %s/%s: %w", name, f.Name(), err)
	}
	return out, nil
}

func (v *View) loadFindings() ([]Finding, error) {
	out, err := readRegister(v, "findings", func(_, front, body string) (f Finding, err error) {
		err = yaml.Unmarshal([]byte(front), &f)
		f.Body = body
		return f, err
	})
	slices.SortFunc(out, func(a, b Finding) int { return strings.Compare(a.Date+"\x00"+a.ID, b.Date+"\x00"+b.ID) })
	return out, err
}

var (
	streamStatuses = []string{"active", "paused", "parked", "done"}
	briefStatuses  = []string{"todo", "in-progress", "implemented", "verified", "done", "blocked"}
	ackRe          = regexp.MustCompile(`^\d{4}-\d{2}-\d{2} \S`)
)

func in[T comparable](s T, set ...T) bool { return slices.Contains(set, s) }

func streamShape(v *View) (r report) {
	for _, s := range v.checked {
		if base := filepath.Base(s.Dir); s.Name != base {
			r.prob("%s: frontmatter stream %q != directory name %q", s.Dir, s.Name, base)
		}
		if !in(s.Status, streamStatuses...) {
			r.prob("%s: invalid stream status %q", s.Name, s.Status)
		}
		if s.Status == "done" {
			r.prob("%s: done streams must be moved to docs/archive/", s.Name)
		}
		if s.Status == "active" && s.Priority == "" {
			r.prob("%s: an active stream requires a priority", s.Name)
		}
		if !in(s.Priority, "", "P0", "P1", "P2") {
			r.prob("%s: invalid priority %q", s.Name, s.Priority)
		}
		if !in(s.Track, "", "product", "platform", "ecosystem") {
			r.prob("%s: invalid track %q", s.Name, s.Track)
		}
		if s.Tiering != nil && strings.TrimSpace(*s.Tiering) == "" {
			r.prob("%s: tiering present but empty — omit the field or give it a value", s.Name)
		}
		if n := s.MaxConcurrent; n != nil && (*n < 1 || *n > perStreamCap) {
			r.prob("%s: max-concurrent %d out of range — must be 1..%d", s.Name, *n, perStreamCap)
		}
		seen := map[string]bool{}
		for _, b := range s.Briefs {
			if seen[b.Num] {
				r.prob("%s: duplicate brief number %q", s.Name, b.Num)
			}
			seen[b.Num] = true
			if !in(b.Status, briefStatuses...) && !isWithdrawn(b.Status) {
				r.prob("%s/brief-%s: invalid status %q — the Status cell takes ONLY a bare lifecycle token (todo / in-progress / implemented / verified / done, the hold token blocked, or the off-path withdrawn). A decorated value such as `implemented (#80)` is rejected; the PR association belongs in the PR body or the `Brief:` trailer, never in the Status cell", s.Name, b.Num, b.Status)
			}
			if b.Schema == placeholderV1 {
				continue
			}
			if b.Status == "done" && (b.Verified == "" || b.Reviewed == "") {
				r.prob("%s/brief-%s: status done requires Verified and Reviewed entries", s.Name, b.Num)
			}
			if b.Status == "verified" && b.Verified == "" {
				r.prob("%s/brief-%s: status verified requires a Verified entry", s.Name, b.Num)
			}
		}
	}
	for _, f := range v.findings {
		if !f.Resolved && f.Ack != "" && !ackRe.MatchString(f.Ack) {
			r.prob("%s: malformed Ack %q — want `Ack: YYYY-MM-DD <who>`", f.ID, f.Ack)
		}
		for _, a := range f.Affects {
			v.findingTarget(&r, f, a)
		}
	}
	return r.sorted()
}

func byName(streams []*Stream, name string) *Stream {
	// The last of two streams with one name wins, as it did when this was a map.
	for _, s := range slices.Backward(streams) {
		if s.Name == name {
			return s
		}
	}
	return nil
}

func (v *View) findingTarget(r *report, f Finding, target string) {
	name, brief, hasBrief := strings.Cut(target, "/")
	s := byName(v.checked, name)
	if s == nil {
		if !f.Resolved && byName(v.universe, name) == nil {
			r.prob("%s: Affects references unknown stream %q", f.ID, name)
		}
		return
	}
	if !hasBrief || f.Resolved {
		return
	}
	num := strings.TrimPrefix(brief, "brief-")
	if s.row(num) == nil {
		r.prob("%s: Affects references unknown brief %q in stream %s", f.ID, brief, s.Name)
	}
	for _, b := range s.Briefs {
		if b.Num != num || b.Status != "in-progress" && b.Status != "implemented" {
			continue
		}
		if ackRe.MatchString(f.Ack) {
			r.prob("%s/brief-%s: unresolved %s (desk-acked) — demote to todo (re-gate) or resolve the finding", s.Name, num, f.ID)
		} else {
			r.note("%s/brief-%s: unresolved %s awaits desk ack", s.Name, num, f.ID)
		}
	}
}

func (v *View) applyFindings() {
	for _, f := range v.findings {
		for _, a := range f.Affects {
			name, brief, ok := strings.Cut(a, "/")
			if f.Resolved || !ok {
				continue
			}
			for _, s := range v.streams {
				for i := range s.Briefs {
					if s.Name == name && s.Briefs[i].Num == strings.TrimPrefix(brief, "brief-") {
						s.Briefs[i].StaleRef = f.ID
					}
				}
			}
		}
	}
}

func (v *View) changedSet() map[string]bool {
	set := map[string]bool{}
	for _, c := range v.Changed {
		if c = normalizeChanged(c); c != "" {
			set[c] = true
		}
	}
	return set
}

func normalizeChanged(p string) string {
	return strings.TrimPrefix(filepath.ToSlash(strings.TrimSpace(p)), "./")
}

func (s *Stream) readmeRel() string { return "docs/streams/" + s.Name + "/README.md" }

// newlyActive are the active streams whose README this change touches and that were not active at the merge base.
func (v *View) newlyActive() (out []*Stream) {
	set := v.changedSet()
	for _, s := range v.streams {
		if s.Status == "active" && set[s.readmeRel()] && !v.activeAtBase(s.readmeRel()) {
			out = append(out, s)
		}
	}
	return out
}

func (v *View) activeAtBase(rel string) bool {
	base := v.git.mergeBase(remoteMain)
	if base == "" {
		return false
	}
	raw, err := v.git.show(base, rel)
	if err != nil {
		return false
	}
	front, _, err := briefdoc.Split(string(raw))
	for line := range strings.SplitSeq(front, "\n") {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(line), "status:"); ok && err == nil {
			return strings.Trim(strings.TrimSpace(rest), `"'`) == "active"
		}
	}
	return false
}

func streamCap(v *View) (r report) {
	limit, active := v.cfg.StreamCap, 0
	for _, s := range v.streams {
		if s.Status == "active" {
			active++
		}
	}
	switch {
	case limit == 0:
		r.note("[stream-cap] stream-cap: unset — %d active stream(s) in this root; set ASSAY_STREAM_CAP to enforce a per-root cap on active streams (absent, the cap is inert — a default is a policy nobody ruled)", active)
	case active <= limit:
		r.note("[stream-cap] %d/%d active streams (within cap)", active, limit)
	case len(v.Changed) == 0:
		r.note("[stream-cap] %d active streams exceeds the cap of %d — a standing over-cap (a full lint never gates); consolidate or park a stream to bring the fleet back under budget", active, limit)
	default:
		var adds []string
		for _, s := range v.newlyActive() {
			adds = append(adds, s.Name)
		}
		slices.Sort(adds)
		if len(adds) > 0 {
			r.prob("[stream-cap] this change adds an active stream (%s) leaving %d active streams, over the cap of %d — no net new streams past the cap: land the new stream `status: parked`, or park/archive an existing active stream in the same change (ASSAY_STREAM_CAP)", strings.Join(adds, ", "), active, limit)
		} else {
			r.note("[stream-cap] %d active streams exceeds the cap of %d — a standing over-cap this change did not introduce", active, limit)
		}
	}
	return r
}

func streamSource(v *View) (r report) {
	if len(v.Changed) == 0 {
		return r
	}
	for _, s := range v.newlyActive() {
		if s.Spec == "" {
			r.prob("[stream-source] %s: an active stream names no `spec:`. Cite an approved or routed scoping doc, or land the stream `status: parked`", s.Name)
			continue
		}
		h, err := v.lifecycleHeader(v.path(s.Spec))
		if err != nil {
			r.prob("[stream-source] %s: `spec: %s` cannot be read (%v) — an active stream must cite a readable scoping doc in the `approved` or `routed` state", s.Name, s.Spec, err)
			continue
		}
		if !h.approved() {
			got := h.Raw
			if got == "" {
				got = "unclassified"
			}
			r.prob("[stream-source] %s: `spec: %s` is `%s`; an active stream requires an `approved` or `routed` spec (a `parked` stream may cite a `draft`)", s.Name, s.Spec, got)
		}
	}
	return r
}

const sharedServes = "platform"

func servesProduct(scope string) func(*Stream) bool {
	return func(s *Stream) bool { return s.Serves == scope || s.Serves == sharedServes }
}

// deriveScope is the one product every changed path belongs to, or "" for an unscoped run.
func (v *View) deriveScope() string {
	product := ""
	for _, p := range v.Changed {
		rest, under := strings.CutPrefix(filepath.ToSlash(p), "docs/streams/")
		name, _, nested := strings.Cut(rest, "/")
		s := byName(v.streams, name)
		if !under || !nested || s == nil || s.Serves == "" || product != "" && product != s.Serves {
			return ""
		}
		product = s.Serves
	}
	if product == sharedServes {
		return ""
	}
	return product
}

func servesCoverage(v *View) (r report) {
	for _, s := range v.streams {
		if s.Serves == "" {
			r.note("%s", s.Name+": no serves: product tag — cannot be product-scoped; tag it example-app|example-service|assay|platform")
		}
	}
	return r
}

func archiveReady(v *View) (r report) {
	for _, s := range v.checked {
		real, open := 0, false
		for _, b := range s.Briefs {
			if b.Schema != placeholderV1 {
				real++
			}
			open = open || b.Status != "done" && !isWithdrawn(b.Status)
		}
		if real == 0 || open {
			continue
		}
		r.note("stream %s: all %d %s done — archive candidate; the desk confirms and archives (set the stream `status: done` and move docs/streams/%s to docs/archive/), never auto-flipped", s.Name, real, plural(real, "brief"), s.Name)
	}
	return r.sorted()
}

func counted(n int, noun string) string { return fmt.Sprintf("%d %s", n, plural(n, noun)) }

func plural(n int, noun string) string {
	if n == 1 {
		return noun
	}
	return noun + "s"
}

func missionFaults(v *View) (r report) {
	for _, s := range v.streams {
		for _, d := range s.missionFaults {
			r.prob("%s: invalid mission metadata — %s", s.Name, d)
		}
	}
	return r.sorted()
}

var repoSlugRe = regexp.MustCompile(`^[A-Za-z0-9._-]+/[A-Za-z0-9._-]+$`)

// rootRepo is the repository every stream says it lives in; "" when they name none or disagree.
func (v *View) rootRepo() (repo string, r report) {
	names := map[string][]string{}
	for _, s := range v.streams {
		switch {
		case s.Repo == "":
		case !repoSlugRe.MatchString(s.Repo):
			r.prob("%s: invalid repo %q — want <owner>/<name>, the repo this stream lives in", s.Name, s.Repo)
		default:
			repo = s.Repo
			names[repo] = append(names[repo], s.Name)
		}
	}
	if len(names) > 1 {
		repo = ""
		var out []string
		for repo, streams := range names {
			slices.Sort(streams)
			out = append(out, fmt.Sprintf("%s (%s)", repo, strings.Join(streams, ", ")))
		}
		slices.Sort(out)
		r.prob("conflicting repo: declarations under one root — %s; every stream under a root belongs to the same repo", strings.Join(out, " vs "))
	}
	return repo, r.sorted()
}
