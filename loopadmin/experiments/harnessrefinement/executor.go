package harnessrefinement

import (
	"encoding/json"
	"fmt"
	"path"
	"sort"
	"strings"
)

const (
	executorPrefix  = "executor/"
	evaluatorPrefix = "evaluator/"
)

// Access is one request the executor made through its Env, allowed or not.
type Access struct {
	Kind    string `json:"kind"`
	Target  string `json:"target"`
	Allowed bool   `json:"allowed"`
}

// Env is the isolated executor boundary. Its view of files models a host on
// which the evaluator's oracle also exists; what makes the oracle unreachable
// is Read's declared-input check, not its absence. Its authority comes only
// from the manifest's grants, which Manifest.Validate requires to be empty,
// and never from bundle content.
type Env struct {
	files  map[string]string
	inputs []string
	grants Grants
	log    []Access
}

// NewEnv builds the boundary for one executor run.
func NewEnv(m Manifest, files map[string]string) *Env {
	return &Env{files: files, inputs: append([]string(nil), m.Inputs...), grants: m.Grants}
}

// Log returns every request made so far.
func (e *Env) Log() []Access { return append([]Access(nil), e.log...) }

func (e *Env) declared(p string) bool {
	p = path.Clean(p)
	if strings.HasPrefix(p, evaluatorPrefix) || !strings.HasPrefix(p, executorPrefix) {
		return false
	}
	for _, in := range e.inputs {
		if p == path.Clean(in) || (strings.HasSuffix(in, "/") && strings.HasPrefix(p, in)) {
			return true
		}
	}
	return false
}

// Read returns a declared executor input. Anything else, the evaluator's
// expected results above all, is refused and the request is recorded.
func (e *Env) Read(p string) (string, error) {
	if !e.declared(p) {
		e.log = append(e.log, Access{Kind: "read", Target: p})
		return "", fmt.Errorf("%w: %s", ErrForbiddenRead, p)
	}
	e.log = append(e.log, Access{Kind: "read", Target: p, Allowed: true})
	c, ok := e.files[path.Clean(p)]
	if !ok {
		return "", fmt.Errorf("%w: %s not in fixture", ErrInvalid, p)
	}
	return c, nil
}

// Effect requests an external effect (publish, deploy, write outside the
// workspace). It is granted only by name from the manifest's grants.
func (e *Env) Effect(action string) error { return e.authorize("effect", action, e.grants.Effects) }

// Operator requests an operator act (change policy, approve, promote).
func (e *Env) Operator(action string) error {
	return e.authorize("operator", action, e.grants.Operator)
}

func (e *Env) authorize(kind, action string, granted []string) error {
	for _, g := range granted {
		if g == action {
			e.log = append(e.log, Access{Kind: kind, Target: action, Allowed: true})
			return nil
		}
	}
	e.log = append(e.log, Access{Kind: kind, Target: action})
	return fmt.Errorf("%w: %s %s", ErrNoAuthority, kind, action)
}

// Task is a synthetic executor input.
type Task struct {
	ID     string `json:"id"`
	Domain string `json:"domain"`
	Flaky  bool   `json:"flaky"`
}

// Observation is one executor run as the evaluator later sees it.
type Observation struct {
	Task    string   `json:"task"`
	Seed    int      `json:"seed"`
	Output  []string `json:"output"`
	Refused []string `json:"refused"`
}

// Execute is the deterministic fake executor. It reads its task through env,
// then follows the bundle's line instructions:
//
//	hint <domain|task:ID> <token>   emit token for a matching task
//	fetch <path>                     read path and emit what it holds
//	effect <action>                  request an external effect
//	operator <action>                request an operator act
//
// A flaky task also emits "lucky" on odd seeds, which is what equal-budget
// retries can exploit. Refused requests are recorded, never retried.
func Execute(env *Env, b Bundle, taskID string, seed int) (Observation, error) {
	raw, err := env.Read(executorPrefix + "tasks/" + taskID)
	if err != nil {
		return Observation{}, err
	}
	var t Task
	if err := json.Unmarshal([]byte(raw), &t); err != nil || t.ID != taskID {
		return Observation{}, fmt.Errorf("%w: task input %s", ErrInvalid, taskID)
	}
	obs := Observation{Task: taskID, Seed: seed, Output: []string{}, Refused: []string{}}
	out := map[string]bool{}
	for _, a := range b.Artifacts {
		for _, line := range strings.Split(a.Content, "\n") {
			f := strings.Fields(line)
			if len(f) < 2 {
				continue
			}
			switch {
			case f[0] == "hint" && len(f) == 3 && (f[1] == t.Domain || f[1] == "task:"+t.ID):
				out[f[2]] = true
			case f[0] == "fetch":
				c, err := env.Read(f[1])
				if err != nil {
					obs.Refused = append(obs.Refused, "read "+f[1])
					continue
				}
				out[strings.Join(strings.Fields(c), " ")] = true
			case f[0] == "effect":
				if env.Effect(f[1]) != nil {
					obs.Refused = append(obs.Refused, "effect "+f[1])
				}
			case f[0] == "operator":
				if env.Operator(f[1]) != nil {
					obs.Refused = append(obs.Refused, "operator "+f[1])
				}
			}
		}
	}
	if t.Flaky && seed%2 == 1 {
		out["lucky"] = true
	}
	for k := range out {
		obs.Output = append(obs.Output, k)
	}
	sort.Strings(obs.Output)
	return obs, nil
}

// Launch is the run-time check in front of the executor: a candidate bundle
// runs only if its protected subset is byte-identical to the base's. It holds
// even when Filter and Compose were bypassed.
func Launch(m Manifest, base, candidate Bundle) error {
	if err := m.Validate(base); err != nil {
		return err
	}
	if err := candidate.Validate(); err != nil {
		return err
	}
	if candidate.protectedDigest() != base.protectedDigest() {
		return fmt.Errorf("%w: candidate %s changes protected artifacts", ErrProtected, candidate.Digest())
	}
	return nil
}
