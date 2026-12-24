package board

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Runtime resources: what a run created outside the repository, each a record held to its schema, to the registry of
// adapters, and to what its own receipts show.

const (
	resourceSchema = "runtime-resource-v1"
	adaptersSchema = "runtime-adapters-v1"
)

var (
	resourceClasses = []string{"database-branch", "snapshot", "eval-corpus", "object-prefix", "app-backend"}
	resourceVerbs   = []string{"create", "inspect", "snapshot", "restore", "claim", "release", "reconcile"}
	adapterVerbs    = []string{"create", "inspect", "release", "reconcile"} // what every adapter must do
	adapterIDRe     = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
	spanRe          = regexp.MustCompile(`^([1-9][0-9]{0,4})([smhd])$`)
	spanUnits       = map[string]time.Duration{"s": time.Second, "m": time.Minute, "h": time.Hour, "d": 24 * time.Hour}
)

// RuntimeResource is `statusgen runtime-resource --lint`.
func RuntimeResource(args []string, stdout, stderr io.Writer) int {
	flags := verbFlags("runtime-resource", stderr)
	lint := flags.Bool("lint", false, "validate runtime-resource-v1 records against the schema and the contract rules")
	registry := flags.String("adapters", "", "adapter registry file (runtime-adapters-v1); required")
	when := flags.String("as-of", "", "evaluate TTL expiry at this RFC3339 instant (default: now)")
	if flags.Parse(args) != nil {
		return 2
	}
	usage := ""
	asOf, err := time.Now().UTC(), error(nil)
	switch {
	case !*lint:
		usage = "no verb given (want --lint)"
	case *registry == "":
		usage = "--adapters is required — a record is checked against a registry, never against itself"
	case flags.NArg() == 0:
		usage = "no record file or directory given"
	case *when != "":
		if asOf, err = time.Parse(time.RFC3339, *when); err != nil {
			usage = fmt.Sprintf("--as-of %q is not RFC3339: %v", *when, err)
		}
	}
	if usage != "" {
		fmt.Fprintln(stderr, "statusgen runtime-resource: "+usage)
		return 2
	}
	contract, err := parseSchema(schemaFile(resourceSchema))
	if err != nil {
		fmt.Fprintf(stdout, "could-not-check: embedded schema is not valid JSON: %v\n", err)
		return 2
	}
	adapters, err := readAdapters(*registry)
	if err != nil {
		fmt.Fprintf(stdout, "could-not-check: %s: %v\n", *registry, err)
		return 2
	}
	count := map[string]int{}
	tell := func(state string, lines ...string) {
		count[state]++
		for _, l := range lines {
			fmt.Fprintf(stdout, "%s: %s\n", state, l)
		}
	}
	var files []string
	for _, arg := range flags.Args() {
		info, err := os.Stat(arg)
		if err == nil && !info.IsDir() {
			files = append(files, arg)
			continue
		}
		before := len(files)
		if err == nil {
			err = filepath.WalkDir(arg, func(p string, d fs.DirEntry, err error) error {
				if err == nil && !d.IsDir() && in(strings.ToLower(filepath.Ext(p)), ".yaml", ".yml") {
					files = append(files, p)
				}
				return err
			})
		}
		if err != nil {
			tell(conformUnread, fmt.Sprintf("%s: %v", arg, err))
		} else if len(files) == before {
			tell(conformUnread, arg+": no *.yaml or *.yml record under the directory")
		}
	}
	slices.Sort(files)
	for _, path := range files {
		state, why := lintResource(path, contract, adapters, asOf)
		tell(state, why...)
	}
	fmt.Fprintf(stdout, "runtime-resource: %d checked-clean, %d checked-failed, %d could-not-check (%d file(s) scanned, as of %s)\n",
		count[conformClean], count[conformFailed], count[conformUnread], len(files), asOf.Format(time.RFC3339))
	switch {
	case count[conformFailed] > 0:
		return 1
	case count[conformUnread] > 0:
		return 2
	}
	return 0
}

// oneDocument decodes a file that may hold a single YAML document only.
func oneDocument(raw []byte) (any, error) {
	dec := yaml.NewDecoder(strings.NewReader(string(raw)))
	var doc, next any
	if err := dec.Decode(&doc); errors.Is(err, io.EOF) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	switch err := dec.Decode(&next); {
	case errors.Is(err, io.EOF):
		return doc, nil
	case err != nil:
		return nil, err
	}
	return nil, errors.New("more than one YAML document — one file holds one record, so nothing after the first rides along unchecked")
}

