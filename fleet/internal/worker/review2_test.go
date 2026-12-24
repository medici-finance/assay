package worker

import (
	"testing"
)

// When the day's model budget is used up the controller answers 429 until midnight. The work was not wrong, so this must not be
// reported as a wrong result, which uses up a try (rule 8). A worker that cannot tell ends without a result.
func TestReview2BudgetPauseIsNoWrongResult(t *testing.T) {
	for _, kind := range []string{"build", "review"} {
		t.Run(kind, func(t *testing.T) {
			c := newController(t, kind)
			c.spec.LimitSecs = 4
			c.model = func(int, map[string]any) (int, string) {
				return 429, `{"type":"error","error":{"type":"rate_limit_error","message":"this call does not fit in what is left of today's model budget"}}`
			}
			_ = c.start().Wait()
			c.mu.Lock()
			defer c.mu.Unlock()
			if c.calls == 0 {
				t.Fatal("no model call was made")
			}
			if len(c.results) != 0 {
				t.Errorf("reported %s", c.results[0])
			}
		})
	}
}
