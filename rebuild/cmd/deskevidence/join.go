package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/outcome"
)

// A record names the merged changes that delivered the brief, and the dispatch that ran it. The forge is asked about
// each change, and what a reader of the register may not know is replaced by a digest.

type delivered struct {
	outcome.DeliveredPR
	public bool
}

type joined struct {
	private bool // the register is
	prs     []delivered
}

// join checks these facts and rewrites the record by them.
func (l *landing) join(r *record, flips bool) error {
	kind, err := forge.KindFor(l.at.repo)
	if err != nil {
		return err
	}
	if flips && kind.Kind != kit.ForgeGitHub {
		return kit.Unverifiable("--flip-verified requires a forge with an atomic branch-head write precondition", nil)
	}
	gitLab := kind.Kind == kit.ForgeGitLab
	facts, err := l.at.joinFacts(r, gitLab)
	if err != nil {
		return err
	}
	if err := l.checkDelivery(l.at, facts); err != nil {
		return err
	}
	raw, err := facts.redact(r)
	if err != nil {
		return kit.Refused("refused: cannot redact --outcome-record for its register: " + err.Error())
	}
	var again joined
	l.recheck("the outcome record's join facts", func() (err error) {
		again, err = l.fresh.joinFacts(r, gitLab)
		return err
	})
	l.recheck("the outcome record's delivery PRs", func() error { return l.checkDelivery(l.fresh, again) })
	l.recheck("the outcome record's redaction", func() error {
		now, err := again.redact(r)
		if err == nil && !bytes.Equal(now, raw) {
			return errMoved
		}
		return err
	})
	return l.rewrite(r, raw, "redacted", "--outcome-record")
}

func (s site) joinFacts(r *record, gitLab bool) (facts joined, err error) {
	for i, pr := range r.PRs {
		at := fmt.Sprintf("prs[%d] (%s#%d)", i, pr.Repo, pr.Number)
		repo, err := s.dereference(at, pr, r, gitLab)
		if err != nil {
			return facts, err
		}
		pr.Repo = repo
		facts.prs = append(facts.prs, delivered{DeliveredPR: pr})
	}
	if len(r.PRs) == 0 && r.DispatchRef == "" {
		return facts, nil
	}
	visibility := func(repo forge.Repo, of string) (string, error) {
		v, err := s.RepoVisibility(repo)
		if err != nil {
			return "", kit.Unverifiable("could-not-check: cannot read the visibility of "+of, err)
		}
		return strings.ToLower(trim(v)), nil
	}
	own, err := visibility(s.repo, "the register repository "+s.slug())
	if facts.private = own == "private"; err != nil || facts.private {
		return facts, err
	}
	for i := range facts.prs {
		pr, v := &facts.prs[i], own
		if !strings.EqualFold(pr.Repo, s.slug()) {
			if v, err = visibility(forge.RepoOf(pr.Repo), pr.Repo+" (prs["+strconv.Itoa(i)+"])"); err != nil {
				return facts, err
			}
		}
		pr.public = v == "public"
	}
	return facts, nil
}

// dereference checks that a change was merged as stated before the record was made, and gives its repository's name.
func (s site) dereference(at string, pr outcome.DeliveredPR, r *record, gitLab bool) (string, error) {
	unable := func(err error, format string, a ...any) (string, error) {
		return "", kit.Unverifiablef(err, "could-not-check: "+format, a...)
	}
	refuse := func(format string, a ...any) (string, error) { return "", kit.Refusedf("refused: "+format, a...) }
	got, err := s.GetPullRequest(forge.RepoOf(pr.Repo), pr.Number)
	switch {
	case forge.NotFound(err) && strings.EqualFold(pr.Repo, s.slug()):
		return refuse("%s does not exist on the forge (exists)", at)
	case forge.NotFound(err):
		return unable(err, "cannot read %s — the forge answered not found, which for a repository other than the register means the change is "+
			"missing or the register's token cannot read it", at)
	case err != nil:
		return unable(err, "cannot read %s", at)
	case got == nil:
		return unable(nil, "the forge returned no change for %s", at)
	case !got.Merged:
		return refuse("%s is not merged (merged)", at)
	}
	name := repoInURL(got.URL)
	switch {
	case name == "":
		return unable(nil, "the forge's URL for %s (%q) does not name an <owner>/<name> repository", at, got.URL)
	case got.MergeCommitSHA == "":
		return unable(nil, "the forge reports no merge commit for the merged change %s", at)
	case strings.ToLower(got.MergeCommitSHA) != pr.MergeSHA:
		return refuse("%s merge_sha %s is not the change's merge commit (merge commit)", at, pr.MergeSHA)
	}
	repo, head := forge.RepoOf(name), trim(r.Receipt.SHA)
	if gitLab || !strings.EqualFold(name, s.slug()) {
		if head, err = s.RepoDefaultBranch(repo); err != nil {
			return unable(err, "cannot read the default branch of %s", name)
		}
	}
	if gitLab {
		if got.BaseRef != head {
			return refuse("%s merged into %q, not the default branch %q of %s (ancestry)", at, got.BaseRef, head, name)
		}
		merged, err := time.Parse(time.RFC3339, got.MergedAt)
		if err != nil {
			return unable(err, "the forge's merge time for %s is not an RFC3339 timestamp", at)
		}
		ts, err := time.Parse(time.RFC3339, r.Record.TS)
		if err != nil {
			return refuse("ts %q is not an RFC3339 timestamp, so %s cannot be ordered against it", r.Record.TS, at)
		}
		if merged.After(ts) {
			return refuse("%s merged at %s, after the record's ts %s (ancestry)", at, got.MergedAt, r.Record.TS)
		}
		return name, nil
	}
	if head == "" && strings.EqualFold(name, s.slug()) {
		return refuse("sha is empty — %s is checked as an ancestor of the record's sha", at)
	}
	status, err := s.compare(repo, pr.MergeSHA, head)
	if err != nil {
		return unable(err, "cannot compare %s with %s on %s for %s", pr.MergeSHA, head, name, at)
	}
	if status != "identical" && status != "ahead" {
		return refuse("%s merge_sha is not an ancestor of %s on %s (ancestry; compare status %q)", at, head, name, status)
	}
	return name, nil
}

