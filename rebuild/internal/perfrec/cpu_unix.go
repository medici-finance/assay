//go:build !windows

package perfrec

import "syscall"

// cpuMillis is the processor time this process has used.
func cpuMillis() (int64, bool) {
	var ru syscall.Rusage
	if syscall.Getrusage(syscall.RUSAGE_SELF, &ru) != nil {
		return 0, false
	}
	ms := func(t syscall.Timeval) int64 { return int64(t.Sec)*1000 + int64(t.Usec)/1000 }
	return ms(ru.Utime) + ms(ru.Stime), true
}

// cpuNone is the coverage to report when cpuMillis gives nothing.
const cpuNone = CPUFailed
