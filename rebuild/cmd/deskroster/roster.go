package main

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/claim"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/scan"
)

type WorkEntry struct {
	Repo string `json:"repo"`
	PR   int    `json:"pr"`
	What string `json:"what"`
}

// Beacon is this tool's part of a session's beacon. Its name and WorkEntry's show in messages.
type Beacon struct {
	Session  string          `json:"session"`
	Role     string          `json:"role,omitempty"`
	Updated  string          `json:"updated"`
	OpenWork []WorkEntry     `json:"open_work,omitempty"`
	Acks     json.RawMessage `json:"acks,omitempty"`
	Resource json.RawMessage `json:"resource,omitempty"`
}

var ownFields = []string{"session", "role", "updated", "open_work"}

func decodeBeacon(session string, fields kit.Beacon) (*Beacon, error) {
	data, err := json.Marshal(fields)
	if err != nil {
		return nil, err
	}
	var b Beacon
	if err := json.Unmarshal(data, &b); err != nil {
		return nil, fmt.Errorf("malformed beacon: %w", err)
	}
	b.Session = session
	return &b, nil
}

func loadBeacon(session string) (*Beacon, error) {
	fields, err := kit.ReadBeacon(session)
	if err != nil {
		return nil, err
	}
	return decodeBeacon(session, fields)
}

// mutateBeacon writes what update changes, and removes a beacon that then says nothing.
func mutateBeacon(session string, update func(*Beacon) bool) (deleted bool, err error) {
	_, err = kit.MutateBeacon(session, func(fields kit.Beacon) (kit.BeaconAction, error) {
		b, err := decodeBeacon(session, fields)
		if err != nil || !update(b) {
			return kit.BeaconKeep, err
		}
		others := slices.ContainsFunc(kit.SortedKeys(fields), func(k string) bool { return !slices.Contains(ownFields, k) })
		if len(b.OpenWork) == 0 && b.Role == "" && !others {
			deleted = true
			return kit.BeaconDelete, nil
		}
		b.Updated = time.Now().UTC().Format(time.RFC3339)
		data, err := json.Marshal(b)
		var own kit.Beacon
		if err == nil {
			err = json.Unmarshal(data, &own)
		}
		if err != nil {
			return kit.BeaconKeep, err
		}
		for _, k := range ownFields {
			if v, ok := own[k]; ok {
				fields[k] = v
			} else {
				delete(fields, k)
			}
		}
		return kit.BeaconWrite, nil
	})
	return deleted, err
}

// VitalField is one measurement: a number, a text or, where none could be taken, the text could-not-check.
// Its name shows in an error.
type VitalField struct{ v any }

func (f *VitalField) MarshalJSON() ([]byte, error) { return json.Marshal(f.v) }

// vital reads a flag's value; wrong says what the value should have been.
func vital(name, raw, wrong string, parse func(string) (any, error)) (*VitalField, error) {
	switch raw {
	case "":
		return nil, nil
	case "unknown":
		return &VitalField{"could-not-check"}, nil
	}
	v, err := parse(raw)
	if err != nil {
		return nil, kit.Refusedf("refused: --%s must be %s or the sentinel \"unknown\" (got %q)", name, wrong, raw)
	}
	return &VitalField{v}, nil
}