type adapter struct {
	classes, verbs []string
	most           time.Duration // 0 is no ceiling
}

func readAdapters(path string) (map[string]adapter, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	doc, err := oneDocument(raw)
	if err != nil {
		return nil, err
	}
	data, ok := doc.(map[string]any)
	switch {
	case doc == nil:
		return nil, errors.New("empty adapter registry")
	case !ok:
		return nil, errors.New("adapter registry is not a mapping")
	}
	if err := onlyKeys("adapter registry", data, "schema", "adapters"); err != nil {
		return nil, err
	}
	if marker := loose(data).text("schema"); marker != adaptersSchema {
		return nil, fmt.Errorf("`schema:` is %q, not %q", marker, adaptersSchema)
	}
	list, _ := data["adapters"].([]any)
	if len(list) == 0 {
		return nil, errors.New("adapter registry lists no adapters")
	}
	adapters := map[string]adapter{}
	for i, item := range list {
		where := fmt.Sprintf("adapters[%d]", i)
		m, ok := item.(map[string]any)
		if !ok {
			return nil, errors.New(where + ": not a mapping")
		}
		if err := onlyKeys(where, m, "id", "classes", "verbs", "max-ttl"); err != nil {
			return nil, err
		}
		id := loose(m).text("id")
		if !adapterIDRe.MatchString(id) {
			return nil, fmt.Errorf("%s: id %q does not match %s", where, id, adapterIDRe)
		}
		if _, dup := adapters[id]; dup {
			return nil, fmt.Errorf("%s: id %q is registered twice", where, id)
		}
		if adapters[id], err = readAdapter(m); err != nil {
			return nil, fmt.Errorf("adapter %q: %w", id, err)
		}
	}
	return adapters, nil
}

func readAdapter(m loose) (a adapter, err error) {
	a = adapter{classes: m.texts("classes"), verbs: m.texts("verbs")}
	for _, c := range a.classes {
		if !in(c, resourceClasses...) {
			return a, fmt.Errorf("unknown class %q", c)
		}
	}
	if len(a.classes) == 0 {
		return a, errors.New("lists no classes")
	}
	for _, v := range a.verbs {
		if !in(v, resourceVerbs...) {
			return a, fmt.Errorf("unknown verb %q", v)
		}
	}
	for _, v := range adapterVerbs {
		if !in(v, a.verbs...) {
			return a, fmt.Errorf("does not implement required verb %q", v)
		}
	}
	ceiling := m.span("max-ttl")
	if ceiling.set && !ceiling.ok {
		return a, fmt.Errorf("max-ttl %q is not a duration of 1-5 digits and one unit s/m/h/d, like 4h — a ceiling the validator cannot read is never treated as no ceiling", ceiling.raw)
	}
	a.most = ceiling.d
	return a, nil
}

func onlyKeys(where string, m map[string]any, allowed ...string) error {
	var unknown []string
	for k := range m {
		if !in(k, allowed...) {
			unknown = append(unknown, strconv.Quote(k))
		}
	}
	if len(unknown) == 0 {
		return nil
	}
	slices.Sort(unknown)
	return fmt.Errorf("%s: unknown key(s) %s (allowed: %s) — a misspelt key would read exactly like one left out on purpose",
		where, strings.Join(unknown, ", "), strings.Join(allowed, ", "))
}

func lintResource(path string, contract schema, adapters map[string]adapter, asOf time.Time) (state string, why []string) {
	raw, err := os.ReadFile(path)
	var doc any
	if err == nil {
		doc, err = oneDocument(raw)
	}
	data, ok := timesAsText(doc).(map[string]any)
	switch marker := loose(data).text("schema"); {
	case err != nil:
		return conformUnread, []string{fmt.Sprintf("%s: %v", path, err)}
	case doc == nil:
		return conformUnread, []string{path + ": empty document"}
	case !ok:
		return conformUnread, []string{path + ": the document is not a mapping"}
	case marker != resourceSchema:
		return conformUnread, []string{fmt.Sprintf("%s: `schema:` is %q, not %q — a record must declare its own schema to be validated against one", path, marker, resourceSchema)}
	}
	r := readResource(data)
	r.path, r.asOf = path, asOf
	for _, f := range contract.faults(data, "") {
		r.add("schema-violation", "%s", f)
	}
	r.times()
	r.adapterRules(adapters)
	r.effectRules()
	r.replay()
	r.ownership()
	r.rotationRules()
	r.stateRules()
	if len(r.out) == 0 {
		return conformClean, nil
	}
	slices.Sort(r.out)
	return conformFailed, r.out
}

