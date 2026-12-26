package trust

import (
	"fmt"
	"regexp"
	"strings"
)

// StrongModelsKey lists the models whose word counts on a brief that carries a risk. Only the owner
// sets it: in the roster, and for the jobs in the repository's variables.
const StrongModelsKey = "ASSAY_STRONG_MODELS"

var modelNameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._:/@+\[\]-]*$`)

// Models are the names of the strong ones, in lower case.
type Models []string

// StrongModels reads the key's value. An entry that is no plain name, a pattern above all, counts
// for nothing and is a problem; the others stay.
func StrongModels(raw string) (Models, []string) {
	var out Models
	var problems []string
	for _, e := range SplitList(raw) {
		switch name := strings.ToLower(e); {
		case !modelNameRe.MatchString(name):
			problems = append(problems, fmt.Sprintf("%s: %q is not the exact name of a model", StrongModelsKey, e))
		case out.Has(name):
			problems = append(problems, fmt.Sprintf("%s: %q stands there twice", StrongModelsKey, e))
		default:
			out = append(out, name)
		}
	}
	return out, problems
}

// Has compares whole names.
func (m Models) Has(name string) bool {
	name = strings.ToLower(strings.TrimSpace(name))
	for _, one := range m {
		if one == name {
			return true
		}
	}
	return false
}

// Missing says why a model does not count as strong and who can change that.
func (m Models) Missing(name string) string {
	where := "in the roster file, and in the repository's Actions variables for the jobs; no agent may change it"
	if len(m) == 0 {
		return fmt.Sprintf("no model counts as strong, because %s is not set; the owner sets it %s", StrongModelsKey, where)
	}
	return fmt.Sprintf("the model %q does not count as strong; the owner can add it to %s %s", name, StrongModelsKey, where)
}
