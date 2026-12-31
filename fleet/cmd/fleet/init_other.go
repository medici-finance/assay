//go:build !unix

package main

// asInit is for PID 1 of a container, which only the Linux build is.
func asInit() int { return 1 }
