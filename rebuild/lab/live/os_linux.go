package main

import "syscall"

var detached = &syscall.SysProcAttr{Setsid: true}

// moveInput puts one open file in the place of another.
func moveInput(from, to, flags int) error { return syscall.Dup3(from, to, flags) }

func yield() { syscall.Setpriority(syscall.PRIO_PROCESS, 0, 10) }
