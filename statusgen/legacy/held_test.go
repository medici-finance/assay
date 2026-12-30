package legacy

import (
	"reflect"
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
	two := strings.ReplaceAll(line, "demo:01", "demo:02")
	older := job(71, "writer[bot]", list(two))
	const none = "reconcile --apply: wrote 0 row(s)\n"
	names := func(s string) Landing { return job(71, "writer[bot]", none+"reconcile --apply: held "+s+"\n") }
	wrote := func(row string) Landing { return job(71, "", "reconcile --apply: wrote 1 row(s)\n  "+row+"\n") }
	other := job(71, "", list(strings.ReplaceAll(two, "#7 (merged 0123456)", "#6 (merged 6666666)")))
	both := job(71, "", strings.Replace(list(line+two), "held 1", "held 2", 1))
	for name, c := range map[string]struct {
		in   []Landing
		want string
		prob int
	}{
		"a held row":              {[]Landing{job(71, "writer[bot]", list(line+"      would add: a rule\n"))}, "demo/01#7@0123456789", 0},
		"plain id, in progress":   {[]Landing{job(71, "", list("  demo/01   in-progress -> implemented   [PR o/r#7 (merged 0123456)]\n"))}, "demo/01#7@0123456789", 0},
		"only the newest report":  {[]Landing{job(71, "", none), older}, "", 0},
		"somebody else":           {[]Landing{job(72, "ann", list(line))}, "", 0},
		"the writer's name":       {[]Landing{job(72, "writer[bot]", list(line))}, "", 0},
		"a writer without an id":  {[]Landing{job(0, "noid[bot]", list(line))}, "", 0},
		"forged newest is passed": {[]Landing{job(72, "writer[bot]", list(line)), older}, "demo/02#7@0123456789", 0},
		"another subject":         {[]Landing{retitled}, "", 0},
		"no report":               {[]Landing{job(71, "", line)}, "", 0},
		"after the list":          {[]Landing{job(71, "", list(line)+"notes\n"+two)}, "demo/01#7@0123456789", 0},
		"no merge named":          {[]Landing{job(71, "", list("  demo/01   todo -> implemented   [PR #7]\n"))}, "", 1},
		"words after the row":     {[]Landing{job(71, "", list(strings.TrimSuffix(line, "\n")+" and more\n"))}, "", 1},
		"another status":          {[]Landing{job(71, "", list("  demo/01   implemented -> verified   [PR #7 (merged 0123456)]\n"))}, "", 1},
		"another repository":      {[]Landing{job(71, "", list(strings.ReplaceAll(line, "self", "other")))}, "", 1},
		"fewer rows than held":    {[]Landing{job(71, "", strings.Replace(list(line), "held 1", "held 2", 1))}, "demo/01#7@0123456789", 1},
		"no rows":                 {[]Landing{job(71, "", list("")), older}, "", 1},
		"names":                   {[]Landing{names("2 brief(s): demo/01, demo/02"), both}, "demo/01#7@0123456789demo/02#7@0123456789", 0},
		"names, two reports":      {[]Landing{names("2 brief(s): demo/01, demo/02"), older, both}, "demo/01#7@0123456789demo/02#7@0123456789", 0},
		"names, the newest row":   {[]Landing{names("1 brief(s): demo/02"), older, other}, "demo/02#7@0123456789", 0},
		"names, names between":    {[]Landing{names("1 brief(s): demo/02"), names("2 brief(s): demo/01, demo/02"), job(71, "", none), older}, "demo/02#7@0123456789", 0},
		"names, one let go":       {[]Landing{names("1 brief(s): demo/01"), both}, "demo/01#7@0123456789", 0},
		"names, none any more":    {[]Landing{job(71, "", none), names("1 brief(s): demo/02"), older}, "", 0},
		"names, unexplained":      {[]Landing{names("2 brief(s): demo/01, demo/02"), older}, "demo/02#7@0123456789", 1},
		"names, on record":        {[]Landing{names("2 brief(s): demo/02, demo/08"), older}, "demo/02#7@0123456789", 0},
		"names, a forged row":     {[]Landing{names("1 brief(s): demo/01"), job(72, "writer[bot]", list(line))}, "", 1},
		"names, a forged subject": {[]Landing{names("1 brief(s): demo/01"), retitled}, "", 1},
		"names, a row in notes":   {[]Landing{names("1 brief(s): demo/01"), job(71, "", none+"notes\n"+line)}, "", 1},
		"names, a foreign row":    {[]Landing{names("1 brief(s): demo/01"), job(71, "", list(strings.ReplaceAll(line, "self", "other")))}, "", 1},
		"names, written since": {[]Landing{names("1 brief(s): demo/01"), wrote("demo/01 todo -> implemented   [#9 @ 9999999]"), job(71, "", list(line))},
			"", 1},
		"names, written since, old": {[]Landing{names("1 brief(s): demo/01"), wrote("x:self:demo:01   todo -> implemented   docs/streams/demo/README.md   [PR #9 (merged 9999999)]"),
			job(71, "", list(line))}, "", 1},
		"names, a row twice":     {[]Landing{names("1 brief(s): demo/01"), job(71, "", strings.Replace(list(line+strings.Replace(line, "#7", "#8", 1)), "held 1", "held 2", 1))}, "", 1},
		"names, foreign":         {[]Landing{names("1 brief(s): x:other:demo:02"), older}, "", 1},
		"names, one twice":       {[]Landing{names("2 brief(s): demo/02, demo/02"), older}, "demo/02#7@0123456789", 1},
		"names, fewer than held": {[]Landing{names("3 brief(s): demo/02"), older}, "demo/02#7@0123456789", 1},
		"names, more than held":  {[]Landing{names("1 brief(s): demo/01, demo/02"), both}, "demo/01#7@0123456789demo/02#7@0123456789", 1},
		"names, an empty one":    {[]Landing{names("2 brief(s): demo/02, "), older}, "demo/02#7@0123456789", 1},
		"names, wrapped":         {[]Landing{names("2 brief(s): demo/02,\n  demo/01"), both}, "", 2},
		"a number and no names":  {[]Landing{names("2 brief(s)"), older}, "", 1},
		"held none":              {[]Landing{names("0 brief(s)"), older}, "", 0},
		"an endless number":      {[]Landing{names("99999999999999999999 brief(s): demo/02"), older}, "demo/02#7@0123456789", 1},
		"held without a number":  {[]Landing{names("demo/02"), older}, "", 1},
		"other words for it":     {[]Landing{names("2 rows: demo/02, demo/01"), older}, "", 1},
		"words after the names":  {[]Landing{names("1 brief(s): demo/02 and more"), older}, "", 1},
		"held, set in":           {[]Landing{job(71, "", none+"  reconcile --apply: held 1 brief(s): demo/02\n"), older}, "", 1},
		"held, another command":  {[]Landing{job(71, "", "reconcile: Held 1 brief(s): demo/02\n"), older}, "", 1},
		"held is a stream":       {[]Landing{wrote("held/01 todo -> implemented   [#9 @ 9999999]"), older}, "", 0},
	} {
		events, prob := Held(c.in, writers, func(s string) (fact.ID, bool) {
			s = strings.TrimPrefix(s, "x:self:")
			return fact.ID(strings.ReplaceAll(s, ":", "/")), strings.Count(s, ":") < 2
		}, func(s string) (string, time.Time) { return s + "789", at }, func(id fact.ID) bool { return id == "demo/08" })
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

func TestWrote(t *testing.T) {
	at := time.Date(2030, 1, 2, 0, 0, 0, 0, time.UTC)
	full, longer := strings.Repeat("0123456789", 4), strings.Repeat("01234567", 8)
	row := func(id, move, at string) string { return "  " + id + " " + move + "   [#7 @ " + at + "]\n" }
	good := row("demo/02", "todo -> implemented", full)
	for name, c := range map[string]struct{ rows, want string }{
		"todo":                 {row("demo/01", "todo -> implemented", full), "demo/01@" + full},
		"in progress":          {row("demo/01", "in-progress -> implemented", full), "demo/01@" + full},
		"a longer hash":        {row("demo/01", "todo -> implemented", longer), "demo/01@" + longer},
		"an older layout":      {"  x:self:demo:01   todo -> implemented   docs/streams/demo/README.md   [PR #7 (merged 0123456)]\n", "demo/01@0123456"},
		"after another move":   {row("demo/01", "implemented -> verified", full) + good, "demo/02@" + full},
		"to another state":     {row("demo/01", "todo -> verified", full), ""},
		"from another state":   {row("demo/01", "blocked -> implemented", full), ""},
		"a short hash":         {row("demo/01", "todo -> implemented", full[1:]), ""},
		"no hash":              {row("demo/01", "todo -> implemented", strings.Repeat("g", 40)), ""},
		"words after it":       {strings.TrimSuffix(row("demo/01", "todo -> implemented", full), "\n") + " x\n", ""},
		"after the list":       {"notes\n" + good, ""},
		"after an empty line":  {"\n" + good, ""},
		"after a line set out": {row("demo/01", "todo -> implemented", full) + " and\n" + good, "demo/01@" + full},
		"of another repo":      {row("x:other:demo:01", "todo -> implemented", full), ""},
	} {
		l := Landing{By: fact.Actor{UID: 71}, At: at, Subject: "chore(board): reconcile 2030-01-02", Body: "reconcile --apply: wrote 1 row(s)\n" + c.rows}
		got := ""
		for _, e := range Wrote([]Landing{l}, []fact.Actor{{UID: 71}}, func(s string) (fact.ID, bool) {
			s = strings.TrimPrefix(s, "x:self:")
			return fact.ID(strings.ReplaceAll(s, ":", "/")), strings.Count(s, ":") < 2
		}, func(s string) (string, time.Time) { return s, at }) {
			got += string(e.Brief) + "@" + e.Commit
		}
		if got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

// Checks finds the same in what AskedIn gives as in the whole page.
func TestAskedInHoldsEveryCheck(t *testing.T) {
	const verify = "## Verify\n\n| # | Command | Expect |\n|---|---|---|\n| 1 | `make a` | exit 0 |\n| 2 | `make b` | exit 0 |"
	for name, c := range map[string]struct {
		body string
		n    int
	}{
		"in the middle": {"# T\n\ntext\n\n" + verify + "\n\n## Evidence\n\nmore\n", 2},
		"at the end":    {"# T\n\n" + verify, 2},
		"at the start":  {verify + "\n## Evidence", 2},
		"none":          {"# T\n\ntext\n", 0},
	} {
		whole, asked := Checks(c.body), Checks(AskedIn(c.body))
		if len(whole) != c.n || !reflect.DeepEqual(whole, asked) {
			t.Errorf("%s: %+v, want %+v", name, asked, whole)
		}
	}
	if got := AskedIn("# T\n\n" + verify + "\n\n## Evidence\n\nmore\n"); strings.Contains(got, "more") || strings.Contains(got, "# T\n") {
		t.Errorf("it holds other sections: %q", got)
	}
}
