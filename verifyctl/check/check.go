// Package check reads, validates, identifies and evaluates typed checks. It is the
// controller's own copy of the authoring lint, so a bad spec never starts a pod.
package check

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/deskcore/verdict"
	"k8s.io/apimachinery/pkg/api/resource"
	"k8s.io/client-go/util/jsonpath"
	"sigs.k8s.io/yaml"

	"github.com/medici-finance/assay/verifyctl/api/v1alpha1"
	"github.com/medici-finance/assay/verifyctl/credit"
)

// MaxOutput is the most output a check may print. Matchers never see a cut-off log.
const MaxOutput = 4 << 20

// MaxTimeout bounds run.timeout.
const MaxTimeout = time.Hour

// MaxResources bounds run.resources. It is what the tenant layer's LimitRange allows one container.
var MaxResources = map[string]resource.Quantity{"cpu": resource.MustParse("4"), "memory": resource.MustParse("8Gi")}

var (
	repoRE   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*/[A-Za-z0-9][A-Za-z0-9._-]*$`)
	pathRE   = regexp.MustCompile(`^/src/[A-Za-z0-9_][A-Za-z0-9._-]*$`)
	commitRE = regexp.MustCompile(`^[0-9a-f]{40}$`)
	imageRE  = regexp.MustCompile(`^[^@\s]+@sha256:[0-9a-f]{64}$`)
	envRE    = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	linesRE  = regexp.MustCompile(`^(>=|<=)?([0-9]+)$`)
	digestRE = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
	nameRE   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
	lastInt  = regexp.MustCompile(`([0-9]+)[^0-9]*$`)
	// anchoredRE is a -run pattern whose every part is anchored. go test splits it at each
	// "|" and "/" that is not in brackets, so ^A|B$ would also run TestAB and TestXB.
	anchoredRE = regexp.MustCompile(`^\^(?:[^()|/]|\([^()]*\))*\$(?:[|/]\^(?:[^()|/]|\([^()]*\))*\$)*$`)
	deliveryRE = regexp.MustCompile(`\$\{?DELIVERY_(BASE|HEAD)\b`)
)

// Parse reads a check spec. An unknown field is an error, so an assertion this
// controller cannot evaluate is refused instead of skipped.
func Parse(data []byte) (v1alpha1.Check, error) {
	var c v1alpha1.Check
	err := yaml.UnmarshalStrict(data, &c)
	return c, err
}

func canonicalDigest(v any) (string, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	canon, err := verdict.CanonicalizeJSON(raw)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(canon)
	return hex.EncodeToString(sum[:]), nil
}

// Digest is the spec digest that ties records to one exact check.
func Digest(c v1alpha1.Check) (string, error) {
	d, err := canonicalDigest(c)
	return "sha256:" + d, err
}

// Name is the run's deterministic object name: the same check, inputs, purpose and
// attempt always give the same name, so a second submission is AlreadyExists.
func Name(s v1alpha1.VerifyRunSpec) (string, error) {
	d, err := canonicalDigest(map[string]any{
		"specDigest": s.SpecDigest, "image": s.Image, "sources": s.Sources,
		"delivery": s.Delivery, "purpose": s.Purpose, "attempt": s.Attempt,
	})
	if err != nil {
		return "", err
	}
	return "vr-" + d[:24], nil
}

// Validate returns every reason the run may not start.
func Validate(name string, s v1alpha1.VerifyRunSpec) error {
	var errs []error
	bad := func(format string, a ...any) { errs = append(errs, fmt.Errorf(format, a...)) }
	c := s.Check

	if d, err := Digest(c); err != nil || d != s.SpecDigest {
		bad("specDigest does not match the check")
	}
	if n, err := Name(s); err != nil || n != name {
		bad("the run's name is not the hash of its inputs")
	}
	if c.APIVersion != v1alpha1.CheckAPIVersion {
		bad("apiVersion %q is not %s", c.APIVersion, v1alpha1.CheckAPIVersion)
	}
	if c.ID == "" {
		bad("id is empty")
	}
	if !digestRE.MatchString(c.RowDigest) {
		bad("row-digest %q is not sha256:<64 hex digits>", c.RowDigest)
	}
	if _, row, _ := strings.Cut(c.ID, "#"); c.ConvertedFrom != "" && !strings.HasSuffix(c.ConvertedFrom, "#"+row+"@"+c.RowDigest) {
		bad("converted-from %q does not end in the row and row-digest of the check", c.ConvertedFrom)
	}
	if c.Lane != "offline" {
		bad("lane %q is not offline", c.Lane)
	}
	if len(c.Credentials) > 0 {
		bad("an offline check may not name credentials")
	}
	if !imageRE.MatchString(s.Image) {
		bad("image is not pinned by digest")
	}
	if !slices.Contains(credit.Purposes, s.Purpose) {
		bad("unknown purpose %q", s.Purpose)
	}
	switch c.Discriminates {
	case "base":
		if c.GuardReason != "" {
			bad("guardReason is set on a check that discriminates against the base")
		}
	case "guard":
		if strings.TrimSpace(c.GuardReason) == "" {
			bad("a guard check needs a guardReason")
		}
		if s.Purpose.AtBase() {
			bad("a guard check has no base run")
		}
	default:
		bad("discriminates %q is not base or guard", c.Discriminates)
	}
	for _, e := range []error{validateSources(s), validateFixtures(c.Fixtures), validateRun(c), validateOutput(c.Expect.Output)} {
		if e != nil {
			errs = append(errs, e)
		}
	}
	return errors.Join(errs...)
}

func validateSources(s v1alpha1.VerifyRunSpec) error {
	var errs []error
	bad := func(format string, a ...any) { errs = append(errs, fmt.Errorf(format, a...)) }
	c := s.Check
	if len(c.Sources) == 0 || len(s.Sources) != len(c.Sources) {
		return errors.New("every declared source needs exactly one commit")
	}
	if c.Sources[0].At != "subject" {
		bad("the first source must be the subject")
	}
	paths := map[string]bool{}
	for i, src := range c.Sources {
		if !repoRE.MatchString(src.Repo) || src.Repo != s.Sources[i].Repo {
			bad("source %d: repo %q is malformed or has no commit", i, src.Repo)
		}
		if !commitRE.MatchString(s.Sources[i].Commit) {
			bad("source %d: commit is not a full sha", i)
		}
		if !pathRE.MatchString(src.Path) || paths[src.Path] {
			bad("source %d: path %q is malformed or used twice", i, src.Path)
		}
		paths[src.Path] = true
		pin, pinned := strings.CutPrefix(src.At, "pin:")
		if i > 0 && src.At != "main" && (!pinned || !clean(pin)) {
			bad("source %d: at %q is not main or pin:<file>", i, src.At)
		}
		for _, m := range src.Modules {
			if !clean(m) {
				bad("source %d: module directory %q is not a clean relative path", i, m)
			}
		}
	}
	d, at := s.Delivery, s.Sources[0].Commit
	if !commitRE.MatchString(d.Head) || d.Base != "" && !commitRE.MatchString(d.Base) {
		bad("delivery base and head must be full shas")
	}
	if d.Base == "" && (c.ConvertedFrom == "" || s.Purpose.AtBase()) {
		bad("the delivery base is missing")
	}
	if s.Purpose.AtBase() && at != d.Base {
		bad("a %s run must check out the delivery base", s.Purpose)
	}
	if s.Purpose == credit.PremergeHead && at != d.Head {
		bad("a premerge-head run must check out the delivery head")
	}
	return errors.Join(errs...)
}

// clean reports whether p is a relative path that stays inside its repository.
func clean(p string) bool {
	return p != "" && !path.IsAbs(p) && path.Clean(p) == p && p != ".." && !strings.HasPrefix(p, "../")
}

func validateFixtures(fixtures []v1alpha1.Fixture) error {
	var errs []error
	seen := map[string]bool{}
	for _, f := range fixtures {
		if !nameRE.MatchString(f.Name) || seen[f.Name] {
			errs = append(errs, fmt.Errorf("fixture name %q is malformed or used twice", f.Name))
		}
		seen[f.Name] = true
		if p, ok := strings.CutPrefix(f.Ref, "git:"); !ok || !clean(p) || p == "." {
			errs = append(errs, fmt.Errorf("fixture %q: ref %q is not git:<path>, the only kind this controller can fetch", f.Name, f.Ref))
		}
	}
	return errors.Join(errs...)
}

// launchers start the program that their arguments name.
var launchers = regexp.MustCompile(`^(env|busybox|toybox|timeout|nice|ionice|nohup|setsid|stdbuf|xargs|unshare|chroot|flock|taskset|time|script|sudo)$`)

// interpreters gives, for each program that can take its code as an argument, the option
// that does so, and the options whose value is the argument after them.
var interpreters = []struct{ name, code, valued *regexp.Regexp }{
	{regexp.MustCompile(`^(ba|da|a|z|k|mk|fi)?sh$`), regexp.MustCompile(`^(-[^-]*c|--command)`), regexp.MustCompile(`^([-+][A-Za-z]*[oO]|--rcfile|--init-file)$`)},
	{regexp.MustCompile(`^pwsh$`), regexp.MustCompile(`(?i)^--?(c|e)`), regexp.MustCompile(`^$`)},
	{regexp.MustCompile(`^(python|pypy)[0-9.]*$`), regexp.MustCompile(`^-[^-mWX]*c`), regexp.MustCompile(`^(-[A-Za-z]*[WX]|--check-hash-based-pycs)$`)},
	{regexp.MustCompile(`^(perl|ruby)[0-9.]*$`), regexp.MustCompile(`^-[^-ICMmr]*[eE]`), regexp.MustCompile(`^-[ICr]$`)},
	{regexp.MustCompile(`^node(js)?$`), regexp.MustCompile(`^(-[^-r]*[ep]|--eval|--print)`), regexp.MustCompile(`^(-r|-C|--require|--import|--conditions)$`)},
}

// Inline reports whether argv is more than one plain program and its arguments: it starts
// the program through another one, or an argument of it is code. The search covers every
// argument, because find -exec and others start programs too. It makes such a check visible;
// it is no sandbox.
func Inline(argv []string) bool {
	if launchers.MatchString(path.Base(argv[0])) {
		return true
	}
	for i, program := range argv {
		for _, in := range interpreters {
			if in.name.MatchString(path.Base(program)) && takesCode(argv[i+1:], in.code, in.valued) {
				return true
			}
		}
	}
	return false
}

func takesCode(args []string, code, valued *regexp.Regexp) bool {
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case code.MatchString(a):
			return true
		case valued.MatchString(a):
			i++
		case !strings.HasPrefix(a, "-") && !strings.HasPrefix(a, "+"):
			return false
		}
	}
	return false
}

func validateRun(c v1alpha1.Check) error {
	var errs []error
	bad := func(format string, a ...any) { errs = append(errs, fmt.Errorf(format, a...)) }
	argv := c.Run.Argv
	if len(argv) == 0 || argv[0] == "" {
		return errors.New("argv is empty")
	}
	if Inline(argv) && !c.Run.Shell {
		bad("a command that is code, or that starts another program, needs shell: true")
	}
	if c.Discriminates != "guard" && usesDelivery(c) {
		bad("DELIVERY_BASE and DELIVERY_HEAD are given to guard checks only: at the base such a check fails because its commits are not there yet, which proves nothing")
	}
	if path.Base(argv[0]) == "go" && slices.Contains(argv[1:], "test") {
		run := ""
		for i, a := range argv {
			for _, f := range []string{"-run", "--run", "-test.run", "--test.run"} {
				if a == f && i+1 < len(argv) {
					run = argv[i+1]
				} else if v, ok := strings.CutPrefix(a, f+"="); ok {
					run = v
				}
			}
		}
		if !anchoredRE.MatchString(run) {
			bad("go test needs an anchored -run: every alternative and every part between slashes starts with ^ and ends with $")
		}
		if o := c.Expect.Output; o == nil || o.Regex == "" && len(o.Contains) == 0 {
			bad("go test exits 0 when -run matches nothing, so it needs an expect.output regex or contains")
		}
	}
	if t := c.Run.Timeout.Duration; t <= 0 || t > MaxTimeout {
		bad("timeout must be over 0 and at most %s", MaxTimeout)
	}
	for k := range c.Run.Env {
		if !envRE.MatchString(k) || strings.HasPrefix(k, "DELIVERY_") {
			bad("env name %q is malformed or reserved", k)
		}
	}
	for k, v := range c.Run.Resources {
		most, known := MaxResources[k]
		if q, err := resource.ParseQuantity(v); err != nil || !known || q.Sign() <= 0 || q.Cmp(most) > 0 {
			bad("resource %s=%q is not a cpu quantity up to %s or a memory quantity up to %s", k, v, quantity("cpu"), quantity("memory"))
		}
	}
	return errors.Join(errs...)
}

func quantity(name string) string { q := MaxResources[name]; return q.String() }

// usesDelivery reports whether a command of the check names the delivery's commits.
func usesDelivery(c v1alpha1.Check) bool {
	words := slices.Clone(c.Run.Argv)
	for _, v := range c.Run.Env {
		words = append(words, v)
	}
	if o := c.Expect.Output; o != nil && o.CompareTo != nil {
		words = append(words, o.CompareTo.Argv...)
	}
	return slices.ContainsFunc(words, deliveryRE.MatchString)
}

func validateOutput(o *v1alpha1.OutputMatch) error {
	if o == nil {
		return nil
	}
	if reflect.ValueOf(*o).IsZero() {
		return errors.New("expect.output has no matcher")
	}
	var errs []error
	bad := func(format string, a ...any) { errs = append(errs, fmt.Errorf("expect.output."+format, a...)) }
	if _, err := regexp.Compile("(?m)" + o.Regex); err != nil {
		bad("regex: %w", err)
	}
	if o.Lines != "" && !linesRE.MatchString(o.Lines) {
		bad("lines %q is not a count", o.Lines)
	}
	if o.Number != "" && !linesRE.MatchString(o.Number) {
		bad("number %q is not a bound", o.Number)
	}
	if slices.Contains(o.Contains, "") || slices.Contains(o.Absent, "") {
		bad("contains and absent may not hold an empty string")
	}
	if o.Digest != "" && !digestRE.MatchString(o.Digest) {
		bad("digest %q is not sha256:<hex>", o.Digest)
	}
	for _, j := range o.JSONPath {
		if err := jsonpath.New("").Parse(j.Path); err != nil || !strings.HasPrefix(j.Path, "{") {
			bad("jsonpath %q is not a {...} template: %v", j.Path, err)
		}
		if strings.Contains(j.Path, "?(") {
			bad("jsonpath %q: filters are not supported", j.Path)
		}
	}
	if c := o.CompareTo; c != nil {
		if len(c.Argv) == 0 || c.Argv[0] == "" {
			bad("compare_to: argv is empty")
		} else if Inline(c.Argv) && !c.Shell {
			bad("compare_to: a command that is code, or that starts another program, needs shell: true")
		}
	}
	return errors.Join(errs...)
}

// Match is the result of one matcher.
type Match struct {
	Matcher string `json:"matcher"`
	OK      bool   `json:"ok"`
}

// Derived is what a finished compare_to command gave.
type Derived struct {
	Exit   int32
	Output []byte
}

// Evaluate applies every assertion to what the kubelet reported. The spec must be
// valid. derived is the result of expect.output.compare_to, nil if there is none.
func Evaluate(e v1alpha1.Expect, exit int32, output []byte, derived *Derived) (ok bool, matches []Match) {
	matches = []Match{{"exit", exit == e.Exit}}
	if o := e.Output; o != nil {
		text := strings.TrimSuffix(string(output), "\n")
		if o.Equals != nil {
			matches = append(matches, Match{"output.equals", text == strings.TrimSuffix(*o.Equals, "\n")})
		}
		if o.Regex != "" {
			re, err := regexp.Compile("(?m)" + o.Regex)
			matches = append(matches, Match{"output.regex", err == nil && re.MatchString(text)})
		}
		if o.Lines != "" {
			got := 0
			if text != "" {
				got = strings.Count(text, "\n") + 1
			}
			matches = append(matches, Match{"output.lines", countOK(o.Lines, got)})
		}
		if o.Number != "" {
			lines := strings.Split(strings.TrimSpace(text), "\n")
			m := lastInt.FindStringSubmatch(lines[len(lines)-1])
			found := false
			if m != nil {
				n, err := strconv.Atoi(m[1])
				found = err == nil && countOK(o.Number, n)
			}
			matches = append(matches, Match{"output.number", found})
		}
		for _, s := range o.Contains {
			matches = append(matches, Match{"output.contains", strings.Contains(text, s)})
		}
		for _, s := range o.Absent {
			matches = append(matches, Match{"output.absent", !strings.Contains(text, s)})
		}
		if o.Digest != "" {
			sum := sha256.Sum256(output)
			matches = append(matches, Match{"output.digest", o.Digest == "sha256:"+hex.EncodeToString(sum[:])})
		}
		for _, j := range o.JSONPath {
			got, err := jsonValue(output, j.Path)
			matches = append(matches, Match{"output.jsonpath", err == nil && got == j.Equals})
		}
		if o.CompareTo != nil {
			// An empty derived value would make two silent failures look equal.
			same := false
			if derived != nil && derived.Exit == 0 {
				want := strings.TrimSuffix(string(derived.Output), "\n")
				same = want != "" && text == want
			}
			matches = append(matches, Match{"output.compare_to", same})
		}
	}
	ok = !slices.ContainsFunc(matches, func(m Match) bool { return !m.OK })
	return ok, matches
}

// jsonValue reads the one value path selects in a one-document JSON output.
func jsonValue(output []byte, path string) (string, error) {
	dec := json.NewDecoder(bytes.NewReader(output))
	dec.UseNumber() // a float64 would round large integers
	var doc any
	if err := dec.Decode(&doc); err != nil {
		return "", err
	}
	if _, err := dec.Token(); err != io.EOF {
		return "", errors.New("the output is more than one JSON document")
	}
	p := jsonpath.New("")
	if err := p.Parse(path); err != nil {
		return "", err
	}
	res, err := p.FindResults(doc)
	if err != nil {
		return "", err
	}
	if len(res) != 1 || len(res[0]) != 1 {
		return "", errors.New("the path does not select exactly one value")
	}
	v := res[0][0].Interface()
	if s, ok := v.(string); ok {
		return s, nil
	}
	raw, err := json.Marshal(v)
	return string(raw), err
}

func countOK(want string, got int) bool {
	m := linesRE.FindStringSubmatch(want)
	if m == nil {
		return false
	}
	n, err := strconv.Atoi(m[2])
	if err != nil {
		return false
	}
	switch m[1] {
	case ">=":
		return got >= n
	case "<=":
		return got <= n
	}
	return got == n
}
