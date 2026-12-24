package board

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/medici-finance/assay/rebuild/internal/git"
)

// An acceptance changed after its delivery stands on a person's comment that repeats, line by line, what was changed.

// authority is the repository on github.com that holds the brief, and the brief's path in it.
func (h *tableHistory) authority() (repo, rel string, err error) {
	top := h.v.git.line("rev-parse", "--show-toplevel")
	if top == "" {
		return "", "", errors.New("cannot resolve repository")
	}
	root, err := filepath.EvalSymlinks(top)
	if err != nil {
		return "", "", errors.New("cannot resolve canonical repository path")
	}
	real, err := filepath.EvalSymlinks(h.bf.Path)
	if err == nil {
		real, err = filepath.Abs(real)
	}
	if err != nil {
		return "", "", errors.New("cannot resolve canonical brief path")
	}
	if rel, err = filepath.Rel(root, real); err != nil || !filepath.IsLocal(rel) {
		return "", "", errors.New("cannot resolve brief path")
	}
	repo, err = originOnGitHub(root)
	if err != nil {
		return "", "", fmt.Errorf("could-not-check repository authority: %w", err)
	}
	return repo, filepath.ToSlash(rel), nil
}

var errNotOnGitHub = errors.New("approval requires a github.com origin: origin must be the repository's plain https or ssh address on github.com")

// originOnGitHub is the repository that git would certainly fetch origin from.
func originOnGitHub(root string) (string, error) {
	if os.Getenv("GIT_CONFIG_PARAMETERS") != "" || os.Getenv("GIT_CONFIG") != "" || !in(os.Getenv("GIT_CONFIG_COUNT"), "", "0") && alteredGit() != "" {
		return "", errors.New("injected Git configuration is unsupported")
	}
	r, err := git.Open(root)
	if err != nil {
		return "", git.NoAuthority("repository is unreadable")
	}
	url, err := r.OriginAuthority()
	var known git.NoAuthority
	if err != nil && !errors.As(err, &known) {
		err = git.NoAuthority("config is unreadable")
	}
	if err != nil {
		return "", err
	}
	repo := repoOn(url, "github.com")
	if !repoSlugRe.MatchString(repo) {
		return "", errNotOnGitHub
	}
	return repo, nil
}

var errNoForge = errors.New("could-not-check human authority: --acceptance-forge is required")

// issueMarked asks for an issue that carries the marker of this kind of approval for the brief.
func issueMarked(kind, rel string) func(string) bool {
	return func(issue string) bool { return strings.Contains(issue, "<!-- "+kind+": "+rel+" -->") }
}

func unixLines(s string) string { return strings.ReplaceAll(s, "\r\n", "\n") }

