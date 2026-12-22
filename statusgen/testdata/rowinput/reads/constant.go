// Planted fixture for TestRowInputToolReads: a read through a named constant
// built by concatenation, so no single literal starts with the namespace.
// Never built (testdata/).
package reads

import "os"

const (
	nsHead  = "ASSAY_"
	inputNS = nsHead + "INPUT_"
	planted = inputNS + "FIXTURE_DIR"
)

func constantRead() string {
	return os.Getenv(planted)
}
