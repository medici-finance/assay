// Package ownfile asks who can change a file, so that a list of trusted people or an installed program is not taken from
// somebody else.
package ownfile

import "errors"

// ErrUnverified says that owners read here may be remapped, so none can be trusted.
var ErrUnverified = errors.New("could-not-check")
