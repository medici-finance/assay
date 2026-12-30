package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/fleet/internal/api"
	"github.com/medici-finance/assay/fleet/internal/bodycap"
	"github.com/medici-finance/assay/fleet/internal/codex"
	"github.com/medici-finance/assay/fleet/internal/control"
)

// codexDefault is what the use is booked under when the owner leaves the choice of the model to Codex.
const codexDefault = "codex"

// SetCodex is SetModel for a fleet whose workers run Codex. What a model of OpenAI costs is not known here, so only a price that the owner has
// given counts. Without one the day is limited by the number of builds and reviews, which the owner then has to set.
func (c *Config) SetCodex(model, priceJSON string, runs int) error {
	if priceJSON != "" {
		d := json.NewDecoder(strings.NewReader(priceJSON))
		d.DisallowUnknownFields()
		if err := d.Decode(&c.Prices); err != nil {
			return fmt.Errorf("MODEL_PRICES: %w", err)
		}
	}
	switch _, known := c.codexPrice(model); {
	case known && runs > 0:
		return fmt.Errorf("the price of %s is known, so the day's money is the limit: leave CODEX_RUNS_PER_DAY empty", model)
	case !known && runs <= 0 && model == "":
		return fmt.Errorf("CODEX_RUNS_PER_DAY is not set. MODEL is empty, so Codex chooses the model and nobody knows its price; say how many builds and reviews may start in a day")
	case !known && runs <= 0:
		return fmt.Errorf("no price is known for model %s: set MODEL_PRICES, or say with CODEX_RUNS_PER_DAY how many builds and reviews may start in a day", model)
	}
	return nil
}

func (c *Config) codexPrice(model string) (Price, bool) {
	p := c.Prices[model]
	if p.CacheRead == 0 { // rather too much than too little
		p.CacheRead = p.In
	}
	if p.CacheWrite == 0 {
		p.CacheWrite = p.In
	}
	return p, model != "" && p.In > 0 && p.Out > 0
}

// usedCodex records what a run of Codex used, and what it says about its login.
func (s *Server) usedCodex(w http.ResponseWriter, r *http.Request, id int64, u api.Usage) error {
	if u.Cached < 0 || u.Write < 0 || u.Cached > u.In || u.Write > u.In-u.Cached {
		http.Error(w, "usage: a number is out of range", http.StatusBadRequest)
		return nil
	}
	model := s.C.Cfg.Model
	price, priced := s.Cfg.codexPrice(model)
	if model == "" {
		model = codexDefault
	}
	usd := 0.0
	if priced {
		usd = (float64(u.In-u.Cached-u.Write)*price.In + float64(u.Cached)*price.CacheRead + float64(u.Write)*price.CacheWrite + float64(u.Out)*price.Out) / 1e6
		usd = min(usd, maxRunUSD) // cached tokens may be counted at the full price here, so this is no reason to refuse
	}
	if err := s.book(r.Context(), id, model, u.In, u.Out, usd); err != nil {
		return err
	}
	if u.Problem != "" {
		var until time.Time
		if u.Until > 0 {
			until = time.Unix(u.Until, 0)
		}
		if err := s.C.LoginProblem(r.Context(), id, u.Problem, until, u.Why); err != nil {
			return err
		}
	} else if u.Out > 0 {
		if err := s.C.LoginWorked(r.Context(), id); err != nil {
			return err
		}
	}
	left := api.Left{}
	if priced {
		var err error
		if left.USD, err = s.budget(r.Context()); err != nil {
			return err
		}
		left.Over = left.USD <= 0
	}
	return reply(w, left)
}

// login takes a renewed auth.json. The answer 200 means that OpenBao has it.
func (s *Server) login(w http.ResponseWriter, r *http.Request, id int64) error {
	if s.C.Pool == nil {
		http.Error(w, "only for a fleet with a pool of logins", http.StatusForbidden)
		return nil
	}
	if r.URL.Query().Has("lost") { // it is renewed, but nothing that can be kept: only the reason comes
		why, err := bodycap.ReadForgeBodyUpTo(http.MaxBytesReader(w, r.Body, 1000), "reason", 1000)
		if err != nil {
			return fmt.Errorf("%w: %v", control.ErrBad, err)
		}
		if err := s.C.LoginProblem(r.Context(), id, api.LoginLost, time.Time{}, string(why)); err != nil {
			return err
		}
		return reply(w, map[string]bool{"saved": false})
	}
	n, err := strconv.ParseInt(r.URL.Query().Get("n"), 10, 64)
	if err != nil || n <= 0 {
		http.Error(w, "login: which save is this?", http.StatusBadRequest)
		return nil
	}
	const limit = 256 << 10
	b, err := bodycap.ReadForgeBodyUpTo(http.MaxBytesReader(w, r.Body, limit), "login", limit)
	if err != nil {
		return fmt.Errorf("%w: %v", control.ErrBad, err)
	}
	if err := s.C.SaveLogin(r.Context(), id, n, string(b)); err != nil {
		return err
	}
	return reply(w, map[string]bool{"saved": true})
}

