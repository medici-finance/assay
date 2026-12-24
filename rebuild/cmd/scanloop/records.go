package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/issueflow"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

const (
	exitFile    = "intake-exits.jsonl"
	handoffFile = "intake-handoffs-v1.jsonl"
	exitSchema  = "intake-exit-v1"
)

// An issue leaves intake by exactly one of these.
const (
	placeholder      = "placeholder"
	bug              = "bug"
	rejectedWatching = "rejected-watching"
)

var exits = []string{placeholder, bug, "finding", "needs-decision", rejectedWatching}

// Exit has its own type, and the record its name, because the decoder shows them in its messages.
type Exit string

// IntakeExitRecord is one line of exitFile. Its form is spec/intake-exit-v1.md.
type IntakeExitRecord struct {
	Schema      string `json:"schema"`
	Source      string `json:"source"`
	Item        string `json:"item"`
	Repo        string `json:"repo"`
	Exit        Exit   `json:"exit"`
	Detail      string `json:"detail"`
	Artifact    string `json:"artifact"`
	DecidedBy   string `json:"decided_by"`
	TriagerRole string `json:"triager_role"`
	TriagerTier string `json:"triager_tier"`
	Opened      string `json:"opened"`
	Triaged     string `json:"triaged"`
	Kind        string `json:"kind"`
	Trust       string `json:"trust"`
	SessionTag  string `json:"session_tag"`
	DispatchRef string `json:"dispatch_ref"`
}

var (
	roles = strings.Fields("the-desk worker-desk review-desk verify-desk intake-desk pr-review-desk driver")
	kinds = []string{newIssue, update, unreadable, noTarget, outside}
	trust = []string{admitted, quarantine, unchecked}

	issueItem   = regexp.MustCompile(`^([A-Za-z0-9][A-Za-z0-9-]*/[A-Za-z0-9._-]+)#[1-9][0-9]*$`)
	repoSlug    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]*/[A-Za-z0-9._-]+$`)
	sessionTag  = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,128}$`)
	dispatchRef = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]*--[A-Za-z0-9._/-]+@[0-9]{8}T[0-9]{6}Z\.[0-9a-f]{12}$`)
	artifactRef = regexp.MustCompile(`^([a-z0-9][a-z0-9-]*/[0-9]{2,4}|([A-Za-z0-9][A-Za-z0-9-]*/[A-Za-z0-9._-]+)?#[1-9][0-9]*|` +
		`F-[A-Za-z0-9][A-Za-z0-9-]*|scan-pr:[A-Za-z0-9][A-Za-z0-9-]*/[A-Za-z0-9._-]+)$`)
)

func clip(s string, n int) string {
	if len(s) > n {
		s = s[:n] + "…"
	}
	return fmt.Sprintf("%q", s)
}

func (r IntakeExitRecord) check() error {
	if why := r.flaw(); why != "" {
		return kit.Refused("intake-exit-v1: " + why)
	}
	return nil
}

func (r IntakeExitRecord) flaw() string {
	switch m := issueItem.FindStringSubmatch(r.Item); {
	case m == nil:
		return "an issue item must be owner/repo#N, got " + clip(r.Item, 64)
	case r.Repo != m[1]:
		return "repo " + clip(r.Repo, 64) + " is not the item's repo " + m[1]
	case !slices.Contains(exits, string(r.Exit)):
		return clip(string(r.Exit), 32) + " is not a tracked exit; the exits are " + strings.Join(exits, ", ")
	case r.Exit == rejectedWatching && r.Detail != "rejected" && r.Detail != "watching":
		return "exit rejected-watching needs detail rejected or watching, got " + clip(r.Detail, 16)
	case r.Exit != rejectedWatching && r.Detail != "":
		return "detail is only for exit rejected-watching, not " + string(r.Exit)
	case r.Artifact == "" && r.Exit != rejectedWatching:
		return "exit " + string(r.Exit) + " needs an artifact: what the item became"
	case r.Artifact != "" && !artifactRef.MatchString(r.Artifact):
		return "artifact " + clip(r.Artifact, 64) + " is not a typed ref (<stream>/<NN>, owner/repo#N, #N, F-<slug>, scan-pr:owner/repo)"
	case !slices.Contains(roles, r.TriagerRole):
		return "triager_role must be one of the closed role set (" + strings.Join(roles, ", ") + "); got " + clip(r.TriagerRole, 14)
	case r.DecidedBy == "judgment" && r.TriagerTier != "any" && r.TriagerTier != "strong":
		return "a judgment record's triager_tier is any or strong, got " + clip(r.TriagerTier, 16)
	}
	triaged, err := time.Parse(time.RFC3339, r.Triaged)
	if err != nil {
		return "triaged must be RFC3339, got " + clip(r.Triaged, 40)
	}
	if opened, err := time.Parse(time.RFC3339, r.Opened); r.Opened != "" && err != nil {
		return "opened must be RFC3339 or empty, got " + clip(r.Opened, 40)
	} else if opened.After(triaged) {
		return "opened " + r.Opened + " is after triaged " + r.Triaged
	}
	switch {
	case r.Kind != "" && !slices.Contains(kinds, r.Kind):
		return "kind must be one of the classifier reasons (" + strings.Join(kinds, ", ") + "); got " + clip(r.Kind, 40)
	case r.Trust != "" && !slices.Contains(trust, r.Trust):
		return "trust must be an admission state (" + strings.Join(trust, ", ") + "); got " + clip(r.Trust, 24)
	case r.SessionTag != "" && !sessionTag.MatchString(r.SessionTag):
		return "session_tag has characters outside [A-Za-z0-9._:-] or is too long"
	case r.DispatchRef != "" && !dispatchRef.MatchString(r.DispatchRef):
		return "dispatch_ref does not parse as <claim_key>@YYYYMMDDTHHMMSSZ.<12 lowercase hex> (spec/intake-exit-v1.md); got " +
			clip(r.DispatchRef, 64)
	}
	return ""
}

