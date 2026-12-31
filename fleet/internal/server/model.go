package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptrace"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/medici-finance/assay/fleet/internal/control"
)

// Price is what a model costs, in USD per million tokens.
type Price struct {
	In           float64 `json:"in"`
	Out          float64 `json:"out"`
	CacheWrite   float64 `json:"cache_write"`    // kept for 5 minutes
	CacheWrite1h float64 `json:"cache_write_1h"` // kept for an hour
	CacheRead    float64 `json:"cache_read"`
}

// prices are the public rates of December 2026. Where a rate depends on the prompt's length, the higher one is here.
var prices = map[string]Price{
	"claude-fable-5-2":  {8, 40, 10, 16, 0.20},
	"claude-opus-5-6":   {4, 20, 5, 8, 0.20},
	"claude-opus-5-5":   {4, 20, 5, 8, 0.20},
	"claude-opus-5":     {5, 25, 6.25, 10, 0.50},
	"claude-sonnet-5-6": {2, 10, 2.5, 4, 0.10},
	"claude-sonnet-5-5": {2, 10, 2.5, 4, 0.10},
	"claude-haiku-5-5":  {0.5, 2.5, 0.625, 1, 0.05},
}

const defaultModel = "claude-opus-5-6"

// betas an agent may switch on. None of them reaches outside the request.
var betas = []string{"claude-code-20250219", "interleaved-thinking-2025-05-14", "context-management-2025-06-27", "per-turn-control-2026-07-01",
	"mid-conversation-tool-changes-2026-07-01", "mid-conversation-output-config-2026-07-01", "mid-conversation-system-clear-at-2026-08-21",
	"thinking-token-count-2026-05-13", "thinking-display-updates-2026-08-18", "advanced-tool-use-2025-11-20", "effort-2025-11-24",
	"task-budgets-2026-03-13", "prompt-caching-scope-2026-01-05"}

// SetModel fills in prices and betas from settings: a JSON object {"model": {"in":4,"out":20,"cache_write":5,"cache_write_1h":8,
// "cache_read":0.2}} and a comma-separated list. Empty means the defaults above. The model in use must have a price.
func (c *Config) SetModel(model, priceJSON, betaList string) error {
	if priceJSON != "" {
		d := json.NewDecoder(strings.NewReader(priceJSON))
		d.DisallowUnknownFields()
		if err := d.Decode(&c.Prices); err != nil {
			return fmt.Errorf("MODEL_PRICES: %w", err)
		}
	}
	for b := range strings.SplitSeq(betaList, ",") {
		if b = strings.TrimSpace(b); b != "" {
			c.Betas = append(c.Betas, b)
		}
	}
	if model == "" {
		model = defaultModel
	}
	if _, ok := c.price(model); !ok {
		return fmt.Errorf("no price is known for model %s: set MODEL_PRICES", model)
	}
	return nil
}

func (c *Config) price(model string) (Price, bool) {
	if p, ok := c.Prices[model]; ok {
		return p, p.In > 0 && p.Out > 0 && p.CacheWrite > 0 && p.CacheWrite1h > 0 && p.CacheRead > 0
	}
	p, ok := prices[model]
	if c.USDIn > 0 {
		p = Price{In: c.USDIn, Out: p.Out, CacheWrite: 1.25 * c.USDIn, CacheWrite1h: 2 * c.USDIn, CacheRead: 0.1 * c.USDIn}
	}
	if c.USDOut > 0 {
		p.Out = c.USDOut
	}
	return p, ok || p.In > 0 && p.Out > 0
}

func (p Price) cost(u usage, hour bool) float64 {
	w1 := u.Writes.Hour
	w5 := u.CacheCreate - w1
	if hour && u.Writes.Hour+u.Writes.Five == 0 {
		w1, w5 = u.CacheCreate, 0
	}
	return (float64(u.In)*p.In + float64(max(w5, 0))*p.CacheWrite + float64(w1)*p.CacheWrite1h + float64(u.CacheRead)*p.CacheRead + float64(u.Out)*p.Out) / 1e6
}

const (
	maxModelBody = 32 << 20
	modelTime    = 30 * time.Minute
	modelDrain   = 10 * time.Minute // how long a reply is read on for the bill once its worker is gone
	workerStall  = 30 * time.Second
	spendLock    = 7461003
)

var modelHTTP = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

