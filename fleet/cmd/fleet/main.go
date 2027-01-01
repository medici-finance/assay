// Command fleet runs the controller, the workers, and the owner's commands.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"log/slog"
	"math"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/medici-finance/assay/fleet/internal/api"
	"github.com/medici-finance/assay/fleet/internal/bao"
	"github.com/medici-finance/assay/fleet/internal/bodycap"
	"github.com/medici-finance/assay/fleet/internal/brief"
	"github.com/medici-finance/assay/fleet/internal/control"
	"github.com/medici-finance/assay/fleet/internal/forge"
	"github.com/medici-finance/assay/fleet/internal/gitx"
	"github.com/medici-finance/assay/fleet/internal/kube"
	"github.com/medici-finance/assay/fleet/internal/redact"
	"github.com/medici-finance/assay/fleet/internal/server"
	"github.com/medici-finance/assay/fleet/internal/store"
	"github.com/medici-finance/assay/fleet/internal/worker"
)

const usage = `fleet controller                 run the service (in the cluster)
fleet worker                     run one attempt (in a worker pod)
fleet stop [--db]                halt every worker now; --db writes the database directly
fleet resume | status            turn the stop off | show the fleet
fleet submit FILE                queue jobs from a JSON file
fleet approve JOB HEAD           let this exact commit land
fleet sendback JOB HEAD TEXT     have this exact commit of a ready or held job done again; TEXT says what must be put right
fleet release JOB | cancel JOB   let a held or failed job go on | end a job
fleet set NAME=VALUE...          max_workers, writes_per_hour, daily_usd_cap, intake (off|on), repairs (off|on):
                                 build work again that is on main and fails its checks there, and merge_mode: what may
                                 merge without a person, approve (nothing) or auto (low-risk jobs)
fleet codex ...                  the pool of Codex logins: add, renew, list, remove, release. A login is read from stdin
fleet briefs ...                 read briefs: "import --dir D --json" makes the file that submit takes

The owner's commands read FLEET_URL (default http://127.0.0.1:8080) and OPERATOR_TOKEN.
`

// stderr takes every message and log line of this program, without the secrets in it.
var stderr = redact.Writer(os.Stderr)

func hideSecrets() {
	log.SetOutput(stderr)
	for _, k := range []string{"DATABASE_URL", "OPERATOR_TOKEN", "ATTEMPT_SECRET", "MODEL_KEY", "CLAUDE_CODE_OAUTH_TOKEN", "FORGE_TOKEN", reviewerPrefix + "FORGE_TOKEN"} {
		redact.Hide(os.Getenv(k))
	}
}

