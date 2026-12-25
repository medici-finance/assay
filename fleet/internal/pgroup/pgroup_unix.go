//go:build unix

// Package pgroup starts a command in a process group of its own and kills that whole group.
package pgroup

import "syscall"

// Own makes a command the leader of a new process group.
func Own() *syscall.SysProcAttr { return &syscall.SysProcAttr{Setpgid: true} }

// Kill kills the group that pid leads.
func Kill(pid int) error { return syscall.Kill(-pid, syscall.SIGKILL) }
