package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/outcome"
	"github.com/medici-finance/assay/rebuild/internal/verifier"
)

// pendingEvidence finds the open change of the verifier that already holds current Evidence for an item, "" when there is
// none. What cannot be read is an error, never "none".
func (r *reads) pendingEvidence(it *item, root, slug string, now time.Time) (string, error) {
	defer r.session.Phase("pending-evidence")()
	if slug == "" {
		return "", errors.New("tracking repository unavailable; pending Evidence population is unknown")
	}
	if !strings.Contains(slug, "/") {
		return "", errors.New("unknown tracking repository")
	}
	c, err := r.changesOf(forge.RepoOf(slug))
	if err != nil {
		return "", err
	}
	who, bound := kit.RoleAppLogin(role)
	if !bound {
		return "", errors.New("verifier role login is unbound; pending Evidence authorship is unknown")
	}
	if !c.prepared {
		c.prepared = true
		r.prepare(c, who)
	}
	var uncertain error
	for _, ch := range c.by(who) {
		wait, err := r.waits(c, ch, it, root, who, now)
		if err != nil {
			uncertain = err
		}
		if !wait {
			continue
		}
		ref := refer(ch.Number)
		after, err := c.forge.GetPullRequest(c.repo, ch.Number)
		if err != nil {
			return "", err
		}
		if after == nil || after.HeadSHA != c.pull(ch.Number).PR.HeadSHA || after.BaseRef != c.base || after.State != "open" || after.Merged {
			return "", fmt.Errorf("%s moved during pending Evidence read", ref)
		}
		return ref, nil
	}
	if uncertain == nil && c.list.Incomplete {
		uncertain = errors.New("open-change population incomplete; absence of pending Evidence is unknown")
	}
	return "", uncertain
}

// prepare asks at once, where the forge can, for everything the items will need.
func (r *reads) prepare(c *changes, who string) {
	mine := c.by(who)
	if batch := forge.PendingChanges(c.forge); batch != nil && len(mine) > 0 {
		var numbers []int
		for _, ch := range mine {
			numbers = append(numbers, ch.Number)
		}
		got := batch(c.repo, numbers)
		for _, n := range numbers {
			p, ok := got[n]
			if !ok {
				p.Err = errors.New("pending-change batch returned no observation")
			}
			c.pulls[n] = p
		}
	}
	batch, items := forge.Attestations(c.forge), r.targets[c.repo.Slug()]
	if batch == nil || len(items) == 0 {
		return
	}
	var numbers []int
	for _, ch := range mine {
		p := c.pull(ch.Number)
		if p.Err != nil {
			continue
		}
		for _, f := range p.Files {
			if f.Status == "removed" || !slices.ContainsFunc(items, func(it *item) bool {
				return it.brief == f.Filename && c.provenance(p.PR, ch, who, it.implementer) == nil
			}) {
				continue
			}
			got, _ := c.file(f.Filename, p.PR.HeadSHA)
			for _, line := range got.lines {
				if n, ok := c.record(line); ok && !slices.Contains(numbers, n) {
					numbers = append(numbers, n)
				}
			}
		}
	}
	if len(numbers) == 0 {
		return
	}
	defer r.session.Phase("attestation")()
	for _, n := range numbers {
		c.receipts[n] = receipt{err: errors.New("attestation batch returned no observation for target")}
	}
	failed := batch(c.repo, numbers, func(n int, f forge.RecordReader) {
		got, err := verifier.Read(f, c.repo, n)
		c.receipts[n] = receipt{got, err}
	})
	for n, err := range failed {
		c.receipts[n] = receipt{err: err}
	}
}

// record is the number of the attestation an Evidence line names, when it is an issue of this repository.
func (c *changes) record(line string) (int, bool) {
	fields := strings.Fields(line)
	if len(fields) < 2 {
		return 0, false
	}
	ref, err := outcome.ParseBlocker(fields[1], "", "")
	return ref.Number, err == nil && ref.Repo == c.repo && ref.Kind != "change"
}

