package api

import (
	"os"
	"regexp"
	"strconv"
	"testing"
	"time"
)

// number reads one number from a file of this module, so that the sums below hold for what is really used.
func number(t *testing.T, file, pattern string) time.Duration {
	t.Helper()
	b, err := os.ReadFile("../../" + file)
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(pattern).FindSubmatch(b)
	if m == nil {
		t.Fatalf("%s has no %s", file, pattern)
	}
	n, err := strconv.Atoi(string(m[1]))
	if err != nil {
		t.Fatal(err)
	}
	return time.Duration(n)
}

// Whatever is dead or frozen, a worker is gone in less than 15 seconds after the stop was pressed. DESIGN.md explains the sums.
func TestAStopStaysBelowFifteenSeconds(t *testing.T) {
	const yaml, js = "deploy/base/controller.yaml", "internal/server/ui/board.js"
	probe := func(what string) time.Duration {
		return number(t, yaml, `readinessProbe:\n.*\n(?:.*\n)*?\s+`+what+`: (\d+)`)
	}
	again := number(t, js, `STOP = \{again: (\d+)`) * time.Millisecond
	limit := number(t, js, `STOP = \{.*limit: (\d+)`) * time.Millisecond
	if again != StopAgain || limit >= 2*again || limit < again {
		t.Errorf("the board asks every %s and waits %s: want %s, and no more than two requests under way", again, limit, StopAgain)
	}
	lease := number(t, "deploy/base/fleet.env", `(?m)^LEASE_SECONDS=(\d+)$`) * time.Second
	if lease > MaxLease {
		t.Errorf("LEASE_SECONDS is %s, more than %s", lease, MaxLease)
	}
	// From the moment when a stop is in the database, with a controller that lives: a heartbeat under way is answered at the next look, a
	// worker between two heartbeats is told at once when it asks.
	told := max(StopLook+BeatLook, Beat) + KillTime
	unready := (probe("failureThreshold")+1)*max(probe("periodSeconds"), probe("timeoutSeconds"))*time.Second + Spread
	for what, d := range map[string]time.Duration{
		"nothing dead":           told,
		"both killed":            MaxLease + KillTime,
		"leader frozen":          unready + StopAgain + BeatLimit + Beat + KillTime,
		"both frozen":            MaxLease + KillTime,
		"frozen in transaction":  max(unready, FrozenTx) + StopAgain + BeatLimit + Beat + KillTime,
		"database restarted":     MaxLease + StopAgain + told,
		"no controller seen yet": FirstContact + KillTime,
	} {
		t.Logf("%s: %s", what, d)
		if d >= StopWithin {
			t.Errorf("%s: %s", what, d)
		}
	}
	if FrozenTx > 2*StopAgain {
		t.Errorf("a transaction that nobody ends holds up a stop for %s", FrozenTx)
	}
	if BeatHold >= BeatLimit || 2*BeatLimit >= MaxLease || FirstTry >= FirstContact/2 {
		t.Error("one lost request must not end a worker")
	}
}

// The numbers themselves, for what no sum shows.
func TestTimesOfAStop(t *testing.T) {
	if StopWithin != 15*time.Second {
		t.Errorf("a stop may take %s", StopWithin)
	}
	if FirstContact > StopWithin/2 {
		t.Errorf("a pod that starts late looks for a controller for %s", FirstContact)
	}
	if BeatHold < 2*time.Second {
		t.Errorf("hundreds of workers ask every %s", BeatHold)
	}
	if KillTime < 500*time.Millisecond {
		t.Errorf("%s are not enough to kill a busy pod", KillTime)
	}
	if ExitAlone <= 10 || ExitAlone > 125 { // 10 is a worker that was stopped, above 125 speaks the shell or a signal
		t.Errorf("exit code %d says something else", ExitAlone)
	}
}
