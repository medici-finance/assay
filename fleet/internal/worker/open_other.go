//go:build !unix

package worker

// noWaitNoLink is nothing here: a worker runs on Linux only (harden), and this lets the module build elsewhere.
const noWaitNoLink = 0
