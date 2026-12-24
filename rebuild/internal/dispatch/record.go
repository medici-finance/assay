// Package dispatch keeps the local record of the work a desk handed out.
package dispatch

import (
	"bufio"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

const (
	Schema     = "dispatch-record-v1"
	Dispatched = "dispatched"
	Released   = "released"

	StampApplied = "applied"
	StampPending = "pending"
	StampSkipped = "skipped"

	RecordsFile = "dispatch-records.jsonl"
)

var (
	Kits = []string{"review", "verifier", "worker", "worker-objective"}
	// Tiers are the execution tiers a brief or a dispatch may ask for.
	Tiers = []string{"any", "strong"}
)

// Record is one line of the store. A released record carries only the fields up to Repo and the session.
type Record struct {
	Schema             string  `json:"schema"`
	Event              string  `json:"event"`
	TS                 string  `json:"ts"`
	DispatchRef        *string `json:"dispatch_ref"`
	ClaimKey           string  `json:"claim_key"`
	Repo               string  `json:"repo"`
	Item               *string `json:"item"`
	Brief              *string `json:"brief"`
	Kit                *string `json:"kit"`
	Branch             *string `json:"branch"`
	PR                 *int    `json:"pr"`
	SessionTag         string  `json:"session_tag"`
	Tier               *string `json:"tier"`
	BriefExec          *string `json:"brief_exec_tier"`
	BriefEffort        *string `json:"brief_effort"`
	ModelStamp         *string `json:"model_stamp"`
	Attempt            *int    `json:"attempt_local"`
	InstructionsSHA256 *string `json:"dispatch_instructions_sha256"`
	ReceiptDigest      *string `json:"consumer_receipt_digest,omitempty"`
}

var (
	reClaimKey  = regexp.MustCompile(`^[\x21-\x3F\x41-\x7E]{1,226}$`)
	reRefSuffix = regexp.MustCompile(`^@[0-9]{8}T[0-9]{6}Z\.[0-9a-f]{12}$`)

	anything = regexp.MustCompile("")
	grammar  = map[string]*regexp.Regexp{
		"schema": anything, "event": anything, "ts": anything, "claim_key": anything, "dispatch_ref": anything,
		"repo": regexp.MustCompile(`^[A-Za-z0-9._-]{1,254}/[A-Za-z0-9._-]{1,254}$`),
		"item": regexp.MustCompile(`^(?:[a-z][a-z0-9_-]{0,31}:)?[A-Za-z0-9][A-Za-z0-9._/-]{0,127}$`),
		"brief": regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}` +
			`(?:/[A-Za-z0-9][A-Za-z0-9._-]{0,63}|(?::[A-Za-z0-9][A-Za-z0-9._-]{0,63}){3})$`),
		"branch":                       regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]{0,255}$`),
		"session_tag":                  regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$`),
		"kit":                          oneOf(Kits...),
		"tier":                         oneOf(Tiers...),
		"brief_exec_tier":              oneOf(Tiers...),
		"brief_effort":                 oneOf("S", "M", "L"),
		"model_stamp":                  oneOf(StampApplied, StampPending, StampSkipped),
		"dispatch_instructions_sha256": regexp.MustCompile(`^[0-9a-f]{64}$`),
		"consumer_receipt_digest":      regexp.MustCompile(`^cr1-[0-9a-f]{24}(,cr1-[0-9a-f]{24})*$`),
	}
)

func oneOf(words ...string) *regexp.Regexp {
	return regexp.MustCompile("^(?:" + strings.Join(words, "|") + ")$")
}

// MintRef names one dispatch of a claim: <claim key>@<time>.<nonce>.
func MintRef(claimKey string, t time.Time, random io.Reader) (string, error) {
	if !reClaimKey.MatchString(claimKey) {
		return "", fmt.Errorf("claim key %q is outside the dispatch_ref prefix grammar (1-226 printable ASCII bytes, no '@')", claimKey)
	}
	if random == nil {
		return "", errors.New("no entropy source")
	}
	var nonce [6]byte
	if _, err := io.ReadFull(random, nonce[:]); err != nil {
		return "", fmt.Errorf("reading the dispatch_ref nonce: %w", err)
	}
	return claimKey + "@" + t.UTC().Format("20060102T150405Z") + "." + hex.EncodeToString(nonce[:]), nil
}

func ValidRef(claimKey, ref string) bool { return checkRef(claimKey, ref) == nil }

func checkRef(claimKey, ref string) error {
	suffix, ok := strings.CutPrefix(ref, claimKey)
	if !ok || !strings.HasPrefix(suffix, "@") {
		return fmt.Errorf("dispatch_ref %q does not start with the record's own claim_key %q + \"@\"", ref, claimKey)
	}
	if !reRefSuffix.MatchString(suffix) {
		return fmt.Errorf("dispatch_ref %q is not <claim_key>@YYYYMMDDTHHMMSSZ.<12 lowercase hex>", ref)
	}
	return checkField("dispatch_ref", ref)
}

// ValidField reports whether a record may hold v under the JSON name.
func ValidField(name, v string) bool { return checkField(name, v) == nil }

func checkField(name, v string) error {
	const most = 256
	if len(v) > most {
		return fmt.Errorf("%s is %d bytes, over the %d-byte cap", name, len(v), most)
	}
	if !utf8.ValidString(v) {
		return fmt.Errorf("%s is not valid UTF-8", name)
	}
	for _, c := range v {
		if unicode.IsControl(c) {
			return fmt.Errorf("%s holds a control character (%U)", name, c)
		}
	}
	re, ok := grammar[name]
	if !ok {
		return fmt.Errorf("%s has no grammar in %s", name, Schema)
	}
	if !re.MatchString(v) || name == "branch" && strings.Contains(v, "..") {
		return fmt.Errorf("%s %q is outside its grammar or vocabulary", name, v)
	}
	return nil
}

func (r Record) Validate() error {
	if r.Schema != Schema {
		return fmt.Errorf("schema %q is not %q", r.Schema, Schema)
	}
	if r.Event != Dispatched && r.Event != Released {
		return fmt.Errorf("event %q is not %q or %q", r.Event, Dispatched, Released)
	}
	needed := []field{{"item", r.Item}, {"kit", r.Kit}, {"tier", r.Tier}, {"model_stamp", r.ModelStamp}}
	optional := []field{{"brief", r.Brief}, {"branch", r.Branch}, {"brief_exec_tier", r.BriefExec}, {"brief_effort", r.BriefEffort},
		{"dispatch_instructions_sha256", r.InstructionsSHA256}, {"consumer_receipt_digest", r.ReceiptDigest}}
	for _, f := range r.fields() {
		if f.v != nil {
			if err := checkField(f.name, *f.v); err != nil {
				return err
			}
		}
	}
	if _, err := time.Parse(time.RFC3339, r.TS); err != nil {
		return fmt.Errorf("ts %q is not RFC3339", r.TS)
	}
	if !reClaimKey.MatchString(r.ClaimKey) {
		return fmt.Errorf("claim_key %q is outside the prefix grammar (1-226 printable ASCII bytes, no '@')", r.ClaimKey)
	}
	if r.DispatchRef != nil {
		if err := checkRef(r.ClaimKey, *r.DispatchRef); err != nil {
			return err
		}
	}
	if r.PR != nil && *r.PR <= 0 {
		return fmt.Errorf("pr %d is not a positive number", *r.PR)
	}
	if r.Event == Released {
		if r.PR != nil || r.Attempt != nil || slices.ContainsFunc(append(needed, optional...), func(f field) bool { return f.v != nil }) {
			return errors.New("a released record carries no dispatch-only field (item, brief, kit, branch, pr, tier, brief_exec_tier, brief_effort, model_stamp, attempt_local, dispatch_instructions_sha256 must be null; consumer_receipt_digest absent)")
		}
		return nil
	}
	for _, f := range needed {
		if f.v == nil || *f.v == "" {
			return fmt.Errorf("a dispatched record needs %s", f.name)
		}
	}
	if r.Attempt == nil || *r.Attempt < 1 {
		return errors.New("a dispatched record needs attempt_local >= 1")
	}
	return nil
}

type field struct {
	name string
	v    *string
}

func (r *Record) fields() []field {
	return []field{{"schema", &r.Schema}, {"event", &r.Event}, {"ts", &r.TS}, {"dispatch_ref", r.DispatchRef},
		{"claim_key", &r.ClaimKey}, {"repo", &r.Repo}, {"item", r.Item}, {"brief", r.Brief}, {"kit", r.Kit}, {"branch", r.Branch},
		{"session_tag", &r.SessionTag}, {"tier", r.Tier}, {"brief_exec_tier", r.BriefExec}, {"brief_effort", r.BriefEffort},
		{"model_stamp", r.ModelStamp}, {"dispatch_instructions_sha256", r.InstructionsSHA256}, {"consumer_receipt_digest", r.ReceiptDigest}}
}

func RecordsPath() (string, error) {
	dir, err := kit.StateDir()
	return filepath.Join(dir, RecordsFile), err
}

// Append stamps r, numbers the attempt and writes it.
func Append(r *Record) error {
	r.Schema = Schema
	if r.TS == "" {
		r.TS = time.Now().UTC().Format(time.RFC3339)
	}
	if r.SessionTag == "" {
		if r.SessionTag = kit.SessionTag(); !ValidField("session_tag", r.SessionTag) {
			r.SessionTag = "unknown"
		}
	}
	path, err := RecordsPath()
	if err != nil {
		return fmt.Errorf("cannot resolve the desk-tools state dir: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("cannot create the desk-tools state dir: %w", err)
	}
	if r.Event == Dispatched {
		attempt := 1
		f, err := os.Open(path)
		if err == nil {
			err = scan(f, func(prior Record, _ error) {
				if prior.Event == Dispatched && prior.ClaimKey == r.ClaimKey {
					attempt++
				}
			})
			f.Close()
		}
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		r.Attempt = &attempt
	}
	if err := r.Validate(); err != nil {
		return fmt.Errorf("refusing an invalid dispatch record: %w", err)
	}
	line, err := json.Marshal(r)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(append(line, '\n'))
	return errors.Join(err, f.Close())
}

func scan(f io.Reader, each func(Record, error)) error {
	sc := bufio.NewScanner(f)
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		var r Record
		each(r, json.Unmarshal(sc.Bytes(), &r))
	}
	return sc.Err()
}

// Latest returns the last dispatched record of a claim. A damaged line after it makes the answer a refusal.
func Latest(claimKey string) (Record, error) {
	path, err := RecordsPath()
	if err != nil {
		return Record{}, err
	}
	f, err := kit.OpenRegular(path, false)
	if err != nil {
		return Record{}, kit.Refused("no dispatch record available for usage claim")
	}
	defer f.Close()
	var latest *Record
	ambiguous := false
	err = scan(f, func(r Record, bad error) {
		switch {
		case bad != nil:
			ambiguous = true
		case r.ClaimKey != claimKey || r.Event != Dispatched:
		case r.Validate() != nil:
			ambiguous = true
		default:
			latest, ambiguous = &r, false
		}
	})
	switch {
	case err != nil:
		return Record{}, err
	case latest == nil || latest.DispatchRef == nil:
		return Record{}, kit.Refused("no dispatched record for usage claim")
	case ambiguous:
		return Record{}, kit.Refused("latest dispatch for usage claim is ambiguous after invalid record")
	}
	return *latest, nil
}

// WorktreeRef is the dispatch the current worktree was made for, or "".
func WorktreeRef() string {
	out, err := kit.OutputProcess(exec.Command("git", "config", "--worktree", "assay.dispatchRef"))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// ReviewLease returns the session and dispatch that hold this worktree's review of repo, or two empty strings.
func ReviewLease(repo, claimKey string) (holder, ref string) {
	ref = kit.WorktreeConfig("", "assay.dispatchRef")
	if !ValidRef(claimKey, ref) {
		return "", ""
	}
	r, err := Latest(claimKey)
	if err != nil || r.Repo != repo || r.Kit == nil || *r.Kit != "review" || *r.DispatchRef != ref {
		return "", ""
	}
	return r.SessionTag, ref
}
