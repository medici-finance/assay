package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"reflect"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/git"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/packet"
	"github.com/medici-finance/assay/rebuild/internal/reviewflow"
)

const (
	readBudget     = 60 * time.Second
	diffInputCap   = 4 << 20
	observationCap = 16 << 20
)

var errInputsChanged = errors.New("prepared inputs changed")

// prepared is a forge that answers for one change at one head. It asks once, prefers the local objects of the exact commits,
// and at the end asks again to see that nothing moved.
type prepared struct {
	forge.Forge
	source   forge.Forge
	cancel   context.CancelFunc
	repo     forge.Repo
	number   int
	local    *git.Repo
	advisory *reviewflow.ObservedChange

	change            *forge.PullRequest
	reviews           once[[]forge.Review]
	files             once[[]forge.ChangedFile]
	checks            *forge.ChecksAtHead
	content           map[string]*forge.FileContent
	comparisons       map[[2]string]*forge.RefComparison
	commits           map[string]*forge.RepoCommit
	required          map[string][]string
	large             map[string]bool // files whose local content is over the packet's limit
	diffSkipped       string
	localDiff, packed bool
	checked           bool // whether recheck found nothing moved
}

// once keeps the first answer that was not an error.
type once[T any] struct {
	value T
	have  bool
}

func (o *once[T]) get(read func() (T, error)) (T, error) {
	if o.have {
		return o.value, nil
	}
	v, err := read()
	if err == nil {
		o.value, o.have = v, true
	}
	return v, err
}

func bounded(f forge.Forge) (forge.Forge, context.CancelFunc) {
	ctx, cancel := context.WithTimeout(context.Background(), readBudget)
	return forge.WithReadContext(f, ctx), cancel
}

// prepare reads the change of a review. A read that fails leaves the review unprepared, unless an observation depends on it.
func prepare(o *options, repo string) (*prepared, error) {
	blind := func(what string, err error) (*prepared, error) {
		if o.observation != "" {
			return nil, kit.Unverifiable(what, err)
		}
		return nil, nil
	}
	source, r, err := openForge(repo, reviewerRole)
	if err != nil {
		return blind("observation subject could not be checked", err)
	}
	p := &prepared{source: source, repo: r, number: o.pr, content: map[string]*forge.FileContent{}, large: map[string]bool{},
		comparisons: map[[2]string]*forge.RefComparison{}, commits: map[string]*forge.RepoCommit{}, required: map[string][]string{}}
	p.Forge, p.cancel = bounded(source)
	pr, err := p.GetPullRequest(r, o.pr)
	if err != nil || pr == nil || !isCommit(pr.HeadSHA) {
		p.cancel()
		return blind("observation subject could not be checked", err)
	}
	kind, host, err := forge.ReadIdentity(p.Forge, r)
	if err != nil {
		p.cancel()
		return blind("observation identity could not be checked", err)
	}
	p.local, _ = git.Open(o.root)
	if o.observation != "" {
		id := reviewflow.Repository{Provider: string(kind), Host: host, Repository: strings.ToLower(repo)}
		if err := p.observe(o.observation, id); err != nil {
			p.cancel()
			return nil, kit.Unverifiable("review observation is not applicable", err)
		}
	}
	return p, nil
}

// observe takes an earlier observation of the reviews, if it is of this very subject, as advice.
func (p *prepared) observe(path string, id reviewflow.Repository) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, observationCap+1))
	if err != nil {
		return err
	}
	if len(raw) > observationCap {
		return errors.New("observation exceeds 16 MiB")
	}
	o, err := reviewflow.DecodeObservation(raw)
	if err != nil {
		return err
	}
	if err := o.Check(reviewflow.ObservationPolicy{Now: time.Now(), Oldest: o.Inputs.Collection.Start, Policy: o.Inputs.Policy}); err != nil {
		return err
	}
	for _, c := range o.Inputs.Changes {
		if c.Identity.Repository != id || c.Identity.Number != p.number {
			continue
		}
		if c.Identity.Head != p.change.HeadSHA || c.Identity.BaseUsed && c.Identity.Base != p.change.BaseSHA {
			return errors.New("observed head/base differs from current subject")
		}
		p.advisory = &c
		return nil
	}
	return errors.New("assigned provider-qualified subject is absent")
}

// startPacket gives the packet a time budget of its own.
func (p *prepared) startPacket() {
	if !p.packed {
		p.cancel()
		p.Forge, p.cancel = bounded(p.source)
		p.packed = true
	}
}

func (p *prepared) GetPullRequest(r forge.Repo, n int) (*forge.PullRequest, error) {
	if p.change != nil {
		return p.change, nil
	}
	v, err := p.Forge.GetPullRequest(r, n)
	if err == nil && v != nil {
		kept := *v
		p.change = &kept
	}
	return v, err
}

