package needs

import (
	"slices"

	"github.com/medici-finance/assay/statusgen/fact"
)

var places = map[string]string{"cluster": Cluster, "service": Database}

// Place is what a check of this class, or one that is for this kind of place, needs; "" for nothing.
func Place(kind string) string { return places[kind] }

// Own is what c needs by its class and by the place it is for, whether it says so or not.
func Own(c fact.Check) (own []string) {
	place, _ := fact.ParseEnv(c.Env)
	for _, by := range []string{c.Class, place.Kind} {
		if thing := places[by]; thing != "" {
			own = append(own, thing)
		}
	}
	return own
}

// Uses are the things c is given if the operator grants them. A rule about one of them asks here,
// since a class only says where a check runs.
func Uses(c fact.Check) []string {
	uses := slices.Clone(c.Needs)
	for _, own := range Own(c) {
		if !slices.Contains(uses, own) {
			uses = append(uses, own)
		}
	}
	return uses
}
