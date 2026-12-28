package control

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/medici-finance/assay/fleet/internal/forge"
)

// Who tells which account a credential is of. forge.ErrCredential: the forge does not accept it.
type Who interface {
	Who(ctx context.Context) (forge.Account, error)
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
	ask := func(f any, what string) (none forge.Account) {
		w, ok := f.(Who)
		if !ok {
			return none
		}
		a, err := w.Who(ctx)
		if errors.Is(err, forge.ErrCredential) {
			note += fmt.Sprintf(" The key of the account that %s is not accepted. Give install.sh --renew a new one; what waits for it goes on by itself then.", what)
			return none
		}
		if err != nil {
			if ctx.Err() == nil {
				c.Log.Warn("cannot ask the forge about the account that "+what, "err", err)
			}
			sure = false
			return none
		}
		if !a.Ends.IsZero() && a.Ends.Before(now.Add(endsSoon)) {
			note += fmt.Sprintf(" The token of the account that %s ends on %s. Make a new one and give it to install.sh --renew.", what, a.Ends.UTC().Format(time.DateOnly))
		}
		return a
	}
	lands := ask(c.Forge, "lands code")
	if c.Reviewer != nil {
		reviews := ask(c.Reviewer.Forge, "reviews")
		switch {
		case reviews.Login == "":
		case strings.EqualFold(reviews.Login, lands.Login):
			note, wrong = fmt.Sprintf(" The account that lands code and the one that reviews are both %s. They must be two. Nothing is approved until then.", lands.Login)+note, true
		case !strings.EqualFold(reviews.Login, c.Reviewer.Login):
			note, wrong = fmt.Sprintf(" REVIEWER says %s, but the reviewer's key is of %s. Nothing is approved until they agree.", c.Reviewer.Login, reviews.Login)+note, true
		case reviews.Number != 0 && c.Reviewer.Number != 0 && reviews.Number != c.Reviewer.Number:
			note, wrong = fmt.Sprintf(" REVIEWER says that %s has the number %d, but it is %d. Nothing is approved until they agree.", c.Reviewer.Login, c.Reviewer.Number, reviews.Number)+note, true
		}
	}
	return clean(strings.TrimSpace(note)), wrong, sure
}
