package intake

import (
	"fmt"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/deskcore/issueflow"
	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// Ask is one scan. Repos holds what was read of each repository asked about.
type Ask struct {
	Repos      map[string]*tree.Forge
	Unattended bool // the transcribe lane, which runs with nobody watching
	Shared     bool // the root is a repository's main checkout, where a scan must not write
	DryRun     bool
	SignOff    *SignOff // of the lane
	Publish    *Publish
}

// Want lists issues whose comments, edits and label log must be read before they can be decided.
// The caller reads them into Repos and asks again; until then they are held.
type Want map[string][]int

const flood = 25

const rulings = "docs/streams/issue-flow/rulings.md"

// scan is one run on its way to a plan.
type scan struct {
	Ask
	t     *tree.Tree
	c     *tree.Config
	p     *tree.Plan
	name  string // of the command, in every line
	want  Want
	now   []string // lines about what is planned
	after []string // lines once it is written
	new   int
}

// Scan plans what the board has to change so that it shows the open issues.
func Scan(t *tree.Tree, a Ask) (tree.Plan, Want) {
	p := tree.Plan{Files: tree.Files{}}
	s := &scan{Ask: a, t: t, c: t.Config, p: &p, name: "scan-issues", want: Want{}}
	if a.Unattended {
		s.name = "transcribe-scan"
	}
	switch {
	case !configured(s.c):
		return p.Fail(Refused, "statusgen --%s REFUSED: the trust roster is not configured, so nobody is trusted and nothing can be admitted: set ASSAY_BLESS_LOGIN, ASSAY_TRUSTED_LOGINS and ASSAY_TRUSTED_BOT_SLUGS.", s.name), nil
	case a.Shared:
		return p.Fail(Refused, "statusgen --%s REFUSED: the root is the repository's main checkout, which others share: run it in a linked worktree (git worktree add).", s.name), nil
	}
	repos := trustList(s.c.Opts["ASSAY_SCAN_REPOS"])
	if a.Unattended {
		raw, err := t.Read(rulings)
		if err != nil {
			raw = nil
		}
		on, why := Armed(s.c, "R-7", SignOffURL(string(raw), "R-7"), a.SignOff)
		if !on {
			p.Say("transcribe-scan: INERT — %s", why)
			return p, nil
		}
		p.Say("transcribe-scan: %s", why)
		if repos = nil; s.c.HomeRepo != "" {
			repos = []string{s.c.HomeRepo}
		}
	}

	var missed []string
	for _, h := range onFile(t) {
		if h.Blocked != "" && !h.archived && (!a.Unattended || h.repo == s.c.HomeRepo) {
			s.unblock(h)
		}
	}
	for _, repo := range repos {
		f := a.Repos[repo]
		why := "it was not read"
		if f != nil {
			why = f.Unread("issues")
		}
		if why != "" {
			missed = append(missed, repo+" ("+why+")")
			continue
		}
		s.repo(repo, f)
	}
	if a.Unattended && s.new > flood {
		p.Files = nil
		p.Exit = Flood
		p.Say("transcribe-scan: FLOOD — %d new placeholders are more than %d in one run: nothing was written.", s.new, flood)
		return p, nil
	}
	if !a.Unattended {
		line := fmt.Sprintf("scan-issues: read %d of %d configured repos", len(repos)-len(missed), len(repos))
		if missed == nil {
			p.Say("%s (0 skipped)", line)
		} else {
			p.Say("%s — COULD-NOT-CHECK: %d skipped: %s", line, len(missed), strings.Join(missed, "; "))
		}
	} else if missed != nil {
		return p.Fail(Failed, "statusgen --transcribe-scan: the issues of %s could not be read.", strings.Join(missed, "; ")), nil
	}
	if missed != nil {
		p.Exit = Refused
	}
	if s.new > 0 && t.Paths[readme] == tree.Absent {
		p.Files[readme] = []byte(readmeText)
		s.after = append(s.after, "created "+readme)
		if slices.ContainsFunc(slices.Concat(t.Streams, t.Archived), func(s *tree.Stream) bool { return s.Native }) {
			keep := dir + "/records/" + tree.Keep
			p.Files[readme], p.Files[keep] = []byte(nativeReadme()), []byte{} // nil would delete it
			s.after = append(s.after, "created "+keep)
		}
	}
	if a.DryRun || a.Unattended {
		p.Lines = append(p.Lines, s.now...)
	}
	if !a.DryRun {
		for _, l := range s.after {
			if a.Unattended {
				l = "transcribe-scan: " + l
			}
			p.Say("%s", l)
		}
	}
	if len(s.now) == 0 && missed == nil {
		p.Say("%s: no changes — nothing to create or retire", s.name)
	}
	if a.Publish != nil && p.Exit != Failed {
		s.publish()
	}
	for r := range s.want {
		slices.Sort(s.want[r])
		s.want[r] = slices.Compact(s.want[r])
	}
	return p, s.want
}

func trustList(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return strings.ContainsRune(",; \t\r\n", r) })
}

