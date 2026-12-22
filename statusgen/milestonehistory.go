package main

// Milestone scope and identity in history and exports (milestone-support/12).
//
// Membership of a delivery milestone is read, never stored: each change to a
// milestone record on the protected default branch's first-parent line is one
// `membership` observation (spec/brief-flow-event-v1.md §14.3). Acceptance
// enters history only as a pointer to an existing receipt and its decision.
// Historical counts replay membership and the board historian at each point;
// a point no observation covers is unknown, never zero, and today's membership
// is never projected backwards. The core functions take explicit values and
// grant nothing: no claim, dispatch, verification, flip or acceptance.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/statusgen/domain"
	"github.com/medici-finance/assay/statusgen/readercaps"
	"github.com/medici-finance/assay/statusgen/workref"
)

// Identity adapter ----------------------------------------------------------

var (
	errIdentityUnbound = errors.New("reference has no reviewed identity binding; refused, never minted")
	errForeignRoot     = errors.New("reference names another repository root; refused")
)

// briefIdentities resolves a brief reference to its permanent uuid. Spelling
// aliases (one identity in different grammars) go through workref; locator
// aliases (renumber, rename, archive) go through the effective-dated spans.
// It never invents an identity.
type briefIdentities struct {
	declaring *workref.Context
	roots     workref.Registry // roots only: the compatibility projection
	bound     workref.Registry // roots plus reviewed uuid bindings
	spans     *AliasRegistry
}

// newBriefIdentities builds the adapter from explicit inputs. declaring is the
// repository's own root; bindings carry each brief's frontmatter uuid and any
// reviewed historical identity aliases.
func newBriefIdentities(declaring *workref.Context, roots []workref.Root, bindings []workref.Binding, spans *AliasRegistry) (*briefIdentities, error) {
	r, err := workref.NewRegistry(roots, nil)
	if err != nil {
		return nil, err
	}
	b, err := workref.NewRegistry(roots, bindings)
	if err != nil {
		return nil, err
	}
	return &briefIdentities{declaring: declaring, roots: r, bound: b, spans: spans}, nil
}

// compatAlias projects a brief spelling onto the `<stream>/<NN>` locator the
// board historian already writes. A spelling workref does not parse is kept
// byte-for-byte (the existing behaviour); a qualified spelling of another root
// is refused. Number spellings are never normalized beyond workref's grammar.
func (b *briefIdentities) compatAlias(spelling string) (string, error) {
	ref, err := workref.Parse(spelling, workref.TypedBrief)
	if err != nil {
		return spelling, nil
	}
	if ref.Repo == "" {
		return ref.Stream + "/" + ref.Number, nil
	}
	if b == nil || b.declaring == nil {
		return spelling, nil
	}
	res, err := workref.Resolve(spelling, b.declaring, b.roots, workref.TypedBrief)
	if err != nil {
		return "", fmt.Errorf("brief reference refused: %v", err)
	}
	if res.Cell != b.declaring.Cell || res.Repo != b.declaring.Repo {
		return "", errForeignRoot
	}
	return res.Stream + "/" + res.Number, nil
}

// UUID resolves ref at instant at: an alias span first (ambiguity refuses),
// then a reviewed binding. Anything else is refused and counted by the caller.
func (b *briefIdentities) UUID(ref string, at time.Time) (string, error) {
	if b == nil {
		return "", fmt.Errorf("%s: %w", ref, errIdentityUnbound)
	}
	compat, err := b.compatAlias(ref)
	if err != nil {
		return "", err
	}
	var spanErr error
	if b.spans != nil {
		u, serr := b.spans.Resolve(compat, at)
		if serr == nil {
			return u, nil
		}
		if errors.Is(serr, errAliasAmbiguous) {
			return "", serr
		}
		spanErr = serr
	}
	if b.declaring != nil {
		if res, rerr := workref.Resolve(ref, b.declaring, b.bound, workref.TypedBrief); rerr == nil && uuidV4Re.MatchString(res.LogicalKey) {
			return res.LogicalKey, nil
		}
	}
	unbound := fmt.Errorf("%s: %w", compat, errIdentityUnbound)
	if spanErr != nil {
		unbound = fmt.Errorf("%w; %w", spanErr, errIdentityUnbound)
	}
	return "", unbound // identity-unbound
}

// historyTrajectories groups historian rows by permanent identity, so one
// brief keeps one trajectory across its aliases. Rows that resolve to no
// single identity are returned as refused, never guessed.
func historyTrajectories(entries []HistoryEntry, ids *briefIdentities) (map[string][]HistoryEntry, []error) {
	out := map[string][]HistoryEntry{}
	var refused []error
	for i, e := range entries {
		ts, err := time.Parse(time.RFC3339, e.Ts)
		if err != nil {
			refused = append(refused, fmt.Errorf("history row %d: unparseable ts", i+1))
			continue
		}
		uuid, err := ids.UUID(e.Brief, ts.UTC())
		if err != nil {
			refused = append(refused, fmt.Errorf("history row %d: %w", i+1, err))
			continue
		}
		out[uuid] = append(out[uuid], e) // trajectory-key
	}
	for k := range out {
		sort.SliceStable(out[k], func(i, j int) bool { return out[k][i].Ts < out[k][j].Ts })
	}
	return out, refused
}

