package deskkit

// dispatchrecord.go — one structured line per dispatch, beside the audit log.
//
// WHY THIS EXISTS. A dispatch (an agent launched onto a brief or a pull request) left no durable
// trace of which brief, which pull request, which session and which tier it was: only a label on
// the pull request, once one existed, and one free-text audit line. Nothing could ask "how often
// does a strong-tier worker need a second dispatch?" or join a verify failure back to the dispatch
// that produced the work. deskdispatch now writes one `dispatched` line per dispatch, and
// deskclaim-ref writes one `released` line per release that removed a held claim, to
// <StateDir>/dispatch-records.jsonl (mode 0600, append-only, never committed to git).
//
// dispatch_ref — THE JOIN KEY. `<claim_key>@<YYYYMMDDTHHMMSSZ>.<12 lowercase hex>`:
// the claim key (per ITEM — every re-dispatch, re-review and stale reclaim reuses it), the UTC
// second deskdispatch read right after claim-acquire succeeded, and a 48-bit nonce from a
// cryptographically secure source. The timestamp alone cannot make a per-run id (two runs of one
// item can share a second); the nonce does. The ref embeds the claim key, so it is LOCAL state:
// in clear only here and in the agent worktree's `git config --worktree assay.dispatchRef`, never
// on a non-private surface, where a consumer writes at most a sha256 of the full ref.
//
// WHAT IS NEVER RECORDED. No prompt text, brief body, PR/issue text, tool output, transcript,
// vendor model name or per-person metric. There is no free-text field, and the validator is what
// makes that true: every string is a fixed token, an identifier matching its own grammar (repo,
// item, brief, branch, session_tag) or a closed-vocabulary value (kit, the two tier fields,
// brief_effort, model_stamp), so no space, markdown link, URL with a scheme, mention, markup or
// format character can land in one, and a model slug cannot land in a tier field. claim_key and
// dispatch_ref are WIDER: the claim-key grammar is every printable ASCII byte but space and `@`,
// because deskclaim-ref accepts such keys, so a quote, angle bracket, ampersand or backtick can
// land in either and a consumer encodes both on output. Two fields
// are not chosen by the dispatcher: `brief` is copied from the brief file's own `brief:` line and
// `session_tag` from the environment, so the writer drops a value outside its grammar (brief to
// null, session_tag to "unknown") rather than record it. An identifier still names its repo,
// item, branch and brief, so a dispatch into a private repo is not public-safe as written. These
// records are for aggregate analysis per brief / tier / kit, never for ranking people or agents.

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
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// DispatchRecordSchema is the record's schema id; a reader refuses any other value.
const DispatchRecordSchema = "dispatch-record-v1"

// The two events. `dispatched` is written by deskdispatch after its model-stamp step; `released`
// by deskclaim-ref after a release that removed an existing claim.
const (
	DispatchEventDispatched = "dispatched"
	DispatchEventReleased   = "released"
)

// The model-stamp outcomes a `dispatched` line records (deskdispatch step 5).
const (
	ModelStampApplied = "applied"
	ModelStampPending = "pending"
	ModelStampSkipped = "skipped"
)

// DispatchRecordsFile is the record store's file name inside StateDir, beside audit.jsonl.
const DispatchRecordsFile = "dispatch-records.jsonl"

// dispatchRecordMaxBytes bounds every string field and the dispatch_ref as a whole.
const dispatchRecordMaxBytes = 256

// dispatchRefNonceBytes is the nonce size: 6 bytes = 48 bits = 12 lowercase hex characters.
const dispatchRefNonceBytes = 6

// dispatchRefTimeLayout is ISO-8601 basic form, UTC: YYYYMMDDTHHMMSSZ.
const dispatchRefTimeLayout = "20060102T150405Z"

// claimKeyRe bounds a claim key to the prefix grammar every dispatch_ref consumer parses: 1-226
// printable ASCII bytes with no `@`, no space and no control byte. 226 = 256 - len("@" + 16-byte
// timestamp + "." + 12-char nonce), so a ref built from any accepted key fits the 256-byte cap.
var claimKeyRe = regexp.MustCompile(`^[\x21-\x3F\x41-\x7E]{1,226}$`)

// dispatchRefSuffixRe is everything after the claim key: "@" timestamp "." nonce.
var dispatchRefSuffixRe = regexp.MustCompile(`^@[0-9]{8}T[0-9]{6}Z\.[0-9a-f]{12}$`)

