package report

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
)

const (
	triageDays = 3
	ratePeriod = 7
)

// untriaged: nobody has decided anything about the idea yet, whatever note follows the word.
func (e Entry) untriaged() bool {
	rest, ok := strings.CutPrefix(e.Status, "new")
	return e.Status == "" || ok && (rest == "" || !letter(rest[0]))
}

func letter(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' }

// age is whole days since the entry's date; false when it has none.
func (x *Q) age(e Entry) (int, bool) {
	at, err := time.Parse(time.DateOnly, e.Date)
	return int(x.Now.Sub(at).Hours() / 24), err == nil
}

func intakeDebt(x *Q) Obj {
	waiting, over, oldest := 0, 0, 0
	for _, e := range x.Intake {
		if !e.untriaged() {
			continue
		}
		waiting++
		if n, ok := x.age(e); ok {
			oldest = max(oldest, n)
			if n > triageDays {
				over++
			}
		}
	}
	if why := x.unread(partIntake); why != "" {
		return Obj{{"state", stateUnknown}, {"reason", why}, {"untriaged", nil}, {"over_threshold", nil}, {"threshold_days", triageDays}, {"oldest_days", nil}}
	}
	return Obj{{"state", stateMeasured}, {"untriaged", waiting}, {"over_threshold", over}, {"threshold_days", triageDays}, {"oldest_days", oldest}}
}

func (e Entry) field(key string) string {
	if v := e.Fields[key]; v != nil {
		return strings.TrimSpace(fmt.Sprint(v))
	}
	return ""
}

// split parts a status like "scoped → stream" into the word and what it points at.
func (e Entry) split() (word, target string) {
	end := strings.IndexFunc(e.Status, func(r rune) bool { return r != '-' && (r > 'z' || !letter(byte(r))) })
	if end < 0 {
		return strings.ToLower(e.Status), ""
	}
	word, rest := strings.ToLower(e.Status[:end]), strings.TrimSpace(e.Status[end:])
	for _, arrow := range []string{"→", "->"} {
		if t, ok := strings.CutPrefix(rest, arrow); ok {
			return word, strings.TrimSpace(t)
		}
	}
	return word, ""
}

// became says what a triaged idea turned into; "" when the entry does not say it in a readable way.
func (e Entry) became() (exit, artifact string) {
	word, target := e.split()
	target = cmp.Or(e.field("scoped-to"), target)
	issue := strings.TrimSpace(strings.TrimPrefix(strings.ToLower(target), "issue"))
	switch word {
	case "scoped", "adopted":
		switch {
		case word == "scoped" && strings.HasPrefix(target, "F-") && slug(target[2:]):
			return "finding", target
		case word == "scoped" && strings.HasPrefix(issue, "#") && number(issue[1:]):
			return "bug", issue
		case slug(target):
			return "placeholder", target
		}
	case "decision-needed":
		if ref := strings.TrimPrefix(cmp.Or(e.field("decision-issue"), issue), "#"); number(ref) {
			return "needs-decision", "#" + ref
		}
	case "watching", "rejected":
		return "rejected-watching", ""
	}
	return "", ""
}

func number(s string) bool {
	return s != "" && strings.Trim(s, "0123456789") == "" && s[0] != '0'
}

// slug accepts a stream name or a brief id.
func slug(s string) bool {
	return s != "" && s[0] != '-' && !strings.ContainsFunc(s, func(r rune) bool {
		return r > 'z' || r != '-' && r != '/' && !letter(byte(r))
	})
}

func intakeExits(x *Q) Obj {
	if why := x.unread(partIntake); why != "" {
		return Obj{{"state", stateUnknown}, {"reason", why}, {"stamped", nil}, {"unstamped", nil}, {"unmapped", nil}, {"items", []Obj{}}}
	}
	rows, n := []Obj{}, map[string]int{}
	for _, e := range x.Intake {
		if e.untriaged() {
			continue
		}
		exit, artifact := e.became()
		row := Obj{{"item", e.ID}, {"exit", exit}, {"artifact", artifact}, {"opened", e.Date}, {"triaged", e.field("triaged")},
			{"by", e.field("triaged-by")}, {"tier", e.field("triager-tier")}, {"handoff", e.field("handoff")}}
		switch {
		case exit == "":
			n["unmapped"]++
		case e.field("triaged") == "" || e.field("triaged-by") == "" || e.field("triager-tier") == "":
			n["unstamped"]++
		default:
			n["stamped"]++
		}
		rows = append(rows, row)
	}
	return Obj{{"stamped", n["stamped"]}, {"unstamped", n["unstamped"]}, {"unmapped", n["unmapped"]}, {"items", rows}}
}

// A park counts only with a person's name on it, as lint has it.
var person = regexp.MustCompile(`^human:[A-Za-z0-9]`)

func alarms(x *Q) Obj {
	if why := x.unread(partFindings); why != "" {
		return Obj{{"date", x.Now.Format(time.DateOnly)}, {"state", stateUnknown}, {"reason", why}, {"opened", nil}, {"opened_last_week", nil},
			{"per_week", nil}, {"active", nil}, {"flood", nil}, {"past_standing", nil}}
	}
	opened, recent, over := 0, 0, 0
	first := ""
	groups := map[string][]Obj{}
	undated := []string{}
	for _, f := range x.Findings {
		days, ok := x.age(f)
		if !ok {
			undated = append(undated, f.ID)
			continue
		}
		opened++
		if days <= ratePeriod {
			recent++
		}
		if first == "" || f.Date < first {
			first = f.Date
		}
		if f.Status == "resolved" {
			continue
		}
		until := f.field("parked-until")
		row := Obj{{"id", f.ID}, {"days", days}, {"title", f.Title}}
		switch end, err := time.Parse(time.DateOnly, until); {
		case err == nil && !x.Now.Before(end):
			groups["expired"] = append(groups["expired"], append(row, Field{"parked_until", until}))
		case err == nil && person.MatchString(f.field("parked-by")) && f.field("parked-reason") != "":
			groups["parked"] = append(groups["parked"], append(row, Field{"parked_until", until}))
		default:
			if days > x.Standing {
				over++
			}
			groups["standing"] = append(groups["standing"], row)
		}
	}
	span := ratePeriod
	if at, err := time.Parse(time.DateOnly, first); err == nil {
		span = max(span, int(x.Now.Sub(at).Hours()/24))
	}
	for _, g := range groups {
		slices.SortStableFunc(g, func(a, b Obj) int { return b.Get("days").(int) - a.Get("days").(int) })
	}
	active := len(groups["standing"]) + len(groups["expired"])
	return Obj{{"date", x.Now.Format(time.DateOnly)}, {"opened", opened}, {"opened_last_week", recent},
		{"per_week", round(float64(opened)*ratePeriod/float64(span), 100)}, {"active", active}, {"flood", active > x.Flood},
		{"flood_threshold", x.Flood}, {"standing_days", x.Standing}, {"past_standing", over}, {"undated", undated},
		{"parks_run_out", groups["expired"]}, {"parked", groups["parked"]}, {"standing", groups["standing"]}}
}
