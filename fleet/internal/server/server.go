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
	"net/http"
	"net/http/cgi"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/medici-finance/assay/fleet/internal/api"
	"github.com/medici-finance/assay/fleet/internal/bodycap"
	"github.com/medici-finance/assay/fleet/internal/control"
)

//go:embed ui
var ui embed.FS

// Config holds the two secrets that stay on this side, and prices.
type Config struct {
	OperatorToken string
	ModelURL      string
	ModelKey      string
	USDIn, USDOut float64          // per million tokens, for a model without a line in Prices; 0 = the built-in price
	Prices        map[string]Price // by model
	Betas         []string         // anthropic-beta values that are passed on; empty = the built-in list
}

// Server serves one controller.
type Server struct {
	C   *control.Controller
	Cfg Config
	Log *slog.Logger

	lim *limits
}

const maxBody = 96 << 20 // the owner's requests

// Handler routes everything.
func (s *Server) Handler() http.Handler {
	s.lim = newLimits()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()
		if err := s.C.DB.Ping(ctx); err != nil {
			http.Error(w, "database unreachable", http.StatusServiceUnavailable)
			return
		}
		_, _ = io.WriteString(w, "ok\n")
	})
	mux.HandleFunc("GET /attempt", s.attempt(s.spec))
	mux.HandleFunc("POST /attempt/heartbeat", s.attempt(func(w http.ResponseWriter, r *http.Request, id int64) error {
		if err := s.C.Seen(r.Context(), id); err != nil {
			return err
		}
		// The answer is held back for a while, so that a stop reaches the worker as it happens and not when it asks again.
		for end := time.Now().Add(2500 * time.Millisecond); r.URL.Query().Has("wait") && time.Now().Before(end); time.Sleep(100 * time.Millisecond) {
			if s.C.Halted() || r.Context().Err() != nil {
				break
			}
		}
		return reply(w, api.Heartbeat{Stop: s.C.Halted()})
	}))
	mux.HandleFunc("POST /attempt/checkpoint", s.attempt(s.upload(true)))
	mux.HandleFunc("POST /attempt/result", s.attempt(s.upload(false)))
	mux.HandleFunc("/git/repo/", s.attempt(s.git))
	mux.HandleFunc("POST /model/v1/messages", s.modelCaller(s.model(false)))
	mux.HandleFunc("POST /model/v1/messages/count_tokens", s.modelCaller(s.model(true)))

	op := func(f func(http.ResponseWriter, *http.Request) error) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			got := bearer(r)
			if s.Cfg.OperatorToken == "" || subtle.ConstantTimeCompare([]byte(got), []byte(s.Cfg.OperatorToken)) != 1 {
				http.Error(w, "operator token needed", http.StatusUnauthorized)
				return
			}
			s.fail(w, f(w, r))
		}
	}
	mux.HandleFunc("GET /api/state", op(s.state))
	mux.HandleFunc("GET /api/jobs/{id}", op(s.job))
	mux.HandleFunc("POST /api/jobs", op(func(w http.ResponseWriter, r *http.Request) error {
		var jobs []control.NewJob
		if err := decode(w, r, &jobs); err != nil {
			return err
		}
		n, err := s.C.Submit(r.Context(), "owner", jobs)
		if err != nil {
			return err
		}
		return reply(w, map[string]int{"added": n, "already_there": len(jobs) - n})
	}))
	mux.HandleFunc("POST /api/stop", op(func(w http.ResponseWriter, r *http.Request) error {
		ctx := context.WithoutCancel(r.Context()) // a caller that gives up waiting has still asked for a stop
		if err := s.C.DB.Stop(ctx, "owner"); err != nil {
			return err
		}
		s.C.Halt(true)
		if err := s.C.Pods.DeleteAll(ctx); err != nil {
			s.Log.Warn("deleting pods on stop; the loop repeats it", "err", err)
		}
		return reply(w, map[string]bool{"stopped": true})
	}))
	mux.HandleFunc("POST /api/resume", op(func(w http.ResponseWriter, r *http.Request) error {
		defer s.C.Wake()
		if err := s.C.DB.Resume(r.Context(), "owner"); err != nil {
			return err
		}
		return reply(w, map[string]bool{"stopped": false})
	}))
	mux.HandleFunc("POST /api/settings", op(func(w http.ResponseWriter, r *http.Request) error {
		var set control.Settings
		if err := decode(w, r, &set); err != nil {
			return err
		}
		if err := s.C.Set(r.Context(), "owner", set); err != nil {
			return err
		}
		return s.state(w, r)
	}))
	mux.HandleFunc("POST /api/jobs/{id}/{act}", op(func(w http.ResponseWriter, r *http.Request) error {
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
	}))
	root, _ := fs.Sub(ui, "ui")
	files := http.FileServerFS(root)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; script-src 'self' 'unsafe-inline'; frame-ancestors 'none'")
		w.Header().Set("Cache-Control", "no-cache")
		files.ServeHTTP(w, r)
	})
	return s.standby(mux)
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
	switch {
	case err == nil:
	case errors.Is(err, control.ErrGone):
		http.Error(w, "attempt is over", http.StatusGone)
	case errors.Is(err, errBusy):
		w.Header().Set("Retry-After", "5")
		http.Error(w, err.Error(), http.StatusServiceUnavailable)
	case errors.Is(err, errTooLarge):
		http.Error(w, err.Error(), http.StatusRequestEntityTooLarge)
	case errors.Is(err, control.ErrBad):
		http.Error(w, err.Error(), http.StatusUnprocessableEntity)
	case errors.Is(err, control.ErrNo):
		http.Error(w, err.Error(), http.StatusConflict)
	default:
		s.Log.Warn("request failed", "err", err)
		http.Error(w, "temporary failure", http.StatusServiceUnavailable) // workers try again
	}
}

func (s *Server) attempt(f func(http.ResponseWriter, *http.Request, int64) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := s.C.AttemptOf(bearer(r))
		if !ok {
			http.Error(w, "attempt token needed", http.StatusUnauthorized)
			return
		}
		s.fail(w, f(w, r, id))
	}
}

// modelCaller takes the token that is good for model calls only, or the attempt's own.
func (s *Server) modelCaller(f func(http.ResponseWriter, *http.Request, int64) error) http.HandlerFunc {
	own := s.attempt(f)
	return func(w http.ResponseWriter, r *http.Request) {
		if id, ok := s.C.ModelAttemptOf(bearer(r)); ok {
			s.fail(w, f(w, r, id))
			return
		}
		own(w, r)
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
	free, err := take(r.Context(), s.lim.mem, min(size*storeFactor, memBudget), slotWait)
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
