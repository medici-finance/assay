// Package decide asks an advisor to pick one answer from a fixed list. It falls back to a default that was chosen
// beforehand, records every answer, and never offers a move that only a human may make.
package decide

import (
	"context"
	"errors"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// Timeout bounds one consultation.
const Timeout = 30 * time.Second

var (
	reservedWords   = strings.Fields("approve approved approval flip flipped merge merged ready sign signed signoff")
	reservedPhrases = []string{"closegate", "signoff", "readyflip"}
	notAWord        = regexp.MustCompile(`[^a-z0-9]+`)
)

// Reserved finds the human's move that name stands for, however it is spelled.
func Reserved(name string) (move string, found bool) {
	name = strings.ToLower(strings.TrimSpace(name))
	for _, word := range notAWord.Split(name, -1) {
		if slices.Contains(reservedWords, word) {
			return word, true
		}
	}
	name = notAWord.ReplaceAllString(name, "")
	for _, p := range reservedPhrases {
		if strings.Contains(name, p) {
			return p, true
		}
	}
	return "", false
}

// Question is a fixed prompt, its answers and the answer to use when there is no advice.
type Question struct {
	Prompt  string
	Answers []string
	Default string
}

// Must refuses, at start, a question that offers a human's move or whose default is not an answer.
func Must(q Question) *Question {
	if !slices.Contains(q.Answers, q.Default) {
		panic("decide: default " + q.Default + " is not a member of the vocabulary")
	}
	for _, a := range q.Answers {
		if move, bad := Reserved(a); bad {
			panic(fmt.Sprintf("decide: vocabulary member %q names a human-gate action (%q)", a, move))
		}
	}
	return &q
}

// Advisor returns its answer and the line that gives its reason.
type Advisor func(ctx context.Context, q *Question, c Consult) (answer, reason string, err error)

// Consult is one item to decide.
type Consult struct {
	Item, Detail, Context string
	Advisor               Advisor
	Budget                *Budget
}

// Budget limits consultations per hour, over all items and for each. Zero is no limit.
type Budget struct {
	PerItem, PerHour int

	mu    sync.Mutex
	calls []call
}

type call struct {
	item string
	at   time.Time
}

func (b *Budget) spend(item string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	now, same := time.Now(), 0
	b.calls = slices.DeleteFunc(b.calls, func(c call) bool { return !c.at.After(now.Add(-time.Hour)) })
	for _, c := range b.calls {
		if c.item == item {
			same++
		}
	}
	if b.PerHour > 0 && len(b.calls) >= b.PerHour || b.PerItem > 0 && same >= b.PerItem {
		return false
	}
	b.calls = append(b.calls, call{item, now})
	return true
}

type record struct {
	item, digest, outcome, answer, reason string
	elapsed                               time.Duration
}

func (r record) log() error {
	tool := strings.TrimSpace(os.Getenv(kit.EnvLoop))
	if tool == "" {
		tool = "decide"
	}
	return kit.Log(kit.Entry{Tool: tool, Verb: "decide", ArgsDigest: r.digest, Result: kit.ResultOK,
		Detail: kit.StripControl(fmt.Sprintf("item=%q outcome=%s answer=%q elapsed=%s just=%q",
			r.item, r.outcome, r.answer, r.elapsed, r.reason))})
}

// Ask always returns one of the answers. Advice that could not be recorded is not taken.
func (q *Question) Ask(ctx context.Context, c Consult) string {
	r := record{item: c.Item, digest: kit.Sha256Hex([]byte(c.Context)), answer: q.Default}
	switch {
	case os.Getenv("DESK_DECIDE_DISABLED") == "1":
		r.outcome = "default-disabled"
	case c.Advisor == nil:
		r.outcome = "default-no-advisor"
	case !c.Budget.spend(c.Item):
		r.outcome = "default-budget"
	default:
		q.consult(ctx, c, &r)
	}
	err := r.log()
	if err == nil {
		return r.answer
	}
	what := "failed for " + r.outcome + " outcome"
	if r.outcome == "advised" {
		r.outcome, r.answer, r.reason = "default-unjournalled", q.Default, ""
		if err = r.log(); err == nil {
			return r.answer
		}
		what = "failed twice"
	}
	fmt.Fprintf(os.Stderr, "deskkit.Decide: WARNING: journal write %s; using default %q: %v\n", what, q.Default, err)
	return r.answer
}

func (q *Question) consult(ctx context.Context, c Consult, r *record) {
	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()
	start := time.Now()
	answer, reason, err := c.Advisor(ctx, q, c)
	r.elapsed = time.Since(start)
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
		r.outcome = "default-timeout"
		return
	} else if err != nil {
		r.outcome = "default-error"
		return
	}
	r.reason = kit.StripControl(reason[:min(len(reason), 280)])
	r.outcome = "default-invalid"
	if slices.Contains(q.Answers, answer) {
		r.outcome, r.answer = "advised", answer
	}
}

// Answer finds the one answer that reply names, and the last line that names it, or its last line.
func (q *Question) Answer(reply string) (answer, reason string) {
	low := strings.ToLower(reply)
	for _, a := range q.Answers {
		if strings.Contains(low, strings.ToLower(a)) {
			if answer != "" {
				answer = ""
				break
			}
			answer = a
		}
	}
	for _, line := range slices.Backward(strings.Split(reply, "\n")) {
		line = strings.TrimSpace(kit.StripControl(line))
		if line != "" && answer != "" && strings.Contains(strings.ToLower(line), strings.ToLower(answer)) {
			return answer, line
		}
		if reason == "" {
			reason = line
		}
	}
	return answer, reason
}
