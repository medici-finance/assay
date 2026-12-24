package main

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/issueflow"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/strict"
)

// The poller reports a change once. What it reported is kept beside its baselines until somebody has judged it.
const (
	observationFile   = "intake-observations-v1.json"
	observationSchema = "intake-observations-v1"
	gone              = "gone"
	quarantined       = "quarantined"
)

// The types decoded here keep the names that the decoder shows in its messages.
type intakeObservation struct {
	Item    string    `json:"item"`
	Opened  time.Time `json:"opened"`
	Retired string    `json:"retired,omitempty"`
}

type intakeObservations struct {
	Schema string              `json:"schema"`
	Events []intakeObservation `json:"events"`
}

func (o intakeObservation) valid() bool { return issueItem.MatchString(o.Item) && !o.Opened.IsZero() }
func (o intakeObservation) key() string { return eventKey(o.Item, o.Opened) }

func eventKey(item string, at time.Time) string {
	return strings.ToLower(item) + "@" + at.UTC().Format(time.RFC3339Nano)
}

func readObservations(dir string) (o intakeObservations, err error) {
	o.Schema = observationSchema
	raw, err := os.ReadFile(filepath.Join(dir, observationFile))
	if os.IsNotExist(err) {
		return o, nil
	}
	if err != nil {
		return o, err
	}
	if err := strict.Decode(raw, &o); err != nil {
		return o, err
	}
	if o.Schema != observationSchema {
		return o, errors.New("unsupported intake observation version")
	}
	for _, e := range o.Events {
		if !e.valid() {
			return o, errors.New("invalid intake source event")
		}
		if !slices.Contains([]string{"", gone, quarantined}, e.Retired) {
			return o, errors.New("unknown intake observation disposition")
		}
	}
	return o, nil
}

func (o intakeObservations) write(dir string) error {
	raw, err := json.Marshal(o)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".intake-observations-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(raw)
	if err == nil {
		err = f.Sync()
	}
	if closed := f.Close(); err == nil {
		err = closed
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), filepath.Join(dir, observationFile))
}

// record adds what is new to the kept observations, and the reason why one that is there already is no longer owed.
func record(dir string, add []intakeObservation, invalid string) (all intakeObservations, err error) {
	err = locked(func(string) error {
		if all, err = readObservations(dir); err != nil {
			return err
		}
		at := map[string]int{}
		for i, e := range all.Events {
			at[e.key()] = i
		}
		changed := false
		for _, e := range add {
			if !e.valid() {
				return errors.New(invalid)
			}
			i, known := at[e.key()]
			switch {
			case !known:
				at[e.key()] = len(all.Events)
				all.Events = append(all.Events, e)
			case e.Retired != "" && all.Events[i].Retired == "":
				all.Events[i].Retired = e.Retired
			default:
				continue
			}
			changed = true
		}
		if !changed {
			return nil
		}
		return all.write(dir)
	})
	return all, err
}

func retain(dir string, events []event) (intakeObservations, error) {
	var add []intakeObservation
	for _, e := range events {
		add = append(add, intakeObservation{Item: e.id(), Opened: e.at.UTC()})
	}
	all, err := record(dir, add, "invalid inbound source event")
	if err != nil {
		return all, kit.Unverifiable("intake observations could not be retained", err)
	}
	return all, nil
}

func retire(dir string, done []intakeObservation) error {
	if _, err := record(dir, done, "invalid intake observation disposition"); err != nil {
		return kit.Unverifiable("intake observation dispositions could not be recorded", err)
	}
	return nil
}

func baselineEvents(dir string, scope []string) (out []event, err error) {
	for _, repo := range scope {
		raw, err := os.ReadFile(filepath.Join(dir, stateFile(repo)))
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for line := range strings.SplitSeq(string(raw), "\n") {
			if strings.TrimSpace(line) == "" {
				continue
			}
			e, ok := parseEvent(line)
			if !ok || e.repo != repo || e.at.IsZero() {
				return nil, fmt.Errorf("invalid baseline event in %s", repo)
			}
			out = append(out, e)
		}
	}
	return out, nil
}