// joinHistoryIdentity rewrites each resolvable row's `brief` to the latest
// locator its identity carries, so an alias-keyed reader (flow.go,
// briefflow.go) sees one trajectory per brief. A brief never renamed keeps
// its rows unchanged; with no adapter the input is returned as is.
func joinHistoryIdentity(entries []HistoryEntry, ids *briefIdentities) []HistoryEntry {
	if ids == nil {
		return entries
	}
	uuids := make([]string, len(entries))
	latest := map[string]HistoryEntry{}
	for i, e := range entries {
		ts, err := time.Parse(time.RFC3339, e.Ts)
		if err != nil {
			continue
		}
		u, err := ids.UUID(e.Brief, ts.UTC())
		if err != nil {
			continue
		}
		uuids[i] = u
		if prev, ok := latest[u]; !ok || e.Ts >= prev.Ts {
			latest[u] = e
		}
	}
	out := make([]HistoryEntry, len(entries))
	for i, e := range entries {
		out[i] = e
		if uuids[i] == "" {
			continue
		}
		if name, err := ids.compatAlias(latest[uuids[i]].Brief); err == nil {
			out[i].Brief = name
		}
	}
	return out
}

// treeIdentities builds the identity adapter for a repository tree: its own
// context and roots from the graph alias registry, and the reviewed bindings
// from its brief files. It returns nil when any of them cannot be read.
func treeIdentities(root string) *briefIdentities {
	reg, _, err := loadGraphRepos(root)
	if err != nil {
		return nil
	}
	owner, _, why := milestoneOwner(reg)
	if why != "" {
		return nil
	}
	ids, err := newBriefIdentities(owner, graphRoots(reg), briefBindingsFromTree(root, *owner), nil)
	if err != nil {
		return nil
	}
	return ids
}

// flowHistory is the history read of the alias-keyed flow readers (flow.go,
// briefflow.go): the historian log with each row joined to its brief's latest
// locator (spec brief-flow-event-v1 §4.1). When the tree's identities cannot
// be built, the rows are returned unchanged, as those readers read them
// before the join.
func flowHistory(root string) ([]HistoryEntry, error) {
	entries, err := LoadHistory(historyAbsPath(root))
	if err != nil {
		return nil, err
	}
	return joinHistoryIdentity(entries, treeIdentities(root)), nil // flow-join
}

// Membership records -------------------------------------------------------

const (
	membershipSemantics = "milestone-membership/v1"
	exportSchemaV2      = "brief-flow-export/v2"
	exportReadOperation = "brief-flow-export-read"
)

// MembershipRecord is one `record: membership` observation (§14.3): either a
// milestone record's contributor set at one commit, or a pointer to an
// existing acceptance receipt and its decision.
type MembershipRecord struct {
	FactID       string
	DeliveryRef  string // <cell>:<repo>:<stream>:m-<NN>@<version>
	Observation  string // members | acceptance
	RecordPath   string
	RecordDigest string
	Members      []string // uuid[@revision], sorted; nil when coverage is unknown
	Unbound      int
	// Prerequisites are the milestone versions the record required at this
	// commit. The replay sets them; the serialized record does not carry them,
	// so nil means not read, never none.
	Prerequisites   []string
	Receipt         string
	Decision        *domain.DecisionPointer
	State           string // accepted | revoked | superseded
	Revision        string // source commit
	OccurredAt      time.Time
	ReceivedAt      time.Time
	Precision       string
	SourceAuthority string
	Coverage        string
	Digest          string
	Canonical       []byte
}

func membershipFromMap(m map[string]any) (*MembershipRecord, error) {
	mm, _ := m["membership"].(map[string]any)
	r := &MembershipRecord{
		FactID:          bfeStr(m, "fact_id"),
		DeliveryRef:     bfeStr(m, "delivery_ref"),
		Observation:     bfeStr(mm, "observation"),
		RecordPath:      bfeStr(mm, "record_path"),
		RecordDigest:    bfeStr(mm, "record_digest"),
		Unbound:         bfeInt(mm, "unbound"),
		Receipt:         bfeStr(mm, "receipt"),
		State:           bfeStr(mm, "state"),
		Precision:       bfeStr(m, "precision"),
		SourceAuthority: bfeStr(m, "source_authority"),
		Coverage:        bfeStr(m, "coverage"),
	}
	if sr, ok := m["source_ref"].(map[string]any); ok {
		r.Revision = bfeStr(sr, "revision")
	}
	var err error
	if r.OccurredAt, err = bfeTime(m, "occurred_at"); err != nil {
		return nil, err
	}
	if r.ReceivedAt, err = bfeTime(m, "received_at"); err != nil {
		return nil, err
	}
	if r.ReceivedAt.Before(r.OccurredAt) {
		return nil, errors.New("received_at: earlier than occurred_at")
	}
	if list, ok := mm["members"].([]any); ok {
		r.Members = []string{}
		for i, x := range list {
			s, _ := x.(string)
			if i > 0 && s <= r.Members[i-1] {
				return nil, fmt.Errorf("membership.members[%d]: members must be sorted and distinct", i)
			}
			r.Members = append(r.Members, s)
		}
	}
	switch r.Observation {
	case "members":
		if (r.Coverage == "unknown") != (r.Members == nil) {
			return nil, errors.New("membership: members are present exactly when coverage is known")
		}
		if (r.Unbound > 0) != (r.Coverage == "partial") {
			return nil, errors.New("membership: coverage is partial exactly when a contributor is unbound")
		}
	case "acceptance":
		d, _ := mm["decision"].(map[string]any)
		if r.Receipt == "" || d == nil || r.State == "" || r.Members == nil {
			return nil, errors.New("membership: an acceptance pointer needs receipt, decision, state and the receipt's members")
		}
		r.Decision = &domain.DecisionPointer{Repository: bfeStr(d, "repository"), Issue: bfeInt(d, "issue"), Comment: int64(bfeInt(d, "comment")), Digest: bfeStr(d, "digest")}
		if err := r.Decision.Validate(); err != nil {
			return nil, errors.New("membership.decision: not a valid decision pointer")
		}
	}
	if r.Canonical, r.Digest, err = recordDigest(m); err != nil {
		return nil, err
	}
	return r, nil
}