// approve reads the approval of one amendment and keeps the changes it names; it must name every one that is owed.
func (h *tableHistory) approve(c *change, at coordinates, repairs []evidenceRepair) error {
	a, chained := c.a, c.a.number > 0
	repo, rel, err := h.authority()
	if err != nil {
		return a.fault("%v", err)
	}
	if on := h.v.Tracking; on.Repo != "" {
		if !strings.EqualFold(repo, on.Repo) {
			return a.fault("the tracking checkout's origin names %s, not the bound tracking repository %s; the approval is read only from the bound repository", repo, on.Repo)
		}
		if rel != on.Brief {
			return a.fault("the brief %s is not the bound tracking brief %s", rel, on.Brief)
		}
		repo = on.Repo
	}
	if c.pinned && !(repo == drillRepo && rel == drillBrief) {
		return a.fault("the pinned command marker exception is bound to another repository or brief")
	}
	if !h.v.Approvals {
		return a.fault("%v", errNoForge)
	}
	fmt.Fprintln(os.Stderr, "acceptance transition: reading approval", a.approval)
	found := h.v.rulings(repo).find(rulingAsk{id: "acceptance-transition", link: a.approval, what: "acceptance transition for " + rel,
		asks: issueMarked("acceptance-transition", rel)})
	if !found.stands() {
		if chained && found.reason == rulingUnresolvable {
			return a.fault("could-not-check human authority: %s", found.detail)
		}
		return a.fault("human approval could not be corroborated: %s", found.detail)
	}
	wrong := a.fault("human approval does not name the exact transition payload")
	body := strings.TrimSpace(unixLines(found.body))
	typed := chained && !strings.HasPrefix(body, "Approve acceptance-transition v1\n")
	where := fmt.Sprintf("repo=%s\nbrief=%s\ndelivery=%s\nbase=%s\noriginal=%s\n", repo, rel, at.delivery, at.base, at.original)
	payload := fmt.Sprintf("Approve acceptance-transition v1\n%samendment=%s\nrows=", where, a.commit)
	if typed {
		body = unixLines(found.body)
		payload = fmt.Sprintf("Approve acceptance-transition v2\n%slink=%d\npredecessor=%s\namendment=%s\nrows=", where, a.number, a.predecessor, a.commit)
	} else if chained {
		if err := c.oldApproval(); err != nil {
			return err
		}
	}
	list, matched := strings.CutPrefix(body, payload)
	items := strings.Split(list, ",")
	if c.onlyVersion {
		if !typed || !matched || list != "none" {
			return wrong
		}
		items = nil
	} else if chained && list == "" {
		items = nil
	}
	named := map[string]bool{}
	for _, item := range items {
		id := item
		if typed {
			columns := ""
			if id, columns, _ = strings.Cut(item, ":"); columns != c.cells[id].columns {
				return wrong
			}
		}
		if _, ok := c.cells[id]; !ok || named[id] {
			return wrong
		}
		named[id] = true
	}
	if err := h.approvedRepairs(repo, rel, repairs); err != nil {
		return a.fault("%v", err)
	}
	if c.onlyVersion {
		return nil
	}
	var ids []string
	for _, id := range c.order {
		now := c.cells[id]
		if !named[id] {
			if !now.mustAgree {
				delete(c.cells, id)
				continue
			}
			what := map[string]string{"Env": "Env", "Class": "Class", "Class+Expect": "Class"}[now.columns]
			if what == "" {
				what = "original command"
			}
			if chained {
				return a.fault("human approval omits a changed %s: row %s", what, id)
			}
			return a.fault("human approval omits a changed original command")
		}
		if typed {
			id += ":" + now.columns
		}
		ids = append(ids, id)
	}
	if !matched || len(ids) == 0 || strings.Join(ids, ",") != list {
		return wrong
	}
	return nil
}

// oldApproval says what the first form of an approval, which names rows but not columns, cannot cover.
func (c *change) oldApproval() error {
	if c.a.number != 1 {
		return c.a.fault("only link 1 may cite a v1 approval")
	}
	for _, id := range c.order {
		switch c.cells[id].columns {
		case "CommandMarker":
			return c.a.fault("command marker requires an explicit v2 CommandMarker approval")
		case "PlainCommand":
			return c.a.fault("plain-shell replacement requires an explicit v2 PlainCommand approval")
		case "Command+Expect":
			return c.a.fault("v1 approval cannot authorize combined columns")
		case "Env":
			return c.a.fault("v1 approval cannot authorize Env")
		case "Class", "Class+Expect":
			return c.a.fault("v1 approval cannot authorize Class")
		}
	}
	return nil
}

