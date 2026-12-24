package main

import (
	"compress/gzip"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"time"
)

// Live is what else is known of a run on the real machine (lab/live/store.go).
type Live struct {
	Unpushed, Dirty bool
	Omitted         int
	Tunnels         int
}

func loadLive(p string) (Case, Live, error) {
	var x struct {
		Case
		Live Live `json:"live"`
	}
	f, err := os.Open(p)
	if err != nil {
		return x.Case, x.Live, err
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err == nil {
		err = json.NewDecoder(z).Decode(&x)
	}
	return x.Case, x.Live, err
}

// replays says why a live run is no valid case. From the recording alone, the old build must make exactly the requests it made on the real
// machine, each as often; otherwise the recording has missed something the command saw. Output is not recorded, so it is not compared here.
func (l Live) replays(lab Lab, c Case, old string, timeout time.Duration) string {
	if l.Unpushed {
		return "ran at a commit that was not on the remote"
	}
	if c.Tool == "deskgit" && slices.Contains(c.Args, "push") || c.Tool == "deskmerge" && slices.Contains(c.Args, "merge") {
		return "its git goes to the forge past the recorder"
	}
	r, _, err := lab.run(c, []string{old}, true, timeout)
	if err != nil {
		return err.Error()
	}
	if len(r.Misses) > 0 {
		return fmt.Sprintf("%d requests are not in the recording, first %.200s", len(r.Misses), r.Misses[0])
	}
	n := map[string]int{}
	for _, e := range c.Tape {
		n[e.key()]++
	}
	for _, k := range append(r.Reads, r.Writes...) {
		n[k]--
	}
	for k, d := range n {
		if d != 0 {
			return fmt.Sprintf("made %+d times as often as live: %.200s", -d, k)
		}
	}
	return ""
}