// buildMembership serializes one observation and reads it back through the
// shared record checks, so an in-memory record is never looser than a line.
func buildMembership(m map[string]any) (*MembershipRecord, error) {
	m["schema"] = eventSchemaMarker
	m["record"] = "membership"
	line, err := canonicalJSON(m)
	if err != nil {
		return nil, err
	}
	rec, err := ParseFlowRecord(line)
	if err != nil {
		return nil, err
	}
	return rec.Membership, nil
}

// milestoneCommit is the milestone directory of one stream at one first-parent
// commit. Files maps a record path to its bytes; a nil value is a file that
// could not be read.
type milestoneCommit struct {
	SHA   string
	When  time.Time
	Files map[string][]byte
}

// membershipSource is every explicit input to the membership replay.
type membershipSource struct {
	Stream   string
	Owner    workref.Context
	Registry workref.Registry // roots plus reviewed uuid bindings
	Repo     string           // <owner>/<name>, the fact-id namespace object
}

// membershipObservations replays a stream's milestone records commit by commit
// and emits one observation per changed record. A record that disappears, or
// can no longer be parsed, makes its last known milestone version unknown at
// that commit; nothing earlier is edited. refused counts records whose
// identity could not be read at all.
func membershipObservations(commits []milestoneCommit, in membershipSource, received time.Time) ([]*MembershipRecord, int, error) {
	var out []*MembershipRecord
	refused := 0
	lastDigest := map[string]string{} // record path -> bytes digest
	lastRef := map[string]string{}    // record path -> delivery ref
	owner := in.Owner
	for _, c := range commits {
		stamp := c.When.UTC().Format(time.RFC3339)
		emit := func(ref, recPath, recDigest string, members []string, unbound int, known bool) error {
			cov, subject := "unknown", "unknown"
			mem := map[string]any{"observation": "members", "record_path": recPath}
			if recDigest != "" {
				mem["record_digest"] = recDigest
			}
			if known {
				cov = "observed"
				if unbound > 0 {
					cov = "partial"
					mem["unbound"] = unbound
				}
				list := make([]any, len(members))
				for i, x := range members {
					list[i] = x
				}
				mem["members"] = list
				subject = sha256Tag([]byte(strings.Join(members, "\n")))
			}
			rec, err := buildMembership(map[string]any{
				"fact_id":          LegacyFactID("milestone-record", in.Repo+":"+ref, c.SHA, "membership_observed", subject),
				"delivery_ref":     ref,
				"membership":       mem,
				"occurred_at":      stamp,
				"received_at":      received.UTC().Format(time.RFC3339),
				"precision":        "commit",
				"source_authority": "git",
				"source_ref":       map[string]any{"kind": "milestone-record", "revision": c.SHA},
				"coverage":         cov,
			})
			if err != nil {
				return fmt.Errorf("commit %s %s: %w", c.SHA, recPath, err)
			}
			out = append(out, rec)
			return nil
		}
		paths := make([]string, 0, len(c.Files))
		for p := range c.Files {
			paths = append(paths, p)
		}
		sort.Strings(paths)
		for _, p := range paths {
			raw := c.Files[p]
			d := sha256Tag(raw)
			if raw != nil && lastDigest[p] == d {
				continue
			}
			lastDigest[p] = d
			plan := &MilestonePlan{Stream: in.Stream}
			var rec MilestoneRecord
			ok := false
			if raw != nil {
				rec, ok = parseMilestoneRecord(plan, MilestoneSource{Stream: in.Stream, Owner: &owner, Registry: in.Registry}, p, raw)
			}
			if !ok {
				if ref := lastRef[p]; ref != "" {
					if err := emit(ref, p, "", nil, 0, false); err != nil {
						return nil, refused, err
					}
				} else {
					refused++
				}
				continue
			}
			// A new contract version starts its own line of observations; the
			// old version's observations stay as they are and stay addressable.
			ref := rec.Ref()
			lastRef[p] = ref
			var members []string
			unbound := 0
			for _, ct := range rec.Contributes {
				if !uuidV4Re.MatchString(ct.LogicalKey) {
					unbound++
					continue
				}
				m := ct.LogicalKey
				if ct.Revision > 0 {
					m += "@" + strconv.FormatUint(ct.Revision, 10)
				}
				members = append(members, m)
			}
			sort.Strings(members)
			if err := emit(ref, p, d, members, unbound, true); err != nil {
				return nil, refused, err
			}
			requires := []string{}
			for _, q := range rec.RequiresMilestones {
				requires = append(requires, q.Identity.String()+"@"+strconv.FormatUint(q.Revision, 10))
			}
			out[len(out)-1].Prerequisites = requires
		}
		absent := make([]string, 0, len(lastRef))
		for p := range lastRef {
			absent = append(absent, p)
		}
		sort.Strings(absent) // emission order never depends on map order
		for _, p := range absent {
			ref := lastRef[p]
			if _, present := c.Files[p]; !present && lastDigest[p] != "absent" {
				lastDigest[p] = "absent"
				if err := emit(ref, p, "", nil, 0, false); err != nil {
					return nil, refused, err
				}
			}
		}
	}
	return out, refused, nil
}

