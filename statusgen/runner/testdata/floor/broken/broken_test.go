// Package broken does not build.
package broken

import "testing"

func TestRefused(t *testing.T) { t.Fatal("ASSAY_TEST_SANDBOX=required: ", missing) }
