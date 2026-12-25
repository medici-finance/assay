package main

// checkspec.go — check-spec-v1 (statusgen/54): the typed check object a Verify
// row becomes, its strict decoder, the validator every reader calls, the
// `statusgen checks lint` verb, and checkSpecRowCells, the pure function that
// renders one check into the four Verify-table cells the existing gates read.
//
// The contract is spec/check-spec-v1.md. The field set below and the rule ids
// in checkSpecRuleIDs are pinned against that document's field list and rule
// list (TestCheckSpecDocExample), so the two cannot drift apart.
//
// Exported names are the API a later converter (statusgen/55) calls:
// DecodeCheckSpec, ValidateCheckSpec, LoadCheckImageLock and the types they
// return. Everything else here is private to statusgen.

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// CheckSpecAPIVersion is the exact apiVersion string of a v1 check.
const CheckSpecAPIVersion = "assay.dev/check/v1"

// CheckImagesLockFile is the runner-image lock file, at the repository root.
const CheckImagesLockFile = "check-images.lock"

// CheckImagesLockAPIVersion is the exact apiVersion string of the lock file.
const CheckImagesLockAPIVersion = "assay.dev/check-images/v1"

// The lint rule ids. checkSpecRuleIDs is the closed set; spec/check-spec-v1.md
// lists the same ids, and a test holds the two equal.
const (
	ruleArgvArray         = "argv-array"
	ruleShellVisible      = "shell-visible"
	ruleMatcherTyped      = "matcher-typed"
	ruleGotestAnchored    = "gotest-anchored"
	ruleCredentialsLane   = "credentials-lane"
	ruleCredentialShaped  = "credential-shaped"
	ruleLaneEnvironment   = "lane-environment"
	ruleDeclaredNames     = "declared-names"
	ruleGuardRiskBearing  = "guard-risk-bearing"
	ruleRiskBearingBrief  = "risk-bearing-brief"
	ruleObligationSet     = "obligation-set"
	ruleCompareNonvacuous = "compare-nonvacuous"
	ruleMatcherVacuous    = "matcher-vacuous"
	ruleProseOnly         = "prose-only"
	ruleUnknownField      = "unknown-field"
	ruleIDPath            = "id-path"
	ruleAPIVersion        = "api-version"
	ruleDiscriminatesSet  = "discriminates-set"
	ruleDeliveryReserved  = "delivery-reserved"
	ruleImageLocked       = "image-locked"
	ruleTodoMarker        = "todo-marker"
)

// checkSpecRuleIDs is every rule id the validator or the verb can emit, in the
// spec's order. risk-bearing-brief is emitted by the verb only (it needs the
// brief beside the check).
var checkSpecRuleIDs = []string{
	ruleArgvArray, ruleShellVisible, ruleMatcherTyped, ruleGotestAnchored,
	ruleCredentialsLane, ruleCredentialShaped, ruleLaneEnvironment, ruleDeclaredNames,
	ruleGuardRiskBearing, ruleRiskBearingBrief, ruleObligationSet, ruleCompareNonvacuous,
	ruleMatcherVacuous, ruleProseOnly, ruleUnknownField, ruleIDPath, ruleAPIVersion,
	ruleDiscriminatesSet, ruleDeliveryReserved, ruleImageLocked, ruleTodoMarker,
}

// Lanes, witnesses and the obligation set.
const (
	checkLaneOffline = "offline"
	checkLaneEnv     = "env"
	checkLaneOnline  = "online"
	checkLaneCluster = "cluster"
	checkLaneModel   = "model"
	checkLaneHuman   = "human"

	checkWitnessCI             = "ci"
	checkWitnessNonImplementer = "non-implementer"
)

var (
	checkLanes       = []string{checkLaneOffline, checkLaneEnv, checkLaneOnline, checkLaneCluster, checkLaneModel, checkLaneHuman}
	checkObligations = []string{"mutation", "flow", "dereference", "neighbour"}
)

// CheckSpec is one check-spec-v1 document. Field meanings are normative in
// spec/check-spec-v1.md; the yaml tags are the field names.
type CheckSpec struct {
	APIVersion    string              `yaml:"apiVersion"`
	ID            string              `yaml:"id"`
	Lane          string              `yaml:"lane"`
	Intent        string              `yaml:"intent"`
	Environment   *CheckEnvironment   `yaml:"environment"`
	Witness       string              `yaml:"witness"`
	RiskBearing   bool                `yaml:"risk-bearing"`
	Obligations   []string            `yaml:"obligations"`
	Image         string              `yaml:"image"`
	Sources       []CheckSource       `yaml:"sources"`
	Fixtures      []CheckFixture      `yaml:"fixtures"`
	Run           *CheckRun           `yaml:"run"`
	Expect        []CheckMatcher      `yaml:"expect"`
	Discriminates *CheckDiscriminates `yaml:"discriminates"`
	Triggers      []string            `yaml:"triggers"`
	Credentials   []string            `yaml:"credentials"`
	ConvertedFrom string              `yaml:"converted-from"`
}

// CheckEnvironment is where a check runs: the checkout alone (tree), a host, a
// named service with the dev-env names it may receive, or a cluster.
type CheckEnvironment struct {
	Kind     string   `yaml:"kind"`
	Name     string   `yaml:"name"`
	Declared []string `yaml:"declared"`
}

// CheckSource is one repository the run sees, at a recorded commit: `subject`
// (the commit under test) or `pin:<name>` (a pin in the adopter version file).
type CheckSource struct {
	Repo   string `yaml:"repo"`
	Commit string `yaml:"commit"`
	Mount  string `yaml:"mount"`
}

// CheckFixture is one fixture, by git ref or by OCI digest.
type CheckFixture struct {
	Name string `yaml:"name"`
	Git  string `yaml:"git"`
	OCI  string `yaml:"oci"`
}

// CheckRun is the command: an argv array, the whole environment, and limits.
type CheckRun struct {
	Argv      []string          `yaml:"argv"`
	Shell     bool              `yaml:"shell"`
	Env       map[string]string `yaml:"env"`
	Timeout   string            `yaml:"timeout"`
	Resources *CheckResources   `yaml:"resources"`
}