// readMilestoneCommits is the host adapter: it walks the stream's milestone
// directory on the first-parent line (the protected default branch's own
// commits, at commit precision) and reads every record at each commit. It is
// a sibling of the README backfill and shares its commit walker.
func readMilestoneCommits(root, stream string) ([]milestoneCommit, error) {
	dir := path.Join("docs", "streams", stream, "milestones")
	commits, err := gitPathCommits(root, dir, true)
	if err != nil {
		return nil, err
	}
	var out []milestoneCommit
	for _, c := range commits {
		// The directory listing reuses the README backfill's recorded blob
		// read: git renders a tree path as a "tree <rev>:<path>" header line
		// followed by one entry per line. A directory absent at this commit
		// lists nothing, so every record reads as absent there.
		listing, _ := readmeAtCommit(root, c.SHA, dir+"/")
		mc := milestoneCommit{SHA: c.SHA, When: c.When, Files: map[string][]byte{}}
		for _, name := range strings.Split(strings.TrimSpace(listing), "\n") {
			if strings.HasPrefix(name, "tree ") {
				continue
			}
			base := path.Base(strings.TrimSpace(name))
			if !milestoneFileRe.MatchString(base) {
				continue
			}
			rel := path.Join(dir, base)
			if content, ok := readmeAtCommit(root, c.SHA, rel); ok {
				mc.Files[path.Join("milestones", base)] = []byte(content)
			} else {
				mc.Files[path.Join("milestones", base)] = nil
			}
		}
		out = append(out, mc)
	}
	return out, nil
}

// Acceptance pointers --------------------------------------------------------

// acceptanceRecords turns the /06 assessment history of one receipt into
// pointer observations. The receipt's own contributor set is carried so a
// reader can tell accepted scope from work added later; nothing here
// evaluates, re-derives or extends acceptance.
func acceptanceRecords(repo string, manifest domain.MilestoneManifest, a domain.MilestoneAssessment, decidedAt, received time.Time) ([]*MembershipRecord, error) {
	digest, err := manifest.Digest()
	if err != nil {
		return nil, err
	}
	var members []any
	var plain []string
	for _, c := range manifest.Contributors {
		m := c.UUID
		if c.Revision > 0 {
			m += "@" + strconv.FormatUint(c.Revision, 10)
		}
		plain = append(plain, m)
	}
	sort.Strings(plain)
	for _, m := range plain {
		members = append(members, m)
	}
	if members == nil {
		members = []any{}
	}
	ref := manifest.Milestone
	if res, err := workref.Parse(ref, workref.TypedMilestone); err == nil {
		ref = res.String() + "@" + strconv.FormatUint(res.Revision, 10)
	}
	var out []*MembershipRecord
	for _, h := range a.History {
		if h.Manifest != digest {
			return nil, errors.New("acceptance history names a different receipt; refused")
		}
		state := "accepted"
		switch {
		case h.Revoked:
			state = "revoked"
		case h.Superseded:
			state = "superseded"
		}
		subject := h.Manifest + "|" + h.Decision.Repository + "#" + strconv.Itoa(h.Decision.Issue) + "/" + strconv.FormatInt(h.Decision.Comment, 10) + "|" + state
		rec, err := buildMembership(map[string]any{
			"fact_id":      LegacyFactID("milestone-receipt", repo+":"+ref, h.Manifest, "acceptance_pointer", subject),
			"delivery_ref": ref,
			"membership": map[string]any{
				"observation": "acceptance",
				"members":     members,
				"receipt":     h.Manifest,
				"decision": map[string]any{
					"repository": h.Decision.Repository, "issue": h.Decision.Issue,
					"comment": int(h.Decision.Comment), "digest": h.Decision.Digest,
				},
				"state": state,
			},
			"occurred_at":      decidedAt.UTC().Format(time.RFC3339),
			"received_at":      received.UTC().Format(time.RFC3339),
			"precision":        "event",
			"source_authority": "forge",
			"source_ref":       map[string]any{"kind": "milestone-decision", "revision": h.Decision.Digest},
			"coverage":         "observed",
		})
		if err != nil {
			return nil, err
		}
		out = append(out, rec)
	}
	return out, nil
}

// membershipAt returns the latest membership observation of ref at or before
// at, or nil when none covers that instant.
func membershipAt(recs []*MembershipRecord, ref string, at time.Time) *MembershipRecord {
	var best *MembershipRecord
	for _, r := range recs {
		if r.DeliveryRef != ref || r.Observation != "members" || r.OccurredAt.After(at) { // membership-at-point
			continue
		}
		if best == nil || r.OccurredAt.After(best.OccurredAt) || (r.OccurredAt.Equal(best.OccurredAt) && membershipTieWins(r, best)) {
			best = r
		}
	}
	return best
}

