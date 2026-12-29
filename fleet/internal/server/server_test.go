package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/medici-finance/assay/fleet/internal/api"
	"github.com/medici-finance/assay/fleet/internal/control"
	"github.com/medici-finance/assay/fleet/internal/forge"
	"github.com/medici-finance/assay/fleet/internal/gitx"
	"github.com/medici-finance/assay/fleet/internal/store"
)

type fix struct {
	t   *testing.T
	db  *store.DB
	c   *control.Controller
	s   *Server
	url string
	up  http.HandlerFunc // the model provider
}

// setup makes n jobs, each with one live attempt of the same number.
func setup(t *testing.T, n int, kind string, cfg Config) *fix {
	t.Helper()
	dsn := os.Getenv("FLEET_TEST_DSN")
	if dsn == "" {
		t.Skip("FLEET_TEST_DSN is not set: these tests need a disposable PostgreSQL")
	}
	ctx := context.Background()
	admin, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf("fleet_srv_%d_%d", os.Getpid(), rand.Uint32())
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatal(err)
	}
	a := admin.Config()
	db, err := store.Open(ctx, fmt.Sprintf("postgres://%s:%s@%s:%d/%s?sslmode=disable", a.User, a.Password, a.Host, a.Port, name), 10*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		db.Close()
		_, _ = admin.Exec(ctx, "DROP DATABASE "+name+" WITH (FORCE)")
		_ = admin.Close(ctx)
	})
	f := &fix{t: t, db: db}
	f.exec(`UPDATE control SET daily_usd_cap=1000`)
	f.exec(`INSERT INTO jobs (repo,key,title,brief,checks,checks_sha,state) SELECT 'r','k'||i,'t','b','[]','','building' FROM generate_series(1,$1::int) i`, n)
	f.exec(`INSERT INTO attempts (id,job_id,kind,n,subject,pod) SELECT i,i,$2,1,'','p' FROM generate_series(1,$1::int) i`, n, kind)
	mirror, err := gitx.Init(ctx, filepath.Join(t.TempDir(), "repo.git"))
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	f.c = control.New(control.Deps{DB: db, Mirror: mirror, Forge: noForge{}, Log: log, Cfg: control.Config{AttemptSecret: []byte("s"), Model: "claude-opus-5-6", Lease: time.Minute}})
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { f.up(w, r) }))
	t.Cleanup(up.Close)
	cfg.ModelURL, cfg.ModelKey = up.URL, "real"
	f.s = &Server{C: f.c, Cfg: cfg, Log: log}
	h := httptest.NewUnstartedServer(nil)
	h.Config = NewHTTP("", f.s.Handler())
	h.Start()
	t.Cleanup(h.Close)
	f.url = h.URL
	return f
}

type noForge struct{ forge.Forge }

func (noForge) Fetch(context.Context, string, string) (string, error) {
	return strings.Repeat("0", 40), nil
}

func (f *fix) exec(q string, args ...any) {
	f.t.Helper()
	if _, err := f.db.Exec(context.Background(), q, args...); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fix) usd() (settled, open float64) {
	f.t.Helper()
	if err := f.db.QueryRow(context.Background(), `SELECT coalesce(sum(usd) FILTER (WHERE settled),0)::float8, coalesce(sum(usd) FILTER (WHERE NOT settled),0)::float8 FROM usage`).Scan(&settled, &open); err != nil {
		f.t.Fatal(err)
	}
	return
}

func (f *fix) do(ctx context.Context, method, path, token string, body io.Reader) (int, string) {
	f.t.Helper()
	q, err := http.NewRequestWithContext(ctx, method, f.url+path, body)
	if err != nil {
		f.t.Fatal(err)
	}
	if fl, ok := body.(*filler); ok {
		q.ContentLength = fl.n
	}
	q.Header.Set("Authorization", "Bearer "+token)
	r, err := http.DefaultClient.Do(q)
	if err != nil {
		return 0, err.Error()
	}
	defer func() { _ = r.Body.Close() }()
	b, _ := io.ReadAll(r.Body)
	return r.StatusCode, string(b)
}