// CheckResources are the run's resource limits.
type CheckResources struct {
	CPU    string `yaml:"cpu"`
	Memory string `yaml:"memory"`
}

// CheckMatcher is one typed expectation. Exactly one field is set.
type CheckMatcher struct {
	Exit      *CheckExit          `yaml:"exit"`
	Stdout    *CheckStreamMatcher `yaml:"stdout"`
	Stderr    *CheckStreamMatcher `yaml:"stderr"`
	JSONPath  *CheckJSONPath      `yaml:"jsonpath"`
	Digest    *CheckDigest        `yaml:"digest"`
	CompareTo *CheckCompareTo     `yaml:"compare_to"`
}

// CheckStreamMatcher matches one output stream with exactly one of equals,
// regex or lines.
type CheckStreamMatcher struct {
	Equals *string     `yaml:"equals"`
	Regex  *string     `yaml:"regex"`
	Lines  *CheckLines `yaml:"lines"`
}

// CheckLines counts the lines of a stream against an operator.
type CheckLines struct {
	Op    string `yaml:"op"`
	Count *int   `yaml:"count"`
}

// CheckJSONPath reads one value from the stdout JSON document.
type CheckJSONPath struct {
	Expr   string  `yaml:"expr"`
	Equals *string `yaml:"equals"`
}

// CheckDigest pins the sha256 of a file the run leaves.
type CheckDigest struct {
	Path   string `yaml:"path"`
	SHA256 string `yaml:"sha256"`
}

// CheckCompareTo takes the expected value of a stream from a second command
// run at the same commit.
type CheckCompareTo struct {
	Stream string   `yaml:"stream"`
	Argv   []string `yaml:"argv"`
}

// CheckExit is the exit matcher: one integer or a list of integers. A value of
// any other shape is kept as Malformed for the validator to report, rather than
// failing the whole decode.
type CheckExit struct {
	Codes     []int `yaml:"-"`
	Malformed bool  `yaml:"-"`
}

// UnmarshalYAML reads an integer or a sequence of integers.
func (e *CheckExit) UnmarshalYAML(n *yaml.Node) error {
	e.Codes, e.Malformed = nil, false
	readInt := func(s *yaml.Node) bool {
		if s.Kind != yaml.ScalarNode || s.Tag != "!!int" {
			return false
		}
		v, err := strconv.Atoi(s.Value)
		if err != nil {
			return false
		}
		e.Codes = append(e.Codes, v)
		return true
	}
	switch n.Kind {
	case yaml.ScalarNode:
		e.Malformed = !readInt(n)
	case yaml.SequenceNode:
		e.Malformed = len(n.Content) == 0
		for _, s := range n.Content {
			if !readInt(s) {
				e.Malformed = true
			}
		}
	default:
		e.Malformed = true
	}
	return nil
}

// CheckDiscriminates is `base` or `guard: "<reason>"`. Form is "base",
// "guard", or "" when the value has neither shape (the validator reports it).
type CheckDiscriminates struct {
	Form  string `yaml:"-"`
	Guard string `yaml:"guard"`
}

// UnmarshalYAML reads the scalar `base` or a one-key `guard` mapping.
func (d *CheckDiscriminates) UnmarshalYAML(n *yaml.Node) error {
	d.Form, d.Guard = "", ""
	switch n.Kind {
	case yaml.ScalarNode:
		if n.Value == "base" {
			d.Form = "base"
		}
	case yaml.MappingNode:
		if len(n.Content) == 2 && n.Content[0].Value == "guard" && n.Content[1].Kind == yaml.ScalarNode {
			d.Form, d.Guard = "guard", n.Content[1].Value
		}
	}
	return nil
}

// CheckSpecFinding is one result of the validator: a problem, or a rule that
// could not decide (CouldNotCheck).
type CheckSpecFinding struct {
	Rule          string
	Message       string
	CouldNotCheck bool
}

// String renders the finding after its path, as the verb prints it.
func (f CheckSpecFinding) String() string {
	if f.CouldNotCheck {
		return f.Rule + ": could-not-check: " + f.Message
	}
	return f.Rule + ": " + f.Message
}

// CheckImageLock is the parsed check-images.lock. Present is false when the
// file does not exist; Err is set when it exists and cannot be read or parsed.
// Either way image-locked cannot decide, and says so.
type CheckImageLock struct {
	Present bool
	Err     error
	Images  map[string]string
}

var checkImageDigestRefRe = regexp.MustCompile(`^[^\s@]+@sha256:[0-9a-f]{64}$`)

// LoadCheckImageLock reads <root>/check-images.lock.
func LoadCheckImageLock(root string) *CheckImageLock {
	data, err := os.ReadFile(filepath.Join(root, CheckImagesLockFile))
	if errors.Is(err, fs.ErrNotExist) {
		return &CheckImageLock{}
	}
	if err != nil {
		return &CheckImageLock{Present: true, Err: err}
	}
	return ParseCheckImageLock(data)
}

// ParseCheckImageLock parses lock-file bytes strictly.
func ParseCheckImageLock(data []byte) *CheckImageLock {
	var doc struct {
		APIVersion string            `yaml:"apiVersion"`
		Images     map[string]string `yaml:"images"`
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&doc); err != nil {
		return &CheckImageLock{Present: true, Err: fmt.Errorf("%s does not parse: %v", CheckImagesLockFile, err)}
	}
	if doc.APIVersion != CheckImagesLockAPIVersion {
		return &CheckImageLock{Present: true, Err: fmt.Errorf("%s has apiVersion %q, want %q", CheckImagesLockFile, doc.APIVersion, CheckImagesLockAPIVersion)}
	}
	return &CheckImageLock{Present: true, Images: doc.Images}
}

// checkDecodeState carries what the node pre-pass already reported, so the
// struct checks do not report the same fault twice.
type checkDecodeState struct {
	scalarArgv   bool
	scalarExpect bool
}

// DecodeCheckSpec decodes one check strictly. It returns the decoded check
// (nil when the bytes are not a YAML mapping at all) and every finding the
// decode itself produced: a scalar argv (argv-array), a free-text expectation
// (matcher-typed), credential-shaped or TODO( values anywhere in the document,
// and any field the spec does not define (unknown-field).
func DecodeCheckSpec(data []byte) (*CheckSpec, []CheckSpecFinding) {
	spec, _, out := decodeCheckSpec(data)
	return spec, out
}