func (r IntakeExitRecord) sameEvent(o IntakeExitRecord) bool {
	return strings.EqualFold(r.Item, o.Item) && r.Opened == o.Opened
}

// audit writes the exit to the audit log, which happens before the record.
func (r IntakeExitRecord) audit(lane string) error {
	return kit.Log(kit.Entry{Tool: "scanloop", Verb: "land", Repo: r.Repo, Result: string(r.Exit), Detail: lane + " -> " + r.Artifact})
}

func ownSessionTag() string {
	if tag := kit.SessionTag(); sessionTag.MatchString(tag) {
		return tag
	}
	return ""
}

// locked holds the audit log's lock, which also guards the files beside it.
func locked(do func(state string) error) error {
	dir, err := kit.StateDir()
	if err != nil {
		return kit.Unverifiable("cannot resolve the desk state dir (HOME missing?)", err)
	}
	lock, err := kit.AcquireAuditLock(dir, kit.AuditLockWait)
	if err != nil {
		return err
	}
	defer lock.Release()
	return do(dir)
}

func eachLine(path string, do func(line []byte) error) error {
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close()
	lines := bufio.NewScanner(f)
	lines.Buffer(make([]byte, 64*1024), 1024*1024)
	for lines.Scan() {
		if err := do(lines.Bytes()); err != nil {
			return err
		}
	}
	return lines.Err()
}

func readExits(path string) (out []IntakeExitRecord, err error) {
	n := 0
	err = eachLine(path, func(line []byte) error {
		n++
		if strings.TrimSpace(string(line)) == "" {
			return nil
		}
		var r IntakeExitRecord
		if err := json.Unmarshal(line, &r); err != nil {
			return kit.Unverifiable(fmt.Sprintf("%s line %d does not parse", exitFile, n), err)
		}
		out = append(out, r)
		return nil
	})
	if desk := (*kit.DeskError)(nil); err != nil && !errors.As(err, &desk) {
		err = kit.Unverifiable("cannot read "+exitFile, err)
	}
	return out, err
}

// save appends the record, after audit, unless the event has left by the same exit already.
func (r IntakeExitRecord) save(audit func() error) (wrote bool, err error) {
	if err := r.check(); err != nil {
		return false, err
	}
	line, err := json.Marshal(r)
	if err != nil {
		return false, kit.Unverifiable("cannot encode the exit record", err)
	}
	err = locked(func(dir string) error {
		path := filepath.Join(dir, exitFile)
		all, err := readExits(path)
		if err != nil {
			return err
		}
		if i := slices.IndexFunc(all, r.sameEvent); i >= 0 && all[i].Exit == r.Exit {
			return nil
		} else if i >= 0 {
			opened := r.Opened
			if opened == "" {
				opened = "unknown"
			}
			return kit.Refusedf("%s (opened %s) already left by %s; refusing to also record %s. "+
				"One inbound event leaves by exactly one exit; the first recorded exit stands.", r.Item, opened, clip(string(all[i].Exit), 32), r.Exit)
		}
		if err := audit(); err != nil {
			return err
		}
		f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
		if err != nil {
			return kit.Unverifiable("cannot open "+exitFile, err)
		}
		_, err = f.Write(append(line, '\n'))
		closed := f.Close()
		if err != nil {
			return kit.Unverifiable("cannot write "+exitFile, err)
		}
		if closed != nil {
			return kit.Unverifiable("cannot close "+exitFile, closed)
		}
		wrote = true
		return nil
	})
	return wrote, err
}

func readHandoffs(path string) (out []issueflow.IntakeHandoff, err error) {
	err = eachLine(path, func(line []byte) error {
		h, err := issueflow.Decode(line)
		out = append(out, h)
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// saveHandoff appends the judgment, whose revisions follow one another. The same one again changes nothing.
func saveHandoff(h issueflow.IntakeHandoff) error {
	return locked(func(dir string) error {
		path := filepath.Join(dir, handoffFile)
		all, err := readHandoffs(path)
		if err != nil {
			return kit.Unverifiable("cannot read intake handoff history", err)
		}
		last := 0
		for _, prev := range all {
			if !strings.EqualFold(prev.Item, h.Item) || prev.Opened != h.Opened {
				continue
			}
			if prev.Revision == h.Revision {
				if reflect.DeepEqual(prev, h) {
					return nil
				}
				return kit.Refused("intake handoff revision already contains another judgment")
			}
			last = max(last, prev.Revision)
		}
		if h.Revision != last+1 {
			return kit.Refusedf("intake handoff revision must be %d", last+1)
		}
		raw, err := json.Marshal(h)
		if err != nil {
			return err
		}
		f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			return kit.Unverifiable("cannot open intake handoff history", err)
		}
		if _, err := f.Write(append(raw, '\n')); err != nil {
			f.Close()
			return kit.Unverifiable("cannot append intake handoff history", err)
		}
		if err := f.Sync(); err != nil {
			f.Close()
			return kit.Unverifiable("cannot sync intake handoff history", err)
		}
		return f.Close()
	})
}
