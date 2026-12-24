package change

import (
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/workref"
)

// TrailerAbsentAppAnomaly reports a pull request that a role's App opened without any link trailer. A body whose trailers
// do not parse is somebody else's to refuse.
func TrailerAbsentAppAnomaly(author, body string) bool {
	if !kit.AuthorIsRoleApp(author) {
		return false
	}
	ts, err := workref.ParseTrailers(body)
	return err == nil && len(ts) == 0
}
