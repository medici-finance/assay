package deskkit

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestReviewerGrants(t *testing.T) {
	const head, old = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	who := Account{Login: "reviewer[bot]", ID: 7}
	made := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	is := func(state, at, body string) Review {
		return Review{Author: who, State: state, CommitID: at, Body: body, SubmittedAt: "2026-01-02T00:00:00Z"}
	}
	by := func(login string, id int64, r Review) Review {
		r.Author = Account{Login: login, ID: id}
		return r
	}
	early := func(r Review) Review {
		r.SubmittedAt = "2026-01-01T00:00:00Z"
		return r
	}
	const passed, failed = "Security-Review: pass", "Security-Review: fail"
	code, security := is("APPROVED", head, ""), is("COMMENTED", head, passed)
	for name, c := range map[string]struct {
		reviews []Review
		want    string
	}{
		"both":                                 {[]Review{code, security}, ""},
		"none":                                 {nil, "its security review"},
		"only the code":                        {[]Review{code}, "its security review"},
		"only the security":                    {[]Review{security}, "its review"},
		"an approval that is the security one": {[]Review{is("APPROVED", head, passed)}, "its review"},
		"the code at another commit":           {[]Review{is("APPROVED", old, ""), security}, "its review"},
		"the security at another commit":       {[]Review{code, is("COMMENTED", old, passed)}, "its security review"},
		"a dismissed security pass":            {[]Review{code, is("DISMISSED", head, passed)}, "its security review"},
		"changes requested before":             {[]Review{is("CHANGES_REQUESTED", head, ""), code, security}, "its review"},
		"changes requested after":              {[]Review{code, security, is("CHANGES_REQUESTED", head, "")}, "its review"},
		"changes requested at another commit":  {[]Review{is("CHANGES_REQUESTED", old, ""), code, security}, ""},
		"security failed after":                {[]Review{code, security, is("COMMENTED", old, failed)}, "its security review"},
		"security failed before":               {[]Review{is("COMMENTED", old, failed), code, security}, ""},
		"another account":                      {[]Review{by("somebody", 8, code), by("somebody", 8, security)}, "its security review"},
		"another id":                           {[]Review{by(who.Login, 8, code), by(who.Login, 8, security)}, "its security review"},
		"another account asks for changes":     {[]Review{code, security, by("somebody", 8, is("CHANGES_REQUESTED", head, failed))}, ""},
		"the code before the commit":           {[]Review{early(code), security}, "its review"},
		"the security before the commit":       {[]Review{code, early(security)}, "its security review"},
	} {
		got, err := ReviewerGrants(c.reviews, who, head, func() (time.Time, error) { return made, nil })
		if err != nil || got != c.want {
			t.Errorf("%s: %q, %v; want %q", name, got, err, c.want)
		}
	}
	unread := func() (time.Time, error) { return time.Time{}, errors.New("no answer") }
	if _, err := ReviewerGrants([]Review{code, security}, who, head, unread); err == nil {
		t.Error("the time of the commit is not known, and it was granted")
	}
	if got, err := ReviewerGrants([]Review{is("APPROVED", old, "")}, who, head, unread); err != nil || got == "" {
		t.Errorf("without a grant at head the time was read: %q, %v", got, err)
	}
	for _, c := range []struct {
		who  Account
		head string
	}{{Account{}, head}, {who, ""}} {
		if _, err := ReviewerGrants([]Review{code, security}, c.who, c.head, unread); err == nil {
			t.Errorf("%v at %q was granted", c.who, c.head)
		}
	}
}

func TestReduceCodeVerdictAsksAboutEachRefusal(t *testing.T) {
	who := Account{Login: "reviewer[bot]"}
	reviews := []Review{{Author: Account{Login: "somebody"}, State: "CHANGES_REQUESTED", CommitID: "h"}, {Author: who, State: "CHANGES_REQUESTED", CommitID: "h"}, {Author: who, State: "APPROVED", CommitID: "h"}}
	var asked []int
	v, err := ReduceCodeVerdict(reviews, who, "h", func(i int) error { asked = append(asked, i); return nil })
	if v != AppVerdictApproved || err != nil || len(asked) != 1 || asked[0] != 1 {
		t.Errorf("%v, %v, asked %v", v, err, asked)
	}
	v, err = ReduceCodeVerdict(reviews, who, "h", func(int) error { return errors.New("it stands") })
	if v != AppVerdictChangesRequested || err == nil || !strings.Contains(err.Error(), "it stands") {
		t.Errorf("%v, %v", v, err)
	}
}