func decodeCheckSpec(data []byte) (*CheckSpec, checkDecodeState, []CheckSpecFinding) {
	var st checkDecodeState
	var out []CheckSpecFinding
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, st, []CheckSpecFinding{{Rule: ruleUnknownField, Message: fmt.Sprintf("the file is not valid YAML: %v", err)}}
	}
	if doc.Kind != yaml.DocumentNode || len(doc.Content) != 1 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, st, []CheckSpecFinding{{Rule: ruleUnknownField, Message: "the file is not one YAML mapping"}}
	}
	top := doc.Content[0]

	// Every string value anywhere in the document, including fields the spec
	// does not define, is read for a credential shape and a TODO( marker.
	walkCheckScalars(top, "", func(where, val string) {
		if checkCredentialValueRe.MatchString(val) {
			out = append(out, CheckSpecFinding{Rule: ruleCredentialShaped, Message: fmt.Sprintf("%s holds a credential-shaped value (a known token prefix or a PEM BEGIN line); the check file and its run output are public, so no credential may appear in it", where)})
		}
		if strings.HasPrefix(strings.TrimSpace(val), "TODO(") {
			out = append(out, CheckSpecFinding{Rule: ruleTodoMarker, Message: fmt.Sprintf("%s starts with a TODO( marker; a placeholder is not a check", where)})
		}
	})

	modified := false
	if run := checkMapValue(top, "run"); run != nil && run.Kind == yaml.MappingNode {
		if argv := checkMapValue(run, "argv"); argv != nil && argv.Kind == yaml.ScalarNode {
			out = append(out, CheckSpecFinding{Rule: ruleArgvArray, Message: "run.argv is a scalar string; it must be a YAML sequence of strings (a shell string goes through an explicit shell argv with run.shell: true)"})
			*argv = yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
			st.scalarArgv, modified = true, true
		}
	}
	if exp := checkMapValue(top, "expect"); exp != nil {
		switch exp.Kind {
		case yaml.ScalarNode:
			out = append(out, CheckSpecFinding{Rule: ruleMatcherTyped, Message: fmt.Sprintf("expect is free text (%q); it must be a list of typed matchers", exp.Value)})
			*exp = yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
			st.scalarExpect, modified = true, true
		case yaml.SequenceNode:
			kept := exp.Content[:0]
			for i, m := range exp.Content {
				if m.Kind == yaml.ScalarNode {
					out = append(out, CheckSpecFinding{Rule: ruleMatcherTyped, Message: fmt.Sprintf("expect[%d] is free text (%q); every expectation is a typed matcher", i, m.Value)})
					st.scalarExpect, modified = true, true
					continue
				}
				kept = append(kept, m)
			}
			exp.Content = kept
		}
	}

	src := data
	if modified {
		b, err := yaml.Marshal(top)
		if err != nil {
			return nil, st, append(out, CheckSpecFinding{Rule: ruleUnknownField, Message: fmt.Sprintf("re-encoding failed: %v", err)})
		}
		src = b
	}
	var spec CheckSpec
	dec := yaml.NewDecoder(bytes.NewReader(src))
	dec.KnownFields(true)
	if err := dec.Decode(&spec); err != nil {
		var te *yaml.TypeError
		if !errors.As(err, &te) {
			return nil, st, append(out, CheckSpecFinding{Rule: ruleUnknownField, Message: fmt.Sprintf("strict decoding failed: %v", err)})
		}
		for _, e := range te.Errors {
			out = append(out, CheckSpecFinding{Rule: ruleUnknownField, Message: "strict decoding refused: " + e})
		}
	}
	return &spec, st, out
}

// checkMapValue returns the value node of key in mapping m, or nil.
func checkMapValue(m *yaml.Node, key string) *yaml.Node {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i+1]
		}
	}
	return nil
}

// walkCheckScalars calls fn for every scalar VALUE under n (mapping keys are
// names, read by their own rule), with a readable field path.
func walkCheckScalars(n *yaml.Node, where string, fn func(where, val string)) {
	switch n.Kind {
	case yaml.ScalarNode:
		fn(where, n.Value)
	case yaml.SequenceNode:
		for i, c := range n.Content {
			walkCheckScalars(c, fmt.Sprintf("%s[%d]", where, i), fn)
		}
	case yaml.MappingNode:
		for i := 0; i+1 < len(n.Content); i += 2 {
			k := n.Content[i].Value
			if where != "" {
				k = where + "." + k
			}
			walkCheckScalars(n.Content[i+1], k, fn)
		}
	case yaml.AliasNode:
		if n.Alias != nil {
			walkCheckScalars(n.Alias, where, fn)
		}
	}
}

// checkCredentialValueRe is the credential-VALUE shape: a PEM BEGIN line of any
// label, or a known token prefix followed by a long token body. A secret with
// no recognisable shape is not caught; the spec says so.
var checkCredentialValueRe = regexp.MustCompile(strings.Join([]string{
	`-{5}BEGIN [A-Z0-9 ]+-{5}`,
	`\bgh[pousr]_[A-Za-z0-9]{20,}`,
	`\bgithub_pat_[A-Za-z0-9_]{20,}`,
	`\bglpat-[A-Za-z0-9_-]{20,}`,
	`\bxox[abposr]-[A-Za-z0-9-]{10,}`,
	`\b(?:AKIA|ASIA)[A-Z0-9]{16}\b`,
	`\b[sr]k_live_[A-Za-z0-9]{16,}`,
	`\bnpm_[A-Za-z0-9]{36}\b`,
	`\bAIza[0-9A-Za-z_-]{35}\b`,
}, "|"))

// checkCredentialNamePart is the credential-shaped env-NAME rule: a `_`-split
// part naming a credential, or a `_KEY` suffix. Read case-insensitively.
var checkCredentialNameParts = []string{"TOKEN", "TOKENS", "SECRET", "SECRETS", "PASSWORD", "PASSWORDS", "PASSWD", "CREDENTIAL", "CREDENTIALS", "PRIVATE"}

