package evaluation

import (
	"regexp"
)

// Reference-grammar (§3.3) recognizers. The grammar is hierarchical and
// elision-based; each form below is one legal shape a ref may take. They are
// the single definition: the statusgen lint validates refs with the same
// expressions.
var (
	// <stream>/<NN>  — in-repo brief.
	RefInRepoBriefRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*/[0-9]+[a-z]?$`)
)
