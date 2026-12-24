package board

import (
	"bytes"
	"compress/gzip"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// The faults planted in the delivered refresh coordinator, and the proof that each was caught by the row it is aimed at.

const (
	coordinatorSrc = refreshDir + "/coordinator.go"
	gateSrc        = refreshDir + "/gate.go"
	refreshPackage = "github.com/medici-finance/assay/" + refreshDir
	proofLine      = "Control-Proof-v2: "
)

type faultInput struct{ Path, Blob string }

// faultInputs are the delivered files the faults are derived from.
var faultInputs = []faultInput{
	{coordinatorSrc, "2c466d643ba960910aa07a7b0699d54425ac24b8"},
	{refreshDir + "/coordinator_test.go", "d57d3e4c36fbb596644e48abce4d28cae5e50cd1"},
	{gateSrc, "e4c764bd25fa50c07e0c28a492c0958774bec139"},
	{refreshDir + "/types.go", "46991d5af25b457b60447727020c15cf2834fe0b"},
	{refreshDir + "/boundary_test.go", "4529355f039bf6e3ad46e82de19e4c909100db85"},
	{importCheckDir + "/check_env_imports.go", "3ad52fce2c6e62bd7a9ef640054ca427f90a67fb"},
	{importCheckDir + "/check_env_imports_test.go", "d9404a1ee940b6c7b57b058323d0b3506c5b30f1"},
}

type faultEdit struct {
	Line     int
	Old, New string
}

// fault is one planted change, aimed at a row. Before and After are blobs, Tree the digest of the tree with it in.
type fault struct {
	Row                                int
	Variant, Path, Before, After, Tree string
	Edits                              []faultEdit
}

// faultPlan is the reviewed manifest; its fields are the file's JSON, in order.
type faultPlan struct {
	Format, Delivery, Clean string
	Inputs                  []faultInput
	Pairs                   []fault
}

func plantedFaults() []fault {
	in := func(row int, variant, file string, edits ...faultEdit) fault {
		return fault{Row: row, Variant: variant, Path: file, Edits: edits}
	}
	imports := func(row int, variant, file, literal string) fault {
		return in(row, variant, refreshDir+"/"+file, faultEdit{0, "", "package refresh\n\nimport _ " + literal + "\n"})
	}
	const (
		scan = "_, _ = c.source.Scan(ctx, a, q.Scope, plan)"
		race = `	controlRace.Do(func() {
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
	)
	return []fault{
		in(1, "publish", coordinatorSrc, faultEdit{282, "complete.Update = &update", "_ = update"}),
		in(2, "coalesce", coordinatorSrc,
			faultEdit{3, "import (", "import (\n\t\"sync\""},
			faultEdit{12, "type Coordinator struct {", "type Coordinator struct {\n\tcontrolJoin sync.Once"},
			faultEdit{119, "if ticket.Joined {", "if ticket.Joined {\n\t\tc.controlJoin.Do(func() { " + scan + " })"}),
		in(3, "partial", coordinatorSrc, faultEdit{257, "\tqualifiedPopulation :=",
			"\tif scanErr == nil && scan.Failure == \"\" && !scan.NotModified { scan.Complete = true }\n\tqualifiedPopulation :="}),
		in(4, "epoch", coordinatorSrc, faultEdit{79, "ConfigEpoch: caller.ConfigEpoch, ", ""}),
		in(5, "allowance", coordinatorSrc, faultEdit{80, "CallerID: caller.ID,", "CallerID: caller.AdmissionID,"}),
		in(6, "lifetime", coordinatorSrc, faultEdit{123, "context.WithTimeout(c.lifetime,", "context.WithTimeout(ctx,"}),
		in(7, "fallback", coordinatorSrc, faultEdit{81, "if err != nil {", "if err != nil {\n\t\tif errors.Is(err, ErrHeld) { " + scan + " }"}),
		imports(8, "dependency", "control_dependency.go", `"database/sql"`),
		in(9, "race", coordinatorSrc,
			faultEdit{3, "import (", "import (\n\t\"runtime\"\n\t\"sync\""},
			faultEdit{12, "type Coordinator struct {", "var controlRace sync.Once\n\ntype Coordinator struct {"},
			faultEdit{40, "}\n", "}\n" + race}),
		in(11, "hit", coordinatorSrc, faultEdit{65, "return c.release(ctx, a, q, caller, r, State{}, nil)", "return present(r, q, State{}), nil"}),
		in(11, "caller", coordinatorSrc, faultEdit{311, "\tif err := c.authority.Authorize(ctx, caller, q.Scope); err != nil {\n" +
			"\t\treturn held(q, mirror.Permission), errors.Join(cause, err)\n\t}\n", ""}),
		in(11, "completion", gateSrc, faultEdit{72, "\tif err := c.Authority.Authorize(ctx, c.Caller, q.Scope); err != nil {\n" +
			"\t\treturn held(q, mirror.Permission), err\n\t}\n", ""}),
		in(11, "deadline", gateSrc, faultEdit{78, "\tif err := ctx.Err(); err != nil {\n\t\treturn held(q, mirror.Transport), err\n\t}\n", ""}),
		in(11, "leave", coordinatorSrc, faultEdit{110, "\t\tresult, err = c.release(ctx, a, q, caller, result.Result, " +
			"State{Reason: result.Reason, RetryAt: result.RetryAt}, err)\n", ""}),
		imports(12, "raw-os", "control_import.go", "`os`"),
		imports(12, "raw-syscall", "control_import.go", "`syscall`"),
		imports(12, "hex-os", "control_import.go", `"\x6f\x73"`),
		imports(12, "octal-syscall", "control_import.go", `"\163\171\163\143\141\154\154"`),
	}
}

// applied is a file with the fault in it.
func (f fault) applied(src string, exists bool) (string, error) {
	if e := f.Edits[0]; !exists && len(f.Edits) == 1 && e.Line == 0 && e.Old == "" {
		return e.New, nil
	}
	lines, next := strings.SplitAfter(src, "\n"), 0
	var out strings.Builder
	for _, e := range f.Edits {
		from := e.Line - 1
		to := from + 1 + strings.Count(strings.TrimSuffix(e.Old, "\n"), "\n")
		if !exists || from < next || to > len(lines) || e.Old == "" {
			return "", fmt.Errorf("invalid line %d", e.Line)
		}
		was := strings.Join(lines[from:to], "")
		if strings.Count(was, e.Old) != 1 {
			return "", fmt.Errorf("unexpected preimage at %d", e.Line)
		}
		out.WriteString(strings.Join(lines[next:from], "") + strings.Replace(was, e.Old, e.New, 1))
		next = to
	}
	out.WriteString(strings.Join(lines[next:], ""))
	return out.String(), nil
}

func blobID(raw []byte) string {
	return fmt.Sprintf("%x", sha1.Sum(fmt.Appendf(nil, "blob %d\x00%s", len(raw), raw)))
}

// treeSum is the digest of a tree of ordinary files.
func treeSum(files map[string]treeEntry) (string, error) {
	h := sha256.New()
	for _, rel := range slices.Sorted(maps.Keys(files)) {
		e := files[rel]
		if !fs.ValidPath(rel) || rel == "." || strings.ContainsAny(rel, "\x00\\") || !in(e.mode, "100644", "100755") || !fullSHA1Re.MatchString(e.id) {
			return "", fmt.Errorf("invalid control tree entry %q", rel)
		}
		fmt.Fprintf(h, "%s\x00%s\x00%s\x00", rel, e.mode, e.id)
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

// faults derives the plan from the files of a commit, which must be exactly the known ones.
func (d *adoption) faults(rev string) (plan faultPlan, err error) {
	files, err := d.files(rev)
	if err != nil {
		return plan, err
	}
	plan = faultPlan{Format: "coordinator-controls-v2", Delivery: rev, Inputs: faultInputs, Pairs: plantedFaults()}
	if plan.Clean, err = treeSum(files); err != nil {
		return plan, err
	}
	sources := map[string]string{}
	for _, in := range faultInputs {
		if e := files[in.Path]; e.mode != "100644" || e.id != in.Blob {
			return plan, fmt.Errorf("control preimage mismatch at %q", in.Path)
		}
		if sources[in.Path], err = d.file(rev, in.Path, 1<<20); err != nil {
			return plan, fmt.Errorf("unavailable control input %q", in.Path)
		}
	}
	seen := map[string]bool{plan.Clean: true}
	for i := range plan.Pairs {
		f := &plan.Pairs[i]
		was, exists := files[f.Path]
		src, err := f.applied(sources[f.Path], exists)
		if err != nil {
			return plan, fmt.Errorf("%s: %w", f.Variant, err)
		}
		f.Before, f.After = was.id, blobID([]byte(src))
		files[f.Path] = treeEntry{id: f.After, mode: "100644"}
		f.Tree, err = treeSum(files)
		if files[f.Path] = was; !exists {
			delete(files, f.Path)
		}
		if err != nil || seen[f.Tree] {
			return plan, fmt.Errorf("invalid or repeated variant %s", f.Variant)
		}
		seen[f.Tree] = true
	}
	return plan, nil
}

// proofStep is one command of a proof: on the tree before the delivery, on a clean or a faulted copy of it, or on the
// commit under judgment. Its fields, like those below, are the proof's JSON.
type proofStep struct {
	Row                                int
	Variant, Side, Kind, Tree, Command string
}

type proofLog struct {
	Step           proofStep
	Exit           int
	Stdout, Stderr []byte
	Digest         string
}

type faultProof struct {
	Binding, Cache string
	Timeout        int64
	Logs           []proofLog
}

// digest binds a log to its place in this proof.
func (p faultProof) digest(i int, l proofLog) string {
	l.Digest = ""
	raw, _ := json.Marshal(l)
	return hexSum(fmt.Sprintf("%s\n%s\n%d\n%d\n%s", p.Binding, p.Cache, p.Timeout, i, raw))
}

func (p faultProof) packed() (string, error) {
	var b bytes.Buffer
	w := gzip.NewWriter(&b)
	if err := errors.Join(json.NewEncoder(w).Encode(p), w.Close()); err != nil {
		return "", err
	}
	if b.Len() > 300<<10 {
		return "", errors.New("control proof exceeds Evidence limit")
	}
	return proofLine + base64.RawStdEncoding.EncodeToString(b.Bytes()), nil
}

func unpackProof(line string) (p faultProof, err error) {
	text, ok := strings.CutPrefix(line, proofLine)
	if !ok || len(text) > 400<<10 {
		return p, errors.New("missing or excessive control proof")
	}
	raw, err := base64.RawStdEncoding.Strict().DecodeString(text)
	if err != nil {
		return p, err
	}
	z, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		return p, err
	}
	const most = 16 << 20
	raw, err = io.ReadAll(io.LimitReader(z, most))
	if err = errors.Join(err, z.Close()); err != nil || len(raw) >= most || json.Unmarshal(raw, &p) != nil {
		return p, errors.New("incomplete control proof")
	}
	if again, err := p.packed(); err != nil || again != line {
		return p, errors.New("noncanonical control proof")
	}
	return p, nil
}

// aimedAt is the test each row runs; the race and the import rows run no single one.
var aimedAt = map[int]string{1: "TestRefreshJoinedFlow", 2: "TestRefreshSharedGate", 3: "TestRefreshFailureBackoff", 4: "TestRefreshScopeEpochs",
	5: "TestRefreshFairBudgets", 6: "TestRefreshWaiterCancel", 7: "TestRefreshGateFence", 8: "TestRefreshBoundary", 11: "TestRefreshReleaseAuthority"}

// steps are the commands a proof must hold, in order.
func (c *controls) steps() (steps []proofStep) {
	rows := compileRows(c.final)
	steps = []proofStep{{10, "parent", "base", "declarations", adoptedParent, rows[9].Command}}
	const goTest, checker = "cd forgeread && GOWORK=off go test ", importCheckDir + "/check_env_imports.go"
	for _, f := range c.plan.Pairs {
		for _, side := range [][2]string{{"clean", c.plan.Clean}, {"fault", f.Tree}} {
			add := func(kind, command string) {
				steps = append(steps, proofStep{f.Row, f.Variant, side[0], kind, side[1], command})
			}
			switch f.Row {
			case 9:
				add("compile", goTest+`-race -c -o "$TMPDIR/refresh.test" ./refresh`)
				add("ordinary", goTest+"-count=1 ./refresh/...")
			case 12:
				add("compile", goTest+`-c -o "$TMPDIR/refresh.test" ./refresh`)
				add("fixtures", "GOWORK=off go test -v -count=1 "+checker+" "+importCheckDir+"/check_env_imports_test.go")
			}
			add("original", rows[f.Row-1].Command)
			switch f.Row {
			case 9:
				add("events", goTest+"-race -count=1 -json ./refresh/...")
			case 12:
				add("direct", `GOWORK=off go build -o "$TMPDIR/check" `+checker+` && "$TMPDIR/check" `+refreshDir)
			default:
				add("events", goTest+"-json -count=1 -run '^"+aimedAt[f.Row]+"$' ./refresh/...")
				if f.Row == 8 {
					add("environment", rows[11].Command)
				}
			}
		}
	}
	for i, row := range rows {
		steps = append(steps, proofStep{i + 1, "head", "head", "effective", c.line.head, row.Command})
	}
	return steps
}

func (c *controls) binding(a attestation) string {
	return hexSum(strings.Join([]string{c.line.String(), coordinatorBrief, adoptedParent, adoptedDelivery, a.source, a.issue, a.run, a.model, a.tier, controlsRule}, "\n"))
}

// proven checks that a proof holds every step, unaltered, and that each shows what it must.
func (c *controls) proven(att attestation, cache string, p faultProof) error {
	steps := c.steps()
	if !c.line.admits(att) || len(p.Logs) != len(steps) || p.Binding != c.binding(att) || p.Timeout <= 0 || !prefixedSumRe.MatchString(cache) || p.Cache != cache {
		return errors.New("incomplete or stale control run")
	}
	for i, s := range steps {
		l := p.Logs[i]
		if l.Step != s || l.Digest != p.digest(i, l) {
			return fmt.Errorf("unbound or replayed control step %d", i)
		}
		switch s.Side {
		case "base":
			if !c.absentBefore(l, p.Logs[len(steps)-3]) {
				return errors.New("row 10 control unavailable")
			}
		case "head":
			if l.Exit != 0 || len(l.Stderr) != 0 {
				return fmt.Errorf("head row %d failed", s.Row)
			}
			if l.Step.Kind = "original"; s.Row != 10 && !l.shows() {
				return fmt.Errorf("head row %d lacks full signal", s.Row)
			}
		default:
			if !l.shows() {
				return fmt.Errorf("missing control signal for %s %s %s", s.Variant, s.Side, s.Kind)
			}
		}
	}
	return nil
}

var auditedRe = regexp.MustCompile(`(?m)^summary: [1-9][0-9]* corroborated, 0 disproved, [0-9]+ unchecked, [0-9]+ brief\(s\) claiming nothing$`)

// absentBefore is whether row 10 failed for want of the two types before the delivery, and found them after it.
func (c *controls) absentBefore(before, after proofLog) bool {
	return c.base == declarations{} && c.delivered == declarations{true, true} &&
		before.Step.Command == declaredCheck && before.Exit == 42 && len(before.Stdout)+len(before.Stderr) == 0 &&
		after.Step.Row == 10 && after.Step.Side == "head" && after.Step.Command == declaredCheck && after.Exit == 0 && len(after.Stderr) == 0 &&
		auditedRe.Match(after.Stdout) && !strings.Contains(strings.ToLower(string(after.Stdout)), "could-not-check")
}

// shows is whether a command's output is what its side of the control calls for: a full pass on the clean copy, and on
// the faulted one exactly the failure that the fault causes.
func (l proofLog) shows() bool {
	s, out, faulted := l.Step, string(l.Stdout), l.Step.Side == "fault"
	passedPackage := strings.HasPrefix(out, "ok  \t"+refreshPackage+"\t") && !strings.Contains(out, "FAIL")
	if s.Kind == "environment" || s.Row == 12 && in(s.Kind, "direct", "original") {
		return l.checkedImports(faulted && s.Kind != "environment")
	}
	switch {
	case len(l.Stderr) != 0:
		return false
	case s.Kind == "compile":
		return l.Exit == 0 && out == ""
	case s.Kind == "ordinary":
		return l.Exit == 0 && passedPackage
	case s.Kind == "fixtures":
		return l.Exit == 0 && strings.Contains(out, "--- PASS: TestEnvImportRows (") && strings.Contains(out, "--- PASS: TestEnvImportFailures (") &&
			!strings.Contains(out, "SKIP") && !strings.Contains(out, "FAIL") && strings.Contains(out, "\nPASS\n")
	case faulted && l.Exit != 1 || !faulted && l.Exit != 0:
		return false
	case s.Kind == "events":
		return testEvents(s.Row, s.Variant, out, faulted) == nil
	case s.Row == 9 && faulted:
		return showsRace(out) && strings.Contains(out, "FAIL\t"+refreshPackage)
	case s.Row == 9:
		return passedPackage
	case faulted:
		return out == ""
	case s.Row == 8 && !strings.Contains(out, "\nok  \t"+refreshPackage+"\t"):
		return false
	}
	return strings.HasPrefix(out, "--- PASS: "+aimedAt[s.Row]+" (") && !strings.Contains(out, "FAIL")
}

// checkedImports reads the import checker: silent about clean code, one exact complaint about a forbidden import.
func (l proofLog) checkedImports(faulted bool) bool {
	if !faulted {
		return l.Exit == 0 && string(l.Stdout) == "0\n" && len(l.Stderr) == 0
	}
	name := map[string]string{"raw-os": "os", "raw-syscall": "syscall", "hex-os": "os", "octal-syscall": "syscall"}[l.Step.Variant]
	want := refreshDir + "/control_import.go:3:8: forbidden import " + name + "\n"
	if l.Step.Kind == "original" {
		want += "exit status 1\n"
	}
	return name != "" && l.Exit == 1 && string(l.Stdout) == "1\n" && string(l.Stderr) == want
}

// assertion is the one line by which a test must fail under a fault.
type assertion struct {
	line    int
	message string
	facts   []string
}

// assertions are the lines a fault must cause, by subtest.
func assertions(variant string) map[string]assertion {
	all := map[string]assertion{}
	add := func(subtests string, line int, message string, facts ...string) {
		for name := range strings.SplitSeq(subtests, " ") {
			all[name] = assertion{line, message, facts}
		}
	}
	exposed := func(subtests string) {
		add(subtests, 1456, "post-read revocation released rows:", "Records:[", "Fulfilled:true")
	}
	aged := func(subtests string) {
		add(subtests, 1111, "authorization I/O aged cache after freshness evaluation:", "Fulfilled:true")
	}
	left := func(subtests string) {
		add(subtests, 957, "gate cleanup changed release authority/deadline but rows escaped:", "Records:[", "Fulfilled:true")
	}
	const noQuota = "refresh: caller quota unavailable"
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
		add("window-budget", 1645, "caller quota denied eligible B:", noQuota)
		add("", 1238, "A denied B reserved progress:", noQuota)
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
		left("after-leave/caller after-leave/epoch")
		aged("authority-age/caller")
	case "completion":
		exposed("completion")
	case "deadline":
		for subtest, cause := range map[string]string{"cancel": "context canceled", "deadline": "context deadline exceeded"} {
			add("completion-deadline/"+subtest, 1411, "completion released rows after final read canceled/expired:", "context="+cause+" err=", "fulfilled=true", "rows=")
		}
	case "leave":
		left("after-leave/admission after-leave/caller after-leave/epoch after-leave/deadline")
		add("after-leave/freshness", 954, "Leave I/O aged snapshot but result remained fulfilled:", "Fulfilled:true")
	}
	return all
}

func (a assertion) matches(line string) bool {
	file := "coordinator_test.go"
	if a.line == 36 {
		file = "boundary_test.go"
	}
	said, ok := strings.CutPrefix(line, fmt.Sprintf("%s:%d: ", file, a.line))
	if !ok || !strings.HasPrefix(said, a.message) {
		return false
	}
	if len(a.facts) == 0 && !strings.HasSuffix(a.message, ":") {
		return said == a.message
	}
	if slices.ContainsFunc(a.facts, func(f string) bool { return !strings.Contains(said, f) }) {
		return false
	}
	switch a.line {
	case 1456, 957, 1078:
		return strings.Contains(said, "Records:[") && !strings.Contains(said, "Records:[]")
	case 1411:
		n, err := strconv.Atoi(said[strings.LastIndex(said, "rows=")+len("rows="):])
		return err == nil && n > 0
	case 1499:
		return strings.HasSuffix(said, " calls=1")
	case 1140:
		return strings.HasSuffix(said, " <nil>")
	}
	return true
}

// mustRun are the subtests of each row that a run has to have reached.
var mustRun = map[int]string{1: "false true completion-clock", 2: "read-commit/joined-requery", 3: "true false",
	4: "config access policy-class policy-epoch admission source", 5: "window-budget", 7: "missing takeover",
	11: "completion-deadline/cancel completion-deadline/deadline after-leave/admission after-leave/caller after-leave/epoch after-leave/deadline " +
		"after-leave/freshness joined completion fresh-caller fresh-admission fresh-epoch hit-observer/admission hit-observer/freshness " +
		"authority-age/caller authority-age/admission"}

const wholePackage = "Boundary JoinedFlow SharedGate MixedDemandBackoff ReleaseAfterLeave FailureBackoff ScopeEpochs FairBudgets WaiterCancel GateFence " +
	"ReleaseAuthority OwnerDeadline AdmissionDenial Observations ReadDeadline"

// testEvents reads `go test -json` output: one whole run of the right tests, that failed in exactly the expected lines
// when the code was faulted and not at all when it was clean.
func testEvents(row int, variant, raw string, faulted bool) error {
	bad := func(why string) error { return errors.New(variant + ": " + why) }
	if !strings.HasSuffix(raw, "\n") {
		return bad("truncated events")
	}
	test, racing := aimedAt[row], row == 9 && faulted
	failing, expected := map[string]bool{}, map[string]assertion{}
	if faulted {
		for subtest, a := range assertions(variant) {
			name := strings.TrimSuffix(test+"/"+subtest, "/")
			for expected[name] = a; name != ""; name = name[:max(strings.LastIndexByte(name, '/'), 0)] {
				failing[name] = true
			}
		}
	}
	state, raceFailed, started, done := map[string]string{}, "", false, false
	var said strings.Builder
	for line := range strings.SplitSeq(strings.TrimSuffix(raw, "\n"), "\n") {
		var e struct{ Action, Package, Test, Output string }
		if done || json.Unmarshal([]byte(line), &e) != nil || e.Package != refreshPackage || !started && e.Action != "start" {
			return bad("unexpected Go event")
		}
		if test != "" && e.Test != "" && e.Test != test && !strings.HasPrefix(e.Test, test+"/") {
			return bad("wrong test")
		}
		switch e.Action {
		case "start":
			if started || e.Test != "" {
				return bad("replayed package")
			}
			started = true
		case "run":
			if parent, _, ok := strings.Cut(e.Test, "/"); ok && state[parent] != "run" {
				return bad("missing test parent")
			}
			if e.Test == "" || state[e.Test] != "" {
				return bad("replayed test")
			}
			state[e.Test] = "run"
		case "output":
			if e.Test != "" && state[e.Test] != "run" {
				return bad("output outside test")
			}
			if strings.Contains(e.Output, "--- FAIL:") && !racing && !failing[e.Test] {
				return bad("extra failure diagnostic")
			}
			said.WriteString(e.Output)
			if l := strings.TrimSpace(e.Output); strings.Contains(l, ".go:") && !racing {
				if a, ok := expected[e.Test]; !ok || !a.matches(l) {
					return bad("unrelated assertion")
				}
				delete(expected, e.Test)
			}
		case "pass", "fail":
			failed := e.Action == "fail"
			switch {
			case e.Test == "" && failed != faulted:
				return bad("package verdict")
			case e.Test == "":
				done = true
				continue
			case state[e.Test] != "run":
				return bad("missing test start")
			case racing && failed && raceFailed == "":
				raceFailed = e.Test
			case racing && failed && !strings.HasPrefix(raceFailed, e.Test+"/"):
				return bad("unrelated race failure")
			case !(racing && failed) && failed != failing[e.Test]:
				return bad("unexpected test outcome")
			}
			state[e.Test] = e.Action
		default:
			return bad("unsupported, skipped or failed build event")
		}
	}
	if !done || len(expected) != 0 {
		return bad("incomplete assertion set")
	}
	for name, is := range state {
		if is == "run" || failing[name] && is != "fail" {
			return bad("unfinished test")
		}
	}
	for name := range failing {
		if state[name] != "fail" {
			return bad("missing failed test")
		}
	}
	required := []string{test}
	if row == 9 {
		required = nil
		for name := range strings.FieldsSeq(wholePackage) {
			required = append(required, "TestRefresh"+name)
		}
	}
	for name := range strings.FieldsSeq(mustRun[row]) {
		required = append(required, test+"/"+name)
	}
	for _, name := range required {
		if state[name] == "" {
			return bad("missing " + name)
		}
	}
	text := said.String()
	for _, sign := range []string{"panic:", "fatal error:", "timed out", "[build failed]", "[setup failed]", "could-not-check", "--- SKIP:"} {
		if strings.Contains(text, sign) {
			return bad("inconclusive output")
		}
	}
	if racing && (raceFailed == "" || !showsRace(text)) {
		return bad("missing ordered race evidence")
	}
	if !racing && strings.Contains(text, "WARNING: DATA RACE") {
		return bad("unexpected race")
	}
	return nil
}

var (
	racingWriteRe = regexp.MustCompile(`(?m)^(?:Previous write|Write) at (0x[0-9a-f]+) by goroutine ([0-9]+):\n[^\n]+\n\s+[^\n]*[/\\]coordinator.go:(50|55) \+`)
	testLineRe    = regexp.MustCompile(`_test\.go:[0-9]+: `)
)

// showsRace is whether the race detector reported exactly the two planted writes, each from its own goroutine.
func showsRace(raw string) bool {
	if strings.Count(raw, "WARNING: DATA RACE") != 1 || strings.Count(raw, "race detected during execution of test") != 1 {
		return false
	}
	w := racingWriteRe.FindAllStringSubmatch(raw, -1)
	if len(w) != 2 || w[0][1] != w[1][1] || w[0][2] == w[1][2] || w[0][3] == w[1][3] {
		return false
	}
	for _, m := range w {
		started := map[string]string{"50": "48", "55": "53"}[m[3]]
		if !regexp.MustCompile(`Goroutine ` + m[2] + ` \((?:running|finished)\) created at:\n[^\n]+\n\s+[^\n]*[/\\]coordinator.go:` + started + ` \+`).MatchString(raw) {
			return false
		}
	}
	return !testLineRe.MatchString(raw)
}
