// Package server is the controller's HTTP side: the attempt API, read-only git, the metered model proxy and the owner's board.
package server

import (
	"bytes"
	"context"
	"crypto/subtle"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/http/cgi"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/medici-finance/assay/fleet/internal/api"
	"github.com/medici-finance/assay/fleet/internal/bodycap"
	"github.com/medici-finance/assay/fleet/internal/control"
	"github.com/medici-finance/assay/fleet/internal/redact"
)

//go:embed ui
var ui embed.FS

// Config holds the secrets of this side, and prices. OperatorToken and ModelKey never leave it.
type Config struct {
	OperatorToken string
	ModelURL      string
	ModelKey      string
	Login         string                                                            // the token of the owner's subscription, used in place of ModelKey; given to builds and reviews, never to a check
	Dial          func(ctx context.Context, network, addr string) (net.Conn, error) // how the tunnel connects; nil = directly
	USDIn, USDOut float64                                                           // per million tokens, for a model without a line in Prices; 0 = the built-in price
	Prices        map[string]Price                                                  // by model
	Betas         []string                                                          // anthropic-beta values that are passed on; empty = the built-in list
}

// Server serves one controller.
type Server struct {
	C   *control.Controller
	Cfg Config
	Log *slog.Logger

	lim      *limits
	planNote atomic.Pointer[string]
}

const maxBody = 96 << 20 // the owner's requests

const beatRoute = "POST /attempt/heartbeat"

// caller says whose token opens a route.
type caller int

const (
	nobody   caller = iota // what a route gets that names no caller
	anyone                 // no token: nothing of a job is told here
	worker                 // the attempt's own
	model                  // the one that is good for model calls only, or the attempt's own
	operator               // the owner's
)

type route struct {
	pattern string
	caller  caller
	f       func(w http.ResponseWriter, r *http.Request, attempt int64) error // attempt is 0 unless the token names one
}

// Handler serves the routes. This and tunnel are the only places where a token is asked for, so no route can be without that.
func (s *Server) Handler() http.Handler {
	s.lim = newLimits()
	mux := http.NewServeMux()
	for _, rt := range s.routes() {
		mux.HandleFunc(rt.pattern, func(w http.ResponseWriter, r *http.Request) {
			attempt, need := s.admit(rt.caller, bearer(r))
			if need != "" {
				http.Error(w, need+" token needed", http.StatusUnauthorized)
				return
			}
			if attempt != 0 {
				done, err := s.lim.of(rt).take(r.Context(), attempt, slotWait)
				if err != nil {
					s.fail(w, err)
					return
				}
				defer done()
			}
			s.fail(w, rt.f(w, r, attempt))
		})
	}
	h := s.standby(mux)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodConnect {
			s.tunnel(w, r) // it has no path that a route could name, and asks for its token itself
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/") {
			// Each request of the board may reach another controller: a connection that is kept could be the one to a controller that froze.
			w.Header().Set("Connection", "close")
		}
		h.ServeHTTP(w, r)
	})
}

// admit says which attempt a token stands for, and which token is needed if this one does not do.
func (s *Server) admit(c caller, token string) (attempt int64, need string) {
	switch c {
	case anyone:
		return 0, ""
	case operator:
		if s.Cfg.OperatorToken == "" || subtle.ConstantTimeCompare([]byte(token), []byte(s.Cfg.OperatorToken)) != 1 {
			return 0, "operator"
		}
		return 0, ""
	case model:
		if id, ok := s.C.ModelAttemptOf(token); ok {
			return id, ""
		}
		return s.admit(worker, token)
	case worker:
		if id, ok := s.C.AttemptOf(token); ok {
			return id, ""
		}
		return 0, "attempt"
	}
	return 0, "another"
}

