package main

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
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

	"github.com/go-git/go-git/v5/plumbing"
	"github.com/medici-finance/assay/gitcore"
)

const (
	// Use the same repository directory for file edits, the checker and
	// expected Go test output. The runner does not link the tested package.
	controlModuleDir   = "forgeread"
	controlDir         = controlModuleDir + "/refresh"
	controlPackage     = controlDir + "/"
	refreshModule      = "github.com/medici-finance/assay/" + controlDir
	controlCoordinator = controlPackage + "coordinator.go"
	controlGate        = controlPackage + "gate.go"
)

type controlInput struct{ Path, Blob string }

// The original tests and checker are immutable inputs, even for pairs that
// change only coordinator.go. Never take a patch or selector from a manifest.
func controlInputs() []controlInput {
	return []controlInput{
		{controlCoordinator, "2c466d643ba960910aa07a7b0699d54425ac24b8"},
		{controlPackage + "coordinator_test.go", "d57d3e4c36fbb596644e48abce4d28cae5e50cd1"},
		{controlGate, "e4c764bd25fa50c07e0c28a492c0958774bec139"},
		{controlPackage + "types.go", "46991d5af25b457b60447727020c15cf2834fe0b"},
		{controlPackage + "boundary_test.go", "4529355f039bf6e3ad46e82de19e4c909100db85"},
		{"tools/forge-import-check/check_env_imports.go", "3ad52fce2c6e62bd7a9ef640054ca427f90a67fb"},
		{"tools/forge-import-check/check_env_imports_test.go", "d9404a1ee940b6c7b57b058323d0b3506c5b30f1"},
	}
}

type controlEdit struct {
	Line     int // one-based in the original blob; zero creates an absent file
	Old, New string
}

type controlPair struct {
	Row                                int
	Variant, Path, Before, After, Tree string
	Edits                              []controlEdit
}

type controlManifest struct {
	Format, Delivery, Clean string
	Inputs                  []controlInput
	Pairs                   []controlPair
}

type controlPlan struct {
	manifest controlManifest
	sources  []string // in memory only, one derived file per variant
}

// Exact bytes, including order and cardinality. Decoding caller JSON would
// permit ignored keys, duplicate fields and alternate spellings.
func (p controlPlan) matches(raw []byte) bool {
	if len(p.manifest.Pairs) != 18 || len(p.sources) != 18 {
		return false
	}
	expected, err := json.Marshal(p.manifest)
	return err == nil && bytes.Equal(raw, expected)
}

