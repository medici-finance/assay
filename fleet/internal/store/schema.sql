-- One database holds all fleet state. Applied at controller start; every statement is safe to repeat.
CREATE TABLE IF NOT EXISTS control (
  id              int PRIMARY KEY DEFAULT 1 CHECK (id = 1),
  stopped         boolean NOT NULL DEFAULT false,
  stop_seq        bigint NOT NULL DEFAULT 0,
  stopped_at      timestamptz,
  stopped_by      text NOT NULL DEFAULT '',
  max_workers     int NOT NULL DEFAULT 60 CHECK (max_workers >= 0),
  writes_per_hour int NOT NULL DEFAULT 120 CHECK (writes_per_hour >= 0),
  merge_mode      text NOT NULL DEFAULT 'approve' CHECK (merge_mode IN ('approve','auto')),
  daily_usd_cap   numeric NOT NULL DEFAULT 0 CONSTRAINT control_usd_check CHECK (daily_usd_cap >= 0 AND daily_usd_cap < 'NaN') -- 0 = model calls refused unless a cap is set
);
INSERT INTO control (id) VALUES (1) ON CONFLICT DO NOTHING;

CREATE TABLE IF NOT EXISTS jobs (
  id           bigserial PRIMARY KEY,
  uid          text NOT NULL DEFAULT replace(gen_random_uuid()::text,'-',''), -- names the job on the forge, across databases
  repo         text NOT NULL,
  key          text NOT NULL,                          -- "<stream>/<nn>"
  title        text NOT NULL,
  brief_path   text NOT NULL DEFAULT '',
  brief        text NOT NULL,                          -- text on main when queued: what the worker is told
  checks       jsonb NOT NULL,                         -- frozen checks, as statusgen reads them from the brief
  checks_sha   text NOT NULL,                          -- sha256 of checks
  gate         text NOT NULL DEFAULT 'model' CHECK (gate IN ('model','human')),
  depends      text[] NOT NULL DEFAULT '{}',
  built        boolean NOT NULL DEFAULT false,         -- the work is on main already: only its checks are owed
  chain        int NOT NULL DEFAULT 0,                 -- longest line of jobs waiting for this one
  priority     int NOT NULL DEFAULT 0,
  data_class   text NOT NULL DEFAULT 'real' CHECK (data_class IN ('real','replay','fake')),
  state        text NOT NULL DEFAULT 'queued' CHECK (state IN
               ('queued','building','publishing','reviewing','ready','landing','done','held','failed','cancelled')),
  reason       text NOT NULL DEFAULT '',
  tries        int NOT NULL DEFAULT 0,                 -- wrong results; worker loss is not counted here
  max_tries    int NOT NULL DEFAULT 3,
  losses       int NOT NULL DEFAULT 0,                 -- attempts lost to crashes or stops
  bounces      int NOT NULL DEFAULT 0,                 -- rebuilds because main moved under the change
  feedback     text NOT NULL DEFAULT '',
  base_sha     text NOT NULL DEFAULT '',
  head_sha     text NOT NULL DEFAULT '',
  pr           int NOT NULL DEFAULT 0,
  approved_sha text NOT NULL DEFAULT '',               -- head the owner approved
  approved_by  text NOT NULL DEFAULT '',
  landed_sha   text NOT NULL DEFAULT '',
  ready_at     timestamptz,
  created_at   timestamptz NOT NULL DEFAULT now(),
  updated_at   timestamptz NOT NULL DEFAULT now(),
  done_at      timestamptz,
  UNIQUE (repo, key),
  CHECK (state <> 'done' OR landed_sha <> '')
);
CREATE INDEX IF NOT EXISTS jobs_state ON jobs (state, priority DESC, id);

ALTER TABLE control ADD COLUMN IF NOT EXISTS leader text NOT NULL DEFAULT '';   -- where the controller that leads is reached
ALTER TABLE control ADD COLUMN IF NOT EXISTS refused_at timestamptz;             -- when Anthropic last refused the subscription's login; NULL = it works
ALTER TABLE jobs ADD COLUMN IF NOT EXISTS looked_sha text NOT NULL DEFAULT '';  -- head whose checks proved too little; the owner was asked
ALTER TABLE jobs ADD COLUMN IF NOT EXISTS looked text[] NOT NULL DEFAULT '{}';  -- and about what, for that head
ALTER TABLE jobs ADD COLUMN IF NOT EXISTS idle text NOT NULL DEFAULT '';        -- which checks passed without the change too when they last ran, in words for the owner

