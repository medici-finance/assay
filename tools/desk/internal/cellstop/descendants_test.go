//go:build darwin || linux

package cellstop

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

var (
	sessionMarker = Marker{Cell: "a", Dir: "/cells/a"}
	sessionMark   = map[string]string{EnvCell: "a", EnvCellDir: "/cells/a", EnvCellRole: "the-desk"}
	otherCellMark = map[string]string{EnvCell: "b", EnvCellDir: "/cells/b", EnvCellRole: "worker-desk"}
)

// sessionTree is a session's supervisor (5000), its harness (5001) and a leftover under it
// (5030, 5031), plus extra.
func sessionTree(extra ...process) map[int]process {
	all := map[int]process{}
	for _, p := range append([]process{
		{pid: 1, comm: "init"},
		{pid: 5000, parent: 1, comm: "/opt/bin/cellctl", env: sessionMark, envRead: true},
		{pid: 5001, parent: 5000, comm: "claude", env: sessionMark, envRead: true},
		{pid: 5030, parent: 5001, comm: "sh"},
		{pid: 5031, parent: 5030, comm: "node", env: sessionMark, envRead: true},
	}, extra...) {
		all[p.pid] = p
	}
	return all
}

func pidsOf(ds []Descendant) []int {
	out := []int{}
	for _, d := range ds {
		out = append(out, d.PID)
	}
	return out
}

// checkLeftOut asserts both selections over one tree: what a listing under root 5000 names, and
// what a signal round keeps of a record that holds every process below the root.
func checkLeftOut(t *testing.T, all map[int]process, invoker map[int]bool, protect, want, wantHosts []int) {
	t.Helper()
	got, hosts, err := descendedFrom(all, sessionMarker, []int{5000}, invoker, protect)
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("listing selected %v, want %v", got, want)
	}
	if len(hosts) != len(wantHosts) {
		t.Errorf("listing named hosts %v, want %v", hosts, wantHosts)
	}
	for _, pid := range wantHosts {
		if hosts[pid] == 0 {
			t.Errorf("listing did not name %d as a host: %v", pid, hosts)
		}
	}
	var recorded []Descendant
	for pid := 5001; pid < 5100; pid++ {
		if _, ok := all[pid]; ok {
			recorded = append(recorded, Descendant{PID: pid})
		}
	}
	targets, above, err := endable(all, sessionMarker, recorded, invoker, protect)
	if err != nil {
		t.Fatal(err)
	}
	// A record never holds what is below a process that is left out; only what is above and
	// beside it is compared.
	for _, d := range targets {
		if below := all[d.PID].parent; below == 5040 {
			continue
		}
		if !strings.Contains(fmt.Sprint(want), fmt.Sprint(d.PID)) {
			t.Errorf("a signal round would end %d; want only %v", d.PID, want)
		}
	}
	if fmt.Sprint(pidsOf(above)) != fmt.Sprint(append([]int{}, wantHosts...)) {
		t.Errorf("a signal round named hosts %v, want %v", pidsOf(above), wantHosts)
	}
}

// Each kind of process a teardown leaves out, alone: it, what is below it and what hosts it
// (5001) are never selected, and the leftover beside it still is.
// regression: #7095
func TestDescendantExclusions(t *testing.T) {
	kid := process{pid: 5041, parent: 5040, comm: "sleep"}
	for name, c := range map[string]struct {
		p       process
		protect []int
		invoker map[int]bool
		hosts   []int
	}{
		"another uid":             {p: process{comm: "login", foreign: true}, hosts: []int{5001}},
		"another cellctl":         {p: process{comm: "/opt/bin/cellctl", env: sessionMark, envRead: true}, hosts: []int{5001}},
		"another cell's process":  {p: process{comm: "claude", env: otherCellMark, envRead: true}, hosts: []int{5001}},
		"another live holder":     {p: process{comm: "desk", env: sessionMark, envRead: true}, protect: []int{5040}, hosts: []int{5001}},
		"the invoker's ancestors": {p: process{comm: "zsh"}, invoker: map[int]bool{5040: true, 5001: true, 5000: true}},
	} {
		t.Run(name, func(t *testing.T) {
			c.p.pid, c.p.parent = 5040, 5001
			want := []int{5030, 5031}
			if c.invoker != nil {
				want = append(want, 5041) // left out itself, not what else it has started
			}
			checkLeftOut(t, sessionTree(c.p, kid), c.invoker, c.protect, want, c.hosts)
		})
	}
	t.Run("nothing to leave out", func(t *testing.T) {
		checkLeftOut(t, sessionTree(), nil, nil, []int{5001, 5030, 5031}, nil)
	})
	t.Run("a protected pid that has exited", func(t *testing.T) {
		checkLeftOut(t, sessionTree(), nil, []int{7000}, []int{5001, 5030, 5031}, nil)
	})
}

