package axcompat

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/medici-finance/assay/loopadmin/runner"
	"github.com/medici-finance/assay/loopadmin/workspace"
)

const testdata = "../../testdata/axcompat"

func read(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// input is the positive fixture: a workflow-stage request that needs only
// files across restart, the qualified profile it pins, and a ready receipt for
// its invocation, owner, instance and workspace.
func input(t *testing.T) Input {
	t.Helper()
	req, err := runner.DecodeRequest(read(t, testdata+"/launch-request.json"))
	if err != nil {
		t.Fatal(err)
	}
	prof, err := runner.DecodeQualifiedProfile(read(t, "../../testdata/executionprofile/qualified-profile.json"))
	if err != nil {
		t.Fatal(err)
	}
	rc, err := workspace.Decode(read(t, testdata+"/prepared-receipt.json"))
	if err != nil {
		t.Fatal(err)
	}
	return Input{
		Request:         req,
		Declared:        []runner.QualifiedProfile{prof},
		Receipt:         rc,
		Owner:           workspace.Owner{Key: "attempt/work-7/node-3", Generation: 1, Incarnation: "inc-1", ValidatedBy: "claim-store"},
		Instance:        rc.Inputs.Instance,
		Atespace:        "assay-offline",
		ImageRepository: "registry.example/harness-x",
		Command:         []string{"/usr/local/bin/ax-task-runner"},
	}
}

// withNeeds returns req with its execution-profile needs replaced.
func withNeeds(t *testing.T, req runner.LaunchRequest, needs string) runner.LaunchRequest {
	t.Helper()
	var ext map[string]json.RawMessage
	if err := json.Unmarshal(req.Extensions[runner.ExecutionProfileExt], &ext); err != nil {
		t.Fatal(err)
	}
	ext["needs"] = json.RawMessage(needs)
	b, err := json.Marshal(ext)
	if err != nil {
		t.Fatal(err)
	}
	out := req
	out.Extensions = map[string]json.RawMessage{runner.ExecutionProfileExt: b}
	return out
}

func env(task Task, name string) (string, bool) {
	for _, e := range task.Spec.Env {
		if e.Name == name {
			return e.Value, true
		}
	}
	return "", false
}

var axName = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`)

// regression: agent-execution/06 Verify row 1 (drop the invocation identity from the mapped task)
func TestAXCompatibilityMapping(t *testing.T) {
	in := input(t)
	m, err := Map(in)
	if err != nil {
		t.Fatalf("the positive fixture must map: %v", err)
	}
	req := in.Request
	if m.Identity.Invocation != req.Ref() {
		t.Fatalf("identity lost the invocation handle: %+v", m.Identity)
	}
	want := map[string]string{
		EnvCaller:      req.Caller,
		EnvInvocation:  req.ID,
		EnvProfile:     in.Declared[0].Digest,
		EnvPreparation: in.Receipt.Allocation.Preparation,
		EnvWorkspace:   in.Receipt.Allocation.Workspace,
		EnvReceipt:     m.Identity.ReceiptDigest,
	}
	for k, v := range want {
		got, ok := env(m.Task, k)
		if !ok || got != v || v == "" {
			t.Errorf("mapped task env %s = %q (present %v), want %q", k, got, ok, v)
		}
	}
	if m.Identity.ProfileDigest != in.Declared[0].Digest || m.Identity.Preparation != "prep-1" || m.Identity.Workspace != "workspaces/w1" {
		t.Errorf("identity does not carry the profile and receipt: %+v", m.Identity)
	}
	if !strings.HasPrefix(m.Identity.ReceiptDigest, "sha256:") {
		t.Errorf("receipt digest %q", m.Identity.ReceiptDigest)
	}
	name := m.Task.Metadata.Name
	if name != TaskName(req.Caller, req.ID) || len(name) > 63 || !axName.MatchString(name) {
		t.Errorf("task name %q is not the stable AX label for the invocation", name)
	}
	if m.Task.Spec.Debug {
		t.Error("the mapper must never enable debug guest services")
	}
	if m.Task.Spec.Image != "registry.example/harness-x@"+in.Receipt.Inputs.Environment.Image {
		t.Errorf("image %q is not pinned to the receipt's image digest", m.Task.Spec.Image)
	}
	if len(m.Unknowns) == 0 {
		t.Error("a mapping must carry its explicit unknowns")
	}

	// A retry maps to the identical task, so a lost acknowledgment can be
	// reconciled by reading the task back and comparing its spec.
	again, err := Map(in)
	if err != nil || !reflect.DeepEqual(again.Task, m.Task) {
		t.Fatalf("mapping is not stable across retries: %v", err)
	}
	if got := ReconcileCreate(m.Task, "FailedPrecondition", &Readback{Found: true, Task: again.Task}); got != LaunchCreated {
		t.Errorf("own earlier create read back as %s", got)
	}
	if got := ReconcileCreate(m.Task, "", nil); got != LaunchUnknown {
		t.Errorf("a lost acknowledgment without a readback is %s, want unknown", got)
	}
	if got := ReconcileCreate(m.Task, "", &Readback{}); got != LaunchUnknown {
		t.Errorf("not found after a lost acknowledgment is %s, want unknown", got)
	}
	// Unavailable is ambiguous: the request may never have reached the
	// server, and the server's Pending status write discards its error.
	if got := ReconcileCreate(m.Task, "Unavailable", nil); got != LaunchUnknown {
		t.Errorf("an Unavailable reply without a readback is %s, want unknown", got)
	}
	if got := ReconcileCreate(m.Task, "Unavailable", &Readback{}); got != LaunchUnknown {
		t.Errorf("not found after an Unavailable reply is %s, want unknown", got)
	}
	if got := ReconcileCreate(m.Task, "Unavailable", &Readback{Found: true, Task: again.Task, Phase: "Pending"}); got != LaunchPartial {
		t.Errorf("own task read back Pending after Unavailable is %s, want partial", got)
	}
	if got := ReconcileCreate(m.Task, "Unavailable", &Readback{Found: true, Task: again.Task, Phase: "Suspended"}); got != LaunchCreated {
		t.Errorf("own task read back Suspended after Unavailable is %s, want created", got)
	}
	if got := ReconcileCreate(m.Task, "FailedPrecondition", &Readback{Found: true, Task: again.Task, Phase: "Pending"}); got != LaunchPartial {
		t.Errorf("own task read back Pending after FailedPrecondition is %s, want partial", got)
	}
	foreign := m.Task
	foreign.Spec.Env = append([]EnvVar(nil), m.Task.Spec.Env...)
	for i := range foreign.Spec.Env {
		if foreign.Spec.Env[i].Name == EnvInvocation {
			foreign.Spec.Env[i].Value = "inv-other"
		}
	}
	if got := ReconcileCreate(m.Task, "FailedPrecondition", &Readback{Found: true, Task: foreign}); got != LaunchConflict {
		t.Errorf("another invocation's task under the name read back as %s, want conflict", got)
	}
	if got := ReconcileCreate(m.Task, "Unavailable", &Readback{Found: true, Task: foreign, Phase: "Pending"}); got != LaunchConflict {
		t.Errorf("another invocation's task read back after Unavailable is %s, want conflict", got)
	}
	if TaskName("controller", "inv-0004") == name || TaskName("other", "inv-0003") == name {
		t.Error("distinct invocations share a task name")
	}

	refusals := []struct {
		name string
		edit func(*Input)
		want error
	}{
		{"caller", func(i *Input) { i.Request.Caller = "" }, ErrMissing},
		{"id", func(i *Input) { i.Request.ID = " " }, ErrMissing},
		{"workspace", func(i *Input) { i.Request.Workspace = "" }, ErrMissing},
		{"declared", func(i *Input) { i.Declared = nil }, ErrMissing},
		{"validated", func(i *Input) { i.Owner.ValidatedBy = "" }, ErrMissing},
		{"atespace", func(i *Input) { i.Atespace = "Not_A_Label" }, ErrMissing},
		{"image", func(i *Input) { i.ImageRepository = "" }, ErrMissing},
		{"command", func(i *Input) { i.Command = nil }, ErrMissing},
		{"receipt image", func(i *Input) { i.Receipt.Inputs.Environment.Image = "" }, ErrMissing},
		{"image secret", func(i *Input) { i.ImageRepository = "registry.example/gh" + "p_" + strings.Repeat("a1", 20) }, runner.ErrCredential},
		{"ext", func(i *Input) { i.Request.Extensions = nil }, ErrMissing},
		{"profile", func(i *Input) { i.Declared[0].Digest = "sha256:" + strings.Repeat("0", 64) }, runner.ErrUnsupportedMandatory},
		{"owner", func(i *Input) { i.Owner.Generation = 2 }, ErrOwner},
		{"not-ready", func(i *Input) { i.Receipt.Outcome = workspace.OutcomeNotReady }, workspace.ErrNotReady},
		{"other-inv", func(i *Input) { i.Receipt.Inputs.Invocation.ID = "inv-9" }, workspace.ErrMismatch},
		{"instance", func(i *Input) { i.Instance.Generation = 2 }, workspace.ErrMismatch},
		{"secret", func(i *Input) { i.Command = []string{"run", "gh" + "p_" + strings.Repeat("a1", 20)} }, runner.ErrCredential},
		{"cancel", func(i *Input) { i.Request = withNeeds(t, i.Request, `{"cancel_confirmation":true}`) }, runner.ErrUnsupportedMandatory},
		{"telemetry", func(i *Input) { i.Request = withNeeds(t, i.Request, `{"telemetry":"partial"}`) }, runner.ErrCapabilityUnknown},
	}
	for _, c := range refusals {
		in := input(t)
		c.edit(&in)
		if _, err := Map(in); !errors.Is(err, c.want) {
			t.Errorf("%s: got %v, want %v", c.name, err, c.want)
		}
	}
}

// regression: agent-execution/06 Verify row 2 (classify task-visible credentials as a qualified custody boundary)
func TestAXCompatibilityResumeAndTrustGaps(t *testing.T) {
	// Files restored into a fresh container are not a continued process.
	if err := runner.CheckPreservation(ResumeAndRestart, runner.PreservationNeed{Files: true}); err != nil {
		t.Fatalf("files survive resume: %v", err)
	}
	for _, need := range []runner.PreservationNeed{{ProcessMemory: true}, {Descendants: true}, {Files: true, ProcessMemory: true}} {
		if err := runner.CheckPreservation(ResumeAndRestart, need); !errors.Is(err, runner.ErrUnsupportedMandatory) {
			t.Errorf("need %+v: got %v, want unsupported", need, err)
		}
	}
	if err := runner.CheckPreservation(ResumeAndRestart, runner.PreservationNeed{Conversation: true}); !errors.Is(err, runner.ErrCapabilityUnknown) {
		t.Errorf("conversation across resume: got %v, want unknown", err)
	}
	// The qualified profile is widened to support process continuation, so
	// any refusal below is the AX characterization's, not the profile's.
	for _, needs := range []string{`{"resume":{"files":true,"process_memory":true}}`, `{"restart":{"descendants":true}}`} {
		in := input(t)
		p := &in.Declared[0]
		for _, op := range []*runner.Preservation{&p.Preservation.Resume, &p.Preservation.Restart} {
			op.ProcessMemory, op.Descendants = runner.SupportYes, runner.SupportYes
		}
		p.Digest = runner.ProfileDigest(*p)
		in.Request = withNeeds(t, in.Request, needs)
		var ext map[string]json.RawMessage
		if err := json.Unmarshal(in.Request.Extensions[runner.ExecutionProfileExt], &ext); err != nil {
			t.Fatal(err)
		}
		ext["digest"], _ = json.Marshal(p.Digest)
		raw, _ := json.Marshal(ext)
		in.Request.Extensions = map[string]json.RawMessage{runner.ExecutionProfileExt: raw}
		if _, err := runner.AdmitExecutionProfile(in.Request, in.Declared); err != nil {
			t.Fatalf("control: the widened profile must admit %s: %v", needs, err)
		}
		if _, err := Map(in); !errors.Is(err, runner.ErrUnsupportedMandatory) {
			t.Errorf("needs %s: mapped or wrong refusal: %v", needs, err)
		}
	}

	// A nominal running task establishes no completed work.
	for _, s := range []Status{{"Running", "TaskRunning"}, {"Completed", ""}, {"Failed", ""}, {"Suspended", "TaskSuspended"}, {"x", ""}} {
		if err := WorkCompleted(s); !errors.Is(err, runner.ErrCapabilityUnknown) {
			t.Errorf("status %+v: got %v, want unknown", s, err)
		}
	}

	ev, err := LoadEvidence(os.DirFS(testdata))
	if err != nil {
		t.Fatal(err)
	}
	rep := Evaluate(ev)
	if rep.Decision != NoGo {
		t.Fatalf("documented gaps must not qualify production: decision %s", rep.Decision)
	}
	for _, id := range TrustGaps {
		if s := rep.State(id); s == CheckedClean {
			t.Errorf("trust gap %s classified %s", id, s)
		}
	}
	for id, want := range map[string]State{
		"control-api-access": CheckedFailed, "credential-custody": CheckedFailed, "debug-execution": CheckedFailed,
		"partial-creation": CheckedFailed, "lost-acknowledgment": CheckedFailed,
		"preservation-files": CheckedClean, "preservation-process": CheckedFailed, "preservation-conversation": CouldNotCheck,
		"process-completion": CheckedFailed,
	} {
		if s := rep.State(id); s != want {
			t.Errorf("%s: %s, want %s", id, s, want)
		}
	}
	// The preservation the mapper checks against is the evidence's.
	if ResumeAndRestart.Files != runner.SupportYes || ResumeAndRestart.ProcessMemory != runner.SupportNo ||
		ResumeAndRestart.Descendants != runner.SupportNo || ResumeAndRestart.Conversation != runner.SupportUnknown {
		t.Errorf("ResumeAndRestart drifted from the preservation claims: %+v", ResumeAndRestart)
	}

	// A task-visible credential never classifies as a custody boundary, even
	// when the claim file records it clean and every other claim is clean.
	allClean := func(custody Boundary) Report {
		e := ev
		e.Claims = append([]Claim(nil), ev.Claims...)
		for i := range e.Claims {
			e.Claims[i].State = CheckedClean
			if e.Claims[i].ID == "credential-custody" {
				e.Claims[i].Boundary = custody
			}
		}
		return Evaluate(e)
	}
	visible := allClean(BoundaryTaskVisible)
	if s := visible.State("credential-custody"); s != CheckedFailed {
		t.Errorf("task-visible credentials classified %s", s)
	}
	if visible.Decision == Go {
		t.Error("task-visible credentials qualified production")
	}
	if got := allClean(BoundaryBrokered); got.State("credential-custody") != CheckedClean || got.Decision != Go {
		t.Errorf("control: a brokered boundary with every claim clean is %s/%s", got.State("credential-custody"), got.Decision)
	}
	missing := ev
	missing.Claims = nil
	for _, c := range ev.Claims {
		if c.ID != "network-enforcement" {
			c.State = CheckedClean
			if c.ID == "credential-custody" {
				c.Boundary = BoundaryBrokered
			}
			missing.Claims = append(missing.Claims, c)
		}
	}
	if d := Evaluate(missing).Decision; d != Unknown {
		t.Errorf("a missing trust gap left the decision %s, want unknown", d)
	}
}

// tree copies the retained evidence into memory so a test can mutate it.
func tree(t *testing.T) fstest.MapFS {
	t.Helper()
	m := fstest.MapFS{}
	err := fs.WalkDir(os.DirFS(testdata), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		m[p] = &fstest.MapFile{Data: read(t, testdata+"/"+p)}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func backedBy(ev Evidence, excerpt string) map[string]bool {
	out := map[string]bool{}
	for _, c := range ev.Claims {
		for _, r := range c.Evidence {
			if r.Excerpt == excerpt {
				out[c.ID] = true
			}
		}
	}
	return out
}

// regression: agent-execution/06 Verify row 3 (ignore a source hash mismatch while keeping a positive classification)
func TestAXCompatibilityEvidenceBindings(t *testing.T) {
	ev, err := LoadEvidence(os.DirFS(testdata))
	if err != nil {
		t.Fatal(err)
	}
	src := ev.Manifest.Source
	if src.Revision != Revision || src.License != "Apache-2.0" || src.LicenseSHA256 != "cfc7749b96f63bd31c3c42b5c471bf756814053e847c10f3eb003417bc523d30" {
		t.Fatalf("source pin or attribution drifted: %+v", src)
	}
	for _, x := range ev.Manifest.Excerpts {
		if got := digest(read(t, testdata+"/"+x.Excerpt)); got != x.ExcerptSHA256 {
			t.Errorf("excerpt %s hash %s, manifest %s", x.ID, got, x.ExcerptSHA256)
		}
	}
	base := Evaluate(ev)
	if len(base.Results) != len(ev.Claims) || len(base.Results) == 0 {
		t.Fatalf("evaluated %d of %d claims", len(base.Results), len(ev.Claims))
	}
	for _, r := range base.Results {
		if r.State != r.Recorded {
			t.Errorf("claim %s does not dereference its pinned evidence: %s (%s)", r.Claim, r.State, r.Note)
		}
	}

	// A mutated excerpt that still contains every quoted line invalidates
	// exactly the claims it backs, positive ones included.
	for _, excerpt := range []string{"runner-contract", "security-trust-boundary"} {
		m := tree(t)
		f := m["excerpts/"+excerpt+".txt"]
		f.Data = append(append([]byte(nil), f.Data...), []byte("appended after the pin\n")...)
		mut, err := LoadEvidence(m)
		if err != nil {
			t.Fatal(err)
		}
		rep := Evaluate(mut)
		hit := backedBy(mut, excerpt)
		if len(hit) == 0 {
			t.Fatalf("no claim cites %s", excerpt)
		}
		for _, r := range rep.Results {
			switch {
			case hit[r.Claim] && r.State != CouldNotCheck:
				t.Errorf("%s mutated: claim %s kept %s", excerpt, r.Claim, r.State)
			case !hit[r.Claim] && r.State != base.State(r.Claim):
				t.Errorf("%s mutated: unrelated claim %s moved to %s", excerpt, r.Claim, r.State)
			}
		}
	}
	m := tree(t)
	delete(m, "excerpts/runner-contract.txt")
	gone, err := LoadEvidence(m)
	if err != nil {
		t.Fatal(err)
	}
	if s := Evaluate(gone).State("preservation-files"); s != CouldNotCheck {
		t.Errorf("a missing excerpt left preservation-files %s", s)
	}
	requote := ev
	requote.Claims = append([]Claim(nil), ev.Claims...)
	for i, c := range requote.Claims {
		if c.ID == "preservation-files" {
			refs := append([]Ref(nil), c.Evidence...)
			refs[0].Quote = "the process tree survives"
			requote.Claims[i].Evidence = refs
		}
	}
	if s := Evaluate(requote).State("preservation-files"); s != CouldNotCheck {
		t.Errorf("a quote absent from its excerpt left preservation-files %s", s)
	}

	// A manifest or claim file that does not validate is refused outright.
	broken := map[string]func(fstest.MapFS){
		"revision": func(m fstest.MapFS) { rewrite(m, "manifest.json", Revision, strings.Repeat("0", 40)) },
		"unknown":  func(m fstest.MapFS) { rewrite(m, "manifest.json", `"note":`, `"extra": 1, "note":`) },
		"escape": func(m fstest.MapFS) {
			rewrite(m, "manifest.json", `"excerpts/design-api.txt"`, `"excerpts/../design-api.txt"`)
		},
		"hash": func(m fstest.MapFS) {
			rewrite(m, "manifest.json", `"file_blob": "84f93c8737e9b2339de189c6684568434a179957"`, `"file_blob": "x"`)
		},
		"ref":      func(m fstest.MapFS) { rewrite(m, "claims.json", `"excerpt": "design-api"`, `"excerpt": "nowhere"`) },
		"state":    func(m fstest.MapFS) { rewrite(m, "claims.json", `"state": "could-not-check"`, `"state": "probably"`) },
		"boundary": func(m fstest.MapFS) { rewrite(m, "claims.json", `"boundary": "task-visible",`, ``) },
	}
	for name, edit := range broken {
		m := tree(t)
		edit(m)
		if _, err := LoadEvidence(m); !errors.Is(err, ErrEvidence) {
			t.Errorf("%s: got %v, want ErrEvidence", name, err)
		}
	}
}

func rewrite(m fstest.MapFS, name, old, new string) {
	f := m[name]
	f.Data = []byte(strings.Replace(string(f.Data), old, new, 1))
}