var versionRE = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

func modelError(w http.ResponseWriter, code int, kind, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]any{"type": "error", "error": map[string]string{"type": kind, "message": msg}})
}

// model passes a call on with the real key, if the attempt is live, may use a model, and the most it can cost fits in today's
// money. count_tokens is free and only has to pass the same checks.
func (s *Server) model(count bool) func(http.ResponseWriter, *http.Request, int64) error {
	return func(w http.ResponseWriter, r *http.Request, id int64) error {
		ctx := r.Context()
		a, err := s.who(ctx, id)
		if err != nil {
			return err
		}
		if !a.live || a.stopped {
			return control.ErrGone
		}
		if s.C.Pool != nil {
			modelError(w, http.StatusForbidden, "permission_error", "this fleet's workers run Codex, which speaks to OpenAI itself")
			return nil
		}
		if s.Cfg.Login != "" {
			modelError(w, http.StatusForbidden, "permission_error", "this fleet uses a subscription, which works through Claude Code only")
			return nil
		}
		if a.kind == "check" {
			modelError(w, http.StatusForbidden, "permission_error", "checks run without a model")
			return nil
		}
		done, err := s.lim.calls.take(ctx, id, slotWait)
		if err != nil {
			w.Header().Set("Retry-After", "5")
			modelError(w, http.StatusTooManyRequests, "rate_limit_error", "this attempt has two model calls running already")
			return nil
		}
		defer done()
		body, err := s.spool(w, r, maxModelBody)
		if errors.Is(err, errTooLarge) {
			modelError(w, http.StatusRequestEntityTooLarge, "request_too_large", "at most 32 MiB")
			return nil
		}
		if err != nil {
			return err
		}
		defer body.Close()
		q, err := s.inspect(ctx, body)
		if err == nil && !count && q.maxTokens < 0 {
			err = badRequest("max_tokens is missing")
		}
		var bad badRequest
		if errors.As(err, &bad) {
			modelError(w, http.StatusBadRequest, "invalid_request_error", bad.Error())
			return nil
		}
		if err != nil {
			return err
		}
		model := s.C.Cfg.Model
		if model == "" {
			model = defaultModel
		}
		price, ok := s.Cfg.price(model)
		if !ok {
			return fmt.Errorf("no price for model %s", model)
		}
		// The body may have been long on its way, and this process may have stood still since the money was booked.
		still := func() error {
			a, err := s.who(ctx, id)
			if err == nil && (!a.live || a.stopped || s.C.Halted()) {
				err = control.ErrGone
			}
			return err
		}
		if count {
			if err := still(); err != nil {
				return err
			}
			_, _, err := s.send(w, r, "/v1/messages/count_tokens", body, q, model)
			return err
		}
		in := price.CacheWrite
		if q.cache1h {
			in = price.CacheWrite1h
		}
		most := (float64(q.maxInput())*max(in, price.In) + float64(q.maxTokens)*price.Out) / 1e6
		row, err := s.reserve(ctx, id, model, most)
		var full *errBudget
		if errors.As(err, &full) {
			w.Header().Set("Retry-After", full.after)
			modelError(w, http.StatusTooManyRequests, "rate_limit_error", full.msg)
			return nil
		}
		if err != nil {
			return err
		}
		if err := still(); err != nil {
			s.settle(ctx, row, usage{}, 0) // nothing was sent
			return err
		}
		u, known, err := s.send(w, r, "/v1/messages", body, q, model)
		if known {
			s.settle(ctx, row, u, price.cost(u, q.cache1h))
		} else {
			s.Log.Warn("cost of a model call is unknown; its reservation stays", "attempt", id, "usd", most, "err", err)
		}
		return err
	}
}

func (s *Server) inspect(ctx context.Context, body *spooled) (*modelReq, error) {
	free, err := take(ctx, s.lim.mem, body.size*parseFactor, slotWait)
	if err != nil {
		return nil, err
	}
	defer free()
	return inspect(body, body.size)
}

type errBudget struct{ msg, after string }

func (e *errBudget) Error() string { return e.msg }