// Unlike a board witness, a control copy has no bookkeeping exemptions.
// Bind every relative path, full Git mode and blob, sorted by path.
func controlTree(entries []gitcore.TreeEntry) (string, error) {
	sorted := slices.Clone(entries)
	slices.SortFunc(sorted, func(a, b gitcore.TreeEntry) int { return strings.Compare(a.Path, b.Path) })
	h := sha256.New()
	for i, e := range sorted {
		if !fs.ValidPath(e.Path) || e.Path == "." || strings.ContainsAny(e.Path, "\x00\\") || (i > 0 && sorted[i-1].Path == e.Path) || (e.Mode != "100644" && e.Mode != "100755") || !plumbing.IsHash(e.Hash) {
			return "", fmt.Errorf("invalid control tree entry %q", e.Path)
		}
		_, _ = fmt.Fprintf(h, "%s\x00%s\x00%s\x00", e.Path, e.Mode, e.Hash)
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

func (p controlPlan) matchesSide(i int, fault bool, tree []gitcore.TreeEntry) bool {
	if i < 0 || i >= len(p.manifest.Pairs) {
		return false
	}
	want := p.manifest.Clean
	if fault {
		want = p.manifest.Pairs[i].Tree
	}
	got, err := controlTree(tree)
	return err == nil && got == want
}

// controlDelivery is the sole production builder. Authority to execute the
// plan and evidence of detection are separate from these source identities.
func controlDelivery(root string) (controlPlan, error) {
	if _, err := coordinatorHistory(root); err != nil {
		return controlPlan{}, err
	}
	return controlPlanAt(root, adoptDelivery, controlsInputs)
}

func controlBlob(s string) string {
	return plumbing.ComputeHash(plumbing.BlobObject, []byte(s)).String()
}

func controlPlanAt(root, rev string, inputs []controlInput) (controlPlan, error) {
	r := ordinaryGitCore(root)
	if r.err != nil || r.native != "" || r.prefix != "" || len(inputs) != 7 {
		return controlPlan{}, fmt.Errorf("incomplete control inputs")
	}
	tree, err := r.repo.TreeEntries(rev, true, false)
	if err != nil {
		return controlPlan{}, err
	}
	clean, err := controlTree(tree)
	if err != nil {
		return controlPlan{}, err
	}
	index := make(map[string]int, len(tree))
	for i, e := range tree {
		index[e.Path] = i
	}
	sources := make(map[string]string)
	expected := controlInputs()
	for i, in := range inputs {
		pos, ok := index[in.Path]
		if in.Path != expected[i].Path || !ok || tree[pos].Mode != "100644" || tree[pos].Hash != in.Blob {
			return controlPlan{}, fmt.Errorf("control preimage mismatch at %q", in.Path)
		}
		src, large, err := r.repo.FileAtBounded(rev, in.Path, 1<<20)
		if err != nil || large || controlBlob(src) != in.Blob {
			return controlPlan{}, fmt.Errorf("unavailable control input %q", in.Path)
		}
		sources[in.Path] = src
	}
	m := controlManifest{Format: "coordinator-controls-v2", Delivery: rev, Clean: clean, Inputs: slices.Clone(inputs), Pairs: controlVariants()}
	p := controlPlan{manifest: m}
	seen := map[string]bool{clean: true}
	for i := range p.manifest.Pairs {
		pair := &p.manifest.Pairs[i]
		pos, exists := index[pair.Path]
		src, err := pair.derive(sources[pair.Path], exists)
		if err != nil {
			return controlPlan{}, fmt.Errorf("%s: %w", pair.Variant, err)
		}
		pair.After = controlBlob(src)
		next := slices.Clone(tree)
		if exists {
			pair.Before = tree[pos].Hash
			next[pos].Hash = pair.After
		} else {
			next = append(next, gitcore.TreeEntry{Path: pair.Path, Mode: "100644", Hash: pair.After})
		}
		pair.Tree, err = controlTree(next)
		if err != nil || seen[pair.Tree] {
			return controlPlan{}, fmt.Errorf("invalid or repeated variant %s", pair.Variant)
		}
		seen[pair.Tree] = true
		p.sources = append(p.sources, src)
	}
	return p, nil
}

// Edits are in ascending coordinates on D. Rebuild each result in one pass
// so no generated replacement can become input to a subsequent edit.
func (p controlPair) derive(src string, exists bool) (string, error) {
	if !exists && len(p.Edits) == 1 && p.Edits[0].Line == 0 && p.Edits[0].Old == "" {
		return p.Edits[0].New, nil
	}
	lines := strings.SplitAfter(src, "\n")
	next := 0
	var out strings.Builder
	for _, e := range p.Edits {
		start := e.Line - 1
		end := start + 1 + strings.Count(strings.TrimSuffix(e.Old, "\n"), "\n")
		if !exists || start < next || end > len(lines) || e.Old == "" {
			return "", fmt.Errorf("invalid line %d", e.Line)
		}
		chunk := strings.Join(lines[start:end], "")
		if strings.Count(chunk, e.Old) != 1 {
			return "", fmt.Errorf("unexpected preimage at %d", e.Line)
		}
		out.WriteString(strings.Join(lines[next:start], ""))
		out.WriteString(strings.Replace(chunk, e.Old, e.New, 1))
		next = end
	}
	out.WriteString(strings.Join(lines[next:], ""))
	return out.String(), nil
}

func controlVariants() []controlPair {
	edit := func(row int, name, path string, edits ...controlEdit) controlPair {
		return controlPair{Row: row, Variant: name, Path: path, Edits: edits}
	}
	addImport := func(row int, name, file, literal string) controlPair {
		return edit(row, name, controlPackage+file, controlEdit{0, "", "package refresh\n\nimport _ " + literal + "\n"})
	}
	const scan = "_, _ = c.source.Scan(ctx, a, q.Scope, plan)"
	return []controlPair{
		edit(1, "publish", controlCoordinator, controlEdit{282, "complete.Update = &update", "_ = update"}),
		edit(2, "coalesce", controlCoordinator,
			controlEdit{3, "import (", "import (\n\t\"sync\""},
			controlEdit{12, "type Coordinator struct {", "type Coordinator struct {\n\tcontrolJoin sync.Once"},
			controlEdit{119, "if ticket.Joined {", "if ticket.Joined {\n\t\tc.controlJoin.Do(func() { " + scan + " })"}),
		edit(3, "partial", controlCoordinator, controlEdit{257, "\tqualifiedPopulation :=", "\tif scanErr == nil && scan.Failure == \"\" && !scan.NotModified { scan.Complete = true }\n\tqualifiedPopulation :="}),
		edit(4, "epoch", controlCoordinator, controlEdit{79, "ConfigEpoch: caller.ConfigEpoch, ", ""}),
		edit(5, "allowance", controlCoordinator, controlEdit{80, "CallerID: caller.ID,", "CallerID: caller.AdmissionID,"}),
		edit(6, "lifetime", controlCoordinator, controlEdit{123, "context.WithTimeout(c.lifetime,", "context.WithTimeout(ctx,"}),
		edit(7, "fallback", controlCoordinator, controlEdit{81, "if err != nil {", "if err != nil {\n\t\tif errors.Is(err, ErrHeld) { " + scan + " }"}),
		addImport(8, "dependency", "control_dependency.go", "\"database/sql\""),
		edit(9, "race", controlCoordinator,
			controlEdit{3, "import (", "import (\n\t\"runtime\"\n\t\"sync\""},
			controlEdit{12, "type Coordinator struct {", "var controlRace sync.Once\n\ntype Coordinator struct {"},
			controlEdit{40, "}\n", "}\n" + controlRaceBody}),
		edit(11, "hit", controlCoordinator, controlEdit{65, "return c.release(ctx, a, q, caller, r, State{}, nil)", "return present(r, q, State{}), nil"}),
		edit(11, "caller", controlCoordinator, controlEdit{311, "\tif err := c.authority.Authorize(ctx, caller, q.Scope); err != nil {\n\t\treturn held(q, mirror.Permission), errors.Join(cause, err)\n\t}\n", ""}),
		edit(11, "completion", controlGate, controlEdit{72, "\tif err := c.Authority.Authorize(ctx, c.Caller, q.Scope); err != nil {\n\t\treturn held(q, mirror.Permission), err\n\t}\n", ""}),
		edit(11, "deadline", controlGate, controlEdit{78, "\tif err := ctx.Err(); err != nil {\n\t\treturn held(q, mirror.Transport), err\n\t}\n", ""}),
		edit(11, "leave", controlCoordinator, controlEdit{110, "\t\tresult, err = c.release(ctx, a, q, caller, result.Result, State{Reason: result.Reason, RetryAt: result.RetryAt}, err)\n", ""}),
		addImport(12, "raw-os", "control_import.go", "`os`"),
		addImport(12, "raw-syscall", "control_import.go", "`syscall`"),
		addImport(12, "hex-os", "control_import.go", "\"\\x6f\\x73\""),
		addImport(12, "octal-syscall", "control_import.go", "\"\\163\\171\\163\\143\\141\\154\\154\""),
	}
}

// Source text only. No race is executed by the planner.
const controlRaceBody = `	controlRace.Do(func() {
		var x int
		start, aDone, bDone := make(chan struct{}), make(chan struct{}), make(chan struct{})
		go func() {
			<-start
			x = 1
			close(aDone)
		}()
		go func() {
			<-start
			x = 2
			close(bDone)
		}()
		close(start)
		<-aDone
		<-bDone
		runtime.KeepAlive(x)
	})
`

func controlTest(row int) string {
	return map[int]string{1: "TestRefreshJoinedFlow", 2: "TestRefreshSharedGate", 3: "TestRefreshFailureBackoff", 4: "TestRefreshScopeEpochs", 5: "TestRefreshFairBudgets", 6: "TestRefreshWaiterCancel", 7: "TestRefreshGateFence", 8: "TestRefreshBoundary", 11: "TestRefreshReleaseAuthority"}[row]
}

type controlSite struct {
	line    int
	message string
	facts   []string
}

// The assertion inventory is closed, including failures related to the
// single fault. An enclosing Go test failure by itself is never a signal.
func controlSites(variant string) map[string]controlSite {
	m := map[string]controlSite{}
	add := func(names string, line int, msg string, facts ...string) {
		for _, n := range strings.Split(names, " ") {
			m[n] = controlSite{line, msg, facts}
		}
	}
	exposed := func(names string) {
		add(names, 1456, "post-read revocation released rows:", "Records:[", "Fulfilled:true")
	}
	aged := func(names string) {
		add(names, 1111, "authorization I/O aged cache after freshness evaluation:", "Fulfilled:true")
	}
	leave := func(names string) {
		add(names, 957, "gate cleanup changed release authority/deadline but rows escaped:", "Records:[", "Fulfilled:true")
	}
	switch variant {
	case "publish":
		add("true false", 421, "joined result:", "Fulfilled:false")
		add("completion-clock", 1788, "completion-clock facts rejected:")
	case "coalesce":
		add("", 465, "two coordinators walked 3 times")
		add("read-commit/joined-requery", 638, "joined read/commit race retried source")
	case "partial":
		add("true", 1140, "failure became fulfilment:", "Fulfilled:true", "<nil>")
	case "epoch":
		add("config", 1499, "cached failure crossed actual config key:", "calls=1", "Fulfilled:false")
	case "allowance":
		add("window-budget", 1645, "caller quota denied eligible B:", "refresh: caller quota unavailable")
		add("", 1238, "A denied B reserved progress:", "refresh: caller quota unavailable")
	case "lifetime":
		add("", 1291, "one waiter's context cancelled the shared fill")
	case "fallback":
		add("missing", 1308, "gate outage used local source fallback")
	case "dependency":
		add("", 36, "forbidden coordinator dependency: database/sql")
	case "hit":
		exposed("fresh-caller fresh-admission fresh-epoch")
		add("hit-observer/admission", 1078, "observer revoked admission but rows escaped:", "Fulfilled:true")
		add("hit-observer/freshness", 1081, "observer aged snapshot but result remained fulfilled:", "Fulfilled:true")
		aged("authority-age/caller authority-age/admission")
	case "caller":
		exposed("joined fresh-caller fresh-epoch")
		leave("after-leave/caller after-leave/epoch")
		aged("authority-age/caller")
	case "completion":
		exposed("completion")
	case "deadline":
		for mode, cause := range map[string]string{"cancel": "context canceled", "deadline": "context deadline exceeded"} {
			add("completion-deadline/"+mode, 1411, "completion released rows after final read canceled/expired:", "context="+cause+" err=", "fulfilled=true", "rows=")
		}
	case "leave":
		leave("after-leave/admission after-leave/caller after-leave/epoch after-leave/deadline")
		add("after-leave/freshness", 954, "Leave I/O aged snapshot but result remained fulfilled:", "Fulfilled:true")
	}
	return m
}

func (s controlSite) matches(line string) bool {
	file := "coordinator_test.go"
	if s.line == 36 {
		file = "boundary_test.go"
	}
	body, ok := strings.CutPrefix(strings.TrimSpace(line), fmt.Sprintf("%s:%d: ", file, s.line))
	if !ok || !strings.HasPrefix(body, s.message) {
		return false
	}
	if len(s.facts) == 0 && !strings.HasSuffix(s.message, ":") {
		return body == s.message
	}
	for _, fact := range s.facts {
		if !strings.Contains(body, fact) {
			return false
		}
	}
	switch s.line {
	case 1456, 957, 1078:
		return strings.Contains(body, "Records:[") && !strings.Contains(body, "Records:[]")
	case 1411:
		n, err := strconv.Atoi(body[strings.LastIndex(body, "rows=")+5:])
		return err == nil && n > 0
	case 1499:
		return strings.HasSuffix(body, " calls=1")
	case 1140:
		return strings.HasSuffix(body, " <nil>")
	}
	return true
}

type controlEvent struct{ Action, Package, Test, Output string }

func controlEvents(pair controlPair, raw string, fault bool) error {
	fail := func(why string) error { return fmt.Errorf("%s: %s", pair.Variant, why) }
	if !strings.HasSuffix(raw, "\n") {
		return fail("truncated events")
	}
	test := controlTest(pair.Row)
	sites := controlSites(pair.Variant)
	if !fault {
		sites = nil
	}
	failed := map[string]bool{}
	expected := map[string]controlSite{}
	for suffix, site := range sites {
		name := test
		if suffix != "" {
			name += "/" + suffix
		}
		expected[name] = site
		for name != "" {
			failed[name] = true
			i := strings.LastIndexByte(name, '/')
			if i < 0 {
				break
			}
			name = name[:i]
		}
	}
	seen := map[string]string{}
	var output strings.Builder
	started, done := false, false
	raceFault := pair.Row == 9 && fault
	raceFail := ""
	for line := range strings.SplitSeq(strings.TrimSuffix(raw, "\n"), "\n") {
		var e controlEvent
		if done || json.Unmarshal([]byte(line), &e) != nil || e.Package != refreshModule || (!started && e.Action != "start") {
			return fail("unexpected Go event")
		}
		if test != "" && e.Test != "" && e.Test != test && !strings.HasPrefix(e.Test, test+"/") {
			return fail("wrong test")
		}
		switch e.Action {
		case "start":
			if started || e.Test != "" {
				return fail("replayed package")
			}
			started = true
		case "run":
			if parent, _, ok := strings.Cut(e.Test, "/"); ok && seen[parent] != "run" {
				return fail("missing test parent")
			}
			if e.Test == "" || seen[e.Test] != "" {
				return fail("replayed test")
			}
			seen[e.Test] = "run"
		case "output":
			if e.Test != "" && seen[e.Test] != "run" {
				return fail("output outside test")
			}
			if strings.Contains(e.Output, "--- FAIL:") && !raceFault && !failed[e.Test] {
				return fail("extra failure diagnostic")
			}
			output.WriteString(e.Output)
			s := strings.TrimSpace(e.Output)
			if strings.Contains(s, ".go:") && !raceFault {
				site, ok := expected[e.Test]
				if !ok || !site.matches(s) {
					return fail("unrelated assertion")
				}
				delete(expected, e.Test)
			}
		case "pass", "fail":
			if e.Test == "" {
				if (e.Action == "fail") != fault {
					return fail("package verdict")
				}
				done = true
				continue
			}
			if seen[e.Test] != "run" {
				return fail("missing test start")
			}
			if raceFault && e.Action == "fail" {
				if raceFail != "" && !strings.HasPrefix(raceFail, e.Test+"/") {
					return fail("unrelated race failure")
				}
				if raceFail == "" {
					raceFail = e.Test
				}
			} else if (e.Action == "fail") != failed[e.Test] {
				return fail("unexpected test outcome")
			}
			seen[e.Test] = e.Action
		default:
			return fail("unsupported, skipped or failed build event")
		}
	}
	if !done || len(expected) != 0 {
		return fail("incomplete assertion set")
	}
	for name, state := range seen {
		if state == "run" || failed[name] && state != "fail" {
			return fail("unfinished test")
		}
	}
	for name := range failed {
		if seen[name] != "fail" {
			return fail("missing failed test")
		}
	}
	required := []string{test}
	if pair.Row == 9 {
		required = nil
		for _, suffix := range strings.Fields("Boundary JoinedFlow SharedGate MixedDemandBackoff ReleaseAfterLeave FailureBackoff ScopeEpochs FairBudgets WaiterCancel GateFence ReleaseAuthority OwnerDeadline AdmissionDenial Observations ReadDeadline") {
			required = append(required, "TestRefresh"+suffix)
		}
	}
	for _, name := range required {
		if seen[name] == "" {
			return fail("missing " + name)
		}
	}
	for _, suffix := range strings.Fields(map[int]string{1: "false true completion-clock", 2: "read-commit/joined-requery", 3: "true false", 4: "config access policy-class policy-epoch admission source", 5: "window-budget", 7: "missing takeover", 11: "completion-deadline/cancel completion-deadline/deadline after-leave/admission after-leave/caller after-leave/epoch after-leave/deadline after-leave/freshness joined completion fresh-caller fresh-admission fresh-epoch hit-observer/admission hit-observer/freshness authority-age/caller authority-age/admission"}[pair.Row]) {
		if seen[test+"/"+suffix] == "" {
			return fail("missing subtest " + suffix)
		}
	}
	text := output.String()
	for _, bad := range []string{"panic:", "fatal error:", "timed out", "[build failed]", "[setup failed]", "could-not-check", "--- SKIP:"} {
		if strings.Contains(text, bad) {
			return fail("inconclusive output")
		}
	}
	if raceFault {
		if raceFail == "" || !controlRaceReport(text) {
			return fail("missing ordered race evidence")
		}
	} else if strings.Contains(text, "WARNING: DATA RACE") {
		return fail("unexpected race")
	}
	return nil
}

func controlRaceReport(raw string) bool {
	if strings.Count(raw, "WARNING: DATA RACE") != 1 || strings.Count(raw, "race detected during execution of test") != 1 {
		return false
	}
	writes := regexp.MustCompile(`(?m)^(?:Previous write|Write) at (0x[0-9a-f]+) by goroutine ([0-9]+):\n[^\n]+\n\s+[^\n]*[/\\]coordinator.go:(50|55) \+`).FindAllStringSubmatch(raw, -1)
	if len(writes) != 2 || writes[0][1] != writes[1][1] || writes[0][2] == writes[1][2] || writes[0][3] == writes[1][3] {
		return false
	}
	for _, w := range writes {
		site := map[string]string{"50": "48", "55": "53"}[w[3]]
		re := regexp.MustCompile(`Goroutine ` + w[2] + ` \((?:running|finished)\) created at:\n[^\n]+\n\s+[^\n]*[/\\]coordinator.go:` + site + ` \+`)
		if !re.MatchString(raw) {
			return false
		}
	}
	return !regexp.MustCompile(`_test\.go:[0-9]+: `).MatchString(raw)
}

// Every step has a fixed owner. The log is data; it never supplies a command.
type controlStep struct {
	Row                                int
	Variant, Side, Kind, Tree, Command string
}
type controlLog struct {
	Step           controlStep
	Exit           int
	Stdout, Stderr []byte
	Digest         string
}
type controlProof struct {
	Binding, Cache string
	Timeout        int64
	Logs           []controlLog
}

const controlProofPrefix = "Control-Proof-v2: "

func (p controlProof) digest(i int, l controlLog) string {
	l.Digest = ""
	b, _ := json.Marshal(l)
	return verifyTableSHA256(fmt.Sprintf("%s\n%s\n%d\n%d\n%s", p.Binding, p.Cache, p.Timeout, i, b))
}
func (p *controlProof) record(s controlStep, exit int, out, errOut []byte) {
	l := controlLog{Step: s, Exit: exit, Stdout: out, Stderr: errOut}
	l.Digest = p.digest(len(p.Logs), l)
	p.Logs = append(p.Logs, l)
}
func (p controlProof) packed() (string, error) {
	var b bytes.Buffer
	w := gzip.NewWriter(&b)
	if err := json.NewEncoder(w).Encode(p); err != nil {
		return "", err
	}
	if err := w.Close(); err != nil {
		return "", err
	}
	if b.Len() > 300<<10 {
		return "", fmt.Errorf("control proof exceeds Evidence limit")
	}
	return controlProofPrefix + base64.RawStdEncoding.EncodeToString(b.Bytes()), nil
}
func unpackControls(line string) (controlProof, error) {
	var p controlProof
	raw, ok := strings.CutPrefix(line, controlProofPrefix)
	if !ok || len(raw) > 400<<10 {
		return p, fmt.Errorf("missing or excessive control proof")
	}
	b, err := base64.RawStdEncoding.Strict().DecodeString(raw)
	if err != nil {
		return p, err
	}
	z, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return p, err
	}
	decoded, err := io.ReadAll(io.LimitReader(z, 16<<20))
	closeErr := z.Close()
	if err != nil || closeErr != nil || len(decoded) >= 16<<20 || json.Unmarshal(decoded, &p) != nil {
		return p, fmt.Errorf("incomplete control proof")
	}
	exact, err := p.packed()
	if err != nil || exact != line {
		return p, fmt.Errorf("noncanonical control proof")
	}
	return p, nil
}
func controlBinding(a controlsRecord, att containerAttestation) string {
	return verifyTableSHA256(strings.Join([]string{a.line(), adoptPath, adoptParent, adoptDelivery, att.source, att.issue, att.run, att.model, att.tier, controlRule}, "\n"))
}

func (c controlAuthority) steps() []controlStep {
	rows := briefVerifyRows(c.definition.final)
	if len(rows) != 12 {
		return nil
	}
	steps := []controlStep{{10, "parent", "base", "declarations", adoptParent, rows[9].Command}}
	for _, pair := range c.plan.manifest.Pairs {
		for _, side := range []string{"clean", "fault"} {
			tree := c.plan.manifest.Clean
			if side == "fault" {
				tree = pair.Tree
			}
			add := func(kind, cmd string) {
				steps = append(steps, controlStep{pair.Row, pair.Variant, side, kind, tree, cmd})
			}
			const goTest = "cd " + controlModuleDir + " && GOWORK=off go test "
			switch pair.Row {
			case 9:
				add("compile", goTest+"-race -c -o \"$TMPDIR/refresh.test\" ./refresh")
				add("ordinary", goTest+"-count=1 ./refresh/...")
			case 12:
				add("compile", goTest+"-c -o \"$TMPDIR/refresh.test\" ./refresh")
				add("fixtures", "GOWORK=off go test -v -count=1 tools/forge-import-check/check_env_imports.go tools/forge-import-check/check_env_imports_test.go")
			}
			add("original", rows[pair.Row-1].Command)
			switch pair.Row {
			case 9:
				add("events", goTest+"-race -count=1 -json ./refresh/...")
			case 12:
				add("direct", "GOWORK=off go build -o \"$TMPDIR/check\" tools/forge-import-check/check_env_imports.go && \"$TMPDIR/check\" "+controlDir)
			default:
				add("events", goTest+"-json -count=1 -run '^"+controlTest(pair.Row)+"$' ./refresh/...")
				if pair.Row == 8 {
					add("environment", rows[11].Command)
				}
			}
		}
	}
	for i, r := range rows {
		steps = append(steps, controlStep{i + 1, "head", "head", "effective", c.record.head, r.Command})
	}
	return steps
}

func controlChecker(l controlLog, fault bool) bool {
	if !fault {
		return l.Exit == 0 && string(l.Stdout) == "0\n" && len(l.Stderr) == 0
	}
	name := map[string]string{"raw-os": "os", "raw-syscall": "syscall", "hex-os": "os", "octal-syscall": "syscall"}[l.Step.Variant]
	want := controlPackage + "control_import.go:3:8: forbidden import " + name + "\n"
	if l.Step.Kind == "original" {
		want += "exit status 1\n"
	}
	return name != "" && l.Exit == 1 && string(l.Stdout) == "1\n" && string(l.Stderr) == want
}
func controlSignal(log controlLog) bool {
	s := log.Step
	fault := s.Side == "fault"
	out := string(log.Stdout)
	if s.Kind == "environment" || s.Row == 12 && (s.Kind == "direct" || s.Kind == "original") {
		return controlChecker(log, fault && s.Kind != "environment")
	}
	if len(log.Stderr) != 0 {
		return false
	}
	if s.Kind == "compile" {
		return log.Exit == 0 && out == ""
	}
	if s.Kind == "ordinary" {
		return log.Exit == 0 && strings.HasPrefix(out, "ok  \t"+refreshModule+"\t") && !strings.Contains(out, "FAIL")
	}
	if s.Kind == "fixtures" {
		return log.Exit == 0 && strings.Contains(out, "--- PASS: TestEnvImportRows (") && strings.Contains(out, "--- PASS: TestEnvImportFailures (") && !strings.Contains(out, "SKIP") && !strings.Contains(out, "FAIL") && strings.Contains(out, "\nPASS\n")
	}
	if (fault && log.Exit != 1) || (!fault && log.Exit != 0) {
		return false
	}
	if s.Kind == "events" {
		return controlEvents(controlPair{Row: s.Row, Variant: s.Variant}, out, fault) == nil
	}
	if s.Row == 9 {
		if fault {
			return controlRaceReport(out) && strings.Contains(out, "FAIL\t"+refreshModule)
		}
		return strings.HasPrefix(out, "ok  \t"+refreshModule+"\t") && !strings.Contains(out, "FAIL")
	}
	if fault {
		return out == ""
	}
	if s.Row == 8 && !strings.Contains(out, "\nok  \t"+refreshModule+"\t") {
		return false
	}
	return strings.HasPrefix(out, "--- PASS: "+controlTest(s.Row)+" (") && !strings.Contains(out, "FAIL")
}

type controlFacts struct {
	parent          [12]string
	clean, detected [18]bool
	head            [12]bool
	verifier        containerAttestation
}

func (c controlAuthority) evaluate(att containerAttestation, cache string, p controlProof) (controlFacts, error) {
	var facts controlFacts
	steps := c.steps()
	if !c.record.admits(att) || len(steps) == 0 || len(p.Logs) != len(steps) || len(c.plan.manifest.Pairs) != 18 || p.Binding != controlBinding(c.record, att) || p.Timeout <= 0 || !sha256DigestRe.MatchString(cache) || p.Cache != cache {
		return facts, fmt.Errorf("incomplete or stale control run")
	}
	for i := range facts.parent {
		facts.parent[i] = baseUnproven
	}
	for i, s := range steps {
		l := p.Logs[i]
		if l.Step != s || l.Digest != p.digest(i, l) {
			return controlFacts{}, fmt.Errorf("unbound or replayed control step %d", i)
		}
		switch s.Side {
		case "base":
			if !controlParent(c.base, c.head, l, p.Logs[len(steps)-3]) {
				return controlFacts{}, fmt.Errorf("row 10 control unavailable")
			}
			facts.parent[9] = baseRed
		case "head":
			if l.Exit != 0 || len(l.Stderr) != 0 {
				return controlFacts{}, fmt.Errorf("head row %d failed", s.Row)
			}
			if s.Row != 10 {
				check := l
				check.Step.Kind = "original"
				if !controlSignal(check) {
					return controlFacts{}, fmt.Errorf("head row %d lacks full signal", s.Row)
				}
			}
			facts.head[s.Row-1] = true
		default:
			if !controlSignal(l) {
				return controlFacts{}, fmt.Errorf("missing control signal for %s %s %s", s.Variant, s.Side, s.Kind)
			}
			for j, pair := range c.plan.manifest.Pairs {
				if pair.Variant == s.Variant {
					if s.Side == "clean" {
						facts.clean[j] = true
					} else {
						facts.detected[j] = true
					}
				}
			}
		}
	}
	facts.verifier = att
	return facts, nil
}
func controlCopyMatches(p controlPlan, index int, fault bool, root string) error {
	var tree []gitcore.TreeEntry
	err := filepath.WalkDir(root, func(file string, de fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if de.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root, file)
		if err != nil {
			return err
		}
		info, err := de.Info()
		if err != nil || !info.Mode().IsRegular() || info.Size() > 32<<20 {
			return fmt.Errorf("non-delivery file %q", rel)
		}
		b, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		mode := "100644"
		if info.Mode()&0111 != 0 {
			mode = "100755"
		}
		tree = append(tree, gitcore.TreeEntry{Path: filepath.ToSlash(rel), Mode: mode, Hash: controlBlob(string(b))})
		return nil
	})
	if err != nil {
		return err
	}
	if !p.matchesSide(index, fault, tree) {
		return fmt.Errorf("control copy delta mismatch")
	}
	return nil
}

