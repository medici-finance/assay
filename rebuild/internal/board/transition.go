package board

import (
	"errors"
	"fmt"
	"strings"
)

// An Acceptance-Transition line records an approved change of the acceptance table after its delivery.

func transitionLinks(run string) (links []string, err error) {
	for _, m := range markers(run, transitionMark) {
		if f := strings.Fields(m.text); len(f) > 1 && strings.HasPrefix(f[1], "link") {
			gap("acceptance transition chains")
		}
	}
	return nil, nil
}

func (h *tableHistory) transition(run string, at coordinates, baseline, delivered string, links []string) (string, error) {
	gap("acceptance transitions")
	return "", errors.New(fmt.Sprint())
}
