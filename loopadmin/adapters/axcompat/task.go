// Package axcompat is an offline compatibility mapper from the runner
// contract's qualified execution profile and prepared-environment receipt to
// the Task shape of AX (https://github.com/google/ax) at one pinned revision.
//
// It is an investigation instrument (agent-execution/06), not an adapter. It
// has no network client, no Start path and no AX dependency: the Task types
// here are local copies of the fields the pinned ax.proto defines, and every
// statement about AX behaviour is a claim in testdata/axcompat/claims.json
// backed by a retained, hashed excerpt of the pinned source.
//
// A Mapping is a description. It grants no scheduling, provider-write or
// acceptance authority, and nothing in this package launches, retries or
// accepts work. Unsupported mandatory semantics refuse; there is no model,
// backend or fresh-session fallback.
package axcompat

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/medici-finance/assay/loopadmin/runner"
	"github.com/medici-finance/assay/loopadmin/workspace"
)

// Revision is the AX revision every shape and claim here is pinned to.
const Revision = "8d2ccf36f194f6f58c57b90753bd3986639b562f"

// ObjectMeta is the client-settable part of AX's ObjectMeta. The pinned proto
// has a name, an atespace and a create time, and no labels or annotations, so
// an invocation's identity cannot travel as metadata.
type ObjectMeta struct {
	Name     string
	Atespace string
}

// EnvVar is one AX TaskSpec env entry.
type EnvVar struct {
	Name  string
	Value string
}

// WorkspaceRef is one AX TaskSpec workspace binding.
type WorkspaceRef struct {
	Name string
	Path string
}

// TaskSpec carries the AX TaskSpec fields the mapper sets. The pinned proto
// has no network policy, credential, idempotency or authorization field.
type TaskSpec struct {
	Image      string
	Command    []string
	Env        []EnvVar
	Workspaces []WorkspaceRef
	Debug      bool
}

// Task is the AX Task a mapping describes. AX treats a created task's spec as
// immutable and keys it by atespace and name.
type Task struct {
	Metadata ObjectMeta
	Spec     TaskSpec
}

// The env names that carry identity in the immutable spec. Because CreateTask
// compares specs, a retry with the same identity matches and a different
// invocation under a colliding name does not.
const (
	EnvCaller      = "ASSAY_INVOCATION_CALLER"
	EnvInvocation  = "ASSAY_INVOCATION_ID"
	EnvProfile     = "ASSAY_PROFILE_DIGEST"
	EnvPreparation = "ASSAY_PREPARATION"
	EnvWorkspace   = "ASSAY_WORKSPACE"
	EnvReceipt     = "ASSAY_RECEIPT_DIGEST"
)

// Identity is what a mapping preserves from its inputs: the invocation handle,
// the admitted profile digest and the receipt's allocation.
type Identity struct {
	Invocation    runner.Ref
	ProfileDigest string
	Preparation   string
	Workspace     string
	ReceiptDigest string
}

// UnknownSemantic is a semantic the mapping cannot establish offline, with the claim
// that records why.
type UnknownSemantic struct {
	Semantic string
	Claim    string
}

// Mapping is the offline description of the AX Task one admitted launch would
// need, with the identity it preserves and the semantics it leaves unknown.
type Mapping struct {
	Task     Task
	Identity Identity
	Unknowns []UnknownSemantic
}

// Input is one launch to map. Owner is the ownership the caller validated
// outside this package; the mapper only checks that the request and the
// receipt agree with it.
type Input struct {
	Request         runner.LaunchRequest
	Declared        []runner.QualifiedProfile
	Receipt         workspace.Receipt
	Owner           workspace.Owner
	Instance        workspace.Instance
	Atespace        string
	ImageRepository string
	Command         []string
}

// ErrMissing is a mandatory input the mapping cannot proceed without.
var ErrMissing = fmt.Errorf("%w: axcompat: missing mandatory input", runner.ErrInvalidRequest)

// ErrOwner is ownership that does not agree with the request's authority.
var ErrOwner = errors.New("axcompat: owner does not match the request authority")

// ResumeAndRestart is how AX preserves a session across suspend and resume at
// the pinned revision (claims preservation-files, preservation-process and
// preservation-conversation): the /workspace volume is restored into a fresh
// container, so files survive and the process tree does not. Conversation
// survives only if the harness wrote it to the volume, which AX does not
// establish. AX has no separate restart, so a restart needs the same answer.
var ResumeAndRestart = runner.Preservation{
	Files:               runner.SupportYes,
	Conversation:        runner.SupportUnknown,
	ProcessMemory:       runner.SupportNo,
	Descendants:         runner.SupportNo,
	PendingInteractions: runner.SupportUnknown,
}

