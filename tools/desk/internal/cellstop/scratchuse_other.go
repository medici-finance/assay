//go:build !darwin && !linux

package cellstop

import (
	"context"
	"errors"
)

// ScratchHolders cannot answer here, which is could-not-check and never an empty answer.
func ScratchHolders(context.Context) (ScratchUse, error) {
	return ScratchUse{}, errors.New("process inspection requires macOS or Linux")
}
