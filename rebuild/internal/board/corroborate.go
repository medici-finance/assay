package board

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"gopkg.in/yaml.v3"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
)

// Corroboration: a human named in a pull request as having reviewed, decided, authorised or accepted something must have
// left a trace of their own on the forge.

const (
	corroborated   = "CORROBORATED"
	uncorroborated = "MISSING-CORROBORATION"
	preExisting    = "PRE-EXISTING"
	uncheckable    = "COULD-NOT-CHECK"
	anyHuman       = "<name>" // stands where a decision record names nobody
	findingsDir    = "docs/streams/findings/"
	decisionsDir   = "docs/streams/decisions/"
)

type pullFile struct {
	Name  string `json:"filename"`
	Was   string `json:"previous_filename"`
	Patch string `json:"patch"`
}

type ghAuthor struct {
	Login string `json:"login"`
}

type ghReview struct {
	Author ghAuthor `json:"author"`
	State  string   `json:"state"`
	ID     string   `json:"id"`
}

type ghComment struct {
	Author ghAuthor `json:"author"`
	Body   string   `json:"body"`
	URL    string   `json:"url"`
}

type pullTalk struct {
	Reviews  []ghReview  `json:"reviews"`
	Comments []ghComment `json:"comments"`
}

type pullRequest struct {
	v     *View
	repo  string
	n     int
	files []pullFile
	base  *string
	said  *pullTalk
	local *localPull // the change is read from this repository's own objects, not from the forge
}

func (v *View) pullRequest(repo string, n int) (*pullRequest, error) {
	p := &pullRequest{v: v, repo: repo, n: n}
	out, err := ghQuota("core", "api", "--paginate", "--slurp", fmt.Sprintf("repos/%s/pulls/%d/files", repo, n))
	if err != nil {
		return nil, fmt.Errorf("gh api pulls/%d/files: %w", n, err)
	}
	var pages [][]pullFile
	if err := json.Unmarshal(out, &pages); err != nil {
		return nil, fmt.Errorf("unmarshal PR %d files: %w", n, oldNames(err))
	}
	p.files = slices.Concat(pages...)
	return p, nil
}

// count is how many files the forge says the pull request changes.
func (p *pullRequest) count() (int, error) {
	out, err := ghQuota("core", "api", fmt.Sprintf("repos/%s/pulls/%d", p.repo, p.n), "--jq", ".changed_files")
	if err != nil {
		return 0, fmt.Errorf("gh api pulls/%d: %w", p.n, err)
	}
	said := strings.TrimSpace(string(out))
	n, err := strconv.Atoi(said)
	if err != nil {
		return 0, fmt.Errorf("PR %d changed_files %q: %w", p.n, said, err)
	}
	return n, nil
}

func (p *pullRequest) mergeBase() string {
	if p.base == nil {
		base := ""
		out, err := ghQuota("graphql", "pr", "view", strconv.Itoa(p.n), "--repo", p.repo, "--json", "baseRefName", "-q", ".baseRefName")
		if ref := strings.TrimSpace(string(out)); err == nil && ref != "" {
			base = p.v.git.mergeBase("refs/remotes/origin/" + ref)
		}
		p.base = &base
	}
	return *p.base
}

func (p *pullRequest) talk() (*pullTalk, error) {
	if p.said == nil {
		out, err := ghQuota("graphql", "pr", "view", strconv.Itoa(p.n), "--repo", p.repo, "--json", "reviews,comments")
		if err != nil {
			return nil, fmt.Errorf("gh pr view %d --json reviews,comments: %w", p.n, err)
		}
		var said pullTalk
		if err := json.Unmarshal(out, &said); err != nil {
			return nil, fmt.Errorf("unmarshal PR %d data: %w", p.n, oldNames(err))
		}
		p.said = &said
	}
	return p.said, nil
}

func (p *pullRequest) wellNamed() error {
	control := func(s string) bool { return strings.ContainsFunc(s, unicode.IsControl) }
	for i, f := range p.files {
		if f.Name == "" || control(f.Name) {
			return fmt.Errorf("PR file %d has an empty filename or a control character in its filename", i+1)
		}
		if control(f.Was) {
			return fmt.Errorf("PR file %d has a control character in its previous filename", i+1)
		}
	}
	return nil
}

var sourceExts = strings.Fields(".go .sh .bash .zsh .ps1 .py .js .mjs .cjs .ts .rb .rs")

// unclaimed is why a line of a file, though it reads like a stamp, claims nothing; "" when it does claim.
func unclaimed(file, line string) string {
	base := path.Base(file)
	ext := strings.ToLower(path.Ext(base))
	if stem := strings.TrimSuffix(base, path.Ext(base)); in(ext, sourceExts...) {
		for _, end := range []string{"_test", ".test"} {
			if strings.HasSuffix(strings.ToLower(stem), end) && len(stem) > len(end) {
				return fmt.Sprintf("test source (*%s%s): no stamp reader parses it", end, ext)
			}
		}
	}
	if in(ext, ".yml", ".yaml") && strings.HasPrefix(strings.TrimLeft(line, " \t"), "#") {
		return "YAML # line: no stamp reader parses YAML"
	}
	return ""
}