func main() {
	hideSecrets()
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	if os.Args[1] == "controller" && os.Getpid() == 1 {
		os.Exit(asInit())
	}
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer cancel()
	var err error
	args := os.Args[2:]
	switch cmd := os.Args[1]; cmd {
	case "controller":
		err = controller(ctx)
	case "worker":
		os.Exit(worker.Main(ctx))
	case "briefs":
		os.Exit(brief.Main(args))
	case "stop":
		if len(args) == 1 && args[0] == "--db" {
			var db *store.DB
			if db, err = store.Connect(ctx, os.Getenv("DATABASE_URL")); err == nil { // no schema work: nothing may stand in the way of a stop
				err = db.Stop(ctx, "owner")
			}
			break
		}
		err = stop(ctx)
	case "resume":
		err = call(ctx, "POST", "/api/resume", nil)
	case "status":
		err = call(ctx, "GET", "/api/state", nil)
	case "submit":
		var b []byte
		if len(args) != 1 {
			err = errors.New("submit needs a file")
		} else if b, err = os.ReadFile(args[0]); err == nil {
			var left []string
			if b, left, err = submission(b); err == nil {
				err = call(ctx, "POST", "/api/jobs", b)
			}
			for _, l := range left {
				_, _ = fmt.Fprintln(stderr, "left out:", l)
			}
		}
	case "codex":
		err = codexCommand(ctx, args, os.Stdin, os.Stdout)
	case "approve", "release", "cancel":
		if len(args) == 0 || cmd == "approve" && len(args) != 2 {
			err = errors.New("which job?")
			break
		}
		var body []byte
		if cmd == "approve" {
			body, _ = json.Marshal(map[string]string{"head": args[1]})
		}
		err = call(ctx, "POST", "/api/jobs/"+args[0]+"/"+cmd, body)
	case "sendback":
		if len(args) != 3 {
			err = errors.New("sendback needs the job, its commit and one text in quotes")
			break
		}
		body, _ := json.Marshal(map[string]string{"head": args[1], "text": args[2]})
		err = call(ctx, "POST", "/api/jobs/"+args[0]+"/sendback", body)
	case "set":
		m := map[string]any{}
		for _, a := range args {
			k, v, ok := bytes.Cut([]byte(a), []byte("="))
			if !ok {
				err = fmt.Errorf("%q is not NAME=VALUE", a)
				break
			}
			if n, nerr := strconv.ParseFloat(string(v), 64); nerr == nil {
				m[string(k)] = n
			} else {
				m[string(k)] = string(v)
			}
		}
		if err == nil {
			b, _ := json.Marshal(m)
			err = call(ctx, "POST", "/api/settings", b)
		}
	default:
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	// Only for a controller is it no failure to be told to end. A command that was interrupted, a stop above all, may have done nothing.
	if err != nil && (os.Args[1] != "controller" || !errors.Is(err, context.Canceled)) {
		_, _ = fmt.Fprintln(stderr, "fleet:", err)
		os.Exit(1)
	}
}

// submission is what the controller takes of a file that "briefs import --json" made. A brief that could not be read is no job: it is
// left out, with the reason. One that waits for others goes along, because its job waits for them too. Anything else in the file is passed
// on as it stands, for the controller to judge.
func submission(file []byte) (body []byte, left []string, err error) {
	var jobs []json.RawMessage
	if err := json.Unmarshal(file, &jobs); err != nil {
		return nil, nil, fmt.Errorf("the file is no list of jobs: %w", err)
	}
	out := []json.RawMessage{}
	for _, raw := range jobs {
		var j struct {
			Key, Brief, Done, Hold string
			Unread                 bool
		}
		if err := json.Unmarshal(raw, &j); err != nil {
			return nil, nil, fmt.Errorf("the file is no list of jobs: %w", err)
		}
		if j.Unread || j.Key != "" && j.Brief == "" && j.Done == "" {
			why := j.Hold
			if why == "" {
				why = "it has no text"
			}
			left = append(left, j.Key+": "+why)
			continue
		}
		if raw, err = without(raw, "waits", "unread"); err != nil {
			return nil, nil, err
		}
		out = append(out, raw)
	}
	if len(out) == 0 && len(left) > 0 {
		return nil, left, errors.New("nothing in the file can be submitted")
	}
	body, err = json.Marshal(out)
	return body, left, err
}

// without leaves names out of an object and keeps the rest as it is, also a name that stands twice, which the controller refuses.
func without(object json.RawMessage, names ...string) (json.RawMessage, error) {
	d := json.NewDecoder(bytes.NewReader(object))
	if t, err := d.Token(); err != nil || t != json.Delim('{') {
		return object, err
	}
	out := []byte("{")
	for d.More() {
		var v json.RawMessage
		k, err := d.Token()
		if err == nil {
			err = d.Decode(&v)
		}
		if err != nil {
			return nil, err
		}
		if name, _ := k.(string); !slices.Contains(names, name) {
			if len(out) > 1 {
				out = append(out, ',')
			}
			quoted, err := json.Marshal(name)
			if err != nil {
				return nil, err
			}
			out = append(append(append(out, quoted...), ':'), v...)
		}
	}
	return append(out, '}'), nil
}

// stop asks again every second, each time on a new connection and without giving up the earlier ones: a request to a controller that
// has just died hangs, while the next controller would carry on. Stopping twice is harmless.
func stop(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	type answer struct {
		body []byte
		err  error
	}
	answers := make(chan answer)
	ask := func() {
		a := answer{}
		a.body, a.err = request(ctx, "POST", "/api/stop", nil)
		select {
		case answers <- a:
		case <-ctx.Done():
		}
	}
	tick := time.NewTicker(api.StopAgain)
	defer tick.Stop()
	go ask()
	last, asked := errors.New("no answer"), 1
	for {
		select {
		case a := <-answers:
			var no *refusal
			switch {
			case a.err == nil:
				_, err := fmt.Println(string(a.body))
				return err
			case errors.As(a.err, &no) && no.code < 500:
				return a.err // a wrong token does not get better
			}
			last = a.err
		case <-tick.C:
			go ask()
			if asked++; asked == 5 {
				_, _ = fmt.Fprintln(stderr, "fleet: no controller has taken the stop yet; still asking. `fleet stop --db` writes it straight to the database")
			}
		case <-ctx.Done():
			return fmt.Errorf("NOT STOPPED: %w; `fleet stop --db` writes it straight to the database", last)
		}
	}
}

type refusal struct {
	code int
	text string
}

func (r *refusal) Error() string { return r.text }

func call(ctx context.Context, method, path string, body []byte) error {
	b, err := request(ctx, method, path, body)
	if err == nil {
		_, err = fmt.Println(string(b))
	}
	return err
}

func request(ctx context.Context, method, path string, body []byte) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, method, env("FLEET_URL", "http://127.0.0.1:8080")+path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+os.Getenv("OPERATOR_TOKEN"))
	resp, err := (&http.Client{Timeout: 5 * time.Minute, Transport: &http.Transport{Proxy: http.ProxyFromEnvironment, DisableKeepAlives: true}}).Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	b, err := bodycap.ReadForgeBodyUpTo(resp.Body, path, 256<<20)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != 200 {
		return nil, &refusal{resp.StatusCode, fmt.Sprintf("%s: %s", resp.Status, bytes.TrimSpace(b))}
	}
	return b, nil
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func seconds(k string, def int) (time.Duration, error) {
	n, err := strconv.Atoi(env(k, strconv.Itoa(def)))
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("%s must be a number of seconds", k)
	}
	return time.Duration(n) * time.Second, nil
}

