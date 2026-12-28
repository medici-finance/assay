package procstate

import "golang.org/x/sys/unix"

const szomb = 5 // <sys/proc.h> SZOMB

// zombiesOnly reports whether the kernel lists at least one member of group
// pgid and every member it lists is a zombie.
func zombiesOnly(pgid int) bool {
	procs, err := unix.SysctlKinfoProcSlice("kern.proc.pgrp", pgid)
	if err != nil || len(procs) == 0 {
		return false
	}
	for _, p := range procs {
		if p.Proc.P_stat != szomb {
			return false
		}
	}
	return true
}
