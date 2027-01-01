package store

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/medici-finance/assay/fleet/internal/api"
	"github.com/medici-finance/assay/fleet/internal/testprog"
)

// address makes an empty database and returns where it is; at replaces the server's address in it.
func address(t *testing.T) (dsn func(at string) string, server string) {
	t.Helper()
	admin := testprog.Database(t)
	conn, err := pgx.Connect(t.Context(), admin)
	if err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf("fleet_store_%d_%d", os.Getpid(), rand.Uint32())
	if _, err := conn.Exec(t.Context(), "CREATE DATABASE "+name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = conn.Exec(context.Background(), "DROP DATABASE "+name+" WITH (FORCE)")
		_ = conn.Close(context.Background())
	})
	a := conn.Config()
	return func(at string) string {
		return fmt.Sprintf("postgres://%s:%s@%s/%s?sslmode=disable", a.User, a.Password, at, name)
	}, fmt.Sprintf("%s:%d", a.Host, a.Port)
}

func open(t *testing.T) *DB {
	t.Helper()
	dsn, at := address(t)
	db, err := Open(t.Context(), dsn(at), 20*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	return db
}

func (d *DB) must(t *testing.T, q string, args ...any) {
	t.Helper()
	if _, err := d.Exec(t.Context(), q, args...); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
}

func (d *DB) text(t *testing.T, q string) (s string) {
	t.Helper()
	if err := d.QueryRow(t.Context(), q).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

// A new database starts nothing, spends nothing and lands nothing by itself, and is not stopped.
func TestNewDatabaseIsCautious(t *testing.T) {
	db := open(t)
	if got := db.text(t, `SELECT concat_ws(' ',merge_mode,intake,repairs,daily_usd_cap,stopped,writes_per_hour,max_workers) FROM control`); got != "approve off off 0 f 120 60" {
		t.Error(got)
	}
}

// The database itself refuses what no code should ever write.
func TestDatabaseRefusesNonsense(t *testing.T) {
	db := open(t)
	db.must(t, `INSERT INTO jobs (id,repo,key,title,brief,checks,checks_sha) VALUES (1,'r','a','','','[]',''), (2,'r','b','','','[]','')`)
	db.must(t, `INSERT INTO attempts (id,job_id,kind,n,subject,pod) VALUES (1,1,'check',1,'s','p')`)
	db.must(t, `INSERT INTO evidence (job_id,attempt_id,commit_sha,kind,row_id,pass) VALUES (1,1,'s','check','1',false)`)
	db.must(t, `INSERT INTO candidates (job_id,sha,parent_sha,head_sha) VALUES (1,'c','p','h')`)
	db.must(t, `INSERT INTO effects (key,job_id,kind,payload) VALUES ('k',1,'push','{}')`)
	db.must(t, `INSERT INTO bundles (job_id,kind,sha,data) VALUES (1,'head','s','')`)
	db.must(t, `INSERT INTO events (kind,actor) VALUES ('x','y')`)
	for _, q := range []string{
		`UPDATE control SET writes_per_hour=-1`, `UPDATE control SET max_workers=-1`, `UPDATE control SET merge_mode='yes'`, `UPDATE control SET intake='maybe'`, `UPDATE control SET repairs='maybe'`,
		`UPDATE control SET daily_usd_cap=-1`, `UPDATE control SET daily_usd_cap='NaN'`, `INSERT INTO control (id) VALUES (2)`, `UPDATE control SET stopped=NULL`,
		`UPDATE jobs SET gate='none'`, `UPDATE jobs SET data_class='x'`, `UPDATE jobs SET state='x'`, `UPDATE jobs SET state='done'`, `UPDATE jobs SET key='a' WHERE id=2`,
		`INSERT INTO attempts (job_id,kind,n,subject,pod) VALUES (1,'check',2,'s','p')`, `INSERT INTO attempts (job_id,kind,n,subject,pod,live,outcome) VALUES (1,'check',1,'s','p',false,'lost')`,
		`INSERT INTO attempts (job_id,kind,n,subject,pod) VALUES (2,'x',1,'s','p')`, `INSERT INTO attempts (job_id,kind,n,subject,pod) VALUES (99,'check',1,'s','p')`,
		`UPDATE attempts SET live=false`, `UPDATE attempts SET outcome='ok'`, `UPDATE attempts SET live=false, outcome='maybe'`,
		`INSERT INTO evidence (job_id,attempt_id,commit_sha,kind,row_id,pass) VALUES (1,1,'s','check','1',true)`, `INSERT INTO evidence (job_id,attempt_id,commit_sha,kind,row_id,pass) VALUES (1,99,'s','check','1',true)`,
		`INSERT INTO evidence (job_id,attempt_id,commit_sha,kind,row_id,pass) VALUES (1,1,'s','x','2',true)`,
		`INSERT INTO candidates (job_id,sha,parent_sha,head_sha) VALUES (1,'c','p','h')`, `UPDATE candidates SET verdict='maybe'`,
		`INSERT INTO effects (key,job_id,kind,payload) VALUES ('k',2,'push','{}')`, `UPDATE effects SET state='x'`, `UPDATE effects SET kind='x'`,
		`INSERT INTO effects (key,job_id,kind,payload) VALUES ('n',NULL,'push','{}')`, `INSERT INTO effects (key,job_id,kind,payload) VALUES ('e',1,'evidence_push','{}')`,
		`INSERT INTO evidence (job_id,attempt_id,commit_sha,kind,row_id,pass,unknown) VALUES (1,1,'s','check','3',true,true)`, `UPDATE bundles SET kind='x'`,
		`DELETE FROM events`, `TRUNCATE events`, `TRUNCATE evidence CASCADE`,
	} {
		if _, err := db.Exec(t.Context(), q); err == nil {
			t.Error("took:", q)
		}
	}
	db.must(t, `INSERT INTO effects (key,job_id,kind,payload) VALUES ('a',1,'approve_pr','{}')`)
	if got := db.text(t, `SELECT string_agg(lane,' ' ORDER BY id) FROM effects`); got != "job:1 approve:1" {
		t.Error("lanes:", got)
	}
}

// A database from before the checks were typed: what was owed to the briefs is given up, and a check whose expectation is only in words
// has no form that a run could pass.
func TestOlderDatabaseIsBroughtForward(t *testing.T) {
	db := open(t)
	db.must(t, `ALTER TABLE evidence DROP COLUMN unknown; ALTER TABLE effects ALTER COLUMN job_id DROP NOT NULL, DROP CONSTRAINT effects_kind_check;
		ALTER TABLE effects ADD CONSTRAINT effects_kind_check CHECK (kind IN ('push','open_pr','land','close_pr','approve_pr','evidence_push','evidence_pr','evidence_land','claim','unclaim'));
		CREATE TABLE records (id bigint)`)
	db.must(t, `INSERT INTO jobs (id,repo,key,title,brief,checks,checks_sha) VALUES (1,'r','a','','','[{"id":"1","class":"check:ci","command":"make","expect":"exit 0"},{"id":"2","class":"gate:human","command":"look","expect":"fine"}]','x'), (2,'r','b','','','[]','y')`)
	db.must(t, `INSERT INTO effects (key,job_id,kind,payload) VALUES ('a',1,'push','{}'), ('e',NULL,'evidence_push','{}')`)
	for range 2 {
		again, err := Open(t.Context(), db.Config().ConnString(), 30*time.Second)
		if err != nil {
			t.Fatal(err)
		}
		again.Close()
	}
	if got := db.text(t, `SELECT string_agg(checks::text,' ' ORDER BY id) FROM jobs`); got != `[{"id": "1", "run": "make", "text": "exit 0", "class": ""}, {"id": "2", "run": "look", "text": "fine", "class": ""}] []` {
		t.Error(got)
	}
	if got := db.text(t, `SELECT string_agg(kind,' ')||' '||(to_regclass('records') IS NULL)||' '||(SELECT count(unknown) FROM evidence) FROM effects`); got != "push true 0" {
		t.Error(got)
	}
}

// Many controllers may start on one new database, and again on one that is in use.
func TestSchemaIsAppliedSideBySide(t *testing.T) {
	dsn, at := address(t)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			db, err := Open(t.Context(), dsn(at), 0) // no second try
			if err != nil {
				t.Error(err)
				return
			}
			db.Close()
		})
	}
	wg.Wait()
}

