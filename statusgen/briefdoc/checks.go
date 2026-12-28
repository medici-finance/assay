package briefdoc

import (
	"gopkg.in/yaml.v3"

	"github.com/medici-finance/assay/statusgen/fact"
)

// Checks reads the checks a brief states in its frontmatter, from its text alone. ok is false when
// it states none there: then its checks are the rows of its Verify table.
func Checks(content string) (checks []fact.Check, ok bool, err error) {
	front, _, err := Split(content)
	if err != nil {
		return nil, false, err
	}
	var meta map[string]any
	if err := yaml.Unmarshal([]byte(front), &meta); err != nil {
		return nil, false, err
	}
	checks, err = fact.DecodeChecks(meta["checks"])
	return checks, meta["checks"] != nil, err
}
