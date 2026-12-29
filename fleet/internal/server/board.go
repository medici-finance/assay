package server

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/medici-finance/assay/fleet/internal/api"
	"github.com/medici-finance/assay/fleet/internal/bodycap"
	"github.com/medici-finance/assay/fleet/internal/control"
	"github.com/medici-finance/assay/fleet/internal/redact"
)

// The board is read straight from the database in one statement each, so it can never disagree with what the controller acts on.
const stateSQL = `SELECT json_build_object(
 'now', now(),
 'control', (SELECT to_json(c) FROM control c),
 'counts', (SELECT coalesce(json_object_agg(state,n),'{}') FROM (SELECT state, count(*) n FROM jobs GROUP BY 1) x),
 'live', (SELECT coalesce(json_agg(json_build_object('attempt',a.id,'job',a.job_id,'key',j.key,'title',j.title,'kind',a.kind,'pod',a.pod,'started_at',a.started_at,'running',a.running_at IS NOT NULL,'seen_s',extract(epoch FROM now()-a.seen_at)::int) ORDER BY a.id),'[]')
          FROM attempts a JOIN jobs j ON j.id=a.job_id WHERE a.live),
 'jobs', (SELECT coalesce(json_agg(x ORDER BY x.updated_at DESC),'[]') FROM (SELECT id,key,title,state,reason,gate,built,CASE WHEN built AND state='ready' THEN coalesce((SELECT k.verdict FROM candidates k WHERE k.job_id=jobs.id AND k.verdict<>'stale' ORDER BY k.id DESC LIMIT 1),'') ELSE '' END AS verdict,data_class,tries,max_tries,losses,pr,head_sha,approved_sha,landed_sha,created_at,updated_at,done_at FROM jobs ORDER BY updated_at DESC LIMIT 1000) x),
 'weeks', (SELECT coalesce(json_agg(x ORDER BY x.week),'[]') FROM (SELECT date_trunc('week',done_at)::date AS week, data_class, count(*) AS done, count(*) FILTER (WHERE NOT EXISTS (SELECT 1 FROM attempts a WHERE a.job_id=jobs.id AND a.outcome='wrong')) AS first_time FROM jobs WHERE state='done' AND done_at>now()-interval '26 weeks' GROUP BY 1,2) x),
 'writes_last_hour', (SELECT count(*) FROM writes WHERE at>now()-interval '1 hour'),
 'writes_waiting', (SELECT count(*) FROM effects WHERE state='wanted' AND (kind<>'approve_pr' OR $1)),
 'owed', json_build_object('reviewer',$1::boolean,'approvals',(SELECT count(*) FROM effects WHERE kind='approve_pr' AND state='wanted')),
 'usd_today', (SELECT coalesce(sum(usd),0) FROM usage WHERE at>=date_trunc('day',now())),
 'usd_total', (SELECT coalesce(sum(usd),0) FROM usage),
 'worker_losses', (SELECT count(*) FROM attempts WHERE outcome='lost'),
 'forge', json_build_object('kind',$2::text,'page',$3::text,'note',$4::text),
 'repo', $7::text,
 'plan', json_build_object('on',$5::boolean,'note',$6::text),
 'pool', json_build_object('on',$8::boolean,'note',$9::text,'runs',$10::int,'runs_today',(SELECT count(*) FROM attempts WHERE $8 AND kind<>'check' AND (running_at>=date_trunc('day',now()) OR live AND running_at IS NULL)),
   'logins',` + loginsSQL + `),
 'stop', (SELECT json_build_object('at',max(at)) FROM events WHERE kind='stop'))::text`

func (s *Server) state(w http.ResponseWriter, r *http.Request) error {
	return s.sql(w, r, stateSQL, s.C.Reviewer != nil, s.C.Cfg.Site.Kind, s.C.Cfg.Site.Page(), s.C.AccountNote(), s.Cfg.Login != "", s.PlanNote(), s.C.Cfg.Repo, s.C.Pool != nil, s.C.PoolNote(), s.C.Cfg.CodexRuns)
}

func (s *Server) job(w http.ResponseWriter, r *http.Request) error {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return fmt.Errorf("%w: job number", control.ErrNo)
	}
	return s.sql(w, r, `SELECT json_build_object('job',to_json(j),
	 'attempts',(SELECT coalesce(json_agg(to_jsonb(a)-'result_sha'-'show' ORDER BY a.id),'[]') FROM attempts a WHERE a.job_id=j.id),
	 'show',(SELECT json_build_object('kind',a.kind,'live',a.live,'text',a.show) FROM attempts a WHERE a.job_id=j.id ORDER BY a.id DESC LIMIT 1),
	 'events',(SELECT coalesce(json_agg(e ORDER BY e.id),'[]') FROM events e WHERE e.job_id=j.id),
	 'evidence',(SELECT coalesce(json_agg(e ORDER BY e.id),'[]') FROM evidence e WHERE e.job_id=j.id),
	 'candidates',(SELECT coalesce(json_agg(k ORDER BY k.id),'[]') FROM candidates k WHERE k.job_id=j.id),
	 'writes',(SELECT coalesce(json_agg(json_build_object('kind',f.kind,'state',f.state,'runs',f.runs,'error',f.error,'done_at',f.done_at) ORDER BY f.id),'[]') FROM effects f WHERE f.job_id=j.id),
	 'usd',(SELECT coalesce(sum(usd),0) FROM usage u WHERE u.job_id=j.id))::text FROM jobs j WHERE j.id=$1`, id)
}

func (s *Server) sql(w http.ResponseWriter, r *http.Request, q string, args ...any) error {
	var out string
	if err := s.C.DB.QueryRow(r.Context(), q, args...).Scan(&out); errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("%w: no such job", control.ErrNo)
	} else if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "application/json")
	_, err := w.Write([]byte(out))
	return err
}

// show keeps the end of what a live worker says it is doing. It is for reading only.
func (s *Server) show(w http.ResponseWriter, r *http.Request, id int64) error {
	const limit = 2 * api.ShowLimit
	b, err := bodycap.ReadForgeBodyUpTo(http.MaxBytesReader(w, r.Body, limit), "show", limit)
	if err != nil {
		return fmt.Errorf("%w: %v", control.ErrNo, err)
	}
	tag, err := s.C.DB.Exec(r.Context(), `UPDATE attempts SET show=$2 WHERE id=$1 AND live`, id, redact.String(strings.ToValidUTF8(string(b), "?")))
	if err == nil && tag.RowsAffected() == 0 {
		return control.ErrGone
	}
	return err
}