// added are the lines the file gains, and the ones a committed patch quotes as removed, which claim nothing.
// at is where in the patch each of the first stands.
func (p *pullRequest) added(f pullFile) (lines, quoted []string, at []int) {
	if strings.HasPrefix(f.Name, "docs/streams/education/assay-tutorial-skeleton/") || p.fixture(f.Name) {
		return nil, nil, nil
	}
	isPatch, inHunk := in(strings.ToLower(path.Ext(f.Name)), ".patch", ".diff"), false
	for i, line := range strings.Split(f.Patch, "\n") {
		text, plus := strings.CutPrefix(strings.TrimRight(line, "\r"), "+")
		if !plus {
			continue
		}
		switch {
		case !isPatch:
		case strings.HasPrefix(text, "@@"):
			inHunk = true
		case !inHunk || text == "" || !strings.Contains(" +-\\", text[:1]):
			inHunk = false
		case text[0] == '-':
			quoted = append(quoted, text)
			continue
		}
		lines, at = append(lines, text), append(at, i)
	}
	return lines, quoted, at
}

func (p *pullRequest) fixture(rel string) bool {
	if p.local != nil {
		return fixtureUnder(rel, p.local.marked)
	}
	return p.v.fixturePath(rel)
}

// unrelayed drops "on-behalf-of human:" before a principal the roster knows, so that a relay is no stamp of theirs.
func (c *Config) unrelayed(s string) string {
	return relayRe.ReplaceAllStringFunc(s, func(m string) string {
		who := relayRe.FindStringSubmatch(m)[1]
		if len(who) <= 39 && forgeLoginRe.MatchString(who) {
			for name, login := range c.HumanLogins {
				if strings.EqualFold(login, who) || strings.EqualFold(name, who) {
					return who
				}
			}
		}
		return m
	})
}

var (
	forgeLoginRe = regexp.MustCompile(`^[0-9A-Za-z]+(?:-[0-9A-Za-z]+)*$`)
	looseStampRe = regexp.MustCompile(`(?:^|[^0-9A-Za-z_-])human:(\S+)`)
	rowLinkRe    = regexp.MustCompile(`\]\(brief-([0-9]+)`)
)

// strangeNames are stamps whose name opens with a letter outside ASCII, which could pass for a known name.
func strangeNames(s string) (names []string) {
	for _, m := range looseStampRe.FindAllStringSubmatch(s, -1) {
		if r, _ := utf8.DecodeRuneInString(m[1]); r != utf8.RuneError && r >= utf8.RuneSelf && unicode.IsLetter(r) {
			names = append(names, strings.ToLower(m[1]))
		}
	}
	return names
}

// stampCell is where in a board's table a stamp stands.
type stampCell struct {
	brief, header, text string
	column              int
}

type stamp struct {
	name, file string
	cells      []stampCell
	loose      bool // somewhere else than in a brief's row
	old        bool
	lines      []int // which of the added lines carry it
}

func tableCells(line string) []string {
	line = strings.TrimSpace(line)
	if !strings.HasPrefix(line, "|") {
		return nil
	}
	return strings.Split(strings.TrimSuffix(line[1:], "|"), "|")
}

func rowBrief(line string) string {
	cells := tableCells(line)
	if len(cells) < 6 {
		return ""
	}
	if m := rowLinkRe.FindStringSubmatch(line); m != nil {
		return m[1]
	}
	if first := strings.TrimSpace(cells[0]); digitsRe.MatchString(first) {
		return first
	}
	return ""
}

// boardHead are the columns of a board's table, or nil when the line is not its header.
func boardHead(line string) []string {
	cells := tableCells(line)
	for i := range cells {
		cells[i] = strings.TrimSpace(cells[i])
	}
	if len(cells) < 6 || rowBrief(line) != "" || !slices.ContainsFunc(cells, func(c string) bool { return strings.EqualFold(c, "Reviewed") }) {
		return nil
	}
	return cells
}

