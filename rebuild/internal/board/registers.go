package board

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
)

// Intake is one raw idea waiting to be routed.
type Intake struct {
	Handoff       string `yaml:"handoff,omitempty"`
	HandoffOpened string `yaml:"handoff-opened,omitempty"`
	ID            string `yaml:"id"`
	Date          string `yaml:"date"`
	Title         string `yaml:"title"`
	Disposition   string `yaml:"disposition"`
	ScopedTo      string `yaml:"scoped-to,omitempty"`
	Why           string `yaml:"why,omitempty"`
	DecisionIssue string `yaml:"decision-issue,omitempty"`
	Triaged       string `yaml:"triaged,omitempty"`
	TriagedBy     string `yaml:"triaged-by,omitempty"`
	TriagerTier   string `yaml:"triager-tier,omitempty"`
	Body          string `yaml:"-"`
	Path          string `yaml:"-"`
	Subdir        string `yaml:"-"`
}

var (
	intakeKeys = strings.Fields("handoff handoff-opened id date title disposition scoped-to why decision-issue triaged triaged-by triager-tier")
	intakeDirs = []string{"new", "decision-needed", "watching", "completed", "rejected"}
	// intakeHome is the directory each disposition's entries live in.
	intakeHome = map[string]string{"": "new", "new": "new", "decision-needed": "decision-needed", "watching": "watching",
		"scoped": "completed", "adopted": "completed", "rejected": "rejected"}
	triageRoles   = []string{"the-desk", "worker-desk", "review-desk", "verify-desk", "intake-desk", "pr-review-desk", "driver"}
	intakeHeadRe  = regexp.MustCompile(`^#{2,3} (I-[A-Za-z0-9-]+) — (\d{4}-\d{2}-\d{2}) — (.+)$`)
	findingHeadRe = regexp.MustCompile(`^## (F-[A-Za-z0-9-]+) — (\d{4}-\d{2}-\d{2}) — (.+)$`)
	slugIDRe      = regexp.MustCompile(`^[FI]-[a-z0-9][a-z0-9-]{8,18}[a-z0-9]$`)
	numericIDRe   = regexp.MustCompile(`^[FI]-\d+(-[a-z])?$`)
	humanStampRe  = regexp.MustCompile(`(?:^|[^0-9A-Za-z_-])human:([0-9A-Za-z_]+)`)
	entryLinkRe   = regexp.MustCompile(`(\]\()([^)\s]+)`)
)

// entryFile is one file of a register, in the tree or at a commit.
type entryFile struct {
	rel, subdir, id string
	raw             []byte
}

func frontID(raw []byte) string {
	var e struct {
		ID string `yaml:"id"`
	}
	front, _, err := briefdoc.Split(string(raw))
	if err != nil || yaml.Unmarshal([]byte(front), &e) != nil {
		return ""
	}
	return e.ID
}

// entryFiles are a register's files, top level first and then each known sub-directory.
func (v *View) entryFiles(register string) []entryFile {
	return once(v, "entries "+register, func() (out []entryFile) {
		dirs := []string{""}
		if register == "intake" {
			dirs = append(dirs, intakeDirs...)
		}
		for _, sub := range dirs {
			dir := path.Join("docs/streams", register, sub)
			files, _ := v.readDir(v.path(dir))
			for _, f := range files {
				if f.IsDir() || !strings.HasSuffix(f.Name(), ".md") || f.Name() == "README.md" {
					continue
				}
				raw, _ := v.read(v.path(dir + "/" + f.Name()))
				out = append(out, entryFile{dir + "/" + f.Name(), sub, frontID(raw), raw})
			}
		}
		return out
	})
}

// landed are the register files of a commit.
func (v *View) landed(base, register string) []entryFile {
	return once(v, "landed "+base+register, func() (out []entryFile) {
		names, err := v.git.run("ls-tree", "--name-only", "-r", base, "docs/streams/"+register+"/")
		if err != nil {
			return nil
		}
		for rel := range strings.SplitSeq(names, "\n") {
			if rel = strings.TrimSpace(rel); strings.HasSuffix(rel, ".md") {
				if raw, err := v.git.show(base, rel); err == nil {
					out = append(out, entryFile{rel: rel, id: frontID(raw), raw: raw})
				}
			}
		}
		return out
	})
}

func readIntake(raw []byte) (e Intake, err error) {
	front, body, err := briefdoc.Split(string(raw))
	var doc yaml.Node
	if err == nil {
		err = yaml.Unmarshal([]byte(front), &doc)
	}
	if err == nil && doc.Kind == yaml.DocumentNode && doc.Content[0].Kind == yaml.MappingNode {
		seen := map[string]yaml.Node{}
		for i, k := range doc.Content[0].Content {
			key := strings.ToLower(k.Value)
			if i%2 == 1 || k.Kind != yaml.ScalarNode || !in(key, intakeKeys...) {
				continue
			}
			if first, dup := seen[key]; dup {
				return e, fmt.Errorf("frontmatter key %q (line %d) repeats %q (line %d): keys are matched case-insensitively, keep exactly one", k.Value, k.Line, first.Value, first.Line)
			}
			seen[key] = *k
			k.Value = key
		}
	}
	if err == nil && doc.Kind != 0 {
		err = doc.Decode(&e)
	}
	if e.Disposition == "" {
		e.Disposition = "new"
	}
	e.Body = strings.TrimSpace(body)
	return e, err
}

type intakeRead struct {
	entries []Intake
	err     error
}