// approvedRepairs holds each repair of old Evidence to a comment in which the driver plainly authorizes it.
func (h *tableHistory) approvedRepairs(repo, rel string, repairs []evidenceRepair) error {
	if len(repairs) == 0 {
		return nil
	}
	m := repairedBriefRe.FindStringSubmatch(path.Base(rel))
	if m == nil {
		return errors.New("evidence repair: cannot derive the brief id an approval must name")
	}
	id, cfg := path.Base(path.Dir(rel))+"/"+m[1], h.v.cfg
	driver := ""
	if cfg.BlessLogin != "" {
		driver, _ = cfg.ruler(nil, cfg.BlessLogin)
	}
	if driver == "" {
		return errors.New("evidence repair: could-not-check human authority: the driver's login is unset or maps to no human")
	}
	for _, r := range repairs {
		fmt.Fprintln(os.Stderr, "acceptance transition: reading evidence-repair approval", r.approval)
		thread := fmt.Sprintf("#%d", r.link.issue)
		found := h.v.rulings(repo).find(rulingAsk{id: id, names: []string{driver}, what: "evidence repair for " + rel, onPull: true,
			link: fmt.Sprintf("https://github.com/%s/issues/%d#issuecomment-%d", r.link.repo, r.link.issue, r.link.comment),
			asks: func(string) bool { return true },
			says: func(body string) string {
				if !namesAsPath(body, id) {
					return "does not name the brief " + id + " as its own path"
				}
				if !namesWhole(body, thread) || !authorizes(body) {
					return "does not authorize a repair on " + thread + " (it must say it authorizes and name " + thread + ")"
				}
				return ""
			}})
		if !found.stands() {
			why := "human approval could not be corroborated"
			if found.reason == rulingUnresolvable {
				why = "could-not-check human authority"
			}
			return fmt.Errorf("evidence repair %.12s: %s: %s", r.commit, why, found.detail)
		}
	}
	return nil
}

var (
	repairedBriefRe = regexp.MustCompile(`^brief-([0-9]+[a-z]?)-`)
	sentenceEndRe   = regexp.MustCompile(`[.!?]+(\s|$)`)
	plainTextRe     = regexp.MustCompile("^[A-Za-z0-9 \t\n.,:;'\"()#/!-]*$")
	hedges          = words("not no never nor cannot dont doesnt wont cant isnt unless if provided providing assuming once until when " +
		"whenever after pending conditional conditionally subject would could should might whether nobody nothing none neither but " +
		"however except without")
	refusals = []string{"reject", "refus", "declin", "revok", "rescind", "withdr", "retract", "deny", "denie", "veto"}
)

// namesAsPath is whether a text names a brief by an id that is not the end or the start of a longer path.
func namesAsPath(text, id string) bool {
	for from := 0; ; {
		i := strings.Index(text[from:], id)
		if i < 0 {
			return false
		}
		start, end := from+i, from+i+len(id)
		if (start == 0 || !alphanumeric(text[start-1]) && !strings.ContainsRune("-_/.", rune(text[start-1]))) &&
			(end == len(text) || !alphanumeric(text[end]) && !strings.ContainsRune("-_/", rune(text[end]))) {
			return true
		}
		from = start + 1
	}
}

// authorizes is whether a comment says "I authorize" in a sentence that hedges nothing, and refuses nothing anywhere.
func authorizes(body string) bool {
	body = strings.NewReplacer("\u2019", "'", "`", "'").Replace(body)
	wordsOf := func(s string) []string {
		return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && r != '\'' })
	}
	if slices.ContainsFunc(wordsOf(body), func(w string) bool {
		return slices.ContainsFunc(refusals, func(r string) bool { return strings.HasPrefix(w, r) })
	}) {
		return false
	}
	said := false
	for len(body) > 0 {
		end := len(body)
		if m := sentenceEndRe.FindStringIndex(body); m != nil {
			end = m[1]
		}
		sentence := strings.TrimSpace(body[:end])
		body = body[end:]
		spoken := wordsOf(sentence)
		if !slices.ContainsFunc(spoken, func(w string) bool { return strings.Contains(w, "authori") }) {
			continue
		}
		if !plainTextRe.MatchString(sentence) || slices.ContainsFunc(spoken, func(w string) bool { return hedges[w] || strings.HasSuffix(w, "n't") }) {
			return false
		}
		for i, w := range spoken {
			said = said || w == "authorize" && i > 0 && spoken[i-1] == "i"
		}
	}
	return said
}