func (s *Server) routes() []route {
	op := func(f func(http.ResponseWriter, *http.Request) error) func(http.ResponseWriter, *http.Request, int64) error {
		return func(w http.ResponseWriter, r *http.Request, _ int64) error { return f(w, r) }
	}
	root, _ := fs.Sub(ui, "ui")
	files := http.FileServerFS(root)
	return append(s.codexRoutes(op), []route{
		{"GET /healthz", anyone, func(w http.ResponseWriter, r *http.Request, _ int64) error {
			ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
			defer cancel()
			if err := s.C.DB.Ping(ctx); err != nil {
				http.Error(w, "database unreachable", http.StatusServiceUnavailable)
				return nil
			}
			_, _ = io.WriteString(w, "ok\n")
			return nil
		}},
		// Says only that this process answers. A slow database is no reason to take a controller away: it would only make things worse.
		{"GET /livez", anyone, func(w http.ResponseWriter, _ *http.Request, _ int64) error {
			_, _ = io.WriteString(w, "ok\n")
			return nil
		}},
		{"GET /attempt", worker, s.spec},
		{beatRoute, worker, func(w http.ResponseWriter, r *http.Request, id int64) error {
			if err := s.C.Seen(r.Context(), id); err != nil {
				return err
			}
			// The answer is held back for a while, so that a stop reaches the worker as it happens and not when it asks again.
			for end := time.Now().Add(api.BeatHold); r.URL.Query().Has("wait") && time.Now().Before(end); time.Sleep(api.BeatLook) {
				if s.C.Halted() || r.Context().Err() != nil {
					break
				}
			}
			return reply(w, api.Heartbeat{Stop: s.C.Halted()})
		}},
		{"POST /attempt/checkpoint", worker, s.upload(true)},
		{"POST /attempt/result", worker, s.upload(false)},
		{"POST /attempt/usage", worker, s.used},
		{"POST /attempt/login", worker, s.login},
		{"POST /attempt/show", worker, s.show},
		{"/git/repo/", worker, s.git},
		{"POST /model/v1/messages", model, s.model(false)},
		{"POST /model/v1/messages/count_tokens", model, s.model(true)},
		{"GET /api/state", operator, op(s.state)},
		{"GET /api/jobs/{id}", operator, op(s.job)},
		{"POST /api/jobs", operator, op(func(w http.ResponseWriter, r *http.Request) error {
			var jobs []control.NewJob
			if err := decode(w, r, &jobs); err != nil {
				return err
			}
			n, err := s.C.Submit(r.Context(), "owner", jobs)
			if err != nil {
				return err
			}
			return reply(w, map[string]int{"added": n, "already_there": len(jobs) - n})
		})},
		{"POST /api/stop", operator, op(func(w http.ResponseWriter, r *http.Request) error {
			// A caller that gives up waiting has still asked for a stop. The board gives up after two seconds and asks again.
			ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), time.Minute)
			if err := s.C.DB.Stop(ctx, "owner"); err != nil {
				cancel()
				return err
			}
			s.C.Halt(true)
			// The stop holds now. A slow cluster must not keep that from whoever pressed it.
			gone := make(chan struct{})
			go func() {
				defer cancel()
				defer close(gone)
				if err := s.C.Pods.DeleteAll(ctx); err != nil {
					s.Log.Warn("deleting pods on stop; the loop repeats it", "err", err)
				}
			}()
			select {
			case <-gone:
			case <-time.After(500 * time.Millisecond):
			}
			return reply(w, map[string]bool{"stopped": true})
		})},
		{"POST /api/resume", operator, op(func(w http.ResponseWriter, r *http.Request) error {
			defer s.C.Wake()
			if err := s.C.DB.Resume(r.Context(), "owner"); err != nil {
				return err
			}
			return reply(w, map[string]bool{"stopped": false})
		})},
		{"POST /api/settings", operator, op(func(w http.ResponseWriter, r *http.Request) error {
			var set control.Settings
			if err := decode(w, r, &set); err != nil {
				return err
			}
			if err := s.C.Set(r.Context(), "owner", set); err != nil {
				return err
			}
			return s.state(w, r)
		})},
		{"POST /api/jobs/{id}/{act}", operator, op(func(w http.ResponseWriter, r *http.Request) error {
			id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
			if err != nil {
				return fmt.Errorf("%w: job number", control.ErrNo)
			}
			switch r.PathValue("act") {
			case "approve":
				var b struct {
					Head string `json:"head"`
				}
				if err := decode(w, r, &b); err != nil {
					return err
				}
				err = s.C.Approve(r.Context(), "owner", id, b.Head)
			case "sendback":
				var b struct {
					Head string `json:"head"`
					Text string `json:"text"`
				}
				if err := decode(w, r, &b); err != nil {
					return err
				}
				err = s.C.SendBack(r.Context(), "owner", id, b.Head, b.Text)
			case "release":
				err = s.C.Release(r.Context(), "owner", id)
			case "cancel":
				err = s.C.Cancel(r.Context(), "owner", id)
			default:
				err = fmt.Errorf("%w: unknown action", control.ErrNo)
			}
			if err != nil {
				return err
			}
			return reply(w, map[string]bool{"ok": true})
		})},
		{"/", anyone, func(w http.ResponseWriter, r *http.Request, _ int64) error {
			w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; script-src 'self'; frame-ancestors 'none'")
			w.Header().Set("Cache-Control", "no-cache")
			files.ServeHTTP(w, r)
			return nil
		}},
	}...)
}

