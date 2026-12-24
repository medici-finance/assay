package board

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/verifier"
)

// Credit is whether a sealed span of Evidence is really a verifier's: its lines name this brief and source, the
// verifier's pinned account committed every one of them, and the dispatcher's own record of the run says the same.

const (
	credited    = "credited"
	notCredited = "not-credited"
	unCheckable = "could-not-check"
)

type creditVerdict struct{ verdict, why string }

func creditNo(format string, a ...any) creditVerdict {
	return creditVerdict{notCredited, fmt.Sprintf(format, a...)}
}
func creditUnread(format string, a ...any) creditVerdict {
	return creditVerdict{unCheckable, fmt.Sprintf(format, a...)}
}

func allCredit(all ...creditVerdict) creditVerdict {
	for _, verdict := range []string{notCredited, unCheckable} {
		var whys []string
		for _, c := range all {
			if c.verdict == verdict {
				whys = append(whys, c.why)
			}
		}
		if len(whys) > 0 {
			return creditVerdict{verdict, strings.Join(whys, "; ")}
		}
	}
	return creditVerdict{verdict: credited}
}

// crediting judges the spans of one brief file against one source commit.
type crediting struct {
	v                     *View // of the directory that holds the file
	source                string
	name, rel, repo, desk string
	actors                actors
	lines                 []string
	workflowToken         bool // the forge is read with the token of the CI job
	place, authors, own   creditVerdict
	records               map[string]runRecord
}

type runRecord struct {
	creditVerdict
	target, line string
}

// credit prepares to judge the brief at path, whose text is given.
func (v *View) credit(path, source, text string) *crediting {
	yes := creditVerdict{verdict: credited}
	c := &crediting{v: v, source: source, lines: strings.Split(text, "\n"), records: map[string]runRecord{}, authors: yes, own: yes}
	if c.place = c.placed(path); c.place.verdict == credited {
		c.authors, c.own = c.knowsVerifier(), c.knowsDispatcher()
	}
	return c
}

func (c *crediting) placed(path string) creditVerdict {
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		return creditUnread("cannot resolve %s: %v", path, err)
	}
	c.v, c.name = NewView(filepath.Dir(real), c.v.cfg, Options{}), filepath.Base(real)
	top, err := c.v.history("rev-parse", "--show-toplevel")
	if err != nil {
		return creditUnread("--credit needs a --witness file inside a git work tree; %s is not in one", path)
	}
	if top, err = filepath.EvalSymlinks(strings.TrimSpace(top)); err != nil {
		return creditUnread("cannot resolve the repository toplevel: %v", err)
	}
	if real, err = filepath.Abs(real); err == nil {
		c.rel, err = filepath.Rel(top, real)
	}
	if err != nil || !filepath.IsLocal(c.rel) {
		return creditUnread("cannot place %s inside its repository", path)
	}
	c.rel = filepath.ToSlash(c.rel)
	return creditVerdict{verdict: credited}
}

func (c *crediting) knowsVerifier() creditVerdict {
	a, why := c.v.cfg.actors()
	c.actors = a
	switch {
	case why != "":
		return creditUnread("provenance: %s", why)
	case a.gitlab || a.id == 0:
		return creditUnread("provenance: the verifier match is %s, not id-pinned, so no line can be credited to the verifier", a.strength())
	case !c.v.git.complete():
		return creditUnread("provenance: %s is in a shallow clone; blame cannot reach the commits behind its lines", c.name)
	}
	if _, err := c.v.history("cat-file", "-e", "HEAD:"+c.rel); err != nil {
		return creditNo("provenance: %s is not in HEAD, so no line of it has a committed author", c.rel)
	}
	return creditVerdict{verdict: credited}
}

func (c *crediting) knowsDispatcher() creditVerdict {
	cfg := c.v.cfg
	desk, tests := lower(cfg.RoleBots["desk"]), lower(cfg.RoleBots["verifier"])
	if desk == "" || tests == "" {
		return creditUnread("record: the roster does not bind both a dispatcher (desk) and a verifier identity")
	}
	if desk == tests {
		return creditNo("record: the roster binds the dispatcher and the verifier to one actor (%s), so no record has independent authority", desk)
	}
	if ident, ok := cfg.BotIdents[desk]; ok && ident.Forge != "github" {
		return creditUnread("record: the dispatcher %s is bound on forge %q; this check reads GitHub records only", desk, ident.ForgeRaw)
	}
	c.desk = desk
	var err error
	if c.repo, err = c.v.recordRepo(); err != nil {
		return creditUnread("record: %v", err)
	}
	return creditVerdict{verdict: credited}
}

