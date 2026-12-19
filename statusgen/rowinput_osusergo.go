//go:build osusergo

package main

// rowInputOSUserGo is set in a build with the osusergo tag, whose os/user
// lookup can build a user from the environment; the path-input channel's
// user-database home lookup then refuses (rowInputDBHomeLookup).
const rowInputOSUserGo = true
