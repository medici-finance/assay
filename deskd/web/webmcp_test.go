package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// TestWebMCPDevFlagOff is Verify row 2's negative path: with the dev flag off
// (the deployed default), the inbox page must not register a single WebMCP
// tool. We cannot enumerate a browser's live tool list from a Go test, but
// the tools are registered exclusively from web/static/webmcp-diagnostics.js,
// which is included in the page ONLY when Deps.WebMCPDev is true — so
// asserting its absence from the rendered HTML is the exact proxy: no script,
// no registerTool calls, zero tools.
func TestWebMCPDevFlagOff(t *testing.T) {
	db := seed(t, nil, nil)
	srv, err := New(Deps{DB: db, Now: func() time.Time { return time.Now().UTC() }, WebMCPDev: false})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	req := httptest.NewRequest(http.MethodGet, "/inbox", nil)
	rr := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("status %d", rr.Code)
	}
	body := rr.Body.String()
	if strings.Contains(body, "webmcp-diagnostics.js") {
		t.Fatal("dev flag off but webmcp-diagnostics.js was included — exposure creep (Verify row 2)")
	}
	if strings.Contains(body, "__webmcpDiagnostics") {
		t.Fatal("dev flag off but the WebMCP error-buffer bootstrap was rendered — exposure creep (Verify row 2)")
	}
}

// TestWebMCPDevFlagOn is the positive counterpart: with the dev flag on, the
// inbox page (and ONLY the inbox page) carries the error-buffer bootstrap and
// the tools script.
func TestWebMCPDevFlagOn(t *testing.T) {
	db := seed(t, nil, nil)
	srv, err := New(Deps{DB: db, Now: func() time.Time { return time.Now().UTC() }, WebMCPDev: true})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	req := httptest.NewRequest(http.MethodGet, "/inbox", nil)
	rr := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)
	body := rr.Body.String()
	if !strings.Contains(body, "webmcp-diagnostics.js") {
		t.Fatal("dev flag on but webmcp-diagnostics.js was not included")
	}
	if !strings.Contains(body, "__webmcpDiagnostics") {
		t.Fatal("dev flag on but the error-buffer bootstrap was not rendered")
	}

	// The experiment is scoped to ONE page state (the inbox/board view). The
	// roadmap pane must never carry the include, even with the flag on.
	req2 := httptest.NewRequest(http.MethodGet, "/roadmap", nil)
	rr2 := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr2, req2)
	if strings.Contains(rr2.Body.String(), "webmcp-diagnostics.js") {
		t.Fatal("webmcp-diagnostics.js leaked onto /roadmap — the experiment must stay scoped to the one inbox page state")
	}
}

// TestWebMCPToolsReadOnlyByConstruction is Verify row 3, automated: a static
// scan of the tool implementation source for any mutating call OR any
// network-exfiltration vector. No tool may issue a fetch with a method other
// than GET (none should fetch at all), no tool may invoke a state setter this
// app already defines (app.js's postForm/commitAnswer/ackItem, or the
// browser's storage setters), and no tool may reach the network or dynamic
// code paths by any of the other channels a browser offers beyond fetch/XHR
// (beacon, socket, image-ping, dynamic property write, eval-family, dynamic
// import). This denylist is necessarily incomplete against a determined
// adversary editing this file directly — it backstops review, it does not
// replace it — but it is deliberately kept broader than "no fetch" alone so
// the guard actually covers the exfil surface the PR claims read-only-by-
// construction enforces (review-desk finding, PR #41).
func TestWebMCPToolsReadOnlyByConstruction(t *testing.T) {
	src, err := assets.ReadFile("static/webmcp-diagnostics.js")
	if err != nil {
		t.Fatalf("reading webmcp-diagnostics.js: %v", err)
	}
	body := string(src)
	forbidden := []string{
		// mutating network calls
		"fetch(",
		"XMLHttpRequest",
		// this app's own state-setting helpers
		"postForm(",
		"commitAnswer(",
		"ackItem(",
		"beginSession(",
		// browser storage / DOM / navigation setters
		".setItem(",
		".removeItem(",
		"document.cookie =",
		"innerHTML =",
		"location.href =",
		"location.assign(",
		"location.replace(",
		"\"method\":",
		"method:",
		// network-exfil vectors beyond fetch/XHR
		"sendBeacon(",
		"WebSocket(",
		"EventSource(",
		"Image(",
		".src =",
		// dynamic property writes / dynamic code — can smuggle any of the above
		"window[",
		"globalThis[",
		"eval(",
		"Function(",
		"import(",
	}
	for _, f := range forbidden {
		if strings.Contains(body, f) {
			t.Fatalf("webmcp-diagnostics.js contains %q — a diagnostic tool must be read-only by construction (Verify row 3)", f)
		}
	}
}

