package briefstore

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// Decision is what statusgen decided about one brief, in the fields the desk tools read.
type Decision struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Status  string `json:"status"`
	Bucket  string `json:"bucket"` // who the brief waits for, or "" for nobody
	NextAct string `json:"nextAct"`
	NextUp  int    `json:"nextUp"` // place in the queue, 0 when it is not offered
}

// Rework is the bucket of briefs whose last run failed and that wait for their implementer.
const Rework = "implementer rework"

// Decisions asks statusgen about every brief of a checkout, or of one of its commits when rev
// is set. It reads no remote.
func Decisions(root, rev string) ([]Decision, error) {
	args := []string{"decisions", "--root", root}
	if rev != "" {
		args = append(args, "--rev", rev)
	}
	out, err := exec.Command("statusgen", args...).Output()
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return nil, fmt.Errorf("statusgen decisions for %s: %w: %s", root, err, strings.TrimSpace(string(exit.Stderr)))
		}
		return nil, fmt.Errorf("statusgen decisions for %s: %w", root, err)
	}
	return parseDecisions(out)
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
