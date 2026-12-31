package deskkit

import "maps"

// The read-ahead of a caller that goes through many issues of one repository in order. It gives only
// whole answers. An issue that is missing from an answer is one that the caller still has to read by
// that issue's own read, whose answer or error is then about that issue alone. Each function also says
// whether to go on: false when the forge answered nothing, so asking for more ahead is no use. An error
// is the forge's word to wait (IsForgeRateLimited). The caller then reads nothing more, not even by
// single reads: those are many times the requests that were just refused.

const (
	issueReadAheadMisses  = 15 // shared queries without an answer, among others with one
	issueReadAheadSilence = 7  // and before the first answer: 50, 25 and 12 issues at a time
)

// ReadAheadIssueTrust is IssueTrustEvents of at most ItemBatchSize issues.
func ReadAheadIssueTrust(f Forge, repo ForgeRepo, numbers []int) (map[int]*TrustPayload, bool, error) {
	return readAheadItems(f, repo, ItemIssueTrust, numbers, func(r ItemRead) *TrustPayload { return r.Trust })
}

// ReadAheadIssueLabels is IssueLabelHistory of at most ItemBatchSize issues, without Via. The forge
// gives a shared query the name that a label has today. An issue with a label that was changed since
// one of its events is therefore missing here, and so is one with more events than one page holds.
func ReadAheadIssueLabels(f Forge, repo ForgeRepo, numbers []int) (map[int]*LabelHistory, bool, error) {
	return readAheadItems(f, repo, ItemLabelMarks, numbers, func(r ItemRead) *LabelHistory { return r.Labels })
}

func readAheadItems[T any](f Forge, repo ForgeRepo, kind ItemKind, numbers []int, field func(ItemRead) *T) (map[int]*T, bool, error) {
	out, answered := map[int]*T{}, false
	var wait error
	if len(numbers) < 2 || !CanBatchItems(f) {
		return out, true, nil
	}
	for n, read := range ReadItems(f, repo, kind, numbers) {
		if read.Err != nil {
			if IsForgeRateLimited(read.Err) {
				wait = read.Err
			}
			continue
		}
		answered = true
		if v := field(read); v != nil {
			out[n] = v
		}
	}
	return out, answered && wait == nil, wait
}

// ReadAheadIssueComments is IssueContentEvents of at most IssueCommentBatchSize issues. A query that
// gets no whole answer is halved, so an issue that is too much for the forge costs only itself.
func ReadAheadIssueComments(f issueCommentGetter, repo ForgeRepo, numbers []int) (map[int]*TrustPayload, bool, error) {
	out := map[int]*TrustPayload{}
	if len(numbers) < 2 || !CanBatchIssueComments(f) {
		return out, true, nil
	}
	misses := 0
	for queue := [][]int{numbers}; len(queue) > 0; {
		group := queue[0]
		queue = queue[1:]
		if len(group) < 2 {
			continue
		}
		got, err := ReadIssueCommentEvents(f, repo, group)
		if err == nil {
			maps.Copy(out, got)
			continue
		}
		if IsForgeRateLimited(err) {
			return out, false, err
		}
		misses++
		if ForgeLimitSpent(err) || misses >= issueReadAheadMisses || len(out) == 0 && misses >= issueReadAheadSilence {
			return out, false, nil
		}
		queue = append(queue, group[:len(group)/2], group[len(group)/2:])
	}
	return out, len(out) > 0, nil
}