func checkCredentialName(name string) bool {
	u := strings.ToUpper(name)
	if strings.HasSuffix(u, "_KEY") || u == "KEY" {
		return true
	}
	for _, p := range strings.Split(u, "_") {
		if slices.Contains(checkCredentialNameParts, p) {
			return true
		}
	}
	return false
}

// checkGrantNameRe is a credential grant NAME (lane online): lower-case words
// joined by `-`, at most 63 characters. checkGrantValueish refuses a name with
// a long letter-and-digit run, the shape of a pasted value.
var (
	checkGrantNameRe   = regexp.MustCompile(`^[a-z][a-z0-9]*(-[a-z0-9]+)*$`)
	checkGrantRunRe    = regexp.MustCompile(`[a-z0-9]{16,}`)
	checkHasDigitRe    = regexp.MustCompile(`[0-9]`)
	checkHasLetterRe   = regexp.MustCompile(`[a-z]`)
	checkSHA256Re      = regexp.MustCompile(`^[0-9a-f]{64}$`)
	checkIDPathRe      = regexp.MustCompile(`(?:^|/)docs/streams/([^/]+)/checks/([^/]+)/([^/]+)\.yaml$`)
	checkIDPartRe      = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
	checkIDNumRe       = regexp.MustCompile(`^[0-9]{2,}$`)
	checkIDRowRe       = regexp.MustCompile(`^[0-9]+[a-z]?$`)
	checkMatcherProbes = []string{"", "x", "0", "PASS", "FAIL", "ok", "\n", "error: no such file", "--- FAIL: TestX", "{}", "  "}
)

func checkGrantValueish(g string) bool {
	if len(g) > 63 || !checkGrantNameRe.MatchString(g) {
		return true
	}
	for _, run := range checkGrantRunRe.FindAllString(g, -1) {
		if checkHasDigitRe.MatchString(run) && checkHasLetterRe.MatchString(run) {
			return true
		}
	}
	return false
}

// CheckSpecIDForPath derives the check id `<stream>/<NN>#<row>` from a path
// ending docs/streams/<stream>/checks/<NN>/<row>.yaml. ok is false for any
// other path.
func CheckSpecIDForPath(p string) (id string, ok bool) {
	m := checkIDPathRe.FindStringSubmatch(filepath.ToSlash(p))
	if m == nil || !checkIDPartRe.MatchString(m[1]) || !checkIDNumRe.MatchString(m[2]) || !checkIDRowRe.MatchString(m[3]) {
		return "", false
	}
	return m[1] + "/" + m[2] + "#" + m[3], true
}

// ValidateCheckSpec decodes and validates one check. path is the file's path
// (its id is derived from it); lock is the parsed check-images.lock, or nil
// when it was not read (a check naming an image is then could-not-check,
// never clean). Findings come back sorted by rule, then message.
func ValidateCheckSpec(path string, data []byte, lock *CheckImageLock) []CheckSpecFinding {
	spec, st, out := decodeCheckSpec(data)
	if spec != nil {
		out = append(out, validateCheckSpec(path, spec, st, lock)...)
	}
	sortCheckFindings(out)
	return out
}

func sortCheckFindings(out []CheckSpecFinding) {
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Rule != out[j].Rule {
			return out[i].Rule < out[j].Rule
		}
		return out[i].Message < out[j].Message
	})
}

