package report

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
)

// The files of one telemetry window. They are collected elsewhere and handed in as Q.Files.
var GateFiles = []string{"pr-verdicts.json", "defect-findings.json", "gates.json", "audit.jsonl"}

type prVerdict struct {
	Number     int    `json:"number"`
	AppVerdict string `json:"appVerdict"`
	Outcome    string `json:"outcome"`
}

type defect struct {
	PR int `json:"pr"`
}

type gateClass struct {
	Class          string `json:"class"`
	MutationTested bool   `json:"mutationTested"`
	AuditSourced   bool   `json:"auditSourced"`
	Fires          *[]struct {
		PR            int   `json:"pr"`
		BlockedDefect *bool `json:"blockedDefect"`
	} `json:"fires"`
}

type auditLine struct {
	Tool   string `json:"tool"`
	Verb   string `json:"verb"`
	PR     *int   `json:"pr"`
	Result string `json:"result"`
}

// auditFires says which lines of the audit log count as a firing of a gate class.
var auditFires = map[string]func(auditLine) bool{
	"deskpost-refusal":                func(l auditLine) bool { return l.Result == "refused" },
	"app-review-request-changes":      posted("review:request-changes", "review:correctness:request-changes"),
	"security-review-request-changes": posted("review:security:request-changes"),
}

func posted(verbs ...string) func(auditLine) bool {
	return func(l auditLine) bool { return l.Tool == "deskpost" && slices.Contains(verbs, l.Verb) }
}

// rows decodes one file. A file that is missing, broken or holds nothing recognisable is a reason,
// not an empty list.
func rows[T any](x *Q, file string, known func(T) bool) (out []T, why string) {
	raw, ok := x.Files[file]
	if !ok {
		return nil, file + " is missing"
	}
	var all []T
	if bytes.HasPrefix(bytes.TrimSpace(raw), []byte("[")) {
		if err := json.Unmarshal(raw, &all); err != nil {
			return nil, file + ": " + err.Error()
		}
	} else {
		for line := range bytes.Lines(raw) {
			if len(bytes.TrimSpace(line)) == 0 {
				continue
			}
			var v T
			if err := json.Unmarshal(line, &v); err != nil {
				return nil, file + ": " + err.Error()
			}
			all = append(all, v)
		}
		if len(all) == 0 {
			return nil, file + " is empty; a log without lines was not collected"
		}
	}
	for _, v := range all {
		if known(v) {
			out = append(out, v)
		}
	}
	if len(all) > 0 && out == nil {
		return nil, fmt.Sprintf("%s: none of %d entries has the expected fields", file, len(all))
	}
	return out, ""
}

func ratio(n, of int, why string) Obj {
	if why != "" {
		return Obj{{"state", stateUnknown}, {"reason", why}}
	}
	return Obj{{"state", stateOK}, {"count", n}, {"of", of}, {"few", of < fewest}}
}

func firstWhy(whys ...string) string {
	for _, w := range whys {
		if w != "" {
			return w
		}
	}
	return ""
}

func gateTelemetry(x *Q) Obj {
	prs, noPRs := rows(x, "pr-verdicts.json", func(v prVerdict) bool { return v.Number != 0 })
	defects, noDefects := rows(x, "defect-findings.json", func(d defect) bool { return d.PR != 0 })
	gates, noGates := rows(x, "gates.json", func(g gateClass) bool { return g.Class != "" })
	audit, noAudit := rows(x, "audit.jsonl", func(l auditLine) bool { return l.Tool != "" && l.Result != "" })
	// Every tool writes this log. Without one line of the tool that posts, what it did was not collected.
	if noAudit == "" && !slices.ContainsFunc(audit, func(l auditLine) bool { return l.Tool == "deskpost" }) {
		noAudit = "audit.jsonl holds no line of deskpost, so what it did was not collected"
	}

	approved, overruled := 0, 0
	merged, named := map[int]bool{}, map[int]bool{}
	for _, p := range prs {
		if p.AppVerdict != "APPROVED" {
			continue
		}
		approved++
		switch p.Outcome {
		case "merged":
			merged[p.Number] = true
		case "human-rejected", "reworked", "closed-unmerged":
			overruled++
		}
	}
	for _, d := range defects {
		if merged[d.PR] {
			named[d.PR] = true
		}
	}
	ready, undone := map[int]bool{}, map[int]bool{}
	for _, l := range audit {
		if l.Tool != "deskpost" || l.PR == nil {
			continue
		}
		if l.Verb == "ready" && l.Result == stateOK || l.Verb == "ready-reversal" {
			ready[*l.PR] = true
		}
		if l.Verb == "ready-reversal" {
			undone[*l.PR] = true
		}
	}
	noUndo := noAudit
	if noUndo == "" && len(undone) == 0 {
		noUndo = "no tool records a reversal, so none seen does not mean none happened"
	}
	classes := []Obj{}
	for _, g := range gates {
		row := Obj{{"class", g.Class}, {"tested", g.MutationTested}}
		if !g.AuditSourced {
			if g.Fires == nil {
				classes = append(classes, append(row, Field{"state", stateUnknown}, Field{"reason", "gates.json does not say when it fired"}))
				continue
			}
			caught, open := 0, 0
			for _, f := range *g.Fires {
				switch {
				case f.BlockedDefect == nil:
					open++
				case *f.BlockedDefect:
					caught++
				}
			}
			classes = append(classes, append(row, Field{"fires", len(*g.Fires)}, Field{"caught", caught}, Field{"undecided", open}))
			continue
		}
		match, why := auditFires[g.Class], noAudit
		if match == nil {
			why = "nothing says which audit lines are this gate"
		}
		if why != "" {
			classes = append(classes, append(row, Field{"state", stateUnknown}, Field{"reason", why}))
			continue
		}
		n := 0
		for _, l := range audit {
			if match(l) {
				n++
			}
		}
		classes = append(classes, append(row, Field{"fires", n}, Field{"undecided", n}))
	}
	slices.SortFunc(classes, func(a, b Obj) int {
		return slices.Compare([]byte(a.Get("class").(string)), []byte(b.Get("class").(string)))
	})
	state := stateOK
	if why := firstWhy(noPRs, noDefects, noGates, noAudit, noUndo); why != "" {
		state = stateUnknown
	}
	return Obj{{"state", state},
		{"approved_then_overruled", ratio(overruled, approved, noPRs)},
		{"merged_then_defect", ratio(len(named), len(merged), firstWhy(noDefects, noPRs))},
		{"ready_then_undone", ratio(len(undone), len(ready), noUndo)},
		{"gates_unread", noGates}, {"gates", classes}}
}