func (v *View) stampsIn(file string, lines []string) (stamps []*stamp) {
	add := func(name string, line int, cell *stampCell) {
		at := slices.IndexFunc(stamps, func(s *stamp) bool { return s.name == name })
		if at < 0 {
			at, stamps = len(stamps), append(stamps, &stamp{name: name, file: file})
		}
		if s := stamps[at]; !slices.Contains(s.lines, line) {
			s.lines = append(s.lines, line)
		}
		if cell == nil {
			stamps[at].loose = true
		} else {
			stamps[at].cells = append(stamps[at].cells, *cell)
		}
	}
	var head []string
	for i, line := range lines {
		if unclaimed(file, line) != "" {
			continue
		}
		if h := boardHead(line); h != nil {
			head = h
		}
		brief, scan := rowBrief(line), v.cfg.unrelayed(line)
		cells, scanned := tableCells(line), tableCells(scan)
		for _, m := range humanStampRe.FindAllStringSubmatch(scan, -1) {
			name := strings.ToLower(m[1])
			at := slices.IndexFunc(scanned, func(c string) bool { return strings.Contains(strings.ToLower(c), "human:"+name) })
			if brief == "" || at < 0 {
				add(name, i, nil)
				continue
			}
			cell := stampCell{brief: brief, text: scanned[at], column: at}
			if at < len(cells) {
				cell.text = cells[at]
			}
			if at < len(head) {
				cell.header = head[at]
			}
			add(name, i, &cell)
		}
		for _, name := range strangeNames(scan) {
			add(name, i, nil)
		}
	}
	return stamps
}

// atBase is a file as the change's base has it.
func (p *pullRequest) atBase(file string) (string, bool) {
	if p.local != nil {
		text, err := p.local.repo.FileAt(p.local.base, file)
		return text, err == nil
	}
	base := p.mergeBase()
	if base == "" {
		return "", false
	}
	raw, err := p.v.git.show(base, file)
	return string(raw), err == nil
}

// markOld finds the stamps that the same briefs' rows already carried at the base.
func (p *pullRequest) markOld(stamps []*stamp) {
	type board struct {
		rows map[string]string
		head map[string]int
	}
	read := map[string]board{}
	for _, s := range stamps {
		if s.loose {
			continue
		}
		b, done := read[s.file]
		if !done {
			if raw, ok := p.atBase(s.file); ok {
				b = board{rows: map[string]string{}}
				for line := range strings.SplitSeq(strings.ReplaceAll(raw, "\r\n", "\n"), "\n") {
					if brief := rowBrief(line); brief != "" {
						b.rows[brief] = line
					} else if head := boardHead(line); head != nil && b.head == nil {
						b.head = map[string]int{}
						for i, c := range head {
							b.head[strings.ToLower(c)] = i
						}
					}
				}
			}
			read[s.file] = b
		}
		s.old = len(s.cells) > 0 && !slices.ContainsFunc(s.cells, func(c stampCell) bool {
			row, at := tableCells(b.rows[c.brief]), c.column
			if b.head != nil && c.header != "" {
				var ok bool
				if at, ok = b.head[strings.ToLower(c.header)]; !ok {
					return true
				}
			}
			return at >= len(row) || strings.TrimSpace(row[at]) != strings.TrimSpace(c.text)
		})
	}
}

func decisionPath(p string) bool {
	name, ok := strings.CutPrefix(p, decisionsDir)
	return ok && !strings.Contains(name, "/") && strings.HasSuffix(name, ".md") && name != "README.md"
}

// decisionAsk reads who a decision record says decided, and the ruling it links.
func (v *View) decisionAsk(file string) rulingAsk {
	raw, err := os.ReadFile(filepath.Join(v.root, filepath.FromSlash(file)))
	return readAsk(file, string(raw), err)
}

func readAsk(file, text string, err error) rulingAsk {
	ask := rulingAsk{file: file}
	var front string
	if err == nil {
		front, _, err = briefdoc.Split(text)
	}
	var d Decision
	if err == nil {
		err = yaml.Unmarshal([]byte(front), &d)
	}
	if err != nil {
		ask.unread = err.Error()
		return ask
	}
	if id := strings.TrimSpace(d.ID); decisionIDRe.MatchString(id) {
		ask.id = id
	}
	ask.link = d.Ruling
	for _, m := range humanStampRe.FindAllStringSubmatch(d.DecidedBy, -1) {
		addOnce(&ask.names, strings.ToLower(m[1]))
	}
	return ask
}

// citing are the briefs whose design is this decision.
func (v *View) citing(id string) (briefs []string) {
	if id == "" {
		return nil
	}
	for _, pattern := range []string{"brief-*.md", "done/brief-*.md"} {
		paths, _ := filepath.Glob(v.path("docs/streams/*/" + pattern))
		for _, p := range paths {
			m := numberRe.FindStringSubmatch(filepath.Base(p))
			if bf, err := v.brief(p); m == nil || err != nil || bf == nil || strings.TrimSpace(bf.Design) != id {
				continue
			}
			stream, _, _ := strings.Cut(strings.TrimPrefix(v.rel(p), "docs/streams/"), "/")
			briefs = append(briefs, stream+"/"+m[1])
		}
	}
	slices.Sort(briefs)
	return briefs
}

func (v *View) markerAliases(repo string) []string {
	reg, err := v.aliases()
	if err != nil {
		fmt.Fprintf(os.Stderr, "statusgen --corroborate: could-not-check: alias registry unreadable, decision-gate markers are matched by repository name only: %v\n", err)
	}
	return reg.names(repo)
}