func set(args []string) error {
	fs := flagSet("set", os.Stderr)
	repo := fs.String("repo", "", "Short repo name (e.g. tracker)")
	pr := fs.Int("pr", 0, "PR number")
	what := fs.String("what", "", "Description of the work")
	role := fs.String("role", "", "Optional role label for this session")
	sess := fs.String("session", "", "Session name; wins over $DESK_SESSION and $CLAUDE_SESSION_ID")
	size := fs.Int("width", 0, "With --role: set that LOOP's agent-pool width (see `deskroster width --role`)")
	tokens := fs.String("tokens", "", "Cumulative tokens this session has consumed, or \"unknown\" (could-not-check); omit to leave unset")
	used := fs.String("context-pct", "", "Percent of the context window in use (0-100), or \"unknown\"; omit to leave unset")
	age := fs.String("session-age-seconds", "", "Wall seconds since this session booted, or \"unknown\"; omit to leave unset")
	subagents := fs.String("subagents", "", "Count of subagents this session has launched, or \"unknown\"; omit to leave unset")
	model := fs.String("model", "", "The model id this session runs, or \"unknown\"; omit to leave unset")
	if err := fs.Parse(args); err != nil {
		return kit.Refused("set: " + err.Error())
	}
	anyWork := *repo != "" || *pr != 0 || *what != ""
	work := *repo != "" && *pr != 0 && *what != ""
	vitals := *tokens != "" || *used != "" || *age != "" || *subagents != "" || *model != ""
	if *size != 0 {
		switch {
		case *role == "":
			return kit.Refused("set --width requires --role naming the loop whose pool to size " +
				"(e.g. --role review-desk --width 8); a width with no loop is a number with no pool")
		case anyWork:
			return kit.Refused("set --width is a pool-size directive for a loop, not a work entry: " +
				"pass it with --role alone, and register work in a separate `deskroster set --repo … --pr … --what …`")
		case vitals:
			return kit.Refused("set --width is a pool-size directive for a loop, not a vitals self-report: " +
				"pass it with --role alone, and report vitals in a separate `deskroster set --tokens … [...]`")
		}
		by, err := session(*sess)
		if err != nil {
			return err
		}
		return setWidth(*role, *size, by)
	}
	if !work && (anyWork || *role == "" && !vitals) {
		return kit.Refused("set requires either (--repo, --pr, --what) for a work entry, --role alone for a " +
			"standing session, or a vitals flag (--tokens/--context-pct/--session-age-seconds/--subagents/--model) " +
			"to report resource vitals")
	}
	name, err := session(*sess)
	if err != nil {
		return err
	}
	if !kit.ValidSessionSegment(name) {
		return kit.Refusedf("refused: session name %q does not resolve to a single path segment (no \"/\", no \"..\", "+
			"non-empty) — refusing to join it into the beacon path", name)
	}
	if *role != "" || work {
		_, err := mutateBeacon(name, func(b *Beacon) bool {
			b.Role = cmp.Or(*role, b.Role)
			if !work {
				return true
			}
			at := slices.IndexFunc(b.OpenWork, func(w WorkEntry) bool { return w.Repo == *repo && w.PR == *pr })
			if at < 0 {
				b.OpenWork = append(b.OpenWork, WorkEntry{*repo, *pr, *what})
			} else {
				b.OpenWork[at].What = *what
			}
			return true
		})
		if err != nil {
			return kit.Unverifiable("cannot update beacon", err)
		}
	}
	if vitals {
		integer := func(s string) (any, error) { return strconv.ParseInt(s, 10, 64) }
		var v struct {
			Tokens    *VitalField `json:"tokens"`
			Used      *VitalField `json:"context_pct_used"`
			Age       *VitalField `json:"session_age_seconds"`
			Subagents *VitalField `json:"subagents_spawned"`
			Model     *VitalField `json:"model"`
		}
		if v.Tokens, err = vital("tokens", *tokens, "an integer", integer); err != nil {
			return err
		}
		if v.Used, err = vital("context-pct", *used, "a number", func(s string) (any, error) { return strconv.ParseFloat(s, 64) }); err != nil {
			return err
		}
		if v.Age, err = vital("session-age-seconds", *age, "an integer", integer); err != nil {
			return err
		}
		if v.Subagents, err = vital("subagents", *subagents, "an integer", integer); err != nil {
			return err
		}
		v.Model, _ = vital("model", *model, "", func(s string) (any, error) { return s, nil })
		if _, err := kit.MutateBeacon(name, func(b kit.Beacon) (kit.BeaconAction, error) {
			raw, err := json.Marshal(v)
			if err != nil {
				return kit.BeaconKeep, kit.Unverifiable("cannot encode the resource vitals block",
					errors.New(strings.ReplaceAll(err.Error(), "*main.VitalField", "*deskkit.VitalField")))
			}
			b["resource"] = raw
			if b["session"] == nil {
				b["session"], _ = json.Marshal(name)
			}
			return kit.BeaconWrite, nil
		}); err != nil {
			return err
		}
	}
	switch {
	case work:
		fmt.Printf("deskroster: %s registered PR #%d (%s) as %q\n", name, *pr, *repo, *what)
	case *role != "":
		fmt.Printf("deskroster: %s set role %q\n", name, *role)
	default:
		fmt.Printf("deskroster: %s reported resource vitals\n", name)
		return nil
	}
	if vitals {
		fmt.Printf("deskroster: %s also reported resource vitals\n", name)
	}
	return nil
}

