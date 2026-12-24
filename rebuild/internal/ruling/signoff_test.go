package ruling_test

import (
	"testing"

	"github.com/medici-finance/assay/rebuild/internal/ruling"
)

func TestReadSignOff(t *testing.T) {
	const link = "https://github.com/o/r/issues/1#issuecomment-2"
	for name, c := range map[string]struct {
		text  string
		state ruling.SignOffState
	}{
		"signed":             {"## R-5 — x\n**Sign-off:** " + link + "\n", ruling.SignOffGranted},
		"on the next line":   {"## R-5\n**Sign-off:** by hand\n" + link + "\n", ruling.SignOffGranted},
		"no link":            {"## R-5\n**Sign-off:** _unsigned_\n", ruling.SignOffMissing},
		"another ruling's":   {"## R-5\n\n## R-6\n**Sign-off:** " + link + "\n", ruling.SignOffUnread},
		"a longer number":    {"## R-55\n**Sign-off:** " + link + "\n", ruling.SignOffUnread},
		"two lines":          {"## R-5\n**Sign-off:** " + link + "\n\n**Sign-off:** " + link + "\n", ruling.SignOffUnread},
		"two links":          {"## R-5\n**Sign-off:** " + link + " " + link + "\n", ruling.SignOffUnread},
		"a promise unkept":   {"## R-5\n**Sign-off:** see:\n", ruling.SignOffUnread},
		"an unfinished link": {"## R-5\n**Sign-off:** https:\n", ruling.SignOffUnread},
	} {
		if got := ruling.ReadSignOff(c.text, "R-5"); got.State != c.state || (got.State == ruling.SignOffGranted) != (got.URL == link) {
			t.Errorf("%s: %+v", name, got)
		}
	}
}