func (s site) compare(repo forge.Repo, base, head string) (status string, err error) {
	c, err := s.CompareRefs(repo, base, head)
	if err != nil || c == nil {
		return "", err
	}
	return c.Status, nil
}

func repoInURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return ""
	}
	p := strings.Trim(u.Path, "/")
	for _, sep := range []string{"/-/merge_requests/", "/pull/"} {
		if i := strings.Index(p, sep); i > 0 {
			p = p[:i]
			break
		}
	}
	if !outcome.ValidRepo(p) {
		return ""
	}
	return p
}

// checkDelivery checks that the commits a run over several repositories read hold the changes delivered there.
func (l *landing) checkDelivery(s site, facts joined) error {
	b := l.receipt.Binding
	if b.Version != 2 {
		return nil
	}
	siblings, err := b.Siblings()
	if err != nil {
		return err
	}
	sources := maps.Clone(siblings)
	if sources == nil {
		sources = map[string]string{}
	}
	sources[b.SourceRepo] = b.Source
	for _, pr := range facts.prs {
		source := ""
		for _, repo := range kit.SortedKeys(sources) {
			if strings.EqualFold(pr.Repo, repo) {
				source = sources[repo]
			}
		}
		if source == "" || kit.IsFullSHA(source) && pr.MergeSHA == source {
			continue
		}
		status, err := s.compare(forge.RepoOf(pr.Repo), pr.MergeSHA, source)
		if err != nil {
			return kit.Unverifiable("cannot compare delivery PR with admitted deliverable source", err)
		}
		if status != "identical" && status != "ahead" {
			return kit.Refusedf("delivery PR is not in the admitted deliverable source: %s merge %s is not contained in %s@%s; fetch that root's "+
				"origin/main before preparing the run", pr.Repo, pr.MergeSHA, pr.Repo, source)
		}
	}
	return nil
}

// redact gives the record as the register may hold it.
func (j joined) redact(r *record) ([]byte, error) {
	var prs []outcome.DeliveredPR
	for _, pr := range j.prs {
		if !j.private && !pr.public {
			pr.DeliveredPR = outcome.DeliveredPR{Withheld: kit.Sha256Hex([]byte(pr.Repo + "#" + strconv.Itoa(pr.Number) + "@" + pr.MergeSHA))}
		}
		prs = append(prs, pr.DeliveredPR)
	}
	if r.DispatchRef == "" && slices.Equal(prs, r.PRs) {
		return r.Record.Raw, nil
	}
	fields := maps.Clone(r.Fields)
	set := func(key string, v any) (err error) {
		fields[key], err = json.Marshal(v)
		return err
	}
	if len(prs) > 0 {
		if err := set("prs", prs); err != nil {
			return nil, err
		}
	}
	if r.DispatchRef != "" {
		delete(fields, "dispatch_ref")
		if j.private {
			if err := set("dispatch_ref_sha256", kit.Sha256Hex([]byte(r.DispatchRef))); err != nil {
				return nil, err
			}
		}
	}
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	err := enc.Encode(fields)
	return bytes.TrimRight(out.Bytes(), "\n"), err
}