func validateCheckSpec(p string, c *CheckSpec, st checkDecodeState, lock *CheckImageLock) []CheckSpecFinding {
	var out []CheckSpecFinding
	add := func(rule, format string, a ...any) {
		out = append(out, CheckSpecFinding{Rule: rule, Message: fmt.Sprintf(format, a...)})
	}

	// api-version, id-path.
	if c.APIVersion != CheckSpecAPIVersion {
		add(ruleAPIVersion, "apiVersion is %q; a v1 check says exactly %q", c.APIVersion, CheckSpecAPIVersion)
	}
	if want, ok := CheckSpecIDForPath(p); !ok {
		add(ruleIDPath, "the file is not at docs/streams/<stream>/checks/<NN>/<row>.yaml, so its id cannot be derived from its path")
	} else if c.ID != want {
		add(ruleIDPath, "id is %q but the file's path gives %q; the id is derived from the path and never reused", c.ID, want)
	}

	// lane-environment.
	human := c.Lane == checkLaneHuman
	if !slices.Contains(checkLanes, c.Lane) {
		add(ruleLaneEnvironment, "lane is %q; it must be one of %s", c.Lane, strings.Join(checkLanes, ", "))
	}
	out = append(out, checkLaneEnvironmentProblems(c)...)

	// declared-names.
	if e := c.Environment; e != nil {
		if len(e.Declared) > 0 && e.Kind != rowEnvService {
			add(ruleDeclaredNames, "environment.declared names %d variable(s) on a %q environment; only a service environment receives declared names", len(e.Declared), e.Kind)
		}
		if e.Kind == rowEnvService {
			seen := map[string]bool{}
			for _, n := range e.Declared {
				switch {
				case !rowEnvVarNameRe.MatchString(n):
					add(ruleDeclaredNames, "environment.declared name %q is not a well-formed variable name (upper-case letters, digits and _)", n)
				case seen[n]:
					add(ruleDeclaredNames, "environment.declared names %q twice", n)
				case !rowEnvNameAllowed(n):
					add(ruleDeclaredNames, "environment.declared name %q is outside the dev-env allow-list: DEVENV_* or ASSAY_TEST_* (never ASSAY_TEST_DOCKER_*), deny by default", n)
				}
				seen[n] = true
			}
			if e.Name == rowEnvPostgresService && !slices.Contains(e.Declared, rowEnvPostgresDSN) {
				add(ruleDeclaredNames, "service %s must declare %s, the only way the run receives its database", rowEnvPostgresService, rowEnvPostgresDSN)
			}
		}
	}

	// prose-only, argv-array, shell-visible, gotest-anchored.
	if c.Run == nil {
		if !human {
			add(ruleProseOnly, "the check has no run; only a lane human check may be prose")
		}
	} else {
		if len(c.Run.Argv) == 0 && !st.scalarArgv {
			add(ruleArgvArray, "run.argv is empty; it must be a non-empty sequence of strings")
		}
		shellC := checkArgvIsShellC(c.Run.Argv)
		if shellC && !c.Run.Shell {
			add(ruleShellVisible, "run.argv runs a shell with -c, which hides a shell string inside the array; say run.shell: true so a reviewer sees it")
		}
		if c.Run.Shell && !shellC {
			add(ruleShellVisible, "run.shell is true but run.argv is not a shell (sh, bash, zsh or dash) followed by -c")
		}
		if msg := checkGoTestAnchorProblem(c.Run.Argv); msg != "" {
			add(ruleGotestAnchored, "run.argv %s", msg)
		}
		for name := range c.Run.Env {
			if name == "DELIVERY_BASE" || name == "DELIVERY_HEAD" {
				add(ruleDeliveryReserved, "run.env sets %s, which the runner injects and a check may not set", name)
			}
		}
		// credential-shaped (names). Values were read in the decode walk.
		for name := range c.Run.Env {
			if checkCredentialName(name) {
				add(ruleCredentialShaped, "run.env name %q is credential-shaped; the environment is passed whole and the file is public, so a credential never goes in env", name)
			}
		}
	}

	// matcher-typed, compare-nonvacuous, matcher-vacuous.
	if len(c.Expect) == 0 && !human && !st.scalarExpect {
		add(ruleMatcherTyped, "expect is empty; every check except lane human states at least one typed matcher")
	}
	vacuous := 0
	for i, m := range c.Expect {
		msg, isVacuous := checkMatcherProblem(m)
		if msg != "" {
			add(ruleMatcherTyped, "expect[%d] %s", i, msg)
		}
		if isVacuous {
			vacuous++
		}
		if m.CompareTo != nil && c.Run != nil && len(m.CompareTo.Argv) > 0 && slices.Equal(m.CompareTo.Argv, c.Run.Argv) {
			add(ruleCompareNonvacuous, "expect[%d].compare_to.argv equals run.argv, so the check compares a command with itself", i)
		}
		if m.CompareTo != nil {
			shellC := checkArgvIsShellC(m.CompareTo.Argv)
			if shellC && (c.Run == nil || !c.Run.Shell) {
				add(ruleShellVisible, "expect[%d].compare_to.argv runs a shell with -c; say run.shell: true so a reviewer sees it", i)
			}
			if msg := checkGoTestAnchorProblem(m.CompareTo.Argv); msg != "" {
				add(ruleGotestAnchored, "expect[%d].compare_to.argv %s", i, msg)
			}
		}
	}
	if len(c.Expect) > 0 && vacuous == len(c.Expect) {
		add(ruleMatcherVacuous, "every matcher in expect matches anything, so the check tests nothing")
	}

	// credentials-lane.
	if len(c.Credentials) > 0 && c.Lane != checkLaneOnline {
		add(ruleCredentialsLane, "credentials is non-empty on lane %q; only a lane online check may name a credential grant", c.Lane)
	}
	if c.Lane == checkLaneOnline {
		for i, g := range c.Credentials {
			if checkCredentialValueRe.MatchString(g) {
				continue // already credential-shaped, from the decode walk
			}
			if checkGrantValueish(g) {
				add(ruleCredentialsLane, "credentials[%d] is not a grant name (lower-case words joined by -, at most 63 characters, no long letter-and-digit run); a check names a grant and never holds a value", i)
			}
		}
	}

	// obligation-set.
	for _, o := range c.Obligations {
		if !slices.Contains(checkObligations, o) {
			add(ruleObligationSet, "obligation %q is not in the closed set %s", o, strings.Join(checkObligations, ", "))
		}
	}

	// discriminates-set, guard-risk-bearing.
	switch {
	case c.Discriminates == nil:
		if !human {
			add(ruleDiscriminatesSet, "discriminates is missing; say base (the check fails at the delivery base) or guard: \"<reason>\"")
		}
	case c.Discriminates.Form == "":
		add(ruleDiscriminatesSet, "discriminates is neither base nor a one-key guard: \"<reason>\" mapping")
	case c.Discriminates.Form == "guard" && strings.TrimSpace(c.Discriminates.Guard) == "":
		add(ruleDiscriminatesSet, "discriminates.guard has an empty reason")
	}
	if c.RiskBearing && c.Discriminates != nil && c.Discriminates.Form == "guard" {
		add(ruleGuardRiskBearing, "a risk-bearing check must say discriminates: base; it must fail before the change and can never be a stated guard")
	}

	// image-locked.
	if f, ok := checkImageLockedFinding(c.Image, lock); ok {
		out = append(out, f)
	}
	return out
}

// checkLaneEnvironmentProblems is the lane-environment rule: which
// environment kinds and witnesses each lane admits.
func checkLaneEnvironmentProblems(c *CheckSpec) []CheckSpecFinding {
	var out []CheckSpecFinding
	add := func(format string, a ...any) {
		out = append(out, CheckSpecFinding{Rule: ruleLaneEnvironment, Message: fmt.Sprintf(format, a...)})
	}
	kind := ""
	if e := c.Environment; e != nil {
		kind = e.Kind
		switch e.Kind {
		case rowEnvTree:
			if e.Name != "" {
				add("environment kind tree takes no name")
			}
		case rowEnvHost:
			if e.Name != "" && !rowEnvNameRe.MatchString(e.Name) {
				add("environment name %q is not lower-case letters, digits, '.', '_' or '-'", e.Name)
			}
		case rowEnvService, rowEnvCluster:
			if !rowEnvNameRe.MatchString(e.Name) {
				add("environment kind %s needs a name of lower-case letters, digits, '.', '_' or '-' (got %q)", e.Kind, e.Name)
			}
		default:
			add("environment.kind is %q; it must be tree, host, service or cluster", e.Kind)
		}
	}
	if c.Witness != "" && c.Witness != checkWitnessCI && c.Witness != checkWitnessNonImplementer {
		add("witness is %q; it must be ci or non-implementer", c.Witness)
	}
	if c.Lane == checkLaneHuman {
		if c.Environment != nil {
			add("a lane human check has no environment")
		}
		if c.Witness != "" {
			add("a lane human check has no witness")
		}
		return out
	}
	if c.Environment == nil {
		add("environment is missing; every lane except human declares one")
	}
	if c.Witness == "" {
		add("witness is missing; it is never defaulted (ci or non-implementer)")
	}
	// The one witness rule: ci only on lane offline with the tree environment.
	// Every other lane, and every environment kind but tree, is therefore
	// witness: non-implementer (the only other witness value).
	if c.Witness == checkWitnessCI && (c.Lane != checkLaneOffline || kind != rowEnvTree) {
		add("witness ci needs lane offline with environment kind tree: CI re-runs a check network-off on the checkout alone, so lane %q with environment kind %q must say witness: non-implementer", c.Lane, kind)
	}
	switch c.Lane {
	case checkLaneOffline:
		if kind != "" && kind != rowEnvTree {
			add("lane offline needs environment kind tree (the checkout alone), got %q; a check that needs a host or service is on lane env", kind)
		}
	case checkLaneEnv:
		if kind != "" && kind != rowEnvHost && kind != rowEnvService {
			add("lane env needs environment kind host or service, got %q", kind)
		}
	case checkLaneCluster:
		if kind != "" && kind != rowEnvCluster {
			add("lane cluster needs environment kind cluster, got %q", kind)
		}
	case checkLaneOnline:
		if kind != "" && kind != rowEnvTree && kind != rowEnvHost && kind != rowEnvService {
			add("lane online needs environment kind tree, host or service, got %q", kind)
		}
	case checkLaneModel:
		if kind != "" && kind != rowEnvTree {
			add("lane model needs environment kind tree, got %q", kind)
		}
	}
	return out
}