// intakeEntries reads the per-entry files, by date and then id.
func (v *View) intakeEntries() ([]Intake, error) {
	r := once(v, "intake", func() (r intakeRead) {
		var bad []string
		for _, sub := range append([]string{""}, intakeDirs...) {
			dir := v.path("docs/streams/intake/" + sub)
			if _, err := v.readDir(dir); err != nil && !os.IsNotExist(err) {
				bad = append(bad, fmt.Sprintf("%s: %v", dir, err))
			}
		}
		if len(bad) > 0 {
			return intakeRead{err: fmt.Errorf("intake register unreadable: %s", strings.Join(bad, "; "))}
		}
		for _, f := range v.entryFiles("intake") {
			label := strings.TrimPrefix(f.rel, "docs/streams/")
			if _, err := v.read(v.path(f.rel)); err != nil {
				return intakeRead{err: fmt.Errorf("reading %s: %w", label, err)}
			}
			e, err := readIntake(f.raw)
			if err != nil {
				return intakeRead{err: fmt.Errorf("parsing %s: %w", label, err)}
			}
			e.Subdir, e.Path = f.subdir, v.path(f.rel)
			r.entries = append(r.entries, e)
		}
		slices.SortFunc(r.entries, func(a, b Intake) int { return strings.Compare(a.Date+"\x00"+a.ID, b.Date+"\x00"+b.ID) })
		return r
	})
	return r.entries, r.err
}

// legacyEntries reads the headings of a one-file register.
func legacyEntries(raw []byte, head *regexp.Regexp) (out []Intake) {
	for line := range strings.SplitSeq(string(raw), "\n") {
		if m := head.FindStringSubmatch(line); m != nil {
			out = append(out, Intake{ID: m[1], Date: m[2], Title: m[3], Disposition: "new"})
		} else if at := len("disposition:"); len(out) > 0 {
			if t := strings.TrimSpace(line); len(t) > at && strings.EqualFold(t[:at], "disposition:") {
				out[len(out)-1].Disposition = strings.TrimSpace(t[at:])
			}
		}
	}
	return out
}

// anyIntake is the intake register in whichever form the repository keeps it.
func (v *View) anyIntake() ([]Intake, error) {
	dir := v.path("docs/streams/intake")
	info, err := os.Stat(dir)
	switch {
	case err == nil && info.IsDir():
		return v.intakeEntries()
	case err == nil:
		return nil, fmt.Errorf("intake register unreadable: %s exists but is not a directory", dir)
	case !os.IsNotExist(err):
		return nil, fmt.Errorf("intake register unreadable: %s: %w", dir, err)
	}
	raw, err := v.read(v.path("docs/streams/INTAKE.md"))
	if os.IsNotExist(err) {
		return nil, fmt.Errorf("no intake register found: neither the per-entry docs/streams/intake/ directory nor the docs/streams/INTAKE.md view exists — the untriaged set cannot be determined, so this is could-not-check, not a clear front door")
	}
	return legacyEntries(raw, intakeHeadRe), err
}

// ownedFault is a register fault with the files it sits in; a change set that touches none of them does not own it.
type ownedFault struct {
	text  string
	paths []string
}

func registers(v *View) (r report) {
	faults := v.registerFaults()
	changed := v.changedSet()
	for _, f := range faults {
		mine := len(v.Changed) == 0 || len(f.paths) == 0 || slices.ContainsFunc(f.paths, func(p string) bool {
			if !strings.HasSuffix(p, "/") {
				return changed[p]
			}
			for c := range changed {
				if strings.HasPrefix(c, p) {
					return true
				}
			}
			return false
		})
		if mine {
			r.prob("%s", f.text)
		} else {
			r.note("%s", "pre-existing register defect on a path outside this PR's --changed set (owned by main's status-regen, not introduced by this diff — fix it on main): "+f.text)
		}
	}
	return r
}

func (v *View) registerFaults() (out []ownedFault) {
	paths := map[string][]string{}
	for _, f := range slices.Concat(v.entryFiles("intake"), v.entryFiles("findings")) {
		if f.id != "" {
			paths[f.id] = append(paths[f.id], f.rel)
		}
	}
	add := func(at []string, format string, a ...any) {
		out = append(out, ownedFault{fmt.Sprintf(format, a...), at})
	}
	intake, err := v.intakeEntries()
	if err != nil {
		return []ownedFault{{text: fmt.Sprintf("register integrity: reading intake: %v", err)}}
	}
	twice := func(register string, ids []string) {
		slices.Sort(ids)
		for i, id := range ids {
			if i > 0 && ids[i-1] == id && (i == 1 || ids[i-2] != id) {
				add(paths[id], register+" register: duplicate id %s (two or more per-entry files claim this id)", id)
			}
		}
	}
	var ids []string
	for _, e := range intake {
		ids = append(ids, e.ID)
	}
	twice("intake", ids)
	for _, e := range intake {
		if _, ok := isoDate(strings.TrimSpace(e.Date)); !ok {
			add(paths[e.ID], "intake register: %s: unparseable date %q — age not computable; fix the date: field", e.ID, e.Date)
		}
		for _, text := range e.badStamps() {
			add(paths[e.ID], "%s", text)
		}
	}
	for _, f := range v.entryFiles("intake") {
		var keys map[string]any
		front, _, err := briefdoc.Split(string(f.raw))
		if err == nil && yaml.Unmarshal([]byte(front), &keys) == nil && f.id != "" {
			if _, ok := keys["disposition"]; !ok {
				add([]string{f.rel}, "intake register: %s: missing disposition key — add 'disposition: new' (or another valid disposition) to the frontmatter", f.id)
			}
		}
	}
	for _, e := range intake {
		if home, ok := intakeHome[strings.TrimSpace(e.Disposition)]; ok && e.Subdir != "" && home != e.Subdir {
			add(paths[e.ID], "intake register: %s: file under intake/%s/ but disposition %q maps to intake/%s/ — dir↔disposition mismatch (issue-loop/15)", e.ID, e.Subdir, e.Disposition, home)
		}
	}
	top, _ := v.readDir(v.path("docs/streams/intake"))
	for _, d := range top {
		if d.IsDir() && !in(d.Name(), intakeDirs...) {
			add([]string{"docs/streams/intake/" + d.Name() + "/"}, "intake register: unknown subdir intake/%s/ — must be one of new, decision-needed, watching, completed, rejected (issue-loop/15)", d.Name())
		}
	}
	ids = nil
	for _, f := range v.findings {
		ids = append(ids, f.ID)
	}
	if _, err := v.unread().loadFindings(); err != nil {
		add(nil, "register integrity: reading findings: %v", err)
		return out
	}
	twice("findings", ids)
	if !v.hasNoGitDir() {
		for _, rel := range v.deletedEntries() {
			add([]string{rel}, "register entry removed (tombstone-not-delete): %s — a register entry file that was landed as of the merge-base with origin/main has been deleted; withdraw in-place (disposition: rejected or resolved: yes), never delete the file", rel)
		}
		out = append(out, v.guttedFindings()...)
	}
	for _, f := range v.findings {
		for _, text := range []string{f.badPark(), f.partialEffect()} {
			if text != "" {
				add(paths[f.ID], "%s", text)
			}
		}
	}
	known, again := v.landedIDs(), v.unread()
	format := func(register, id, date string) {
		if known[id] {
			return
		}
		if !slugIDRe.MatchString(id) && !numericIDRe.MatchString(id) {
			add(paths[id], register+" register: invalid id %q — must be %s (new slug form: 10-20 chars after prefix, [a-z0-9-], starts/ends alphanumeric) or %s (legacy numeric, grandfathered)", id, "[FI]-<slug>", "[FI]-NN(-a)?")
		}
		if numericIDRe.MatchString(id) && !v.hasNoGitDir() {
			add(paths[id], register+" register: %s uses numeric id %q — new entries must use slug-form ids (10-20 chars after prefix, [a-z0-9-]); numeric ids are frozen legacy", date, id)
		}
	}
	if _, err := again.intakeEntries(); err != nil {
		add(nil, "id format: reading intake: %v", err)
		return out
	}
	for _, e := range intake {
		format("intake", e.ID, e.Date)
	}
	if _, err := again.loadFindings(); err != nil {
		add(nil, "id format: reading findings: %v", err)
		return out
	}
	for _, f := range v.findings {
		format("findings", f.ID, f.Date)
	}
	return out
}