// reserve books the most a call can cost before it is made, so that calls side by side cannot pass the cap together. The row
// stays at that amount if this process dies before the outcome is known.
func (s *Server) reserve(ctx context.Context, attempt int64, model string, usd float64) (row int64, err error) {
	free, err := take(ctx, s.lim.spend, 1, slotWait) // so that a queue of calls holds one database connection, not all
	if err != nil {
		return 0, err
	}
	defer free()
	err = s.C.DB.Tx(ctx, func(tx pgx.Tx) error {
		// One reservation at a time. The lock is not the control row's own, which dispatch can hold through a slow fetch; that
		// row is shared, so a stop is either seen here or waits for this and then ends the attempt.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, spendLock); err != nil {
			return err
		}
		var job int64
		var limit, spent, open float64
		err := tx.QueryRow(ctx, `SELECT a.job_id, c.daily_usd_cap::float8 FROM control c, attempts a WHERE NOT c.stopped AND a.id=$1 AND a.live FOR SHARE OF c`, attempt).Scan(&job, &limit)
		if errors.Is(err, pgx.ErrNoRows) {
			return control.ErrGone
		}
		if err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `SELECT coalesce(sum(usd) FILTER (WHERE settled),0)::float8, coalesce(sum(usd) FILTER (WHERE NOT settled),0)::float8
			FROM usage WHERE at>=date_trunc('day',clock_timestamp())`).Scan(&spent, &open); err != nil {
			return err
		}
		if spent+usd > limit {
			return &errBudget{fmt.Sprintf("this call may cost %.2f USD and does not fit in what is left of today's model budget", usd), "60"}
		}
		if spent+open+usd > limit {
			return &errBudget{"today's model budget is held by calls that are still running", "10"}
		}
		return tx.QueryRow(ctx, `INSERT INTO usage (at,job_id,attempt_id,model,input_tokens,output_tokens,usd,settled) VALUES (clock_timestamp(),$1,$2,$3,0,0,$4::float8,false) RETURNING id`,
			job, attempt, model, usd).Scan(&row)
	})
	return row, err
}

func (s *Server) settle(ctx context.Context, row int64, u usage, usd float64) {
	ctx = context.WithoutCancel(ctx) // the money is spent even when the worker is gone
	var err error
	for range 5 {
		c, cancel := context.WithTimeout(ctx, 5*time.Second)
		if u == (usage{}) {
			_, err = s.C.DB.Exec(c, `DELETE FROM usage WHERE id=$1 AND NOT settled`, row)
		} else {
			_, err = s.C.DB.Exec(c, `UPDATE usage SET input_tokens=$2, output_tokens=$3, usd=$4::float8, settled=true WHERE id=$1`, row, u.In+u.CacheCreate+u.CacheRead, u.Out, usd)
		}
		cancel()
		if err == nil {
			return
		}
		time.Sleep(time.Second)
	}
	s.Log.Error("model usage was not recorded; its reservation stays", "usage", row, "err", err)
}

// send makes the call and copies the reply through. It reads the reply to its end even when the worker has gone. known is false
// when the call may have cost something that this side did not get to see.
func (s *Server) send(w http.ResponseWriter, r *http.Request, path string, body io.ReaderAt, q *modelReq, model string) (u usage, known bool, err error) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), modelTime)
	defer cancel()
	defer context.AfterFunc(r.Context(), func() { time.AfterFunc(modelDrain, cancel) })()
	var sent atomic.Bool
	ctx = httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{WroteHeaders: func() { sent.Store(true) }})
	open, n := q.body(body, model)
	if r.URL.Query().Get("beta") == "true" {
		path += "?beta=true"
	}
	req, err := http.NewRequestWithContext(ctx, "POST", s.Cfg.ModelURL+path, open())
	if err != nil {
		return u, true, err
	}
	req.ContentLength = n
	req.GetBody = func() (io.ReadCloser, error) { return open(), nil }
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-api-key", s.Cfg.ModelKey)
	version := r.Header.Get("Anthropic-Version")
	if !versionRE.MatchString(version) {
		version = "2023-06-01"
	}
	req.Header.Set("Anthropic-Version", version)
	if b := s.allowedBetas(r.Header.Values("Anthropic-Beta")); b != "" {
		req.Header.Set("Anthropic-Beta", b)
	}
	resp, err := modelHTTP.Do(req)
	if err != nil {
		return u, !sent.Load(), err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		// About this side's key, not the worker's token.
		return u, true, fmt.Errorf("the model provider refused the fleet's key: %s", resp.Status)
	}
	for _, k := range []string{"Content-Type", "Retry-After", "Request-Id"} {
		if v := resp.Header.Get(k); v != "" {
			w.Header().Set(k, v)
		}
	}
	w.WriteHeader(resp.StatusCode)
	t := tally{stream: strings.HasPrefix(resp.Header.Get("Content-Type"), "text/event-stream")}
	rc := http.NewResponseController(w)
	defer func() { _ = rc.SetWriteDeadline(time.Time{}) }()
	buf := make([]byte, 16<<10)
	gone := false
	for {
		n, rerr := resp.Body.Read(buf)
		t.add(buf[:n])
		if n > 0 && !gone {
			_ = rc.SetWriteDeadline(time.Now().Add(workerStall))
			if _, werr := w.Write(buf[:n]); werr != nil || rc.Flush() != nil {
				gone = true
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			s.Log.Info("model reply cut short", "err", rerr)
			t.broken = true
			break
		}
	}
	if resp.StatusCode != http.StatusOK {
		// A refused or failed call is not billed. A gateway's own error page says nothing about that.
		return u, resp.StatusCode < 500 || bytes.Contains(t.buf, []byte(`"error"`)), nil
	}
	u, known = t.sum()
	return u, known, nil
}