// askForRecord completes the claim of a decision record with the issues it may be ruled on in.
func (v *View) askForRecord(ask *rulingAsk, repo string, aliases []string) {
	id, citing := ask.id, v.citing(ask.id)
	ask.what = id + " or for a brief whose design: cites it"
	ask.asks = func(issue string) bool { return asksForRecord(issue, id, repo, aliases, citing) }
}

func (v *View) recordRulings(repo string, asks []rulingAsk) map[string]rulingFound {
	r, found := v.rulings(repo), map[string]rulingFound{}
	r.github()
	aliases := v.markerAliases(repo)
	for _, ask := range asks {
		if ask.unread == "" && strings.TrimSpace(ask.link) != "" {
			fmt.Fprintf(os.Stderr, "statusgen --corroborate: resolving ruling link %s for %s\n", strings.TrimSpace(ask.link), ask.file)
		}
		v.askForRecord(&ask, repo, aliases)
		found[ask.file] = r.find(ask)
	}
	return found
}

// claims are the stamps the pull request adds, with one for each human a decision record it touches names.
func (p *pullRequest) claims() (stamps []*stamp, asks []rulingAsk) {
	for _, f := range p.files {
		lines, _, at := p.added(f)
		for _, s := range p.v.stampsIn(f.Name, lines) {
			for i, line := range s.lines {
				s.lines[i] = at[line]
			}
			stamps = append(stamps, s)
		}
		switch {
		case len(lines) == 0 || !decisionPath(f.Name):
		case p.local != nil:
			text, err := p.local.repo.FileAt(p.local.head, f.Name)
			asks = append(asks, readAsk(f.Name, text, err))
		default:
			asks = append(asks, p.v.decisionAsk(f.Name))
		}
	}
	for _, ask := range asks {
		names := ask.names
		if len(names) == 0 {
			names = []string{anyHuman}
		}
		for _, n := range names {
			if !slices.ContainsFunc(stamps, func(s *stamp) bool { return s.name == n && s.file == ask.file }) {
				stamps = append(stamps, &stamp{name: n, file: ask.file, loose: true})
			}
		}
	}
	return stamps, asks
}

// ruled judges a stamp in a decision record by the record's ruling link.
func (s *stamp) ruled(f rulingFound) (verdict, evidence string) {
	if f.stands() {
		own := s.name == f.name && f.name != ""
		if s.name == anyHuman {
			own = len(f.names) == 0
		}
		if own {
			return corroborated, fmt.Sprintf("ruling comment by %s (mapped human %q) on this record's decision issue: %s", shownLogin(f.author), f.name, f.detail)
		}
		return uncorroborated, fmt.Sprintf("ruling %s: the ruling comment %s is by %s (mapped human %q), but decided-by also names human:%s — a ruling link corroborates only the human who wrote it (registers-v1 §7.5)", rulingWrongAuthor, f.detail, f.author, shownLogin(f.name), s.name)
	}
	if !f.linked {
		f.reason, f.detail = rulingUnratified, "decided-by names no real human and the record carries no ruling: link — neither a real name corroborated on the PR nor a resolvable ruling (registers-v1 §7.5)"
	}
	return uncorroborated, fmt.Sprintf("ruling %s: %s", f.reason, f.detail)
}

// judge looks for the stamped human's own act on the pull request, or on the issue that asked them.
func (p *pullRequest) judge(s *stamp, said *pullTalk, closed map[string][]closedGate) (verdict, evidence string) {
	login, known := p.v.cfg.humanLogin(s.name)
	if !known {
		return uncorroborated, fmt.Sprintf("name %q has no mapping in %s — no GitHub login to check", s.name, envHumans)
	}
	for _, r := range said.Reviews {
		if strings.EqualFold(r.Author.Login, login) && r.State == "APPROVED" {
			return corroborated, fmt.Sprintf("APPROVED review by %s: https://github.com/%s/pull/%d#pullrequestreview-%s", shownLogin(login), p.repo, p.n, r.ID)
		}
	}
	for _, c := range said.Comments {
		if strings.EqualFold(c.Author.Login, login) && approves(c.Body) {
			return corroborated, fmt.Sprintf("approval comment by %s: %s", shownLogin(login), c.URL)
		}
	}
	if marker, bless := gateAnchor(s.file), p.v.cfg.BlessLogin; marker != "" && bless != "" {
		for _, g := range closed[s.file] {
			if strings.EqualFold(g.closer, bless) && strings.Contains(g.body, marker) {
				return corroborated, fmt.Sprintf("needs-decision issue %s closed by the blessed human %s and carrying the per-brief marker %q (the house tracker's ruling)",
					g.ref, bless, marker)
			}
		}
	}
	return uncorroborated, fmt.Sprintf("no APPROVED review or explicit approval comment from %s on PR #%d", shownLogin(login), p.n)
}