// auditError stops a pass before its poll: which events were judged is not known.
type auditError struct{ cause error }

func (e *auditError) Error() string {
	return "scanloop run: AUDIT-READ FAILURE (not a blind poll — the inbound poll was not attempted): " +
		"cannot read accountable intake dispositions: " + e.cause.Error()
}
func (e *auditError) Unwrap() error { return e.cause }

// judgments are the records of what was decided about the events so far.
type judgments struct {
	handoffs []issueflow.IntakeHandoff
	exits    []IntakeExitRecord
}

func readJudgments() (j judgments, err error) {
	err = locked(func(state string) error {
		if j.handoffs, err = readHandoffs(filepath.Join(state, handoffFile)); err != nil {
			return err
		}
		j.exits, err = readExits(filepath.Join(state, exitFile))
		return err
	})
	if err == nil {
		return j, nil
	}
	if desk := (*kit.DeskError)(nil); !errors.As(err, &desk) {
		err = kit.Unverifiable("audit store unreadable", err)
	}
	return j, &auditError{err}
}

// rejected are the events that somebody judged to need nothing.
func (j judgments) rejected() map[string]bool {
	out := map[string]bool{}
	for _, r := range j.exits {
		if r.Source != "issue" || r.Exit != rejectedWatching || r.DecidedBy != "judgment" {
			continue
		}
		if at, err := time.Parse(time.RFC3339, r.Opened); err == nil {
			out[eventKey(r.Item, at)] = true
		}
	}
	return out
}

// assess fills in the last judgment of an event.
func (j judgments) assess(e *event) {
	e.state = "disposition-owed"
	revision, opened := 0, e.at.UTC().Format(time.RFC3339)
	for _, h := range j.handoffs {
		if strings.EqualFold(h.Item, e.id()) && h.Opened == opened && h.Revision > revision {
			revision = h.Revision
			e.state, e.route, e.successor = h.Assess(e.id(), opened, issueflow.Labels{}, true).State, h.Route, h.Successor
		}
	}
}

// pollOwed polls, keeps what is reported, and answers with the last event of each issue that nobody has settled: the new
// ones, and of the older ones the oldest few of each repository.
func pollOwed(dir string, scope []string, poll func() (*report, error)) (*report, error) {
	judged, err := readJudgments()
	if err != nil {
		return nil, err
	}
	before, err := baselineEvents(dir, scope)
	if err != nil {
		return nil, kit.Unverifiable("cannot read intake baseline before polling", err)
	}
	old, err := retain(dir, before)
	if err != nil {
		return nil, err
	}
	r, err := poll()
	if err != nil {
		return nil, err
	}
	after, err := baselineEvents(dir, scope)
	if err != nil {
		return nil, kit.Unverifiable("cannot read intake baseline after polling", err)
	}
	if _, err := retain(dir, append(after, r.events...)); err != nil {
		return nil, err
	}
	seen, settled, fresh, last := map[string]bool{}, judged.rejected(), map[string]bool{}, map[string]event{}
	all := []event{}
	for _, o := range old.Events {
		e, ok := parseEvent(o.Item + " " + o.Opened.Format(time.RFC3339Nano))
		if !ok {
			return nil, kit.Unverifiable("cannot reconstruct intake event", nil)
		}
		all = append(all, e)
		seen[strings.ToLower(o.Item)] = true
		if o.Retired != "" {
			settled[o.key()] = true
		}
	}
	for _, e := range r.events {
		all = append(all, e)
		fresh[eventKey(e.id(), e.at)] = true
	}
	for _, e := range all {
		key := strings.ToLower(e.id())
		if prev, ok := last[key]; !ok || e.at.After(prev.at) {
			e.seenBefore = seen[key]
			judged.assess(&e)
			last[key] = e
		}
	}
	var owed []event
	for _, e := range last {
		if !settled[eventKey(e.id(), e.at)] && e.state != "observed" && e.state != "external-wait" {
			owed = append(owed, e)
		}
	}
	slices.SortFunc(owed, func(a, b event) int { return cmp.Or(a.at.Compare(b.at), cmp.Compare(a.id(), b.id())) })
	limit := replayCap()
	shown, deferred := map[string]int{}, map[string]int{}
	r.events = nil
	for _, e := range owed {
		if !fresh[eventKey(e.id(), e.at)] {
			if shown[e.repo] >= limit {
				deferred[e.repo]++
				continue
			}
			shown[e.repo]++
		}
		r.events = append(r.events, e)
	}
	for _, repo := range scope {
		if n := deferred[repo]; n > 0 {
			r.deferred = append(r.deferred, fmt.Sprintf(
				"%s %d retained observation(s) deferred (replay cap %d per repo; retained, oldest first)", repo, n, limit))
		}
	}
	r.retire = func(done []intakeObservation) error { return retire(dir, done) }
	return r, nil
}