func drop(args []string) error {
	fs := flagSet("drop", os.Stderr)
	repo := fs.String("repo", "", "Short repo name (e.g. tracker)")
	pr := fs.Int("pr", 0, "PR number")
	sess := fs.String("session", "", "Session name; wins over $DESK_SESSION and $CLAUDE_SESSION_ID")
	if err := fs.Parse(args); err != nil {
		return kit.Refused("drop: " + err.Error())
	}
	if *repo == "" || *pr == 0 {
		return kit.Refused("drop requires --repo and --pr")
	}
	name, err := session(*sess)
	if err != nil {
		return err
	}
	found := false
	deleted, err := mutateBeacon(name, func(b *Beacon) bool {
		had := len(b.OpenWork)
		b.OpenWork = slices.DeleteFunc(b.OpenWork, func(w WorkEntry) bool { return w.Repo == *repo && w.PR == *pr })
		found = len(b.OpenWork) < had
		return found
	})
	switch {
	case err != nil:
		return kit.Unverifiable("cannot update beacon", err)
	case !found:
		fmt.Printf("deskroster: %s has no entry for PR #%d (%s) — nothing to drop\n", name, *pr, *repo)
	case deleted:
		fmt.Printf("deskroster: dropped PR #%d (%s) from %s (beacon removed — no remaining work)\n", *pr, *repo, name)
	default:
		fmt.Printf("deskroster: dropped PR #%d (%s) from %s\n", *pr, *repo, name)
	}
	return nil
}

// change is a pull request as this tool shows it.
type change struct {
	number       int
	title, state string // state is READY, draft, MERGED or what the forge says
}

func shownState(state string, draft bool) string {
	if state != "OPEN" {
		return state
	}
	if draft {
		return "draft"
	}
	return "READY"
}

// viewChange gives the state of a pull request, or "?" when it cannot be read.
func viewChange(repo string, number int) string {
	f, on, err := openForge(repo)
	if err != nil {
		return "?"
	}
	p, err := f.GetPullRequest(on, number)
	if err != nil || p == nil {
		return "?"
	}
	if p.Merged || p.MergedAt != "" {
		return "MERGED"
	}
	return shownState(strings.ToUpper(p.State), p.Draft)
}

// openChanges may give both changes and the reason why they are not all.
func openChanges(repo string) (out []change, open map[int]bool, err error) {
	f, on, err := openForge(repo)
	if err != nil {
		return nil, nil, err
	}
	list, err := f.ListOpenChanges(on)
	if err != nil {
		return nil, nil, err
	}
	if list == nil {
		return nil, nil, errors.New("no result")
	}
	open = map[int]bool{}
	for _, c := range list.Changes {
		out = append(out, change{c.Number, c.Title, shownState("OPEN", c.Draft)})
		open[c.Number] = c.State == "OPEN"
	}
	if list.TruncatedAtCap {
		err = fmt.Errorf("open changes may be truncated at the cap of %d", list.Cap)
	}
	return out, open, err
}

// reposNamed are the allowed repositories a beacon's short name could mean.
func reposNamed(name string) (out []string) {
	if strings.Contains(name, "/") {
		return []string{name}
	}
	for _, full := range kit.AllowedRepos() {
		if _, short, ok := strings.Cut(full, "/"); ok && short == name {
			out = append(out, full)
		}
	}
	return out
}

