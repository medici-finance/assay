package fact

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
)

// Strict decodes exactly one JSON value into v and refuses fields v does not have: a record
// written by a newer tool must fail to read, not read as something weaker.
func Strict(raw []byte, v any) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		return err
	}
	if _, err := d.Token(); err != io.EOF {
		return errors.New("more than one value")
	}
	return nil
}

// DecodeEvent reads and validates one stored event.
func DecodeEvent(raw []byte) (Event, error) {
	var e Event
	if err := Strict(raw, &e); err != nil {
		return Event{}, err
	}
	return e, e.Validate()
}

// Validate checks the shape every event must have. It does not decide whether the event may count.
func (e Event) Validate() error {
	if e.V != 1 {
		return fmt.Errorf("event version %d is not supported", e.V)
	}
	if e.Brief.Stream() == "" || e.Brief.Num() == "" {
		return fmt.Errorf("brief %q is not <stream>/<NN>", e.Brief)
	}
	if e.Basis != Recorded && e.Basis != Imported && e.Basis != Inferred {
		return badEnum("basis", string(e.Basis))
	}
	if e.At.IsZero() && e.Basis == Recorded {
		return errors.New("a recorded event needs a time")
	}
	set := 0
	for _, has := range []bool{e.State != nil, e.Run != nil, e.Delivery != nil, e.Approval != nil, e.Change != nil} {
		if has {
			set++
		}
	}
	var own bool // the payload Kind names is there
	switch e.Kind {
	case KState:
		if own = e.State != nil; own && !e.State.To.Valid() {
			return badEnum("status", string(e.State.To))
		}
	case KRun:
		if own = e.Run != nil; own && e.Run.Started.After(e.At) {
			return errors.New("a run cannot start after it ended")
		}
		if own && slices.ContainsFunc(e.Run.Checks, CheckResult.mixed) {
			return errors.New("a check was run or answered in words, never both, and a pass or a fail in words says where to look")
		}
	case KDelivery:
		own = e.Delivery != nil
	case KApproval:
		own = e.Approval != nil
	case KCheckChange:
		if own = e.Change != nil; own && e.Basis == Recorded && strings.TrimSpace(e.Change.Why) == "" {
			return errors.New("a recorded check-change needs a reason")
		}
	case KReview: // the comment that carries a review is optional
		own = set == 0 || e.Approval != nil
		set = max(set, 1)
	case KNote:
		own = set == 0
		set = 1
	default:
		return badEnum("event kind", string(e.Kind))
	}
	if !own || set != 1 {
		return fmt.Errorf("a %s event must carry its own payload and no other", e.Kind)
	}
	return nil
}

func (r CheckResult) mixed() bool {
	a := r.Answer
	return a != nil && (r.Base != Unknown || len(r.BaseRepos) > 0 || a.Asked == "" ||
		(a.Path == "" || a.Lines == "") && (r.Result == Pass || r.Result == Fail && r.Exit == nil))
}

// FileName is where an event is stored. The digest binds the name to the content.
func (e Event) FileName() string {
	return e.At.UTC().Format("20060102T150405Z") + "-" + string(e.Kind) + "-" + Digest(e) + ".json"
}

// DecodeChecks reads a brief's `checks:` list, already decoded from YAML.
func DecodeChecks(v any) ([]Check, error) {
	if v == nil {
		return nil, nil
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	var out []Check
	if err := Strict(raw, &out); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for _, c := range out {
		if strings.TrimSpace(c.ID) == "" {
			return nil, errors.New("a check has no id")
		}
		if seen[c.ID] {
			return nil, fmt.Errorf("check id %s is used twice", c.ID)
		}
		seen[c.ID] = true
	}
	return out, nil
}
