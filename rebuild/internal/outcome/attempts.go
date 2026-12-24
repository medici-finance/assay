package outcome

import (
	"cmp"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// What became of one verification run.
const (
	Credited   = "credited"
	Uncredited = "uncredited"
	Discarded  = "discarded"
	Unrecorded = "unrecorded"
)

const envFault = "env-fault"

var reasons = map[string][]string{
	Uncredited: {"local-build", "not-credited", "credit-unchecked"},
	Discarded:  {envFault, "superseded"},
}

var (
	attemptKeys = []string{"attempt", "disposition", "reason", "cause_ref", "started", "finished", "rows_run"}
	integer     = regexp.MustCompile(`^(0|[1-9][0-9]{0,8})$`)
	blockerRef  = regexp.MustCompile(`^(#[0-9]+|[\w.-]+/[\w.-]+#[0-9]+|https?://[^/]+/[\w.-]+/[\w.-]+/(issues|pull|actions/runs)/[0-9]+([/?#].*)?)$`)
)

// IsBlockerRef reports whether a text names an issue, a change or a run.
func IsBlockerRef(s string) bool { return blockerRef.MatchString(strings.TrimSpace(s)) }

// Attempt is one entry of a record's attempts, already checked.
type Attempt struct {
	Attempt                       int
	Disposition, Reason, CauseRef string
	Started, Finished             time.Time
	RowsRun                       int
}

func text(raw json.RawMessage) (s string, ok bool) { return s, json.Unmarshal(raw, &s) == nil }

func whole(raw json.RawMessage) (n int, ok bool) {
	s := strings.TrimSpace(string(raw))
	n, err := strconv.Atoi(s)
	return n, err == nil && integer.MatchString(s)
}

func utc(s string) (time.Time, bool) {
	t, err := time.Parse(time.RFC3339, s)
	return t, err == nil && strings.HasSuffix(s, "Z")
}

// CheckAttempts reads a record's attempts, or refuses with the first rule that one breaks. A record may have none.
func CheckAttempts(f map[string]json.RawMessage) ([]Attempt, error) {
	const most = 16
	raw, has := f["attempts"]
	if !has {
		return nil, nil
	}
	refuse := func(n int, rule, format string, a ...any) ([]Attempt, error) {
		return nil, kit.Refusedf("refused: attempts: attempt %d: rule %s: %s", n, rule, fmt.Sprintf(format, a...))
	}
	var entries []json.RawMessage
	switch err := json.Unmarshal(raw, &entries); {
	case err != nil || entries == nil:
		return refuse(1, "shape", "attempts must be a JSON list of attempt objects")
	case len(entries) == 0:
		return refuse(1, "count", "attempts lists no entry — omit the key instead (1 to 16 entries)")
	case len(entries) > most:
		return refuse(most+1, "count", "attempts lists %d entries; at most %d", len(entries), most)
	}
	from, okFrom := text(f["started"])
	to, okTo := text(f["finished"])
	if !okFrom || !okTo {
		return refuse(1, "record-window", "a record with attempts carries its own started and finished")
	}
	start, errStart := time.Parse(time.RFC3339, from)
	finish, errFinish := time.Parse(time.RFC3339, to)
	if errStart != nil || errFinish != nil {
		return refuse(1, "record-window", "the record's started/finished are not RFC3339 timestamps")
	}
	total, ok := whole(f["rows_total"])
	if !ok {
		return refuse(1, "rows-total", "a record with attempts carries rows_total (a JSON integer)")
	}
	var out []Attempt
	for i, e := range entries {
		n := i + 1
		var obj map[string]json.RawMessage
		if err := json.Unmarshal(e, &obj); err != nil || obj == nil {
			return refuse(n, "shape", "an attempt must be a JSON object")
		}
		for _, k := range kit.SortedKeys(obj) {
			at := slices.IndexFunc(attemptKeys, func(a string) bool { return strings.EqualFold(a, k) })
			if at < 0 {
				return refuse(n, "unknown-key", "%q is not an attempt field (%s)", k, strings.Join(attemptKeys, ", "))
			}
			if attemptKeys[at] != k {
				return refuse(n, "key-case", "key %q must be spelled %q", k, attemptKeys[at])
			}
		}
		a := Attempt{Attempt: n}
		if num, ok := whole(obj["attempt"]); !ok || num != n {
			return refuse(n, "numbering", "attempt must be %d (the list is numbered 1..n contiguously); got %s",
				n, strconv.Quote(strings.TrimSpace(string(obj["attempt"]))))
		}
		texts := map[string]string{}
		read := func(key string) error {
			raw, has := obj[key]
			if !has {
				return nil
			}
			s, ok := text(raw)
			if !ok {
				_, err := refuse(n, "type", "%s must be a JSON string", key)
				return err
			}
			texts[key] = s
			return nil
		}
		if err := read("disposition"); err != nil {
			return nil, err
		}
		a.Disposition = texts["disposition"]
		allowed := reasons[a.Disposition]
		if allowed == nil && a.Disposition != Credited {
			return refuse(n, "disposition", "disposition must be one of credited, uncredited, discarded")
		}
		if err := read("reason"); err != nil {
			return nil, err
		}
		reason, hasReason := texts["reason"]
		if a.Reason = reason; allowed == nil && hasReason {
			return refuse(n, "credited-no-reason", "a credited attempt carries no reason")
		} else if allowed != nil && !slices.Contains(allowed, reason) {
			return refuse(n, "reason", "a %s attempt names its reason: one of %s", a.Disposition, strings.Join(allowed, ", "))
		}
		if err := read("cause_ref"); err != nil {
			return nil, err
		}
		cause, hasCause := texts["cause_ref"]
		if hasCause && !IsBlockerRef(cause) {
			return refuse(n, "cause-ref", "cause_ref takes blocker_ref's grammar: #<N>, <owner>/<repo>#<N>, or a forge issue/PR/run URL")
		}
		a.CauseRef = strings.TrimSpace(cause)
		if reason == envFault && !hasCause {
			return refuse(n, "cause-ref-required", "an env-fault attempt names its cause in cause_ref")
		}
		for _, w := range []struct {
			key string
			at  *time.Time
		}{{"started", &a.Started}, {"finished", &a.Finished}} {
			if err := read(w.key); err != nil {
				return nil, err
			}
			if *w.at, ok = utc(texts[w.key]); !ok {
				return refuse(n, "timestamp", "%s must be an RFC3339 UTC timestamp ending in Z", w.key)
			}
		}
		if a.Started.After(a.Finished) {
			return refuse(n, "window", "started is after finished")
		}
		if a.RowsRun, ok = whole(obj["rows_run"]); !ok || a.RowsRun < 1 || a.RowsRun > total {
			return refuse(n, "rows-run", "rows_run must be an integer from 1 to rows_total (%d)", total)
		}
		switch {
		case n == 1 && a.Started.Before(start):
			return refuse(n, "record-window", "attempt 1 starts before the record's started")
		case n > 1 && a.Started.Before(out[i-1].Finished):
			return refuse(n, "overlap", "attempt %d starts before attempt %d finished (attempts ascend and never overlap)", n, i)
		case a.Finished.After(finish):
			return refuse(n, "record-window", "the attempt finishes after the record's finished")
		case a.Disposition == Credited && slices.ContainsFunc(out, func(o Attempt) bool { return o.Disposition == Credited }):
			return refuse(n, "single-credited", "at most one attempt is credited")
		}
		out = append(out, a)
	}
	last := out[len(out)-1]
	if i := slices.IndexFunc(out, func(a Attempt) bool { return a.Disposition == Credited }); i >= 0 && i != len(out)-1 {
		return refuse(i+1, "credited-last", "the credited attempt is the last one")
	}
	if o, _ := text(f["outcome"]); strings.EqualFold(strings.TrimSpace(o), "verified") && last.Disposition != Credited {
		return refuse(last.Attempt, "verified-ends-credited", "a %s record's attempts end in a credited attempt", o)
	}
	return out, nil
}

// Run is one verification run of a brief. A record without attempts is one run whose end was not recorded.
type Run struct {
	Source              string
	Attempt             int
	Disposition, Reason string
	HasWindow           bool
	Started, Finished   time.Time
}

// Runs lists a brief's runs, oldest record first, and the sources of the records whose attempts do not read.
func Runs(records []Record) (runs []Run, unreadable []string) {
	records = slices.Clone(records)
	slices.SortStableFunc(records, func(a, b Record) int { return cmp.Or(cmp.Compare(a.TS, b.TS), cmp.Compare(a.Name, b.Name)) })
	for _, r := range records {
		var f map[string]json.RawMessage
		var attempts []Attempt
		err := json.Unmarshal(r.Raw, &f)
		if err == nil {
			attempts, err = CheckAttempts(f)
		}
		if err != nil {
			unreadable = append(unreadable, r.Source)
			continue
		}
		for _, a := range attempts {
			runs = append(runs, Run{r.Source, a.Attempt, a.Disposition, a.Reason, true, a.Started, a.Finished})
		}
		if attempts != nil {
			continue
		}
		run := Run{Source: r.Source, Disposition: Unrecorded}
		from, _ := text(f["started"])
		to, _ := text(f["finished"])
		start, errStart := time.Parse(time.RFC3339, from)
		finish, errFinish := time.Parse(time.RFC3339, to)
		if errStart == nil && errFinish == nil && !start.After(finish) {
			run.HasWindow, run.Started, run.Finished = true, start.UTC(), finish.UTC()
		}
		runs = append(runs, run)
	}
	return runs, unreadable
}