// membershipTieWins orders two observations of one ref at the same instant
// independently of slice order. A rename inside one commit yields the new
// path's observation and the old path's absence together; the observation
// with known coverage wins, then the greater fact id.
func membershipTieWins(r, best *MembershipRecord) bool {
	if (r.Coverage == "unknown") != (best.Coverage == "unknown") {
		return best.Coverage == "unknown"
	}
	return r.FactID > best.FactID
}

// ScopeReading is one accepted receipt read against the membership in force at
// an instant. The receipt stays bound to its own contributor set; members that
// joined later are reported as added after acceptance (milestone-v1 §7 row 2).
type ScopeReading struct {
	DeliveryRef string
	Receipt     string
	State       string
	Accepted    []string // the receipt's members, unchanged
	AddedAfter  []string // nil when membership at the instant is unknown
	Removed     []string
	Coverage    string // observed | unknown
}

func memberKey(m string) string {
	k, _, _ := strings.Cut(m, "@")
	return k
}

// acceptedScope reads every acceptance pointer of ref decided at or before at.
func acceptedScope(recs []*MembershipRecord, ref string, at time.Time) []ScopeReading {
	var out []ScopeReading
	current := membershipAt(recs, ref, at)
	for _, r := range recs {
		if r.DeliveryRef != ref || r.Observation != "acceptance" || r.OccurredAt.After(at) {
			continue
		}
		accepted := append([]string(nil), r.Members...) // receipt-scope
		sr := ScopeReading{DeliveryRef: ref, Receipt: r.Receipt, State: r.State, Accepted: accepted, Coverage: "unknown"}
		if current != nil && current.Coverage != "unknown" {
			sr.Coverage = "observed"
			in := map[string]bool{}
			for _, m := range accepted {
				in[memberKey(m)] = true
			}
			now := map[string]bool{}
			sr.AddedAfter = []string{}
			for _, m := range current.Members {
				now[memberKey(m)] = true
				if !in[memberKey(m)] {
					sr.AddedAfter = append(sr.AddedAfter, m)
				}
			}
			for _, m := range accepted {
				if !now[memberKey(m)] {
					sr.Removed = append(sr.Removed, m)
				}
			}
		}
		out = append(out, sr)
	}
	return out
}

// Historical counts -----------------------------------------------------------

// CountLines are the six count lines of milestone-v1 §8, plus the blocked and
// withdrawn disclosures.
type CountLines struct {
	TotalWork            int `json:"total_work"`
	Remaining            int `json:"remaining"`
	NotStarted           int `json:"not_started"`
	BeingImplemented     int `json:"being_implemented"`
	AwaitingVerification int `json:"awaiting_verification"`
	AwaitingApproval     int `json:"awaiting_final_approval"`
	Blocked              int `json:"blocked"`
	Withdrawn            int `json:"withdrawn"`
}

// HistoryPoint is one observation point. Counts is nil when the point is
// unknown; Unknown says why. Incomplete marks a reading with members whose
// lifecycle could not be read.
type HistoryPoint struct {
	Kind             string    `json:"kind"` // day | period
	Label            string    `json:"label"`
	At               time.Time `json:"at"`
	Counts           *CountLines
	Unknown          []string `json:"unknown,omitempty"`
	Incomplete       bool     `json:"incomplete"`
	UnknownLifecycle int      `json:"unknown_lifecycle"`
	BlockedBriefs    []string `json:"blocked_briefs,omitempty"`
	Sources          []string `json:"sources"`
}

// HistoryCountInput is every explicit input to MilestoneHistoryCounts.
type HistoryCountInput struct {
	TZ         string // IANA name; required
	AsOf       time.Time
	Milestones []string // delivery refs
	// Expand also counts the prerequisite milestones each one required at the
	// point (the expanded plan of milestone-v1 §8), every brief once.
	Expand     bool
	Membership []*MembershipRecord
	History    []HistoryEntry
	Identities *briefIdentities
}

// MilestoneHistoryCounts returns seven daily end-of-day points and the three
// preceding seven-day period ends, each counting the membership in force at
// that point. A missing timezone is refused; there is no default.
func MilestoneHistoryCounts(in HistoryCountInput) ([]HistoryPoint, error) {
	if in.TZ == "" || in.TZ == "Local" {
		return nil, errors.New("historical counts need an explicit IANA timezone")
	}
	loc, err := time.LoadLocation(in.TZ)
	if err != nil {
		return nil, fmt.Errorf("timezone %q: %v", in.TZ, err)
	}
	if in.AsOf.IsZero() {
		return nil, errors.New("historical counts need an explicit as-of instant")
	}
	traj, _ := historyTrajectories(in.History, in.Identities)
	asOf := in.AsOf.In(loc)
	day := time.Date(asOf.Year(), asOf.Month(), asOf.Day(), 0, 0, 0, 0, loc)
	type spec struct {
		kind string
		d    time.Time
	}
	var specs []spec
	for _, back := range []int{21, 14, 7} {
		specs = append(specs, spec{"period", day.AddDate(0, 0, -back)})
	}
	for back := 6; back >= 0; back-- {
		specs = append(specs, spec{"day", day.AddDate(0, 0, -back)})
	}
	var out []HistoryPoint
	for _, s := range specs {
		end := s.d.AddDate(0, 0, 1).Add(-time.Nanosecond)
		if end.After(in.AsOf) {
			end = in.AsOf
		}
		p := HistoryPoint{Kind: s.kind, Label: s.d.Format("2006-01-02") + " " + in.TZ, At: end.UTC(), Sources: []string{}}
		p.Counts = pointCounts(&p, in, traj, end)
		out = append(out, p)
	}
	return out, nil
}

