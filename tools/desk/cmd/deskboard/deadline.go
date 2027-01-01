package main

// deadline.go — `throughput --deadline`: print what was read, and name what was not.
//
// Throughput used to print only after its last read returned, so a caller with its own time
// limit that was shorter than the slowest read got no table at all (#9253).

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// defaultThroughputDeadline is --deadline's default. It leaves 30s of a 150s tick for
// startup and printing.
const defaultThroughputDeadline = "2m"

// throughputDeadline is --deadline: how long one throughput run waits for its reads. 0 waits
// for every read. runBoard sets it, as it sets rateFloor.
var throughputDeadline time.Duration

var errPastDeadline = errors.New("not read within --deadline")

// lateReads counts the reads a deadline left running, so a test can wait for them to end.
var lateReads sync.WaitGroup

// readBy returns what read returns, or errPastDeadline once stop has passed; after that it
// starts no read. A zero stop waits. The forge and statusgen seams take no context, so a read
// that is left behind is not cancelled: its result is dropped, and it ends no later than this
// process does (a statusgen child it started runs to its own end).
func readBy[T any](stop time.Time, read func() (T, error)) (T, error) {
	if stop.IsZero() {
		return read()
	}
	var none T
	left := time.Until(stop)
	if left <= 0 {
		return none, errPastDeadline
	}
	type result struct {
		v   T
		err error
	}
	done := make(chan result, 1)
	lateReads.Add(1)
	go func() {
		defer lateReads.Done()
		v, err := read()
		done <- result{v, err}
	}()
	select {
	case r := <-done:
		return r.v, r.err
	case <-time.After(left):
		return none, errPastDeadline
	}
}

// reviewDepth counts the review queue from the `actions` sweep. When stop cuts the sweep
// short, the repositories that finished give a lower bound and partial names the others. A PR whose
// blessing could not be read may belong in the queue, so partial names it too.
func reviewDepth(stop time.Time, hdr Header, mergeNowThreshold, unreviewedThreshold time.Duration) (depth int, partial string, err error) {
	var mu sync.Mutex
	counted := map[string]int{}
	failed := map[string]string{}
	var external []externalRow
	opts := actionsSweepOptions{rowsOnly: true, swept: func(repo string, part actionsPartial, err error) {
		mu.Lock()
		defer mu.Unlock()
		if err != nil {
			failed[repo] = oneLine(err.Error())
			return
		}
		counted[repo] = reviewRows(part.rows)
		external = append(external, part.external...)
	}}
	rep, err := readBy(stop, func() (*Report, error) {
		return cmdActions(&hdr, mergeNowThreshold, unreviewedThreshold, opts)
	})
	if errors.Is(err, errPastDeadline) {
		// The sweep may still be running, so the quota floor it checks at its end is read here.
		if cost := boardMeter.snapshot(); cost.FloorBreach != nil {
			return 0, "", cost.floorError(time.Now())
		}
		mu.Lock()
		defer mu.Unlock()
		var unread []string
		for _, repo := range deskkit.AllowedRepos() {
			if n, ok := counted[repo]; ok {
				depth += n
			} else if why, ok := failed[repo]; ok {
				unread = append(unread, repo+" ("+why+")")
			} else {
				unread = append(unread, repo)
			}
		}
		if len(unread) == 0 {
			return depth, unreadBlessings(external), nil
		}
		sort.Strings(unread)
		partial = fmt.Sprintf("could-not-check %d of %d repositories within --deadline %s: %s",
			len(unread), len(deskkit.AllowedRepos()), throughputDeadline, strings.Join(unread, ", "))
		if len(counted) == 0 {
			return 0, "", errors.New(partial)
		}
		if why := unreadBlessings(external); why != "" {
			partial += "; " + why
		}
		return depth, partial, nil
	}
	if err != nil {
		return 0, "", err
	}
	av, ok := rep.value.(actionsReport)
	if !ok {
		return 0, "", errors.New("unexpected actions report shape")
	}
	return reviewRows(av.Rows), unreadBlessings(av.External), nil
}

// unreadBlessings names the quarantined PRs whose blessing could not be read, or returns "".
func unreadBlessings(external []externalRow) string {
	var ids []string
	for _, e := range external {
		if e.Unread != "" {
			ids = append(ids, fmt.Sprintf("%s#%d", e.Repo, e.Number))
		}
	}
	if len(ids) == 0 {
		return ""
	}
	sort.Strings(ids)
	return "could-not-check the blessing of " + strings.Join(ids, ", ")
}

// reviewRows counts the rows that wait for a review verdict at their current head.
func reviewRows(rows []actionRow) int {
	n := 0
	for _, r := range rows {
		if r.Action == actNeedsReview || r.Action == actReReview {
			n++
		}
	}
	return n
}