// A Re-Baseline line makes a later commit's table the one a delivery is judged by, under one standing ruling.

const standingRuling = "https://github.com/medici-finance/assay/issues/7869#issuecomment-7703899104"

type rebaseline struct{ commit, approval string }

func rebaselineFault(format string, a ...any) error { return fmt.Errorf("re-baseline: "+format, a...) }

func readRebaseline(m markedLine) (r rebaseline, err error) {
	f := strings.Fields(m.text)
	switch {
	case !m.literal:
		return r, rebaselineFault("one literal live Re-Baseline line is required")
	case len(f) != 3 || !strings.HasPrefix(f[1], "commit=") || !strings.HasPrefix(f[2], "approval="):
		return r, rebaselineFault("expected Re-Baseline: commit=<full-sha> approval=<url>")
	}
	r = rebaseline{f[1][len("commit="):], f[2][len("approval="):]}
	if !objectIDRe.MatchString(r.commit) {
		return r, rebaselineFault("the re-baselining commit must be a full object id")
	}
	if l, ok := parseRuling(r.approval); !ok || l.host != "" {
		return r, rebaselineFault("a valid approval URL is required")
	}
	return r, nil
}

// rebaselined is the table a run's Re-Baseline line puts in place of the delivered one.
func (h *tableHistory) rebaselined(r rebaseline, live string, at coordinates, chained bool) (string, error) {
	fail := rebaselineFault
	v := h.v
	if r.commit == at.delivery {
		return "", fail("the re-baselining commit must follow the delivery")
	}
	want, err := h.acceptedVersion(at.delivery)
	if err != nil {
		return "", fail("cannot read the delivered version")
	}
	after := false
	for _, rev := range v.mainlineAfter(at.delivery) {
		n, err := h.acceptedVersion(rev)
		if err != nil {
			return "", fail("cannot read the version history")
		}
		if n != want {
			return "", fail("%s", "the version changed between delivery and the re-baselining commit; a bumped edit needs an Acceptance-Transition")
		}
		if after = rev == r.commit; after {
			break
		}
	}
	if !after {
		return "", fail("the re-baselining commit is not after delivery on the observed first-parent chain")
	}
	parents := v.git.commit(r.commit).parents
	if len(parents) != 1 && len(parents) != 2 {
		return "", fail("the re-baselining commit must have one or two parents")
	}
	before, err := h.table(parents[0])
	if err != nil {
		return "", fail("cannot read the table before the re-baselining commit")
	}
	if len(parents) == 2 {
		base := v.onlyBase(parents[0], parents[1])
		if base == "" {
			return "", fail("the re-baselining commit has no unique merge base")
		}
		if fork, err := h.table(base); err != nil || strings.TrimSpace(fork) != strings.TrimSpace(before) {
			return "", fail("the re-baselining divergence differs from pre-merge main acceptance")
		}
	}
	owed, err := h.table(r.commit)
	switch {
	case err != nil:
		return "", fail("cannot read the re-baselined table: %w", err)
	case strings.TrimSpace(owed) == strings.TrimSpace(before):
		return "", fail("the re-baselining commit does not edit the Verify table")
	case len(compileRows(owed)) == 0:
		return "", fail("the re-baselined table has no acceptance rows")
	}
	if !chained {
		if strings.TrimSpace(h.bf.Verify) != strings.TrimSpace(owed) {
			return "", fail("current Verify section differs from the re-baselined delivery")
		}
		if why := h.staleRun(r.commit, live, owed); why == staleWitness {
			return "", fail("every owed row needs a fresh witness at or after the re-baselining commit")
		} else if why != "" {
			return "", fail("%s", why)
		}
	}
	if err := h.ruledRebaseline(r, at); err != nil {
		return "", fail("%w", err)
	}
	return owed, nil
}