// Both comparison protocols require a new materialisation per observation.
// Never use a checkout or an earlier (possibly planted) copy as the next input.
func freshControlTree(repo *gitcore.Repo, rev, scratch string) (string, error) {
	root, err := os.MkdirTemp(scratch, "comparison-")
	if err != nil {
		return "", err
	}
	result, err := repo.MaterialiseTree(rev, root)
	if err != nil || result.Skipped != 0 {
		removeRowScratch(root)
		return "", fmt.Errorf("cannot materialise complete delivery: %v", err)
	}
	return root, nil
}

// No content from a log, the working tree or the review file is executed.
// Each invocation has a separate materialisation and fresh admitted row home.
func runControlCopy(repo *gitcore.Repo, p controlPlan, step controlStep, plan shellPlan, timeout time.Duration) (controlLog, error) {
	var zero controlLog
	index := slices.IndexFunc(p.manifest.Pairs, func(v controlPair) bool { return v.Variant == step.Variant && v.Row == step.Row })
	if index < 0 || plan.rowScratch == "" || plan.env == nil || timeout <= 0 {
		return zero, fmt.Errorf("control requires the admitted offline runner")
	}
	root, err := freshControlTree(repo, adoptDelivery, plan.rowScratch)
	if err != nil {
		return zero, err
	}
	defer removeRowScratch(root)
	if err := controlCopyMatches(p, index, false, root); err != nil {
		return zero, err
	}
	fault := step.Side == "fault"
	if fault {
		pair := p.manifest.Pairs[index]
		if err := os.WriteFile(filepath.Join(root, pair.Path), []byte(p.sources[index]), 0644); err != nil {
			return zero, err
		}
		if err := controlCopyMatches(p, index, true, root); err != nil {
			return zero, err
		}
	}
	var out, errs bytes.Buffer
	cache, err := os.MkdirTemp(plan.rowScratch, "comparison-cache-")
	if err != nil {
		return zero, err
	}
	defer removeRowScratch(cache)
	plan.env = withRowVars(plan.env, "GOCACHE="+cache, "GOPROXY=off", "GOSUMDB=off", "GOTOOLCHAIN=local", "GOWORK=off", "GOENV=off")
	plan.controlStreams = [2]*bytes.Buffer{&out, &errs}
	res := runVerifyCommandWith(root, step.Command, timeout, nil, plan, "")
	if res.couldNotRun || res.exit < 0 || res.exit > 1 {
		return zero, fmt.Errorf("inconclusive %s %s", step.Variant, step.Kind)
	}
	if err := controlCopyMatches(p, index, fault, root); err != nil {
		return zero, err
	}
	return controlLog{Step: step, Exit: res.exit, Stdout: out.Bytes(), Stderr: errs.Bytes()}, nil
}