func (s *scan) notice(format string, a ...any) {
	if m := fmt.Sprintf(format, a...); s.Unattended {
		s.p.Say("transcribe-scan: NOTICE — %s", m)
	} else {
		s.p.Warn("NOTICE: scan-issues: %s", m)
	}
}

// skip says why an issue stays off the board.
func (s *scan) skip(r ref, clause, why string) {
	if s.Unattended {
		s.p.Say("transcribe-scan: SKIP %s — %s: %s", r, clause, why)
	} else {
		s.notice("%s left as it is — %s: %s", r, clause, why)
	}
}

// history is the issue with its comments, edits and label log, or nil and why it has none.
func (s *scan) history(r ref) (*tree.Issue, string) {
	f := s.Repos[r.repo]
	if f == nil {
		return nil, "could-not-check: its repository was not read"
	}
	if i := f.Issues[r.n]; i != nil && i.History {
		return i, ""
	}
	for _, k := range slices.Sorted(maps.Keys(f.Missing)) {
		if strings.HasSuffix(k, " "+strconv.Itoa(r.n)) {
			return nil, "could-not-check: its history could not be read: " + f.Missing[k]
		}
	}
	s.want[r.repo] = append(s.want[r.repo], r.n)
	return nil, "could-not-check: its history was not read"
}

func (s *scan) repo(repo string, f *tree.Forge) {
	have := map[ref][]held{}
	for _, h := range onFile(s.t) {
		have[h.ref] = append(have[h.ref], h)
	}
	open := map[ref]issueflow.Candidate{}
	issues, _ := f.ListIssues() // Scan leaves out a repository whose list is not whole
	for _, i := range issues {
		r := ref{repo, i.Number}
		if strings.EqualFold(i.State, "closed") {
			continue
		}
		c := issueflow.CandidateForLabels(issueflow.Candidate{Excluded: i.NotWork()}, i.Labels)
		open[r] = c
		if c.AddressUnknown {
			s.skip(r, "addressee", "its to: label names nobody, or more than one")
		}
		if have[r] == nil && issueflow.Select(issueflow.Scanner, c, "") {
			s.admit(r, i)
		}
	}
	for _, h := range onFile(s.t) {
		if h.repo == repo {
			c, is := open[h.ref]
			s.file(h, f.Issues[h.n], is, c)
			if is {
				s.lateGate(h, f.Issues[h.n])
			}
		}
	}
}

// lateGate reports a file that says gate: model for an open issue that asks for a person now. It
// comes after file, since nobody has to set a gate in a file that this scan takes off the board.
func (s *scan) lateGate(h held, i *tree.Issue) {
	text, planned := s.p.Files[h.Path]
	if leaves := planned && text == nil; leaves || h.done || h.Gate != "model" {
		return
	}
	if why, human := s.asksNow(h, i); human {
		s.notice("%s now asks for a person, but %s says gate: model: the scan does not change it, so set gate: human there by hand%s", h.ref, h.Path, why)
	}
}

// asksNow: the issue asks for a person since its placeholder was written without one. The board has
// thousands of these, so the label log is read only for an issue in which something happened lately.
func (s *scan) asksNow(h held, i *tree.Issue) (why string, human bool) {
	g, why := s.gate(i)
	if why == "" {
		return "", g == "human"
	}
	if _, read := i.LabelLog.All(); !read {
		if !i.Updated.IsZero() && s.t.Now.Sub(i.Updated) > lately {
			return "", false
		}
		_, why = s.history(h.ref)
	}
	return ": " + why, true
}

const lately = 48 * time.Hour

// gate of an issue's work, and why when the labels it has now do not show it. Labels decide it; the
// title may only raise it to human.
func (s *scan) gate(i *tree.Issue) (gate, why string) {
	if gate = s.c.PlaceholderGate(append(slices.Clone(i.Labels), i.Title)); gate == "human" {
		return gate, ""
	}
	if label, why := i.OwnerLabel(s.c); label != "" {
		return "human", "it counts as " + label + ": " + why
	}
	return gate, ""
}

