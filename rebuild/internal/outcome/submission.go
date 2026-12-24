package outcome

import (
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// Submission is a record that a verifier hands in, with every check passed that needs only its bytes.
type Submission struct {
	Record
	Receipt
	Fields map[string]json.RawMessage
	Target string // the path it lands at
}

var (
	repoPart    = regexp.MustCompile(`^[A-Za-z0-9._-]{1,100}$`)
	objectName  = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})$`)
	dispatchRef = regexp.MustCompile(`^[\x21-\x3F\x41-\x7E]{1,226}@[0-9]{8}T[0-9]{6}Z\.[0-9a-f]{12}$`)

	runKeys = []string{"prs", "prs_unknown_reason", "verifier_tier", "started", "finished", "rows_passed", "rows_total",
		"rows", "row_results", "dispatch_ref", "dispatch_ref_sha256", "attempts"}
	prKeys = []string{"repo", "number", "merge_sha", "withheld"}
)

const (
	badRecord = "refused: invalid --outcome-record JSON: "
	noPR      = "no-pr-delivery"
)

func Submit(raw []byte, flips bool) (s Submission, err error) {
	if s.Record, err = Parse(raw); err != nil {
		return s, kit.Refused(badRecord + err.Error())
	}
	raw = s.Raw
	if err := CheckKeys(raw); err != nil {
		return s, err
	}
	if at, err := time.Parse(time.RFC3339, s.Record.TS); err == nil && at.After(time.Now().Add(MaxClockSkew)) {
		return s, kit.Refusedf("refused: --outcome-record ts %s is more than %s ahead of now", s.Record.TS, MaxClockSkew)
	}
	if err := json.Unmarshal(raw, &s.Fields); err != nil {
		return s, kit.Refused(badRecord + err.Error())
	}
	if err := checkRunKeys(s.Fields); err != nil {
		return s, err
	}
	if _, has := s.Fields["outcome"]; !has {
		return s, kit.Refused("refused: outcome — a record names its outcome, one of " + strings.Join(kit.SortedKeys(words), ", "))
	}
	if s.Receipt, err = DecodeReceipt(raw); err != nil {
		return s, err
	}
	if flips && ClassOf(s.Outcome) != Pass {
		return s, kit.Refused("refused: --flip-verified requires a verified outcome record")
	}
	if s.Schema == ReceiptSchema {
		if err := s.CheckComplete(s.Fields); err != nil {
			return s, err
		}
	}
	if s.Target, err = s.Record.Path(); err != nil {
		return s, kit.Refused("refused: cannot name --outcome-record: " + err.Error())
	}
	if err := CheckPath(s.Target); err != nil {
		return s, kit.Refused("refused: --outcome-record target failed the path-prefix guard: " + err.Error())
	}
	return s, nil
}

func DecodeReceipt(raw []byte) (r Receipt, err error) {
	if err := json.Unmarshal(raw, &r); err != nil {
		return r, kit.Refused(badRecord + kit.OldNames(err, "outcome.", "deskkit.", "Receipt.", "WakeReceipt.").Error())
	}
	return r, nil
}

// Path is where the record lands.
func (r Record) Path() (string, error) {
	stream, _, err := SplitBrief(r.Brief)
	if err != nil {
		return "", err
	}
	if _, err := time.Parse(time.RFC3339, r.TS); err != nil {
		return "", fmt.Errorf("invalid verify-outcome record ts %q for brief %s: %w", r.TS, r.Brief, err)
	}
	return path.Join(Dir, stream, r.FileName()), nil
}

// CheckComplete refuses a receipt that lacks a field the planner reads, or a run that does not say what it verified.
func (r Receipt) CheckComplete(fields map[string]json.RawMessage) error {
	missing, has := r.need()
	switch {
	case r.Schema != ReceiptSchema:
		missing = "wake_schema"
	case strings.TrimSpace(r.ID) == "":
		missing = "receipt_id"
	case nextActor[r.BlockerKind] == "":
		missing = "blocker_kind"
	case has:
		missing = ""
	}
	if missing != "" {
		why := "a " + r.Outcome + " record lands only as a complete " + ReceiptSchema + " receipt"
		if missing == "wake_schema" {
			why += " (carrying wake_schema: " + ReceiptSchema + ")"
		}
		return kit.Refused("refused: " + missing + " — " + why)
	}
	if r.Wake == WakeRecheck {
		for _, f := range [][2]string{{"repo", r.Repo}, {"verifier", r.Verifier}} {
			if strings.TrimSpace(f[1]) == "" {
				return kit.Refused("refused: " + f[0] + " — an " + WakeRecheck + " receipt must name it, or the planner never honours the recheck")
			}
		}
	}
	if r.Schema != ReceiptSchema {
		return nil
	}
	return CheckRun(fields)
}

// CheckRun refuses a record that does not say what was delivered, by which tier it was verified, and when.
func CheckRun(fields map[string]json.RawMessage) error {
	if _, has := fields["prs"]; !has {
		return kit.Refused("refused: prs — a " + ReceiptSchema + " record lists the merged PRs that delivered the brief, or `prs: []` with " +
			"prs_unknown_reason")
	}
	for _, key := range []string{"verifier_tier", "started", "finished"} {
		if s, _ := text(fields[key]); strings.TrimSpace(s) == "" {
			return kit.Refused("refused: " + key + " — a " + ReceiptSchema + " record carries the run's " + key)
		}
	}
	return nil
}

func misspelt(fields map[string]json.RawMessage, known []string) (key, want string) {
	for _, key := range kit.SortedKeys(fields) {
		for _, want := range known {
			if key != want && strings.EqualFold(key, want) {
				return key, want
			}
		}
	}
	return "", ""
}

func checkRunKeys(f map[string]json.RawMessage) error {
	if key, want := misspelt(f, runKeys); key != "" {
		return kit.Refusedf("refused: key %q must be spelled %q", key, want)
	}
	if _, has := f["dispatch_ref_sha256"]; has {
		return kit.Refused("refused: dispatch_ref_sha256 is written by the writer only and is never valid input — supply dispatch_ref")
	}
	var prs []json.RawMessage
	raw, hasPRs := f["prs"]
	if hasPRs {
		if err := json.Unmarshal(raw, &prs); err != nil || prs == nil {
			return kit.Refused("refused: prs must be a JSON list of {repo, number, merge_sha}")
		}
		if len(prs) > 64 {
			return kit.Refused("refused: prs lists more than 64 entries")
		}
	}
	for i, pr := range prs {
		if err := checkPR(fmt.Sprintf("prs[%d]", i), pr); err != nil {
			return err
		}
	}
	empty := hasPRs && len(prs) == 0
	if raw, has := f["prs_unknown_reason"]; has {
		if reason, _ := text(raw); reason != noPR {
			return kit.Refused("refused: prs_unknown_reason must be one of: " + noPR)
		}
		if !empty {
			return kit.Refused("refused: prs_unknown_reason is valid only beside an explicit empty prs list")
		}
	} else if empty {
		return kit.Refused("refused: prs_unknown_reason is required when prs is an explicit empty list (" + noPR + ")")
	}
	if raw, has := f["dispatch_ref"]; has {
		if ref, ok := text(raw); !ok || !dispatchRef.MatchString(ref) {
			return kit.Refused("refused: dispatch_ref must be <claim_key>@<YYYYMMDDTHHMMSSZ>.<12 lowercase hex> (prefix 1-226 printable ASCII bytes, " +
				"no '@')")
		}
	}
	return checkRunFields(f)
}

func checkPR(at string, raw json.RawMessage) error {
	var f map[string]json.RawMessage
	if err := json.Unmarshal(raw, &f); err != nil || f == nil {
		return kit.Refused("refused: " + at + " must be an object {repo, number, merge_sha}")
	}
	if key, want := misspelt(f, prKeys); key != "" {
		return kit.Refusedf("refused: %s key %q must be spelled %q", at, key, want)
	}
	for _, key := range kit.SortedKeys(f) {
		if key == "withheld" {
			return kit.Refused("refused: " + at + ".withheld is written by the writer only and is never valid input")
		}
		if !slices.Contains(prKeys, key) {
			return kit.Refused("refused: " + at + "." + key + " is not a prs field (repo, number, merge_sha)")
		}
	}
	if repo, _ := text(f["repo"]); !ValidRepo(repo) {
		return kit.Refused("refused: " + at + ".repo must be <owner>/<name> (one '/', each part 1-100 bytes of [A-Za-z0-9._-], neither '.' nor '..')")
	}
	if n, ok := whole(f["number"]); !ok || n < 1 {
		return kit.Refused("refused: " + at + ".number must be a JSON integer >= 1")
	}
	if sha, _ := text(f["merge_sha"]); !objectName.MatchString(sha) {
		return kit.Refused("refused: " + at + ".merge_sha must be a full object name: exactly 40 or 64 lowercase hex characters")
	}
	return nil
}

func ValidRepo(repo string) bool {
	parts := strings.Split(repo, "/")
	return len(parts) == 2 && !slices.ContainsFunc(parts, func(p string) bool { return p == "." || p == ".." || !repoPart.MatchString(p) })
}

func checkRunFields(f map[string]json.RawMessage) error {
	texts := map[string]string{}
	str := func(key string) (has bool, err error) {
		raw, has := f[key]
		if !has {
			return false, nil
		}
		s, ok := text(raw)
		if !ok {
			return true, kit.Refused("refused: " + key + " must be a JSON string")
		}
		texts[key] = s
		return true, nil
	}
	if has, err := str("outcome"); err != nil {
		return err
	} else if o := texts["outcome"]; has && ClassOf(o) == Unrecognised {
		return kit.Refusedf("refused: outcome %q must be one of %s (case and surrounding space ignored; a row result such as pass belongs in a row's "+
			"result field, not the overall outcome)", o, strings.Join(kit.SortedKeys(words), ", "))
	}
	if has, err := str("verifier_tier"); err != nil {
		return err
	} else if t := texts["verifier_tier"]; has && t != "any" && t != "strong" {
		return kit.Refused("refused: verifier_tier " + strconv.Quote(t) + " is not one of any, strong (the brief-frontmatter vocabulary, never a " +
			"vendor model name)")
	}
	started, err := str("started")
	if err != nil {
		return err
	}
	finished, err := str("finished")
	if err != nil {
		return err
	}
	if err := checkTimes(started, finished, texts, str); err != nil {
		return err
	}
	if err := checkRows(texts["outcome"], f); err != nil {
		return err
	}
	_, err = CheckAttempts(f)
	return err
}

func checkTimes(started, finished bool, texts map[string]string, str func(string) (bool, error)) error {
	at := map[string]time.Time{}
	read := func(key, then string) (err error) {
		if at[key], err = time.Parse(time.RFC3339, texts[key]); err != nil {
			return kit.Refused("refused: " + key + " " + strconv.Quote(texts[key]) + " is not an RFC3339 timestamp" + then)
		}
		return nil
	}
	after := func(a, b string) error {
		if !at[a].After(at[b]) {
			return nil
		}
		return kit.Refused("refused: " + a + " " + texts[a] + " is after " + b + " " + texts[b])
	}
	if started {
		if err := read("started", ""); err != nil {
			return err
		}
	}
	if finished {
		if err := read("finished", ""); err != nil {
			return err
		}
	}
	if started && finished {
		if err := after("started", "finished"); err != nil {
			return err
		}
	}
	if !started && !finished {
		return nil
	}
	if _, err := str("ts"); err != nil {
		return err
	}
	if err := read("ts", ", so started/finished cannot be ordered against it"); err != nil {
		return err
	}
	if finished {
		if err := after("finished", "ts"); err != nil {
			return err
		}
	}
	if started {
		return after("started", "ts")
	}
	return nil
}

// checkRows refuses counts, held rows and row results that contradict one another or the outcome.
func checkRows(outcome string, f map[string]json.RawMessage) error {
	refuse := func(format string, a ...any) error { return kit.Refusedf("refused: "+format, a...) }
	counts, has := map[string]int{}, map[string]bool{}
	for _, key := range []string{"rows_passed", "rows_total"} {
		raw, given := f[key]
		n, ok := whole(raw)
		if given && !ok {
			return refuse("%s must be a JSON integer >= 0", key)
		}
		counts[key], has[key] = n, given
	}
	passed, total := counts["rows_passed"], counts["rows_total"]
	counted := has["rows_passed"] && has["rows_total"]

	var held []RowID
	if raw, given := f["rows"]; given && json.Unmarshal(raw, &held) != nil {
		return refuse("rows must contain positive integers, suffixed identities (6a) or letter-led labels (R, S1)")
	}
	results, given, err := rowResults(f)
	if err != nil {
		return err
	}
	if counted && passed > total {
		return refuse("rows_passed %d exceeds rows_total %d", passed, total)
	}
	for i, id := range held {
		if slices.Contains(held[:i], id) {
			return refuse("rows repeats row %s", id)
		}
	}
	if counted && passed > total-len(held) {
		return refuse("rows_passed %d exceeds non-held rows %d", passed, total-len(held))
	}
	var open []string
	if given {
		if !has["rows_total"] {
			return refuse("row_results needs rows_total (it covers ALL rows of the brief)")
		}
		if len(results) != total {
			return refuse("row_results lists %d rows but rows_total is %d — it covers ALL rows", len(results), total)
		}
		seen := map[RowID]bool{}
		for i, r := range results {
			if seen[r.Row] {
				return refuse("row_results[%d].row %s repeats", i, r.Row)
			}
			if !slices.Contains([]string{"pass", "fail", "could-not-run", "deferred"}, r.Result) {
				return refuse("row_results[%d].result must be one of pass, fail, could-not-run, deferred", i)
			}
			seen[r.Row] = true
			if r.Result != "pass" {
				open = append(open, string(r.Row))
			} else if slices.Contains(held, r.Row) {
				return refuse("held row %s also claims PASS", r.Row)
			}
		}
		if n := len(results) - len(open); has["rows_passed"] && n != passed {
			return refuse("row_results holds %d pass rows but rows_passed is %d", n, passed)
		}
		for _, id := range held {
			if !seen[id] {
				return refuse("held row %s is absent from row_results inventory", id)
			}
		}
	} else if has["rows_total"] {
		for _, id := range held {
			if n, err := strconv.Atoi(string(id)); err != nil || n > total {
				return refuse("held row %s is outside count-only inventory 1..rows_total", id)
			}
		}
	}
	class := ClassOf(outcome)
	if class == Pass && len(held)+len(open) > 0 {
		var all []string
		for _, id := range held {
			all = append(all, string(id))
		}
		return refuse("a %s record holds or fails rows (%s) — a pass lists no held or non-pass row; record the run as verify-fail or blocked",
			outcome, strings.Join(append(all, open...), ", "))
	}
	if (class == Fail || class == Hold) && len(held) == 0 && len(open) > 0 {
		return refuse("rows — a %s record lists in rows the rows its blocker still holds, and row_results has non-pass row(s) %s with no rows held "+
			"set; copy the ones this blocker holds into rows (an omitted or empty rows reads as the whole brief)", outcome, strings.Join(open, ", "))
	}
	return nil
}

func rowResults(f map[string]json.RawMessage) (results []RowResult, given bool, err error) {
	raw, given := f["row_results"]
	if !given {
		return nil, false, nil
	}
	refuse := func(i int, what string) ([]RowResult, bool, error) {
		return nil, true, kit.Refusedf("refused: row_results[%d]%s", i, what)
	}
	var entries []json.RawMessage
	if err := json.Unmarshal(raw, &entries); err != nil || entries == nil {
		return nil, true, kit.Refused("refused: row_results must be a JSON list of {row, result}")
	}
	for i, e := range entries {
		var one map[string]json.RawMessage
		if err := json.Unmarshal(e, &one); err != nil || one == nil {
			return refuse(i, " must be an object {row, result}")
		}
		for _, k := range kit.SortedKeys(one) {
			if k != "row" && k != "result" {
				return refuse(i, "."+k+" is not a row_results field (row, result)")
			}
		}
		var r RowResult
		if err := json.Unmarshal(one["row"], &r.Row); err != nil {
			return refuse(i, ".row must be a positive integer, suffixed identity (6a) or letter-led label (R, S1)")
		}
		r.Result, _ = text(one["result"])
		results = append(results, r)
	}
	return results, true, nil
}
