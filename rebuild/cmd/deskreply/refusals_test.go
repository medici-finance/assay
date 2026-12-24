package main

import (
	"strings"
	"testing"

	"github.com/medici-finance/assay/rebuild/internal/change"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

func refuses(t *testing.T, err error, code int, text string) {
	t.Helper()
	if err == nil || kit.ExitCodeOf(err) != code || !strings.Contains(err.Error(), text) {
		t.Errorf("%v (exit %d); want exit %d and %q", err, kit.ExitCodeOf(err), code, text)
	}
}

func TestBodyBounds(t *testing.T) {
	const tooLong = "refused: body is 65537 characters, over the forge's 65536-character comment limit"
	long := []byte(strings.Repeat("x", maxComment+1))
	refuses(t, checkBody(long), kit.ExitRefused, tooLong)
	refuses(t, (&act{body: long}).workpad(true), kit.ExitRefused, tooLong)
	if err := checkBody(long[1:]); err != nil {
		t.Errorf("a body at the limit: %v", err)
	}
	twice := change.WorkpadMarker + "\n" + change.WorkpadMarker + "\n"
	refuses(t, checkBody([]byte(twice)), kit.ExitRefused, "2 times")
}

type silent struct{ forge.Forge }

func (silent) PostComment(forge.Repo, int, string) (*forge.CommentRef, error) { return nil, nil }

func TestForgeThatAnswersNothing(t *testing.T) {
	_, err := viewed(nil, 5)
	refuses(t, err, kit.ExitUnverifiable, "the forge reported PR #5 without a state or head branch")
	_, err = viewed(&forge.PullRequest{State: "open"}, 5)
	refuses(t, err, kit.ExitUnverifiable, "without a state or head branch")
	a := &act{forge: silent{}, pr: 5}
	if ref, err := a.post("b", "failed", "to ", "commented on PR #", "commented on PR #"); err != nil || ref == nil || a.row.Detail != "commented on PR #5" {
		t.Errorf("%v, %v, %q; want the change named instead of a link", ref, err, a.row.Detail)
	}
	refuses(t, (&act{repo: "noslash"}).open("worker"), kit.ExitUnverifiable, "cannot parse owner/name from noslash")
}