// A host of a live window is never selected, in the shapes #2880 pinned for the reconcile path:
// a live holder (S1), one behind another uid's process (S1a), another cell's window known by its
// cellctl or by its role child's environment (S1b).
// regression: #7095
func TestDescendantsNeverAboveLive(t *testing.T) {
	tmux := process{pid: 5010, parent: 5001, comm: "tmux", env: sessionMark, envRead: true}
	pane := process{pid: 5011, parent: 5010, comm: "zsh"}
	for name, c := range map[string]struct {
		extra   []process
		protect []int
		hosts   []int
	}{
		"S1 live holder": {[]process{tmux, pane,
			{pid: 5022, parent: 5011, comm: "desk", env: sessionMark, envRead: true}}, []int{5022}, []int{5001, 5010, 5011}},
		"S1a behind another uid": {[]process{tmux, pane,
			{pid: 5015, parent: 5011, comm: "login", foreign: true},
			{pid: 5016, parent: 5015, comm: "zsh"},
			{pid: 5022, parent: 5016, comm: "desk", env: sessionMark, envRead: true}}, []int{5022}, []int{5001, 5010, 5011, 5016}},
		"S1b other cell's cellctl": {[]process{tmux, pane,
			{pid: 5012, parent: 5011, comm: "/opt/bin/cellctl", env: sessionMark, envRead: true}}, nil, []int{5001, 5010, 5011}},
		"S1b other cell's role child": {[]process{tmux, pane,
			{pid: 5013, parent: 5011, comm: "claude", env: otherCellMark, envRead: true}}, nil, []int{5001, 5010, 5011}},
	} {
		t.Run(name, func(t *testing.T) {
			all := sessionTree(c.extra...)
			got, hosts, err := descendedFrom(all, sessionMarker, []int{5000}, nil, c.protect)
			if err != nil || fmt.Sprint(got) != "[5030 5031]" {
				t.Errorf("listing selected %v (%v), want only the leftover", got, err)
			}
			for _, pid := range c.hosts {
				// 5016 sits below another uid's process, so the listing never reaches it.
				if pid != 5016 && hosts[pid] == 0 {
					t.Errorf("host %d not named: %v", pid, hosts)
				}
			}
			var recorded []Descendant
			for _, pid := range append([]int{5030, 5031}, c.hosts...) {
				recorded = append(recorded, Descendant{PID: pid})
			}
			targets, above, err := endable(all, sessionMarker, recorded, nil, c.protect)
			if err != nil || fmt.Sprint(pidsOf(targets)) != "[5030 5031]" || len(above) != len(c.hosts) {
				t.Errorf("a signal round kept %v and named hosts %v (%v)", pidsOf(targets), pidsOf(above), err)
			}
		})
	}
	// A parent missing from the listing: what hosts the live window cannot be told.
	all := sessionTree(process{pid: 5022, parent: 5021, comm: "desk"})
	if _, _, err := descendedFrom(all, sessionMarker, []int{5000}, nil, []int{5022}); err == nil {
		t.Error("the listing walked past a missing parent instead of could-not-check")
	}
	if _, _, err := endable(all, sessionMarker, []Descendant{{PID: 5030}}, nil, []int{5022}); err == nil {
		t.Error("a signal round walked past a missing parent instead of could-not-check")
	}
}

// topLevel names the process under pid 1 that a marked one runs below.
// regression: #7095
func TestTopLevel(t *testing.T) {
	all := sessionTree(process{pid: 6001, parent: 6000, comm: "no listed parent"}, process{pid: 6002, parent: 0, comm: "kernel"})
	for pid, want := range map[int]int{5031: 5000, 5001: 5000, 5000: 0, 6001: 0, 6002: 0, 9999: 0} {
		got, comm := topLevel(all, pid)
		if got != want || (want != 0) != (comm != "") {
			t.Errorf("topLevel(%d) = %d %q, want %d", pid, got, comm, want)
		}
	}
}

