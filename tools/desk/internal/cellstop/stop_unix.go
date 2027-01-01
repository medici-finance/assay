//go:build darwin || linux

package cellstop

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"github.com/medici-finance/assay/tools/desk/internal/cellcadence"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// inventory is the invoking user's processes, the only ones ever attributed or signalled.
func inventory() (map[int]process, error) {
	all, err := inventoryAll()
	if err != nil {
		return nil, err
	}
	for pid, p := range all {
		if p.foreign {
			delete(all, pid)
		}
	}
	return all, nil
}

// AllMarked is MarkedProcesses, protecting none, for every cell that a live process of the invoking user
// names in its marker.
func AllMarked() (map[Marker][]Marked, error) {
	all, err := inventoryAll()
	if err != nil {
		return nil, err
	}
	out := map[Marker][]Marked{}
	for _, p := range all {
		m := Marker{Cell: p.env[EnvCell], Dir: p.env[EnvCellDir]}
		if _, done := out[m]; done || p.foreign || !m.carries(p) || !filepath.IsAbs(m.Dir) {
			continue
		}
		listed, err := markedIn(all, m, ancestors(all), nil)
		if err != nil {
			return nil, err
		}
		if out[m], err = withKernelStart(listed); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// inventoryAll is every listed process of every uid. Processes of other uids carry no
// environment and are never candidates; they are listed so that a walk up the process tree is
// not cut short at the first one (a root-owned login or sudo between a window and its host).
func inventoryAll() (map[int]process, error) {
	metadata, err := exec.Command("ps", "-axo", "uid=,pid=,ppid=,pgid=,lstart=,stat=,comm=").Output()
	if err != nil {
		return nil, fmt.Errorf("cannot inspect process ownership: %w", err)
	}
	result := map[int]process{}
	for _, line := range strings.Split(string(metadata), "\n") {
		f := strings.Fields(line)
		if len(f) < 11 || strings.HasPrefix(f[9], "Z") {
			continue
		}
		group, _ := strconv.Atoi(f[3])
		f = append(f[:3:3], f[4:]...) // the identity layout below predates the pgid column
		uid, _ := strconv.Atoi(f[0])
		foreign := uid != os.Geteuid()
		pid, e := strconv.Atoi(f[1])
		if e != nil {
			continue
		}
		parent, _ := strconv.Atoi(f[2])
		result[pid] = process{pid: pid, parent: parent, group: group, foreign: foreign, comm: strings.Join(f[9:], " "), identity: strings.Join(append(f[3:8:8], f[9:]...), " "), env: map[string]string{}}
	}
	for pid, p := range result {
		if p.foreign {
			continue
		}
		env, readable, err := processEnvironmentRead(pid)
		if err != nil {
			continue
		} // exits and inaccessible unrelated processes have no attribution
		p.env, p.envRead = env, readable
		result[pid] = p
	}
	return result, nil
}
func ancestors(all map[int]process) map[int]bool {
	r := map[int]bool{}
	for pid := os.Getpid(); pid > 0; {
		if r[pid] {
			break
		}
		r[pid] = true
		p, ok := all[pid]
		if !ok {
			break
		}
		pid = p.parent
	}
	return r
}
func terminate(p process, force bool) error {
	// A second inventory is intentional: an old PID is never authority to kill
	// a replacement process whose start identity differs.
	all, err := inventory()
	if err != nil {
		return err
	}
	current, ok := all[p.pid]
	if !ok || current.identity != p.identity {
		return nil
	}
	sig := syscall.SIGTERM
	if force {
		sig = syscall.SIGKILL
	}
	if err := syscall.Kill(p.pid, sig); err != nil && err != syscall.ESRCH {
		return fmt.Errorf("cannot stop owned process %d: %w", p.pid, err)
	}
	return nil
}

// signalMarked sends sig to p only if a fresh inventory still shows the same
// process (pid AND start identity) carrying the same cell marker. A pid alone
// is never authority: a reused pid fails the identity comparison.
func signalMarked(p process, m Marker, sig syscall.Signal) error {
	all, err := inventory()
	if err != nil {
		return err
	}
	current, ok := all[p.pid]
	if !ok || current.identity != p.identity || !m.carries(current) {
		return nil
	}
	// The ps identity has one-second resolution. Immediately before the signal, the kernel's own
	// start time (microseconds on macOS, clock ticks on Linux) must still match the one recorded
	// at listing time; a changed one is a different process, and an unreadable one is
	// could-not-check — neither is ever signalled.
	start, gone, err := deskkit.ProcessStart(p.pid)
	switch {
	case gone || err == nil && start != p.start:
		return nil
	case err != nil:
		return fmt.Errorf("could-not-check pid %d's start time before signalling: %w", p.pid, err)
	}
	if err := syscall.Kill(p.pid, sig); err != nil && err != syscall.ESRCH {
		return fmt.Errorf("cannot signal owned process %d: %w", p.pid, err)
	}
	return nil
}

// signalStarted sends sig to d only while its pid still has d's kernel start time. A changed one
// is a different process, and an unreadable one is could-not-check: neither is signalled.
func signalStarted(d Descendant, sig syscall.Signal) error {
	start, gone, err := deskkit.ProcessStart(d.PID)
	v := cellcadence.JudgeProcess(d.Start, cellcadence.ProcessProbe{Start: start, Gone: gone, Err: err})
	switch {
	case d.PID <= 1 || d.PID == os.Getpid() || d.Start == "":
		return fmt.Errorf("refusing to signal pid %d: not a recorded session process", d.PID)
	case v.Departed():
		return nil
	case !v.Alive():
		return fmt.Errorf("could-not-check pid %d's start time before signalling: %w", d.PID, err)
	}
	if err := syscall.Kill(d.PID, sig); err != nil && err != syscall.ESRCH {
		return fmt.Errorf("cannot signal session process %d: %w", d.PID, err)
	}
	return nil
}

type signalKind = syscall.Signal

const (
	sigTerm = syscall.SIGTERM
	sigKill = syscall.SIGKILL
)
