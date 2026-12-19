//go:build osusergo

package main

// rowInputOSUserGo is set in a build with the osusergo tag, whose os/user
// lookup reads /etc/passwd alone, not the system's directory services; the
// path-input channel's user-database home lookup then refuses
// (rowInputDBHomeLookup).
const rowInputOSUserGo = true