func bearer(r *http.Request) string {
	if t, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "); ok {
		return t
	}
	return r.Header.Get("x-api-key") // some model clients send the key this way
}

func reply(w http.ResponseWriter, v any) error {
	w.Header().Set("Content-Type", "application/json")
	return json.NewEncoder(w).Encode(v)
}

func decode(w http.ResponseWriter, r *http.Request, v any) error {
	data, err := bodycap.ReadForgeBodyUpTo(http.MaxBytesReader(w, r.Body, maxBody), "request", maxBody)
	if err != nil {
		return fmt.Errorf("%w: %v", control.ErrNo, err)
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		return fmt.Errorf("%w: %v", control.ErrNo, err)
	}
	if _, err := d.Token(); err != io.EOF {
		return fmt.Errorf("%w: one JSON value is expected", control.ErrNo)
	}
	return namedOnce(json.NewDecoder(bytes.NewReader(data)))
}

// namedOnce refuses a value in which a name stands twice: which of the two counts would be anyone's guess. Decode, which has seen
// the value whole, takes names in any case.
func namedOnce(d *json.Decoder) error {
	t, err := d.Token()
	if err != nil || t != json.Delim('{') && t != json.Delim('[') {
		return err
	}
	for seen := map[string]bool{}; d.More(); {
		if t == json.Delim('{') {
			k, err := d.Token()
			if err != nil {
				return err
			}
			name := strings.ToLower(fmt.Sprint(k))
			if seen[name] {
				return fmt.Errorf("%w: %.100q appears twice", control.ErrNo, name)
			}
			seen[name] = true
		}
		if err := namedOnce(d); err != nil {
			return err
		}
	}
	_, err = d.Token()
	return err
}

func (s *Server) fail(w http.ResponseWriter, err error) {
	if err == nil {
		return
	}
	text := redact.String(err.Error())
	switch {
	case errors.Is(err, control.ErrGone):
		http.Error(w, "attempt is over", http.StatusGone)
	case errors.Is(err, errBusy), errors.Is(err, control.ErrBusy):
		w.Header().Set("Retry-After", "5")
		http.Error(w, text, http.StatusServiceUnavailable)
	case errors.Is(err, errTooLarge):
		http.Error(w, text, http.StatusRequestEntityTooLarge)
	case errors.Is(err, control.ErrBad):
		http.Error(w, text, http.StatusUnprocessableEntity)
	case errors.Is(err, control.ErrNo):
		http.Error(w, text, http.StatusConflict)
	default:
		s.Log.Warn("request failed", "err", err)
		http.Error(w, "temporary failure", http.StatusServiceUnavailable) // workers try again
	}
}

type who struct {
	kind          string
	live, stopped bool
	accepted      string // sha256 of the result that ended it
}

func (s *Server) who(ctx context.Context, id int64) (a who, err error) {
	err = s.C.DB.QueryRow(ctx, `SELECT a.kind, a.live, a.result_sha, c.stopped FROM attempts a, control c WHERE a.id=$1`, id).Scan(&a.kind, &a.live, &a.accepted, &a.stopped)
	if errors.Is(err, pgx.ErrNoRows) {
		err = control.ErrGone
	}
	return a, err
}

// spec tells a worker its job. Preparing it loads the saved bundle it starts from, so that much memory is claimed first.
func (s *Server) spec(w http.ResponseWriter, r *http.Request, id int64) error {
	var kind string
	var size int64
	err := s.C.DB.QueryRow(r.Context(), `SELECT a.kind, coalesce(max(octet_length(b.data)),0) FROM attempts a
		LEFT JOIN bundles b ON b.job_id=a.job_id AND b.kind=CASE a.kind WHEN 'build' THEN 'checkpoint' ELSE 'head' END WHERE a.id=$1 AND a.live GROUP BY a.id`, id).Scan(&kind, &size)
	if errors.Is(err, pgx.ErrNoRows) {
		return control.ErrGone
	}
	if err != nil {
		return err
	}
	free, err := take(r.Context(), s.lim.mem, size*storeFactor, slotWait)
	if err != nil {
		return err
	}
	spec, err := s.C.SpecFor(r.Context(), id)
	free()
	if err != nil {
		return err
	}
	if kind != "check" {
		spec.ModelToken = s.C.ModelToken(id)
		if s.C.Pool != nil {
			if spec.Codex, err = s.C.LoginFor(r.Context(), id); err != nil {
				return err
			}
		}
		if s.Cfg.Login != "" {
			spec.Login = s.Cfg.Login
			if spec.BudgetUSD, err = s.budget(r.Context()); err != nil {
				return err
			}
		}
	}
	return reply(w, spec)
}

