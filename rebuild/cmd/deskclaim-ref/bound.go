package main

import (
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/claimref"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/readercaps"
	"github.com/medici-finance/assay/rebuild/internal/worksource"
)

// boundStore admits only claims whose message carries the brief revision that was selected.
type boundStore struct {
	claimref.Store
	work     worksource.Selection
	peers    []readercaps.Advertisement
	complete bool
	repo     string
	cause    string
}

func (s *boundStore) Cause() string {
	if s.cause != "" {
		return s.cause
	}
	return s.Store.Cause()
}

func (s *boundStore) unknown(why string) claimref.Outcome {
	s.cause = why
	return claimref.Unknown
}

// admitted repeats the checks of the selection before every use.
func (s *boundStore) admitted() bool {
	err := s.work.Validate()
	if err == nil && s.work.Subject.Repository != s.repo {
		err = kit.Refused("claim repository differs from selected owning repository")
	}
	if err == nil {
		err = worksource.CheckOperation("claim", s.peers, s.complete)
	}
	if err != nil {
		s.unknown(err.Error())
	}
	return err == nil
}

func (s *boundStore) mine(id string) bool {
	if id != s.work.ClaimKey {
		s.unknown("physical claim key mismatch")
		return false
	}
	if _, out := s.Store.List(); out == claimref.Unknown {
		s.unknown("incomplete alias enumeration")
		return false
	}
	return true
}

func (s *boundStore) Read(id string) (claimref.Record, claimref.Outcome) {
	if !s.admitted() || !s.mine(id) {
		return claimref.Record{}, claimref.Unknown
	}
	ref, out := s.Store.Read(id)
	if out != claimref.Yes {
		return ref, out
	}
	if fields := strings.Fields(ref.Msg); len(fields) < 2 || fields[1] != id {
		return ref, s.unknown("claim payload key mismatch")
	}
	if subject, present, err := worksource.DecodeSubject(ref.Msg); err != nil || !present || subject != s.work.Subject {
		return ref, s.unknown("existing claim subject is unknown, malformed or conflicting")
	}
	return ref, out
}

func (s *boundStore) Create(id, msg string) claimref.Outcome {
	if !s.admitted() || !s.mine(id) {
		return claimref.Unknown
	}
	msg, err := worksource.EncodeSubject(msg, s.work.Subject)
	if err != nil {
		return s.unknown(err.Error())
	}
	out := s.Store.Create(id, msg)
	if out == claimref.Yes && !s.mine(id) {
		return claimref.Unknown
	}
	return out
}

func (s *boundStore) Update(id, old, msg string) claimref.Outcome {
	ref, out := s.Read(id)
	if out != claimref.Yes {
		return claimref.Unknown
	}
	if ref.Version != old {
		return claimref.No
	}
	msg, err := worksource.EncodeSubject(msg, s.work.Subject)
	if err != nil {
		return s.unknown(err.Error())
	}
	return s.Store.Update(id, old, msg)
}

func (s *boundStore) Remove(string, string) claimref.Outcome {
	return s.unknown("negotiated resolution does not authorize claim removal")
}

// foreignSubject reports a claim that is bound to a brief revision, which only a boundStore may replace.
func (c claims) foreignSubject(msg string) bool {
	if c.bound {
		return false
	}
	_, present, err := worksource.DecodeSubject(msg)
	return present || err != nil
}