func (f *fix) call(attempt int64, body string) (int, string) {
	return f.do(context.Background(), "POST", "/model/v1/messages", f.c.Token(attempt), strings.NewReader(body))
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(2 * time.Minute); !ok(); time.Sleep(50 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("never happened: " + what)
		}
	}
}

const answer = `{"model":"m","usage":{"input_tokens":0,"output_tokens":40000}}` // 1 USD at 25

func TestSpendCapHoldsForParallelCalls(t *testing.T) {
	f := setup(t, 30, "build", Config{USDOut: 25})
	f.exec(`UPDATE control SET daily_usd_cap=2.5`)
	var calls, busy, most atomic.Int64
	f.up = func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		most.Store(max(most.Load(), busy.Add(1)))
		time.Sleep(time.Second)
		busy.Add(-1)
		_, _ = io.WriteString(w, answer)
	}
	var wg sync.WaitGroup
	for i := range 60 {
		wg.Go(func() { f.call(int64(i%30+1), `{"max_tokens":40000,"messages":[]}`) })
	}
	wg.Wait()
	usd, open := f.usd()
	if calls.Load() != 2 || usd != 2 || open != 0 {
		t.Errorf("cap 2.50 USD: %d calls went out, %.2f USD spent, %.2f USD still held", calls.Load(), usd, open)
	}
}

func TestTwoModelCallsPerAttempt(t *testing.T) {
	f := setup(t, 1, "build", Config{})
	var busy, most atomic.Int64
	f.up = func(w http.ResponseWriter, r *http.Request) {
		most.Store(max(most.Load(), busy.Add(1)))
		time.Sleep(200 * time.Millisecond)
		busy.Add(-1)
		_, _ = io.WriteString(w, answer)
	}
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if code, b := f.call(1, `{"max_tokens":10,"messages":[]}`); code != 200 {
				t.Errorf("%d %s", code, b)
			}
		})
	}
	wg.Wait()
	if most.Load() != 2 {
		t.Errorf("%d calls ran at once", most.Load())
	}
}

const stream = `event: message_start
data: {"type":"message_start","message":{"model":"claude-opus-5-6","usage":{"input_tokens":1000000,"cache_creation_input_tokens":3000000,"cache_read_input_tokens":10000000,"output_tokens":1,"cache_creation":{"ephemeral_5m_input_tokens":2000000,"ephemeral_1h_input_tokens":1000000}}}}

`

func TestReplyIsBilledWhenTheWorkerHasGone(t *testing.T) {
	f := setup(t, 1, "build", Config{})
	gone := make(chan struct{})
	f.up = func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, stream)
		w.(http.Flusher).Flush()
		<-gone
		time.Sleep(200 * time.Millisecond)
		for range 1000 { // more than the sockets hold
			_, _ = io.WriteString(w, `data: {"type":"content_block_delta","delta":{"text":"`+strings.Repeat("x", 1000)+"\"}}\n\n")
		}
		_, _ = io.WriteString(w, "data: {\"type\":\"message_delta\",\"usage\":{\"output_tokens\":1000000}}\n\ndata: {\"type\":\"message_stop\"}\n\n")
	}
	ctx, cancel := context.WithCancel(context.Background())
	q, _ := http.NewRequestWithContext(ctx, "POST", f.url+"/model/v1/messages", strings.NewReader(`{"max_tokens":10,"stream":true,"messages":[]}`))
	q.Header.Set("Authorization", "Bearer "+f.c.Token(1))
	r, err := http.DefaultClient.Do(q)
	if err != nil {
		t.Fatal(err)
	}
	if _, open := f.usd(); open == 0 {
		t.Error("nothing is held while the call runs")
	}
	cancel()
	_ = r.Body.Close()
	close(gone)
	// 1M in at 4, 2M written at 5, 1M written for an hour at 8, 10M read at 0.20, 1M out at 20.
	eventually(t, "44 USD on the bill", func() bool { usd, open := f.usd(); return usd == 44 && open == 0 })
}