// planReading is the membership in force at one instant: of the named
// milestones, or of those and every prerequisite they had then.
type planReading struct {
	members []string // uuid[@revision], sorted and distinct
	records []*MembershipRecord
	unknown []string
	partial bool
}

// planAt reads the plan at an instant from the observations of that instant, so
// neither today's members nor today's prerequisites are projected backwards.
func planAt(recs []*MembershipRecord, refs []string, expand bool, at time.Time) planReading {
	var out planReading
	seen := map[string]bool{}
	queue := append([]string(nil), refs...)
	for len(queue) > 0 {
		ref := queue[0]
		queue = queue[1:]
		if seen[ref] {
			continue
		}
		seen[ref] = true
		m := membershipAt(recs, ref, at)
		if m == nil {
			out.unknown = append(out.unknown, ref+": no membership observation at or before this point")
			continue
		}
		if m.Coverage == "unknown" {
			out.unknown = append(out.unknown, ref+": membership unknown at "+m.Revision)
			continue
		}
		out.records = append(out.records, m)
		out.members = append(out.members, m.Members...)
		out.partial = out.partial || m.Coverage == "partial"
		if expand {
			if m.Prerequisites == nil {
				out.unknown = append(out.unknown, ref+": prerequisites were not read at "+m.Revision)
			}
			queue = append(queue, m.Prerequisites...) // expanded-plan
		}
	}
	sort.Strings(out.members)
	out.members = slices.Compact(out.members)
	return out
}

func pointCounts(p *HistoryPoint, in HistoryCountInput, traj map[string][]HistoryEntry, at time.Time) *CountLines {
	plan := planAt(in.Membership, in.Milestones, in.Expand, at)
	p.Unknown, p.Incomplete = plan.unknown, plan.partial
	for _, m := range plan.records {
		p.Sources = append(p.Sources, m.DeliveryRef+"@"+m.Revision)
	}
	members := map[string]bool{}
	for _, x := range plan.members {
		members[memberKey(x)] = true // counted once by uuid
	}
	if len(p.Unknown) > 0 {
		return nil // unknown-not-zero
	}
	c := &CountLines{}
	uuids := make([]string, 0, len(members))
	for u := range members {
		uuids = append(uuids, u)
	}
	sort.Strings(uuids)
	for _, u := range uuids {
		status := ""
		for _, e := range traj[u] {
			if ts, err := time.Parse(time.RFC3339, e.Ts); err == nil && !ts.After(at) {
				status = e.To
			}
		}
		switch status {
		case "withdrawn":
			c.Withdrawn++
			continue
		case "todo":
			c.NotStarted++
		case "in-progress":
			c.BeingImplemented++
		case "implemented":
			c.AwaitingVerification++
		case "verified":
			c.AwaitingApproval++
		case "blocked":
			c.Blocked++
			p.BlockedBriefs = append(p.BlockedBriefs, u)
		case "done":
		default:
			p.UnknownLifecycle++
			p.Incomplete = true
			continue
		}
		c.TotalWork++
		if status != "done" {
			c.Remaining++
		}
	}
	return c
}

// Export and import ------------------------------------------------------------

// MembershipCoverage reports what membership an export carries.
type MembershipCoverage struct {
	Records    int      `json:"records"`
	Observed   int      `json:"observed"`
	Partial    int      `json:"partial"`
	Unknown    int      `json:"unknown"`
	Acceptance int      `json:"acceptance"`
	Milestones []string `json:"milestones"`
}

// ExportManifestV2 is the manifest of an export that carries milestone data.
type ExportManifestV2 struct {
	Schema      string                  `json:"schema"`
	EventSchema string                  `json:"event_schema"`
	Required    readercaps.Requirements `json:"required"`
	Events      int                     `json:"events"`
	Digest      string                  `json:"digest"`
	Coverage    ExportCoverage          `json:"coverage"`
	Membership  MembershipCoverage      `json:"membership"`
}

// exportRequirements is what a reader must support to use a v2 export.
func exportRequirements() readercaps.Requirements {
	return readercaps.Requirements{Schema: readercaps.RequirementsSchema, Required: []readercaps.Operation{{
		Operation: exportReadOperation,
		Schemas:   []string{exportSchemaV2, eventSchemaMarker},
		Semantics: []string{membershipSemantics},
	}}}
}

