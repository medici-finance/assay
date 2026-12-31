package deskkit

import (
	"errors"
	"slices"
	"testing"
)

// regression: #8391
func TestParseHoldUntil(t *testing.T) {
	const repo = "example-org/tracker"
	for body, want := range map[string][]int{
		"Hold-until: #9":                        {9},
		"hold-until:#9":                         {9},
		"Hold until: #9":                        {9},
		"**Hold-until:** #9\r":                  {9},
		"- [ ] Hold-until: `#9`":                {9},
		"> Hold-until: example-org/Tracker#9":   {9},
		"## Hold-until : #9":                    {9},
		"```\nHold-until: #9\n```":              {9},
		"Hold-until: #9\ntext\nHold-until: #12": {9, 12},
		"Plain body.":                           nil,
		"Hold until the release, please.":       nil,
		"We hold-until: #9 in prose.":           nil,
		"<!-- Hold-until: #9 -->":               nil,
	} {
		got, bad := parseHoldUntil(body, repo)
		if bad != "" || !slices.Equal(got, want) {
			t.Errorf("parseHoldUntil(%q) = %v, %q; want %v", body, got, bad, want)
		}
	}
	for _, body := range []string{
		"Hold-until:", "Hold-until #9", "Hold_until: 9", "Hold-until: #9.", "Hold-until: !9",
		"Hold-until: other-org/tracker#9", "Hold-until: #0", "Hold-until: #99999999999999999999",
		"Hold-until: https://github.com/example-org/tracker/pull/9",
		"Hold-until: #9\nHold-until: soon",
	} {
		if _, bad := parseHoldUntil(body, repo); bad == "" {
			t.Errorf("parseHoldUntil(%q) read it; want unparsable", body)
		}
	}
}

type onePull struct {
	p   *PullRequest
	err error
}

func (o onePull) GetPullRequest(ForgeRepo, int) (*PullRequest, error) { return o.p, o.err }

// regression: #8391
func TestHoldUntilGate(t *testing.T) {
	read := func(p *PullRequest, err error) PullReader { return onePull{p, err} }
	const body = "Hold-until: #9"
	repo := ForgeRepo{Owner: "example-org", Name: "tracker"}
	for name, c := range map[string]struct {
		body string
		read PullReader
		rc   int
	}{
		"merged":     {body, read(&PullRequest{Merged: true}, nil), ExitOK},
		"merged at":  {body, read(&PullRequest{MergedAt: "2026-01-01T00:00:00Z"}, nil), ExitOK},
		"open":       {body, read(&PullRequest{State: "open"}, nil), ExitUnverifiable},
		"closed":     {body, read(&PullRequest{State: "closed"}, nil), ExitUnverifiable},
		"read error": {body, read(nil, errors.New("HTTP 500")), ExitUnverifiable},
		"nil pull":   {body, read(nil, nil), ExitUnverifiable},
		"unparsable": {"Hold-until: soon", read(&PullRequest{Merged: true}, nil), ExitRefused},
		"no hold":    {"Plain body.", nil, ExitOK},
	} {
		if rc := ExitCodeOf(HoldUntilGate(c.body, repo, c.read)); rc != c.rc {
			t.Errorf("%s: exit = %d, want %d", name, rc, c.rc)
		}
	}
}

func TestKeepHoldUntil(t *testing.T) {
	before := "Old text.\n- **Hold-until: #7**\nHold-until: a person\nIt says hold-until somewhere.\n"
	want := "New text.\n\n- **Hold-until: #7**\n\nHold-until: a person\n"
	if got := KeepHoldUntil("New text.\n", before); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if got := KeepHoldUntil(want, before); got != want {
		t.Errorf("a second time: %q", got)
	}
}