// consumerReceiptDigestRe is consumer_receipt_digest: one or more consumer-receipt-v1 digests,
// comma-joined.
var consumerReceiptDigestRe = regexp.MustCompile(`^cr1-[0-9a-f]{24}(,cr1-[0-9a-f]{24})*$`)

// The identifier grammars of the remaining string fields. repo is the forge-name alphabet
// (letters, digits, `.`, `_`, `-`) on each side of the one slash, with no first-character rule:
// the dispatcher admits a repo by roster membership alone, and a roster entry is held only to
// "exactly one slash", so a forge-name slug is recorded (`owner/.github`, `owner/_x`) while the
// WHOLE slug fits the 256-byte record cap, which checkRecordString applies before this grammar.
// repo is not nullable, so two kinds of rostered slug still lose their line with a WARNING: one
// outside that alphabet (no forge hosts it), and one over 256 bytes in all, which a forge with
// long project paths can host (each side fits its 254-character bound; the cap refuses the whole).
// item and branch are deskdispatch's own item-key and branch rules, bounded by the 256-byte
// record cap; a longer branch is recorded null by the writer. For the two fields the dispatcher
// does not choose, each grammar is the shape the real values take: a brief id is `<stream>/<NN>`
// (v1) or `<cell>:<alias>:<stream>:<NN>` (v2), and a session tag is a token such as a session UUID.
var (
	recordRepoRe    = regexp.MustCompile(`^[A-Za-z0-9._-]{1,254}/[A-Za-z0-9._-]{1,254}$`)
	recordItemRe    = regexp.MustCompile(`^(?:[a-z][a-z0-9_-]{0,31}:)?[A-Za-z0-9][A-Za-z0-9._/-]{0,127}$`)
	recordBranchRe  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]{0,255}$`)
	recordBriefV1Re = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}/[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)
	recordBriefV2Re = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}(?::[A-Za-z0-9][A-Za-z0-9._-]{0,63}){3}$`)
	recordSessionRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$`)
)

// dispatchKits is the closed kit vocabulary, the kits deskdispatch carries, sorted.
var dispatchKits = []string{"review", "verifier", "worker", "worker-objective"}

// DispatchKits returns the record's kit vocabulary (a copy).
func DispatchKits() []string { return append([]string(nil), dispatchKits...) }

// UnknownSessionTag is the session_tag of a line whose session label is absent or outside the
// session grammar.
const UnknownSessionTag = "unknown"

// DispatchRecord is one line of the dispatch record store. Nullable fields are pointers so a
// missing value serializes as JSON null — never as a guessed default. The JSON keys and their
// order are the schema.
type DispatchRecord struct {
	Schema      string  `json:"schema"`
	Event       string  `json:"event"`
	TS          string  `json:"ts"`
	DispatchRef *string `json:"dispatch_ref"`
	ClaimKey    string  `json:"claim_key"`
	Repo        string  `json:"repo"`
	Item        *string `json:"item"`
	Brief       *string `json:"brief"`
	Kit         *string `json:"kit"`
	Branch      *string `json:"branch"`
	PR          *int    `json:"pr"`
	SessionTag  string  `json:"session_tag"`
	Tier        *string `json:"tier"`
	BriefExec   *string `json:"brief_exec_tier"`
	BriefEffort *string `json:"brief_effort"`
	ModelStamp  *string `json:"model_stamp"`
	// AttemptLocal is 1 + the number of earlier `dispatched` lines with the same claim_key in
	// THIS store. It is a LOCAL ordinal — a second machine dispatching the same item keeps its
	// own count — never a global attempt number.
	AttemptLocal *int `json:"attempt_local"`
	// DispatchInstructionsSHA256 is the sha256 of the role dispatch-instruction file quoted into
	// the prompt (ASSAY_DISPATCH_INSTRUCTIONS), 64 lowercase hex; null when the run's kit took no
	// entry and on every `released` line. Never the file's path: a path is free text.
	DispatchInstructionsSHA256 *string `json:"dispatch_instructions_sha256"`
	// ConsumerReceiptDigest is the comma-joined consumer-receipt-v1 digests (cr1- and 24
	// lowercase hex each) that admitted this dispatch at pickup. The key
	// is omitted when no handoff edge admitted the brief, so every other record line is
	// unchanged; a released line never carries it.
	ConsumerReceiptDigest *string `json:"consumer_receipt_digest,omitempty"`
}

// MintDispatchRef builds `<claimKey>@<t as YYYYMMDDTHHMMSSZ>.<12 lowercase hex>` from an injected
// instant and an injected entropy source (production passes time.Now().UTC() and
// crypto/rand.Reader). A short or failing read is an ERROR: the caller proceeds with no ref, and
// this never falls back to a weaker source or invents a nonce.
func MintDispatchRef(claimKey string, t time.Time, rnd io.Reader) (string, error) {
	if !claimKeyRe.MatchString(claimKey) {
		return "", fmt.Errorf("claim key %q is outside the dispatch_ref prefix grammar (1-226 printable ASCII bytes, no '@')", claimKey)
	}
	if rnd == nil {
		return "", errors.New("no entropy source")
	}
	var b [dispatchRefNonceBytes]byte
	if _, err := io.ReadFull(rnd, b[:]); err != nil {
		return "", fmt.Errorf("reading the dispatch_ref nonce: %w", err)
	}
	return claimKey + "@" + t.UTC().Format(dispatchRefTimeLayout) + "." + hex.EncodeToString(b[:]), nil
}

// ValidDispatchRef reports whether ref is exactly `<claimKey>@YYYYMMDDTHHMMSSZ.<12 lowercase hex>`
// for this claimKey — the same test ValidateDispatchRecord applies — so a writer can fall back to
// a null ref instead of having the whole line refused.
func ValidDispatchRef(claimKey, ref string) bool {
	return dispatchRefErr(claimKey, ref) == nil
}

func dispatchRefErr(claimKey, ref string) error {
	if !strings.HasPrefix(ref, claimKey+"@") {
		return fmt.Errorf("dispatch_ref %q does not start with the record's own claim_key %q + \"@\"", ref, claimKey)
	}
	if !dispatchRefSuffixRe.MatchString(ref[len(claimKey):]) {
		return fmt.Errorf("dispatch_ref %q is not <claim_key>@YYYYMMDDTHHMMSSZ.<12 lowercase hex>", ref)
	}
	return checkRecordString("dispatch_ref", ref)
}

// ValidDispatchRecordField reports whether v is a value the validator accepts for the named
// string field (its JSON key), so a writer can drop an optional value to null instead of having
// the whole line refused. It is the validator's own check, not a copy.
func ValidDispatchRecordField(name, v string) bool {
	return checkRecordField(name, v) == nil
}

// DispatchRecordSessionTag is SessionTag() when it fits the session grammar, else "unknown": the
// environment value is recorded only when it is a token, never as whatever text it held.
func DispatchRecordSessionTag() string {
	if s := SessionTag(); recordSessionRe.MatchString(s) {
		return s
	}
	return UnknownSessionTag
}

// ValidateDispatchRecord refuses a record that is not exactly the schema: an unknown schema or
// event, a timestamp that is not RFC3339, a claim key outside the prefix grammar, a dispatch_ref
// that is not `<the record's OWN claim_key>@YYYYMMDDTHHMMSSZ.<12 lowercase hex>`, a tier outside
// the dispatch tier vocabulary, an effort outside S/M/L, a model_stamp outside
// applied/pending/skipped, a kit outside the kit vocabulary, a repo, item, brief, branch or
// session_tag outside its identifier grammar, any string over 256 bytes or carrying a control
// character, and the per-event field shape (a `released` line carries none of the dispatch-only
// fields).
func ValidateDispatchRecord(r DispatchRecord) error {
	if r.Schema != DispatchRecordSchema {
		return fmt.Errorf("schema %q is not %q", r.Schema, DispatchRecordSchema)
	}
	if r.Event != DispatchEventDispatched && r.Event != DispatchEventReleased {
		return fmt.Errorf("event %q is not %q or %q", r.Event, DispatchEventDispatched, DispatchEventReleased)
	}
	strs := []struct {
		name string
		v    *string
	}{
		{"schema", &r.Schema}, {"event", &r.Event}, {"ts", &r.TS}, {"dispatch_ref", r.DispatchRef},
		{"claim_key", &r.ClaimKey}, {"repo", &r.Repo}, {"item", r.Item}, {"brief", r.Brief},
		{"kit", r.Kit}, {"branch", r.Branch}, {"session_tag", &r.SessionTag}, {"tier", r.Tier},
		{"brief_exec_tier", r.BriefExec}, {"brief_effort", r.BriefEffort}, {"model_stamp", r.ModelStamp},
		{"dispatch_instructions_sha256", r.DispatchInstructionsSHA256},
		{"consumer_receipt_digest", r.ConsumerReceiptDigest},
	}
	for _, s := range strs {
		if s.v == nil {
			continue
		}
		if err := checkRecordField(s.name, *s.v); err != nil {
			return err
		}
	}
	if _, err := time.Parse(time.RFC3339, r.TS); err != nil {
		return fmt.Errorf("ts %q is not RFC3339", r.TS)
	}
	if !claimKeyRe.MatchString(r.ClaimKey) {
		return fmt.Errorf("claim_key %q is outside the prefix grammar (1-226 printable ASCII bytes, no '@')", r.ClaimKey)
	}
	if r.DispatchRef != nil {
		if err := dispatchRefErr(r.ClaimKey, *r.DispatchRef); err != nil {
			return err
		}
	}
	if r.PR != nil && *r.PR <= 0 {
		return fmt.Errorf("pr %d is not a positive number", *r.PR)
	}
	switch r.Event {
	case DispatchEventDispatched:
		for _, req := range []struct {
			name string
			v    *string
		}{{"item", r.Item}, {"kit", r.Kit}, {"tier", r.Tier}, {"model_stamp", r.ModelStamp}} {
			if req.v == nil || *req.v == "" {
				return fmt.Errorf("a dispatched record needs %s", req.name)
			}
		}
		if r.AttemptLocal == nil || *r.AttemptLocal < 1 {
			return errors.New("a dispatched record needs attempt_local >= 1")
		}
	case DispatchEventReleased:
		if r.Item != nil || r.Brief != nil || r.Kit != nil || r.Branch != nil || r.PR != nil ||
			r.Tier != nil || r.BriefExec != nil || r.BriefEffort != nil || r.ModelStamp != nil || r.AttemptLocal != nil ||
			r.DispatchInstructionsSHA256 != nil || r.ConsumerReceiptDigest != nil {
			return errors.New("a released record carries no dispatch-only field (item, brief, kit, branch, pr, tier, brief_exec_tier, brief_effort, model_stamp, attempt_local, dispatch_instructions_sha256 must be null; consumer_receipt_digest absent)")
		}
	}
	return nil
}