// of judges one closed span.
func (c *crediting) of(b bracket) creditVerdict {
	if b.verdict != "match" {
		return creditNo("verdict=%s; only a matching bracket can be credited", b.verdict)
	}
	if c.place.verdict != credited {
		return c.place
	}
	_, line, fault := oneRun(c.lines[b.head:b.at])
	if fault != "" {
		return creditNo("%s", fault)
	}
	a, ok := parseAttestation(line)
	switch {
	case !ok:
		return creditNo("the span's attestation line is not the version-1 or version-2 form")
	case a.brief != c.rel:
		return creditNo("binding: the attestation names brief=%s, not this brief %s", a.brief, c.rel)
	case a.source != c.source:
		return creditNo("binding: the attestation names source=%s, not --source %s", a.source, c.source)
	}
	by := c.committed(b.head+1, b.at+1)
	if by.verdict == notCredited {
		return by
	}
	record := c.recorded(a, line)
	if record.verdict == notCredited {
		return record
	}
	return allCredit(by, record)
}

// committed is whether the verifier's account wrote every line of a range, counted from 1.
func (c *crediting) committed(first, last int) creditVerdict {
	if c.authors.verdict != credited {
		return c.authors
	}
	out, err := c.v.history("blame", "--line-porcelain", "-L", fmt.Sprintf("%d,%d", first, last), "--", c.name)
	if err != nil {
		return creditUnread("provenance: git blame %s: %v", c.name, err)
	}
	lines := blamedLines(out)
	if want := last - first + 1; len(lines) != want {
		return creditUnread("provenance: blame of %s returned %d record(s) for the %d line(s) from L%d to L%d", c.name, len(lines), want, first, last)
	}
	by := make([]author, len(lines))
	for i, l := range lines {
		if by[i], err = c.v.rawAuthor(l.commit); err != nil {
			return creditUnread("provenance: %s: %v", c.name, err)
		}
	}
	for i, l := range lines {
		at := first + i
		if by[i].name == "" && by[i].email == "" {
			return creditUnread("provenance: blame of %s named no author for L%d", c.name, at)
		}
		if strings.Trim(l.commit, "0") == "" {
			return creditNo("provenance: L%d differs from HEAD; an uncommitted line has no author", at)
		}
		if kind, why := c.actors.judge(by[i]); kind != actorAccepted || !c.actors.pinned(by[i]) {
			return creditNo("provenance: L%d was not committed by the bound verifier (%s)", at, why)
		}
	}
	return creditVerdict{verdict: credited}
}

// pinned is whether an address is that of the verifier's own numbered account.
func (a actors) pinned(by author) bool {
	m := githubNoreplyRe.FindStringSubmatch(strings.TrimSpace(by.email))
	return m != nil && a.id != 0 && strings.TrimLeft(m[1], "0") == strconv.FormatInt(a.id, 10)
}

func (c *crediting) recorded(a attestation, line string) creditVerdict {
	switch {
	case c.own.verdict != credited:
		return c.own
	case !strings.EqualFold(a.repo, c.repo):
		return creditNo("record: %s#%s is not in the brief's own repository %s", a.repo, a.issue, c.repo)
	case a.crosses() && !c.v.cfg.allows(a.sourceRepo):
		return creditNo("record: the source repository %s is not in the configured repository set", a.sourceRepo)
	}
	key := a.repo + "#" + a.issue
	r, ok := c.records[key]
	if !ok {
		r.creditVerdict = c.read(a, &r)
		c.records[key] = r
	}
	if r.verdict != credited || r.line == line {
		return r.creditVerdict
	}
	want, ok := parseAttestation(r.line)
	var differ []string
	for i, val := range want.values() {
		if !ok || val != a.values()[i] {
			differ = append(differ, attestationFields[i])
		}
	}
	return creditNo("record: the span's attestation differs from the line rendered from %s in %s", r.target, strings.Join(differ, ", "))
}

var attestationFields = []string{"repo", "issue", "run", "source-repo", "source", "tracking-source", "brief", "model", "tier"}

func (a attestation) values() []string {
	return []string{a.repo, a.issue, a.run, a.sourceRepo, a.source, a.tracking, a.brief, a.model, a.tier}
}

// edited says why the text of an issue may not be the one it was filed with.
func (c *crediting) edited(target string) (why string, err error) {
	t, err := askRecord(c, "trust", "trust payload", target, func(i creditItem) *creditTrust { return i.Trust })
	switch {
	case err != nil:
		return "", err
	case t.BodyHistoryKnown == nil || !*t.BodyHistoryKnown:
		return "body history was not reported (bodyHistoryKnown is false or absent)", nil
	case !t.Complete:
		return "body history is incomplete", nil
	case t.BodyEditedAt != "":
		return "body was edited", nil
	}
	return "", nil
}

