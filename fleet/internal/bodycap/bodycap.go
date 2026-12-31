// Package bodycap reads HTTP bodies with a limit on their size.
package bodycap

import (
	"fmt"
	"io"
)

// ReadForgeBodyUpTo reads body to its end and refuses one over limit bytes, returning none of it: a cut-off body can still
// parse, as an answer nobody gave. what names the request in the error. A read error comes back with what arrived before it.
// The name is the one tools/desk uses, so that the repository's check of body reads sees misuse here too.
func ReadForgeBodyUpTo(body io.Reader, what string, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(body, limit+1))
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("%s: body is over %d bytes", what, limit)
	}
	return data, err
}