// timesAsText writes the times YAML recognised as text again.
func timesAsText(v any) any {
	switch v := v.(type) {
	case time.Time:
		return v.UTC().Format(time.RFC3339Nano)
	case map[string]any:
		for k, e := range v {
			v[k] = timesAsText(e)
		}
	case []any:
		for i, e := range v {
			v[i] = timesAsText(e)
		}
	}
	return v
}

// instant and span are a time and a duration as written: set when the key is there, ok when it could be read.
type instant struct {
	raw     string
	set, ok bool
	at      time.Time
}

type span struct {
	raw     string
	set, ok bool
	d       time.Duration
}

func (t instant) String() string { return t.at.Format(time.RFC3339) }

func (l loose) instant(key string) (t instant) {
	if t.set = l.has(key); t.set {
		t.raw = fmt.Sprint(l[key])
		at, err := time.Parse(time.RFC3339, l.text(key))
		t.at, t.ok = at, err == nil
	}
	return t
}

func (l loose) span(key string) (s span) {
	if s.set = l.has(key); s.set {
		s.raw = fmt.Sprint(l[key])
		if m := spanRe.FindStringSubmatch(l.text(key)); m != nil {
			n, _ := strconv.Atoi(m[1])
			s.d, s.ok = time.Duration(n)*spanUnits[m[2]], true
		}
	}
	return s
}

// effect is one thing asked of the adapter. seen and state are its receipt's.
type effect struct {
	at                                       int
	id, verb, outcome, by, reconciles, state string
	asked, seen                              instant
	receipt                                  bool
	life                                     int // which life of the resource it falls in
}

func (e *effect) done() bool { return e.outcome == "succeeded" && e.receipt }

type rotation struct {
	after, action string
	at            instant
}

type resource struct {
	class, adapter, state string
	ttl, credential       span
	owned                 bool
	owner                 string
	claimed, retain       instant
	rotations             []rotation
	effects               []*effect
	byID                  map[string]*effect
	path                  string
	asOf                  time.Time
	out                   []string

	// what the receipts show, set by replay
	seen, present         bool      // ever, and by the last receipt
	since                 time.Time // the start of the present life
	claims                []string  // who claimed it in this life
	lives                 int
	released, wasReleased bool // last seen gone after a release; ever
	createFailed          bool
}

func readResource(data loose) *resource {
	r := &resource{class: data.text("class"), state: data.text("state"), adapter: data.at("adapter").text("id"), ttl: data.span("ttl"), byID: map[string]*effect{}}
	keys, owner := data.at("credentials"), data.at("ownership")
	r.credential = keys.at("agent-credential").span("lifetime")
	for _, m := range keys.all("rotations") {
		r.rotations = append(r.rotations, rotation{m.text("after"), m.text("action"), m.instant("at")})
	}
	_, r.owned = data["ownership"].(map[string]any)
	r.owner, r.claimed, r.retain = owner.text("principal"), owner.instant("claimed-at"), owner.instant("retain-until")
	for i, m := range data.all("effects") {
		e := &effect{at: i, id: m.text("id"), verb: m.text("verb"), outcome: m.text("outcome"), by: m.text("principal"), reconciles: m.text("reconciles"), asked: m.instant("requested-at")}
		var receipt loose
		receipt, e.receipt = m["receipt"].(map[string]any)
		e.state, e.seen = receipt.text("observed-state"), receipt.instant("observed-at")
		r.effects = append(r.effects, e)
	}
	return r
}

func (r *resource) add(rule, format string, a ...any) {
	r.out = append(r.out, fmt.Sprintf("%s [runtime-resource-%s]: ", r.path, rule)+fmt.Sprintf(format, a...))
}