// gateAnchor is the marker that ties a decision issue to a brief or a decision record.
func gateAnchor(file string) string {
	base := path.Base(file)
	if m := numberRe.FindStringSubmatch(base); m != nil {
		return "<!-- decision-gate: " + path.Base(path.Dir(file)) + "/" + m[1] + " -->"
	}
	if id, ok := strings.CutSuffix(base, ".md"); ok && decisionIDRe.MatchString(id) {
		return "<!-- decision-gate: " + id + " -->"
	}
	return ""
}

type closedGate struct{ ref, closer, body string }

// closedGates reads the issues that the stamped briefs and decision records mention.
func (p *pullRequest) closedGates(stamps []*stamp) map[string][]closedGate {
	links, read := map[string][]closedGate{}, map[string]*closedGate{}
	seen := map[string]bool{}
	for _, s := range stamps {
		if seen[s.file] || gateAnchor(s.file) == "" {
			continue
		}
		seen[s.file] = true
		raw, _ := os.ReadFile(p.v.path(s.file))
		var refs []string
		for line := range strings.SplitSeq(string(raw), "\n") {
			for _, re := range []*regexp.Regexp{citedRefRe, citedURLRe, citedBareRe} {
				for _, m := range re.FindAllStringSubmatch(line, -1) {
					if repo, n := citedIn(m); n > 0 {
						addOnce(&refs, fmt.Sprintf("%s#%d", either(repo, p.repo), n))
					}
				}
			}
		}
		for _, ref := range refs {
			g, done := read[ref]
			if !done {
				g = readClosedGate(ref)
				read[ref] = g
			}
			if g != nil {
				links[s.file] = append(links[s.file], *g)
			}
		}
	}
	return links
}

func readClosedGate(ref string) *closedGate {
	repo, n, _ := strings.Cut(ref, "#")
	out, err := gh("api", fmt.Sprintf("repos/%s/issues/%s", repo, n)).Output()
	var got struct {
		State    string
		Body     string
		ClosedBy struct{ Login string } `json:"closed_by"`
	}
	if err != nil || json.Unmarshal(out, &got) != nil {
		return nil
	}
	if !strings.EqualFold(got.State, "closed") {
		got.ClosedBy.Login = ""
	}
	return &closedGate{ref, got.ClosedBy.Login, got.Body}
}

func either(a, b string) string {
	if a == "" {
		return b
	}
	return a
}

type moveVerdict struct{ rel, moves, verdict, evidence string }

func registerEntry(p string) bool {
	name, ok := strings.CutPrefix(p, findingsDir)
	return ok && strings.HasSuffix(name, ".md") && !strings.Contains(name, "/")
}

// findingMoves judges what the pull request takes from the findings register. An error stops the run.
func (p *pullRequest) findingMoves() ([]moveVerdict, error) {
	const closed = " — fail-closed (statusgen/06 §B)"
	unknown := func(moves, format string, a ...any) ([]moveVerdict, error) {
		return []moveVerdict{{fmt.Sprintf("PR #%d", p.n), moves, uncorroborated, fmt.Sprintf(format, a...)}}, nil
	}
	var touched []string
	for _, f := range p.files {
		for _, name := range []string{f.Name, f.Was} {
			if registerEntry(name) {
				addOnce(&touched, name)
			}
		}
	}
	slices.Sort(touched)
	base := p.mergeBase()
	if base == "" {
		if len(touched) > 0 {
			return unknown("touches "+strings.Join(touched, ", "), "the PR merge-base could not be resolved, so the findings-register transitions this PR makes "+
				"cannot be evaluated"+closed+"; the exact ref refs/remotes/origin/<base> must exist (fetch the base branch, fetch-depth: 0) and share history with HEAD; re-run")
		}
		n, err := p.count()
		if err != nil {
			return unknown("register touch unknown", "the PR merge-base (refs/remotes/origin/<base>) could not be resolved and the forge's changed-file count could not be read (%v), "+
				"so a file listing that names no findings entry cannot be shown complete"+closed, err)
		}
		if n != len(p.files) {
			return unknown("register touch unknown", "the PR merge-base could not be resolved and the forge listed %d of the PR's %d changed files, "+
				"so a truncated listing cannot show the PR leaves docs/streams/findings/ untouched"+closed+"; "+
				"the exact ref refs/remotes/origin/<base> must exist (fetch the base branch, fetch-depth: 0); re-run", len(p.files), n)
		}
		return nil, nil
	}
	top, err := p.v.top()
	if err != nil {
		return unknown("register touch unknown", "the repository top level could not be resolved (%v), so the findings register cannot be located"+closed, err)
	}
	const unjudged = ", so the merge-base cannot be the PR's base and the findings-register transitions this PR makes cannot be evaluated" + closed
	if len(p.files) > 0 {
		if same, err := top.matches(base); err != nil {
			return unknown("register touch unknown", "the working tree could not be compared with the PR merge-base (%v)"+unjudged, err)
		} else if same {
			return unknown("register touch unknown", "the working tree is identical to the resolved merge-base %s while the forge lists %d changed file(s)"+unjudged, base, len(p.files))
		}
	}
	out, err := top.git.run("diff", "--name-only", "--no-renames", "-z", base, "--", findingsDir)
	if err != nil {
		return unknown("register touch unknown", "the working tree could not be compared with the PR merge-base (%v), so the findings-register "+
			"transitions this PR makes cannot be evaluated"+closed, fmt.Errorf("git diff %s -- %s: %w", base, findingsDir, err))
	}
	for name := range strings.SplitSeq(out, "\x00") {
		if registerEntry(name) {
			addOnce(&touched, name)
		}
	}
	slices.Sort(touched)
	if len(touched) == 0 {
		return nil, nil
	}
	var vs []moveVerdict
	for _, rel := range touched {
		raw, err := os.ReadFile(top.path(rel))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		why := "cannot be read"
		if err == nil {
			_, err = readFinding(raw)
			why = "does not parse"
		}
		if err != nil {
			vs = append(vs, moveVerdict{rel, "", uncorroborated, fmt.Sprintf("entry %s (%v) — its field transitions cannot be evaluated, fail-closed", why, err)})
		}
	}
	for _, m := range top.findingMoves(base) {
		said, err := p.talk()
		if err != nil {
			return nil, err
		}
		vs = append(vs, p.judgeMove(m, said))
	}
	return vs, nil
}

