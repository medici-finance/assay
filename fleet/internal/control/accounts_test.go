package control

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/fleet/internal/forge"
)

type account struct {
	forge.Forge
	login string
	ends  time.Time
	err   error
}

func (a account) Who(context.Context) (string, time.Time, error) { return a.login, a.ends, a.err }

type silent struct{ forge.Forge }

func TestAccounts(t *testing.T) {
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	soon, late := now.Add(5*24*time.Hour), now.Add(60*24*time.Hour)
	for name, c := range map[string]struct {
		lands, reviews forge.Forge
		note           string
		wrong, sure    bool
	}{
		"two accounts":           {account{login: "land", ends: late}, account{login: "Rev", ends: late}, "", false, true},
		"no end":                 {account{login: "land"}, account{login: "rev"}, "", false, true},
		"no reviewer":            {account{login: "land"}, nil, "", false, true},
		"nothing to ask":         {silent{}, silent{}, "", false, true},
		"one account twice":      {account{login: "land"}, account{login: "land"}, "both land", true, true},
		"somebody else":          {account{login: "land"}, account{login: "boss"}, "REVIEWER says rev, but the reviewer's token is of boss", true, true},
		"landing token ends":     {account{login: "land", ends: soon}, account{login: "rev"}, "lands code ends on 2027-01-06", false, true},
		"reviewer's token ends":  {account{login: "land"}, account{login: "rev", ends: soon}, "reviews ends on 2027-01-06", false, true},
		"no answer":              {account{err: errors.New("down")}, account{login: "rev"}, "", false, false},
		"no answer for reviewer": {account{login: "land"}, account{err: errors.New("down")}, "", false, false},
	} {
		t.Run(name, func(t *testing.T) {
			d := Deps{Forge: c.lands, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
			if c.reviews != nil {
				d.Reviewer = &Identity{Login: "rev", Forge: c.reviews}
			}
			note, wrong, sure := New(d).lookAtAccounts(t.Context(), now)
			if wrong != c.wrong || sure != c.sure || c.note == "" && note != "" || !strings.Contains(note, c.note) {
				t.Errorf("%q %v %v", note, wrong, sure)
			}
		})
	}
}