CREATE TABLE IF NOT EXISTS attempts (
  id         bigserial PRIMARY KEY,
  job_id     bigint NOT NULL REFERENCES jobs(id),
  kind       text NOT NULL CHECK (kind IN ('build','review','check')),
  n          int NOT NULL,                             -- 1,2,3... within the job; names the pod
  subject    text NOT NULL,                            -- commit the worker is given
  live       boolean NOT NULL DEFAULT true,
  outcome    text NOT NULL DEFAULT '' CHECK (outcome IN ('','ok','wrong','lost','stopped')),
  detail     text NOT NULL DEFAULT '',
  result_sha text NOT NULL DEFAULT '',                 -- sha256 of the accepted result body
  pod        text NOT NULL,
  started_at timestamptz NOT NULL DEFAULT now(),
  seen_at    timestamptz NOT NULL DEFAULT now(),
  running_at timestamptz,
  ended_at   timestamptz,
  UNIQUE (job_id, n),
  CHECK (live = (outcome = ''))
);
ALTER TABLE attempts ADD COLUMN IF NOT EXISTS refused boolean NOT NULL DEFAULT false; -- it ended because of that
ALTER TABLE attempts ADD COLUMN IF NOT EXISTS show text NOT NULL DEFAULT '';        -- the end of what the worker said it was doing, for the owner
CREATE UNIQUE INDEX IF NOT EXISTS one_live_attempt ON attempts (job_id) WHERE live;

CREATE TABLE IF NOT EXISTS candidates (
  id         bigserial PRIMARY KEY,
  job_id     bigint NOT NULL REFERENCES jobs(id),
  sha        text NOT NULL,
  parent_sha text NOT NULL,
  head_sha   text NOT NULL,
  verdict    text NOT NULL DEFAULT '' CHECK (verdict IN ('','pass','fail','stale')),
  created_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (job_id, sha)
);
CREATE INDEX IF NOT EXISTS candidates_sha ON candidates (sha);

CREATE TABLE IF NOT EXISTS evidence (                  -- append-only: who ran what, on which commit, with what result
  id         bigserial PRIMARY KEY,
  job_id     bigint NOT NULL REFERENCES jobs(id),
  attempt_id bigint NOT NULL REFERENCES attempts(id),
  commit_sha text NOT NULL,
  kind       text NOT NULL CHECK (kind IN ('review','check')),
  row_id     text NOT NULL,
  command    text NOT NULL DEFAULT '',
  exit_code  int NOT NULL DEFAULT 0,
  pass       boolean NOT NULL,
  output     text NOT NULL DEFAULT '',                 -- redacted tail
  output_sha text NOT NULL DEFAULT '',
  at         timestamptz NOT NULL DEFAULT now(),
  unknown    boolean NOT NULL DEFAULT false,           -- it did not run or its result says nothing: not a pass, and not a failure of the work
  CHECK (NOT (pass AND unknown)),
  UNIQUE (attempt_id, row_id)
);

CREATE TABLE IF NOT EXISTS bundles (                   -- git objects a restarted controller needs again
  job_id     bigint NOT NULL REFERENCES jobs(id),
  kind       text NOT NULL CHECK (kind IN ('head','checkpoint')),
  sha        text NOT NULL,
  data       bytea NOT NULL,
  at         timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (job_id, kind)
);

CREATE TABLE IF NOT EXISTS effects (                   -- every forge write, wanted in the same transaction as its cause
  id         bigserial PRIMARY KEY,
  key        text NOT NULL UNIQUE,
  job_id     bigint NOT NULL REFERENCES jobs(id),
  kind       text NOT NULL CHECK (kind IN ('push','open_pr','land','close_pr','approve_pr','claim','unclaim')),
  payload    jsonb NOT NULL,
  state      text NOT NULL DEFAULT 'wanted' CHECK (state IN ('wanted','done','dropped')),
  result     jsonb NOT NULL DEFAULT '{}',
  runs       int NOT NULL DEFAULT 0,
  not_before timestamptz NOT NULL DEFAULT now(),
  error      text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  done_at    timestamptz
);
CREATE INDEX IF NOT EXISTS effects_open ON effects (not_before) WHERE state = 'wanted';
DO $$ BEGIN                                            -- databases made before claims, or while the fleet wrote evidence into the repository
  IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname='effects_kind_check' AND conrelid='effects'::regclass
      AND pg_get_constraintdef(oid) LIKE '%unclaim%' AND pg_get_constraintdef(oid) NOT LIKE '%evidence_%') THEN
    DELETE FROM effects WHERE kind LIKE 'evidence\_%';
    ALTER TABLE effects ALTER COLUMN job_id SET NOT NULL, DROP CONSTRAINT IF EXISTS effects_kind_check, ADD CONSTRAINT effects_kind_check
      CHECK (kind IN ('push','open_pr','land','close_pr','approve_pr','claim','unclaim'));
    DROP TABLE IF EXISTS records;
  END IF;
  IF NOT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema=current_schema() AND table_name='evidence' AND column_name='unknown') THEN
    ALTER TABLE evidence ADD COLUMN unknown boolean NOT NULL DEFAULT false, ADD CHECK (NOT (pass AND unknown));
    -- Checks were {id,class,command,expect} then, with an expectation in words. Without a typed one no worker runs them, so they pass nothing.
    UPDATE jobs SET checks=(SELECT coalesce(jsonb_agg(jsonb_build_object('id',k->'id','class','','run',k->'command','text',k->'expect') ORDER BY n),'[]')
      FROM jsonb_array_elements(jobs.checks) WITH ORDINALITY AS x(k,n)) WHERE jsonb_path_exists(checks,'$[*].command');
  END IF;
