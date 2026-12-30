// Package v1alpha1 is the VerifyRun API: one immutable check run and its durable state.
// +kubebuilder:object:generate=true
// +groupName=verify.assay.dev
package v1alpha1

import (
	"slices"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"

	"github.com/medici-finance/assay/verifyctl/credit"
)

// CheckAPIVersion is the check-spec format this controller reads.
const CheckAPIVersion = "assay.dev/check/v1"

// GroupVersion is the API group and version.
var GroupVersion = schema.GroupVersion{Group: "verify.assay.dev", Version: "v1alpha1"}

// AddToScheme registers the types.
func AddToScheme(s *runtime.Scheme) error {
	s.AddKnownTypes(GroupVersion, &VerifyRun{}, &VerifyRunList{})
	metav1.AddToGroupVersion(s, GroupVersion)
	return nil
}

// Check is a typed check. Its canonical JSON is what SpecDigest covers, so it never
// holds a resolved commit or image digest: runs at the base and at main share it.
type Check struct {
	// +kubebuilder:validation:Enum=assay.dev/check/v1
	APIVersion string `json:"apiVersion"`
	// +kubebuilder:validation:MinLength=1
	ID string `json:"id"`
	// +kubebuilder:validation:Enum=offline
	Lane   string `json:"lane"`
	Intent string `json:"intent,omitempty"`
	// Image is the runner image's name; the digest is resolved into the run's spec.
	// +kubebuilder:validation:MinLength=1
	Image string `json:"image"`
	// Sources lists every repository the check reads. The first is the subject and
	// the working directory.
	// +kubebuilder:validation:MinItems=1
	Sources []CheckSource `json:"sources"`
	// Fixtures are files mounted read-only at /fixtures/<name>.
	Fixtures []Fixture `json:"fixtures,omitempty"`
	Run      CheckRun  `json:"run"`
	Expect   Expect    `json:"expect"`
	// Discriminates is base (must FAIL at the delivery base) or guard (with a reason).
	// +kubebuilder:validation:Enum=base;guard
	Discriminates string   `json:"discriminates"`
	GuardReason   string   `json:"guardReason,omitempty"`
	Triggers      []string `json:"triggers,omitempty"`
	// RowDigest is the digest of the brief's Verify row this check is for, as the row
	// stood when the check was written. It gives the check no lane.
	// +kubebuilder:validation:Pattern=`^sha256:[0-9a-f]{64}$`
	RowDigest string `json:"row-digest"`
	// ConvertedFrom is <brief path>#<row>@<row-digest>, on a check made by import.
	ConvertedFrom string `json:"converted-from,omitempty"`
	// Amended says why the command or expectation is not the one in the brief's row.
	Amended string `json:"amended,omitempty"`
	// Credentials must be empty: only the online lane may name a grant.
	// +kubebuilder:validation:MaxItems=0
	Credentials []string `json:"credentials,omitempty"`
}

// CheckSource is one declared repository.
type CheckSource struct {
	Repo string `json:"repo"`
	// At says how the commit is chosen, once, before the run is created: subject;
	// pin:<file>, the commit that file of the subject names; or main, the first commit
	// on the first-parent history of the repository's main that is not newer than the
	// subject's commit. The run and its record hold the full sha.
	At string `json:"at"`
	// Path is where the check sees the repository, always /src/<name>.
	// +kubebuilder:validation:Pattern=`^/src/[A-Za-z0-9_][A-Za-z0-9._-]*$`
	Path string `json:"path"`
	// Modules lists the Go module directories whose dependencies the staging Job downloads.
	Modules []string `json:"modules,omitempty"`
}

// Fixture is one input file that is the same at the base and on main.
type Fixture struct {
	// +kubebuilder:validation:Pattern=`^[A-Za-z0-9][A-Za-z0-9._-]*$`
	Name string `json:"name"`
	// Ref is git:<path>, a file in the subject repository at the delivery head.
	// +kubebuilder:validation:Pattern=`^git:.+$`
	Ref string `json:"ref"`
}