func TestReservationOutcomes(t *testing.T) {
	for _, tc := range []struct {
		name          string
		up            http.HandlerFunc
		settled, held bool
	}{
		{"cut in the middle", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = io.WriteString(w, stream)
			w.(http.Flusher).Flush()
			panic(http.ErrAbortHandler)
		}, false, true},
		{"whole to look at, but cut", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Length", "9999")
			_, _ = io.WriteString(w, answer)
		}, false, true},
		{"no answer", func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) }, false, true},
		{"overloaded", func(w http.ResponseWriter, r *http.Request) {
			modelError(w, 529, "overloaded_error", "busy")
		}, false, false},
		{"gateway page", func(w http.ResponseWriter, r *http.Request) { http.Error(w, "timeout", http.StatusGatewayTimeout) }, false, true},
		{"refused key", func(w http.ResponseWriter, r *http.Request) { modelError(w, 401, "authentication_error", "key") }, false, false},
		{"fine", func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, answer) }, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := setup(t, 1, "build", Config{})
			f.up = tc.up
			code, _ := f.call(1, `{"max_tokens":10,"messages":[]}`)
			if code == 401 {
				t.Error("a refused fleet key must not look like a refused worker")
			}
			for end := time.Now().Add(time.Minute); ; time.Sleep(20 * time.Millisecond) { // it is written after the answer
				usd, open := f.usd()
				if (usd > 0) == tc.settled && (open > 0) == tc.held {
					break
				}
				if time.Now().After(end) {
					t.Fatalf("settled %.4f, held %.4f", usd, open)
				}
			}
		})
	}
	f := setup(t, 1, "build", Config{})
	f.s.Cfg.ModelURL = "http://127.0.0.1:1"
	if code, _ := f.call(1, `{"max_tokens":10,"messages":[]}`); code != 503 {
		t.Errorf("no provider: %d", code)
	}
	if usd, open := f.usd(); usd+open != 0 {
		t.Errorf("a call that never left holds %.4f", usd+open)
	}
}

func TestModelRequestIsRewritten(t *testing.T) {
	f := setup(t, 1, "build", Config{})
	var got, path string
	var head http.Header
	f.up = func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got, head, path = string(b), r.Header, r.URL.String()
		_, _ = io.WriteString(w, answer)
	}
	q, _ := http.NewRequest("POST", f.url+"/model/v1/messages?beta=true&x=1", strings.NewReader(
		`{ "model":"claude-fable-5-2","speed":"fast", "messages" : [ {"role":"user","content":[{"type":"tool_use","input":{"z":1, "a":"<é\u00e9>"}}]} ],"max_tokens": 5,"temperature":0}`))
	q.Header.Set("x-api-key", f.c.ModelToken(1))
	q.Header.Set("Anthropic-Beta", "mcp-client-2025-11-20, effort-2025-11-24")
	q.Header.Add("Anthropic-Beta", "files-api-2025-04-14")
	r, err := http.DefaultClient.Do(q)
	if err != nil || r.StatusCode != 200 {
		t.Fatal(r, err)
	}
	_ = r.Body.Close()
	if want := `{"model":"claude-opus-5-6","messages" : [ {"role":"user","content":[{"type":"tool_use","input":{"z":1, "a":"<é\u00e9>"}}]} ],"max_tokens": 5}`; got != want {
		t.Errorf("sent on:\n%s\nwant:\n%s", got, want)
	}
	if head.Get("X-Api-Key") != "real" || head.Get("Anthropic-Beta") != "effort-2025-11-24" || head.Get("Authorization") != "" || path != "/v1/messages?beta=true" {
		t.Errorf("%s %v", path, head)
	}
	if code, b := f.do(context.Background(), "POST", "/model/v1/messages/count_tokens", f.c.Token(1), strings.NewReader(`{"messages":[]}`)); code != 200 || path != "/v1/messages/count_tokens" {
		t.Errorf("count_tokens: %d %s, sent to %s", code, b, path)
	}
	path, f.s.C.Cfg.Model = "", "no-such-model"
	for _, p := range []string{"/model/v1/messages", "/model/v1/messages/count_tokens"} {
		if code, _ := f.do(context.Background(), "POST", p, f.c.Token(1), strings.NewReader(`{"max_tokens":1,"messages":[]}`)); code < 500 || path != "" {
			t.Errorf("a model without a price: %s answers %d, sent to %q", p, code, path)
		}
	}
}

