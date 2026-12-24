package forge

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Feedback holds one token for the reviews of a head and one for its finished checks. A token changes when they do; an
// empty one means they were not seen whole.
type Feedback struct {
	Reviews string `json:"reviews,omitempty"`
	Checks  string `json:"checks,omitempty"`
}

// FeedbackBatch goes with one complete observation of the review queue.
type FeedbackBatch struct {
	Generation string              `json:"generation"`
	Policy     string              `json:"policy"`
	Rows       map[string]Feedback `json:"rows"`
}

// FeedbackKey names one change at one head in a batch. repo is written provider://host/owner/name.
func FeedbackKey(repo string, number int, head string) string {
	return fmt.Sprintf("%s#%d@%s", repo, number, head)
}

// feedbackToken does not depend on the order the forge answered in.
func feedbackToken(entries [][]string) string {
	rows := make([]string, len(entries))
	for i, e := range entries {
		b, _ := json.Marshal(e)
		rows[i] = string(b)
	}
	slices.Sort(rows)
	return fmt.Sprintf("%x", sha256.Sum256([]byte(strings.Join(rows, "\n"))))
}

func (c QueuedChange) Feedback(reviewer string) Feedback {
	if c.HeadSHA == "" {
		return Feedback{}
	}
	return Feedback{c.reviewToken(reviewer), c.checksToken()}
}

func (c QueuedChange) reviewToken(reviewer string) string {
	if !c.ReviewsComplete || reviewer == "" {
		return ""
	}
	var seen [][]string
	for _, r := range c.Reviews {
		pass, fail := SecurityPassed(r.Body), SecurityFailed(r.Body)
		decided := r.State == "APPROVED" || r.State == "CHANGES_REQUESTED" || r.State == "DISMISSED"
		if r.Author.Login != reviewer || r.CommitID != c.HeadSHA || !decided && !(r.State == "COMMENTED" && (pass || fail)) {
			continue
		}
		if r.ID <= 0 {
			return ""
		}
		seen = append(seen, []string{reviewer, strconv.FormatInt(r.ID, 10), r.State, strconv.FormatBool(pass), strconv.FormatBool(fail)})
	}
	return feedbackToken(seen)
}

func (c QueuedChange) checksToken() string {
	if !c.MonitorChecksComplete {
		return ""
	}
	done, want := newBatch(Repo{}, "", 0, time.Time{}), 0
	for _, n := range c.Rollup {
		status, state := strings.ToUpper(n.Status), strings.ToUpper(n.State)
		switch {
		case n.Typename == "CheckRun" && slices.Contains([]string{"QUEUED", "WAITING", "PENDING", "REQUESTED", "IN_PROGRESS"}, status),
			n.Typename == "StatusContext" && (state == "EXPECTED" || state == "PENDING"):
			continue
		case n.Typename == "CheckRun" && status == "COMPLETED" && n.Conclusion != "":
			done.run(n.ID, n.Name, n.Status, n.Conclusion, n.StartedAt, n.CompletedAt)
		case n.Typename == "StatusContext":
			done.status(n.Context, n.State, n.CreatedAt)
		}
		if want++; len(done.out) != want {
			return ""
		}
	}
	var seen [][]string
	for _, r := range done.out {
		seen = append(seen, []string{r.Kind, r.Name, r.Attempt, r.Conclusion})
	}
	return feedbackToken(seen)
}
