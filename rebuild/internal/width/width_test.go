package width

import (
	"strings"
	"testing"
	"time"
)

func says(t *testing.T, err error, want string) {
	t.Helper()
	if want == "" && err != nil || want != "" && (err == nil || !strings.Contains(err.Error(), want)) {
		t.Errorf("got %v, want %q", err, want)
	}
}

func TestCeilings(t *testing.T) {
	for name, c := range map[string]struct {
		p     policy
		limit int
		err   string
	}{
		"declared":     {policy{declaredMax: 5, hourly: 20, perItem: 1}, 5, ""},
		"budget":       {policy{declaredMax: 5, hourly: 6, perItem: 2}, 3, ""},
		"no item cost": {policy{declaredMax: 5, hourly: 6}, 5, ""},
		"nothing left": {policy{declaredMax: 5, hourly: 1, perItem: 2}, 0, "refused: the computed maximum width for x is 0 — below one"},
		"token":        {policy{declaredMax: 50, hourly: 60, perItem: 1, sharesToken: true}, 8, ""},
	} {
		t.Run(name, func(t *testing.T) {
			n, _, err := Pool{"x", c.p}.Max()
			if says(t, err, c.err); n != c.limit {
				t.Errorf("limit %d, want %d", n, c.limit)
			}
		})
	}
	t.Setenv(EnvTokenTrip, "1")
	_, _, err := Pool{"x", policy{declaredMax: 5, hourly: 5, perItem: 1, sharesToken: true}}.Max()
	says(t, err, `could-not-check: ASSAY_TOKEN_CONCURRENCY_TRIP="1" is not an integer >= 2`)
	_, err = Pool{Loop: "x"}.Capacity("o/r", 0, time.Now())
	says(t, err, "x has no per-item write cost; capacity cannot be derived")
	_, err = Pool{Loop: "x"}.Capacity(" ", 0, time.Now())
	says(t, err, "needs a repo")
}

func TestEffectiveNeverWidensThroughABreaker(t *testing.T) {
	p := Pool{"x", policy{width: 3, declaredMax: 5, hourly: 60, perItem: 1}}
	for _, c := range []struct {
		requested, inFlight int
		open                bool
		want                int
	}{{4, 1, true, 1}, {4, 1, false, 4}, {0, 1, false, 3}, {9, 1, false, 5}} {
		if n, err := p.Effective(c.requested, c.inFlight, c.open); n != c.want || err != nil {
			t.Errorf("%+v: %d, %v", c, n, err)
		}
	}
	p.perItem = 100
	if n, err := p.Effective(4, 2, false); n != 2 || err == nil {
		t.Errorf("without a ceiling: %d, %v", n, err)
	}
}

func TestStore(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	now := time.Now()
	says(t, Save(Entry{Loop: "no-such"}), `refused: "no-such" is not a loop this roster recognises`)
	_, err := Load("no-such", now)
	says(t, err, `refused: "no-such" is not a loop this roster recognises. Known loop names:`)
	p, err := For("worker-desk")
	says(t, err, "")
	_, _, err = p.CurrentIn("relative", now)
	says(t, err, "width state directory must be absolute")
	says(t, Save(Entry{Loop: p.Loop, Width: 99, SetBy: "me", Updated: now.UTC().Format(time.RFC3339)}), "")
	n, source, err := p.Current(now)
	if says(t, err, ""); n != 12 || !strings.HasSuffix(source, "(stored 99, clamped to the current ceiling)") {
		t.Errorf("%d, %s", n, source)
	}
	if n, source, _ = p.Current(now.Add(2 * TTL)); n != 8 || source != "shipped default" {
		t.Errorf("expired: %d, %s", n, source)
	}
}