func (s *Server) allowedBetas(asked []string) string {
	allow := s.Cfg.Betas
	if len(allow) == 0 {
		allow = betas
	}
	var out []string
	for b := range strings.SplitSeq(strings.Join(asked, ","), ",") {
		if b = strings.TrimSpace(b); slices.Contains(allow, b) && !slices.Contains(out, b) {
			out = append(out, b)
		}
	}
	return strings.Join(out, ",")
}

type usage struct {
	In          int64 `json:"input_tokens"`
	CacheCreate int64 `json:"cache_creation_input_tokens"`
	CacheRead   int64 `json:"cache_read_input_tokens"`
	Out         int64 `json:"output_tokens"`
	Writes      struct {
		Five int64 `json:"ephemeral_5m_input_tokens"`
		Hour int64 `json:"ephemeral_1h_input_tokens"`
	} `json:"cache_creation"`
}

// tally reads the usage out of a reply as it passes, keeping no more than one event of a stream.
type tally struct {
	stream, broken, ended bool
	buf                   []byte
	over                  bool // the event or reply in buf was too long to keep
	u                     usage
}

const maxReply = 4 << 20 // more than the longest reply; a longer one counts as unknown

func (t *tally) add(p []byte) {
	for t.stream && len(p) > 0 {
		line, rest, end := bytes.Cut(p, []byte("\n"))
		t.keep(line)
		if !end {
			return
		}
		t.event()
		t.buf, t.over, p = t.buf[:0], false, rest
	}
	t.keep(p)
}

func (t *tally) keep(p []byte) {
	if len(t.buf)+len(p) > maxReply {
		t.over = true
		return
	}
	t.buf = append(t.buf, p...)
}

func (t *tally) event() {
	data, ok := bytes.CutPrefix(t.buf, []byte("data:"))
	if !ok || t.over {
		return
	}
	if bytes.Contains(data, []byte(`content_block_delta`)) && !bytes.Contains(data, []byte(`"usage"`)) {
		return
	}
	var e struct {
		Type    string
		Message struct{ Usage usage }
		Usage   usage
	}
	if json.Unmarshal(data, &e) != nil {
		return
	}
	for _, u := range []usage{e.Message.Usage, e.Usage} { // the counts only grow
		t.u.In, t.u.Out = max(t.u.In, u.In), max(t.u.Out, u.Out)
		t.u.CacheCreate, t.u.CacheRead = max(t.u.CacheCreate, u.CacheCreate), max(t.u.CacheRead, u.CacheRead)
		t.u.Writes.Five, t.u.Writes.Hour = max(t.u.Writes.Five, u.Writes.Five), max(t.u.Writes.Hour, u.Writes.Hour)
	}
	t.ended = t.ended || e.Type == "message_stop"
}

// sum is what the reply cost in tokens, if it was seen to its end.
func (t *tally) sum() (usage, bool) {
	if !t.stream && !t.over {
		var m struct{ Usage *usage }
		if json.Unmarshal(t.buf, &m) == nil && m.Usage != nil {
			t.u, t.ended = *m.Usage, true
		}
	}
	return t.u, t.ended && t.u != (usage{}) && (t.stream || !t.broken)
}