// CheckRun is the command and its whole environment.
type CheckRun struct {
	// +kubebuilder:validation:MinItems=1
	Argv []string `json:"argv"`
	// Shell must be true when argv runs a shell command string.
	Shell   bool              `json:"shell,omitempty"`
	Env     map[string]string `json:"env,omitempty"`
	Timeout metav1.Duration   `json:"timeout"`
	// Resources are the witness container's cpu request and memory limit.
	Resources map[string]string `json:"resources,omitempty"`
}

// Expect is the typed assertion, evaluated by the controller outside the pod.
type Expect struct {
	Exit int32 `json:"exit"`
	// Output matches the container log: stdout and stderr together, as the kubelet recorded them.
	Output *OutputMatch `json:"output,omitempty"`
}

// OutputMatch holds the output matchers. Every one that is set must hold.
type OutputMatch struct {
	// Equals is the whole output, ignoring one final newline.
	Equals *string `json:"equals,omitempty"`
	// Regex is an RE2 expression in multi-line mode.
	Regex string `json:"regex,omitempty"`
	// Lines is a line count with an optional operator: "3", ">=3" or "<=3".
	// +kubebuilder:validation:Pattern=`^(>=|<=)?[0-9]+$`
	Lines string `json:"lines,omitempty"`
	// Contains lists literal strings that must all be in the output.
	Contains []string `json:"contains,omitempty"`
	// Absent lists literal strings that must not be in the output.
	Absent []string `json:"absent,omitempty"`
	// Number bounds the last integer on the last non-empty line, with the operators of Lines.
	// +kubebuilder:validation:Pattern=`^(>=|<=)?[0-9]+$`
	Number string `json:"number,omitempty"`
	// Digest is the digest of the exact output bytes.
	// +kubebuilder:validation:Pattern=`^sha256:[0-9a-f]{64}$`
	Digest string `json:"digest,omitempty"`
	// JSONPath reads single values out of an output that is one JSON document.
	JSONPath []JSONPathMatch `json:"jsonpath,omitempty"`
	// CompareTo derives the expected output from a second command at the same commit.
	CompareTo *CompareTo `json:"compare_to,omitempty"`
}

// JSONPathMatch is one value in a JSON output.
type JSONPathMatch struct {
	// Path is a Kubernetes JSONPath template, such as {.items[0].name}, that selects one value.
	Path string `json:"path"`
	// Equals is the value: a string as it is, anything else as compact JSON.
	Equals string `json:"equals"`
}

// CompareTo is a command whose output the check's output must equal. It runs in its
// own Pod, on the same staged sources and with the same environment.
type CompareTo struct {
	// +kubebuilder:validation:MinItems=1
	Argv []string `json:"argv"`
	// Shell must be true when argv runs a shell command string.
	Shell bool `json:"shell,omitempty"`
}

// ResolvedSource is the exact commit of one declared source.
type ResolvedSource struct {
	Repo string `json:"repo"`
	// +kubebuilder:validation:Pattern=`^[0-9a-f]{40}$`
	Commit string `json:"commit"`
}

// Delivery names the change the check has to prove.
type Delivery struct {
	// Base is empty only for a converted check with no recorded base.
	// +kubebuilder:validation:Pattern=`^([0-9a-f]{40})?$`
	Base string `json:"base,omitempty"`
	// +kubebuilder:validation:Pattern=`^[0-9a-f]{40}$`
	Head string `json:"head"`
}

