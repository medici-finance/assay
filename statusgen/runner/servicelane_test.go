package runner

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
)

const pgName = "ASSAY_TEST_POSTGRES_DSN"

// Record execution of ordinary checks too. A survivor can affect those just
// as easily as the next check that asks for its own service.
type serviceProbe struct {
	None
	events            []string
	startErr, stopErr error
}

func (p *serviceProbe) Exec(ctx context.Context, s Spec) Outcome {
	if slices.Contains(s.Env, pgName+"=generated") {
		p.events = append(p.events, "tagged")
	} else {
		p.events = append(p.events, "ordinary")
	}
	return p.None.Exec(ctx, s)
}

func (p *serviceProbe) setup(t *testing.T, run string) (Runner, string, fact.Check) {
	t.Helper()
	rp := newRepo(t)
	head := rp.commit(map[string]string{"f": "x"})
	r := testRunner(t, rp)
	r.Host = append(r.Host, pgName+"=inherited")
	r.Grant = []string{pgName}
	r.Lanes["host"] = Lane{Sandbox: p}
	r.Lanes["service"] = Lane{Sandbox: p, Target: "disposable-postgres", Fresh: func(context.Context) (string, func() error, error) {
		p.events = append(p.events, "start")
		if p.startErr != nil {
			return "", nil, p.startErr
		}
		return "generated", func() error {
			p.events = append(p.events, "stop")
			return p.stopErr
		}, nil
	}}
	return r, head, in(one("1", "service", run), "service:disposable-postgres:"+pgName)
}

// regression: #10160
func TestServiceLaneFailsClosed(t *testing.T) {
	p := &serviceProbe{startErr: errors.New("service refused")}
	r, head, c := p.setup(t, "true")
	e, err := r.Run(t.Context(), Request{Brief: "s/01", Checks: []fact.Check{c, one("2", "host", "true")}, Commit: head, By: verifier})
	if err != nil {
		t.Fatal(err)
	}
	got := e.Run.Checks[0]
	if e.Run.Checks[1].Result != fact.Unknown || got.Result != fact.Unknown || got.Exit != nil || !slices.Equal(p.events, []string{"start"}) {
		t.Fatalf("startup refusal: %+v, %v", got, p.events)
	}
	p.events = nil
	r.InPod = []string{"disposable-postgres"}
	got, _, _ = ask(t, r, head, c)
	if got.Result != fact.Held || got.Exit != nil || len(p.events) != 0 {
		t.Fatalf("outside the pod: %+v, %v", got, p.events)
	}
}

// regression: #10160
func TestServiceLaneInjectsTaggedOnly(t *testing.T) {
	p := new(serviceProbe)
	r, head, c := p.setup(t, `test "$ASSAY_TEST_POSTGRES_DSN" = generated`)
	other := one("2", "host", `! env | grep -q '^ASSAY_TEST_POSTGRES_DSN='`)
	bare := in(one("3", "service", "true"), "service:disposable-postgres")
	e, err := r.Run(t.Context(), Request{Brief: "s/01", Checks: []fact.Check{c, other, bare}, Commit: head, By: verifier})
	if err != nil {
		t.Fatal(err)
	}
	got := e.Run.Checks
	if got[0].Result != fact.Pass || got[1].Result != fact.Pass || got[2].Result == fact.Pass || !slices.Equal(p.events, []string{"start", "tagged", "stop", "ordinary"}) {
		t.Fatalf("events %v, results %+v", p.events, got)
	}
}

// regression: #10160
func TestServiceLaneTeardown(t *testing.T) {
	for _, tc := range []struct {
		name, run string
		want      fact.Result
	}{
		{"success", "true", fact.Pass}, {"failure", "exit 8", fact.Fail}, {"timeout", "exec sleep 10", fact.Unknown},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := new(serviceProbe)
			r, head, c := p.setup(t, tc.run)
			if tc.name == "timeout" {
				r.Timeout = 500 * time.Millisecond
			}
			got, _, _ := ask(t, r, head, c)
			if tc.name == "timeout" && (got.Blocker == nil || got.Blocker.Ref != "timed out") {
				t.Errorf("wanted a timeout, got %+v", got.Blocker)
			}
			if got.Result != tc.want || !slices.Equal(p.events, []string{"start", "tagged", "stop"}) {
				t.Errorf("teardown: %+v, %v", got, p.events)
			}
		})
	}
}

// regression: #10160
func TestServiceLaneSerializes(t *testing.T) {
	for _, survived := range []bool{false, true} {
		p := new(serviceProbe)
		if survived {
			p.stopErr = errors.New("still running")
		}
		r, head, c := p.setup(t, "true")
		next := c
		next.ID = "3"
		ordinary := one("2", "host", "true")
		e, err := r.Run(t.Context(), Request{Brief: "s/01", Checks: []fact.Check{c, ordinary, next}, Commit: head, By: verifier})
		if err != nil {
			t.Fatal(err)
		}
		want := []string{"start", "tagged", "stop"}
		result := fact.Unknown
		if !survived {
			want = append(want, "ordinary", "start", "tagged", "stop")
			result = fact.Pass
		}
		if !slices.Equal(p.events, want) {
			t.Errorf("survivor=%t: got %v, want %v", survived, p.events, want)
		}
		for _, got := range e.Run.Checks {
			if got.Result != result {
				t.Errorf("survivor=%t: %+v", survived, got)
			}
		}
	}
}
