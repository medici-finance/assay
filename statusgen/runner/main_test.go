package runner

import (
	"fmt"
	"os"
	"testing"

	"github.com/medici-finance/assay/statusgen/internal/sandboxtest"
)

func TestMain(m *testing.M) {
	if err := sandboxtest.ShowGo(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(m.Run())
}