// git serves fetches only, and shows each attempt main and its own commit.
func (s *Server) git(w http.ResponseWriter, r *http.Request, id int64) error {
	a, err := s.who(r.Context(), id)
	if err != nil {
		return err
	}
	if !a.live {
		return control.ErrGone
	}
	path := strings.TrimPrefix(r.URL.Path, "/git/repo")
	refs := r.Method == "GET" && path == "/info/refs" && r.URL.Query().Get("service") == "git-upload-pack"
	pack := r.Method == "POST" && path == "/git-upload-pack"
	if !refs && !pack {
		http.Error(w, "read only", http.StatusForbidden)
		return nil
	}
	bin, err := exec.LookPath("git")
	if err != nil {
		return err
	}
	done, err := s.lim.reads.take(r.Context(), id, slotWait)
	if err != nil {
		return err
	}
	defer done()
	free, err := take(r.Context(), s.lim.git, 1, slotWait)
	if err != nil {
		return err
	}
	defer free()
	rc := http.NewResponseController(w)
	_ = rc.SetReadDeadline(time.Now().Add(20 * time.Second))
	body, err := bodycap.ReadForgeBodyUpTo(http.MaxBytesReader(w, r.Body, maxGitBody), "request", maxGitBody)
	if err != nil {
		return fmt.Errorf("reading a fetch request: %w", err)
	}
	_ = rc.SetReadDeadline(time.Time{})
	_ = rc.SetWriteDeadline(time.Now().Add(gitTime))
	defer func() { _ = rc.SetWriteDeadline(time.Time{}) }()

	dir := string(s.C.Mirror)
	env := []string{"GIT_PROJECT_ROOT=" + filepath.Dir(dir), "PATH_INFO=/" + filepath.Base(dir) + path, "GIT_HTTP_EXPORT_ALL=1", "GIT_CONFIG_NOSYSTEM=1", "HOME=/nonexistent"}
	config := [][2]string{
		{"transfer.hideRefs", "refs/"}, {"transfer.hideRefs", "!refs/heads/main"}, {"transfer.hideRefs", fmt.Sprintf("!refs/fleet/attempt/%d", id)},
		{"transfer.hideRefs", fmt.Sprintf("!refs/fleet/earlier/%d", id)},
		{"uploadpack.allowAnySHA1InWant", "false"}, {"uploadpack.allowReachableSHA1InWant", "false"}, {"uploadpack.allowTipSHA1InWant", "false"},
		{"safe.directory", "*"},
		// One pack stays near 100 MiB.
		{"pack.threads", "1"}, {"pack.windowMemory", "32m"}, {"pack.deltaCacheSize", "16m"}, {"core.deltaBaseCacheLimit", "16m"},
		{"core.packedGitWindowSize", "8m"}, {"core.packedGitLimit", "64m"}, {"core.bigFileThreshold", "8m"},
	}
	env = append(env, fmt.Sprintf("GIT_CONFIG_COUNT=%d", len(config)))
	for i, kv := range config {
		env = append(env, fmt.Sprintf("GIT_CONFIG_KEY_%d=%s", i, kv[0]), fmt.Sprintf("GIT_CONFIG_VALUE_%d=%s", i, kv[1]))
	}
	// Only these headers reach git. Not Git-Protocol: version 2 serves any commit whose id is known, hidden or not.
	head := http.Header{}
	for _, k := range []string{"Accept", "Content-Type", "Content-Encoding"} {
		if v := r.Header.Get(k); v != "" {
			head.Set(k, v)
		}
	}
	r = r.Clone(r.Context())
	r.Header, r.Body, r.ContentLength, r.TransferEncoding = head, io.NopCloser(bytes.NewReader(body)), int64(len(body)), nil
	h := cgi.Handler{Path: bin, Args: []string{"http-backend"}, Root: "/git/repo", Logger: slog.NewLogLogger(s.Log.Handler(), slog.LevelWarn), Stderr: io.Discard, Env: env}
	h.ServeHTTP(w, r)
	return nil
}