func (e *Intake) badStamps() (out []string) {
	clip := func(s string) string {
		if runes := []rune(s); len(runes) > 14 {
			return string(runes[:14]) + "…"
		}
		return s
	}
	add := func(format string, a ...any) { out = append(out, fmt.Sprintf(format, a...)) }
	when, by, tier := strings.TrimSpace(e.Triaged), strings.TrimSpace(e.TriagedBy), strings.TrimSpace(e.TriagerTier)
	if _, err := time.Parse(time.RFC3339, when); when != "" && err != nil {
		if _, ok := isoDate(when); !ok {
			add("intake register: %s: triaged %q is neither a date (YYYY-MM-DD) nor RFC3339 (spec/registers-v1.md §5.2)", e.ID, clip(when))
		}
	}
	if by != "" && !in(by, triageRoles...) {
		add("intake register: %s: triaged-by must be one of the closed role set (%s), never a person's login — got %q (spec/registers-v1.md §5.2)", e.ID, strings.Join(triageRoles, ", "), clip(by))
	}
	if tier != "" && !in(tier, "any", "strong") {
		add("intake register: %s: triager-tier must be any or strong — got %q (spec/registers-v1.md §5.2)", e.ID, clip(tier))
	}
	return out
}

// deletedEntries are register files main once had whose entry is nowhere in the tree now.
func (v *View) deletedEntries() (out []string) {
	base := v.git.mergeBase(remoteMain)
	if base == "" {
		base = "HEAD"
	}
	for _, register := range []string{"intake", "findings"} {
		names, err := v.git.run("log", "--diff-filter=A", "--first-parent", "--name-only", "--format=", base, "--", "docs/streams/"+register+"/")
		if err != nil {
			continue
		}
		for rel := range strings.SplitSeq(names, "\n") {
			if rel = strings.TrimSpace(rel); rel == "" || slices.Contains(out, rel) || exists(filepath.Join(v.root, rel)) {
				continue
			}
			raw, err := v.git.show(base, rel)
			id := frontID(raw)
			if err != nil || id == "" || !slices.ContainsFunc(v.entryFiles(register), func(f entryFile) bool { return f.id == id }) {
				out = append(out, rel)
			}
		}
	}
	slices.Sort(out)
	return out
}

// landedIDs are the ids main already carries, which keep their old form.
func (v *View) landedIDs() map[string]bool {
	out := map[string]bool{}
	base := v.git.mergeBase(remoteMain)
	if v.hasNoGitDir() || base == "" {
		return out
	}
	for _, f := range slices.Concat(v.landed(base, "intake"), v.landed(base, "findings")) {
		if f.id != "" {
			out[f.id] = true
		}
	}
	for name, head := range map[string]*regexp.Regexp{"INTAKE.md": intakeHeadRe, "FINDINGS.md": findingHeadRe} {
		if raw, err := v.git.show(base, "docs/streams/"+name); err == nil {
			for _, e := range legacyEntries(raw, head) {
				out[e.ID] = true
			}
		}
	}
	return out
}

func readFinding(raw []byte) (f Finding, err error) {
	front, _, err := briefdoc.Split(string(raw))
	if err == nil {
		err = yaml.Unmarshal([]byte(front), &f)
	}
	return f, err
}

const parkDays = 90

// findingMove is what a change takes from a finding, or the park it puts it in; both need a human behind them.
type findingMove struct {
	rel, late  string // late is why the park is too long
	raw        []byte
	lost, park []string
}

