package change

import (
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

var humanGateLabels = map[string]bool{"human-gate": true, "human gate": true, "gate:human": true, "gate: human": true}

// OneWayLabels mark work that only a human may move on.
var OneWayLabels = []string{"human-only", "security", "gate:human", "gate: human"}

// HumanGate tells where an issue or a pull request declares that a human merges it, or "".
func HumanGate(title, body string, labels []string) string {
	for _, l := range labels {
		if l = strings.TrimSpace(l); humanGateLabels[strings.ToLower(l)] {
			return "label " + l
		}
	}
	for _, mark := range []string{"[human gate]", "[human-gate]"} {
		if strings.Contains(strings.ToLower(title), mark) {
			return "title marker " + mark
		}
	}
	for line := range strings.SplitSeq(body, "\n") {
		line = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(line)), ">")
		if line = strings.TrimSpace(line); line == "gate: human" || line == "gate:human" {
			return "body line 'Gate: human'"
		}
	}
	return ""
}

// AlreadyDone reports whether the audit log has the verb done for this head. An unreadable log says no: the write
// meter, which reads it next, refuses.
func AlreadyDone(repo string, pr int, head, verb string) bool {
	entries, _ := kit.LoadEntries()
	for _, e := range entries {
		if e.Repo == repo && e.Verb == verb && e.PR != nil && *e.PR == pr && e.HeadSHA != nil && *e.HeadSHA == head &&
			(e.Result == kit.ResultOK || e.Result == kit.ResultNoop) {
			return true
		}
	}
	return false
}