// A database that is starting up is waited for. One that does not exist is reported at once.
func TestOpenWaitsOnlyForAStart(t *testing.T) {
	dsn, at := address(t)
	begin := time.Now()
	if _, err := Open(t.Context(), dsn(at)+"&dbname=not_there", time.Minute); err == nil || time.Since(begin) > 30*time.Second {
		t.Errorf("after %s: %v", time.Since(begin), err)
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	go func() {
		for n := 0; ; n++ {
			c, err := l.Accept()
			if err != nil {
				return
			}
			if n == 0 { // "the database system is starting up"
				_, _ = c.Read(make([]byte, 1000))
				text := "SFATAL\x00VFATAL\x00C57P03\x00Mstarting up\x00\x00"
				_, _ = c.Write(append(binary.BigEndian.AppendUint32([]byte{'E'}, uint32(len(text)+4)), text...))
				_ = c.Close()
				continue
			}
			real, err := net.Dial("tcp", at)
			if err != nil {
				return
			}
			go func() { _, _ = io.Copy(real, c); _ = real.Close() }()
			go func() { _, _ = io.Copy(c, real); _ = c.Close() }()
		}
	}()
	db, err := Open(t.Context(), dsn(l.Addr().String()), time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	db.Close()
}

// The stop is tried again when something gets in its way, counts once however often it is pressed, and is in the history. So is the end of it.
func TestStopIsWrittenOnceAndForSure(t *testing.T) {
	db := open(t)
	db.must(t, `CREATE SEQUENCE s; CREATE FUNCTION trouble() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF nextval('s')<4 THEN RAISE EXCEPTION 'in the way' USING ERRCODE='40P01'; END IF; RETURN NEW; END $$;
		CREATE TRIGGER trouble BEFORE UPDATE ON control FOR EACH ROW EXECUTE FUNCTION trouble()`)
	db.must(t, `INSERT INTO jobs (id,repo,key,title,brief,checks,checks_sha,state) VALUES (1,'r','a','','','[]','','building'), (2,'r','b','','','[]','','reviewing')`)
	db.must(t, `INSERT INTO attempts (job_id,kind,n,subject,pod) VALUES (1,'build',1,'s','p'), (2,'review',1,'s','q')`)
	db.must(t, `UPDATE jobs SET updated_at=now()-interval '1 hour'`)
	for range 2 {
		if err := db.Stop(t.Context(), "kim"); err != nil {
			t.Fatal(err)
		}
	}
	if got := db.text(t, `SELECT string_agg((updated_at>now()-interval '5 minutes')::text,' ' ORDER BY id) FROM jobs`); got != "true false" {
		t.Error("the board says of the jobs that they changed just now:", got)
	}
	for range 2 {
		if err := db.Resume(t.Context(), "kim"); err != nil {
			t.Fatal(err)
		}
		if got := db.text(t, `SELECT count(*)::text FROM events WHERE kind='resume'`); got != "1" {
			t.Error("the end of the stop is in the history so often:", got)
		}
	}
	if got := db.text(t, `SELECT stop_seq||' '||stopped||' '||(SELECT string_agg(state,' ' ORDER BY id) FROM jobs)||' '||(SELECT count(*) FROM attempts WHERE outcome='stopped' AND ended_at IS NOT NULL) FROM control`); got != "1 false queued reviewing 2" {
		t.Error(got)
	}
	if got := db.text(t, `SELECT string_agg(concat_ws(' ',kind,nullif(from_state,''),nullif(to_state,''),actor,nullif(detail,'')),', ' ORDER BY id) FROM events`); got != "stop kim, attempt-stopped kim, attempt-stopped kim, state building queued kim stopped, resume kim" {
		t.Error(got)
	}
}

// A controller that froze or vanished in the middle of a transaction sends nothing more, and its rows stay locked. The database ends such
// a transaction after a few seconds, so the stop gets through.
func TestStopDoesNotWaitForAFrozenController(t *testing.T) {
	db := open(t)
	frozen, err := Connect(t.Context(), db.Config().ConnString())
	if err != nil {
		t.Fatal(err)
	}
	defer frozen.Close()
	var ends string
	if err := frozen.QueryRow(t.Context(), `SELECT extract(epoch FROM current_setting('idle_in_transaction_session_timeout')::interval)::int::text`).Scan(&ends); err != nil || ends != fmt.Sprint(api.FrozenTx.Seconds()) {
		t.Errorf("a frozen transaction ends after %q s, want %s (%v)", ends, api.FrozenTx, err)
	}
	tx, err := frozen.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if _, err := tx.Exec(t.Context(), `SELECT 1 FROM control FOR UPDATE`); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	if err := db.Stop(ctx, "kim"); err != nil {
		t.Errorf("the stop waits for a controller that is gone: %v", err)
	}
}

// The board says since when the fleet is stopped, and by whom. Pressing again changes neither, and the end of the stop clears both.
func TestStopSaysSinceWhenAndByWhom(t *testing.T) {
	db := open(t)
	now := func() string { return db.text(t, `SELECT clock_timestamp()::text`) }
	since := func(from, to string) {
		t.Helper()
		if got := db.text(t, `SELECT coalesce(stopped_at BETWEEN '`+from+`' AND '`+to+`',false)||' '||stopped_by FROM control`); got != "true kim" {
			t.Error("stopped between the two times, by:", got)
		}
	}
	before := now()
	if err := db.Stop(t.Context(), "kim"); err != nil {
		t.Fatal(err)
	}
	after := now()
	since(before, after)
	if err := db.Stop(t.Context(), "lee"); err != nil {
		t.Fatal(err)
	}
	since(before, after)
	if err := db.Resume(t.Context(), "kim"); err != nil {
		t.Fatal(err)
	}
	if got := db.text(t, `SELECT (stopped_at IS NULL)||stopped_by FROM control`); got != "true" {
		t.Error("after the stop:", got)
	}
}

// A job moves only from the state it was thought to be in, and each move is in the history.
func TestMoveOnlyFromTheStateItIsIn(t *testing.T) {
	db := open(t)
	db.must(t, `INSERT INTO jobs (id,repo,key,title,brief,checks,checks_sha,state) VALUES (1,'r','a','','','[]','','ready'), (2,'r','b','','','[]','','ready')`)
	move := func(from, to string) error {
		return db.Tx(t.Context(), func(tx pgx.Tx) error { return Move(t.Context(), tx, 1, from, to, "me", strings.Repeat("x", 3000)) })
	}
	if err := move("queued", "building"); err == nil {
		t.Error("moved out of a state it was not in")
	}
	if err := move("ready", "held"); err != nil {
		t.Fatal(err)
	}
	if got := db.text(t, `SELECT state||' '||length(reason)||' '||(SELECT string_agg(concat_ws(' ',job_id,kind,from_state,to_state,actor,length(detail)),',') FROM events) FROM jobs WHERE id=1`); got != "held 2000 1 state ready held me 2000" {
		t.Error(got)
	}
}

// Of two transactions that wait for each other the database ends one; a start in that place is made again.
func TestOpenSurvivesADeadlockWithAController(t *testing.T) {
	db := open(t)
	db.must(t, `CREATE SEQUENCE s; CREATE FUNCTION trouble() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF nextval('s')<2 THEN RAISE EXCEPTION 'deadlock' USING ERRCODE='40P01'; END IF; RETURN NULL; END $$;
		CREATE TRIGGER trouble BEFORE INSERT ON control FOR EACH ROW EXECUTE FUNCTION trouble()`)
	again, err := Open(t.Context(), db.Config().ConnString(), 30*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	again.Close()
}

// A stop takes its locks in the order of every other transaction: the control row, jobs by their number, then attempts. Otherwise it and
// a transaction under way would wait for each other until the database ends one of them. Two presses at once are one stop.
func TestStopWaitsWithoutHoldingUpOthers(t *testing.T) {
	for name, first := range map[string]string{"a job without a worker": `state='building'`, "a job with one": `state='reviewing'`} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			db := open(t)
			db.must(t, `INSERT INTO jobs (id,repo,key,title,brief,checks,checks_sha,state) VALUES (2,'r','b','','','[]','','reviewing')`) // first on disk, not first in order
			db.must(t, `INSERT INTO jobs (id,repo,key,title,brief,checks,checks_sha,state) VALUES (1,'r','a','','','[]','','building')`)
			db.must(t, `INSERT INTO attempts (job_id,kind,n,subject,pod) VALUES (2,'review',1,'s','q')`)
			other, err := db.Begin(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = other.Rollback(context.Background()) }()
			if _, err := other.Exec(t.Context(), `SET LOCAL idle_in_transaction_session_timeout=0; SET LOCAL lock_timeout='5s'; SELECT 1 FROM jobs WHERE `+first+` FOR UPDATE`); err != nil {
				t.Fatal(err)
			}
			done := make(chan error, 2)
			for range 2 {
				go func() { done <- db.Stop(t.Context(), "kim") }()
			}
			for end := time.Now().Add(30 * time.Second); db.text(t, `SELECT count(*)::text FROM pg_stat_activity WHERE datname=current_database() AND wait_event_type='Lock'`) != "2"; time.Sleep(10 * time.Millisecond) {
				if time.Now().After(end) {
					t.Fatal("the two stops do not wait")
				}
			}
			// It goes on in the order in which a stop takes them, so it does not ask for a job before the one that it has.
			for _, q := range []string{`SELECT 1 FROM jobs WHERE id>=(SELECT min(id) FROM jobs WHERE ` + first + `) ORDER BY id FOR UPDATE`, `UPDATE attempts SET seen_at=now()`} {
				if _, err := other.Exec(t.Context(), q); err != nil {
					t.Fatalf("held up by a stop that waits: %v", err)
				}
			}
			if err := other.Commit(t.Context()); err != nil {
				t.Fatal(err)
			}
			for range 2 {
				if err := <-done; err != nil {
					t.Error(err)
				}
			}
			if got := db.text(t, `SELECT stop_seq||' '||(SELECT count(*) FROM events WHERE kind='stop') FROM control`); got != "1 1" {
				t.Error("two presses at once were counted:", got)
			}
		})
	}
}

// Whoever has given up waiting changes nothing any more.
func TestATransactionEndsWithItsCaller(t *testing.T) {
	db := open(t)
	ctx, cancel := context.WithCancel(t.Context())
	if err := db.Tx(ctx, func(pgx.Tx) error { cancel(); return nil }); err == nil {
		t.Error("committed for a caller who is gone")
	}
	if err := db.Tx(ctx, func(pgx.Tx) error { t.Error("begun for a caller who is gone"); return nil }); err == nil {
		t.Error("no error")
	}
}
