package gate

import (
	"bytes"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	signing "github.com/medici-finance/assay/deskcore/verdict"
	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// VerifierKey is the roster key with the public key of the verifier: PEM, or base64 of it.
const VerifierKey = "ASSAY_VERIFIER_PUBKEY"

// Statement is what the verifier signed in an issue: which checks passed, at which commit.
type Statement struct {
	Schema string    `json:"schema"`
	Repo   string    `json:"repo"`
	TS     time.Time `json:"ts"`
	Head   string    `json:"head"`
	Said   []Said    `json:"entries"`
}

// Said is its answer to one check. The digest of the output is there when a program ran the check.
type Said struct {
	Brief    string `json:"brief"` // the path of its page
	Row      int    `json:"row"`
	Result   string `json:"result"`
	Evidence string `json:"evidence"`
	Session  struct {
		Output string `json:"transcript_sha256"`
	} `json:"session"`
}

const (
	evidenceMax = 2048
	clockSkew   = 10 * time.Minute
)

// ErrUnread: the statement could not be checked, which is no word against it.
var ErrUnread = errors.New("could-not-check")

// PublicKey reads the value of VerifierKey.
func PublicKey(raw []byte) (*rsa.PublicKey, error) {
	if raw = bytes.TrimSpace(raw); len(raw) == 0 {
		return nil, errors.New(VerifierKey + " is not set")
	}
	if !bytes.HasPrefix(raw, []byte("-----BEGIN")) {
		dec, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(string(raw)), ""))
		if err != nil {
			return nil, errors.New("it is neither PEM nor base64 of PEM")
		}
		raw = dec
	}
	return signing.ParseRSAPublicKeyPEM(raw)
}

// ReadStatement gives the statement of an issue that the verifier wrote, signed and left as it was,
// if all of it passed.
func ReadStatement(i *tree.Issue, by fact.Actor, key *rsa.PublicKey, repo string, now time.Time) (*Statement, error) {
	if by.UID == 0 || by.UID != i.Author.UID || !strings.EqualFold(by.Login, i.Author.Login) || by.Kind != i.Author.Kind {
		return nil, fmt.Errorf("clause-1 (author): %q (id %d) is not the verifier app: a login alone can be imitated", i.Author.Login, i.Author.UID)
	}
	if key == nil {
		return nil, fmt.Errorf("clause-2 (signature): %w: there is no verifier key", ErrUnread)
	}
	if s, why := signing.VerifyBodyForRole(i.Body, key, signing.VerdictRoleVerifier); s != signing.VerdictVerified {
		return nil, fmt.Errorf("clause-2 (signature): %s", why)
	}
	if !i.BodyEdited.IsZero() {
		return nil, errors.New("clause-2 (timeline): the body was edited after it was written")
	}
	if !i.History {
		return nil, fmt.Errorf("clause-2 (timeline): %w: whether the body was edited is unknown", ErrUnread)
	}
	raw, _, err := signing.ParseBody(i.Body)
	st := &Statement{}
	if err == nil {
		err = json.Unmarshal(raw, st)
	}
	switch {
	case err != nil:
		return nil, fmt.Errorf("clause-2 (payload): %v", err)
	case st.Schema != "verdict-v1":
		return nil, fmt.Errorf("clause-2 (schema): %q is not verdict-v1", st.Schema)
	case st.Repo != repo:
		return nil, fmt.Errorf("clause-2 (repo): it is about %q, not about this repository", st.Repo)
	case st.TS.IsZero() || st.TS.After(now.Add(clockSkew)):
		return nil, fmt.Errorf("clause-2 (payload): its time %s is not a time that has passed", st.TS)
	case len(st.Head) != 40 && len(st.Head) != 64 || strings.Trim(st.Head, "0123456789abcdef") != "":
		return nil, fmt.Errorf("clause-2 (payload): its head %q is not a full commit id", st.Head)
	case len(st.Said) == 0:
		return nil, errors.New("clause-2 (payload): it has no entries")
	}
	for k, e := range st.Said {
		switch text := e.Evidence; {
		case !strings.EqualFold(e.Result, "PASS"):
			return nil, fmt.Errorf("clause-8 (fail): row %d of %q is %q, and only a verdict that passes in full is recorded", e.Row, e.Brief, e.Result)
		case strings.Contains(strings.ToLower(text), "human:"):
			return nil, fmt.Errorf("clause-5 (human-stamp): the evidence for row %d of %q names a person as the one who acted", e.Row, e.Brief)
		case strings.TrimSpace(text) == "" || len(text) > evidenceMax:
			return nil, fmt.Errorf("clause-4 (scope): row %d of %q needs evidence of 1 to %d bytes, and has %d", e.Row, e.Brief, evidenceMax, len(text))
		case heading(text):
			return nil, fmt.Errorf("clause-4 (scope): the evidence for row %d of %q has a heading, which would start a section", e.Row, e.Brief)
		case slices.ContainsFunc(st.Said[:k], func(o Said) bool { return o.Brief == e.Brief && o.Row == e.Row }):
			return nil, fmt.Errorf("clause-6 (row): it answers row %d of %q twice", e.Row, e.Brief)
		}
	}
	return st, nil
}

