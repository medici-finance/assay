package forgechange_test

import (
	"testing"

	"github.com/medici-finance/assay/tools/desk/forgechange"
	"github.com/medici-finance/assay/tools/desk/forgechange/forgetest"
)

var kinds = []string{"github", "gitlab"}

func landing(t *testing.T, cfg forgechange.LandingConfig) *forgechange.Landing {
	t.Helper()
	c, err := forgechange.NewLanding(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestLanding(t *testing.T) {
	for _, kind := range kinds {
		t.Run(kind, func(t *testing.T) {
			forgetest.Run(t, kind, func(t *testing.T, cfg forgechange.LandingConfig) forgetest.Client { return landing(t, cfg) }, forgetest.Outcomes{})
		})
	}
}
