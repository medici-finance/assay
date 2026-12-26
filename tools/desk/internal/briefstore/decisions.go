package briefstore

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strings"
)

// Decision is what statusgen decided about one brief, in the fields the desk tools read.
type Decision struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Status  string `json:"status"`
	Bucket  string `json:"bucket"` // who the brief waits for, or "" for nobody
	NextAct string `json:"nextAct"`
}

// Rework is the bucket of briefs whose last run failed and that wait for their implementer.
const Rework = "implementer rework"

// Decisions asks statusgen about every brief of a checkout, or of one of its commits when rev
// is set. It reads no remote.
func Decisions(root, rev string) ([]Decision, error) {
	out, err := ask("decisions", root, rev)
	if err != nil {
		return nil, err
	}
	return parseDecisions(out)
}

// Board is one answer of statusgen about a checkout: every decision, and the work to hand out next,
// best first. It reads the claims as the role in charge. While they are not known, some of that work
// may have begun: Unqueued says why there is no queue.
type Board struct {
	Decisions []Decision
	Queue     []string
	Unqueued  string
}

// AskBoard has everything judged once; asking for the parts one by one judges every brief each time.
func AskBoard(root, rev string) (*Board, error) {
	out, err := ask("queue", root, rev, "--json", "--role-claims", "--decisions")
	if err != nil {
		return nil, err
	}
	var q struct {
		Rows []struct {
			Brief string `json:"brief"`
		} `json:"rows"`
		Known     bool        `json:"claimsKnown"`
		Why       string      `json:"claimsReason"`
		Decisions *[]Decision `json:"decisions"`
	}
	if err := json.Unmarshal(out, &q); err != nil {
		return nil, fmt.Errorf("statusgen queue for %s: %w", root, err)
	} else if q.Decisions == nil {
		return nil, fmt.Errorf("statusgen queue for %s left out the decisions; install the desk tools again, all of one version", root)
	}
	b := &Board{Decisions: *q.Decisions}
	if slices.ContainsFunc(b.Decisions, func(d Decision) bool { return d.ID == "" }) {
		return nil, fmt.Errorf("statusgen queue for %s gave a decision that names no brief", root)
	}
	if !q.Known {
		b.Unqueued = fmt.Sprintf("the claims of %s were not read, so nothing is handed out: %s", root, q.Why)
		return b, nil
	}
	for _, r := range q.Rows {
		b.Queue = append(b.Queue, r.Brief)
	}
	return b, nil
}

func ask(command, root, rev string, args ...string) ([]byte, error) {
	args = append([]string{command, "--root", root}, args...)
	if rev != "" {
		args = append(args, "--rev", rev)
	}
	out, err := exec.Command("statusgen", args...).Output()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		err = fmt.Errorf("%w: %s", err, strings.TrimSpace(string(exit.Stderr)))
	}
	if err != nil {
		return nil, fmt.Errorf("statusgen %s for %s: %w", command, root, err)
	}
	return out, nil
}

// Statuses says where each brief stands at rev. It is empty for a repository that keeps no
// records, whose tables the caller still reads.
func Statuses(root, rev string) (map[string]string, error) {
	if some, err := AnyConvertedAt(root, rev); err != nil || !some {
		return nil, err
	}
	ds, err := Decisions(root, rev)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, d := range ds {
		out[d.ID] = d.Status
	}
	return out, nil
}

func parseDecisions(out []byte) ([]Decision, error) {
	var ds []Decision
	lines := bufio.NewScanner(bytes.NewReader(out))
	lines.Buffer(nil, len(out)+1)
	for lines.Scan() {
		if len(bytes.TrimSpace(lines.Bytes())) == 0 {
			continue
		}
		var d Decision
		if err := json.Unmarshal(lines.Bytes(), &d); err != nil || d.ID == "" {
			return nil, fmt.Errorf("statusgen decisions printed a line that is not a brief: %w", errors.Join(err, errors.New("no id")))
		}
		ds = append(ds, d)
	}
	return ds, lines.Err()
}
