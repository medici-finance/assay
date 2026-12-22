//go:build !osusergo

package main

// rowInputOSUserGo is unset in a build without the osusergo tag
// (rowinput_osusergo.go).
const rowInputOSUserGo = false