// webMCPRegistrationHarness runs the real script (read from stdin) once per
// browser shape and prints which tools each modelContext object received. A
// tool missing a member Chrome requires (name, description, execute) throws,
// as registerTool does in the browser.
const webMCPRegistrationHarness = `
const vm = require("vm");
const src = require("fs").readFileSync(0, "utf8");
function context(got) {
  return { registerTool(t) {
    if (!t.name || !t.description || typeof t.execute !== "function") throw new TypeError("bad tool");
    if (got.includes(t.name)) throw new Error("duplicate tool " + t.name);
    got.push(t.name);
  } };
}
const out = {};
for (const [name, doc, nav] of [
  ["document only", "api", "none"],
  ["navigator only", "none", "api"],
  ["both", "api", "api"],
  ["document without registerTool", "empty", "api"],
  ["neither", "none", "none"],
]) {
  const got = { document: [], navigator: [] };
  const host = (kind, list) =>
    kind === "api" ? { modelContext: context(list) } : kind === "empty" ? { modelContext: {} } : {};
  vm.runInNewContext(src, { document: host(doc, got.document), navigator: host(nav, got.navigator), window: {} });
  out[name] = got;
}
console.log(JSON.stringify(out));
`

// TestWebMCPToolsRegister executes the script and checks that the three tools
// reach whichever modelContext object the browser has. Chrome 159 has only
// document.modelContext; a script that reads navigator alone registers nothing
// there, silently. As in internal/loopbase, a missing node skips, or fails
// under LOOPBASE_REQUIRE_TOOLS=1 (set by go.yml).
func TestWebMCPToolsRegister(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		if os.Getenv("LOOPBASE_REQUIRE_TOOLS") == "1" {
			t.Fatalf("node is required under LOOPBASE_REQUIRE_TOOLS=1: %v", err)
		}
		t.Skipf("could-not-check: node is not on PATH: %v", err)
	}
	src, err := assets.ReadFile("static/webmcp-diagnostics.js")
	if err != nil {
		t.Fatalf("reading webmcp-diagnostics.js: %v", err)
	}
	cmd := exec.Command(node, "-e", webMCPRegistrationHarness)
	cmd.Stdin = strings.NewReader(string(src))
	raw, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("running webmcp-diagnostics.js in node: %v\n%s", err, raw)
	}
	var got map[string]struct{ Document, Navigator []string }
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("harness output %q: %v", raw, err)
	}
	const all = "list_console_errors,describe_current_view,get_board_snapshot"
	for _, c := range []struct{ browser, document, navigator string }{
		{"document only", all, ""},
		{"navigator only", "", all},
		{"both", all, ""},
		{"document without registerTool", "", all},
		{"neither", "", ""},
	} {
		g, ok := got[c.browser]
		if !ok {
			t.Errorf("%s: the harness reported nothing", c.browser)
			continue
		}
		if d, n := strings.Join(g.Document, ","), strings.Join(g.Navigator, ","); d != c.document || n != c.navigator {
			t.Errorf("%s: registered on document [%s] and navigator [%s], want [%s] and [%s]", c.browser, d, n, c.document, c.navigator)
		}
	}
}