var label = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`)

// Map describes the AX Task for one launch, or refuses. It admits the
// request's execution profile against the declared profiles, admits the
// receipt for this invocation, owner, instance and workspace, and refuses a
// need AX cannot meet instead of dropping it.
func Map(in Input) (Mapping, error) {
	req := in.Request
	switch {
	case blank(req.Caller):
		return Mapping{}, fmt.Errorf("%w: request.caller", ErrMissing)
	case blank(req.ID):
		return Mapping{}, fmt.Errorf("%w: request.id", ErrMissing)
	case blank(req.Workspace):
		return Mapping{}, fmt.Errorf("%w: request.workspace", ErrMissing)
	case len(in.Declared) == 0:
		return Mapping{}, fmt.Errorf("%w: declared profiles", ErrMissing)
	case blank(in.Owner.ValidatedBy):
		return Mapping{}, fmt.Errorf("%w: owner.validated_by", ErrMissing)
	case !label.MatchString(in.Atespace):
		return Mapping{}, fmt.Errorf("%w: atespace", ErrMissing)
	case blank(in.ImageRepository) || strings.ContainsAny(in.ImageRepository, "@ "):
		return Mapping{}, fmt.Errorf("%w: image repository", ErrMissing)
	case len(in.Command) == 0 || blank(in.Command[0]):
		return Mapping{}, fmt.Errorf("%w: command", ErrMissing)
	}
	if _, ok := req.Extensions[runner.ExecutionProfileExt]; !ok {
		return Mapping{}, fmt.Errorf("%w: request.ext.execution-profile/v1", ErrMissing)
	}
	if err := req.Validate(); err != nil {
		return Mapping{}, err
	}
	need, err := runner.AdmitExecutionProfile(req, in.Declared)
	if err != nil {
		return Mapping{}, err
	}
	if in.Owner.Key != req.Authority.Key || in.Owner.Generation != req.Authority.Generation || in.Owner.ValidatedBy != req.Authority.ValidatedBy {
		return Mapping{}, ErrOwner
	}
	inv := workspace.Invocation{Caller: req.Caller, ID: req.ID}
	if err := in.Receipt.Admit(inv, in.Owner, in.Instance, req.Workspace); err != nil {
		return Mapping{}, err
	}
	if blank(in.Receipt.Inputs.Environment.Image) {
		return Mapping{}, fmt.Errorf("%w: receipt environment image", ErrMissing)
	}
	if err := checkNeeds(need.Needs); err != nil {
		return Mapping{}, err
	}
	digest, err := receiptDigest(in.Receipt)
	if err != nil {
		return Mapping{}, err
	}
	id := Identity{
		Invocation:    req.Ref(),
		ProfileDigest: need.Digest,
		Preparation:   in.Receipt.Allocation.Preparation,
		Workspace:     in.Receipt.Allocation.Workspace,
		ReceiptDigest: digest,
	}
	env := []EnvVar{
		{EnvCaller, id.Invocation.Caller},
		{EnvInvocation, id.Invocation.ID},
		{EnvProfile, id.ProfileDigest},
		{EnvPreparation, id.Preparation},
		{EnvWorkspace, id.Workspace},
		{EnvReceipt, id.ReceiptDigest},
	}
	image := in.ImageRepository + "@" + in.Receipt.Inputs.Environment.Image
	if runner.LooksLikeCredential(image) {
		return Mapping{}, fmt.Errorf("%w: in the mapped image", runner.ErrCredential)
	}
	command := append([]string(nil), in.Command...)
	for _, s := range command {
		if runner.LooksLikeCredential(s) {
			return Mapping{}, fmt.Errorf("%w: in the mapped command", runner.ErrCredential)
		}
	}
	for _, e := range env {
		if runner.LooksLikeCredential(e.Value) {
			return Mapping{}, fmt.Errorf("%w: in the mapped env", runner.ErrCredential)
		}
	}
	return Mapping{
		Task: Task{
			Metadata: ObjectMeta{Name: TaskName(req.Caller, req.ID), Atespace: in.Atespace},
			Spec: TaskSpec{
				Image:      image,
				Command:    command,
				Env:        env,
				Workspaces: []WorkspaceRef{{Name: "prepared", Path: "/workspace/prepared"}},
				Debug:      false,
			},
		},
		Identity: id,
		Unknowns: []UnknownSemantic{
			{Semantic: "acknowledgment of a create whose reply was lost", Claim: "lost-acknowledgment"},
			{Semantic: "prepared environment honoured inside the sandbox", Claim: "preparation"},
			{Semantic: "actual process completion", Claim: "process-completion"},
			{Semantic: "conversation preservation across resume", Claim: "preservation-conversation"},
			{Semantic: "backend template actually used", Claim: "template-fallback"},
		},
	}, nil
}

// TaskName is the stable AX task name for an invocation: an RFC 1123 label
// derived from the caller namespace and invocation id alone, so every retry
// of one invocation names the same task and two invocations do not collide.
func TaskName(caller, id string) string {
	sum := sha256.Sum256([]byte(caller + "\x00" + id))
	return "inv-" + hex.EncodeToString(sum[:])[:40]
}

// checkNeeds refuses a launch need AX does not meet at the pinned revision. A
// need AX cannot establish is unknown and refuses too; nothing is dropped.
func checkNeeds(n runner.Needs) error {
	for _, p := range []*runner.PreservationNeed{n.Resume, n.Restart} {
		if p == nil {
			continue
		}
		if err := runner.CheckPreservation(ResumeAndRestart, *p); err != nil {
			return err
		}
	}
	if n.CancelConfirmation {
		return fmt.Errorf("%w: cancel confirmation (claim cancellation)", runner.ErrUnsupportedMandatory)
	}
	if n.Telemetry != "" && n.Telemetry != runner.TelemetryNone {
		return fmt.Errorf("%w: telemetry coverage", runner.ErrCapabilityUnknown)
	}
	return nil
}

func receiptDigest(r workspace.Receipt) (string, error) {
	b, err := json.Marshal(r)
	if err != nil {
		return "", fmt.Errorf("%w: receipt does not encode", workspace.ErrInvalid)
	}
	sum := sha256.Sum256(b)
	return "sha256:" + hex.EncodeToString(sum[:]), nil
}

func blank(s string) bool { return strings.TrimSpace(s) == "" }