// VerifyRunSpec is one run of one check. It never changes after creation.
type VerifyRunSpec struct {
	Check Check `json:"check"`
	// SpecDigest is the digest of Check. The controller recomputes it.
	// +kubebuilder:validation:Pattern=`^sha256:[0-9a-f]{64}$`
	SpecDigest string `json:"specDigest"`
	// Image is the resolved runner image.
	// +kubebuilder:validation:Pattern=`^[^@\s]+@sha256:[0-9a-f]{64}$`
	Image string `json:"image"`
	// Sources gives the commit of every source in Check, in the same order.
	Sources  []ResolvedSource `json:"sources"`
	Delivery Delivery         `json:"delivery"`
	// +kubebuilder:validation:Enum=author;premerge-head;premerge-base;impact;postmerge;postmerge-base;drift;backfill-base;backfill-main
	Purpose credit.Purpose `json:"purpose"`
	// Attempt tells deliberate reruns at identical inputs apart. Infrastructure
	// retries stay inside one run (status.try).
	// +kubebuilder:validation:Minimum=0
	Attempt int32 `json:"attempt,omitempty"`
}

// SameInputs reports whether two runs execute the same thing. Purpose and attempt say why
// a run was made and reach nothing inside the pod.
func (s VerifyRunSpec) SameInputs(o VerifyRunSpec) bool {
	return s.SpecDigest == o.SpecDigest && s.Image == o.Image && s.Delivery == o.Delivery && slices.Equal(s.Sources, o.Sources)
}

// Phase is where a run is in its life.
type Phase string

const (
	PhasePending    Phase = "Pending"
	PhaseStaging    Phase = "Staging"
	PhaseWitnessing Phase = "Witnessing"
	PhaseDone       Phase = "Done"
	PhaseHeld       Phase = "Held" // INFRA after the last retry, or INPUT until the input appears
)

// ConditionHeld is set when a run gives up after its last infrastructure retry.
const ConditionHeld = "Held"

// JobRef names one created Job. The UID is what makes "created once" checkable.
type JobRef struct {
	Name string `json:"name"`
	UID  string `json:"uid"`
}

// VerifyRunStatus is the durable state of the run.
type VerifyRunStatus struct {
	Phase Phase `json:"phase,omitempty"`
	// Try counts staging+witness rounds; it is part of the Job names.
	Try           int32 `json:"try,omitempty"`
	InfraFailures int32 `json:"infraFailures,omitempty"`
	// NotBefore delays the next try. A Held run with no NotBefore is final.
	NotBefore    *metav1.Time       `json:"notBefore,omitempty"`
	StageJob     *JobRef            `json:"stageJob,omitempty"`
	WitnessJob   *JobRef            `json:"witnessJob,omitempty"`
	CompareJob   *JobRef            `json:"compareJob,omitempty"`
	StagedDigest string             `json:"stagedDigest,omitempty"`
	ExitCode     *int32             `json:"exitCode,omitempty"`
	Outcome      credit.Outcome     `json:"outcome,omitempty"`
	Reason       string             `json:"reason,omitempty"`
	RecordDigest string             `json:"recordDigest,omitempty"`
	Conditions   []metav1.Condition `json:"conditions,omitempty"`
}

// VerifyRun is one run of one check.
// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:shortName=vr
// +kubebuilder:printcolumn:name="Check",type=string,JSONPath=`.spec.check.id`
// +kubebuilder:printcolumn:name="Purpose",type=string,JSONPath=`.spec.purpose`
// +kubebuilder:printcolumn:name="Phase",type=string,JSONPath=`.status.phase`
// +kubebuilder:printcolumn:name="Try",type=integer,JSONPath=`.status.try`
// +kubebuilder:printcolumn:name="Exit",type=integer,JSONPath=`.status.exitCode`
// +kubebuilder:printcolumn:name="Outcome",type=string,JSONPath=`.status.outcome`
type VerifyRun struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   VerifyRunSpec   `json:"spec"`
	Status VerifyRunStatus `json:"status,omitempty"`
}

// VerifyRunList is a list of runs.
// +kubebuilder:object:root=true
type VerifyRunList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []VerifyRun `json:"items"`
}
