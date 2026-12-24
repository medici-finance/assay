package proctree

import "golang.org/x/sys/unix"

func zombiesOnly(pgid int) bool {
	const zombie = 5 // SZOMB
	procs, err := unix.SysctlKinfoProcSlice("kern.proc.pgrp", pgid)
	for _, p := range procs {
		if p.Proc.P_stat != zombie {
			return false
		}
	}
	return err == nil && len(procs) > 0
}
