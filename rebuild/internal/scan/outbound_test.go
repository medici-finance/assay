package scan

import (
	"errors"
	"testing"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

func TestSecretRule(t *testing.T) {
	if rule, line, f := secretRule(errors.New("refused: x")); rule != "secret.unclassified" || line != 1 || f != nil {
		t.Errorf("%s, %d, %v", rule, line, f)
	}
	err := kit.RefusedFinding("refused: x", &kit.ScanFinding{Rule: "github-token", Line: 7})
	if rule, line, f := secretRule(err); rule != "secret.github-token" || line != 7 || f == nil {
		t.Errorf("%s, %d, %v", rule, line, f)
	}
}
