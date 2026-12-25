package publish

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"sigs.k8s.io/controller-runtime/pkg/log"

	"github.com/medici-finance/assay/verifyctl/record"
	"github.com/medici-finance/assay/verifyctl/token"
)

// patience is how long publishing may fail before the process reports itself not ready.
const patience = 15 * time.Minute

// Publisher runs the two halves in turn: records first, then Check Runs, which link only
// to records that are already in the repository.
type Publisher struct {
	Records *Records
	Checks  *Checks // nil: no Check Runs
	// Named returns every record digest that a run's status names, by run.
	Named    func(context.Context) (map[string]string, error)
	Budget   *Budget
	Interval time.Duration
	Now      func() time.Time

	results map[string]Result

	mu     sync.Mutex
	lastOK time.Time
	broken error
	synced bool
}

// NeedLeaderElection keeps this a single writer.
func (p *Publisher) NeedLeaderElection() bool { return true }

// Start implements manager.Runnable.
func (p *Publisher) Start(ctx context.Context) error {
	p.mu.Lock()
	p.lastOK = p.Now()
	p.mu.Unlock()
	for {
		err := p.cycle(ctx)
		p.note(err)
		if err != nil && ctx.Err() == nil {
			log.FromContext(ctx).WithName("publish").Error(err, "publishing is not complete")
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(p.Interval):
		}
	}
}

func (p *Publisher) note(err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.broken = nil
	if errors.Is(err, ErrStore) {
		p.broken = err
	}
}

// Ready fails at once when a record is missing or changed, and after a while when
// records cannot be pushed. It is a readiness check, so the controller keeps running.
func (p *Publisher) Ready(*http.Request) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.broken != nil {
		return p.broken
	}
	if !p.lastOK.IsZero() && p.Now().Sub(p.lastOK) > patience {
		return fmt.Errorf("records were last pushed or found complete at %s", p.lastOK.UTC().Format(time.RFC3339))
	}
	return nil
}

// Compared is an error until this process has compared the local records with the records
// repository, which also copies back the ones that a replaced volume lost. Before that,
// nobody can say that the local records are all there are.
func (p *Publisher) Compared() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.synced {
		return errors.New("not compared with the records repository since this process started")
	}
	return nil
}

func (p *Publisher) cycle(ctx context.Context) error {
	if err := p.Budget.Held(); err != nil {
		return err
	}
	// Before looking at the store: a status names a record only once it is stored.
	named, err := p.Named(ctx)
	if err != nil {
		return err
	}
	have, err := p.Records.Sync(ctx)
	p.mu.Lock()
	if err == nil {
		p.lastOK = p.Now()
	}
	p.synced = p.synced || have != nil
	p.mu.Unlock()
	if e, ok := errors.AsType[*token.Error](err); ok && !e.RetryAt.IsZero() {
		err = errors.Join(err, p.Budget.Hold(e.RetryAt))
	}
	errs := []error{err, p.lost(named, have)}
	if p.Checks != nil && have != nil {
		for d := range have {
			if _, seen := p.results[d]; !seen {
				errs = append(errs, p.read(d))
			}
		}
		results := make([]Result, 0, len(p.results))
		for _, r := range p.results {
			if r.commit != "" {
				results = append(results, r)
			}
		}
		errs = append(errs, p.Checks.Post(ctx, results))
	}
	return errors.Join(errs...)
}

// lost reports records that a finished run names but nobody has. That is how a replaced
// volume shows when its last records had not been pushed.
func (p *Publisher) lost(named map[string]string, have map[string]bool) error {
	local, err := p.Records.Out.Digests()
	if err != nil {
		return err
	}
	for _, d := range local {
		delete(named, d)
	}
	var errs []error
	for d, run := range named {
		if have != nil && !have[d] {
			errs = append(errs, fmt.Errorf("%w: run %s names record %s, which is neither here nor in the repository", ErrStore, run, d))
		}
	}
	return errors.Join(errs...)
}

// read keeps what the Check Runs need. Sync has already copied and verified the record.
func (p *Publisher) read(digest string) error {
	if p.results == nil {
		p.results = map[string]Result{}
	}
	raw, err := p.Records.Out.Read(digest)
	if err != nil {
		return err
	}
	var st record.Statement
	for _, k := range p.Records.Keys {
		if st, err = record.Open(raw, digest, k); err == nil {
			break
		}
	}
	if err != nil {
		return fmt.Errorf("%w: local %s: %w", ErrStore, digest, err)
	}
	r, err := NewResult(digest, st)
	p.results[digest] = r // an unusable one is remembered as empty, and reported once
	return err
}

// Tokens caches installation tokens for one purpose until shortly before they expire.
type Tokens struct {
	App  *token.App
	Want token.Permissions
	Now  func() time.Time
	mu   sync.Mutex
	have map[string]token.Token
}

// Get returns a token for the repository.
func (t *Tokens) Get(ctx context.Context, repo string) (token.Token, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	repo = strings.ToLower(repo)
	if have, ok := t.have[repo]; ok && have.Expires.Sub(t.Now()) > 10*time.Minute {
		return have, nil
	}
	got, err := t.App.Mint(ctx, repo, t.Want)
	if err != nil {
		return token.Token{}, err
	}
	if t.have == nil {
		t.have = map[string]token.Token{}
	}
	t.have[repo] = got
	return got, nil
}

// Forget drops a token that GitHub no longer accepts.
func (t *Tokens) Forget(repo string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.have, strings.ToLower(repo))
}