// WriteExportV2 writes a v2 export when milestone data is selected. With none,
// it is WriteExport and the v1 bytes are unchanged.
func WriteExportV2(dir string, evs []*BriefEvent, members []*MembershipRecord, held, refused int) (any, error) {
	if len(members) == 0 {
		man, err := WriteExport(dir, evs, held, refused)
		if err != nil {
			return nil, err
		}
		return man, nil
	}
	inside, err := insideGitWorkTree(dir)
	if err != nil {
		return nil, err
	}
	if inside {
		return nil, errors.New("export refused: destination is inside a git work tree; exports never enter tracked files")
	}
	sorted := append([]*BriefEvent(nil), evs...)
	sortEvents(sorted)
	cov := ExportCoverage{ByAuthority: map[string]int{}, ByCoverage: map[string]int{}, Held: held, Refused: refused}
	var buf bytes.Buffer
	widen := func(t time.Time) {
		stamp := t.Format(time.RFC3339Nano)
		if cov.Earliest == "" || t.Before(bfeMustTime(cov.Earliest)) {
			cov.Earliest = stamp
		}
		if cov.Latest == "" || t.After(bfeMustTime(cov.Latest)) {
			cov.Latest = stamp
		}
	}
	for i, ev := range sorted {
		again, perr := ParseBriefEvent(ev.Canonical)
		if perr != nil {
			return nil, fmt.Errorf("export event %d: %w", i+1, perr)
		}
		buf.Write(again.Canonical)
		buf.WriteByte('\n')
		auth := again.SourceAuthority
		if auth == "" {
			auth = "unstated"
		}
		cov.ByAuthority[auth]++
		cov.ByCoverage[again.Coverage]++
		widen(again.OccurredAt)
	}
	ms := append([]*MembershipRecord(nil), members...)
	sort.SliceStable(ms, func(i, j int) bool {
		a, b := ms[i], ms[j]
		if a.DeliveryRef != b.DeliveryRef {
			return a.DeliveryRef < b.DeliveryRef
		}
		if !a.OccurredAt.Equal(b.OccurredAt) {
			return a.OccurredAt.Before(b.OccurredAt)
		}
		return a.FactID < b.FactID
	})
	mc := MembershipCoverage{Milestones: []string{}}
	seen := map[string]bool{}
	for i, r := range ms {
		again, perr := ParseFlowRecord(r.Canonical)
		if perr != nil || again.Membership == nil {
			return nil, fmt.Errorf("export membership record %d: refused", i+1)
		}
		buf.Write(again.Membership.Canonical)
		buf.WriteByte('\n')
		cov.ByAuthority[again.Membership.SourceAuthority]++
		cov.ByCoverage[again.Membership.Coverage]++
		widen(again.Membership.OccurredAt)
		mc.Records++
		if again.Membership.Observation == "acceptance" {
			mc.Acceptance++
		} else {
			switch again.Membership.Coverage {
			case "observed":
				mc.Observed++
			case "partial":
				mc.Partial++
			default:
				mc.Unknown++
			}
		}
		if !seen[again.Membership.DeliveryRef] {
			seen[again.Membership.DeliveryRef] = true
			mc.Milestones = append(mc.Milestones, again.Membership.DeliveryRef)
		}
	}
	man := &ExportManifestV2{
		Schema: exportSchemaV2, EventSchema: eventSchemaMarker, Required: exportRequirements(),
		Events: len(sorted) + len(ms), Digest: sha256Tag(buf.Bytes()), Coverage: cov, Membership: mc,
	}
	mb, err := json.MarshalIndent(man, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	if err := writeAtomic(filepath.Join(dir, exportEventsFile), buf.Bytes()); err != nil {
		return nil, err
	}
	if err := writeAtomic(filepath.Join(dir, exportManifest), append(mb, '\n')); err != nil {
		return nil, err
	}
	return man, nil
}

// MembershipStore holds membership observations by fact id under the §5.3
// rule: same digest corroborates or duplicates, a different digest is held.
type MembershipStore struct {
	facts map[string][]*MembershipRecord
	Held  []HeldConflict
}

func NewMembershipStore() *MembershipStore {
	return &MembershipStore{facts: map[string][]*MembershipRecord{}}
}

func (s *MembershipStore) Add(r *MembershipRecord) (string, error) {
	list, ok := s.facts[r.FactID]
	if !ok {
		s.facts[r.FactID] = []*MembershipRecord{r}
		return "added", nil
	}
	if list[0].Digest != r.Digest {
		s.Held = append(s.Held, HeldConflict{FactID: r.FactID, HeldDigest: list[0].Digest, NewDigest: r.Digest})
		return "", fmt.Errorf("fact %s: digest %s conflicts with held %s; held for inspection", r.FactID, r.Digest, list[0].Digest)
	}
	for _, o := range list {
		if bytes.Equal(o.Canonical, r.Canonical) {
			return "duplicate", nil
		}
	}
	s.facts[r.FactID] = append(list, r)
	return "corroborated", nil
}

// All returns the first observation of every stored fact, in fact-id order.
func (s *MembershipStore) All() []*MembershipRecord {
	ids := make([]string, 0, len(s.facts))
	for id := range s.facts {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	out := make([]*MembershipRecord, 0, len(ids))
	for _, id := range ids {
		out = append(out, s.facts[id]...)
	}
	return out
}

// ImportResult counts what one import did.
type ImportResult struct {
	Results map[string]int // added | corroborated | duplicate | held
}

// decodeManifestV2 decodes a v2 manifest strictly: one envelope, no unknown,
// duplicate or case-folded field, and the requirement object through the
// strict readercaps decoder. The declared requirements must be exactly the
// importer's own; an export cannot lower what its reader must support.
func decodeManifestV2(mb []byte) (*ExportManifestV2, error) {
	var man ExportManifestV2
	if err := milestoneDecode(mb, &man); err != nil || man.EventSchema != eventSchemaMarker {
		return nil, errors.New("manifest: unknown export or event schema version, or malformed manifest; refused")
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(mb, &fields); err != nil {
		return nil, errors.New("manifest: not valid JSON")
	}
	declared, err := readercaps.DecodeRequirements(fields["required"])
	if err != nil {
		return nil, fmt.Errorf("manifest: required semantics malformed; refused: %w", err)
	}
	if !reflect.DeepEqual(declared, exportRequirements()) {
		return nil, errors.New("manifest: declared requirements differ from what this export kind requires; refused")
	}
	return &man, nil
}

// ImportExport reads an export into the in-memory stores. The import is whole
// or nothing: every check runs before anything is added, and any failure
// refuses the whole import with the stores untouched. The checks are the
// manifest's strict decode, the reader's own advertised capability against
// the importer's own requirements for the export kind (never the manifest's
// claim about itself), digest and line count, each line's record checks, then
// the subject of every alias-carrying fact. It writes nothing anywhere.
func ImportExport(dir string, reader readercaps.Observation, ids *briefIdentities, facts *EventStore, members *MembershipStore) (*ImportResult, error) {
	mb, err := os.ReadFile(filepath.Join(dir, exportManifest))
	if err != nil {
		return nil, err
	}
	var head struct {
		Schema string `json:"schema"`
	}
	if err := json.Unmarshal(mb, &head); err != nil {
		return nil, errors.New("manifest: not valid JSON")
	}
	var lines [][]byte
	switch head.Schema {
	case exportSchemaMark:
		evs, _, err := ReadExport(dir)
		if err != nil {
			return nil, err
		}
		for _, ev := range evs {
			lines = append(lines, ev.Canonical)
		}
	case exportSchemaV2:
		man, err := decodeManifestV2(mb)
		if err != nil {
			return nil, err
		}
		if res := readercaps.Assess(exportRequirements(), reader); res.State != readercaps.Supported { // import-gate
			return nil, fmt.Errorf("import refused before any write: required semantics %s (%s)", res.State, res.Reason)
		}
		body, err := os.ReadFile(filepath.Join(dir, exportEventsFile))
		if err != nil {
			return nil, err
		}
		if got := sha256Tag(body); got != man.Digest {
			return nil, fmt.Errorf("export digest %s does not match manifest %s", got, man.Digest)
		}
		for _, line := range bytes.Split(body, []byte("\n")) {
			if len(bytes.TrimSpace(line)) > 0 {
				lines = append(lines, line)
			}
		}
		if len(lines) != man.Events {
			return nil, fmt.Errorf("export holds %d records, manifest says %d", len(lines), man.Events)
		}
	default:
		return nil, errors.New("manifest: unknown export or event schema version; refused")
	}
	// Stage: every line is checked before any store is touched.
	res := &ImportResult{Results: map[string]int{}}
	var staged []*FlowRecord
	for i, line := range lines {
		rec, err := ParseFlowRecord(line)
		if err != nil {
			return nil, fmt.Errorf("export line %d: %w", i+1, err)
		}
		if rec.Kind != "fact" && rec.Kind != "membership" {
			return nil, fmt.Errorf("export line %d: record kind not carried by a brief-flow export; refused", i+1)
		}
		if rec.Fact != nil && rec.Fact.Alias != "" {
			if ids == nil {
				return nil, fmt.Errorf("export line %d: no identity adapter to check the subject; import refused", i+1)
			}
			u, uerr := ids.UUID(rec.Fact.Alias, rec.Fact.OccurredAt)
			if uerr != nil {
				return nil, fmt.Errorf("export line %d: import refused: %w", i+1, uerr)
			}
			if u != rec.Fact.BriefUUID {
				return nil, fmt.Errorf("export line %d: alias names a different brief at that instant; subject mismatch, import refused", i+1)
			}
		}
		staged = append(staged, rec)
	}
	for _, rec := range staged { // import-commit
		var r string
		var aerr error
		if rec.Fact != nil {
			r, aerr = facts.Add(rec.Fact)
		} else {
			r, aerr = members.Add(rec.Membership)
		}
		if aerr != nil {
			r = "held"
		}
		res.Results[r]++
	}
	return res, nil
}

// briefBindingsFromTree is the host adapter for reviewed uuid bindings: every
// brief file under root whose frontmatter carries a uuid id is bound to its
// own path identity. It reads; it never assigns an id.
func briefBindingsFromTree(root string, owner workref.Context) []workref.Binding {
	paths, _ := filepath.Glob(filepath.Join(root, "docs", "streams", "*", "brief-*.md"))
	var out []workref.Binding
	for _, p := range paths {
		m := briefNameRe.FindStringSubmatch(filepath.Base(p))
		if m == nil {
			continue
		}
		bf, ok, err := parseBriefFile(p)
		if err != nil || !ok || !uuidV4Re.MatchString(bf.ID) {
			continue
		}
		out = append(out, workref.Binding{Identity: workref.Identity{Kind: workref.Brief, Cell: owner.Cell, Repo: owner.Repo, Stream: filepath.Base(filepath.Dir(p)), Number: m[1]}, Key: bf.ID})
	}
	return out
}