func (v *View) findingMoves(base string) (moves []findingMove) {
	files, _ := v.readDir(v.path("docs/streams/findings"))
	for _, file := range files {
		rel := "docs/streams/findings/" + file.Name()
		if file.IsDir() || !strings.HasSuffix(rel, ".md") {
			continue
		}
		raw, err := v.read(v.path(rel))
		if err != nil {
			continue
		}
		now, err := readFinding(raw)
		if err != nil {
			continue
		}
		before, err := v.git.show(base, rel)
		if err != nil {
			for _, f := range v.landed(base, "findings") {
				if f.id != "" && f.id == now.ID {
					before, err = f.raw, nil
				}
			}
		}
		if err != nil {
			continue
		}
		was, err := readFinding(before)
		if err != nil {
			continue
		}
		m := findingMove{rel: rel, raw: raw, lost: lostFields(was, now)}
		from, until := strings.TrimSpace(was.ParkedUntil), strings.TrimSpace(now.ParkedUntil)
		switch {
		case from == "" && until != "":
			m.park = []string{fmt.Sprintf("parked-until added [%s] (mutes the standing alarm until then)", until)}
		case from != "" && until > from:
			m.park = []string{fmt.Sprintf("parked-until extended [%s -> %s] (mutes the standing alarm longer)", from, until)}
		}
		if m.park != nil {
			m.late = v.parkTooLong(base, rel, until)
		}
		if m.lost != nil || m.park != nil {
			moves = append(moves, m)
		}
	}
	return moves
}

// guttedFindings are findings that lost a load-bearing field, or gained a park, without a named human behind it.
func (v *View) guttedFindings() (out []ownedFault) {
	base := v.git.mergeBase(remoteMain)
	if base == "" {
		files, _ := v.readDir(v.path("docs/streams/findings"))
		files = slices.DeleteFunc(slices.Clone(files), func(f fs.DirEntry) bool { return f.IsDir() || !strings.HasSuffix(f.Name(), ".md") })
		if len(files) == 0 {
			return nil
		}
		noun := "ies"
		if len(files) == 1 {
			noun = "y"
		}
		return []ownedFault{{text: fmt.Sprintf("register transitions refused (fail-closed): the exact ref %s could not be resolved to a merge-base with HEAD, so the %d findings-register entr%s cannot be compared with the version landed at the merge-base, and a committed resolve/affects/ack/park change would compare with itself and pass. Fetch the base branch into %s (actions/checkout fetch-depth: 0, or `git fetch origin main`) and re-run; a `git archive` export or a clone with no origin remote cannot pass this check.", remoteMain, len(files), noun, remoteMain)}}
	}
	for _, m := range v.findingMoves(base) {
		if m.late != "" {
			out = append(out, ownedFault{fmt.Sprintf("register park beyond the %d-day horizon: %s — %s. A park is a bounded snooze, not a mute: set parked-until no later than %d days after the commit that sets or extends it, and extend it again (a fresh, authorized transition) if it is still needed when it expires.", parkDays, m.rel, m.late, parkDays), []string{m.rel}})
		}
		var unproven []string
		if !v.namesHuman(m.raw, "authorized-by") {
			unproven = m.lost
		}
		if !v.namesHuman(m.raw, "parked-by") {
			unproven = slices.Concat(unproven, m.park)
		}
		if len(unproven) > 0 {
			out = append(out, ownedFault{fmt.Sprintf("register field-gutting (unauthorized): %s — %s vs the version landed at the merge-base with origin/main, with no verified-human authorization. In-place gutting of a finding's load-bearing fields silently unblocks the brief it demoted, and adding/extending a park silently mutes its standing alarm. This is a HUMAN gate: add an `authorized-by: human:<name>` key (for a park, a `parked-by: human:<name>` key; `authorized-by` does not authorize a park) to the entry's YAML frontmatter whose name is mapped in the configured ASSAY_HUMAN_LOGIN_MAP; an agent-written justification is not sufficient. Know what this check does and does not do before you add that key: this offline --lint check does NOT itself read the PR. The authority is corroborated online only where `statusgen --corroborate --pr <pr>` runs in a pull_request job, and this check cannot tell whether yours does. Where it runs, it re-derives this same transition against the PR merge-base and fails the PR unless a human named in the authorizing key ACTED on the PR (an APPROVED review or an approval comment from their own account) — whether the key was written in this PR or was already on the entry. If your own CI runs --corroborate on PRs, writing the key on your own authority will NOT quietly pass; if it does not, this gutting gate is all that stands here — either way, get the named human to authorize the change.", m.rel, strings.Join(unproven, "; ")), []string{m.rel}})
		}
	}
	slices.SortFunc(out, func(a, b ownedFault) int { return strings.Compare(a.text, b.text) })
	return out
}

func lostFields(was, now Finding) (out []string) {
	if !was.Resolved && now.Resolved {
		out = append(out, "resolved flipped no->yes")
	}
	var dropped []string
	for _, a := range was.Affects {
		if a = strings.TrimSpace(a); a != "" && !slices.ContainsFunc(now.Affects, func(b string) bool { return strings.TrimSpace(b) == a }) {
			dropped = append(dropped, a)
		}
	}
	if len(dropped) > 0 {
		slices.Sort(dropped)
		out = append(out, fmt.Sprintf("affects dropped [%s]", strings.Join(dropped, ", ")))
	}
	if strings.TrimSpace(was.Ack) != "" && strings.TrimSpace(now.Ack) == "" {
		out = append(out, "ack removed (downgrades the hard re-gate problem to a notice)")
	}
	return out
}

// humansIn are the people a stamp names as acting, not those it relays for.
func humansIn(stamp string) (names []string) {
	for _, m := range humanStampRe.FindAllStringSubmatch(relayRe.ReplaceAllString(stamp, " "), -1) {
		names = append(names, m[1])
	}
	return names
}

var relayRe = regexp.MustCompile(`(?i)\bon-behalf-of:?\s+human:([^\s)|]+)`)

// stampedHumans are the people one frontmatter key names, in lower case.
func stampedHumans(raw []byte, key string) (names []string) {
	var keys map[string]any
	front, _, err := briefdoc.Split(string(raw))
	if err != nil || yaml.Unmarshal([]byte(front), &keys) != nil {
		return nil
	}
	stamp, _ := keys[key].(string)
	for _, n := range humansIn(stamp) {
		addOnce(&names, lower(n))
	}
	return names
}

// namesHuman is whether a frontmatter key names a person the roster maps to a login.
func (v *View) namesHuman(raw []byte, key string) bool {
	return slices.ContainsFunc(stampedHumans(raw, key), func(name string) bool { _, ok := v.cfg.HumanLogins[name]; return ok })
}