// checkImageLockedFinding is the image-locked rule. An empty image names
// nothing to resolve.
func checkImageLockedFinding(image string, lock *CheckImageLock) (CheckSpecFinding, bool) {
	if image == "" {
		return CheckSpecFinding{}, false
	}
	if !rowEnvNameRe.MatchString(image) {
		return CheckSpecFinding{Rule: ruleImageLocked, Message: fmt.Sprintf("image %q is a reference, not a name; name the image and pin its digest in %s", image, CheckImagesLockFile)}, true
	}
	if lock == nil || !lock.Present {
		return CheckSpecFinding{Rule: ruleImageLocked, CouldNotCheck: true, Message: fmt.Sprintf("%s is absent, so image %q cannot be resolved to a digest", CheckImagesLockFile, image)}, true
	}
	if lock.Err != nil {
		return CheckSpecFinding{Rule: ruleImageLocked, CouldNotCheck: true, Message: lock.Err.Error()}, true
	}
	ref, ok := lock.Images[image]
	if !ok {
		return CheckSpecFinding{Rule: ruleImageLocked, Message: fmt.Sprintf("image %q is not in %s", image, CheckImagesLockFile)}, true
	}
	if !checkImageDigestRefRe.MatchString(ref) {
		return CheckSpecFinding{Rule: ruleImageLocked, Message: fmt.Sprintf("%s entry for %q is not pinned to a sha256 digest", CheckImagesLockFile, image)}, true
	}
	return CheckSpecFinding{}, false
}

// checkMatcherProblem checks one matcher's shape; vacuous reports whether it
// matches anything.
func checkMatcherProblem(m CheckMatcher) (msg string, vacuous bool) {
	set := 0
	for _, b := range []bool{m.Exit != nil, m.Stdout != nil, m.Stderr != nil, m.JSONPath != nil, m.Digest != nil, m.CompareTo != nil} {
		if b {
			set++
		}
	}
	if set != 1 {
		return fmt.Sprintf("sets %d matcher kinds; each entry is exactly one of exit, stdout, stderr, jsonpath, digest, compare_to", set), false
	}
	switch {
	case m.Exit != nil:
		if m.Exit.Malformed {
			return "exit is not an integer or a list of integers", false
		}
		seen := map[int]bool{}
		for _, c := range m.Exit.Codes {
			if c < 0 || c > 255 {
				return fmt.Sprintf("exit names %d, outside 0-255", c), false
			}
			seen[c] = true
		}
		return "", len(seen) == 256
	case m.Stdout != nil:
		return checkStreamMatcherProblem("stdout", m.Stdout)
	case m.Stderr != nil:
		return checkStreamMatcherProblem("stderr", m.Stderr)
	case m.JSONPath != nil:
		if strings.TrimSpace(m.JSONPath.Expr) == "" || m.JSONPath.Equals == nil {
			return "jsonpath needs expr and equals", false
		}
	case m.Digest != nil:
		if strings.TrimSpace(m.Digest.Path) == "" || !checkSHA256Re.MatchString(m.Digest.SHA256) {
			return "digest needs a path and a 64-hex sha256", false
		}
	case m.CompareTo != nil:
		if m.CompareTo.Stream != "stdout" && m.CompareTo.Stream != "stderr" {
			return fmt.Sprintf("compare_to.stream is %q; it must be stdout or stderr", m.CompareTo.Stream), false
		}
		if len(m.CompareTo.Argv) == 0 {
			return "compare_to needs a non-empty argv", false
		}
	}
	return "", false
}

func checkStreamMatcherProblem(stream string, s *CheckStreamMatcher) (string, bool) {
	set := 0
	for _, b := range []bool{s.Equals != nil, s.Regex != nil, s.Lines != nil} {
		if b {
			set++
		}
	}
	if set != 1 {
		return fmt.Sprintf("%s sets %d of equals, regex, lines; exactly one is required", stream, set), false
	}
	switch {
	case s.Regex != nil:
		re, err := regexp.Compile(*s.Regex)
		if err != nil {
			return fmt.Sprintf("%s.regex does not compile: %v", stream, err), false
		}
		for _, p := range checkMatcherProbes {
			if !re.MatchString(p) {
				return "", false
			}
		}
		return "", true
	case s.Lines != nil:
		if s.Lines.Count == nil || *s.Lines.Count < 0 {
			return fmt.Sprintf("%s.lines needs a count of 0 or more", stream), false
		}
		switch s.Lines.Op {
		case "==", "<=":
			return "", false
		case ">=":
			return "", *s.Lines.Count == 0
		}
		return fmt.Sprintf("%s.lines.op is %q; it must be ==, >= or <=", stream, s.Lines.Op), false
	}
	return "", false
}

var checkShells = []string{"sh", "bash", "zsh", "dash"}

