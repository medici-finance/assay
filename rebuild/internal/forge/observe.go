package forge

import (
	"net/http"

	"github.com/medici-finance/assay/rebuild/internal/perfrec"
)

// ObserveAuth is a client whose requests are counted as authentication in the performance record.
func ObserveAuth(c *http.Client, ctx perfrec.Context, s *perfrec.Session) *http.Client { return c }
