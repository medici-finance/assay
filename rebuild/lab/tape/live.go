package main

import (
	"compress/gzip"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"
)

var settings = regexp.MustCompile(`(?m)^assay-config: .*\n`)

// Live is what a command answered on the real machine (lab/live/store.go).
type Live struct {
	Stdout, Stderr  string
	Exit            int
	Unpushed, Dirty bool
	Tunnels         []string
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

// replays says why a live run is no valid case. The old build must give, from the recording alone, what it gave on the real machine,
// apart from the allowed differences; otherwise the recording has missed something the command saw.
func (l Live) replays(lab Lab, c Case, old string, timeout time.Duration) string {
	if l.Unpushed {
		return "ran at a commit that was not on the remote"
	}
	r, _, err := lab.run(c, []string{old}, true, timeout)
	if err != nil {
		return err.Error()
	}
	if len(r.Misses) > 0 {
		return fmt.Sprintf("%d requests are not in the recording, first %.200s", len(r.Misses), r.Misses[0])
	}
	// The settings line carries a fingerprint of the roster and its path, and both are cleaned. Old against new still compares it.
	r.Stderr = settings.ReplaceAllString(r.Stderr, "")
	then := &Result{Stdout: l.Stdout, Stderr: settings.ReplaceAllString(l.Stderr, ""), Exit: l.Exit, Files: r.Files, Reads: r.Reads, Writes: r.Writes, Start: time.Unix(c.Clock, 0)}
	then.End = then.Start.Add(max(r.Wall, time.Minute))
	return strings.Join(diff(then, r), "\n")
}
