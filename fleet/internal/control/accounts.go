package control

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// Who tells which account a credential is of and when it ends; the zero time is never, or not known. A forge whose accounts are fixed
// by the setting, as the Apps of GitHub are, need not have it.
type Who interface {
	Who(ctx context.Context) (login string, ends time.Time, err error)
}

// endsSoon is how long before a credential's end the board begins to say so.
const endsSoon = 14 * 24 * time.Hour

// accounts keeps an eye on the two accounts. A name in a setting is only a claim; what the forge says about the credential is the fact.
func (c *Controller) accounts(ctx context.Context) {
	for ctx.Err() == nil {
		note, wrong, sure := c.lookAtAccounts(ctx, time.Now())
		wait := time.Hour
		if !sure {
			wait = time.Minute
		} else {
			if note != "" && note != c.AccountNote() {
				c.Log.Warn("accounts", "note", note)
			}
			c.accountNote.Store(&note)
			c.badReviewer.Store(wrong)
		}
		sleep(ctx, wait)
	}
}

// AccountNote is what the owner has to know about the fleet's accounts, "" when all is well.
func (c *Controller) AccountNote() string {
	if s := c.accountNote.Load(); s != nil {
		return *s
	}
	return ""
}

// lookAtAccounts asks the forge. wrong: the reviewer is not who it should be, and must not approve anything. sure: the forge has answered.
func (c *Controller) lookAtAccounts(ctx context.Context, now time.Time) (note string, wrong, sure bool) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	sure = true
	ask := func(f any, what string) string {
		w, ok := f.(Who)
		if !ok {
			return ""
		}
		login, ends, err := w.Who(ctx)
		if err != nil {
			if ctx.Err() == nil {
				c.Log.Warn("cannot ask the forge about the account that "+what, "err", err)
			}
			sure = false
			return ""
		}
		if !ends.IsZero() && ends.Before(now.Add(endsSoon)) {
			note += fmt.Sprintf(" The token of the account that %s ends on %s. Make a new one and give it to install.sh --renew.", what, ends.UTC().Format(time.DateOnly))
		}
		return login
	}
	lands := ask(c.Forge, "lands code")
	if c.Reviewer != nil {
		reviews := ask(c.Reviewer.Forge, "reviews")
		switch {
		case reviews == "":
		case strings.EqualFold(reviews, lands):
			note, wrong = fmt.Sprintf(" The account that lands code and the one that reviews are both %s. They must be two. Nothing is approved until then.", lands)+note, true
		case !strings.EqualFold(reviews, c.Reviewer.Login):
			note, wrong = fmt.Sprintf(" REVIEWER says %s, but the reviewer's token is of %s. Nothing is approved until they agree.", c.Reviewer.Login, reviews)+note, true
		}
	}
	return clean(strings.TrimSpace(note)), wrong, sure
}