func oneLine(s string) string {
	return strings.Join(strings.Fields(scan.EscapeUntrusted([]byte(kit.StripControl(s)))), " ")
}

// table prints one of the listing's tables. rule is the dashes under the last heading.
func table(last, rule string, stateWidth int, rows [][4]string) {
	row := func(r [4]string) { fmt.Printf("%-12s %-6s %-*s %s\n", r[0], r[1], stateWidth, r[2], r[3]) }
	row([4]string{"SESSION", "PR", "STATE", last})
	row([4]string{"-------", "----", "------", rule})
	for _, r := range rows {
		row(r)
	}
}

func list() error {
	if err := kit.BoardScopeError(); err != nil {
		return err
	}
	state, err := kit.StateDir()
	if err != nil {
		return kit.Unverifiable("cannot resolve roster dir", fmt.Errorf("cannot resolve state dir: %w", err))
	}
	var beacons []*Beacon
	var gaps []error
	entries, err := os.ReadDir(filepath.Join(state, "roster"))
	for _, e := range entries {
		name, ok := strings.CutSuffix(e.Name(), ".json")
		if err != nil || !ok {
			continue
		}
		if b, err := loadBeacon(name); err != nil {
			gaps = append(gaps, fmt.Errorf("cannot read beacon %s: %w", e.Name(), err))
		} else {
			beacons = append(beacons, b)
		}
	}
	if err != nil && !os.IsNotExist(err) {
		gaps = append(gaps, fmt.Errorf("cannot read roster directory: %w", err))
	}
	claims, err := claim.Dir{Path: filepath.Join(state, "claims")}.List()
	var partial *claim.ListError
	if errors.As(err, &partial) {
		gaps = append(gaps, fmt.Errorf("claims listing incomplete: %w", err))
	} else if err != nil {
		return kit.Unverifiable("cannot load claims", err)
	}

	type item struct {
		repo string
		pr   int
	}
	listed, stateOf := map[string][]change{}, map[item]string{}
	for _, repo := range kit.AllowedRepos() {
		changes, open, err := openChanges(repo)
		if err != nil {
			gaps = append(gaps, fmt.Errorf("open changes for %s: %s", repo, oneLine(kit.Scrub(err.Error()))))
		}
		listed[repo] = changes
		for _, c := range changes {
			if open[c.number] {
				stateOf[item{repo, c.number}] = c.state
			}
		}
	}

	type row struct {
		session string
		WorkEntry
		state string
	}
	var rows []row
	covered := map[item]bool{}
	for _, b := range beacons {
		var closed, kept []WorkEntry
		for _, w := range b.OpenWork {
			state, repos := "?", reposNamed(w.Repo)
			if len(repos) == 1 {
				if state = stateOf[item{repos[0], w.PR}]; state == "" {
					state = viewChange(repos[0], w.PR)
				}
			}
			rows = append(rows, row{b.Session, w, state})
			if state == "MERGED" || state == "CLOSED" {
				closed = append(closed, w)
				continue
			}
			kept = append(kept, w)
			for _, repo := range repos {
				covered[item{repo, w.PR}] = true
			}
		}
		if len(closed) == 0 {
			continue
		}
		b.OpenWork = kept
		if _, err := mutateBeacon(b.Session, func(b *Beacon) bool {
			had := len(b.OpenWork)
			b.OpenWork = slices.DeleteFunc(b.OpenWork, func(w WorkEntry) bool { return slices.Contains(closed, w) })
			return len(b.OpenWork) < had
		}); err != nil {
			gaps = append(gaps, fmt.Errorf("cannot auto-prune beacon %s: %w", b.Session, err))
		}
	}

	switch {
	case len(rows) == 0 && len(gaps) > 0:
		fmt.Println("(registered work could-not-check; roster snapshot incomplete)")
	case len(rows) == 0:
		fmt.Println("(no registered work)")
	default:
		slices.SortFunc(rows, func(a, b row) int {
			return cmp.Or(cmp.Compare(a.session, b.session), cmp.Compare(a.Repo, b.Repo), cmp.Compare(a.PR, b.PR))
		})
		var cells [][4]string
		for _, r := range rows {
			cells = append(cells, [4]string{r.session, "#" + strconv.Itoa(r.PR), r.state, r.What})
		}
		table("WHAT", "----", 8, cells)
	}

	var standing, claimed, unclaimed [][4]string
	for _, b := range beacons {
		if b.Role != "" && len(b.OpenWork) == 0 {
			standing = append(standing, [4]string{b.Session, "-", "active", b.Role})
		}
	}
	slices.SortFunc(standing, func(a, b [4]string) int { return cmp.Compare(a[0], b[0]) })
	if len(standing) > 0 {
		if len(rows) > 0 {
			fmt.Println()
		}
		fmt.Println("--- standing sessions ---")
		table("ROLE", "----", 8, standing)
	}
	slices.SortFunc(claims, func(a, b claim.Claim) int { return cmp.Or(cmp.Compare(a.Owner, b.Owner), cmp.Compare(a.Item, b.Item)) })
	for _, c := range claims {
		claimed = append(claimed, [4]string{c.Owner, "-", "claimed", c.Item})
	}
	if len(claimed) > 0 {
		fmt.Println("\n--- dispatch claims ---")
		table("BRIEF", "-----", 9, claimed)
	}
	owner, heading := "(none)", "--- unclaimed (no session registered) ---"
	if len(gaps) > 0 {
		owner, heading = "(unknown)", "--- ownership unverified (roster snapshot incomplete) ---"
	}
	var free []change
	for _, repo := range kit.AllowedRepos() {
		for _, c := range listed[repo] {
			if !covered[item{repo, c.number}] {
				free = append(free, c)
			}
		}
	}
	slices.SortFunc(free, func(a, b change) int { return cmp.Compare(a.number, b.number) })
	for _, c := range free {
		unclaimed = append(unclaimed, [4]string{owner, "#" + strconv.Itoa(c.number), c.state, oneLine(c.title)})
	}
	if len(unclaimed) > 0 {
		fmt.Println("\n" + heading)
		table("TITLE (repo)", "------------", 8, unclaimed)
	}
	if len(gaps) > 0 {
		return kit.Unverifiable("roster snapshot incomplete or pruning could-not-check", errors.Join(gaps...))
	}
	return nil
}