// read reads the dispatcher's record of a run: an issue it wrote, stamped and closed, and never edited.
func (c *crediting) read(a attestation, r *runRecord) creditVerdict {
	n, err := strconv.Atoi(a.issue)
	if err != nil || n <= 0 {
		return creditNo("record: %s is not a positive issue number", a.issue)
	}
	r.target = fmt.Sprintf("%s#%d", a.repo, n)
	issue, err := askRecord(c, "issue", "issue", r.target, func(i creditItem) *creditIssue { return i.Issue })
	if err != nil {
		return creditUnread("record: %v", err)
	}
	b, err := verifier.ParseRecord(issue.Body)
	if err != nil {
		return creditNo("record: %s's body is not a binding: %v", r.target, err)
	}
	if why := b.Problem(a.repo, c.v.cfg.allows(b.SourceRepo)); why != "" {
		return creditNo("record: %s: %s", r.target, why)
	}
	if why := c.notTheRecord(issue, b); why != "" {
		return creditNo("record: %s %s", r.target, why)
	}
	switch why, err := c.edited(r.target); {
	case err != nil:
		return creditUnread("record: %v", err)
	case why != "":
		return creditNo("record: %s's %s", r.target, why)
	case issue.State != "closed":
		return creditNo("record: %s is %s, not closed; the pre-work attestation has not completed", r.target, issue.State)
	}
	if issue, err = askRecord(c, "issue", "issue", r.target, func(i creditItem) *creditIssue { return i.Issue }); err != nil {
		return creditUnread("record: %v", err)
	}
	if why := c.notTheRecord(issue, b); why != "" {
		return creditNo("record: %s on the second read %s", r.target, why)
	}
	if issue.State != "closed" {
		return creditNo("record: %s is %s on the second read, not closed", r.target, issue.State)
	}
	labels, err := askRecord(c, "label-events", "label history", r.target, func(i creditItem) *creditLabelEvents { return i.LabelEvents })
	if err != nil {
		return creditUnread("record: %v", err)
	}
	if labels.Complete == nil || !*labels.Complete {
		return creditUnread("record: %s's label history is incomplete", r.target)
	}
	model, tier, why := c.stamp(issue.Labels, labels.Events)
	if why != "" {
		return creditNo("record: %s: %s", r.target, why)
	}
	if model != b.Model || tier != b.Tier {
		return creditNo("record: %s's dispatcher stamp names model=%s tier=%s, the binding model=%s tier=%s", r.target, model, tier, b.Model, b.Tier)
	}
	r.line = verifier.Receipt{Binding: b, Issue: n}.EvidenceLine()
	return creditVerdict{verdict: credited}
}

func (c *crediting) isDispatcher(login string) bool {
	login = lower(login)
	return login == "app/"+c.desk || login == c.desk+"[bot]"
}

// notTheRecord is why an issue is not the one the dispatcher wrote for this run.
func (c *crediting) notTheRecord(issue *creditIssue, b verifier.Binding) string {
	title, body := b.Record()
	switch {
	case issue.Author == nil || !c.isDispatcher(issue.Author.Login):
		return "run record author is not the dispatcher"
	case issue.Title != title:
		return fmt.Sprintf("has title %q, not %q", issue.Title, title)
	case issue.Body != body && issue.Body+"\n" != body:
		return "has a body that is not the exact rendering of its binding"
	}
	return ""
}

// stamp is the one model and tier the dispatcher labelled the record with.
func (c *crediting) stamp(present []string, events []creditLabelEvent) (model, tier, why string) {
	kinds := []string{"dispatched-model:", "dispatched-tier:"}
	stamps := func(label string) bool {
		return strings.HasPrefix(label, kinds[0]) || strings.HasPrefix(label, kinds[1])
	}
	standing := map[string]bool{}
	for _, e := range events {
		if l := lower(e.Label); stamps(l) {
			if standing[l] = c.isDispatcher(e.ActorLogin); e.Removed {
				delete(standing, l)
			}
		}
	}
	found, seen := map[string][]string{}, map[string]bool{}
	for _, l := range present {
		if l = lower(l); !stamps(l) || seen[l] {
			continue
		}
		seen[l] = true
		if own, applied := standing[l]; !applied {
			return "", "", fmt.Sprintf("the stamp label %s has no standing application in the label history", l)
		} else if !own {
			return "", "", fmt.Sprintf("the stamp label %s was applied by an actor that is not the dispatcher", l)
		}
		kind, val, _ := strings.Cut(l, ":")
		if val = strings.TrimSpace(val); !in(val, found[kind+":"]...) {
			found[kind+":"] = append(found[kind+":"], val)
		}
	}
	models, tiers := found[kinds[0]], found[kinds[1]]
	switch {
	case len(models)+len(tiers) == 0:
		return "", "", "it carries no dispatcher model stamp"
	case len(models) != 1 || len(tiers) != 1 || models[0] == "" || !in(tiers[0], "any", "strong"):
		return "", "", "its dispatcher stamp is not one model and one tier"
	}
	return models[0], tiers[0], ""
}