// settings reads the controller's environment. need holds what must be there.
func settings() (need map[string]string, cfg control.Config, scfg server.Config, err error) {
	fail := func(err error) (map[string]string, control.Config, server.Config, error) {
		return nil, control.Config{}, server.Config{}, err
	}
	need = map[string]string{}
	for _, k := range []string{"DATABASE_URL", "OPERATOR_TOKEN", "ATTEMPT_SECRET", "FLEET_REPO", "WORKER_IMAGE", "MODEL_URL"} {
		if need[k] = os.Getenv(k); need[k] == "" {
			return fail(fmt.Errorf("%s is not set", k))
		}
	}
	if len(need["ATTEMPT_SECRET"]) < 32 {
		return fail(errors.New("ATTEMPT_SECRET must have at least 32 characters"))
	}
	// Workers have no DNS, so they are told the Service's address, which Kubernetes puts in this process's environment.
	need["FLEET_URL"] = os.Getenv("FLEET_URL")
	if host := os.Getenv("FLEET_CONTROLLER_SERVICE_HOST"); need["FLEET_URL"] == "" && host != "" {
		need["FLEET_URL"] = "http://" + net.JoinHostPort(host, "8080")
	}
	if need["FLEET_URL"] == "" {
		return fail(errors.New("FLEET_URL is not set, and there is no Service fleet-controller to take it from"))
	}
	// These have a place that the manifests in deploy/ know.
	need["MIRROR_DIR"], need["WORKER_NAMESPACE"], need["LISTEN"] = env("MIRROR_DIR", "/var/lib/fleet"), env("WORKER_NAMESPACE", "fleet-work"), env("LISTEN", ":8080")
	var errs []error
	secs := func(k string, def int) time.Duration {
		d, err := seconds(k, def)
		errs = append(errs, err)
		return d
	}
	num := func(k, def string) float64 {
		f, err := strconv.ParseFloat(env(k, def), 64)
		if err != nil || !(f >= 0) || math.IsInf(f, 0) { // NaN too: a wrong price must not be passed over
			errs = append(errs, fmt.Errorf("%s must be a number, 0 or more", k))
		}
		return f
	}
	count := func(k, def string) int {
		n := num(k, def)
		if n < 1 || n > 1e6 {
			errs = append(errs, fmt.Errorf("%s must be a number from 1 to a million", k))
		}
		return int(n)
	}
	lease := secs("LEASE_SECONDS", int(api.MaxLease.Seconds()))
	if lease > api.MaxLease {
		errs = append(errs, fmt.Errorf("LEASE_SECONDS may be %d at most: a stop must end every worker within %s", int(api.MaxLease.Seconds()), api.StopWithin))
	}
	at, err := site(need["FLEET_REPO"])
	errs = append(errs, err)
	cfg = control.Config{Settle: 3 * time.Second, Repo: need["FLEET_REPO"], Site: at, URL: need["FLEET_URL"], Image: need["WORKER_IMAGE"], AttemptSecret: []byte(need["ATTEMPT_SECRET"]),
		CPU: env("WORKER_CPU", "500m"), Memory: env("WORKER_MEMORY", "1Gi"), MemoryLimit: env("WORKER_MEMORY_LIMIT", "4Gi"), Disk: env("WORKER_DISK", "10Gi"),
		CPULimit: os.Getenv("WORKER_CPU_LIMIT"), RuntimeClass: os.Getenv("WORKER_RUNTIME_CLASS"),
		Model: os.Getenv("MODEL"), Lease: lease, BuildLimit: secs("BUILD_LIMIT_SECONDS", 7200), CheckLimit: secs("CHECK_LIMIT_SECONDS", 3600),
		StartLimit: secs("START_LIMIT_SECONDS", 600), MaxStarting: int(num("MAX_STARTING", "20")), MaxLosses: count("MAX_LOSSES", "20"), TrainDepth: count("TRAIN_DEPTH", "8"), ForgeParallel: count("FORGE_PARALLEL", "6"),
		DataClass: env("DATA_CLASS", "real"), IntakeGap: time.Minute,
		Principal: os.Getenv("FLEET_ON_BEHALF_OF"),
		WorkerEnv: map[string]string{}, Protected: brief.CheckPaths, Scope: brief.Undeclared, NotLow: brief.NotLow}
	nodes, err := labels(os.Getenv("WORKER_NODE_SELECTOR"))
	cfg.NodeSelector, errs = nodes, append(errs, err)
	switch v := env("SHARED_CLAIM", "on"); v {
	case "on":
		cfg.Claim = env("CLAIM_NAME", path.Base(cfg.Repo))
	case "off":
	default:
		return fail(fmt.Errorf("SHARED_CLAIM must be on or off, not %q", v))
	}
	for _, k := range []string{"FLEET_AGENT_CMD", "GOPROXY", "GOFLAGS"} {
		if v := os.Getenv("WORKER_ENV_" + k); v != "" {
			cfg.WorkerEnv[k] = v
		}
	}
	if ip := os.Getenv("POD_IP"); ip != "" {
		_, port, err := net.SplitHostPort(need["LISTEN"])
		if err != nil {
			return fail(fmt.Errorf("LISTEN: %w", err))
		}
		cfg.Self = net.JoinHostPort(ip, port)
	}
	scfg = server.Config{OperatorToken: need["OPERATOR_TOKEN"], ModelURL: need["MODEL_URL"], ModelKey: os.Getenv("MODEL_KEY"), USDIn: num("MODEL_USD_IN", "0"), USDOut: num("MODEL_USD_OUT", "0")}
	switch v := env("MODEL_LOGIN", "key"); v {
	case "key":
		if scfg.ModelKey == "" {
			errs = append(errs, errors.New("MODEL_KEY is not set, and MODEL_LOGIN does not say that a subscription is used"))
		}
		if strings.HasPrefix(scfg.ModelKey, "sk-ant-oat") {
			errs = append(errs, errors.New("MODEL_KEY holds the token of a subscription, which works in Claude Code only: set MODEL_LOGIN=subscription and store it as CLAUDE_CODE_OAUTH_TOKEN"))
		}
	case "subscription":
		scfg.Login, scfg.ModelKey = strings.TrimSpace(os.Getenv("CLAUDE_CODE_OAUTH_TOKEN")), ""
		if scfg.Login == "" {
			errs = append(errs, errors.New("MODEL_LOGIN=subscription needs CLAUDE_CODE_OAUTH_TOKEN, which `claude setup-token` makes"))
		}
		if cfg.WorkerEnv["FLEET_AGENT_CMD"] != "" {
			errs = append(errs, errors.New("a subscription works in Claude Code only: leave WORKER_ENV_FLEET_AGENT_CMD empty"))
		}
		if need["MODEL_URL"] != "https://api.anthropic.com" {
			errs = append(errs, errors.New("a subscription works with Anthropic only: MODEL_URL must be https://api.anthropic.com"))
		}
	case "codex":
		scfg.ModelKey = ""
		pool := poolConfig()
		_, err := bao.New(pool)
		errs, cfg.Pool = append(errs, err), &pool
		if v := os.Getenv("CODEX_RUNS_PER_DAY"); v != "" {
			cfg.CodexRuns = count("CODEX_RUNS_PER_DAY", "")
		}
		switch v := env("CODEX_PUBLIC_REPO", "off"); v {
		case "on":
			cfg.CodexPublic = true
		case "off":
		default:
			errs = append(errs, fmt.Errorf("CODEX_PUBLIC_REPO must be on or off, not %q", v))
		}
		if cfg.WorkerEnv["FLEET_AGENT_CMD"] != "" {
			errs = append(errs, errors.New("with MODEL_LOGIN=codex the workers run Codex: leave WORKER_ENV_FLEET_AGENT_CMD empty"))
		}
		if strings.HasPrefix(cfg.Model, "claude-") {
			errs = append(errs, fmt.Errorf("MODEL %s is a model of Anthropic: name one that Codex can use, or leave MODEL empty and Codex chooses", cfg.Model))
			break
		}
		errs = append(errs, scfg.SetCodex(cfg.Model, os.Getenv("MODEL_PRICES"), cfg.CodexRuns))
	default:
		errs = append(errs, fmt.Errorf("MODEL_LOGIN must be key, subscription or codex, not %q", v))
	}
	if cfg.Pool == nil {
		errs = append(errs, scfg.SetModel(cfg.Model, os.Getenv("MODEL_PRICES"), os.Getenv("MODEL_BETAS")))
	}
	if err := errors.Join(errs...); err != nil {
		return fail(err)
	}
	return need, cfg, scfg, nil
}