// ruledRebaseline checks the approval of this change and the standing ruling it rests on, both by the same person.
func (h *tableHistory) ruledRebaseline(r rebaseline, at coordinates) error {
	repo, rel, err := h.authority()
	if err != nil {
		return err
	}
	if !h.v.Approvals {
		return errNoForge
	}
	fmt.Fprintln(os.Stderr, "re-baseline: reading approval", r.approval)
	found := h.v.rulings(repo).find(rulingAsk{id: "acceptance-rebaseline", link: r.approval, what: "acceptance re-baseline for " + rel,
		asks: issueMarked("acceptance-rebaseline", rel)})
	if found.reason == rulingUnresolvable {
		return fmt.Errorf("could-not-check human authority: %s", found.detail)
	}
	if !found.stands() {
		return fmt.Errorf("human approval could not be corroborated: %s", found.detail)
	}
	if strings.TrimSpace(unixLines(found.body)) != fmt.Sprintf("Approve acceptance-rebaseline v1\nrepo=%s\nbrief=%s\ndelivery=%s\nbase=%s\noriginal=%s\nrebaseline=%s\nruling=%s",
		repo, rel, at.delivery, at.base, at.original, r.commit, standingRuling) {
		return errors.New("human approval does not name this brief's exact re-baseline payload")
	}
	return h.v.standingRuling(found.name)
}

func (v *View) standingRuling(approver string) error {
	link, _ := parseRuling(standingRuling)
	body, status, err := v.rulings(link.repo).github().get(fmt.Sprintf("/repos/%s/issues/comments/%d", link.repo, link.comment))
	switch {
	case err != nil:
		return fmt.Errorf("could-not-check the class ruling: %w", err)
	case status == 404 || status == 410:
		return errors.New("the class ruling comment is deleted or never existed")
	case status != 200:
		return fmt.Errorf("could-not-check the class ruling: HTTP %d", status)
	}
	c, issue, err := decodeRulingComment(body)
	if err != nil {
		return errors.New("could-not-check the class ruling: the payload did not parse")
	}
	if m := issueURLRe.FindStringSubmatch(issue); m == nil || !strings.EqualFold(m[1], link.repo) || m[2] != fmt.Sprint(link.issue) {
		return errors.New("the class ruling comment does not sit on its ruling issue")
	}
	created, err1 := time.Parse(time.RFC3339, c.created)
	updated, err2 := time.Parse(time.RFC3339, c.updated)
	switch {
	case err1 != nil || err2 != nil:
		return errors.New("could-not-check the class ruling: its timestamps did not parse")
	case !updated.Equal(created):
		return errors.New("the class ruling comment was edited after it was posted")
	case !strings.EqualFold(c.kind, "User") || looksRobotic(c):
		return errors.New("the class ruling is not written by a personal account")
	}
	if name, _ := v.cfg.ruler(nil, c.login); name == "" || name != approver {
		return errors.New("the class ruling is not written by the mapped human who approved this re-baseline")
	}
	return nil
}

// A single approved change of one brief put a command marker on a row whose earlier definition had already moved.
const (
	drillRepo      = "medici-finance/assay"
	drillBrief     = "docs/streams/desk-containers/brief-27-cnpg-kubernetes-postgres.md"
	drillDelivery  = "5cd822baba9f3eb707c60c23a0b45a98d477f412"
	drillCommand   = "containers/postgres/kind-drill.sh"
	drillWas       = "3ea7815fbb9f203e30974413ee947d1eba193691f353469eba2a7268c657565d"
	drillDelivered = "d4a984cb6df33422667a9ba24edf7512e482fe21e2f7f9ec265c69594ac6714b"
)

func (c *change) isDrill(source, old, next VerifyRow) bool {
	return c.delivery == drillDelivery && old.ID == "9" && next.Command == drillCommand && hexSum(source.CommandCell) == drillWas &&
		hexSum(old.CommandCell) == drillDelivered
}
