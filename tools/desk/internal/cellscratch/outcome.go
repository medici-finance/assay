package cellscratch

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"strings"
	"time"
)

// outcomeName holds what the last applied sweep measured. The maintenance.stamp prefix
// keeps the sweep's inventory from treating it as scratch.
const outcomeName = maintenanceStampName + ".outcome"

// outcomeLimit bounds each record ReadOutcome reads.
const outcomeLimit = 4096

// Outcome is the result of the last applied sweep that got as far as its accounting.
type Outcome struct {
	At         time.Time `json:"at"`
	Bytes      int64     `json:"bytes"` // measured before the pass reclaimed anything
	Reclaimed  int64     `json:"reclaimed"`
	Budget     int64     `json:"budget"`
	OverBudget bool      `json:"over_budget"`
	Partial    bool      `json:"partial"`
	// FailedSince says a later periodic sweep did not finish cleanly. It is read from the
	// attempt record, never stored.
	FailedSince bool `json:"-"`
}

// recordOutcome replaces the stored outcome. One that cannot be written removes the older
// one, so a stale result never reads as the current one.
func (s *Store) recordOutcome(rep Report, budget int64) error {
	b, err := json.Marshal(Outcome{At: time.Now().UTC(), Bytes: rep.Bytes, Reclaimed: rep.Reclaimed,
		Budget: budget, OverBudget: rep.OverBudget, Partial: rep.Partial})
	if err == nil {
		err = s.atomic(outcomeName, b)
	}
	if err != nil {
		_ = s.root.Remove(outcomeName)
	}
	return err
}

// ReadOutcome reads the last recorded outcome under a scratch root. It takes no lock and
// creates nothing, so a diagnostic may call it. The error matches fs.ErrNotExist when no
// sweep has recorded one; FailedSince then still says whether a periodic sweep has failed.
func ReadOutcome(path string) (out Outcome, err error) {
	st, err := os.Lstat(path)
	if err != nil {
		return out, err
	}
	if !st.IsDir() || st.Mode().Perm()&0077 != 0 {
		return out, errors.New("scratch root must be a private real directory (0700)")
	}
	root, err := os.OpenRoot(path)
	if err != nil {
		return out, err
	}
	s := &Store{root: root}
	defer func() { _ = s.Close() }()
	// The attempt record is "<RFC3339Nano> <failures in a row>".
	var failed time.Time
	if b, attemptErr := s.read(maintenanceAttemptName, outcomeLimit); attemptErr == nil {
		stamp, _, _ := strings.Cut(string(b), " ")
		failed, _ = time.Parse(time.RFC3339Nano, stamp)
	}
	b, err := s.read(outcomeName, outcomeLimit)
	if errors.Is(err, fs.ErrNotExist) {
		return Outcome{FailedSince: !failed.IsZero()}, err
	}
	if err != nil {
		return out, err
	}
	if err = json.Unmarshal(b, &out); err != nil {
		return Outcome{}, err
	}
	if out.At.IsZero() {
		return Outcome{}, errors.New("damaged scratch sweep record")
	}
	out.FailedSince = failed.After(out.At)
	return out, nil
}