// checkShellScript returns the script a shell -c argv runs, after unwrapping a
// leading `env` and VAR=value assignments. ok is false when argv is not a
// shell -c.
func checkShellScript(argv []string) (script string, ok bool) {
	i := 0
	if i < len(argv) && path.Base(argv[i]) == "env" {
		i++
		for i < len(argv) && (strings.HasPrefix(argv[i], "-") || strings.Contains(argv[i], "=")) {
			i++
		}
	}
	for i < len(argv) && strings.Contains(argv[i], "=") && !strings.HasPrefix(argv[i], "-") {
		i++
	}
	if i >= len(argv) || !slices.Contains(checkShells, path.Base(argv[i])) {
		return "", false
	}
	for j := i + 1; j < len(argv); j++ {
		a := argv[j]
		if a == "-o" || a == "+o" {
			j++
			continue
		}
		if !strings.HasPrefix(a, "-") || strings.HasPrefix(a, "--") {
			return "", false
		}
		if strings.Contains(a[1:], "c") {
			if j+1 < len(argv) {
				return argv[j+1], true
			}
			return "", true
		}
	}
	return "", false
}

func checkArgvIsShellC(argv []string) bool {
	_, ok := checkShellScript(argv)
	return ok
}

// checkGoTestAnchorProblem returns "" unless argv (or the script of a shell
// argv) invokes `go test` without a -run pattern anchored ^…$.
func checkGoTestAnchorProblem(argv []string) string {
	tokens := argv
	if script, ok := checkShellScript(argv); ok {
		tokens = strings.Fields(script)
	}
	for i := 0; i+1 < len(tokens); i++ {
		if path.Base(tokens[i]) != "go" || tokens[i+1] != "test" {
			continue
		}
		pattern, found := "", false
		for j := i + 2; j < len(tokens); j++ {
			t := tokens[j]
			if t == "&&" || t == "||" || t == ";" || t == "|" {
				break
			}
			if t == "-run" || t == "--run" {
				if j+1 < len(tokens) {
					pattern, found = tokens[j+1], true
				}
				break
			}
			if v, ok := strings.CutPrefix(t, "-run="); ok {
				pattern, found = v, true
				break
			}
			if v, ok := strings.CutPrefix(t, "--run="); ok {
				pattern, found = v, true
				break
			}
		}
		if !found {
			return "invokes go test with no -run pattern; name the tests with -run '^…$'"
		}
		p := strings.Trim(pattern, `'"`)
		if !strings.HasPrefix(p, "^") || !strings.HasSuffix(p, "$") {
			return fmt.Sprintf("invokes go test with -run %q, which is not anchored ^…$ and can select more tests, or none", pattern)
		}
	}
	return ""
}

// ---- rendering --------------------------------------------------------------

// checkSpecRiskTag is the bare tag the fail-first-closure gate and
// unrunFindings read from the Command and Expect cells (riskBearingRowRe).
const checkSpecRiskTag = "risk-bearing"

// checkSpecRowCells renders one check into the Class, Env, Command and Expect
// cells of a Verify row. The risk-bearing tag is the LAST Expect clause, never
// a Class word: the gates that hold a risk-bearing row read only the Command
// and Expect cells. Obligation words follow the class as +<word>, where
// SplitRowClassCell reads them.
func checkSpecRowCells(c *CheckSpec) (class, env, command, expect string) {
	switch {
	case c.Lane == checkLaneHuman:
		class = "gate:human"
	case c.Lane == checkLaneModel:
		class = "gate:model"
	case c.Lane == checkLaneCluster:
		class = "check:cluster"
	case c.Witness == checkWitnessCI:
		class = "check:ci"
	default:
		class = "check"
	}
	for _, o := range c.Obligations {
		class += " +" + o
	}

	if e := c.Environment; e != nil {
		env = e.Kind
		if e.Name != "" {
			env += ":" + e.Name
		}
		if e.Kind == rowEnvService && len(e.Declared) > 0 {
			env += ":" + strings.Join(e.Declared, ",")
		}
	}

	var clauses []string
	if c.Run != nil {
		command = checkCodeSpan(checkShellJoin(c.Run.Argv))
		clauses = append(clauses, checkExitClause(c.Expect))
		for _, m := range c.Expect {
			if s := checkMatcherClause(m); s != "" {
				clauses = append(clauses, s)
			}
		}
	} else if strings.TrimSpace(c.Intent) != "" {
		clauses = append(clauses, strings.TrimSpace(c.Intent))
	}
	if c.RiskBearing {
		clauses = append(clauses, checkSpecRiskTag)
	}
	expect = checkEscapePipes(strings.Join(clauses, "; "))
	return class, env, command, expect
}

func checkExitClause(ms []CheckMatcher) string {
	for _, m := range ms {
		if m.Exit != nil && !m.Exit.Malformed && len(m.Exit.Codes) > 0 {
			if len(m.Exit.Codes) == 1 {
				return "exit " + strconv.Itoa(m.Exit.Codes[0])
			}
			parts := make([]string, len(m.Exit.Codes))
			for i, c := range m.Exit.Codes {
				parts[i] = strconv.Itoa(c)
			}
			return "exit one of " + strings.Join(parts, ", ")
		}
	}
	return "exit 0"
}

func checkMatcherClause(m CheckMatcher) string {
	stream := func(name string, s *CheckStreamMatcher) string {
		switch {
		case s.Equals != nil:
			return name + " equals " + strconv.Quote(*s.Equals)
		case s.Regex != nil:
			return name + " matches " + strconv.Quote(*s.Regex)
		case s.Lines != nil && s.Lines.Count != nil:
			return fmt.Sprintf("%s lines %s %d", name, s.Lines.Op, *s.Lines.Count)
		}
		return ""
	}
	switch {
	case m.Stdout != nil:
		return stream("stdout", m.Stdout)
	case m.Stderr != nil:
		return stream("stderr", m.Stderr)
	case m.JSONPath != nil && m.JSONPath.Equals != nil:
		return "jsonpath " + strconv.Quote(m.JSONPath.Expr) + " equals " + strconv.Quote(*m.JSONPath.Equals)
	case m.Digest != nil:
		return "sha256 of " + strconv.Quote(m.Digest.Path) + " is " + m.Digest.SHA256
	case m.CompareTo != nil:
		return m.CompareTo.Stream + " equals the " + m.CompareTo.Stream + " of " + checkCodeSpan(checkShellJoin(m.CompareTo.Argv))
	}
	return ""
}