// tell says why an issue without the label asks for a person.
func (s *scan) tell(r ref, why string) {
	if why != "" {
		s.notice("%s gets gate: human, since %s", r, why)
	}
}

// admit puts an issue on the board if someone who may do that wrote or blessed it.
func (s *scan) admit(r ref, i *tree.Issue) {
	file := path.Join(dir, stem(s.c.HomeRepo, r)+".md")
	if s.t.Paths[file] != tree.Absent || s.t.Paths[path.Join(done, path.Base(file))] != tree.Absent {
		s.notice("%s has a file %s that is no readable placeholder: it is not overwritten", r, file)
		return
	}
	full, why := s.history(r)
	if full != nil && full.Author.UID != 0 {
		i = full
	}
	if !among(authors(s.c, s.Unattended), i.Author) {
		if full == nil {
			s.skip(r, "clause-1 (trust)", why)
			return
		}
		if !blessed(s.c, full, s.t.Now) {
			s.skip(r, "clause-1 (trust)", "its author may not put work on the board, and nobody who may has blessed it as it stands now")
			return
		}
	}
	if s.kept(r, "created") {
		return
	}
	s.new++
	g, why := s.gate(full) // kept is false only for an issue that was read in full
	s.tell(r, why)
	s.p.Files[file] = []byte(placeholder(s.c.HomeRepo, r, g, names(i.Labels)))
	s.line("create", file, r, "gate:"+g, "created "+file)
}

