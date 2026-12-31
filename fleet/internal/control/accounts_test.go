package control

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/medici-finance/assay/fleet/internal/forge"
)

type account struct {
	forge.Forge
	login string
	ends  time.Time
	err   error
	num   int64
}

func (a account) Who(context.Context) (forge.Account, error) {
	return forge.Account{Login: a.login, Number: a.num, Ends: a.ends}, a.err
}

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
		"somebody else":          {account{login: "land"}, account{login: "boss"}, "REVIEWER says rev, but the reviewer's key is of boss", true, true},
		"landing token ends":     {account{login: "land", ends: soon}, account{login: "rev"}, "lands code ends on 2027-01-06", false, true},
		"reviewer's token ends":  {account{login: "land"}, account{login: "rev", ends: soon}, "reviews ends on 2027-01-06", false, true},
		"its number":             {account{login: "land"}, account{login: "rev", num: 7}, "", false, true},
		"no number is set":       {account{login: "land"}, account{login: "rev", num: 8}, "", false, true},
		"another number":         {account{login: "land"}, account{login: "rev", num: 8}, "rev has the number 7, but it is 8", true, true},
		"landing key is dead":    {account{err: forge.ErrCredential}, account{login: "rev"}, "key of the account that lands code is not accepted", false, true},
		"reviewer's key is dead": {account{login: "land"}, account{err: forge.ErrCredential}, "key of the account that reviews is not accepted", false, true},
		"it ends in two weeks":   {account{login: "land", ends: now.Add(14 * 24 * time.Hour)}, account{login: "rev"}, "", false, true},
		"and a second less":      {account{login: "land", ends: now.Add(14*24*time.Hour - time.Second)}, account{login: "rev"}, "The token of the account that lands code ends on 2027-01-15. Make a new one and give it to install.sh --renew.", false, true},
		"both keys are dead":     {account{err: forge.ErrCredential}, account{err: forge.ErrCredential}, "lands code is not accepted. Give install.sh --renew a new one; what waits for it goes on by itself then. The key of the account that reviews", false, true},
		"both tokens end":        {account{login: "land", ends: soon}, account{login: "rev", ends: soon}, "The token of the account that lands code ends on 2027-01-06. Make a new one and give it to install.sh --renew. The token of the account that reviews ends", false, true},
		"the same in capitals":   {account{login: "land"}, account{login: "LAND"}, "both land", true, true},
		"no answer":              {account{err: errors.New("down")}, account{login: "rev"}, "", false, false},
		"no answer for reviewer": {account{login: "land"}, account{err: errors.New("down")}, "", false, false},
	} {
		t.Run(name, func(t *testing.T) {
			d := Deps{Forge: c.lands, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
			if c.reviews != nil {
				d.Reviewer = &Identity{Login: "rev", Number: 7, Forge: c.reviews}
			}
			if name == "no number is set" {
				d.Reviewer.Number = 0
			}
			note, wrong, sure := New(d).lookAtAccounts(t.Context(), now)
			if wrong != c.wrong || sure != c.sure || c.note == "" && note != "" || !strings.Contains(note, c.note) {
				t.Errorf("%q %v %v", note, wrong, sure)
			}
		})
	}
}

// The accounts are looked at every hour, and every minute while the forge does not answer. Until it has answered again, what it said last holds.
func TestWhenAccountsAreLookedAt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := &changing{account: account{err: errors.New("down")}}
		c := New(Deps{Forge: account{login: "land"}, Reviewer: &Identity{Login: "rev", Forge: f}, Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
		go c.accounts(t.Context())
		for i, s := range []struct {
			after time.Duration
			next  account
			asked int
			note  string
			wrong bool
		}{
			{0, account{err: errors.New("down")}, 1, "", false},
			{time.Minute, account{login: "boss"}, 2, "", false},
			{time.Minute, account{err: errors.New("down")}, 3, "REVIEWER says rev, but the reviewer's key is of boss. Nothing is approved until they agree.", true},
			{59 * time.Minute, account{err: errors.New("down")}, 3, "REVIEWER says rev, but the reviewer's key is of boss. Nothing is approved until they agree.", true},
			{time.Minute, account{login: "rev"}, 4, "REVIEWER says rev, but the reviewer's key is of boss. Nothing is approved until they agree.", true},
			{time.Minute, account{login: "rev"}, 5, "", false},
		} {
			time.Sleep(s.after)
			synctest.Wait()
			if f.asked != s.asked || c.AccountNote() != s.note || c.badReviewer.Load() != s.wrong {
				t.Errorf("step %d: asked %d times, %q, %v", i, f.asked, c.AccountNote(), c.badReviewer.Load())
			}
			f.account = s.next
		}
	})
}

type changing struct {
	account
	asked int
}

func (c *changing) Who(ctx context.Context) (forge.Account, error) {
	c.asked++
	if end, _ := ctx.Deadline(); time.Until(end) != 30*time.Second { // a forge that hangs must not keep the hour's look for ever
		return forge.Account{}, errors.New("another time to answer")
	}
	return c.account.Who(ctx)
}
