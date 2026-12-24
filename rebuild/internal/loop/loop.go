// Package loop holds what the desk loops share: the journal of what became of an item, the wall-clock policy for running
// work, and the row of a brief on its board.
package loop

import (
	"encoding/json"
	"errors"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// Event is one step in the life of an item.
type Event struct {
	Loop    string `json:"loop"`
	Item    string `json:"item"`
	RunID   string `json:"runID"`
	Tier    string `json:"tier,omitempty"`
	Outcome string `json:"outcome,omitempty"`
	Note    string `json:"note,omitempty"`
}

// Journal writes an event to the audit log. verb is claim, dispatch, land, release or reclaim.
func (e Event) Journal(verb, result string) {
	detail, _ := json.Marshal(e)
	_ = kit.Log(kit.Entry{Tool: "loopengine", Verb: verb, Result: result, Detail: string(detail)})
}

// RowStatus is the status of a brief, "stream/NN", in the brief table of its board.
func RowStatus(board, item string) (string, error) {
	number := strings.TrimSpace(item[strings.LastIndex(item, "/")+1:])
	if number == "" {
		return "", errors.New("item " + item + " has no NN component")
	}
	for line := range strings.SplitSeq(board, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "|") {
			continue
		}
		cells := strings.Split(strings.TrimSuffix(line[1:], "|"), "|")
		if len(cells) >= 5 && strings.TrimSpace(cells[0]) == number {
			return strings.ToLower(strings.TrimSpace(cells[4])), nil
		}
	}
	return "", errors.New("no brief row for " + number + " in the board README")
}
