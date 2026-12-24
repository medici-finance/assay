// Package claimref keeps dispatch claims where every machine sees them: as refs/dispatch/<id> on the forge, each an
// annotated tag whose message is the claim. The roster says which store to use; only this one ships.
package claimref

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/go-git/go-git/v5/plumbing"

	"github.com/medici-finance/assay/rebuild/internal/git"
)

const Prefix = "refs/dispatch/"

const timeout = 30 * time.Second

// Outcome answers a read or a write. Unknown is never to be taken for free, or for done.
type Outcome int

const (
	Yes     Outcome = iota // the claim is held; the write was applied
	No                     // there is no claim; the write was refused
	Unknown                // could not check
)

// Record is a claim as read. Version names the exact claim that a later write replaces.
type Record struct{ Version, Msg, Date string }

type Store interface {
	Read(id string) (Record, Outcome)
	Create(id, msg string) Outcome
	Update(id, old, msg string) Outcome
	Remove(id, old string) Outcome
	List() ([]string, Outcome)
	// BranchExists answers whether a branch is on the remote; ok is false when that could not be checked.
	BranchExists(branch string) (exists, ok bool)
	// Cause is the last failure, or "".
	Cause() string
}

// Lease is the store of refs on one forge repository.
type Lease struct {
	Remote git.Remote
	Host   string // named in Cause, when set
	Trace  func(git.PushReceipt)
	cause  error
}

func (l *Lease) Cause() string {
	if l.cause == nil {
		return ""
	}
	if l.Host != "" {
		return l.Host + ": " + l.cause.Error()
	}
	return l.cause.Error()
}

func (l *Lease) unknown(err error) Outcome {
	l.cause = err
	return Unknown
}

func (l *Lease) refs() (map[string]plumbing.Hash, []string, error) {
	refs, err := l.Remote.Refs()
	if err != nil {
		return nil, nil, err
	}
	at := map[string]plumbing.Hash{}
	var names []string
	for _, r := range refs {
		name := r.Name().String()
		if _, dup := at[name]; !dup {
			at[name] = r.Hash()
			names = append(names, name)
		}
	}
	return at, names, nil
}

func (l *Lease) Read(id string) (Record, Outcome) {
	if err := plumbing.ReferenceName(Prefix + id).Validate(); err != nil {
		return Record{}, l.unknown(err)
	}
	at, _, err := l.refs()
	if err != nil {
		return Record{}, l.unknown(err)
	}
	tag, held := at[Prefix+id]
	if !held {
		return Record{}, No
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	msg, when, err := l.Remote.TagMessage(ctx, tag)
	if err != nil {
		return Record{}, l.unknown(err)
	}
	return Record{tag.String(), strings.TrimRight(msg, "\n"), when.UTC().Format(time.RFC3339)}, Yes
}

func (l *Lease) Create(id, msg string) Outcome { return l.write(id, plumbing.ZeroHash, msg) }

func (l *Lease) Update(id, old, msg string) Outcome { return l.write(id, plumbing.NewHash(old), msg) }

func (l *Lease) write(id string, old plumbing.Hash, msg string) Outcome {
	tag, err := git.NewClaimTag("dispatch/"+id, msg, time.Now())
	if err != nil {
		return l.unknown(err)
	}
	return l.push(id, old, &tag)
}

func (l *Lease) push(id string, old plumbing.Hash, tag *git.Tag) Outcome {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	rejected, err := l.Remote.PushTag(ctx, plumbing.ReferenceName(Prefix+id), old, tag, l.Trace)
	if err != nil {
		return l.unknown(err)
	}
	if rejected != "" {
		l.cause = fmt.Errorf("server refused %s: %s", Prefix+id, rejected)
		return No
	}
	return Yes
}

// Remove deletes the claim only while it is still the one read as old. A refused delete of an unchanged claim is
// Unknown: something other than another desk stood in the way.
func (l *Lease) Remove(id, old string) Outcome {
	if err := plumbing.ReferenceName(Prefix + id).Validate(); err != nil {
		return l.unknown(err)
	}
	if !plumbing.IsHash(old) || plumbing.NewHash(old).IsZero() {
		return l.unknown(errors.New("invalid expected claim revision"))
	}
	out := l.push(id, plumbing.NewHash(old), nil)
	if out != No {
		return out
	}
	refused := l.cause
	now, held := l.Read(id)
	l.cause = refused
	if held == No || held == Yes && now.Version != old {
		return No
	}
	return Unknown
}

func (l *Lease) List() ([]string, Outcome) {
	_, names, err := l.refs()
	if err != nil {
		return nil, l.unknown(err)
	}
	var ids []string
	for _, name := range names {
		if id, ok := strings.CutPrefix(name, Prefix); ok && !strings.HasSuffix(name, "^{}") {
			ids = append(ids, id)
		}
	}
	return ids, Yes
}

func (l *Lease) BranchExists(branch string) (exists, ok bool) {
	if branch == "" || branch == "-" {
		return false, true
	}
	at, _, err := l.refs()
	if err != nil {
		l.cause = err
		return false, false
	}
	_, exists = at["refs/heads/"+branch]
	return exists, true
}