func controller(ctx context.Context) error {
	debug.SetGCPercent(50)
	log := slog.New(slog.NewJSONHandler(stderr, nil))
	need, cfg, scfg, err := settings()
	if err != nil {
		return err
	}
	tokens, err := forge.TokenFor("", cfg.Site)
	if err != nil {
		return err
	}
	lands, err := forge.New(cfg.Site, tokens)
	if err != nil {
		return err
	}
	reviewer, err := reviewer(cfg.Site, cfg.Principal)
	if err != nil {
		return err
	}
	db, err := store.Open(ctx, need["DATABASE_URL"], 2*time.Minute)
	if err != nil {
		return err
	}
	defer db.Close()
	if _, err := db.Exec(ctx, `UPDATE control SET refused_at=NULL WHERE refused_at IS NOT NULL`); err != nil { // it may have a new login now
		return err
	}
	pods, err := kube.InCluster(need["WORKER_NAMESPACE"])
	if err != nil {
		return err
	}
	mirror, err := gitx.Init(ctx, filepath.Join(need["MIRROR_DIR"], "repo.git"))
	if err != nil {
		return err
	}
	var pool *bao.Client
	if cfg.Pool != nil {
		if pool, err = bao.New(*cfg.Pool); err != nil {
			return err
		}
	}
	c := control.New(control.Deps{Pool: pool, Cfg: cfg, DB: db, Pods: pods, Mirror: mirror, Log: log, Reviewer: reviewer,
		Forge: lands})
	srv := server.NewHTTP(need["LISTEN"], (&server.Server{C: c, Cfg: scfg, Log: log}).Handler())
	failed := make(chan error, 2)
	go func() { failed <- srv.ListenAndServe() }()
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() {
		if err := c.Run(runCtx); err != nil && runCtx.Err() == nil {
			failed <- err
		}
	}()
	log.Info("fleet controller up", "repo", cfg.Repo)
	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
		return server.End(srv, c)
	}
}

// labels reads "key=value,key=value".
func labels(s string) (map[string]string, error) {
	if s == "" {
		return nil, nil
	}
	out := map[string]string{}
	for _, p := range strings.Split(s, ",") {
		k, v, ok := strings.Cut(strings.TrimSpace(p), "=")
		if !ok || k == "" {
			return nil, fmt.Errorf("WORKER_NODE_SELECTOR: %q is not key=value", p)
		}
		out[k] = v
	}
	return out, nil
}