func (v *View) parkTooLong(base, rel, until string) string {
	end, ok := isoDate(until)
	if !ok {
		return fmt.Sprintf("parked-until [%s] is not a YYYY-MM-DD date, so the %d-day park horizon cannot be checked", until, parkDays)
	}
	set := v.parkSetOn(base, rel, until)
	if last := set.AddDate(0, 0, parkDays); end.After(last) {
		return fmt.Sprintf("parked-until [%s] is more than %d days after %s, the date of the commit that sets it (latest allowed: %s)", until, parkDays, set.Format(time.DateOnly), last.Format(time.DateOnly))
	}
	return ""
}

// parkSetOn is the day of the oldest unbroken commit on this branch that carries the park; today when it is not committed.
func (v *View) parkSetOn(base, rel, until string) time.Time {
	today := v.now.UTC().Truncate(24 * time.Hour)
	carries := func(rev string) bool {
		raw, err := v.git.show(rev, rel)
		if err != nil {
			return false
		}
		f, err := readFinding(raw)
		return err == nil && strings.TrimSpace(f.ParkedUntil) == until
	}
	log, err := v.git.run("log", "--topo-order", "--format=%H %ct", "--end-of-options", base+"..HEAD", "--", rel)
	if err != nil || !carries("HEAD") {
		return today
	}
	set := today
	for line := range strings.SplitSeq(strings.TrimSpace(log), "\n") {
		var unix int64
		var sha string
		if n, _ := fmt.Sscan(line, &sha, &unix); n != 2 || !carries(sha) {
			break
		}
		set = time.Unix(unix, 0).UTC().Truncate(24 * time.Hour)
	}
	if set.After(today) {
		return today
	}
	return set
}

func (f *Finding) name() string {
	if id := strings.TrimSpace(f.ID); id != "" {
		return id
	}
	return "(unidentified finding)"
}

func (f *Finding) park() (until, by, reason string) {
	return strings.TrimSpace(f.ParkedUntil), strings.TrimSpace(f.ParkedBy), strings.TrimSpace(f.ParkedReason)
}

func (f *Finding) badPark() string {
	until, by, reason := f.park()
	if until+by+reason == "" {
		return ""
	}
	var missing []string
	if until == "" {
		missing = append(missing, "parked-until (a bounded YYYY-MM-DD expiry — no open-ended parks)")
	} else if _, ok := isoDate(until); !ok {
		missing = append(missing, fmt.Sprintf("a parseable parked-until date (got %q, want YYYY-MM-DD)", until))
	}
	if by == "" {
		missing = append(missing, "parked-by (the authorizing party in human:<name> form)")
	} else if len(humansIn(by)) == 0 {
		missing = append(missing, fmt.Sprintf("a parked-by in human:<name> form (got %q)", by))
	}
	if reason == "" {
		missing = append(missing, "parked-reason (why the finding is accepted-deferred)")
	}
	if len(missing) == 0 {
		return ""
	}
	return fmt.Sprintf("findings register: %s: malformed park — missing/invalid: %s. A bounded park (ISA-18.2 shelving) is a snooze, not a mute: it REQUIRES parked-until, parked-by, and parked-reason together, or it silences the standing alarm without a bounded, attributed, reasoned decision.", f.name(), strings.Join(missing, "; "))
}

const effectNote = "This check verifies the record's PRESENCE and attribution only, not whether the named command re-establishes anything (adequacy stays with the reviewer: does it genuinely fail if the failure mode returned?). For a worked example of a good one, see the mutation row in docs/brief-rules.md rule 16: revert the fix, run the check, confirm it goes RED."

func (f *Finding) effect() (command, date, by string) {
	return strings.TrimSpace(f.Effectiveness), strings.TrimSpace(f.EffectivenessDate), strings.TrimSpace(f.EffectivenessBy)
}

func (f *Finding) noEffect() bool { a, b, c := f.effect(); return a+b+c == "" }

func (f *Finding) partialEffect() string {
	command, date, by := f.effect()
	var missing []string
	if command == "" {
		missing = append(missing, "effectiveness (the command, verbatim, that re-establishes the failure mode is gone)")
	}
	if date == "" {
		missing = append(missing, "effectiveness-date (the YYYY-MM-DD the command was run)")
	} else if _, ok := isoDate(date); !ok {
		missing = append(missing, fmt.Sprintf("a parseable effectiveness-date (got %q, want YYYY-MM-DD)", date))
	}
	if by == "" {
		missing = append(missing, "effectiveness-by (who ran it: human:<name> or a runner identity)")
	}
	if f.noEffect() || len(missing) == 0 {
		return ""
	}
	return fmt.Sprintf("[%s] findings register: %s: malformed effectiveness record — missing/invalid: %s. effectiveness, effectiveness-date and effectiveness-by are REQUIRED TOGETHER, or none: a partial record is worse than no record because it reads as one. %s", "effectiveness-partial", f.name(), strings.Join(missing, "; "), effectNote)
}

// recurring is whether a finding is of the class that must end in a control.
func (f *Finding) recurring() bool { return strings.EqualFold(strings.TrimSpace(f.Class), "recurring") }

var briefNumRe = regexp.MustCompile(`^[0-9]{1,3}[a-z]?$`)

// controlled is whether a finding names a control that has landed; a control that is not a brief id is taken as landed.
func (v *View) controlled(f *Finding) bool {
	stream, num, ok := strings.Cut(strings.TrimSpace(f.Control), "/")
	num = strings.TrimPrefix(strings.TrimSpace(num), "brief-")
	if !ok || !briefNumRe.MatchString(num) {
		return strings.TrimSpace(f.Control) != ""
	}
	if s := byName(v.streams, strings.TrimSpace(stream)); s != nil {
		b := s.row(num)
		return b != nil && b.Status == "done"
	}
	return false
}