func (r *reads) receipt(c *changes, n int) (receipt, error) {
	got, ok := c.receipts[n]
	if !ok {
		stop := r.session.Phase("attestation")
		got.Receipt, got.err = verifier.Read(c.forge, c.repo, n)
		stop()
		c.receipts[n] = got
	}
	return got, got.err
}

func (c *changes) provenance(pr *forge.PullRequest, ch forge.ChangeRef, who, implementer string) error {
	if pr == nil || pr.Author.ID == 0 || !forge.SameActor(pr.Author.Login, who) || !kit.TrustedAuthorID(pr.Author.Login, pr.Author.ID) ||
		implementer != "" && implementedBy(implementer, pr.Author.Login, forge.SameActor) {
		return errors.New("has no independent trusted verifier author")
	}
	if pr.Number != ch.Number || pr.State != "open" || pr.Merged || pr.BaseRef != c.base || pr.CrossRepo != forge.CrossRepoSame ||
		ch.CrossRepo != forge.CrossRepoSame || ch.HeadRepo != c.repo.Slug() || ch.HeadSHA != pr.HeadSHA || !kit.IsFullSHA(pr.HeadSHA) {
		return errors.New("has incomplete open-change/source provenance")
	}
	return nil
}

// waits reports whether one change holds the item's Evidence. An error is what left it uncertain, also when it does.
func (r *reads) waits(c *changes, ch forge.ChangeRef, it *item, root, who string, now time.Time) (wait bool, uncertain error) {
	ref := refer(ch.Number)
	p := c.pull(ch.Number)
	if p.Err != nil {
		return false, fmt.Errorf("%s changed-file read: %w", ref, p.Err)
	}
	if !slices.ContainsFunc(p.Files, func(f forge.ChangedFile) bool { return f.Filename == it.brief && f.Status != "removed" }) {
		return false, nil
	}
	if err := c.provenance(p.PR, ch, who, it.implementer); err != nil {
		return false, fmt.Errorf("%s %w", ref, err)
	}
	evidence, err := c.file(it.brief, p.PR.HeadSHA)
	if err != nil {
		return false, err
	}
	if len(evidence.lines) == 0 {
		return false, fmt.Errorf("%s has no admitted Evidence binding", ref)
	}
	for _, line := range evidence.lines {
		if len(strings.Fields(line)) < 2 {
			continue
		}
		n, ok := c.record(line)
		if !ok {
			uncertain = fmt.Errorf("%s has an invalid attestation reference", ref)
			continue
		}
		got, err := r.receipt(c, n)
		switch {
		case err != nil:
			uncertain = err
			continue
		case got.Binding.Brief != it.brief:
			continue
		case got.EvidenceLine() != line:
			uncertain = fmt.Errorf("%s Evidence differs from its exact attested run", ref)
			continue
		}
		run := pendingRun{r, c, it, root, got.Binding, evidence, p, now}
		if wait, err = run.waits(); err != nil {
			uncertain = err
		} else if wait {
			return true, nil
		}
	}
	return false, uncertain
}

// pendingRun is one attested run whose Evidence stands in an open change.
type pendingRun struct {
	reads    *reads
	changes  *changes
	item     *item
	root     string
	binding  verifier.Binding
	evidence file
	pull     pull
	now      time.Time
}