func (p *pullRequest) judgeMove(m findingMove, said *pullTalk) moveVerdict {
	var evidence, missing []string
	if m.late != "" {
		missing = append(missing, fmt.Sprintf("park beyond the %d-day horizon: %s — no approval can authorize it", parkDays, m.late))
	}
	for _, need := range []struct {
		moves []string
		key   string
	}{{m.lost, "authorized-by"}, {m.park, "parked-by"}} {
		if len(need.moves) == 0 {
			continue
		}
		moves, names := strings.Join(need.moves, "; "), stampedHumans(m.raw, need.key)
		if len(names) == 0 {
			missing = append(missing, fmt.Sprintf("%s: no human:<name> under %s — nobody authorized it", moves, need.key))
			continue
		}
		var why []string
		for _, n := range names {
			verdict, said := p.judge(&stamp{name: n, file: m.rel}, said, nil)
			if verdict == corroborated {
				evidence, why = append(evidence, fmt.Sprintf("human:%s — %s", n, said)), nil
				break
			}
			why = append(why, fmt.Sprintf("human:%s: %s", n, said))
		}
		if why != nil {
			missing = append(missing, moves+": "+strings.Join(why, "; "))
		}
	}
	v := moveVerdict{m.rel, strings.Join(slices.Concat(m.lost, m.park), "; "), corroborated, strings.Join(evidence, " | ")}
	if len(missing) > 0 {
		v.verdict, v.evidence = uncorroborated, strings.Join(missing, " | ")
	}
	return v
}

// notClaims lists what reads like a claim but stands where none is made.
func (p *pullRequest) notClaims() (out []string) {
	names := func(line string) (names []string) {
		line = p.v.cfg.unrelayed(line)
		for _, m := range humanStampRe.FindAllStringSubmatch(line, -1) {
			names = append(names, strings.ToLower(m[1]))
		}
		return append(names, strangeNames(line)...)
	}
	const removed = "removed (-) side of a diff embedded in a committed patch file"
	for _, f := range p.files {
		_, quoted, _ := p.added(f)
		for _, line := range quoted {
			for _, n := range names(line) {
				addOnce(&out, fmt.Sprintf("human:%s in %s NOT-A-CLAIM — %s", n, f.Name, removed))
			}
			for _, c := range p.v.citationsIn(f.Name, line) {
				addOnce(&out, fmt.Sprintf("citation of %s in %s NOT-A-CLAIM — %s", c.name, f.Name, removed))
			}
		}
	}
	for _, f := range p.files {
		lines, _, _ := p.added(f)
		for _, line := range lines {
			if why := unclaimed(f.Name, line); why != "" {
				for _, n := range names(line) {
					addOnce(&out, fmt.Sprintf("human:%s in %s NOT-A-CLAIM — %s", n, f.Name, why))
				}
			}
		}
	}
	return out
}

func (v *View) originOnGitHub() string {
	repo := repoOn(v.git.line("remote", "get-url", "origin"), "github.com")
	if !repoSlugRe.MatchString(repo) {
		return ""
	}
	return repo
}

