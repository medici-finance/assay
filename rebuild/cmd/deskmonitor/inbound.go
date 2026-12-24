package main

import (
	"fmt"
	"slices"
	"strconv"

	"github.com/medici-finance/assay/rebuild/internal/forge"
)

func inbound(args []string) error {
	limit, burst, floor, pace := 2000, 25, 50, 2
	err := readKnobs(knob{"INBOUND_MONITOR_LIMIT", "LIMIT", &limit}, knob{"INBOUND_MONITOR_BURST_CAP", "BURST_CAP", &burst},
		knob{"INBOUND_MONITOR_RETAIN_FLOOR", "RETAIN_FLOOR", &floor}, knob{"ASSAY_MONITOR_PACE_SECONDS", "PACE", &pace})
	if err != nil {
		return err
	}
	tokens, args, err := tokenFiles(args)
	if err != nil {
		return err
	}
	repos, err := repositories(args)
	if err != nil {
		return err
	}
	state, err := openBaselines("INBOUND_MONITOR_STATE_DIR", "assay-inbound-monitor")
	if err != nil {
		return err
	}
	p := &poll{state: state, unit: "issue", pace: pace}
	p.fetch = func(repo string) (got answer, err error) {
		if got.lines, err = openIssues(repo, tokens); len(got.lines) > limit {
			got.cut = fmt.Sprintf("more than --limit %d", limit)
			got.advice = "raise INBOUND_MONITOR_LIMIT and retry"
		}
		return got, err
	}
	p.doubt = func(now, prev int) string {
		if now == 0 && prev > 0 {
			return fmt.Sprintf("returned 0 (had %d) —", prev)
		} else if now*100 < prev*floor {
			return fmt.Sprintf("returned %d, under %d%% of its previous %d — treating as a partial read;", now, floor, prev)
		}
		return ""
	}
	p.tell = func(repo string, prev, now []string) error {
		known := map[string]bool{}
		for _, l := range prev {
			known[l] = true
		}
		fresh := slices.DeleteFunc(slices.Clone(now), func(l string) bool { return known[l] })
		if len(fresh) > burst {
			fmt.Printf("INBOUND-BURST: %s %d over %d — listing suppressed\n", repo, len(fresh), burst)
			return nil
		}
		for _, l := range fresh {
			fmt.Println("INBOUND: " + l)
		}
		return nil
	}
	if err := p.run(repos); err != nil {
		return err
	}
	return p.result(strconv.Itoa(p.lines))
}

func openIssues(repo string, tokens map[string]string) (lines []string, err error) {
	f, err := reader(repo, tokens)
	if err != nil {
		return nil, err
	}
	issues, err := f.ListOpenIssues(forge.RepoOf(repo))
	for _, is := range issues {
		lines = append(lines, fmt.Sprintf("%s#%d %s", repo, is.Number, orNull(is.UpdatedAt)))
	}
	slices.Sort(lines)
	return lines, err
}