// waits reports whether the run still describes the item, so that only the merge is left to do.
func (p pendingRun) waits() (bool, error) {
	b, it := p.binding, p.item
	if err := b.SamePlan(p.evidence.content); err != nil {
		return false, err
	}
	body := briefdoc.Section(string(p.evidence.content), "Evidence", false)
	for _, line := range p.evidence.lines {
		body = strings.ReplaceAll(body, line, "")
	}
	if !briefdoc.HasContent(body) {
		return false, errors.New("pending Evidence contains only a binding, no observed results")
	}
	current, err := os.ReadFile(filepath.Join(p.root, it.brief))
	if err != nil {
		return false, err
	}
	if b.SamePlan(current) != nil {
		return false, nil
	}
	tracking := b.Source
	if b.Version == 2 {
		tracking = b.TrackingSource
	}
	source := commitTree{p.root, tracking}
	original, err := source.Read(b.Brief)
	if err == nil {
		err = b.SameBrief(original)
	}
	switch {
	case err != nil:
		return false, err
	case b.Version != 2 && it.source != "":
		return false, errors.New("cross-repository queue item has only a same-repository attestation")
	case b.Version == 2 && (b.Repo != it.repo || b.SourceRepo != it.source || it.tracking == "" || it.sourceRoot == ""):
		return false, errors.New("cross-repository Evidence has no exact queued association")
	}
	out, err := gitAt(p.root, "rev-parse", "HEAD")
	if err != nil {
		return false, err
	}
	head := strings.TrimSpace(string(out))
	exact := func() (bool, error) {
		if head != tracking || it.sha != b.Source && (b.Version == 2 || it.sha != "") {
			return false, nil
		}
		err := verifier.CheckSourceTree(p.root, tracking)
		if err == nil && b.Version == 2 {
			err = verifier.CheckSourceTree(it.sourceRoot, b.Source)
		}
		return err == nil, err
	}
	record, future, err := p.record()
	switch {
	case err != nil:
		return false, err
	case future:
		return false, errors.New("future pending Evidence receipt")
	case record == nil && it.wake.state == fires:
		return false, nil
	case record == nil:
		return exact()
	}
	if landed, err := time.Parse(time.RFC3339, strings.TrimSpace(it.outcome.TS)); err == nil {
		if at, _ := time.Parse(time.RFC3339, record.TS); !at.After(landed) {
			return false, nil
		}
	}
	rec, ok := outcome.ParseReceipt(record.Raw)
	if !ok {
		return false, errors.New("unreadable pending receipt")
	}
	who, _ := kit.RoleAppLogin(role)
	if !forge.SameActor(rec.Verifier, who) || rec.Repo != p.changes.repo.Slug() || !kit.IsFullSHA(rec.SHA) {
		return false, errors.New("pending outcome has no exact verifier/repository/Evidence revision")
	}
	seen, err := p.changes.file(b.Brief, rec.SHA)
	switch {
	case err != nil:
		return false, err
	case !bytes.Equal(seen.content, p.evidence.content):
		return false, errors.New("pending outcome revision names different Evidence")
	case !rec.FailedOrHeld():
		return exact()
	case !rec.Complete():
		return false, errors.New("pending non-pass receipt is incomplete")
	}
	if err := rec.Check(); err != nil {
		return false, err
	}
	if rec.Wake == outcome.WakeInputChanged {
		if same, err := p.sameScope(rec, source, commitTree{p.root, head}); !same || err != nil {
			return false, err
		}
	}
	rows := planRows(string(current))
	deferred, _, _ := held(rows)
	inputs := landed{verifier.Inputs{Root: p.root, ToolVersion: kit.ReleaseTagOrDev()}, b.Brief, p.evidence.content}
	w := wakeOf(rec, rowIDs(rows), deferred, inputs, p.reads, p.changes.repo.Slug(), p.now)
	if w.state == unknown {
		return false, errors.New(w.reason)
	}
	return w.state == holds, nil
}