func uncontrolled(v *View) (r report) {
	for i := range v.findings {
		f := &v.findings[i]
		if f.Resolved || !f.recurring() || v.controlled(f) {
			continue
		}
		age := "open (undated)"
		if opened, ok := isoDate(strings.TrimSpace(f.Date)); ok {
			age = fmt.Sprintf("open %d days", int(v.now.Sub(opened).Hours()/24))
		}
		if control := strings.TrimSpace(f.Control); control == "" {
			r.note("finding-without-control: %s (recurring, %s) names no landed control — a recurring bug class must land a permanent adaptation (a lint/check, a pinned test, or a tracked brief) before it counts closed: %s", f.ID, age, f.Title)
		} else {
			r.note("finding-without-control: %s (recurring, %s) — its control %q is a tracked brief that is not yet done; the finding stays listed until the control lands: %s", f.ID, age, control, f.Title)
		}
	}
	return r
}

// unprovenFixes are resolved findings with no record that the fix was shown to work; fired selects those with a landed control.
func (v *View) unprovenFixes(fired bool) (r report) {
	const since = "2026-10-08"
	for i := range v.findings {
		f := &v.findings[i]
		if !f.Resolved || !f.noEffect() || fired != (f.recurring() && v.controlled(f)) {
			continue
		}
		text := fmt.Sprintf("[%s] findings register: %s: resolved: yes but no effectiveness record (missing effectiveness, effectiveness-date, effectiveness-by). A finding closes on a fired control, not on a fix commit: record the command, verbatim, that re-establishes the failure mode is gone, the date it was run, and who ran it. %s", "effectiveness-missing", f.name(), effectNote)
		if fired {
			text = fmt.Sprintf("[%s] findings register: %s: recurring-class finding is resolved: yes with landed control %q, but records no effectiveness (missing effectiveness, effectiveness-date, effectiveness-by): a control that landed is not a control shown to fire. Name the command, verbatim, that re-establishes the failure mode is gone, the date it was run, and who ran it. %s", "finding-control-unfired", f.name(), strings.TrimSpace(f.Control), effectNote)
		}
		date := strings.TrimSpace(f.Date)
		switch _, ok := isoDate(date); {
		case !ok:
			r.note("%s", text+fmt.Sprintf(" (advisory: the finding's date %q is not YYYY-MM-DD, so it could not be placed against the %s boundary — could-not-check, not a pass)", date, since))
		case date < since:
			r.note("%s", text+fmt.Sprintf(" (advisory: dated before %s, the day the record was introduced — the inherited register is not made fatal)", since))
		default:
			r.prob("%s", text)
		}
	}
	return r
}

// alarm is one open finding on the alarm list.
type alarm struct {
	*Finding
	age   int
	over  bool
	until string
}

// alarms is the finding register read as an alarm list.
type alarms struct {
	standing, parked, expired          []alarm
	undated                            []string
	opened, recent, active, past, days int
	perWeek                            float64
	flood                              bool
}

func (v *View) alarms() (a alarms) {
	a.days = 7
	age := func(t time.Time) int { return int(v.now.Sub(t).Hours() / 24) }
	for i := range v.findings {
		f := &v.findings[i]
		opened, ok := isoDate(strings.TrimSpace(f.Date))
		if !ok {
			a.undated = append(a.undated, f.name())
			continue
		}
		a.opened++
		a.days = max(a.days, age(opened))
		if !opened.Before(v.now.AddDate(0, 0, -7)) {
			a.recent++
		}
		if f.Resolved {
			continue
		}
		until, _, _ := f.park()
		item := alarm{f, age(opened), true, until}
		end, dated := isoDate(until)
		switch {
		case dated && !v.now.Before(end):
			a.expired = append(a.expired, item)
		case until != "" && f.badPark() == "":
			a.parked = append(a.parked, item)
			continue
		default:
			item.over, item.until = item.age > v.StandingAge, ""
			if item.over {
				a.past++
			}
			a.standing = append(a.standing, item)
		}
		a.active++
	}
	a.perWeek = float64(a.opened) / (float64(a.days) / 7)
	a.flood = a.active > v.Flood
	slices.SortStableFunc(a.standing, func(x, y alarm) int { return y.age - x.age })
	slices.SortStableFunc(a.expired, func(x, y alarm) int { return strings.Compare(x.until+"\x00"+x.ID, y.until+"\x00"+y.ID) })
	slices.SortStableFunc(a.parked, func(x, y alarm) int { return strings.Compare(x.ID, y.ID) })
	return a
}

func standingAlarms(v *View) (r report) {
	a := v.alarms()
	for _, e := range a.expired {
		r.note("park EXPIRED — re-decide: %s was parked until %s, which has passed — extend the park, resolve it, or act on it now. A park is a bounded snooze, not a mute (ISA-18.2): %s", e.ID, e.until, e.Title)
	}
	for _, s := range a.standing {
		if s.over {
			r.note("standing alarm: %s open %d days (> %d-day threshold, ~1 retro-cycle) — resolve or park it: %s", s.ID, s.age, v.StandingAge, s.Title)
		}
	}
	if a.flood {
		r.note("alarm flood: %d active findings (> %d threshold) — the register is drowning; clear before opening more (ISA-18.2)", a.active, v.Flood)
	}
	if n := len(a.undated); n > 0 {
		r.note("alarm COULD-NOT-CHECK: %d finding(s) have an unparseable date (%s) and are counted in NOTHING above — the active count %d and the standing-alarm list are a FLOOR, not a total; fix the date heading(s) to bring them under the alarms", n, strings.Join(a.undated, ", "), a.active)
	}
	return r
}

const triageDays = 3

// intakeDebt is how much of the front door nobody has triaged.
type intakeDebt struct {
	unread                string // why the register could not be read
	waiting, late, oldest int
	oldestID              string
	undated               []string
}

func untriaged(disposition string) bool {
	rest, ok := strings.CutPrefix(strings.TrimSpace(disposition), "new")
	return strings.TrimSpace(disposition) == "" || ok && !startsWordRe.MatchString(rest)
}

var startsWordRe = regexp.MustCompile(`^[\p{L}\p{Nd}]`)