func (r *resource) times() {
	const bad, order = "schema-violation", "state-unsupported"
	for _, f := range []struct {
		name string
		span
	}{{"ttl", r.ttl}, {"credentials.agent-credential.lifetime", r.credential}} {
		if f.set && !f.ok {
			r.add(bad, "%s %q is not a duration the rules can evaluate (1-5 digits and one unit, s/m/h/d) — a bound that cannot be read is a violation, never a bound that holds", f.name, f.raw)
		}
	}
	if r.retain.set && !r.retain.ok {
		r.add(bad, "ownership.retain-until %q is not a real RFC3339 instant — a retention that cannot be read is a violation, never one that holds", r.retain.raw)
	}
	if r.claimed.set && !r.claimed.ok {
		r.add(bad, "ownership.claimed-at %q is not a real RFC3339 instant", r.claimed.raw)
	}
	for _, t := range r.rotations {
		if t.at.set && !t.at.ok {
			r.add(bad, "rotation after effect %q: at %q is not a real RFC3339 instant", t.after, t.at.raw)
		}
	}
	asked, seen := &effect{}, &effect{} // the last one asked for, and the one with the latest receipt
	for _, e := range r.effects {
		if e.asked.set && !e.asked.ok {
			r.add(bad, "effect %q: requested-at %q is not a real RFC3339 instant", e.id, e.asked.raw)
		}
		if e.asked.ok {
			if asked.asked.ok && e.asked.at.Before(asked.asked.at) {
				r.add(order, "effect %q: requested at %s, before the effect listed ahead of it (%q, %s) — effects are listed in the order they were issued", e.id, e.asked, asked.id, asked.asked)
			}
			asked = e
		}
		if e.seen.set && !e.seen.ok {
			r.add(bad, "effect %q: receipt observed-at %q is not a real RFC3339 instant — a receipt time that cannot be read cannot anchor a ttl", e.id, e.seen.raw)
		}
		if !e.seen.ok {
			continue
		}
		if e.seen.at.After(r.asOf) {
			r.add(order, "effect %q: receipt is dated %s, after the as-of instant %s — a receipt cannot observe the future", e.id, e.seen, r.asOf.Format(time.RFC3339))
		}
		if e.asked.ok && e.seen.at.Before(e.asked.at) {
			r.add(order, "effect %q: receipt is dated %s, before the effect was requested at %s", e.id, e.seen, e.asked)
		}
		if seen.seen.ok && e.seen.at.Before(seen.seen.at) {
			r.add(order, "effect %q: receipt is dated %s, before the receipt of %q listed ahead of it (%s) — receipts are read in list order, so one dated out of that order leaves the latest observation ambiguous", e.id, e.seen, seen.id, seen.seen)
		}
		if !seen.seen.ok || e.seen.at.After(seen.seen.at) {
			seen = e
		}
	}
}

func (r *resource) adapterRules(adapters map[string]adapter) {
	const rule = "unknown-adapter"
	if a, ok := adapters[r.adapter]; !ok {
		r.add(rule, "adapter %q is not in the adapter registry — an adapter is trusted because it is registered, never on a record's own say-so", r.adapter)
	} else {
		if r.class != "" && !in(r.class, a.classes...) {
			r.add(rule, "adapter %q is not registered for class %q", r.adapter, r.class)
		}
		for _, e := range r.effects {
			if e.verb != "" && !in(e.verb, a.verbs...) {
				r.add(rule, "effect %q: adapter %q does not implement verb %q", e.id, r.adapter, e.verb)
			}
		}
		if a.most > 0 && r.ttl.d > a.most {
			r.add("ttl-exceeds-bound", "ttl %s exceeds adapter %q's max-ttl %s — an ephemeral resource is requested within the adapter's bound; retaining it longer is a claim", r.ttl.d, r.adapter, a.most)
		}
	}
	if r.ttl.ok && r.credential.d > r.ttl.d {
		r.add("credential-outlives-ttl", "agent credential lifetime %s exceeds the resource ttl %s", r.credential.d, r.ttl.d)
	}
}

// earlier is the effect a reconcile names, when it comes before it.
func (r *resource) earlier(e *effect) *effect {
	if t := r.byID[e.reconciles]; t != nil && t.at < e.at {
		return t
	}
	return nil
}

