package main

import (
	"bytes"
	"errors"
)

// gateReading is what statusgen read from the files of a checkout for an answer that takes a sign-off
// card away from the human. A look at the checkout finds a file that is still edited, and nothing of
// one that was edited and put back in the meantime. So a request that was delivered is taken back
// only when the same reading, made once more after that look, gives the same answer.
type gateReading struct {
	bin, root, head string
	cards           []byte        // the generator's output, when the answer rests on that
	card            string        // else the card that the close preflight refused
	look            func() string // gateCheckout on the files as they are, "" when they are unmodified
}

// secondReadings holds, for one run of changes, what the second reading of each checkout found, so
// that all the cards of a checkout share one more run of the generator and one more look.
type secondReadings struct {
	cards map[[2]string][]byte // by root and commit; nil when the generator failed
	looks map[[2]string]string
}

// confirmWithdrawals reads once more what each delivered card was judged by that is no longer
// offered. Where the second reading does not agree, or the checkout is not unmodified after it, the
// card is unknown, which keeps its delivery. A card that nobody was shown has nothing to take back.
func confirmWithdrawals(all []judged, delivered func(row item) bool) {
	second := secondReadings{map[[2]string][]byte{}, map[[2]string]string{}}
	var agreed []*judged
	for i := range all {
		j := &all[i]
		if j.err != nil || j.rests == nil || !delivered(j.row) {
			continue
		}
		if second.agrees(j.rests) {
			agreed = append(agreed, j)
		} else {
			j.inboxAction = j.next("unknown", "reader", "Poll again; a second reading of the local "+j.row.Repo+" checkout this reader resolved from DESK_ROOTS or the working directory did not confirm the first.")
		}
	}
	for _, j := range agreed {
		if why := second.look(j.rests); why != "" {
			j.inboxAction = j.next("unknown", "reader", why)
		}
	}
}

func (s secondReadings) agrees(r *gateReading) bool {
	if r.card != "" {
		_, err := closePreflight(r.bin, r.root, r.card)
		return refused(err)
	}
	at := [2]string{r.root, r.head}
	cards, read := s.cards[at]
	if !read {
		var err error
		if cards, err = generateCards(r.bin, r.root); err != nil {
			cards = nil
		}
		s.cards[at] = cards
	}
	return cards != nil && bytes.Equal(cards, r.cards)
}

func (s secondReadings) look(r *gateReading) string {
	at := [2]string{r.root, r.head}
	why, looked := s.looks[at]
	if !looked {
		why = r.look()
		s.looks[at] = why
	}
	return why
}

// closePreflight asks whether the close workflow would take the card. It writes nothing.
func closePreflight(bin, root, card string) (diag []byte, err error) {
	_, diag, err = runReaderFn(bin, []string{"verify-gate-close", "--root", root, "--ref", card, "--dry-run"})
	return diag, err
}

// refused tells a preflight that says no from one that could not tell.
func refused(err error) bool {
	var exit interface{ ExitCode() int }
	return errors.As(err, &exit) && exit.ExitCode() == 1
}
