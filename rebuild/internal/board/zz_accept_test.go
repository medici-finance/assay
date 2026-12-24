package board

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

type zzRT map[string][]any

func (z zzRT) RoundTrip(r *http.Request) (*http.Response, error) {
	p := strings.TrimPrefix(r.URL.String(), "https://api.github.com")
	a, ok := z[p]
	if !ok {
		return nil, fmt.Errorf("not recorded: %s", p)
	}
	return &http.Response{StatusCode: int(a[0].(float64)), Header: http.Header{}, Body: io.NopCloser(strings.NewReader(a[1].(string))), Request: r}, nil
}

func TestZZAccept(t *testing.T) {
	dirs, _ := filepath.Glob(os.Getenv("APDUMP") + "/*/case.json")
	same, n := 0, 0
	for _, d := range dirs {
		var c struct {
			Root, Rel, Verify, Evidence, Bless string
			Blessid                            int64
			Sel                                int
			Forge                              bool
			Env, Humans                        map[string]string
			Rest                               map[string][]any
			Want                               struct {
				Why, Verify, Evidence, Original string
				Revisions                       map[string]string
				Added                           []string
				Controls, Prospective           any
			}
		}
		raw, _ := os.ReadFile(d)
		if err := json.Unmarshal(raw, &c); err != nil {
			t.Fatal(err)
		}
		if c.Sel == 2 {
			continue
		}
		n++
		dir := filepath.Dir(d)
		func() {
			// The repository goes back to where it was, as its own configuration may name that place.
			os.RemoveAll(c.Root)
			os.MkdirAll(filepath.Dir(c.Root), 0o755)
			defer os.RemoveAll(c.Root)
			if err := os.CopyFS(c.Root, os.DirFS(filepath.Join(dir, "repo"))); err != nil {
				fmt.Println("COPY", dir, err)
			}
			for _, k := range []string{"HOME", "XDG_CONFIG_HOME"} {
				if v := c.Env[k]; strings.HasPrefix(v, os.TempDir()) && v != c.Root {
					if _, err := os.Stat(v); err != nil {
						os.MkdirAll(v, 0o755)
						defer os.RemoveAll(v)
						os.CopyFS(v, os.DirFS(filepath.Join(dir, "home")))
					}
				}
			}
			for _, kv := range os.Environ() {
				if k, v, _ := strings.Cut(kv, "="); strings.HasPrefix(k, "GIT_") || strings.HasPrefix(k, "ASSAY_") {
					os.Unsetenv(k)
					defer os.Setenv(k, v)
				}
			}
			for k, v := range c.Env {
				was, had := os.LookupEnv(k)
				os.Setenv(k, v)
				defer func() {
					if os.Unsetenv(k); had {
						os.Setenv(k, was)
					}
				}()
			}
			defer func(rt http.RoundTripper) { http.DefaultTransport = rt }(http.DefaultTransport)
			http.DefaultTransport = zzRT(c.Rest)
			cfg := LoadConfig(false)
			if cfg.HumanLogins == nil {
				cfg.HumanLogins = map[string]string{}
			}
			cfg.BlessLogin, cfg.BlessID = c.Bless, c.Blessid
			for k, v := range c.Humans {
				cfg.HumanLogins[k] = v
			}
			v := NewView(c.Root, cfg, Options{Approvals: c.Forge})
			path := filepath.Join(c.Root, c.Rel)
			bf := &BriefFile{Path: path, Verify: c.Verify, Evidence: c.Evidence}
			if raw, err := os.ReadFile(path); err == nil {
				if p, err := parseBrief(path, string(raw), v.pinnedVersion); err == nil && p != nil {
					p.Verify, p.Evidence = c.Verify, c.Evidence
					bf = p
				}
			}
			var plan acceptancePlan
			var why string
			var miss any
			func() {
				defer func() { miss = recover() }()
				plan, why = v.acceptance(bf)
			}()
			if len(plan.Revisions) == 0 {
				plan.Revisions = nil
			}
			if len(c.Want.Revisions) == 0 {
				c.Want.Revisions = nil
			}
			ok := miss == nil && why == c.Want.Why && (why != "" || plan.Verify == c.Want.Verify && plan.Evidence == c.Want.Evidence && plan.Original == c.Want.Original && reflect.DeepEqual(plan.Revisions, c.Want.Revisions))
			if ok {
				same++
				return
			}
			fmt.Printf("DIFF %s\n  want %q\n  got  %q %v\n", filepath.Base(dir), c.Want.Why, why, miss)
			if why == c.Want.Why {
				fmt.Printf("  original %s/%s revisions %v/%v verify %v evidence %v\n", c.Want.Original, plan.Original, c.Want.Revisions, plan.Revisions, plan.Verify == c.Want.Verify, plan.Evidence == c.Want.Evidence)
				if plan.Verify != c.Want.Verify {
					fmt.Printf("  V want %q\n  V got  %q\n", c.Want.Verify, plan.Verify)
				}
			}
		}()
	}
	fmt.Println("accept", same, "of", n)
}
