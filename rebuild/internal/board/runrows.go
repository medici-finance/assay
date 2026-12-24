package board

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// The rows of one `verifyrun`: running them in turn, and the witness table that records what came of each.

const (
	stateSkipped = "skip"
	envBoundNote = "env-bound: runner-executed, not selected here"
	noInputsNote = "the row's host tag declares path inputs, which are admitted on the host lane only; the container-netns lane passes none, so the row cannot run as written here"
)

// rowRecord is what a witness table says of one row.
type rowRecord struct {
	id, command, state   string
	exit                 int
	output               string // the start of the output's sum
	date, tree           string
	runner, runnerSource string
	principal            string
	sandbox, lane        string
	rule, rule51         string
	reads, base          string
	note, tail           string
}

func exitCell(code int) string {
	if code < 0 {
		return "-"
	}
	return strconv.Itoa(code)
}

func before(first, note string) string {
	if first == "" || note == "" {
		return first + note
	}
	return first + "; " + note
}

// runRows runs the rows in root. Each record starts as a copy of from, which names the runner and the tree.
func (p *rowRunner) runRows(root string, rows []VerifyRow, from rowRecord) (out []rowRecord) {
	refused := ""
	var missing missingModules
	if p.sandbox == sandboxNetns {
		if why := onlyLoopback(); why != "" {
			refused = "--sandbox=" + sandboxNetns + " precheck refused the run: " + why +
				". This mode requires a container started with --network none, where loopback is the only interface up"
		}
		missing = missingFromImage(root)
	}
	lane := *p
	lane.refused, lane.approved = refused, p.sandbox == sandboxNetns && refused == ""
	for _, r := range rows {
		w := from
		w.id, w.command, w.exit, w.output = r.ID, r.Command, -1, ""
		_, cites := citedRule(r.Expect)
		switch {
		case r.Class == classCluster:
			probe := ""
			if found := probeScriptRe.FindAllString(strings.TrimSpace(r.Command), -1); len(found) > 0 {
				probe = filepath.Base(found[len(found)-1])
			}
			w.state, w.note = stateNotRun, "cluster-row (pod-runner-pending, probe="+probe+")"
		case p.ci && r.Classed && r.Class == classCheck:
			w.state, w.note = stateSkipped, envBoundNote
		case r.ProseLed != "":
			w.state, w.note = stateNotRun, proseNote(r)
		case cites:
			lane.runRule(root, r, &w)
		default:
			if lost := lane.recordRow(root, r, missing, &w); lost {
				return append(out, w)
			}
		}
		out = append(out, w)
	}
	return out
}

// recordRow runs a row's own command. lost is that its output could not be kept, which ends the run.
func (p *rowRunner) recordRow(root string, r VerifyRow, missing missingModules, w *rowRecord) (lost bool) {
	var res rowResult
	runner := *p
	runner.reads = p.reads.of(r)
	switch {
	case p.interrupted() != "":
		res = unrun("%s before this row started — it was not run", p.interrupted())
	case p.refused != "":
		w.sandbox, res = p.sandbox, unrun("%s", p.refused)
	case p.sandbox == sandboxNetns && declaresPaths(r):
		w.sandbox, res = p.sandbox, unrun(noInputsNote)
	case p.sandbox == sandboxNetns:
		w.sandbox, res = p.sandbox, runner.runRow(root, r, nil)
		if why := missing.stopped(res); why != "" {
			res.unrun, res.why = true, why
		}
	case r.Class == classCI:
		w.sandbox, res = sandboxUnshare, runner.runOffline(root, r)
	default:
		res = runner.runRow(root, r, nil)
	}
	w.exit, w.output = res.exit, outputSum(res.output)
	w.state, w.note = readExpect(r.Expect).verdict(res)
	hide := res.redact
	if hide == nil {
		hide = strings.NewReplacer()
	}
	w.note = before(res.forge, before(res.service, before(res.origin, hide.Replace(w.note))))
	if p.capture != nil && !res.unrun && in(w.state, statePass, stateFail) && p.capture(r.ID, res.output) != nil {
		w.state, w.note, lost = stateNotRun, "could not retain base primary output", true
	}
	if !res.unrun {
		if !in(r.Shell, "", "sh") {
			w.note = before("ran under `"+r.Shell+"`", w.note)
		}
		if w.tree != "" {
			if w.reads = res.reads; w.reads == "" {
				w.reads = readsCell(noRecorderHere())
			}
		}
	}
	if w.tail = res.tail(w.state); res.serviced {
		w.lane = witnessJob
	}
	if p.forgeLint && w.state == stateFail && !lost && p.interrupted() == "" && inForgeClass(r) {
		stamp, note := p.lintWithForge(root, w)
		w.rule51, w.note = stamp, before(w.note, hide.Replace(note))
	}
	return lost
}

func (w rowRecord) row() string {
	result, credit := w.state+" exit="+exitCell(w.exit), ""
	if w.state == stateAdded {
		result, credit = "author-added; execution exit="+exitCell(w.exit), "; no acceptance credit"
	}
	for _, part := range [][2]string{{" sandbox=", w.sandbox}, {" service-lane=", w.lane}, {" ", w.rule}, {" ", w.rule51}} {
		if part[1] != "" {
			result += part[0] + part[1]
		}
	}
	if result += credit; w.state == stateNotRun && w.note != "" {
		result += " — " + w.note
	}
	runner := w.runner + " @ " + w.tree
	if w.reads != "" {
		runner += " " + w.reads
	}
	for _, mark := range []string{w.principal, w.runnerSource} {
		if mark != "" {
			runner += " (" + mark + ")"
		}
	}
	line := fmt.Sprintf("| %s | %s | %s | sha256:%s | %s | %s |", w.id, codeSpan(w.command), result, w.output, w.date, runner)
	if w.base != "" {
		line += " " + w.base + " |"
	}
	return line
}

func recordTable(ws []rowRecord) string {
	lines := []string{witnessTable}
	if slices.ContainsFunc(ws, func(w rowRecord) bool { return w.base != "" }) {
		lines[0] = failFirstTable
	}
	for _, w := range ws {
		if w.state != stateSkipped {
			lines = append(lines, w.row())
		}
	}
	return strings.Join(lines, "\n")
}

// appendRecord puts a run's table at the end of a brief's Evidence section.
func appendRecord(path, table string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	lines := strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n")
	head, end := evidenceBounds(lines)
	if head < 0 {
		return fmt.Errorf("%s has no `## Evidence` section to append a witness to", path)
	}
	for end > head+1 && strings.TrimSpace(lines[end-1]) == "" {
		end--
	}
	block := []string{"", table}
	if end >= len(lines) || strings.TrimSpace(lines[end]) != "" {
		block = append(block, "")
	}
	return os.WriteFile(path, []byte(strings.Join(slices.Insert(lines, end, block...), "\n")), 0o644)
}
