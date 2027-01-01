// Package store opens the one database that holds all fleet state.
package store

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/medici-finance/assay/fleet/internal/api"
	"github.com/medici-finance/assay/fleet/internal/redact"
)

//go:embed schema.sql
var schema string

// DB is the connection pool plus the few operations every part shares.
type DB struct{ *pgxpool.Pool }

// Connect opens the database as it is.
func Connect(ctx context.Context, dsn string) (*DB, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, errors.New("database address is not valid") // never echo it: it holds a password
	}
	cfg.MaxConns = 24
	// A controller that froze or vanished in the middle of a transaction would keep its rows locked, and a stop would wait for them.
	// No transaction here waits for anything but the database, so one that is silent for so long is ended there.
	cfg.AfterConnect = func(ctx context.Context, conn *pgx.Conn) error {
		_, err := conn.Exec(ctx, fmt.Sprintf(`SET idle_in_transaction_session_timeout=%d`, api.FrozenTx.Milliseconds()))
		return err
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	return &DB{pool}, nil
}

// Open connects, waiting up to wait for the server, and applies the schema.
func Open(ctx context.Context, dsn string, wait time.Duration) (*DB, error) {
	db, err := Connect(ctx, dsn)
	if err != nil {
		return nil, err
	}
	pool := db.Pool
	for deadline := time.Now().Add(wait); ; {
		// One applier at a time; concurrent CREATE ... IF NOT EXISTS can otherwise collide.
		err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(7461001)`); err != nil {
				return err
			}
			_, err := tx.Exec(ctx, schema)
			return err
		})
		var pg *pgconn.PgError
		if err == nil {
			return db, nil
		}
		starting := errors.As(err, &pg) && (pg.Code[:2] == "57" || pg.Code == "40P01") // starting up, or a deadlock with a running controller
		if time.Now().After(deadline) || (pg != nil && !starting) {
			pool.Close()
			return nil, fmt.Errorf("database: %w", err)
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(time.Second):
		}
	}
}

// Tx runs f in one transaction.
func (d *DB) Tx(ctx context.Context, f func(pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, d.Pool, f)
}

// Event is one line of the append-only history.
type Event struct {
	Job, Attempt                  int64 // 0 = none
	Kind, From, To, Actor, Detail string
}

// DetailLimit is the number of characters PostgreSQL keeps in a reason or event.
const DetailLimit = 2000

// Log appends e inside tx.
func Log(ctx context.Context, tx pgx.Tx, e Event) error {
	e.Detail = redact.String(e.Detail) // before the cut below
	_, err := tx.Exec(ctx, `INSERT INTO events (job_id,attempt_id,kind,from_state,to_state,actor,detail)
		VALUES (nullif($1,0),nullif($2,0),$3,$4,$5,$6,left($7,$8))`, e.Job, e.Attempt, e.Kind, e.From, e.To, e.Actor, e.Detail, DetailLimit)
	return err
}

// Move changes a job's state and records it. The job row must already be locked by tx.
func Move(ctx context.Context, tx pgx.Tx, job int64, from, to, actor, detail string) error {
	detail = redact.String(detail)
	tag, err := tx.Exec(ctx, `UPDATE jobs SET state=$3, reason=left($4,$5), updated_at=now() WHERE id=$1 AND state=$2`, job, from, to, detail, DetailLimit)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return fmt.Errorf("job %d is no longer %s", job, from)
	}
	return Log(ctx, tx, Event{Job: job, Kind: "state", From: from, To: to, Actor: actor, Detail: detail})
}

// StopChannel is where a stop is announced.
const StopChannel = "fleet_stop"

// Stop turns the one stop on, and in the same transaction ends every live attempt, so every worker's token dies with it.
// It works with only a database connection. Stopping twice is harmless.
func (d *DB) Stop(ctx context.Context, by string) (err error) {
	for range 5 { // a stop must not give up because another transaction got in its way
		if err = d.stop(ctx, by); err == nil {
			// The stop holds from here on. This only makes the controllers see it now instead of at their next look.
			short, cancel := context.WithTimeout(ctx, time.Second)
			defer cancel()
			_, _ = d.Exec(short, "NOTIFY "+StopChannel)
			return nil
		}
	}
	return err
}

func (d *DB) stop(ctx context.Context, by string) error {
	return d.Tx(ctx, func(tx pgx.Tx) error {
		var was bool
		if err := tx.QueryRow(ctx, `SELECT stopped FROM control FOR UPDATE`).Scan(&was); err != nil {
			return err
		}
		if !was {
			if _, err := tx.Exec(ctx, `UPDATE control SET stopped=true, stop_seq=stop_seq+1, stopped_at=clock_timestamp(), stopped_by=$1`, by); err != nil {
				return err
			}
			if err := Log(ctx, tx, Event{Kind: "stop", Actor: by}); err != nil {
				return err
			}
		}
		// Jobs before attempts, in id order: the order every other transaction uses.
		if _, err := tx.Exec(ctx, `SELECT 1 FROM jobs WHERE state='building' OR EXISTS (SELECT 1 FROM attempts a WHERE a.job_id=jobs.id AND a.live) ORDER BY id FOR UPDATE`); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `WITH a AS (UPDATE attempts SET live=false, outcome='stopped', ended_at=now() WHERE live RETURNING id, job_id)
			INSERT INTO events (job_id,attempt_id,kind,actor) SELECT job_id, id, 'attempt-stopped', $1 FROM a`, by); err != nil {
			return err
		}
		// A build starts again after the stop. Reviews and checks keep their stage and get a new attempt.
		_, err := tx.Exec(ctx, `WITH j AS (UPDATE jobs SET state='queued', updated_at=now() WHERE state='building' RETURNING id)
			INSERT INTO events (job_id,kind,from_state,to_state,actor,detail) SELECT id,'state','building','queued',$1,'stopped' FROM j`, by)
		return err
	})
}

// Resume turns the stop off.
func (d *DB) Resume(ctx context.Context, by string) error {
	return d.Tx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE control SET stopped=false, stopped_at=NULL, stopped_by='' WHERE stopped`)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		return Log(ctx, tx, Event{Kind: "resume", Actor: by})
	})
}