// End closes the server in good order. A renewed login that is on its way to OpenBao is waited for, also when its worker has long hung up. The
// Deployment's terminationGracePeriodSeconds has to be longer than all of this.
func End(srv *http.Server, c *control.Controller) error {
	quick, done := context.WithTimeout(context.Background(), 5*time.Second)
	defer done()
	err := srv.Shutdown(quick)
	last, done := context.WithTimeout(context.Background(), 35*time.Second)
	defer done()
	c.AwaitSaves(last)
	return err
}

// mayReach says whether the tunnel of an attempt leads to host. With Codex that depends on the kind of login that it has.
func (s *Server) mayReach(r *http.Request, id int64) (bool, error) {
	if s.Cfg.Login != "" {
		return r.Host == loginHost, nil
	}
	if s.C.Pool == nil {
		return false, nil
	}
	var kind string
	err := s.C.DB.QueryRow(r.Context(), `SELECT coalesce((SELECT kind FROM logins WHERE holder=$1 AND marked),'')`, id).Scan(&kind)
	return err == nil && slices.Contains(codex.Hosts(kind), r.Host), err
}

// loginsSQL is the pool as the owner sees it: names and states, and nothing by which a login or its account could be known.
const loginsSQL = `(SELECT coalesce(json_agg(json_build_object('name',l.name,'kind',l.kind,
 'state',CASE WHEN l.unsaved>0 AND a.live IS FALSE THEN 'waiting' WHEN l.state='refused' THEN 'refused' WHEN a.live THEN 'used' WHEN l.holder IS NOT NULL THEN 'returning' WHEN l.state='resting' AND l.until<=now() THEN 'ok' ELSE l.state END,
 'note',l.note,'since',l.since,'until',l.until,'job',a.job_id,'key',j.key,'work',a.kind) ORDER BY l.name),'[]') FROM logins l LEFT JOIN attempts a ON a.id=l.holder LEFT JOIN jobs j ON j.id=a.job_id)`

func (s *Server) codexRoutes(op func(func(http.ResponseWriter, *http.Request) error) func(http.ResponseWriter, *http.Request, int64) error) []route {
	list := func(w http.ResponseWriter, r *http.Request) error {
		return s.sql(w, r, `SELECT json_build_object('on',$1::boolean,'note',$2::text,'logins',`+loginsSQL+`)::text`, s.C.Pool != nil, s.C.PoolNote())
	}
	return []route{
		{"GET /api/codex", operator, op(list)},
		{"POST /api/codex/{name}/{act}", operator, op(func(w http.ResponseWriter, r *http.Request) error {
			var in struct {
				Auth    string `json:"auth"`
				Replace bool   `json:"replace"`
				Force   bool   `json:"force"`
				Ask     string `json:"ask"` // the kind of a login that is not made yet
			}
			if err := decode(w, r, &in); err != nil {
				return err
			}
			name, act := r.PathValue("name"), r.PathValue("act")
			var err error
			switch act {
			case control.AddNew, control.AddRenew:
				if in.Replace {
					act = control.AddReplace
				}
				if in.Ask != "" {
					err = s.C.MayAdd(r.Context(), name, act, in.Ask)
					break
				}
				err = s.C.AddLogin(r.Context(), "owner", name, act, in.Auth)
			case "remove":
				err = s.C.RemoveLogin(r.Context(), "owner", name)
			case "release":
				if in.Force {
					err = s.C.ForceRelease(r.Context(), "owner", name)
				} else {
					err = s.C.ReleaseLogin(r.Context(), "owner", name)
				}
			default:
				err = fmt.Errorf("%w: unknown action", control.ErrNo)
			}
			if err != nil {
				return err
			}
			return list(w, r)
		})},
	}
}
