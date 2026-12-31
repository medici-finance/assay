package cellstop

import (
	"encoding/binary"
	"fmt"

	"golang.org/x/sys/unix"
)

// processTable is one sysctl call: the kernel copies out the whole table.
func processTable() (map[int]row, error) {
	procs, err := unix.SysctlKinfoProcSlice("kern.proc.all")
	if err != nil {
		return nil, err
	}
	table := make(map[int]row, len(procs))
	for i := range procs {
		p := &procs[i]
		pid := int(p.Proc.P_pid)
		start := p.Proc.P_starttime
		table[pid] = row{
			pid: pid, parent: int(p.Eproc.Ppid), group: int(p.Eproc.Pgid), uid: int(p.Eproc.Ucred.Uid),
			name:   unix.ByteSliceToString(p.Proc.P_comm[:]),
			start:  fmt.Sprintf("%d.%06d", start.Sec, start.Usec), // as deskkit.ProcessStart
			zombie: p.Proc.P_stat == 5,                            // SZOMB
		}
	}
	return table, nil
}

func processFacts(pid int) facts {
	b, err := unix.SysctlRaw("kern.procargs2", pid)
	if err != nil {
		return facts{}
	}
	args, env, ok := parseProcargs2(b, binary.NativeEndian.Uint32)
	if !ok {
		return facts{}
	}
	return facts{env: relevantEnvironment(env), envRead: anyEntry(env), args: args}
}

// bootID names this boot: a start time is only compared within one.
func bootID() (string, error) { return unix.Sysctl("kern.bootsessionuuid") }
