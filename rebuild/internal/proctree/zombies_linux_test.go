package proctree

import "testing"

func TestProcReading(t *testing.T) {
	const tail = " 1 40 40 0 -1 0 0 0 0 0 0 0 0 0 20 0 "
	for raw, want := range map[string]struct {
		group    int
		dead, ok bool
	}{
		"9 (a) b) S" + tail + "1 0": {40, false, true},
		"9 (a) Z" + tail + "1 0":    {40, true, true},
		"9 (a) Z" + tail + "2 0":    {40, false, true}, // the leader has exited, a thread has not
		"9 (a) S 1":                 {},
		"junk":                      {},
	} {
		if group, dead, ok := parseStat(raw); group != want.group || dead != want.dead || ok != want.ok {
			t.Errorf("parseStat(%q) = %d, %v, %v", raw, group, dead, ok)
		}
	}
	const mount = "22 1 0:20 / /proc rw,nosuid - proc proc rw"
	for info, want := range map[string]bool{mount: true, mount + ",hidepid=0": true, mount + ",hidepid=2": false, "": false} {
		if got := showsEveryProcess(info); got != want {
			t.Errorf("showsEveryProcess(%q) = %v", info, got)
		}
	}
}