type controlExecution struct {
	authority controlAuthority
	proof     controlProof
	steps     []controlStep
	att       containerAttestation
	head      map[string][]byte
}

func (x *controlExecution) capture(id string, out []byte) error {
	if _, ok := x.head[id]; ok {
		return fmt.Errorf("duplicate head result")
	}
	x.head[id] = bytes.Clone(out)
	return nil
}
func (x *controlExecution) finish(ws []witness) (string, error) {
	if len(ws) != 12 || len(x.head) != 12 {
		return "", fmt.Errorf("incomplete control head")
	}
	for i, w := range ws {
		b, ok := x.head[w.ID]
		if !ok || w.ID != strconv.Itoa(i+1) || w.State != statePass || w.Exit != 0 || hashOutput(b) != w.OutHash {
			return "", fmt.Errorf("missing head pass %s", w.ID)
		}
		x.proof.record(x.steps[len(x.proof.Logs)], w.Exit, b, nil)
	}
	if _, err := x.authority.evaluate(x.att, x.proof.Cache, x.proof); err != nil {
		return "", err
	}
	return x.proof.packed()
}

func executeControls(root, descriptor, attestation, cache, verify string, plan shellPlan, timeout time.Duration, ff map[string]failFirst, logs *baseOutputLog) (*controlExecution, error) {
	a, err := parseControls(descriptor)
	if err != nil {
		return nil, err
	}
	att, ok := parseContainerAttestation(attestation)
	if !ok || !a.admits(att) || logs == nil || plan.rowScratch == "" || timeout <= 0 {
		return nil, fmt.Errorf("invalid controls admission")
	}
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	digest, err := sgFileDigest(exe)
	if err != nil || "sha256:"+digest != a.release {
		return nil, fmt.Errorf("wrong controls release")
	}
	r := ordinaryGitCore(root)
	if r.err != nil || r.native != "" {
		return nil, fmt.Errorf("control history unavailable")
	}
	p, err := controlPlanAt(root, adoptDelivery, controlInputs())
	if err != nil {
		return nil, err
	}
	raw, large, err := r.repo.FileAtBounded(a.head, controlsPath, 1<<20)
	if err != nil || large || !p.matches([]byte(raw)) || "sha256:"+verifyTableSHA256(raw) != a.manifest {
		return nil, fmt.Errorf("delivery manifest differs from admission")
	}
	mapping, err := controlMapping(root, a.head)
	if err != nil || mapping != a.mapping {
		return nil, fmt.Errorf("unbound effective tests")
	}
	original, large, err := r.repo.FileAtBounded(adoptDelivery, adoptPath, 1<<20)
	if err != nil || large {
		return nil, fmt.Errorf("delivery brief unavailable")
	}
	v, _ := briefSectionsOf(original)
	d := adoptDefinition{original: v}
	d.pinned, err = amendAdoptCommand(v, adoptAudit)
	if err != nil {
		return nil, err
	}
	d.final, err = amendAdoptCommand(d.pinned, adoptControl)
	pins := deliveredControlPins()
	if err != nil || d.final != verify || verifyTableSHA256(v) != pins.original || verifyTableSHA256(d.pinned) != pins.pinned {
		return nil, fmt.Errorf("unbound control definition")
	}
	c := controlAuthority{record: a, definition: d, plan: p}
	c.base, err = adoptTreeFacts(root, adoptParent)
	if err != nil {
		return nil, err
	}
	c.head, err = adoptTreeFacts(root, a.head)
	if err != nil {
		return nil, err
	}
	f := ff["10"]
	if f.LogName != "row-000001.log" {
		return nil, fmt.Errorf("missing genuine first-parent output")
	}
	b, err := logs.dir.ReadFile(f.LogName)
	if err != nil || !adoptBaseFailure("10", f, b, c.base) {
		return nil, fmt.Errorf("unproven declaration control")
	}
	x := &controlExecution{authority: c, steps: c.steps(), att: att, head: map[string][]byte{}, proof: controlProof{Binding: controlBinding(a, att), Cache: cache, Timeout: int64(timeout)}}
	x.proof.record(x.steps[0], 42, b, nil)
	for _, step := range x.steps[1 : len(x.steps)-12] {
		l, err := runControlCopy(r.repo, p, step, plan, timeout)
		if err != nil {
			return nil, err
		}
		if !controlSignal(l) {
			return nil, fmt.Errorf("control %s %s %s did not discriminate", step.Variant, step.Side, step.Kind)
		}
		x.proof.record(step, l.Exit, l.Stdout, l.Stderr)
	}
	return x, nil
}
