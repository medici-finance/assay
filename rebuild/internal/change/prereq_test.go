package change

import (
	"strings"
	"testing"
	"time"
)

func TestPrereqStands(t *testing.T) {
	at := func(s string) time.Time { return CommitTime("2026-12-23T" + s + ":00Z") }
	c := Prereq{"P-1", "a/b#5"}
	merged := PrereqState{Readable: true, Ref: "c1", At: at("04:00")}
	for name, test := range map[string]struct {
		cited []string
		now   PrereqState
		want  string
	}{
		"cleared":        {[]string{"A/b#5", "c1"}, merged, ""},
		"uncited":        {nil, merged, "an uncited prerequisite is not cleared"},
		"unreadable":     {[]string{"a/b#5", "c1"}, PrereqState{}, "could-not-check never clears"},
		"other object":   {[]string{"a/b#6", "c1"}, merged, "an unrelated object cannot clear it"},
		"other revision": {[]string{"a/b#5", "c2"}, merged, "wrong revision"},
		"not merged":     {[]string{"a/b#5", "c1"}, PrereqState{Readable: true}, "wrong revision"},
		"revoked":        {[]string{"a/b#5", "c1"}, PrereqState{Readable: true, Revoked: true, Ref: "c1", At: at("04:00")}, "later revoked"},
		"known before":   {[]string{"a/b#5", "c1"}, PrereqState{Readable: true, Ref: "c1", At: at("02:00")}, "already had when they blocked"},
	} {
		got := c.stands(test.cited, test.now, at("03:00"))
		if (got == "") != (test.want == "") || !strings.Contains(got, test.want) {
			t.Errorf("%s: got %q, want %q", name, got, test.want)
		}
	}
}
