// Planted fixture for TestRowInputToolReads: a prefix match whose prefix is
// a shorter prefix of the namespace. Never built (testdata/).
package reads

import (
	"os"
	"strings"
)

func prefixRead() []string {
	var out []string
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "ASSAY_IN") {
			out = append(out, kv)
		}
	}
	return out
}
