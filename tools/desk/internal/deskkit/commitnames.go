package deskkit

import (
	"crypto/sha256"
	"fmt"
	"maps"
	"strings"
	"sync"
	"time"
)

// commitnames.go: whose accounts are behind the commits of a shared answer.
//
// The shared query cannot say it in the words of a commit's own read. It names an app's account in
// another form, and leaves out the account that the forge itself commits with. This follows from how many
// requests three sets of commits took on 1 January 2027, to the last one: of 992 commits, 266 were an
// app's that the forge had committed, and each took a read of its own because the two forms did not match.
//
// So an account counts by its number, which is the same in both, and its login and type are taken from
// an answer that has them in the right form: the opener of one of the changes in the same answer, or
// the own read of one commit that names it. An address for which the query names nobody is settled by the
// own read of one commit too, as the forge links an account by the address alone. A person that the query
// names is taken as it says, unless the other side of the commit is open. Nothing of this is kept for
// longer than commitNamesFor, and nothing on disk: who made a commit is a question of trust.

// commitTries is how many commits are read by themselves to settle one account, for when such a read fails.
const commitTries = 3

// commitKey is what is asked about one side of a commit: an account by its number, or an address.
type commitKey struct {
	id       int64
	address  string
	verified bool
}

// agrees says whether an own read, which names who and gives a verdict on the signature, can stand for
// this key: the account has the number that the shared answer gave, or, where that named none, both say
// the same of the signature.
func (k commitKey) agrees(who Account, verified bool) bool {
	if k.id != 0 {
		return who.ID == k.id
	}
	return verified == k.verified
}

// maybeApp says whether an account that the shared query names as a person's may be an app's.
func maybeApp(who Account, address string) bool {
	return strings.HasSuffix(strings.ToLower(who.Login), "[bot]") || strings.Contains(strings.ToLower(address), "[bot]@")
}

func (k commitKey) String() string {
	if k.id != 0 {
		return fmt.Sprint("id ", k.id)
	}
	return fmt.Sprintf("%q %t", k.address, k.verified)
}

// commitAccounts gives the accounts of commits, by SHA. known are accounts by their number, in the form
// of the forge's own reads. A commit whose accounts are not certain is left out; the error is a used-up
// limit only. Nothing is read once one was met, here or before, and what is known by then is given.
func (g *GitHubForge) commitAccounts(repo ForgeRepo, commits []gqlCommit, known map[int64]Account) (out map[string]CommitAccounts, spent error) {
	g = g.stopping(&LimitStop{Any: true})
	type open struct {
		CommitAccounts
		keys [2]commitKey // of the author and of the committer
		sure bool         // both are persons that the query names
	}
	var all []open
	named := map[commitKey]Account{}
	for _, c := range commits {
		a, addresses, ok := c.accounts()
		if !ok {
			continue
		}
		o := open{CommitAccounts: a}
		for i, who := range []Account{a.Author, a.Committer} {
			if o.keys[i] = (commitKey{id: who.ID}); who.ID == 0 {
				o.keys[i] = commitKey{address: addresses[i], verified: *a.Verified}
			} else if by, ok := known[who.ID]; ok && strings.EqualFold(strings.TrimSuffix(by.Login, "[bot]"), strings.TrimSuffix(who.Login, "[bot]")) {
				named[o.keys[i]] = by // one app can open changes under another login than its commits have
			}
		}
		o.sure = a.Author.ID != 0 && a.Committer.ID != 0 && !maybeApp(a.Author, addresses[0]) && !maybeApp(a.Committer, addresses[1])
		all = append(all, o)
	}
	tried, doubt := map[commitKey]int{}, map[commitKey]bool{}
	for _, o := range all {
		for _, key := range o.keys {
			if _, ok := named[key]; ok || o.sure || tried[key] >= commitTries {
				continue
			}
			who, own := g.commitNamed(repo, key, o.SHA, key == o.keys[0])
			switch {
			case own == nil:
				named[key] = who
			case ForgeLimitSpent(own.Err):
				spent = own.Err
			case own.Err != nil:
				tried[key]++
			default: // it settles the other side as well
				for i, by := range []Account{own.Author, own.Committer} {
					if k := o.keys[i]; k.agrees(by, *own.Verified) {
						named[k] = by
					} else { // neither answer counts: each commit that has this key speaks for itself
						tried[k], doubt[k] = commitTries, true
					}
				}
			}
		}
	}
	out = map[string]CommitAccounts{}
	for _, o := range all {
		author, ok1 := named[o.keys[0]]
		committer, ok2 := named[o.keys[1]]
		sha := strings.ToLower(o.SHA)
		if doubt[o.keys[0]] || doubt[o.keys[1]] {
			continue
		}
		if ok1 && ok2 {
			o.Author, o.Committer = author, committer
		}
		if ok1 && ok2 || o.sure {
			out[sha] = o.CommitAccounts
		}
	}
	return out, spent
}

// commitNames holds, for a minute, the accounts that were settled, so that the many groups of one run
// do not each read them again.
var commitNames = struct {
	sync.Mutex
	of map[string]*commitName
}{of: map[string]*commitName{}}

// commitName is locked while it is read: the groups that wait for it need the same answer. Those
// that need another one do not wait.
type commitName struct {
	sync.Mutex
	Account
	at time.Time // zero: it is not known
}

const commitNamesFor = time.Minute

// commitNamed settles key by the own read of the commit sha, which has it as its author's or its
// committer's. own is that read, nil where an earlier one had settled it.
func (g *GitHubForge) commitNamed(repo ForgeRepo, key commitKey, sha string, author bool) (who Account, own *CommitRead) {
	at := fmt.Sprintf("%s %s %x %s", g.baseURL(), strings.ToLower(repo.Slug()), sha256.Sum256([]byte(g.Token)), key)
	commitNames.Lock()
	maps.DeleteFunc(commitNames.of, func(_ string, n *commitName) bool {
		if !n.TryLock() {
			return false
		}
		defer n.Unlock()
		return time.Since(n.at) >= commitNamesFor
	})
	known := commitNames.of[at]
	if known == nil {
		known = &commitName{}
		commitNames.of[at] = known
	}
	commitNames.Unlock()
	known.Lock()
	defer known.Unlock()
	if time.Since(known.at) < commitNamesFor {
		return known.Account, nil
	}
	began := time.Now()
	one := g.readCommit(repo, sha, nil, true)
	if !notSent(one.Err) {
		forgeAlone.Add(1)
	}
	if one.Err != nil {
		return who, &one
	}
	by := one.Committer
	if author {
		by = one.Author
	}
	if key.agrees(by, *one.Verified) {
		known.Account, known.at = by, began
	}
	return by, &one
}