func mine(args []string) error {
	fs := flagSet("mine", os.Stderr)
	sess := fs.String("session", "", "Session name; wins over $DESK_SESSION and $CLAUDE_SESSION_ID")
	if err := fs.Parse(args); err != nil {
		return kit.Refused("mine: " + err.Error())
	}
	name, err := session(*sess)
	if err != nil {
		return err
	}
	b, err := loadBeacon(name)
	if err != nil {
		return kit.Unverifiable("cannot load beacon", err)
	}
	if len(b.OpenWork) == 0 {
		fmt.Printf("session %s: no registered work\n", name)
		if b.Role != "" {
			fmt.Printf("  role: %s\n", b.Role)
		}
		return nil
	}
	role := ""
	if b.Role != "" {
		role = " (" + b.Role + ")"
	}
	fmt.Printf("session %s%s — %d item(s), updated %s\n\n", name, role, len(b.OpenWork), b.Updated)
	fmt.Printf("%-6s %-8s %s\n%-6s %-8s %s\n", "PR", "STATE", "WHAT", "----", "------", "----")
	for _, w := range b.OpenWork {
		state := "?"
		if repos := reposNamed(w.Repo); len(repos) == 1 {
			state = viewChange(repos[0], w.PR)
		}
		fmt.Printf("#%-5d %-8s %s (%s)\n", w.PR, state, w.What, w.Repo)
	}
	return nil
}