func replayCap() int {
	for _, name := range []string{"INTAKE_REPLAY_CAP", "INBOUND_MONITOR_BURST_CAP"} {
		if n, err := strconv.Atoi(strings.TrimSpace(os.Getenv(name))); err == nil && n > 0 {
			return n
		}
	}
	return 25
}

// copyState copies the poller's state directory, so that a dry run does not move the real baselines. The caller removes it.
func copyState(dir string) (tmp string, err error) {
	refuse := func(why string, err error) (string, error) {
		if tmp != "" {
			_ = os.RemoveAll(tmp)
		}
		msg := "scanloop run --dry-run: cannot make a throwaway copy of the poller's state dir " + dir +
			" (" + why + "). A dry-run polls a copy so the real per-repo baselines are not advanced; " +
			"it never falls back to the real dir. Fix the state dir, or preview a captured poll with " +
			"--offline --inbound <file>"
		if err != nil {
			msg += ": " + err.Error()
		}
		return "", kit.Refused(msg)
	}
	from, err := filepath.Abs(dir)
	if err != nil {
		return refuse("the path does not resolve", err)
	}
	if tmp, err = os.MkdirTemp("", "scanloop-dryrun-state-"); err != nil {
		return refuse("no throwaway dir could be created", err)
	}
	abs, err := filepath.Abs(tmp)
	if err != nil {
		return refuse("the throwaway dir does not resolve", err)
	}
	if rel, err := filepath.Rel(from, abs); err == nil && filepath.IsLocal(rel) {
		return refuse("the throwaway dir "+abs+" would sit inside the state dir", nil)
	}
	info, err := os.Lstat(from)
	switch {
	case os.IsNotExist(err):
		return tmp, nil
	case err != nil:
		return refuse("the state dir cannot be read", err)
	case !info.IsDir():
		return refuse("the state dir is not a directory", nil)
	}
	err = filepath.WalkDir(from, func(path string, d fs.DirEntry, err error) error {
		if err != nil || path == from {
			return err
		}
		rel, err := filepath.Rel(from, path)
		if err != nil {
			return err
		}
		info, err := d.Info()
		switch to := filepath.Join(tmp, rel); {
		case err != nil:
			return err
		case d.IsDir():
			return os.Mkdir(to, info.Mode().Perm()|0o700)
		case info.Mode().IsRegular():
			return copyFile(path, to, info)
		}
		return &fs.PathError{Op: "copy", Path: path, Err: errors.New("not a regular file or directory (" + info.Mode().Type().String() +
			"), so it cannot be copied without the poller being able to write through it")}
	})
	if err != nil {
		return refuse("an entry could not be copied", err)
	}
	return tmp, nil
}

func copyFile(from, to string, info fs.FileInfo) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, info.Mode().Perm()|0o200)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if closed := out.Close(); err == nil {
		err = closed
	}
	if err != nil {
		return err
	}
	return os.Chtimes(to, info.ModTime(), info.ModTime())
}