func names(labels []string) (out []string) {
	for _, l := range labels {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return out
}

// kept: a label that kept the issue out of dispatch was not taken off by someone who may.
func (s *scan) kept(r ref, what string) bool {
	i, why := s.history(r)
	clause := "label-removal-hold (could-not-check)"
	if i != nil {
		if why, clause = labelHold(s.c, i), "label-removal-hold"; why == "" {
			return false
		}
	}
	s.skip(r, clause, "NOT "+what+": "+why)
	return true
}

func (s *scan) line(verb, file string, r ref, why, after string) {
	if s.Unattended {
		s.now = append(s.now, fmt.Sprintf("transcribe-scan: %s %s  (%s, %s)", strings.ToUpper(verb), file, r, why))
	} else {
		s.now = append(s.now, fmt.Sprintf("would %s %s  (%s, %s)", verb, file, r, why))
	}
	s.after = append(s.after, after)
}

// file brings a placeholder in line with its issue.
func (s *scan) file(h held, i *tree.Issue, open bool, c issueflow.Candidate) {
	away := path.Join(done, path.Base(h.Path))
	switch {
	case !open || c.Excluded:
		switch {
		case h.archived:
		case h.State.Status == fact.Done:
			s.move(h, away, "sweep", "already retired — archived to done/", "archived ", nil)
		case h.Intake != "" && !observed(h):
			s.notice("%s stays: nobody has classified it yet, and closing or labelling the issue does not do that", h.ref)
		case s.lasts(h, i):
		case !open:
			s.move(h, away, "retire", "issue closed", "retired ", nil, field{"status", "done"}, field{"resolved", "issue-close"})
		default:
			s.move(h, away, "retire-label", "gained excluded label", "retired (label-excluded) ", nil, field{"status", "done"}, field{"resolved", "label-excluded"})
		}
	case c.Addressed || c.AddressUnknown:
		if h.done && !h.archived {
			s.move(h, away, "sweep", "already retired — archived to done/", "archived ", nil)
		}
	case h.done:
		if s.kept(h.ref, "reactivated") {
			return
		}
		g := "human" // once a person decides, a scan never takes that back
		if h.text("gate") == "model" {
			full, _ := s.history(h.ref)
			var why string
			g, why = s.gate(full)
			s.tell(h.ref, why)
		}
		drop := []string{"handoff", "handoff-opened", "resolved"} // the issue is open again: judge it again
		set := []field{{"status", "todo"}, {"gate", g}}
		if l := names(i.Labels); l != nil {
			set = append(set, field{"labels", flow(l)})
		} else {
			drop = append(drop, "labels")
		}
		s.move(h, path.Join(dir, path.Base(h.Path)), "reactivate", "issue open, no longer excluded, gate:"+g, "reactivated ", drop, set...)
	}
}

// lasts asks of the issue what the gate will ask when the placeholder leaves.
func (s *scan) lasts(h held, i *tree.Issue) bool {
	human := h.Gate == "human" || h.Risk.Any()
	why, unread := "could-not-check: it was not read whether its issue is closed, and by whom", false
	switch {
	case human && h.repo != s.c.HomeRepo:
		why = "a person decides on it, and the lint cannot read in another repository who closed it: the owner takes it off the board"
	case i != nil && i.State != "":
		if why, unread = i.Lasts(s.c, human); unread && !human {
			if full, not := s.history(h.ref); full == nil {
				why += "; " + not
			}
		}
	}
	if why != "" {
		s.notice("%s stays: %s", h.ref, why)
	}
	return why != ""
}

// Closed are the issues of one repository whose placeholders are on the board and which the list of
// open issues does not have. The caller reads what became of them before it scans.
func Closed(t *tree.Tree, repo string, f *tree.Forge) (out []int) {
	for _, h := range onFile(t) {
		judged := h.Intake == "" || observed(h)
		if h.repo == repo && !h.archived && judged && h.State.Status != fact.Done && f.Issues[h.n] == nil {
			out = append(out, h.n)
		}
	}
	return out
}

// observed: a judgment is on record, although it sends the work elsewhere.
func observed(h held) bool { return h.Intake == "observed" }

// move edits a placeholder and puts it at its new place. No file is ever overwritten by another.
func (s *scan) move(h held, to, verb, why, after string, drop []string, set ...field) {
	if to != h.Path && s.t.Paths[to] != tree.Absent {
		s.notice("%s and %s are both there: remove one by hand", h.Path, to)
		return
	}
	text, err := s.current(h.Path)
	if err == nil && len(drop)+len(set) > 0 {
		text, err = edit(text, drop, set...)
	}
	if err == nil && to != h.Path && verb != "reactivate" {
		err = s.companion(h, path.Dir(to))
	}
	if err != nil {
		s.p.Exit = max(s.p.Exit, Failed)
		s.p.Warn("statusgen: %s: %v.", h.Path, err)
		return
	}
	if to != h.Path {
		s.p.Files[h.Path] = nil
	}
	s.p.Files[to] = []byte(text)
	s.line(verb, h.Path, h.ref, why, after+h.Path)
}

// companion takes the recorded judgment along to the archive.
func (s *scan) companion(h held, to string) error {
	name := h.text("handoff")
	if name == "" {
		return nil
	}
	if !plainJSON(name) {
		return fmt.Errorf("its handoff %q is not the name of a .json file beside it", name)
	}
	raw, err := s.t.Read(path.Join(path.Dir(h.Path), name))
	if err != nil {
		return err
	}
	dest := path.Join(to, name)
	if s.t.Paths[dest] != tree.Absent {
		if old, err := s.t.Read(dest); err != nil || string(old) != string(raw) {
			return fmt.Errorf("%s is there already and says something else: keep both by hand", dest)
		}
		return nil
	}
	s.p.Files[dest] = raw
	return nil
}

func plainJSON(name string) bool {
	return path.Base(name) == name && strings.HasSuffix(name, ".json") && !strings.ContainsAny(name, `\/`)
}

// current is the file with what this run has planned for it so far.
func (s *scan) current(p string) (string, error) {
	if raw := s.p.Files[p]; raw != nil {
		return string(raw), nil
	}
	raw, err := s.t.Read(p)
	return string(raw), err
}

// unblock clears a block once the blessing identity has answered after it was set.
func (s *scan) unblock(h held) {
	since, _ := h.Meta["blockedAt"].(time.Time)
	if v := h.text("blockedAt"); since.IsZero() && v != "" {
		since, _ = time.Parse(time.RFC3339, strings.TrimSpace(v))
	}
	if since.IsZero() {
		s.notice("%s stays blocked: its blockedAt is not a time", h.ref)
		return
	}
	i, why := s.history(h.ref)
	if i == nil {
		s.notice("%s stays blocked: %s", h.ref, why)
		return
	}
	at := lastWord(s.c, i)
	if !at.After(since) {
		return
	}
	text, err := s.current(h.Path)
	if err == nil {
		text, err = edit(text, []string{"blocked", "blockedAt"})
	}
	if err != nil {
		s.notice("%s could not be unblocked: %v", h.Path, err)
		return
	}
	s.p.Files[h.Path] = []byte(text)
	when := fmt.Sprintf("newest non-bot comment %s > blockedAt %s", at.UTC().Format(time.RFC3339), since.UTC().Format(time.RFC3339))
	verb := "unblock"
	if s.Unattended {
		verb = "await-flip"
	}
	s.line(verb, h.Path, h.ref, when, "unblocked "+h.Path+" ("+when+")")
}