func TestModelRequestRules(t *testing.T) {
	msg := func(block string) string { return `{"messages":[{"role":"user","content":[` + block + `]}]}` }
	for body, ok := range map[string]bool{
		`{"system":"x","messages":[{"role":"user","content":"hi"}],"stream":true,"thinking":{"type":"adaptive"},"output_config":{"effort":"high","format":{"type":"json_schema","schema":{"properties":{"url":{}}}}}}`: true,
		`{"tools":[{"name":"a","input_schema":{"properties":{"url":{"type":"string"}}}},{"type":"custom","name":"b"},{"type":"bash_20250124","name":"bash"},{"type":"text_editor_20250728","name":"e"}]}`:              true,
		`{"context_management":{"edits":[{"type":"clear_thinking_20251015","keep":"all"}]}}`:                                                                                                                           true,
		msg(`{"type":"tool_use","id":"i","name":"n","input":{"url":"https://x","type":"url"}},{"type":"tool_reference","tool_name":"x"}`):                                                                              true,
		msg(`{"type":"tool_result","tool_use_id":"i","content":[{"type":"image","source":{"type":"base64","media_type":"image/png","data":""}}]}`):                                                                     true,
		msg(`{"type":"tool_addition","tool":{"type":"tool_reference","name":"x"}}`):                                                                                                                                    true,

		`{"tools":[{"type":"web_search_20260318","name":"web_search"}]}`:         false,
		`{"tools":[{"type":"web_fetch_20260318","name":"web_fetch"}]}`:           false,
		`{"tools":[{"type":"code_execution_20260521","name":"code_execution"}]}`: false,
		`{"tools":[{"type":"mcp_toolset","mcp_server_name":"x"}]}`:               false,
		`{"tools":[{"type":"web_fetch_20260318","type":"custom"}]}`:              false,
		`{"tools":[{"type":"web_fetch_20260318","Type":"custom"}]}`:              false,
		`{"tools":[],"tools":[]}`:                                                false,
		`{"mcp_servers":[{"type":"url","url":"https://x"}]}`:                     false,
		`{"container":"c"}`:     false,
		`{"thread":{"id":"x"}}`: false,
		`{"context_management":{"edits":[{"type":"compact_20260112"}]}}`:                                                                false,
		msg(`{"type":"image","source":{"type":"url","url":"https://x"}}`):                                                               false,
		msg(`{"type":"document","source":{"type":"file","file_id":"f"}}`):                                                               false,
		msg(`{"type":"tool_result","tool_use_id":"i","content":[{"type":"document","source":{"type":"url","url":"https://x"}}]}`):       false,
		msg(`{"type":"document","source":{"type":"content","content":[{"type":"image","source":{"type":"url","url":"https://x"}}]}}`):   false,
		msg(`{"type":"container_upload","file_id":"f"}`):                                                                                false,
		msg(`{"type":"tool_addition","tool":{"type":"tool_definition","definition":{"type":"web_fetch_20260318","name":"web_fetch"}}}`): false,
		msg(`{"type":"text","text":` + strings.Repeat("[", 200) + strings.Repeat("]", 200) + `}`):                                       false,
		msg(`{"type":"server_tool_use","id":"i","name":"n","input":{}}`):                                                                false, msg(`{"text":"no type"}`): false,
		`{"messages":[{"role":"user","content":{"type":"text","text":"x"}}]}`: false, `{"system":{"type":"text","text":"x"}}`: false,
		msg(`{"type":"text","text":"x","cache_control":{"type":"ephemeral","ttl":3600}}`): false, msg(`{"type":"text","text":"x","cache_control":{"type":"ephemeral","ttl":"1h"}}`): true,
		`{"messages":[]} {}`: false, `[]`: false, `{"messages":`: false, `{"max_tokens":-1}`: false, `{"max_tokens":1e3}`: false,
	} {
		if _, err := inspect(strings.NewReader(body), int64(len(body))); (err == nil) != ok {
			t.Errorf("allowed=%v (%v), want %v: %.200s", err == nil, err, ok, body)
		}
	}
	body := msg(`{"type":"document","source":{"type":"base64","media_type":"application/pdf","data":"AAAA"}}`)
	if q, _ := inspect(strings.NewReader(body), int64(len(body))); q.maxInput() != contextTokens {
		t.Error("a PDF's pages do not show in its size")
	}
	body = msg(`{"type":"image","source":{"type":"base64","media_type":"image/png","data":"` + strings.Repeat("A", 400_000) + `"}}`)
	if q, err := inspect(strings.NewReader(body), int64(len(body))); err != nil || q.maxInput() < imageTokens || q.maxInput() > 20*imageTokens {
		t.Errorf("an image costs what an image costs, not what its text would: %d", q.maxInput())
	}
}

