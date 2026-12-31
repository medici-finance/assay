package main

import (
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// regression: a run that read nothing used to be recorded as verb "other" with no reason.
func TestPerfRecordNamesKindAndReason(t *testing.T) {
	refused := deskkit.Refused("no key at /home/somebody/secret.pem")
	stopped := deskkit.Unverifiable("cannot mint", &deskkit.DeskError{Code: deskkit.ExitDisabled, Msg: "stopped"})
	cases := map[string]struct {
		args   []string
		role   error
		mint   error
		status int
		forge  string
		want   map[string]int64
		verb   string
		exit   int
	}{
		"read":          {args: []string{"issue", "--issue", "example-org/tracker#1"}, status: 200, verb: "issue"},
		"no role":       {args: []string{"issue", "--issue", "example-org/tracker#1"}, role: errors.New("x"), verb: "issue", exit: 6, want: map[string]int64{whyNoRole: 1}},
		"no forge":      {args: []string{"issues", "--repo", "example-org/unlisted"}, verb: "issues", exit: 6, want: map[string]int64{whyNoForge: 1}},
		"no credential": {args: []string{"issues", "--repo", "example-org/tracker"}, mint: refused, verb: "issues", exit: 6, want: map[string]int64{whyCredential: 1}},
		"no token":      {args: []string{"issues", "--repo", "example-org/tracker"}, mint: errors.New("x"), verb: "issues", exit: 6, want: map[string]int64{whyMint: 1}},
		"stopped":       {args: []string{"issues", "--repo", "example-org/tracker"}, mint: stopped, verb: "issues", exit: 6, want: map[string]int64{whyStopped: 1}},
		"mint offline":  {args: []string{"issues", "--repo", "example-org/tracker"}, mint: deskkit.Unverifiable("m", &net.OpError{Op: "dial", Err: errors.New("x")}), verb: "issues", exit: 6, want: map[string]int64{whyNetwork: 1}},
		"not found":     {args: []string{"issue", "--issue", "example-org/tracker#1", "--issue", "example-org/tracker#2"}, status: 404, verb: "issue", exit: 6, want: map[string]int64{whyNotFound: 2}},
		"denied":        {args: []string{"issue", "--issue", "example-org/tracker#1"}, status: 403, verb: "issue", exit: 6, want: map[string]int64{whyDenied: 1}},
		"usage":         {args: []string{"issue"}, verb: "issue", exit: 5, want: map[string]int64{whyUsage: 1}},
		"unknown kind":  {args: []string{"some/private-name"}, verb: "other", exit: 5, want: map[string]int64{whyUsage: 1}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			home := t.TempDir()
			t.Chdir(home) // no checkout whose remote could say which forge serves a repository
			dir := filepath.Join(home, ".config", "assay")
			if err := os.MkdirAll(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			roster := "ASSAY_BLESS_LOGIN=ada:2001\nASSAY_TRUSTED_LOGINS=ada:2001\nASSAY_REPO_FORGES=example-org/tracker=github\n"
			if err := os.WriteFile(filepath.Join(dir, "roster.env"), []byte(roster), 0o600); err != nil {
				t.Fatal(err)
			}
			for k, v := range map[string]string{"HOME": home, "USERPROFILE": home, "ASSAY_CONFIG_HOME": dir, "ASSAY_TELEMETRY": "1"} {
				t.Setenv(k, v)
			}
			deskkit.ReloadConfig()
			t.Cleanup(deskkit.ReloadConfig)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tc.status)
				io.WriteString(w, `{"number":1,"state":"open","title":"t","user":{"login":"ada","id":2001},"message":"m"}`)
			}))
			defer srv.Close()
			oldRole, oldMint, oldBase := sessionRoleFn, mintTokenFn, forgeAPIBase
			t.Cleanup(func() { sessionRoleFn, mintTokenFn, forgeAPIBase = oldRole, oldMint, oldBase })
			sessionRoleFn = func(string) (string, string, error) { return "worker", "", tc.role }
			mintTokenFn = func(string, string) (string, string, error) { return "token", "", tc.mint }
			forgeAPIBase = srv.URL
			code := deskkit.PerfRunMeasured("deskread", sortedKinds(), tc.args, performanceCallback(io.Discard, io.Discard, nil), perfReasons...)
			h, err := deskkit.LoadPerfHistory(1)
			if err != nil || len(h.Records) != 1 {
				t.Fatal(len(h.Records), err)
			}
			r := h.Records[0]
			if code != tc.exit || r.Verb != tc.verb || len(r.Phases) != len(tc.want) {
				t.Errorf("exit %d, verb %q, phases %+v; want %d %q %v", code, r.Verb, r.Phases, tc.exit, tc.verb, tc.want)
			}
			for _, p := range r.Phases {
				if tc.want[p.Name] != p.N {
					t.Errorf("%s × %d, want %v", p.Name, p.N, tc.want)
				}
			}
		})
	}
}