// Corroborate judges what pull requests, checked out in the working directory, claim of named humans.
func (v *View) Corroborate(prs string) int {
	stage("corroborate")
	defer stage("")
	v = NewView(".", v.cfg, v.Options)
	if prs == "" {
		return failed(2, errors.New("--corroborate requires at least one PR number (comma-separated)"))
	}
	repo := v.originOnGitHub()
	if repo == "" {
		return failed(1, errors.New("cannot determine GitHub repo from git remote origin: "+plainOrigin("github.com")))
	}
	v.tellFixtures()
	var stamps, moves, cited, unclaims []string
	var gates []gateVerdict
	owing := false
	tell := func(to *[]string, line, verdict string) {
		*to = append(*to, line)
		owing = owing || verdict == uncorroborated
	}
	for raw := range strings.SplitSeq(prs, ",") {
		if raw = strings.TrimSpace(raw); raw == "" {
			continue
		}
		var n int
		if _, err := fmt.Sscanf(raw, "%d", &n); err != nil {
			return failed(2, fmt.Errorf("invalid PR number %q", raw))
		}
		stop := func(err error) int { return failed(1, fmt.Errorf("PR #%d: %w", n, err)) }
		p, err := v.pullRequest(repo, n)
		if err == nil {
			err = p.wellNamed()
		}
		if err != nil {
			return stop(err)
		}
		claims, asks := p.claims()
		var found map[string]rulingFound
		if len(asks) > 0 {
			found = v.recordRulings(repo, asks)
		}
		if len(claims) == 0 {
			fmt.Printf("PR #%d: no human:<name> stamps found in diff — clean\n", n)
		} else {
			said, err := p.talk()
			if err != nil {
				return stop(err)
			}
			closed := p.closedGates(claims)
			p.markOld(claims)
			for _, s := range claims {
				var verdict, evidence string
				if f := found[s.file]; s.name == anyHuman || f.linked && slices.Contains(f.names, s.name) {
					verdict, evidence = s.ruled(f)
				} else if s.old {
					verdict, evidence = preExisting, "Reviewed cell is byte-identical to this brief's row at the PR merge-base — pre-existing stamp, corroborated on its original PR; this diff only re-renders the row"
				} else {
					verdict, evidence = p.judge(s, said, closed)
				}
				tell(&stamps, fmt.Sprintf("human:%s in %s %s — %s", s.name, s.file, verdict, evidence), verdict)
			}
		}
		took, err := p.findingMoves()
		if err != nil {
			return stop(err)
		}
		for _, m := range took {
			tell(&moves, fmt.Sprintf("register %s [%s] %s — %s", oneLine(m.rel), oneLine(m.moves), m.verdict, oneLine(m.evidence)), m.verdict)
		}
		for _, g := range p.gateOf() {
			g.board = fmt.Sprintf("PR #%d: %s", n, g.board)
			gates, owing = append(gates, g), owing || g.refused
		}
		unclaims = append(unclaims, p.notClaims()...)
		for _, c := range p.citations() {
			tell(&cited, fmt.Sprintf("citation of %s in %s %s — %s", c.name, c.source, c.verdict, c.evidence), c.verdict)
		}
	}
	list := func(head string, lines []string) {
		if len(lines) > 0 {
			fmt.Println("\n" + head + strings.Join(lines, "\n"))
		}
	}
	fmt.Print(stampScope)
	for _, l := range stamps {
		fmt.Println(l)
	}
	if len(stamps) == 0 {
		fmt.Println("(no stamps found across all PRs)")
	}
	if owing {
		fmt.Print(approvalPhrases)
	}
	list(fmt.Sprintf(moveScope, parkDays), moves)
	if len(gates) > 0 {
		fmt.Println()
		printGate(gates)
	}
	list(citationScope, cited)
	list("# quoted notation — NOT read as a claim (no verdict, listed for review)\n", unclaims)
	if owing {
		return 1
	}
	return 0
}

const (
	stampScope = `# human-stamp corroboration
# Scope: verifies the named human ACTED on the PR (APPROVED review
# or explicit approval comment from their own GitHub account).
# Cannot verify they actually executed a deferred live check —
# that remains what the sign-off MEANS.
# A design-decision record (docs/streams/decisions/DR-*.md) this PR adds or
# edits is also gated on its decided-by: a ruling: link must resolve to a
# mapped human's comment on the record's decision issue, and a placeholder
# decided-by with no such link is MISSING (registers-v1 §7.5).

`
	moveScope = `# findings-register transitions
# Scope: every caution-removing move of a finding's resolved/affects/ack/
# parked-until since the PR merge-base needs a human named in the entry's
# authorizing key (authorized-by; for a park, parked-by only) to have
# ACTED on this PR — whether or not this PR wrote that key. A park set or
# extended more than %d days past its commit is MISSING whoever approved it.

`
	citationScope = `# human-acceptance / human-ruling citations
# Scope: a claim in tracked prose or a commit message that a configured
# human ACCEPTED or RULED ON something must be backed by a comment or
# review authored by that human on the cited issue/PR (>=1 hit). An
# unlinked claim, or one with no such artifact, is fabricated authority.

`
)

// tellFixtures names the directories whose stamps are not read.
func (v *View) tellFixtures() {
	r := fixtureCorpora(v)
	for _, n := range r.N {
		fmt.Fprintln(os.Stderr, "NOTICE:", n)
	}
	for _, p := range r.P {
		if strings.HasPrefix(p, fixtureSweep) {
			fmt.Fprintf(os.Stderr, "NOTICE: %s — could-not-check: this run cannot state which subtrees (if any) are exempted from the stamp scan\n", p)
		} else {
			fmt.Fprintf(os.Stderr, "NOTICE: %s statusgen --lint refuses it as a PROBLEM.\n", p)
		}
	}
}