func (p *prepared) ReviewsAtHead(r forge.Repo, n int) ([]forge.Review, error) {
	return p.reviews.get(func() ([]forge.Review, error) { return p.Forge.ReviewsAtHead(r, n) })
}

func (p *prepared) ListChangedFiles(r forge.Repo, n int) ([]forge.ChangedFile, error) {
	return p.files.get(func() ([]forge.ChangedFile, error) { return p.Forge.ListChangedFiles(r, n) })
}

func (p *prepared) ChecksAtHead(r forge.Repo, head string) (*forge.ChecksAtHead, error) {
	if p.checks != nil && head == p.change.HeadSHA {
		return p.checks, nil
	}
	v, err := p.Forge.ChecksAtHead(r, head)
	if err == nil && head == p.change.HeadSHA {
		p.checks = v
	}
	return v, err
}

func (p *prepared) RequiredStatusChecks(r forge.Repo, branch string) ([]string, error) {
	v, err := p.Forge.RequiredStatusChecks(r, branch)
	if err == nil {
		p.required[branch] = v
	}
	return v, err
}

func (p *prepared) CompareRefs(r forge.Repo, base, head string) (*forge.RefComparison, error) {
	key := [2]string{base, head}
	if v, ok := p.comparisons[key]; ok {
		return v, nil
	}
	v, err := p.Forge.CompareRefs(r, base, head)
	if err == nil && isCommit(base) && isCommit(head) {
		p.comparisons[key] = v
	}
	return v, err
}

func (p *prepared) GetCommit(r forge.Repo, id string) (*forge.RepoCommit, error) {
	if v, ok := p.commits[id]; ok {
		return v, nil
	}
	v, err := p.Forge.GetCommit(r, id)
	if err == nil && isCommit(id) {
		p.commits[id] = v
	}
	return v, err
}

func (p *prepared) ReadFile(r forge.Repo, in forge.ReadFileInput) (*forge.FileContent, error) {
	if in.Ref != p.change.HeadSHA || !requestable(in.File) {
		return nil, errors.New("source must name the assigned exact head and a safe path")
	}
	if v, ok := p.content[in.File]; ok {
		return v, nil
	}
	var v *forge.FileContent
	if p.local != nil {
		if text, large, err := p.local.BoundedFileAt(in.Ref, in.File, packet.ItemCap); err == nil {
			if v = (&forge.FileContent{Content: []byte(text), Exists: true}); large {
				p.large[in.File], v.Content = true, nil
			}
		}
	}
	if v == nil {
		var err error
		if v, err = p.Forge.ReadFile(r, in); err != nil {
			return nil, err
		}
	}
	p.content[in.File] = v
	return v, nil
}

func (p *prepared) ChangeDiff(r forge.Repo, n int) (string, error) {
	if p.local != nil && isCommit(p.change.BaseSHA) {
		text, large, err := p.local.BoundedDiff(p.change.BaseSHA, p.change.HeadSHA, 3, diffInputCap)
		if err == nil && large {
			p.diffSkipped = "local diff input exceeds the byte budget or includes a non-regular entry"
			return "", errors.New(p.diffSkipped)
		} else if err == nil {
			p.localDiff = true
			return text, nil
		}
	}
	return p.Forge.ChangeDiff(r, n)
}

// recheck asks again for all that was used and could have moved.
func (p *prepared) recheck() error {
	f, cancel := bounded(p.source)
	defer cancel()
	was := p.change
	now, err := f.GetPullRequest(p.repo, was.Number)
	if err != nil {
		return err
	}
	if now == nil || now.HeadSHA != was.HeadSHA || now.BaseSHA != was.BaseSHA || now.BaseRef != was.BaseRef || now.Body != was.Body ||
		now.State != was.State || hasLabel(now.Labels, decisionLabel) != hasLabel(was.Labels, decisionLabel) {
		return fmt.Errorf("%w: change head/base/body/access metadata moved during preparation", errInputsChanged)
	}
	same := func(what string, was any, read func() (any, error)) error {
		now, err := read()
		if err == nil && !reflect.DeepEqual(now, was) {
			err = fmt.Errorf("%w: %s changed during preparation", errInputsChanged, what)
		}
		return err
	}
	if p.reviews.have {
		if err := same("reviews", p.reviews.value, func() (any, error) { return f.ReviewsAtHead(p.repo, was.Number) }); err != nil {
			return err
		}
	}
	if p.checks != nil {
		if err := same("checks", p.checks, func() (any, error) { return f.ChecksAtHead(p.repo, was.HeadSHA) }); err != nil {
			return err
		}
	}
	for _, branch := range kit.SortedKeys(p.required) {
		read := func() (any, error) { return f.RequiredStatusChecks(p.repo, branch) }
		if err := same("required-check policy", p.required[branch], read); err != nil {
			return err
		}
	}
	p.checked = true
	return nil
}