// effectRules wants a receipt for what succeeded, and nothing done while the outcome of an effect is unknown.
func (r *resource) effectRules() {
	const rule = "unreconciled-effect"
	for _, e := range r.effects {
		if e.id != "" && r.byID[e.id] != nil {
			r.add("schema-violation", "effect id %q appears more than once — effect ids are stable and unique within a record", e.id)
		} else if e.id != "" {
			r.byID[e.id] = e
		}
	}
	var open *effect
	for _, e := range r.effects {
		if e.outcome == "succeeded" && !e.receipt {
			r.add("receipt-missing", "effect %q (%q) is recorded succeeded with no receipt — an acknowledged effect carries the adapter's typed receipt", e.id, e.verb)
		}
		resolves := false
		if e.verb == "reconcile" {
			if e.reconciles == "" {
				r.add(rule, "reconcile effect %q names no effect it reconciles", e.id)
			} else if r.earlier(e) == nil {
				r.add(rule, "reconcile effect %q reconciles %q, which is not an earlier effect in this record", e.id, e.reconciles)
			} else {
				resolves = e.done()
			}
		}
		switch {
		case open == nil:
			// An unnamed effect cannot be reconciled, and was never waited for.
			if e.outcome == "unknown" && e.verb != "reconcile" && e.id != "" {
				open = e
			}
		case e.verb != "reconcile" || e.reconciles != open.id:
			r.add(rule, "effect %q (%q) was issued while effect %q (%q) had outcome unknown — the unknown effect must be reconciled against a receipt before the run does anything else", e.id, e.verb, open.id, open.verb)
		case resolves:
			open = nil
		}
	}
	if open != nil {
		r.add(rule, "effect %q (%q) has outcome unknown and no later reconcile with a receipt resolves it — success must not be inferred from the absence of a failure", open.id, open.verb)
	}
}

// observe takes in one receipt. A resource seen present again starts a new life only when something could have made it.
func (r *resource) observe(state string, at time.Time, remakes bool, by string) {
	if state == "absent" {
		r.present = false
	}
	if state != "present" {
		return
	}
	if !r.present && (!r.seen || r.released || remakes && (len(r.claims) == 0 || in(by, r.claims...))) {
		r.since, r.claims = at, nil
		r.lives++
	}
	r.present, r.seen, r.released, r.createFailed = true, true, false, false
}

// replay reads the receipts in order.
func (r *resource) replay() {
	settled := map[*effect]bool{}
	for _, e := range r.effects {
		see := func(by *effect, remakes bool) { r.observe(e.state, e.seen.at, remakes, by.by) }
		known := e.outcome != "unknown" && e.receipt
		switch e.verb {
		case "reconcile":
			of := r.earlier(e)
			if of == nil || !e.done() {
				break
			}
			see(of, in(of.verb, "create", "restore") && of.outcome == "unknown" && !settled[of])
			settled[of] = true
			if e.state == "absent" && of.verb == "create" {
				r.createFailed = true
			}
			if e.state == "absent" && of.verb == "release" {
				r.released, r.wasReleased = true, true
			}
		case "release": // its receipt says the request was taken, not that the resource is gone
		case "create":
			if e.outcome == "failed" && !r.present {
				r.createFailed = true
			}
			if known {
				see(e, true)
			}
		case "claim":
			if e.done() {
				if see(e, false); r.present {
					r.claims = append(r.claims, e.by)
				}
			}
		default:
			if known {
				see(e, e.verb == "restore")
			}
		}
		e.life = r.lives
	}
}

// goneAfter is whether a later reconcile saw the resource gone after this release.
func (r *resource) goneAfter(release *effect) bool {
	return slices.ContainsFunc(r.effects[release.at+1:], func(e *effect) bool {
		return e.verb == "reconcile" && e.reconciles == release.id && e.done() && e.state == "absent"
	})
}

func mayOwn(principal string) bool {
	kind, name, _ := strings.Cut(principal, ":")
	return in(kind, "human", "org") && strings.TrimSpace(name) != ""
}

func (r *resource) ownership() {
	const rule = "claim-without-principal"
	who := func(principal string) string {
		if principal == "" {
			return "no principal"
		}
		return strconv.Quote(principal)
	}
	var owners []string
	life, held := 0, false
	for _, e := range r.effects {
		if e.life != life {
			life, owners, held = e.life, nil, false
		}
		switch {
		case e.verb == "claim":
			if !mayOwn(e.by) {
				r.add(rule, "claim effect %q is authorized by %s — only a human or organization principal may claim a resource (retain it, promote it, or pay for it past its TTL); an agent may only request one", e.id, who(e.by))
			} else if e.done() {
				owners = append(owners, e.by)
			}
			held = held || e.done()
		case e.verb == "release" && held && !mayOwn(e.by) && e.by != "control-plane":
			r.add(rule, "release effect %q ends a claimed resource but is authorized by %s — once a human or organization principal owns a resource, only such a principal or the control plane may release it", e.id, who(e.by))
		}
	}
	if r.state == "claimed" && !r.owned {
		r.add(rule, "state is claimed but no ownership block names the principal holding the resource")
	}
	if r.owned && !in(r.owner, owners...) {
		r.add(rule, "ownership names %q but no succeeded claim effect by that principal in the resource's current lifetime backs it", r.owner)
	}
}

