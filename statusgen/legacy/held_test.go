package legacy

import (
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
)

func TestHeld(t *testing.T) {
	at := time.Date(2030, 1, 2, 0, 0, 0, 0, time.UTC)
	writers := []fact.Actor{{Login: "writer[bot]", UID: 71, Kind: "app"}, {Login: "noid[bot]"}}
	const line = "  x:self:demo:01                           todo -> implemented   [PR #7 (merged 0123456)]\n"
	list := func(lines string) string {
		return "reconcile --apply: wrote 1 row(s)\n  x:self:demo:09   todo -> implemented   docs/streams/demo/README.md   [PR #9 (merged 9999999)]\n" +
			"reconcile --apply: held 1 row(s) — writing them would add a lint PROBLEM; not written\n" + lines
	}
	job := func(uid int64, login, body string) Landing {
		return Landing{By: fact.Actor{UID: uid, Login: login}, At: at, Subject: "chore(board): reconcile 2030-01-02", Body: body}
	}
	retitled := job(71, "writer[bot]", list(line))
	retitled.Subject += " again"
	older := job(71, "writer[bot]", list(strings.ReplaceAll(line, "demo:01", "demo:02")))
	for name, c := range map[string]struct {
		in   []Landing
		want string
		prob int
	}{
		"a held row":              {[]Landing{job(71, "writer[bot]", list(line+"      would add: a rule\n"))}, "demo/01#7@0123456789", 0},
		"plain id, in progress":   {[]Landing{job(71, "", list("  demo/01   in-progress -> implemented   [PR o/r#7 (merged 0123456)]\n"))}, "demo/01#7@0123456789", 0},
		"only the newest report":  {[]Landing{job(71, "", list("")), older}, "", 0},
		"somebody else":           {[]Landing{job(72, "ann", list(line))}, "", 0},
		"the writer's name":       {[]Landing{job(72, "writer[bot]", list(line))}, "", 0},
		"a writer without an id":  {[]Landing{job(0, "noid[bot]", list(line))}, "", 0},
		"forged newest is passed": {[]Landing{job(72, "writer[bot]", list(line)), older}, "demo/02#7@0123456789", 0},
		"another subject":         {[]Landing{retitled}, "", 0},
		"no report":               {[]Landing{job(71, "", line)}, "", 0},
		"after the list":          {[]Landing{job(71, "", list("")+"notes\n"+line)}, "", 0},
		"no merge named":          {[]Landing{job(71, "", list("  demo/01   todo -> implemented   [PR #7]\n"))}, "", 1},
		"words after the row":     {[]Landing{job(71, "", list(strings.TrimSuffix(line, "\n")+" and more\n"))}, "", 1},
		"another status":          {[]Landing{job(71, "", list("  demo/01   implemented -> verified   [PR #7 (merged 0123456)]\n"))}, "", 1},
		"another repository":      {[]Landing{job(71, "", list(strings.ReplaceAll(line, "self", "other")))}, "", 1},
	} {
		events, prob := Held(c.in, writers, func(s string) (fact.ID, bool) {
			s = strings.TrimPrefix(s, "x:self:")
			return fact.ID(strings.ReplaceAll(s, ":", "/")), strings.Count(s, ":") < 2
		}, func(s string) (string, time.Time) { return s + "789", at })
		got := ""
		for _, e := range events {
			got += string(e.Brief) + "#" + string(rune('0'+e.Delivery.PR)) + "@" + e.Delivery.Merge
			if e.Basis != fact.Inferred || e.Kind != fact.KDelivery || e.By.UID != 71 {
				t.Errorf("%s: %+v", name, e)
			}
		}
		if got != c.want || len(prob) != c.prob {
			t.Errorf("%s: %q %q, want %q and %d problems", name, got, prob, c.want, c.prob)
		}
	}
}

func TestBoardRow(t *testing.T) {
	for line, want := range map[string]string{
		"| 01 | [T](b.md) | 1 | M | implemented | 2026-01-02 | |": "01 implemented",
		"| 10a | T | `done` |":                   "10a done",
		"| 02 | T | Verified by hand | |":        " ",
		"| # | Brief | Status |":                 " ",
		"|---|---|":                              " ",
		"| 03 | about what is \\| done | todo |": "03 todo",
	} {
		if n, s := BoardRow(line); n+" "+string(s) != want {
			t.Errorf("%s: %q %q", line, n, s)
		}
	}
}