func heading(s string) bool {
	for l := range strings.Lines(s) {
		l = strings.TrimSpace(l)
		if rest := strings.TrimLeft(l, "#"); rest != l && (rest == "" || rest[0] == ' ' || rest[0] == '\t') {
			return true
		}
	}
	return false
}

// Run is the record of what the statement at a place says of a brief that had this page and these
// checks at its commit. The gate builds it again, so a record can say nothing that was not signed. Nil:
// it answers nothing there, or something that was no check.
func (st *Statement) Run(place string, by fact.Actor, b *tree.Brief, page string, then []fact.Check) *fact.Event {
	e := &fact.Event{V: 1, Kind: fact.KRun, Brief: b.ID, At: st.TS.UTC().Truncate(time.Second), By: by, Commit: st.Head, Basis: fact.Recorded,
		Run: &fact.Run{Verdict: fact.Pass, Signed: place}}
	for _, s := range st.Said {
		if s.Brief != page {
			continue
		}
		i := slices.IndexFunc(then, func(c fact.Check) bool { return c.ID == strconv.Itoa(s.Row) })
		if i < 0 {
			return nil
		}
		r := fact.CheckResult{ID: then[i].ID, Hash: then[i].Hash(), Result: fact.Pass}
		if s.Session.Output != "" {
			r.Output = "sha256:" + s.Session.Output
		}
		e.Run.Checks = append(e.Run.Checks, r)
	}
	if e.Run.Checks == nil {
		return nil
	}
	return e
}

// stated: a run that names a signed statement is the word of whoever signed it, and not of the
// account that put the record on the board.
func (s *subject) stated(e *fact.Event) []Reason {
	place := e.Run.Signed
	if s.t.Forge == nil {
		return unknown("forge-unread", "operator", "the forge was not read, so what was signed in "+place+" is not known")
	}
	i := s.t.Forge.Issues[s.t.Issue(place)]
	if i == nil {
		return unknown("signed-unread", "operator", "the signed verdict "+place+" was not read")
	}
	key, err := PublicKey([]byte(s.t.Config.Opts[VerifierKey]))
	if err != nil {
		return unknown("signed-unread", "operator", "there is no key to check the verdict "+place+" with: "+err.Error()+"; put the public key of the verifier into the roster as "+VerifierKey)
	}
	st, err := ReadStatement(i, s.people.Bots["verifier"], key, s.t.Repo, s.t.Now)
	if errors.Is(err, ErrUnread) {
		return unknown("signed-unread", "operator", "the verdict "+place+": "+err.Error())
	} else if err != nil {
		return fail("signed-refused", "verifier", "the verdict "+place+" does not count: "+err.Error())
	}
	at := s.commit(st.Head)
	if at == nil {
		return unknown("run-unplaced", "verifier", "the verdict "+place+" is about "+short(st.Head)+", which is not in the history that was read")
	}
	_, then, err := s.t.ChecksAround(s.b, at)
	page, bad := s.t.PageAt(s.b, at)
	if err = errors.Join(err, bad); err != nil {
		return unknown("signed-unread", "operator", "what the checks were at "+short(st.Head)+" was not read: "+err.Error())
	}
	if is := st.Run(place, s.people.Bots["verifier"], s.b, page, then); is == nil || is.FileName() != e.FileName() {
		return fail("signed-refused", "verifier", "the record does not say what was signed in "+place+"; let statusgen --transcribe-verdict write it")
	}
	return nil
}