// The types below keep the names they had, which decoding errors print.
type creditAccount struct {
	Login string `json:"login"`
	ID    int64  `json:"id"`
	Type  string `json:"type"`
}

type creditIssue struct {
	State    string         `json:"state"`
	Title    string         `json:"title"`
	Body     string         `json:"body"`
	Labels   []string       `json:"labels"`
	Author   *creditAccount `json:"author"`
	ClosedBy *creditAccount `json:"closedBy"`
}

type creditTrust struct {
	BodyEditedAt     string `json:"bodyEditedAt"`
	Complete         bool   `json:"complete"`
	BodyHistoryKnown *bool  `json:"bodyHistoryKnown"`
}

type creditLabelEvent struct {
	Label      string `json:"label"`
	Removed    bool   `json:"removed"`
	ActorLogin string `json:"actorLogin"`
}

type creditLabelEvents struct {
	Complete *bool              `json:"complete"`
	Events   []creditLabelEvent `json:"events"`
}

type creditItem = struct {
	Repo        string             `json:"repo"`
	Number      int                `json:"number"`
	Issue       *creditIssue       `json:"issue"`
	Trust       *creditTrust       `json:"trust"`
	LabelEvents *creditLabelEvents `json:"labelEvents"`
}

type creditEnvelope struct {
	Schema  int          `json:"schema"`
	Kind    string       `json:"kind"`
	Items   []creditItem `json:"items"`
	Partial []struct {
		Repo   string `json:"repo"`
		Number int    `json:"number"`
		Reason string `json:"reason"`
	} `json:"partial"`
}

// askRecord asks deskread one question about an issue and takes the part of the answer that is about it.
func askRecord[T any](c *crediting, kind, part, target string, of func(creditItem) *T) (*T, error) {
	item, err := c.deskread(kind, target)
	if err != nil {
		return nil, err
	}
	if got := of(item); got != nil {
		return got, nil
	}
	return nil, fmt.Errorf("deskread %s --issue %s: the item carries no %s", kind, target, part)
}

func (c *crediting) deskread(kind, target string) (none creditItem, err error) {
	repo, number, _ := strings.Cut(target, "#")
	n, _ := strconv.Atoi(number)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	args := []string{kind, "--issue", target}
	if c.workflowToken {
		args = append(args, "--ci-workflow-token")
	}
	cmd := exec.CommandContext(ctx, "deskread", args...)
	var said bytes.Buffer
	cmd.Stderr = &said
	out, err := cmd.Output()
	what := fmt.Sprintf("deskread %s --issue %s: ", kind, target)
	var got creditEnvelope
	bad := json.Unmarshal(out, &got)
	if bad == nil && got.Schema != 1 {
		return none, fmt.Errorf("deskread %s answered envelope schema %d, this build understands 1", kind, got.Schema)
	}
	if bad == nil {
		for _, p := range got.Partial {
			if strings.EqualFold(p.Repo, repo) && p.Number == n {
				return none, errors.New(what + p.Reason)
			}
		}
		for _, item := range got.Items {
			if strings.EqualFold(item.Repo, repo) && item.Number == n {
				return item, nil
			}
		}
	}
	switch {
	case err != nil:
		return none, fmt.Errorf("%s%v %s", what, err, firstLine(said.String()))
	case bad != nil:
		return none, fmt.Errorf("parsing the deskread %s envelope for %s: %v", kind, target, oldNames(bad))
	}
	return none, errors.New(what + "the envelope names no result and no reason for this issue")
}

// allows is whether a repository is configured, by name or through its owner.
func (c *Config) allows(repo string) bool {
	owner, name, ok := strings.Cut(repo, "/")
	if !ok || owner == "" || name == "" || name == "*" || strings.Contains(name, "/") || strings.Contains(owner, "*") {
		return false
	}
	_, one := c.Repos[repo]
	_, all := c.Repos[owner+"/*"]
	return one || all
}
