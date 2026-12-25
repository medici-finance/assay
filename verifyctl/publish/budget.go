package publish

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/medici-finance/assay/verifyctl/record"
)

// MaxWritesPerHour is the house limit on writes to one repository.
const MaxWritesPerHour = 100

// ErrBudget means a write has to wait. Nothing was sent.
var ErrBudget = errors.New("write budget")

// Budget counts writes per repository over the last hour, in a file, so that a restart
// does not start the hour again. It also holds back everything while GitHub limits us.
type Budget struct {
	file  string
	limit int
	now   func() time.Time
}

type budgetState struct {
	Writes map[string][]int64 `json:"writes"`
	Until  int64              `json:"until"`
}

// NewBudget allows limit writes an hour to each repository.
func NewBudget(file string, limit int, now func() time.Time) (*Budget, error) {
	if limit < 1 || limit > MaxWritesPerHour {
		return nil, fmt.Errorf("%d writes an hour is not between 1 and %d", limit, MaxWritesPerHour)
	}
	return &Budget{file, limit, now}, nil
}

// Take counts one write before it is sent, so a crash can only make the count too high.
func (b *Budget) Take(repo string) error {
	var s budgetState
	if err := readJSON(b.file, &s); err != nil {
		return err
	}
	now := b.now()
	if err := s.held(now); err != nil {
		return err
	}
	if s.Writes == nil {
		s.Writes = map[string][]int64{}
	}
	for r, times := range s.Writes {
		var kept []int64
		for _, t := range times {
			if now.Sub(time.Unix(t, 0)) < time.Hour {
				kept = append(kept, t)
			}
		}
		if s.Writes[r] = kept; len(kept) == 0 {
			delete(s.Writes, r)
		}
	}
	repo = strings.ToLower(repo)
	if n := len(s.Writes[repo]); n >= b.limit {
		return fmt.Errorf("%w: %s had %d writes in the last hour", ErrBudget, repo, n)
	}
	s.Writes[repo] = append(s.Writes[repo], now.Unix())
	return writeJSON(b.file, s)
}

// Held returns an error while GitHub is limiting us.
func (b *Budget) Held() error {
	var s budgetState
	if err := readJSON(b.file, &s); err != nil {
		return err
	}
	return s.held(b.now())
}

func (s budgetState) held(now time.Time) error {
	if until := time.Unix(s.Until, 0); now.Before(until) {
		return fmt.Errorf("%w: GitHub is limiting the rate until %s", ErrBudget, until.UTC().Format(time.RFC3339))
	}
	return nil
}

// Hold stops every write until the given time.
func (b *Budget) Hold(until time.Time) error {
	var s budgetState
	if err := readJSON(b.file, &s); err != nil {
		return err
	}
	s.Until = max(s.Until, until.Unix())
	return writeJSON(b.file, s)
}

// readJSON leaves v alone when the file does not exist. A damaged file is an error.
func readJSON(file string, v any) error {
	raw, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err == nil {
		err = json.Unmarshal(raw, v)
	}
	if err != nil {
		return fmt.Errorf("publisher state %s: %w", file, err)
	}
	return nil
}

func writeJSON(file string, v any) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return writeFile(file, raw)
}

// writeFile replaces a file so that a crash leaves the old content or the new.
func writeFile(file string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(file), ".tmp-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	_, err = tmp.Write(data)
	if err = errors.Join(err, tmp.Sync(), tmp.Close()); err != nil {
		return err
	}
	if err = os.Rename(tmp.Name(), file); err != nil {
		return err
	}
	return record.SyncDir(filepath.Dir(file))
}
