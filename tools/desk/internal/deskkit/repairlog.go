package deskkit

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// repairlog.go is the one reader of the repair-obligation log. The planner's rework lane and the
// dispatch-boundary admission gate both count waiting repairs from it, so both must answer
// could-not-check on the same records. Two copies of this loop each skipped the rows they could
// not read, and a waiting repair then looked like no demand (#1923).

// RepairLogRel is the repair-obligation log's path under a root.
var RepairLogRel = filepath.Join("docs", "streams", "repair-obligations.jsonl")

// ReadRepairLog reads one append-only repair-obligation log, un-reconciled. A missing file is an
// answer: that root owes no repair. A file or a line it cannot read is an error that names the file
// and the line, never a shorter list.
func ReadRepairLog(path string) ([]RepairObligation, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("repair log could not be read: %w", err)
	}
	var out []RepairObligation
	for i, line := range strings.Split(string(data), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		o, err := parseRepairLine([]byte(line))
		if err != nil {
			return nil, fmt.Errorf("repair log %s line %d: %w", path, i+1, err)
		}
		out = append(out, o)
	}
	return out, nil
}

// parseRepairLine reads one row of the log. Every field that decides whether the row is runnable
// demand must be readable; the error names the first one that is not.
func parseRepairLine(line []byte) (RepairObligation, error) {
	var o RepairObligation
	if err := json.Unmarshal(line, &o); err != nil {
		return o, fmt.Errorf("not valid JSON: %w", err)
	}
	switch {
	case strings.TrimSpace(o.Brief) == "":
		return o, fmt.Errorf("no brief")
	case strings.TrimSpace(o.ID) == "":
		return o, fmt.Errorf("no obligation_id")
	case o.Schema != SchemaRepairV1:
		return o, fmt.Errorf("schema %q is not %s", o.Schema, SchemaRepairV1)
	case !repairStates[o.State]:
		return o, fmt.Errorf("unknown state %q", o.State)
	case !blockerKinds[o.BlockerKind]:
		return o, fmt.Errorf("unknown blocker_kind %q", o.BlockerKind)
	}
	if ts := strings.TrimSpace(o.LeaseTS); ts != "" {
		if _, err := time.Parse(time.RFC3339, ts); err != nil {
			return o, fmt.Errorf("lease_ts %q is not an RFC 3339 time", ts)
		}
	}
	return o, nil
}

// CollectRepairObligations reads every root's log and folds them all to the current obligation per
// immutable ID, sorted by ID. Folding across the roots, not per root, keeps an obligation that was
// posted from two trees one record.
func CollectRepairObligations(roots []RootConfig) ([]RepairObligation, error) {
	var log []RepairObligation
	for _, r := range roots {
		rows, err := ReadRepairLog(filepath.Join(r.Path, RepairLogRel))
		if err != nil {
			return nil, err
		}
		log = append(log, rows...)
	}
	return ReconcileObligations(log), nil
}

// AdmissionObligations reads the obligations the admission gate counts for a dispatch from root:
// those of every DESK_ROOTS root when it is set, else those of root alone. The unset case never
// falls back to the compiled default paths, which may not be this checkout. A malformed DESK_ROOTS,
// or a root that is not on this machine, is an error: its repairs were not read.
func AdmissionObligations(root string) ([]RepairObligation, error) {
	roots := []RootConfig{{Path: root}}
	if strings.TrimSpace(os.Getenv(RootsEnv)) != "" {
		configured, err := ConfiguredRoots()
		if err != nil {
			return nil, err
		}
		if len(configured) > 0 {
			roots = configured
		}
	}
	for _, r := range roots {
		if _, err := os.Stat(filepath.Clean(r.Path)); err != nil {
			return nil, fmt.Errorf("repair root could not be read: %w", err)
		}
	}
	return CollectRepairObligations(roots)
}

// RunnableRepairs counts the obligations a worker may take now and names the first one. A repair
// that waits on something external is not runnable, so it never keeps a slot idle.
func RunnableRepairs(obligs []RepairObligation, now time.Time, ttl time.Duration) (n int, waiting string) {
	for _, o := range obligs {
		if !o.Assignable(now, ttl) {
			continue
		}
		if n++; n == 1 {
			waiting = "repair " + strings.TrimSpace(o.Brief)
		}
	}
	return n, waiting
}