func (v *View) intakeDebt() (d intakeDebt) {
	entries, err := v.anyIntake()
	if err != nil {
		d.unread = err.Error()
	}
	for _, e := range entries {
		if !untriaged(e.Disposition) {
			continue
		}
		d.waiting++
		when, ok := isoDate(strings.TrimSpace(e.Date))
		if !ok {
			d.undated = append(d.undated, fmt.Sprintf("intake entry %s: unparseable date %q — age not computed", e.ID, e.Date))
			continue
		}
		days := int(v.now.Sub(when).Hours() / 24)
		if days > triageDays {
			d.late++
		}
		if d.oldestID == "" || days > d.oldest {
			d.oldestID, d.oldest = e.ID, days
		}
	}
	return d
}

func intakeQueue(v *View) (r report) {
	entries, err := v.anyIntake()
	if err != nil {
		r.note("intake register COULD-NOT-CHECK: %v — the board's intake line reads could-not-check, not a clean front door", err)
		return r
	}
	d := v.intakeDebt()
	if d.late > 0 {
		r.note("intake debt: %d untriaged (%d over %d days, oldest %s at %dd) — triage the front door", d.waiting, d.late, triageDays, d.oldestID, d.oldest)
	}
	r.N = append(r.N, d.undated...)
	split := slices.ContainsFunc(intakeDirs, func(s string) bool {
		info, err := os.Stat(v.path("docs/streams/intake/" + s))
		return err == nil && info.IsDir()
	})
	for _, e := range entries {
		if e.Disposition == "decision-needed" && e.DecisionIssue == "" {
			r.note("intake entry %s: disposition is decision-needed but has no decision-issue — file a needs-decision issue and add 'decision-issue: <NN>' to the frontmatter", e.ID)
		}
		if split && e.Subdir == "" {
			r.note("intake register: %s: file under intake/ root while the disposition-subdir layout is in use — move to intake/<state>/ (issue-loop/15)", e.ID)
		}
		to := strings.Fields(e.ScopedTo)
		if strings.TrimSpace(e.Disposition) != "scoped" || len(to) == 0 || byName(v.streams, to[0]) != nil {
			continue
		}
		when, ok := isoDate(strings.TrimSpace(e.Date))
		if !ok {
			r.note("intake entry %s: unparseable date %q — scoped→%s age not computed", e.ID, e.Date, to[0])
		} else if days := int(v.now.Sub(when).Hours() / 24); days > 7 {
			r.note("scoped-but-unauthored: intake %s scoped → %s for %dd with no docs/streams/%s/README.md — author the stream/brief or re-triage", e.ID, to[0], days, to[0])
		}
	}
	return r
}

var registerLinkRe = regexp.MustCompile(`\[(F-\d+(?:-[a-z])?|I-\d+)\]\(([^)]+)\)`)

// registerLinks checks that a link naming a register entry leads to that entry's own file.
func registerLinks(v *View) (r report) {
	files, _ := v.docFiles()
	for _, f := range files {
		raw, err := v.read(f)
		if err != nil {
			continue
		}
		rel := v.rel(f)
		for _, m := range registerLinkRe.FindAllStringSubmatch(blankFences(string(raw)), -1) {
			id := m[1]
			target, _, _ := strings.Cut(strings.TrimSpace(m[2]), "#")
			if target == "" || strings.HasPrefix(target, "http") {
				continue
			}
			to := filepath.Join(filepath.Dir(f), target)
			var parsed error
			var found string
			switch body, err := v.read(to); {
			case in(filepath.Base(target), "FINDINGS.md", "INTAKE.md"):
				r.note("%s: register reference [%s](%s) links to generated view %s — link the per-entry file under findings/ or intake/ instead", rel, id, target, filepath.Base(target))
				continue
			case to != v.path("docs/streams") && !strings.HasPrefix(to, v.path("docs/streams")+"/"):
				r.prob("%s: register reference [%s](%s) resolves outside docs/streams/, path traversal refused", rel, id, target)
				continue
			case !exists(to):
				r.prob("%s: register reference [%s](%s) points to a file that does not exist", rel, id, target)
				continue
			case strings.Contains(to, "/findings/") && err == nil:
				var e Finding
				e, parsed = readFinding(body)
				found = e.ID
			case strings.Contains(to, "/intake/") && err == nil:
				var e Intake
				e, parsed = readIntake(body)
				found = e.ID
			case strings.Contains(to, "/findings/") || strings.Contains(to, "/intake/"):
				parsed = err
			default:
				r.prob("%s: register reference [%s](%s) targets a file outside findings/ or intake/ — register links must point to their own per-entry file", rel, id, target)
				continue
			}
			switch {
			case parsed != nil:
				r.prob("%s: register reference [%s](%s) targets a file whose frontmatter cannot be parsed: %v", rel, id, target, parsed)
			case found == "":
				r.prob("%s: register reference [%s](%s) targets a register entry with no id: field in frontmatter", rel, id, target)
			case found != id:
				r.prob("%s: register reference [%s](%s) points to entry whose frontmatter id: is %q — link text must equal the entry's id", rel, id, target, found)
			}
		}
	}
	return r.sorted()
}

// rebased is an entry's body with its relative links re-pointed for a view one level up.
func rebased(body, dir string) string {
	lines := strings.Split(body, "\n")
	inFence := false
	for i, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			inFence = !inFence
		} else if !inFence {
			lines[i] = entryLinkRe.ReplaceAllStringFunc(line, func(m string) string {
				to := m[2:]
				if to[0] == '#' || to[0] == '/' || strings.HasPrefix(to, "mailto:") || strings.Contains(to, "://") {
					return m
				}
				file, anchor, found := strings.Cut(to, "#")
				if found {
					anchor = "#" + anchor
				}
				return "](" + path.Join(dir, file) + anchor
			})
		}
	}
	return strings.Join(lines, "\n")
}

