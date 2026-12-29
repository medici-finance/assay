package forge

import (
	"context"
	"testing"
)

// Who put a label on and who took it off is known only from an answer that is whole. Anything else is
// named as missing, and never looks like an issue whose labels nobody touched.
func TestLabelsThatWereNotRead(t *testing.T) {
	const whole = `{"schema":1,"items":[{"repo":"acme/app","number":7,"labelEvents":{"complete":true,"events":[{"label":"go","removed":true,"createdAt":"2026-11-02T00:00:00Z","actorLogin":"app/worker","actorId":11}]}}]}`
	for name, c := range map[string]struct {
		answer string // "" is refused
		ok     bool
	}{
		"whole":                     {whole, true},
		"refused":                   {"", false},
		"no output":                 {" ", false},
		"cut off":                   {whole[:len(whole)-9], false},
		"another form":              {`{"schema":2,"items":[]}`, false},
		"no items":                  {`{"schema":1,"items":[]}`, false},
		"only a reason":             {`{"schema":1,"items":[],"partial":[{"repo":"acme/app","number":7,"reason":"HTTP 502"}]}`, false},
		"an item without the kind":  {`{"schema":1,"items":[{"repo":"acme/app","number":7}]}`, false},
		"it does not say it is all": {`{"schema":1,"items":[{"repo":"acme/app","number":7,"labelEvents":{"events":[]}}]}`, false},
		"there is more":             {`{"schema":1,"items":[{"repo":"acme/app","number":7,"labelEvents":{"complete":false,"events":[]}}]}`, false},
		"another issue":             {`{"schema":1,"items":[{"repo":"acme/app","number":8,"labelEvents":{"complete":true,"events":[]}}]}`, false},
		"another repository":        {`{"schema":1,"items":[{"repo":"acme/other","number":7,"labelEvents":{"complete":true,"events":[]}}]}`, false},
	} {
		var asked []string
		a := map[string]string{"issue": answers["issue"], "comments--issue": answers["comments--issue"],
			"trust": `{"schema":1,"items":[{"repo":"acme/app","number":7,"trust":{"bodyHistoryKnown":true}}]}`}
		if c.answer != "" {
			a["label-events"] = c.answer
		}
		f := Load(context.Background(), Need{Repo: "acme/app", Issues: []int{7}, History: true, Run: fake(&asked, a)})
		i := f.Issues[7]
		if i == nil {
			t.Fatalf("%s: no issue: %v", name, f.Missing)
		}
		log, known := i.LabelLog.All()
		if known != c.ok || i.History != c.ok || (f.Missing["label-events issue 7"] == "") != c.ok {
			t.Errorf("%s: labels known %v, history known %v, missing %q", name, known, i.History, f.Missing)
		}
		if c.ok && (len(log) != 1 || log[0].By.Login != "app/worker" || log[0].By.UID != 11 || !log[0].Removed) {
			t.Errorf("%s: %+v", name, log)
		}
	}
}
