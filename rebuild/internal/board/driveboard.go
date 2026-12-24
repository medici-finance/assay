package board

import (
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// What an active drive shows: the board's section on it, the same section for its plan file, and the issues it wants kept.

const (
	itemDone     = "done"
	itemFlying   = "in-flight"
	itemReady    = "ready"
	itemBlocked  = "blocked-on(item)"
	itemReview   = "blocked-on(review)"
	itemOperator = "blocked-on(operator-act)"
	itemNoBrief  = "blocked-on(needs-brief)"
	itemTracked  = "tracked"

	awaitsOperator = "WAITING-ON-OPERATOR"
)

func (v *View) driveState(s *Stream, b *Brief, held map[string]bool) string {
	waits := false
	switch {
	case settled(b.Status), isWithdrawn(b.Status):
		return itemDone
	case b.Status == "implemented":
		return itemReview
	case b.Status == "in-progress", b.Status != "blocked" && held[s.Name+"/"+b.Num]:
		return itemFlying
	case b.Status == "blocked":
		waits = true
	case b.Schema == placeholderV1:
		waits = b.Blocked != ""
	case b.Schema != "":
		waits = v.eligibility()[s.Name+"/"+b.Num].held()
	default:
		waits = slices.ContainsFunc(s.Briefs, func(o Brief) bool { return o.Wave < b.Wave && !settled(o.Status) && !isWithdrawn(o.Status) })
	}
	if waits {
		return itemBlocked
	}
	return itemReady
}

// operatorAct is something only an operator can do, numbered as the manifest lists them.
type operatorAct struct {
	n, days         int
	since, unblocks string
}

func (a operatorAct) age() string {
	switch a.days {
	case 0:
		return "today"
	case 1:
		return "1 day"
	}
	return fmt.Sprintf("%d days", a.days)
}

func longestFirst(acts []operatorAct) []operatorAct {
	acts = slices.Clone(acts)
	slices.SortStableFunc(acts, func(a, b operatorAct) int { return b.days - a.days })
	return acts
}

type driveStatus struct {
	*drive
	state, explain string
	refs           map[string][]string // the items in each state
	briefs         []string            // in the order of the manifest
	acts           []operatorAct
}

func (v *View) driveStatuses(held map[string]bool) (out []driveStatus) {
	today := v.now.UTC().Truncate(24 * time.Hour)
	for _, d := range v.drives().active {
		st := driveStatus{drive: d, refs: map[string][]string{}}
		add := func(state, ref string) { st.refs[state] = append(st.refs[state], ref) }
		for _, it := range d.Items {
			name, num, _ := strings.Cut(it.Brief, "/")
			if it.kind == "stream" {
				name, num = it.Stream, ""
			}
			switch it.kind {
			case "stream", "brief":
				for _, s := range v.streams {
					for i := range s.Briefs {
						if b := &s.Briefs[i]; s.Name == name && (num == "" || b.Num == num) {
							add(v.driveState(s, b, held), s.Name+"/"+b.Num)
							st.briefs = append(st.briefs, s.Name+"/"+b.Num)
						}
					}
				}
			case "issue":
				add(itemTracked, it.Issue)
			case "operator-act":
				since := strings.TrimSpace(it.Since)
				if since == "" {
					since = d.Starts
				}
				days := 0
				if at, ok := isoDate(since); ok {
					days = max(int(today.Sub(at).Hours()/24), 0)
				}
				add(itemOperator, "")
				st.acts = append(st.acts, operatorAct{len(st.acts) + 1, days, since, it.Unblocks})
			case "plan-gap":
				add(itemNoBrief, "")
			}
		}
		moving := len(st.refs[itemReady])+len(st.refs[itemFlying])+len(st.refs[itemNoBrief]) > 0
		st.state, st.explain = "ROLLING", "the fleet has dispatchable or in-flight work; no operator action is needed."
		switch {
		case moving:
		case len(st.acts) > 0:
			st.state, st.explain = awaitsOperator, "nothing is dispatchable until an operator performs the act(s) below — you are the bottleneck."
		case len(st.refs[itemReview]) > 0:
			st.state, st.explain = "WAITING-ON-REVIEW", "progress is gated only on review / sign-off; no operator action is needed."
		case len(st.refs[itemBlocked]) > 0:
			st.state, st.explain = "STUCK", "the frontier is blocked with nothing dispatchable and no operator/review path — needs attention."
		}
		out = append(out, st)
	}
	return out
}

// heartbeat is the last commit that wrote the board.
func (v *View) heartbeat() string {
	if c := v.git.lastCommit("STATUS.md"); c != nil {
		return v.git.line("log", "-1", "--format=%h %cI", c.id, "--")
	}
	return "unknown"
}

func (st *driveStatus) operatorSlice(p *page, heartbeat string) {
	p.para("**State:** `%s` — %s", st.state, st.explain)
	p.para("_last regen: %s_", heartbeat)
	if len(st.acts) == 0 {
		return
	}
	p.para("**Waiting on you:**")
	p.table("Act", "Unblocks", "Age", "Issue")
	for _, a := range longestFirst(st.acts) {
		issue := "tracking issue"
		if a.days > 0 {
			issue = fmt.Sprintf("aging issue (act %d)", a.n)
		}
		p.line("| act %d | %s | %s | %s |", a.n, a.unblocks, a.age(), issue)
	}
	p.line("")
}

func (st *driveStatus) progress(p *page) {
	if len(st.briefs) > 0 {
		p.para("**Progress:** %d/%d brief items done.", len(st.refs[itemDone]), len(st.briefs))
	}
}

func (st *driveStatus) section(p *page, heartbeat string) {
	p.section("## Drive: `%s`", st.slug)
	st.operatorSlice(p, heartbeat)
	st.progress(p)
	for _, l := range [][2]string{{"In-flight", itemFlying}, {"Blocked on review", itemReview}, {"Frontier next", itemReady}} {
		p.para("**%s:**", l[0])
		if ids := st.refs[l[1]]; len(ids) > 0 {
			p.para("- %s", strings.Join(ids, "\n- "))
		} else {
			p.para("_none_")
		}
	}
}

func (v *View) driveBoards(p *page, n *nextUp) {
	if len(v.drives().active) == 0 {
		return
	}
	for _, st := range v.driveStatuses(n.claims.held) {
		st.section(p, v.heartbeat())
	}
	p.line("")
}

const (
	regionBegin = "<!-- drive-snapshot:begin "
	regionEnd   = "<!-- drive-snapshot:end -->"
)

var heartbeatRe = regexp.MustCompile(`(?m)^_last regen: .*_[[:space:]]*$`)

// driveRegion is the part of a plan file the tool writes.
func driveRegion(content, slug string) (string, bool) {
	start, end := regionBounds(content, slug)
	return content[max(start, 0):end], start >= 0
}

// regionBounds is where the section on a drive stands in its plan file, or -1.
func regionBounds(content, slug string) (start, end int) {
	at := strings.Index(content, regionBegin+slug+" ")
	if at < 0 {
		return -1, 0
	}
	_, after, _ := strings.Cut(content[at:], "\n")
	start = len(content) - len(after)
	if n := strings.Index(after, regionEnd); n >= 0 {
		return start, start + n
	}
	return -1, 0
}

// sameRegion compares two renders of a section, whenever each was made.
func sameRegion(a, b string) bool {
	plain := func(s string) string { return strings.TrimSpace(heartbeatRe.ReplaceAllString(s, "_last regen: _")) }
	return plain(a) == plain(b)
}

// driveSection is the section on one drive as a plan file holds it, or "" when no such drive is active.
func (v *View) driveSection(slug string, held map[string]bool) string {
	for _, st := range v.driveStatuses(held) {
		if st.slug == slug {
			p := &page{}
			st.section(p, v.heartbeat())
			return strings.Trim(p.String(), "\n") + "\n"
		}
	}
	return ""
}

// DriveSnapshot prints the section on one drive, or with check compares the one in file with it.
func (v *View) DriveSnapshot(slug string, check bool, files []string) int {
	const prefix = "statusgen: --drive-snapshot --check: "
	if check && len(files) == 0 {
		fmt.Fprintln(os.Stderr, prefix[:len(prefix)-2]+" needs a <file> argument (statusgen --drive-snapshot <slug> --check <file>)")
		return 2
	}
	fresh := ""
	if err := v.open(true); err != nil {
		fmt.Fprintln(os.Stderr, "statusgen: --drive-snapshot could not read the board:", err)
	} else {
		held := v.claims().held
		for _, w := range v.drives().warnings {
			fmt.Fprintln(os.Stderr, "NOTICE:", w)
		}
		fresh = v.driveSection(slug, held)
	}
	if !check {
		if fresh == "" {
			fmt.Fprintf(os.Stderr, "statusgen: no active drive %q under %s (nothing to render)\n", slug, v.root)
			return 2
		}
		fmt.Print(fresh)
		return 0
	}
	if fresh == "" {
		fmt.Fprintf(os.Stderr, prefix+"no active drive %q under %s (could-not-check)\n", slug, v.root)
		return 2
	}
	raw, err := os.ReadFile(files[0])
	if err != nil {
		fmt.Fprintf(os.Stderr, prefix+"%v (could-not-check)\n", err)
		return 2
	}
	region, ok := driveRegion(string(raw), slug)
	switch {
	case !ok:
		fmt.Fprintf(os.Stderr, "statusgen: --drive-snapshot --check: %s has no drive-snapshot:begin region for %q (could-not-check)\n", files[0], slug)
		return 2
	case !sameRegion(region, fresh):
		fmt.Fprintf(os.Stderr, "statusgen: --drive-snapshot --check: %s — the drive-snapshot region differs from the fresh render (drift). Re-splice with `statusgen --drive-snapshot %s`.\n", files[0], slug)
		return 1
	}
	return 0
}

type driveIssue struct {
	Slug        string   `json:"slug"`
	Kind        string   `json:"kind"`
	State       string   `json:"state,omitempty"`
	Title       string   `json:"title"`
	Labels      []string `json:"labels"`
	Marker      string   `json:"marker"`
	Body        string   `json:"body"`
	Ping        bool     `json:"ping,omitempty"`
	PingMarker  string   `json:"pingMarker,omitempty"`
	PingComment string   `json:"pingComment,omitempty"`
}

var driveMarkerRe = regexp.MustCompile(`<!-- drive(?:-act|-ping)?: [^>]*? -->`)

const operatorHandle = "@operator"

func (st *driveStatus) marker() string { return "<!-- drive: " + st.slug + " -->" }

func (st *driveStatus) window() string {
	return fmt.Sprintf("`%s` · %s (+%d) · window %s→%s · declared-by %s",
		st.slug, st.Intensity, driveWeights[st.Intensity], st.Starts, st.Expires, st.DeclaredBy)
}

// tracking is the issue that mirrors the drive.
func (st *driveStatus) tracking(filed map[string]bool, heartbeat string) driveIssue {
	p := &page{}
	p.para("%s", st.marker())
	p.para("## Drive `%s` — %s", st.slug, st.state)
	if why := strings.TrimSpace(st.Why); why != "" {
		p.para("> %s", why)
	}
	p.para("%s", st.window())
	st.progress(p)
	st.operatorSlice(p, heartbeat)
	waiting, prefix := st.state == awaitsOperator, "drive: "
	if waiting {
		prefix = "[WAITING ON YOU] drive: "
		if len(st.acts) > 0 {
			p.para("%s — the operator acts above are the only thing standing between the fleet and progress on this drive.\n\n", operatorHandle)
		}
	}
	p.para("## Frontier")
	var counts []string
	for _, state := range []string{itemFlying, itemReady, itemNoBrief, itemReview, itemOperator, itemBlocked, itemTracked, itemDone} {
		if n := len(st.refs[state]); n > 0 {
			counts = append(counts, fmt.Sprintf("%s: %d", state, n))
		}
	}
	if len(counts) == 0 {
		counts = []string{"_no resolvable items_"}
	}
	p.para("%s", strings.Join(counts, " · "))
	p.line("\n---\n_This issue is auto-maintained by statusgen (methodology-metrics drives). " +
		"The boost evaporates and this issue goes quiet the moment the manifest's `state:` is no longer `active`._")
	it := driveIssue{Slug: st.slug, Kind: "tracking", State: st.state, Title: issueTitle(prefix+st.slug, firstLine(st.Why)),
		Labels: []string{"drive-tracking", "drive:" + st.slug}, Marker: st.marker(), Body: p.String()}
	if !waiting {
		return it
	}
	acts, stage := longestFirst(st.acts), 0
	switch oldest := acts[0]; {
	case oldest.days >= 3:
		stage = 2
	case oldest.days >= 1:
		stage = 1
	}
	marker := fmt.Sprintf("<!-- drive-ping: %s %s %d -->", st.slug, st.state, stage)
	if filed[marker] {
		return it
	}
	c := &page{}
	c.para("%s", marker)
	late := ""
	if acts[0].days > 0 {
		late = "; the oldest has waited " + acts[0].age()
	}
	c.para("%s — drive `%s` is **WAITING ON YOU**. %d operator act(s) are the only thing blocking the fleet%s.", operatorHandle, st.slug, len(acts), late)
	c.table("Operator act — unblocks", "Age")
	for _, a := range acts {
		c.line("| %s | %s |", a.unblocks, a.age())
	}
	it.Ping, it.PingMarker, it.PingComment = true, marker, c.String()
	return it
}

func (st *driveStatus) aging(a operatorAct) driveIssue {
	p, marker := &page{}, fmt.Sprintf("<!-- drive-act: %s#%d -->", st.slug, a.n)
	p.para("%s", marker)
	p.para("## Operator act — drive `%s`", st.slug)
	p.para("**Unblocks:** %s", a.unblocks)
	p.para("**Waiting since %s (%s).**", a.since, a.age())
	p.para("%s", st.window())
	p.line("%s", fmt.Sprintf(strings.TrimSuffix("Only an operator can perform this act. Close this issue when it is done — the drive tracking issue (`%s`) mirrors it.\n", "\n"), st.marker()))
	return driveIssue{Slug: st.slug, Kind: "operator-act", Title: issueTitle("drive-act: "+st.slug, a.unblocks),
		Labels: []string{"drive-operator-act", "drive:" + st.slug}, Marker: marker, Body: p.String()}
}

// issueTitle keeps a title within what the forge takes.
func issueTitle(what, title string) string { return capped(what + " — " + title) }

func capped(title string) string {
	const limit = 256
	if utf8.RuneCountInString(title) <= limit {
		return title
	}
	return string([]rune(title)[:limit-1]) + "…"
}

// marked are the issues already filed, by the marker each carries, from a file of issue bodies; no file means none.
func marked(path, what string, re *regexp.Regexp) (map[string]bool, error) {
	set := map[string]bool{}
	if path == "" {
		return set, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return nil, fmt.Errorf("reading %smarkers: %w", what, err)
	}
	for _, m := range re.FindAllString(string(raw), -1) {
		set[m] = true
	}
	return set, nil
}

// DriveIssues prints the issues the active drives want filed or refreshed.
func (v *View) DriveIssues(markers string) int {
	if err := v.open(true); err != nil {
		return failed(1, err)
	}
	held := v.claims().held
	for _, w := range v.drives().warnings {
		fmt.Fprintln(os.Stderr, "NOTICE:", w)
	}
	filed, err := marked(markers, "drive ", driveMarkerRe)
	if err != nil {
		return failed(1, err)
	}
	out := []driveIssue{}
	for _, st := range v.driveStatuses(held) {
		var acts []driveIssue
		for _, a := range st.acts {
			if it := st.aging(a); a.days > 0 && !filed[it.Marker] {
				acts = append(acts, it)
			}
		}
		slices.SortStableFunc(acts, func(a, b driveIssue) int { return strings.Compare(a.Marker, b.Marker) })
		out = append(append(out, acts...), st.tracking(filed, v.heartbeat()))
	}
	return emitIndented(out)
}
