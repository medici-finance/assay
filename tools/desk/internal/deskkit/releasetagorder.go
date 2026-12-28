package deskkit

import (
	"cmp"
	"strings"
)

// CompareReleaseTags orders two release tags: -1 when a is the older release, 0 when both name
// the same one, +1 when a is the newer. An optional `<artifact>/` prefix is ignored, as in
// SameReleaseTag. ok is false, and the order meaningless, unless BOTH tags match the pin grammar
// (artifactTagPattern: `vX.Y.Z`, no leading zeros): an empty or `dev` stamp, a hotfix tag, build
// metadata and a pre-release have no place in the release order, and a caller must say so rather
// than guess one.
func CompareReleaseTags(a, b string) (order int, ok bool) {
	av, bv := artifactTagPattern.FindStringSubmatch(a), artifactTagPattern.FindStringSubmatch(b)
	if av == nil || bv == nil {
		return 0, false
	}
	// Groups 2-4 are X, Y and Z. With no leading zeros the longer number is the larger one and
	// equal lengths order as text, so no field can overflow an integer.
	for i := 2; i <= 4; i++ {
		if c := cmp.Or(cmp.Compare(len(av[i]), len(bv[i])), strings.Compare(av[i], bv[i])); c != 0 {
			return c, true
		}
	}
	return 0, true
}