// The introductions of the two generated register views, with ~ for a backtick.
const (
	intakeIntro = `# Intake

Append-only front door for raw ideas (brainstorms, "we should…", strategy sessions)
while they are neither rejected nor scoped. Entries are NOT briefs — no waves, no DoD.
An idea becomes work only by becoming a stream (scoping doc + ~author-brief~) or a
brief in an existing stream; flip its disposition to ~scoped → <stream>~ then.
Brainstorming sessions end by writing an entry here, never by creating a new ad-hoc
docs/ directory. Deep strategic questions stay in ~docs/v-next.md~.

Format: heading ~## I-<slug> — YYYY-MM-DD — title~, one paragraph, then a
~Disposition: new | watching | scoped → <stream> | rejected — <why> | decision-needed → issue #NN~ line.
**IDs:** letter-prefixed slugs — ~I-<slug>~ where the slug is
10–20 characters, ~[a-z0-9-]~, derived from the title (example: ~I-model-mix-tiers~).
Older entries use numeric IDs (~I-01~) — those are frozen legacy and remain valid.
New entries must use the slug form; a numeric ID on a new entry triggers a lint PROBLEM.
**Tamper-wire:** sequential IDs carried a contiguity check to detect deletions — slugs
trade contiguity for no-collision parallel write. Entry-file deletion is PR-diff-visible,
this view is single-writer on main (a deletion shows as a view diff in the regen commit),
and the tombstone rule (amend disposition to ~rejected~, never delete the file) stays.

**This register's source of truth is the per-entry files under
~docs/streams/intake/~.** This ~.md~ file is a generated view (single-writer,
main CI only — same discipline as ~STATUS.md~). Do not edit it by hand.
Deleting an entry file is a tombstone-not-delete violation and trips ~--lint~.

`
	findingsIntro = `# Findings

Append-only log of knowledge that invalidates or updates existing briefs. Each entry
names the briefs it affects; statusgen flags affected briefs ⚠ stale-knowledge (and
excludes them from Next-up) until the finding is ~Resolved: yes~. Resolve a finding by
updating the affected brief/README to reflect it, then flipping the flag.

Format: each entry is a per-entry file under ~docs/streams/findings/~ with YAML
frontmatter (id, date, title, affects, ack, resolved) and a body paragraph.
An accepted-deferred finding may be **parked** (bounded shelving, ISA-18.2): add
~parked-until~ (a bounded YYYY-MM-DD expiry), ~parked-by~ (~human:<name>~ authority),
and ~parked-reason~ together — all three required. A park is a snooze, not a mute:
it suppresses the standing alarm only until ~parked-until~, then re-annunciates louder.
**IDs:** letter-prefixed slugs — ~F-<slug>~ where the slug is
10–20 characters, ~[a-z0-9-]~, derived from the title (example: ~F-ws-token-expiry~).
Older entries use numeric IDs (~F-01~) — those are frozen legacy and remain valid.
New entries must use the slug form; a numeric ID on a new entry triggers a lint PROBLEM.
**Tamper-wire:** sequential IDs carried a contiguity check to detect deletions — slugs
trade contiguity for no-collision parallel write. Entry-file deletion is PR-diff-visible,
this view is single-writer on main (a deletion shows as a view diff in the regen commit),
and the tombstone rule (amend ~resolved: yes~, never delete the file) stays.

This ~.md~ file is a generated view (single-writer, main CI only — same discipline as
~STATUS.md~). Do not edit it by hand. Deleting an entry file is a
tombstone-not-delete violation and trips ~--lint~.

`
)

func ticks(s string) string { return strings.ReplaceAll(s, "~", "`") }

// viewEntry opens an entry of a register view.
func viewEntry(b *strings.Builder, level, id, date, title, body, dir string) {
	fmt.Fprintf(b, "%s %s — %s — %s\n", level, id, date, title)
	if body != "" {
		b.WriteString("\n" + rebased(body, dir) + "\n")
	}
}

// intakeView is INTAKE.md, or "" when there is no per-entry register to render.
func (v *View) intakeView() string {
	return once(v, "intake view", func() string {
		entries, err := v.intakeEntries()
		if err != nil || len(entries) == 0 {
			return ""
		}
		var queue, rest strings.Builder
		for _, e := range entries {
			b, level, disposition := &rest, "##", e.Disposition
			switch {
			case disposition == "decision-needed":
				b, level = &queue, "###"
				if e.DecisionIssue != "" {
					disposition += " → issue #" + e.DecisionIssue
				}
			case disposition == "scoped" && e.ScopedTo != "":
				disposition += " → " + e.ScopedTo
			case disposition == "rejected" && e.Why != "":
				disposition += " — " + e.Why
			}
			viewEntry(b, level, e.ID, e.Date, e.Title, e.Body, path.Join("intake", e.Subdir))
			fmt.Fprintf(b, "\nDisposition: %s\n\n", disposition)
		}
		head := ticks(intakeIntro)
		if queue.Len() > 0 {
			head += "## Decision queue — waiting on a human\n\n" + ticks(`Entries flagged ~decision-needed~ — decisions routed through the single
~needs-decision~ GitHub issue queue. Each entry must link
its decision issue below; this section is a pointer into that queue, not a
second decision queue.

`)
		}
		return head + queue.String() + rest.String()
	})
}

func (v *View) findingsView() string {
	return once(v, "findings view", func() string {
		if len(v.findings) == 0 {
			return ""
		}
		var b strings.Builder
		b.WriteString(ticks(findingsIntro))
		for _, f := range v.findings {
			viewEntry(&b, "##", f.ID, f.Date, f.Title, f.Body, "findings")
			if len(f.Affects) > 0 {
				b.WriteString("\nAffects: " + strings.Join(f.Affects, ", ") + "\n")
			}
			if f.Ack != "" {
				b.WriteString("Ack: " + f.Ack + "\n")
			}
			b.WriteString("Resolved: " + map[bool]string{true: "yes", false: "no"}[f.Resolved] + "\n")
			if until, by, reason := f.park(); until+by+reason != "" {
				fmt.Fprintf(&b, "Parked-until: %s\nParked-by: %s\nParked-reason: %s\n", until, by, reason)
			}
			b.WriteString("\n")
		}
		return b.String()
	})
}