// checkRecordField applies the per-string bound and then the named field's own grammar or
// closed vocabulary. Every string field has one; schema, event, ts, claim_key and dispatch_ref
// are checked exactly by ValidateDispatchRecord itself.
func checkRecordField(name, v string) error {
	if err := checkRecordString(name, v); err != nil {
		return err
	}
	var ok bool
	switch name {
	case "repo":
		ok = recordRepoRe.MatchString(v)
	case "item":
		ok = recordItemRe.MatchString(v)
	case "brief":
		ok = recordBriefV1Re.MatchString(v) || recordBriefV2Re.MatchString(v)
	case "kit":
		ok = containsString(dispatchKits, v)
	case "branch":
		ok = recordBranchRe.MatchString(v) && !strings.Contains(v, "..")
	case "session_tag":
		ok = recordSessionRe.MatchString(v)
	case "tier", "brief_exec_tier":
		ok = isDispatchTier(v)
	case "brief_effort":
		ok = v == "S" || v == "M" || v == "L"
	case "model_stamp":
		ok = v == ModelStampApplied || v == ModelStampPending || v == ModelStampSkipped
	case "dispatch_instructions_sha256":
		ok = dispatchInstructionsDigestRe.MatchString(v)
	case "consumer_receipt_digest":
		ok = consumerReceiptDigestRe.MatchString(v)
	case "schema", "event", "ts", "claim_key", "dispatch_ref":
		ok = true // each is held to its own grammar by ValidateDispatchRecord itself
	default:
		// Fail closed: a field this switch does not name has no grammar, so it is refused
		// rather than recorded as whatever text it holds.
		return fmt.Errorf("%s has no grammar in %s", name, DispatchRecordSchema)
	}
	if !ok {
		return fmt.Errorf("%s %q is outside its grammar or vocabulary", name, v)
	}
	return nil
}