// fixtureTree runs script in a shell of its own and returns the shell's pid and a reader of the
// "name pid" lines it prints. Every named process is ended by the test, by pid and start time.
func fixtureTree(t *testing.T, script string) (int, func(name string) int) {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("/bin/sh", "-c", script, exe)
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	lines := make(chan string, 16)
	go func() {
		for s := bufio.NewScanner(out); s.Scan(); {
			lines <- s.Text()
		}
		close(lines)
	}()
	pids := map[string]int{}
	return cmd.Process.Pid, func(name string) int {
		t.Helper()
		for limit := time.After(15 * time.Second); pids[name] == 0; {
			select {
			case line, ok := <-lines:
				var who string
				var pid int
				if _, err := fmt.Sscanf(line, "%s %d", &who, &pid); !ok || err != nil {
					t.Fatalf("fixture printed %q (open %t) before naming %s", line, ok, name)
				}
				pids[who] = pid
				start, _, _ := deskkit.ProcessStart(pid)
				t.Cleanup(func() {
					if now, gone, err := deskkit.ProcessStart(pid); !gone && err == nil && now == start {
						_ = syscall.Kill(pid, syscall.SIGKILL)
					}
				})
			case <-limit:
				t.Fatalf("fixture never named %s", name)
			}
		}
		return pids[name]
	}
}

func recordedPID(t *testing.T, ds []Descendant, pid int) Descendant {
	t.Helper()
	for _, d := range ds {
		if d.PID == pid {
			return d
		}
	}
	t.Fatalf("pid %d is not recorded: %+v", pid, ds)
	return Descendant{}
}

// With real processes: a host of a protected process is not signalled and is returned, whether
// the protected process was there at the listing or only when the signals are sent; the leftover
// beside it is ended.
// regression: #7095
func TestEndDescendantsSparesHost(t *testing.T) {
	for name, atListing := range map[string]bool{"live at the listing": true, "live since": false} {
		t.Run(name, func(t *testing.T) {
			root, pid := fixtureTree(t, `/bin/sh -c 'sleep 120 & echo live $!; wait' & echo host $!; sleep 120 & echo leftover $!; wait`)
			live, host, leftover := pid("live"), pid("host"), pid("leftover")
			var protect []int
			if atListing {
				protect = []int{live}
			}
			recorded, err := Descendants(sessionMarker, root, protect)
			if err != nil {
				t.Fatal(err)
			}
			if got := recordedPID(t, recorded, host).Hosts; atListing && got != live {
				t.Errorf("the listing says the host holds %d, want %d", got, live)
			}
			before := stillRunning([]Descendant{recordedPID(t, recorded, host)})
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			ended, hosts, err := EndDescendants(ctx, sessionMarker, recorded, []int{live}, 2*time.Second)
			if err != nil || fmt.Sprint(pidsOf(ended)) != fmt.Sprint([]int{leftover}) {
				t.Errorf("ended %v (%v), want only the leftover %d", pidsOf(ended), err, leftover)
			}
			if len(hosts) != 1 || hosts[0].PID != host || hosts[0].Hosts != live {
				t.Errorf("hosts left running = %+v, want %d holding %d", hosts, host, live)
			}
			if len(stillRunning(before)) != 1 || syscall.Kill(live, 0) != nil {
				t.Error("the host, or the live process it holds, was ended")
			}
		})
	}
}

// A process that ignores SIGTERM is ended by the SIGKILL round.
// regression: #7095
func TestEndDescendantsKillsStubborn(t *testing.T) {
	root, pid := fixtureTree(t, `/bin/sh -c 'trap "" TERM; echo stubborn $$; while :; do sleep 1; done' & wait`)
	stubborn := pid("stubborn")
	recorded, err := Descendants(sessionMarker, root, nil)
	if err != nil {
		t.Fatal(err)
	}
	recordedPID(t, recorded, stubborn)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	ended, hosts, err := EndDescendants(ctx, sessionMarker, recorded, nil, time.Second)
	if err != nil || len(hosts) > 0 {
		t.Fatalf("EndDescendants: %v, hosts %+v", err, hosts)
	}
	recordedPID(t, ended, stubborn)
}

// The SIGKILL round reads the process table again: a process that answered SIGTERM by opening
// another cell's window is a host by then, and is left running.
// regression: #7095
func TestEndDescendantsRechecksKill(t *testing.T) {
	root, pid := fixtureTree(t, `/bin/sh -c 'trap "`+
		strings.Join(Marker{Cell: "b", Dir: "/cells/b"}.Env("worker-desk"), " ")+
		` CELL_STOP_FIXTURE=1 \"\$0\" & echo window \$!" TERM; echo late $$; while :; do sleep 1; done' "$0" & wait`)
	late := pid("late")
	recorded, err := Descendants(sessionMarker, root, nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	_, hosts, err := EndDescendants(ctx, sessionMarker, recorded, nil, 4*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	window := pid("window")
	if len(hosts) != 1 || hosts[0].PID != late || hosts[0].Hosts != window {
		t.Errorf("hosts left running = %+v, want %d holding %d", hosts, late, window)
	}
	if syscall.Kill(late, 0) != nil || syscall.Kill(window, 0) != nil {
		t.Error("the new host, or the window it opened, was ended")
	}
}
