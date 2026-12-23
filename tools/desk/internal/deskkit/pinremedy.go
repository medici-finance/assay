package deskkit

import "strings"

// PinRemedy is the remedy for an installed release that a caller found to differ from its
// pin. reinstall is the caller's own "install the pinned release" text, and it is returned
// only when the install provably lags the pin. An install ahead of the pin is told to move
// the pin, and two values CompareReleaseTags cannot order are handed no remedy that picks a
// side. root is the repo holding the pin; "" leaves it out of the re-pin command.
func PinRemedy(installed, pin, root, reinstall string) string {
	order, ok := CompareReleaseTags(installed, pin)
	switch {
	case !ok:
		return "the two have no release order, so neither is established as the newer one: " +
			"find out which is intended before changing the install or the pin"
	case order < 0:
		return reinstall
	case order > 0:
		bare := installed[strings.LastIndex(installed, "/")+1:]
		if root != "" {
			root = " --root " + ShellQuote(root)
		}
		return "the install is ahead of the pin, so the pin is the stale side: re-pin to " + bare +
			" (upgrade-assay" + root + " --to " + bare + " --fetch), never reinstall the older release"
	}
	return "both name the same release, so there is nothing to reinstall"
}