// filler is n bytes that take no memory: a JSON string, or noise.
type filler struct {
	n, at      int64
	head, tail string
}

var noise = strings.Repeat("A", 64<<10)

func (f *filler) Read(p []byte) (int, error) {
	if f.at == f.n {
		return 0, io.EOF
	}
	p = p[:min(int64(len(p)), f.n-f.at)]
	for i := 0; i < len(p); {
		i += copy(p[i:], noise)
	}
	if f.at < int64(len(f.head)) {
		copy(p, f.head[f.at:])
	}
	if at := f.at + int64(len(p)) - (f.n - int64(len(f.tail))); at > 0 {
		copy(p[max(0, int64(len(p))-at):], f.tail[max(0, at-int64(len(p))):])
	}
	f.at += int64(len(p))
	return len(p), nil
}

// All 60 workers send large bodies at the same time, a model call and an upload each, and come back when told to wait.
func TestMemoryStaysBounded(t *testing.T) {
	if testing.Short() {
		t.Skip()
	}
	const n, size = 60, 2 << 20 // small, to spare the machine; the budget in limits.go is what bounds large ones
	f := setup(t, n, "build", Config{})
	f.exec(`UPDATE control SET daily_usd_cap=1000000`)
	f.up = func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		time.Sleep(3 * time.Second)
		_, _ = io.WriteString(w, answer)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	stop := make(chan struct{})
	var peak uint64
	var watch sync.WaitGroup
	watch.Go(func() {
		for {
			var m runtime.MemStats
			runtime.ReadMemStats(&m)
			peak = max(peak, m.HeapInuse+m.StackInuse)
			select {
			case <-stop:
				return
			case <-time.After(50 * time.Millisecond):
			}
		}
	})
	var mu sync.Mutex
	codes := map[string]int{}
	send := func(what, path string, id int, body filler) {
		for ctx.Err() == nil {
			b := body
			code, _ := f.do(ctx, "POST", path, f.c.Token(int64(id)), &b)
			mu.Lock()
			codes[fmt.Sprintf("%s %d", what, code)]++
			mu.Unlock()
			if code != 0 && code != 503 {
				return
			}
			time.Sleep(time.Second + rand.N(2*time.Second))
		}
	}
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			send("model", "/model/v1/messages", i+1, filler{n: size, head: `{"max_tokens":5,"messages":[{"role":"user","content":"`, tail: `"}]}`})
		})
		wg.Go(func() {
			if i%2 == 0 {
				send("result", "/attempt/result", i+1, filler{n: size, head: `{"outcome":"ok","head":"x","bundle":"`, tail: `"}`})
			} else {
				send("checkpoint", "/attempt/checkpoint", i+1, filler{n: size})
			}
		})
	}
	wg.Wait()
	close(stop)
	watch.Wait()
	t.Logf("peak heap %d MiB, answers %v", peak>>20, codes)
	if peak > 600<<20 {
		t.Errorf("peak heap %d MiB", peak>>20)
	}
	if codes["model 200"] != n || codes["result 422"]+codes["checkpoint 422"] != n {
		t.Error("not everyone got through")
	}
}