// CorroborateRecord judges one decision record's ruling, outside any pull request, as a ruling on one brief.
func (v *View) CorroborateRecord(record, brief string) int {
	record = path.Clean(filepath.ToSlash(strings.TrimSpace(record)))
	if !decisionPath(record) {
		return failed(2, fmt.Errorf("--ruling-record %q is not a decision record (a repo-relative docs/streams/decisions/<name>.md, README.md excluded)", record))
	}
	names, ids, why := v.rulingBrief(brief)
	if why != "" {
		return failed(2, fmt.Errorf("--ruling-brief %q %s", brief, why))
	}
	repo := v.reviewedRepo()
	if repo == "" {
		return failed(2, fmt.Errorf("--ruling-record %s: COULD-NOT-CHECK — cannot determine the repository from the origin remote of %s: %s",
			record, v.root, plainOrigin(v.cfg.rosterHost())))
	}
	ask, r := v.decisionAsk(record), v.rulings(repo)
	r.github()
	aliases, citing := v.markerAliases(repo), v.citing(ask.id)
	all := slices.Concat(names, ids)
	shown := strings.Join(all, " / ")
	if ask.unread == "" && strings.TrimSpace(ask.link) != "" {
		fmt.Fprintf(os.Stderr, "statusgen --corroborate: resolving ruling link %s for %s as a ruling on brief %s\n", strings.TrimSpace(ask.link), record, shown)
	}
	ask.what = ask.id + " (or a brief whose design: cites it) together with one for brief " + shown
	ask.asks = func(issue string) bool {
		return asksForRecord(issue, ask.id, repo, aliases, citing) && asksForBrief(issue, repo, names, ids, aliases)
	}
	found := r.find(ask)
	if found.stands() && !slices.ContainsFunc(all, func(n string) bool { return namesWhole(found.body, n) }) {
		found.reason = rulingUnnamed
		found.detail = fmt.Sprintf("the ruling comment %s names the record but not the brief (%s) — a ruling on a record is a ruling on the brief only when the human's comment names that brief", found.detail, shown)
	}
	missing := func(why string) int {
		fmt.Printf("%s: MISSING-CORROBORATION — ruling %s\n", record, why)
		return 1
	}
	switch {
	case found.stands():
		fmt.Printf("%s: CORROBORATED for %s — ruling comment by %s (mapped human %q) naming the record and the brief, on a decision issue for both: %s "+
			"(provenance only: what the ruling chose is not compared)\n", record, shown, shownLogin(found.author), found.name, found.detail)
		return 0
	case found.reason == rulingUnresolvable:
		fmt.Printf("%s: COULD-NOT-CHECK — ruling %s: %s\n", record, found.reason, found.detail)
		return 2
	case !found.linked:
		return missing(rulingUnratified + ": the record carries no ruling: link; outside a pull request only a ruling: link to the human's ruling comment " +
			"can corroborate it (registers-v1 §7.5)")
	case found.reason == rulingDeleted:
		return missing(fmt.Sprintf("%s: %s (a 404 also answers a credential that cannot read %s)", found.reason, found.detail, repo))
	}
	return missing(found.reason + ": " + found.detail)
}

// rulingBrief gives the names a ruling may use for a brief: its number in every spelling, and its global id.
func (v *View) rulingBrief(raw string) (names, ids []string, why string) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil, "is required with --ruling-record: the gate: human brief the ruling must rule on"
	}
	slashed := filepath.ToSlash(raw)
	clean := path.Clean(slashed)
	parts := strings.Split(clean, "/")
	if path.IsAbs(clean) || clean != slashed || len(parts) < 4 || parts[0] != "docs" || parts[1] != "streams" || len(parts) > 5 ||
		len(parts) == 5 && parts[3] != "done" {
		return nil, nil, "is not a repo-relative brief path (docs/streams/<stream>/brief-<NN>-<slug>.md, or under its done/)"
	}
	m := numberRe.FindStringSubmatch(parts[len(parts)-1])
	if m == nil {
		return nil, nil, "is not a brief file (brief-<NN>-<slug>.md)"
	}
	full := filepath.Join(v.root, filepath.FromSlash(clean))
	if fi, err := os.Lstat(full); err != nil || !fi.Mode().IsRegular() {
		return nil, nil, "is not a regular file in " + v.root
	}
	text, err := os.ReadFile(full)
	if err != nil {
		return nil, nil, "could not be read: " + err.Error()
	}
	names = []string{parts[2] + "/" + m[1]}
	addOnce(&names, parts[2]+"/"+unpadded(m[1]))
	if id := v.gateFront(string(text)).brief; id != "" {
		ids = []string{id}
	}
	return names, ids, ""
}
