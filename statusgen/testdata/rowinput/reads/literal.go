// Planted fixture for TestRowInputToolReads: a literal read of the
// path-input namespace. Never built (testdata/).
package reads

import "os"

func literalRead() string {
	return os.Getenv("ASSAY_INPUT_FIXTURE_DIR")
}