END $$;
-- Writes of one lane happen one after another. An approval that must wait does not hold up its job.
ALTER TABLE effects ADD COLUMN IF NOT EXISTS lane text GENERATED ALWAYS AS (
  CASE WHEN kind='approve_pr' THEN 'approve:'||job_id ELSE 'job:'||job_id END) STORED;

CREATE TABLE IF NOT EXISTS writes (at timestamptz NOT NULL DEFAULT now(), effect_id bigint NOT NULL);  -- hourly cap
CREATE INDEX IF NOT EXISTS writes_at ON writes (at);

CREATE TABLE IF NOT EXISTS usage (
  id bigserial PRIMARY KEY, at timestamptz NOT NULL DEFAULT now(), job_id bigint NOT NULL, attempt_id bigint NOT NULL,
  model text NOT NULL, input_tokens bigint NOT NULL, output_tokens bigint NOT NULL, usd numeric NOT NULL
);
-- false = the most the call can cost, booked before it is made; it stays so if the outcome is never known
ALTER TABLE usage ADD COLUMN IF NOT EXISTS settled boolean NOT NULL DEFAULT true;
CREATE INDEX IF NOT EXISTS usage_at ON usage (at);

CREATE TABLE IF NOT EXISTS events (                    -- append-only history of every job and of the stop
  id bigserial PRIMARY KEY, at timestamptz NOT NULL DEFAULT now(), job_id bigint, attempt_id bigint,
  kind text NOT NULL, from_state text NOT NULL DEFAULT '', to_state text NOT NULL DEFAULT '',
  actor text NOT NULL, detail text NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS events_job ON events (job_id, id);

-- The pool of Codex logins: who has which. The logins themselves are in OpenBao; nothing of them is ever written here.
CREATE TABLE IF NOT EXISTS logins (
  name    text PRIMARY KEY,
  kind    text NOT NULL CHECK (kind IN ('chatgpt','key')),
  state   text NOT NULL DEFAULT 'ok' CHECK (state IN ('ok','resting','refused','elsewhere')), -- what it is worth once nobody holds it
  note    text NOT NULL DEFAULT '',                    -- why, in words
  since   timestamptz NOT NULL DEFAULT now(),          -- of the state, or of the holder
  until   timestamptz,                                 -- resting: when it may be used again
  holder  bigint UNIQUE,                               -- the one attempt that has it, until its worker is gone and OpenBao knows it is free
  marked  boolean NOT NULL DEFAULT false,              -- OpenBao has the reservation: only now may the worker get it
  version int NOT NULL DEFAULT 0,                      -- of the secret, when the fleet last wrote or judged it
  CHECK (holder IS NOT NULL OR NOT marked)
);

-- Later additions, made once: taking a table lock at every start could get in the way of a stop.
DO $$ BEGIN
  IF NOT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema=current_schema() AND table_name='jobs' AND column_name='brief_seen') THEN
    ALTER TABLE control
      ADD COLUMN intake      text NOT NULL DEFAULT 'off' CONSTRAINT control_intake_check CHECK (intake IN ('off','on')),
      ADD COLUMN intake_sha  text NOT NULL DEFAULT '',     -- main as far as its briefs were taken in
      ADD COLUMN intake_try  timestamptz,                  -- last start of a pass
      ADD COLUMN intake_at   timestamptz,                  -- last finished pass
      ADD COLUMN intake_note text NOT NULL DEFAULT '';     -- what it did, or why it could not
    ALTER TABLE jobs
      ADD COLUMN claimed     boolean NOT NULL DEFAULT false, -- the forge may hold this job's shared claim
      ADD COLUMN claim_at    timestamptz,                  -- date of the claim last seen there; NULL = none
      ADD COLUMN claim_after timestamptz,                  -- the claim could not be had: look again then
      ADD COLUMN brief_seen  text NOT NULL DEFAULT '';     -- the later version of the brief that was noted
  END IF;
  IF NOT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema=current_schema() AND table_name='control' AND column_name='merge_by') THEN
    ALTER TABLE control
      ADD COLUMN merge_by    text NOT NULL DEFAULT '',     -- who said what may merge without a person; '' = nobody yet, so the operator is asked
      ADD COLUMN merge_at    timestamptz;
    UPDATE control SET merge_by='operator', merge_at=now() WHERE merge_mode='auto'; -- that was never the default
  END IF;
  IF NOT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema=current_schema() AND table_name='control' AND column_name='fleet_uid') THEN
    ALTER TABLE control ADD COLUMN fleet_uid text NOT NULL DEFAULT replace(gen_random_uuid()::text,'-',''); -- names this fleet where another one could look
  END IF;
  IF NOT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema=current_schema() AND table_name='jobs' AND column_name='forge_sha') THEN
    ALTER TABLE jobs -- the checks that the forge itself requires before a merge
      ADD COLUMN forge_sha   text NOT NULL DEFAULT '',     -- head that it was last asked about
      ADD COLUMN forge_ok    boolean NOT NULL DEFAULT false, -- they had all passed there, or there are none
      ADD COLUMN forge_at    timestamptz,                  -- when it was asked
      ADD COLUMN forge_since timestamptz;                  -- since when that head waits for them; NULL = it does not
  END IF;
  IF NOT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema=current_schema() AND table_name='logins' AND column_name='prints') THEN
    ALTER TABLE logins
      ADD COLUMN prints      text[] NOT NULL DEFAULT '{}', -- one-way fingerprints, by which the same login under another name is known
      ADD COLUMN saving      int NOT NULL DEFAULT 0,       -- renewed logins on their way to OpenBao: it is not given back before they are there
      ADD COLUMN saving_at   timestamptz,                  -- when the last of them began; a controller may have died with it
      ADD COLUMN cause       text NOT NULL DEFAULT '',     -- what OpenAI last had against it, without numbers: the same for several logins is no fault of theirs
      ADD COLUMN cause_at    timestamptz,
      ADD COLUMN worked      timestamptz;                  -- when a run with it last succeeded
  END IF;
  IF NOT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema=current_schema() AND table_name='logins' AND column_name='cause_jobs') THEN
    ALTER TABLE logins ADD COLUMN cause_jobs bigint[] NOT NULL DEFAULT '{}'; -- the jobs whose workers have said cause: one alone proves nothing
    ALTER TABLE jobs ADD COLUMN turned int NOT NULL DEFAULT 0;               -- attempts since its last result that ended with trouble of their login, which no other job had
  END IF;
  IF NOT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema=current_schema() AND table_name='logins' AND column_name='unsaved') THEN
    ALTER TABLE logins
      ADD COLUMN unsaved     bigint NOT NULL DEFAULT 0,    -- the number of a renewal that OpenBao does not have yet, 0 = none: a controller holds it in memory, the table never does
      ADD COLUMN unsaved_at  timestamptz;                  -- when that controller last said so
  END IF;
  IF NOT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema=current_schema() AND table_name='control' AND column_name='repairs') THEN
    -- off: work on main whose checks fail there is held for the owner, not built again
    ALTER TABLE control ADD COLUMN repairs text NOT NULL DEFAULT 'off' CONSTRAINT control_repairs_check CHECK (repairs IN ('off','on'));
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname='control_usd_check' AND conrelid='control'::regclass) THEN
    ALTER TABLE control ADD CONSTRAINT control_usd_check CHECK (daily_usd_cap >= 0 AND daily_usd_cap < 'NaN'); -- NaN is above every sum: no cap at all
  END IF;
END $$;

CREATE OR REPLACE FUNCTION no_change() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN RAISE EXCEPTION '% is append-only', TG_TABLE_NAME; END $$;
CREATE OR REPLACE TRIGGER events_fixed BEFORE UPDATE OR DELETE ON events FOR EACH ROW EXECUTE FUNCTION no_change();
CREATE OR REPLACE TRIGGER evidence_fixed BEFORE UPDATE OR DELETE ON evidence FOR EACH ROW EXECUTE FUNCTION no_change();
CREATE OR REPLACE TRIGGER events_kept BEFORE TRUNCATE ON events FOR EACH STATEMENT EXECUTE FUNCTION no_change();
CREATE OR REPLACE TRIGGER evidence_kept BEFORE TRUNCATE ON evidence FOR EACH STATEMENT EXECUTE FUNCTION no_change();