func checkEscapePipes(s string) string { return strings.ReplaceAll(s, "|", `\|`) }

func checkCodeSpan(s string) string {
	s = checkEscapePipes(s)
	if strings.Contains(s, "`") {
		return "`` " + s + " ``"
	}
	return "`" + s + "`"
}

var checkShellSafeRe = regexp.MustCompile(`^[A-Za-z0-9_@%+=:,./^$-]+$`)

func checkShellJoin(argv []string) string {
	parts := make([]string, len(argv))
	for i, a := range argv {
		if a != "" && checkShellSafeRe.MatchString(a) && !strings.Contains(a, "$") {
			parts[i] = a
		} else {
			parts[i] = "'" + strings.ReplaceAll(a, "'", `'\''`) + "'"
		}
	}
	return strings.Join(parts, " ")
}

// ---- verb -------------------------------------------------------------------

// checks lint exit codes.
const (
	checksLintClean         = 0
	checksLintProblem       = 1
	checksLintUsage         = 2
	checksLintCouldNotCheck = 3
)

// runChecks dispatches `statusgen checks <sub>`; lint is the only sub-verb.
func runChecks(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] != "lint" {
		_, _ = fmt.Fprintln(stderr, "usage: statusgen checks lint [--root DIR] [FILE...]")
		return checksLintUsage
	}
	return runChecksLint(args[1:], stdout, stderr)
}

// runChecksLint is `statusgen checks lint [--root DIR] [FILE…]`. Exit 0 when
// every file is clean, 1 on any problem, 3 when nothing is wrong but a rule
// could not decide (a run with any could-not-check never exits 0), 2 on a
// usage error.
func runChecksLint(args []string, stdout, stderr io.Writer) int {
	fset := flag.NewFlagSet("checks lint", flag.ContinueOnError)
	root := fset.String("root", ".", "repository root: check-images.lock is read here, and with no FILE every docs/streams/*/checks/**/*.yaml under it is linted")
	fset.SetOutput(stderr)
	if err := fset.Parse(args); err != nil {
		return checksLintUsage
	}
	files := fset.Args()
	if len(files) == 0 {
		var err error
		if files, err = checkSpecFilesUnder(*root); err != nil {
			_, _ = fmt.Fprintf(stderr, "checks lint: %s: read: could-not-check: %v\n", *root, err)
			return checksLintCouldNotCheck
		}
	}
	lock := LoadCheckImageLock(*root)
	problems, cnc := 0, 0
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			_, _ = fmt.Fprintf(stdout, "%s: read: could-not-check: %v\n", f, err)
			cnc++
			continue
		}
		idPath := f
		if rel, err := filepath.Rel(*root, f); err == nil && !strings.HasPrefix(rel, "..") {
			idPath = rel
		}
		spec, st, findings := decodeCheckSpec(data)
		if spec != nil {
			findings = append(findings, validateCheckSpec(idPath, spec, st, lock)...)
			if fb, ok := checkRiskBearingBriefFinding(f, spec); ok {
				findings = append(findings, fb)
			}
		}
		sortCheckFindings(findings)
		for _, x := range findings {
			_, _ = fmt.Fprintf(stdout, "%s: %s\n", f, x)
			if x.CouldNotCheck {
				cnc++
			} else {
				problems++
			}
		}
	}
	switch {
	case problems > 0:
		return checksLintProblem
	case cnc > 0:
		return checksLintCouldNotCheck
	}
	_, _ = fmt.Fprintf(stdout, "checks lint: %d file(s) clean\n", len(files))
	return checksLintClean
}

// checkSpecFilesUnder lists docs/streams/*/checks/**/*.yaml under root, sorted.
func checkSpecFilesUnder(root string) ([]string, error) {
	streams, err := filepath.Glob(filepath.Join(root, "docs", "streams", "*", "checks"))
	if err != nil {
		return nil, err
	}
	var files []string
	for _, dir := range streams {
		err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if !d.IsDir() && strings.HasSuffix(p, ".yaml") {
				files = append(files, p)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	sort.Strings(files)
	return files, nil
}

// checkRiskBearingBriefFinding is risk-bearing-brief: a check whose brief
// answers any risk question yes must say risk-bearing: true. The brief is
// <stream dir>/brief-<NN>-*.md beside the check's checks/<NN>/ directory.
func checkRiskBearingBriefFinding(file string, c *CheckSpec) (CheckSpecFinding, bool) {
	cnc := func(format string, a ...any) (CheckSpecFinding, bool) {
		return CheckSpecFinding{Rule: ruleRiskBearingBrief, CouldNotCheck: true, Message: fmt.Sprintf(format, a...)}, true
	}
	if c.RiskBearing {
		return CheckSpecFinding{}, false // already says what the brief could require
	}
	if _, ok := CheckSpecIDForPath(file); !ok {
		return cnc("the file is not under docs/streams/<stream>/checks/<NN>/, so its brief cannot be found")
	}
	numDir := filepath.Dir(file)
	streamDir := filepath.Dir(filepath.Dir(numDir))
	matches, err := filepath.Glob(filepath.Join(streamDir, "brief-"+filepath.Base(numDir)+"-*.md"))
	if err != nil {
		return cnc("%v", err)
	}
	if len(matches) != 1 {
		return cnc("found %d brief files for %s, want exactly one", len(matches), filepath.Join(streamDir, "brief-"+filepath.Base(numDir)+"-*.md"))
	}
	bf, ok, err := parseBriefFile(matches[0])
	if err != nil {
		return cnc("%s: %v", matches[0], err)
	}
	if !ok || bf == nil || len(bf.Risk) == 0 {
		return cnc("%s carries no risk block to read", matches[0])
	}
	if anyRiskYes(bf.Risk) {
		return CheckSpecFinding{Rule: ruleRiskBearingBrief, Message: fmt.Sprintf("%s answers a risk question yes, so this check must say risk-bearing: true", matches[0])}, true
	}
	return CheckSpecFinding{}, false
}
