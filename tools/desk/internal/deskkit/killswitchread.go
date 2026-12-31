package deskkit

// WouldStop reports whether Guard would refuse a verb now, or could not tell. Unlike
// Guard it writes nothing: writeguard asks it before it relies on a desktoken run that
// has not happened yet.
func WouldStop() bool {
	for _, state := range []func() (bool, string, error){killSwitchState, stopFlagState, runStopState, heartbeatState} {
		if armed, _, err := state(); armed || err != nil {
			return true
		}
	}
	return false
}