// record is the newest outcome of the item that the same change lands.
func (p pendingRun) record() (newest *outcome.Record, future bool, err error) {
	brief := p.binding.Brief
	stream := path.Base(path.Dir(brief))
	number, _, _ := strings.Cut(strings.TrimPrefix(path.Base(brief), "brief-"), "-")
	key := stream + "/" + number
	if _, _, err := outcome.SplitBrief(key); err != nil {
		return nil, false, err
	}
	var records []outcome.Record
	for _, f := range p.pull.Files {
		base := path.Base(f.Filename)
		if path.Dir(f.Filename) != path.Join(outcome.Dir, stream) || !strings.HasPrefix(base, number+"-") || f.Status == "removed" {
			continue
		}
		got, err := p.changes.file(f.Filename, p.pull.PR.HeadSHA)
		if err == nil {
			err = outcome.CheckKeys(got.content)
		}
		if err != nil {
			return nil, false, err
		}
		rec, err := outcome.Parse(got.content)
		if err != nil {
			return nil, false, err
		}
		if rec.FileName() != base || rec.Brief != key {
			return nil, false, errors.New("pending record is not bound to the queued brief/path")
		}
		rec.Name = base
		records = append(records, rec)
	}
	latest, ahead := outcome.Latest(records, p.now)
	if rec, ok := latest[key]; ok {
		newest = &rec
	}
	return newest, ahead[key], nil
}

// sameScope refuses a receipt whose inputs are not those of the attested commit, and reports whether the brief still
// declares the same ones.
func (p pendingRun) sameScope(rec outcome.Receipt, then, now commitTree) (bool, error) {
	in, err := p.binding.Landing(p.evidence.content, rec.ToolVersion)
	if err != nil {
		return false, err
	}
	rec.Schema = ""
	raw, _ := json.Marshal(rec)
	inputs := func(at commitTree) (map[string]string, error) {
		built, err := outcome.Build(raw, in, at)
		r, _ := outcome.ParseReceipt(built)
		return r.Inputs, err
	}
	observed, err := inputs(then)
	if err != nil {
		return false, err
	}
	if !maps.Equal(rec.Inputs, observed) {
		return false, errors.New("pending receipt inputs do not describe its attested observation")
	}
	current, err := inputs(now)
	if err != nil {
		return false, err
	}
	return slices.Equal(kit.SortedKeys(current), kit.SortedKeys(observed)), nil
}

// landed reads the inputs as they will be when the change has landed.
type landed struct {
	verifier.Inputs
	brief    string
	evidence []byte
}

func (l landed) CheckScope(outcome.Receipt) error { return nil }

func (l landed) Revision(key string) (string, bool) {
	switch key {
	case outcome.KeyFile + l.brief:
		return kit.Sha256Hex(l.evidence), true
	case outcome.KeyBrief + l.brief:
		return outcome.BriefDigest(l.evidence), true
	}
	return l.Inputs.Revision(key)
}

func gitAt(root string, args ...string) ([]byte, error) {
	cmd := exec.Command("git", append([]string{"--no-replace-objects", "--literal-pathspecs", "-C", root}, args...)...)
	cmd.Env = kit.IsolatedGitEnv()
	return cmd.Output()
}

// commitTree is a repository at one commit.
type commitTree struct{ root, commit string }

func (t commitTree) Read(rel string) ([]byte, error) {
	if !kit.IsFullSHA(t.commit) {
		return nil, errors.New("invalid source revision")
	}
	return gitAt(t.root, "cat-file", "blob", t.commit+":"+rel)
}

func (t commitTree) Kind(rel string) (string, error) {
	out, err := gitAt(t.root, "ls-tree", t.commit, "--", rel)
	fields := strings.Fields(string(out))
	switch {
	case err != nil || len(fields) == 0:
		return "", err
	case len(fields) < 3:
		return "", errors.New("unreadable source path kind")
	}
	return fields[1], nil
}

func (t commitTree) List(rel string) ([]string, error) {
	out, err := gitAt(t.root, "ls-tree", "-r", "--name-only", "-z", t.commit, "--", strings.TrimSuffix(rel, "/")+"/")
	text := strings.TrimSuffix(string(out), "\x00")
	if err != nil || text == "" {
		return nil, err
	}
	return strings.Split(text, "\x00"), nil
}
