// Package procstate answers whether processes are still running. A zombie, a
// process that has exited and waits to be reaped, still answers signal 0, so a
// probe that stops at signal 0 reads it as running for as long as nobody reaps
// it (a container whose PID 1 does not reap never does).
package procstate