func TestBodyIsNotReadForTheDead(t *testing.T) {
	f := setup(t, 2, "check", Config{})
	f.exec(`UPDATE attempts SET live=false, outcome='ok', ended_at=now(), result_sha=encode(sha256('{"outcome":"ok"}'),'hex') WHERE id=1`)
	head := func(path, token string) string {
		c, err := net.Dial("tcp", strings.TrimPrefix(f.url, "http://"))
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = c.Close() }()
		_ = c.SetDeadline(time.Now().Add(time.Minute))
		_, _ = fmt.Fprintf(c, "POST %s HTTP/1.1\r\nHost: x\r\nAuthorization: Bearer %s\r\nContent-Length: 1000000\r\n\r\n", path, token)
		b := make([]byte, 12)
		_, _ = io.ReadFull(c, b)
		return strings.TrimPrefix(string(b), "HTTP/1.1 ")
	}
	for _, tc := range [][3]string{
		{"/attempt/checkpoint", f.c.Token(1), "410"}, {"/attempt/checkpoint", f.c.Token(2), "410"}, {"/model/v1/messages", f.c.Token(1), "410"},
		{"/model/v1/messages", f.c.Token(2), "403"}, {"/attempt/result", "1.x", "401"}, {"/attempt/result", f.c.ModelToken(2), "401"},
	} {
		if got := head(tc[0], tc[1]); got != tc[2] {
			t.Errorf("%s: %q before the body, want %s", tc[0], got, tc[2])
		}
	}
	f.exec(`UPDATE attempts SET kind='build' WHERE id=1`)
	if got := head("/attempt/checkpoint", f.c.Token(1)); got != "410" {
		t.Errorf("a late checkpoint: %q before the body", got)
	}
	f.exec(`UPDATE attempts SET result_sha='', outcome='lost' WHERE id=1`)
	if got := head("/attempt/result", f.c.Token(1)); got != "410" {
		t.Errorf("a result of a worker that was given up: %q before the body", got)
	}
	f.exec(`UPDATE attempts SET kind='check', outcome='ok', result_sha=encode(sha256('{"outcome":"ok"}'),'hex') WHERE id=1`)
	for body, want := range map[string]int{`{"outcome":"ok"}`: 200, `{"outcome":"no"}`: 410} {
		if code, _ := f.do(context.Background(), "POST", "/attempt/result", f.c.Token(1), strings.NewReader(body)); code != want {
			t.Errorf("late result %s: %d, want %d", body, code, want)
		}
	}
	if code, _ := f.do(context.Background(), "POST", "/attempt/result", f.c.Token(2), strings.NewReader("["+strings.Repeat("{},", maxValues)+"{}]")); code != 422 {
		t.Errorf("a result of very many values: %d", code)
	}
}