// rotationRules wants the agent's credential changed once a person claims the resource, and revoked once it is released.
func (r *resource) rotationRules() {
	const rule = "credential-not-rotated"
	rotated := func(e *effect, action string) bool {
		return slices.ContainsFunc(r.rotations, func(t rotation) bool { return t.after == e.id && in(action, "", t.action) })
	}
	for _, e := range r.effects {
		worked := e.outcome == "succeeded"
		if e.verb == "claim" && worked && !rotated(e, "") {
			r.add(rule, "claim effect %q is not followed by a recorded rotation or revocation of the agent credential", e.id)
		}
		if e.verb != "release" {
			continue
		}
		gone := r.goneAfter(e)
		if worked && !gone {
			r.add("unreconciled-release", "release effect %q succeeded but no later reconcile observed the resource absent — a release is complete when a reconcile receipt shows the resource gone, not when the adapter acknowledges the request", e.id)
		}
		if (worked || gone) && !rotated(e, "revoked") {
			r.add(rule, "release effect %q is not followed by a recorded revocation of the agent credential", e.id)
		}
	}
}

// stateRules holds the state the record gives itself to the one its receipts show.
func (r *resource) stateRules() {
	claimed, ends := len(r.claims) > 0, r.since.Add(r.ttl.d)
	outlived := r.seen && r.ttl.ok && r.asOf.After(ends)
	overheld := claimed && r.retain.ok && r.asOf.After(r.retain.at)
	bad := func(format string, a ...any) { r.add("state-unsupported", "state is "+r.state+" but "+format, a...) }
	const present = "a receipt shows the resource present"
	switch r.state {
	case "requested":
		if r.seen {
			bad(present)
		} else if r.createFailed {
			bad("a create failed or was reconciled absent — that record is failed")
		}
	case "provisioned":
		if r.released {
			bad("a release was reconciled to absent")
		} else if !r.seen {
			bad("no create receipt (or reconcile receipt) observed the resource present")
		} else if !r.present {
			bad("the latest authoritative receipt observed the resource absent")
		}
		if claimed {
			bad("a succeeded claim makes the resource claimed")
		}
	case "claimed":
		if r.released {
			bad("a release was reconciled to absent")
		} else if !r.seen || !claimed {
			bad("the receipts show no established resource with a succeeded claim")
		} else if !r.present {
			bad("the latest authoritative receipt observed the resource absent")
		}
		if overheld {
			r.add("expired", "claimed retention ended at %s, before %s — the owning principal extends the claim, or the resource is released", r.retain, r.asOf.Format(time.RFC3339))
		}
	case "expired":
		if !r.seen {
			bad("no receipt shows the resource was ever present")
		} else if r.released {
			bad("a release was already reconciled to absent — that record is released")
		} else if claimed && !overheld || !claimed && !outlived {
			bad("neither the ttl nor a claimed retention has elapsed at %s", r.asOf.Format(time.RFC3339))
		}
	case "released":
		if r.wasReleased && !r.released {
			bad("a receipt after the reconciled release observed the resource present again — the latest authoritative observation wins")
		} else if !r.released {
			r.add("unreconciled-release", "state is released but no release effect was reconciled to absent")
		}
	case "failed":
		if r.seen {
			bad(present)
		} else if !r.createFailed {
			bad("no create effect failed or was reconciled absent")
		}
	}
	if in(r.state, "requested", "provisioned") && outlived && !claimed && r.present {
		r.add("expired", "resource outlived its ttl (%s from %s, ended %s) unclaimed at %s — release it, or a human or organization principal claims it to retain it",
			r.ttl.d, r.since.Format(time.RFC3339), ends.Format(time.RFC3339), r.asOf.Format(time.RFC3339))
	}
}
