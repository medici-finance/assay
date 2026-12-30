package server

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/medici-finance/assay/fleet/internal/api"
	"github.com/medici-finance/assay/fleet/internal/control"
)

// loginHost is the only address that the tunnel leads to for Claude Code. For Codex see codex.Hosts.
const loginHost = "api.anthropic.com:443"

const (
	tunnels    = 32              // side by side, of one attempt
	tunnelLook = 2 * time.Second // between two looks whether the attempt may still use the model
)

// tunnel carries the connection of Claude Code to Anthropic when the owner's subscription is used, and that of Codex to OpenAI. It is
// encrypted from end to end, so nothing is read or changed here, and the login is not seen. It is open to live builds and reviews only, leads
// to the few addresses that the login is for, and is cut when the attempt ends or everything is stopped. Any controller may carry it: it needs the database, not the leader.
func (s *Server) tunnel(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	_, basic, _ := strings.Cut(r.Header.Get("Proxy-Authorization"), " ")
	pair, _ := base64.StdEncoding.DecodeString(basic)
	_, token, _ := strings.Cut(string(pair), ":")
	id, ok := s.C.ModelAttemptOf(token)
	if !ok {
		w.Header().Set("Proxy-Authenticate", `Basic realm="fleet"`)
		http.Error(w, "model token needed", http.StatusProxyAuthRequired)
		return
	}
	asked, err := s.lim.asks.take(ctx, id, slotWait)
	if err != nil {
		http.Error(w, "too many connections of this attempt", http.StatusTooManyRequests)
		return
	}
	asked = sync.OnceFunc(asked)
	defer asked()
	may, err := s.mayReach(r, id)
	if err != nil {
		s.fail(w, err)
		return
	}
	if !may {
		http.Error(w, "this address is not open to workers", http.StatusForbidden)
		return
	}
	a, err := s.who(ctx, id)
	if err == nil && (!a.live || a.stopped) {
		err = control.ErrGone
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	if a.kind == "check" {
		http.Error(w, "checks run without a model", http.StatusForbidden)
		return
	}
	asked()
	done, err := s.lim.tunnels.take(ctx, id, slotWait)
	if err != nil {
		http.Error(w, "too many connections of this attempt", http.StatusTooManyRequests)
		return
	}
	defer done()
	dial := s.Cfg.Dial
	if dial == nil {
		dial = (&net.Dialer{Timeout: 10 * time.Second}).DialContext
	}
	out, err := dial(ctx, "tcp", r.Host)
	if err != nil {
		whom := "Anthropic"
		if s.C.Pool != nil {
			whom = "OpenAI"
		}
		s.Log.Warn(whom+" cannot be reached", "host", r.Host, "err", err)
		http.Error(w, whom+" cannot be reached", http.StatusBadGateway)
		return
	}
	defer func() { _ = out.Close() }()
	// Dialling can take seconds, and a stop may have come meanwhile.
	if a, err = s.who(ctx, id); err == nil && (!a.live || a.stopped || s.C.Halted()) {
		err = control.ErrGone
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	in, buf, err := http.NewResponseController(w).Hijack()
	if err != nil {
		s.Log.Warn("tunnel", "err", err)
		return
	}
	defer func() { _ = in.Close() }()
	_ = in.SetDeadline(time.Time{})
	if _, err := io.WriteString(in, "HTTP/1.1 200 Connection established\r\n\r\n"); err != nil {
		return
	}
	over := make(chan struct{})
	var once sync.Once
	end := func() { once.Do(func() { close(over) }) }
	go func() {
		defer end()
		first, names, err := hello(buf)
		for _, n := range names {
			if host, _, _ := net.SplitHostPort(r.Host); !strings.EqualFold(strings.TrimSuffix(n, "."), host) {
				s.Log.Warn("a tunnel was to be used for another server", "attempt", id, "host", r.Host, "name", fmt.Sprintf("%.100q", n))
				return
			}
		}
		if _, werr := out.Write(first); err == nil && werr == nil {
			_, _ = io.Copy(out, buf)
		}
	}()
	go func() { _, _ = io.Copy(in, out); end() }()
	seen := time.Now()
	for {
		select {
		case <-over:
			return
		case <-time.After(tunnelLook):
		}
		if s.C.Halted() {
			return
		}
		look, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		a, err := s.who(look, id)
		cancel()
		if errors.Is(err, control.ErrGone) || err == nil && (!a.live || a.stopped) {
			return
		}
		if err == nil {
			seen = time.Now()
		} else if time.Since(seen) > api.MaxLease {
			return // nobody can say whether there is a stop
		}
	}
}

// budget is what is left of today's.
func (s *Server) budget(ctx context.Context) (usd float64, err error) {
	err = s.C.DB.QueryRow(ctx, `SELECT greatest(daily_usd_cap-(SELECT coalesce(sum(usd),0) FROM usage WHERE at>=date_trunc('day',clock_timestamp())),0)::float8 FROM control`).Scan(&usd)
	return usd, err
}

// The most that one run can have used. A run has the time of one attempt, so even the dearest stays far below.
const (
	maxRunUSD    = 1000
	maxRunTokens = 1_000_000_000
)

// used records what a run of Claude Code on the subscription used, as the worker tells it, and answers with what is left of the day. The worker
// tells it before it sends its result, so an attempt that is over has nothing more to tell.
func (s *Server) used(w http.ResponseWriter, r *http.Request, id int64) error {
	if s.Cfg.Login == "" && s.C.Pool == nil {
		http.Error(w, "only for a fleet that uses a subscription", http.StatusForbidden)
		return nil
	}
	a, err := s.who(r.Context(), id)
	if err != nil {
		return err
	}
	if !a.live {
		return control.ErrGone
	}
	if a.kind != "build" && a.kind != "review" {
		http.Error(w, "only builds and reviews use a model", http.StatusForbidden)
		return nil
	}
	var u api.Usage
	if err := decode(w, r, &u); err != nil {
		return err
	}
	if !(u.USD >= 0 && u.USD <= maxRunUSD) || u.In < 0 || u.In > maxRunTokens || u.Out < 0 || u.Out > maxRunTokens {
		http.Error(w, "usage: a number is out of range", http.StatusBadRequest)
		return nil
	}
	var note string
	switch u.Problem {
	case "":
	case api.LoginRefused:
		note = "Anthropic refuses the subscription's login. It may have run out. Make a new one with: claude setup-token, and store it with: install.sh --renew CLAUDE_CODE_OAUTH_TOKEN"
	case api.PlanUsedUp:
		note = "The subscription's usage limit is reached. Work goes on by itself when the plan allows it again."
	case api.LoginOdd:
		if s.C.Pool == nil {
			http.Error(w, "usage: only a login of Codex has that problem", http.StatusBadRequest)
			return nil
		}
	default:
		http.Error(w, "usage: unknown problem", http.StatusBadRequest)
		return nil
	}
	if s.C.Pool != nil {
		return s.usedCodex(w, r, id, u)
	}
	model := s.C.Cfg.Model
	if model == "" {
		model = defaultModel
	}
	if err := s.book(r.Context(), id, model, u.In, u.Out, u.USD); err != nil {
		return err
	}
	// All workers have the same login: nobody else need find out, and the job is not to blame.
	if u.Problem == api.LoginRefused {
		if _, err := s.C.DB.Exec(r.Context(), `WITH a AS (UPDATE attempts SET refused=true WHERE id=$1) UPDATE control SET refused_at=now()`, id); err != nil {
			return err
		}
	} else if _, err := s.C.DB.Exec(r.Context(), `UPDATE control SET refused_at=NULL WHERE refused_at IS NOT NULL`); err != nil {
		return err
	}
	s.planNote.Store(&note)
	left, err := s.budget(r.Context())
	if err != nil {
		return err
	}
	return reply(w, api.Left{USD: left})
}

func (s *Server) book(ctx context.Context, attempt int64, model string, in, out int64, usd float64) error {
	if usd <= 0 && in <= 0 && out <= 0 {
		return nil
	}
	tag, err := s.C.DB.Exec(ctx, `INSERT INTO usage (at,job_id,attempt_id,model,input_tokens,output_tokens,usd) SELECT clock_timestamp(),job_id,id,$2,$3,$4,$5::float8 FROM attempts WHERE id=$1`,
		attempt, model, in, out, usd)
	if err == nil && tag.RowsAffected() == 0 {
		err = control.ErrGone
	}
	return err
}

// PlanNote is what the owner has to know about the subscription, "" when all is well.
func (s *Server) PlanNote() string {
	if p := s.planNote.Load(); p != nil {
		return *p
	}
	return ""
}