func TestModelTokenOpensOnlyTheModel(t *testing.T) {
	f := setup(t, 1, "build", Config{})
	f.up = func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, answer) }
	f.exec(`UPDATE attempts SET subject='x'`)
	tok := f.c.ModelToken(1)
	for path, want := range map[string]int{"POST /attempt/heartbeat": 401, "GET /attempt": 401, "GET /git/repo/info/refs?service=git-upload-pack": 401, "GET /api/state": 401, "POST /model/v1/messages": 200} {
		m, p, _ := strings.Cut(path, " ")
		if code, b := f.do(context.Background(), m, p, tok, strings.NewReader(`{"max_tokens":1,"messages":[]}`)); code != want {
			t.Errorf("%s: %d %s, want %d", path, code, b, want)
		}
	}
	if _, ok := f.c.ModelAttemptOf(f.c.Token(1)); ok {
		t.Error("an attempt token reads as a model token")
	}
	for _, bad := range []string{"", "m", "m1", "m1.", "1" + tok[2:], "m2" + tok[2:], "mm" + tok[1:]} {
		if _, ok := f.c.ModelAttemptOf(bad); ok {
			t.Errorf("%q was accepted", bad)
		}
	}
}

func TestSpecCarriesTheModelToken(t *testing.T) {
	f := setup(t, 1, "build", Config{})
	head := seed(t, f, "refs/heads/main", "main")
	f.exec(`UPDATE attempts SET subject=$1`, head)
	code, b := f.do(context.Background(), "GET", "/attempt", f.c.Token(1), nil)
	var spec api.Spec
	if err := json.Unmarshal([]byte(b), &spec); code != 200 || err != nil || spec.ModelToken != f.c.ModelToken(1) {
		t.Errorf("%d %s", code, b)
	}
}

func seed(t *testing.T, f *fix, ref, text string) string {
	t.Helper()
	run := func(args ...string) string {
		cmd := exec.Command("git", append([]string{"-C", string(f.c.Mirror), "-c", "user.name=t", "-c", "user.email=t@localhost"}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %s", args, out)
		}
		return strings.TrimSpace(string(out))
	}
	sha := run("commit-tree", run("write-tree"), "-m", text)
	run("update-ref", ref, sha)
	return sha
}

func TestGitShowsOnlyMainAndTheAttemptsOwnCommit(t *testing.T) {
	f := setup(t, 2, "build", Config{})
	main := seed(t, f, "refs/heads/main", "main")
	own := seed(t, f, "refs/fleet/attempt/1", "own")
	other := seed(t, f, "refs/fleet/attempt/2", "other")
	earlier, others := seed(t, f, "refs/fleet/earlier/1", "own earlier"), seed(t, f, "refs/fleet/earlier/2", "other earlier")
	hidden := seed(t, f, "refs/fleet/head/7", "head")
	for _, version := range []string{"0", "1", "2"} {
		git := func(args ...string) (string, error) {
			cmd := exec.Command("git", append([]string{"-C", t.TempDir(), "-c", "protocol.version=" + version, "-c", "http.extraHeader=Authorization: Bearer " + f.c.Token(1)}, args...)...)
			cmd.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null")
			out, err := cmd.CombinedOutput()
			return string(out), err
		}
		refs, err := git("ls-remote", f.url+"/git/repo")
		if err != nil || !strings.Contains(refs, main) || !strings.Contains(refs, own) || !strings.Contains(refs, earlier) || strings.Contains(refs, other) || strings.Contains(refs, others) || strings.Contains(refs, hidden) {
			t.Errorf("v%s: refs %v:\n%s", version, err, refs)
		}
		for sha, ok := range map[string]bool{main: true, own: true, earlier: true, other: false, others: false, hidden: false} {
			dir := t.TempDir()
			if out, err := git("init", "-q", dir); err != nil {
				t.Fatal(out)
			}
			out, err := git("-C", dir, "fetch", "--depth=1", f.url+"/git/repo", sha)
			if (err == nil) != ok {
				t.Errorf("v%s: fetching %s: %v, want allowed=%v\n%s", version, sha, err, ok, out)
			}
		}
	}
	if code, _ := f.do(context.Background(), "POST", "/git/repo/git-receive-pack", f.c.Token(1), nil); code != 403 {
		t.Errorf("push: %d", code)
	}
}