// checkRecordString enforces the per-field bound: at most 256 bytes, valid UTF-8, no control
// character (a newline would split the line; an escape sequence would rewrite a terminal).
func checkRecordString(name, v string) error {
	if len(v) > dispatchRecordMaxBytes {
		return fmt.Errorf("%s is %d bytes, over the %d-byte cap", name, len(v), dispatchRecordMaxBytes)
	}
	if !utf8.ValidString(v) {
		return fmt.Errorf("%s is not valid UTF-8", name)
	}
	for _, c := range v {
		if unicode.IsControl(c) {
			return fmt.Errorf("%s holds a control character (%U)", name, c)
		}
	}
	return nil
}

// DispatchRecordsPath is <StateDir>/dispatch-records.jsonl.
func DispatchRecordsPath() (string, error) {
	dir, err := deskDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, DispatchRecordsFile), nil
}

// AppendDispatchRecord stamps the schema (and, when empty, ts and session_tag), computes
// attempt_local for a `dispatched` line, validates, and appends ONE line to
// <StateDir>/dispatch-records.jsonl (mode 0600, O_APPEND). A record that does not validate is
// never written. No rotation: one line per dispatch is low volume.
func AppendDispatchRecord(r *DispatchRecord) error {
	if r == nil {
		return errors.New("nil dispatch record")
	}
	r.Schema = DispatchRecordSchema
	if r.TS == "" {
		r.TS = time.Now().UTC().Format(time.RFC3339)
	}
	if r.SessionTag == "" {
		r.SessionTag = DispatchRecordSessionTag()
	}
	dir, err := deskDir()
	if err != nil {
		return fmt.Errorf("cannot resolve the desk-tools state dir: %w", err)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("cannot create the desk-tools state dir: %w", err)
	}
	path := filepath.Join(dir, DispatchRecordsFile)
	if r.Event == DispatchEventDispatched {
		n, err := countDispatched(path, r.ClaimKey)
		if err != nil {
			return err
		}
		a := n + 1
		r.AttemptLocal = &a
	}
	if err := ValidateDispatchRecord(*r); err != nil {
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
	if _, err := f.Write(append(line, '\n')); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

// countDispatched counts the `dispatched` lines for claimKey already in the store. An absent file
// is zero; an unreadable one is an error (a guessed ordinal is worse than none). A line that does
// not parse is skipped — the store is append-only and one torn line must not wedge every later
// dispatch's record.
func countDispatched(path, claimKey string) (int, error) {
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	defer f.Close()
	n := 0
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		var rec struct {
			Event    string `json:"event"`
			ClaimKey string `json:"claim_key"`
		}
		if json.Unmarshal(sc.Bytes(), &rec) != nil {
			continue
		}
		if rec.Event == DispatchEventDispatched && rec.ClaimKey == claimKey {
			n++
		}
	}
	if err := sc.Err(); err != nil {
		return 0, err
	}
	return n, nil
}

// LatestUsageDispatch resolves the latest append-order dispatched event, never a release.
// Historical torn lines must not wedge this append-only store. An invalid line
// after the selected dispatch makes the join ambiguous: it could contain a newer
// dispatch for this claim. Only a later valid matching dispatch restores certainty.
// Unknown fields are tolerated; selected records still pass the owner's validator.
func LatestUsageDispatch(key string) (DispatchRecord, error) {
	path, e := DispatchRecordsPath()
	if e != nil {
		return DispatchRecord{}, e
	}
	f, e := openRosterBeaconFile(path, false)
	if e != nil {
		return DispatchRecord{}, Refused("no dispatch record available for usage claim")
	}
	defer f.Close()
	var latest DispatchRecord
	found := false
	ambiguous := false
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 4096), 1024*1024)
	for sc.Scan() {
		var r DispatchRecord
		if json.Unmarshal(sc.Bytes(), &r) != nil {
			ambiguous = true
			continue
		}
		if r.ClaimKey == key && r.Event == DispatchEventDispatched {
			if ValidateDispatchRecord(r) != nil {
				ambiguous = true
				continue
			}
			latest = r
			found = true
			ambiguous = false
		}
	}
	if e = sc.Err(); e != nil {
		return latest, e
	}
	if !found || latest.DispatchRef == nil {
		return latest, Refused("no dispatched record for usage claim")
	}
	if ambiguous {
		return DispatchRecord{}, Refused("latest dispatch for usage claim is ambiguous after invalid record")
	}
	return latest, nil
}

// WorktreeDispatchRef returns the `assay.dispatchRef` deskdispatch recorded in the current
// worktree's config, or "" when there is none (not a worktree, the extension is off, the key is
// absent). Like the run key, it is read from the worktree the verb runs in, never from a flag.
func WorktreeDispatchRef() string {
	out, err := OutputProcess(exec.Command("git", "config", "--worktree", "assay.dispatchRef"))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// WorktreeReviewLeaseIdentity joins this checkout's private dispatch ref to
// its recorded review dispatch. The child may have a different process session.
// A later dispatch, an unreadable receipt or a shared repo setting proves nothing.
func WorktreeReviewLeaseIdentity(repo, key string) (holder, run string) {
	run = worktreeConfigValue("", "assay.dispatchRef")
	if !ValidDispatchRef(key, run) {
		return "", ""
	}
	record, err := LatestUsageDispatch(key)
	if err != nil || record.Repo != repo || record.Kit == nil || *record.Kit != "review" || record.DispatchRef == nil || *record.DispatchRef != run {
		return "", ""
	}
	return record.SessionTag, run
}
