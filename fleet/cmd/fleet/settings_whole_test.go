package main

import (
	"maps"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/fleet/internal/control"
	"github.com/medici-finance/assay/fleet/internal/server"
)

// What the program makes of its environment, field by field: what holds when nothing is said is the careful choice, and every setting
// arrives where it belongs.
func TestEverySettingArrives(t *testing.T) {
	careful := control.Config{Self: "10.0.0.1:8080", Settle: 3 * time.Second, Repo: "own/MyRepo", URL: "http://c", Image: "i",
		CPU: "500m", Memory: "1Gi", MemoryLimit: "4Gi", Disk: "10Gi", AttemptSecret: []byte(strings.Repeat("s", 32)), Lease: 12 * time.Second, BuildLimit: 2 * time.Hour, CheckLimit: time.Hour,
		StartLimit: 10 * time.Minute, MaxStarting: 20, MaxLosses: 20, TrainDepth: 8, ForgeParallel: 6, Claim: "MyRepo", // with the same letters as the old tools
		DataClass: "real", IntakeGap: time.Minute, WorkerEnv: map[string]string{}}
	plain := server.Config{OperatorToken: "o", ModelURL: "u", ModelKey: "k"}
	every := control.Config{Self: "[fd00::2]:8181", Settle: 3 * time.Second, Repo: "own/MyRepo", URL: "http://c", Image: "i",
		CPU: "2", Memory: "3Gi", MemoryLimit: "5Gi", Disk: "6Gi", CPULimit: "7", RuntimeClass: "rc", NodeSelector: map[string]string{"pool": "jobs", "zone": ""}, Model: "m", AttemptSecret: []byte(strings.Repeat("s", 32)),
		Lease: 11 * time.Second, BuildLimit: 12 * time.Second, CheckLimit: 13 * time.Second, StartLimit: 14 * time.Second, MaxStarting: 15, MaxLosses: 16, TrainDepth: 17, ForgeParallel: 18, Claim: "short",
		DataClass: "fake", IntakeGap: time.Minute, Principal: "kim", WorkerEnv: map[string]string{"FLEET_AGENT_CMD": "a", "GOPROXY": "p", "GOFLAGS": "f"}}
	for name, c := range map[string]struct {
		set  map[string]string
		cfg  control.Config
		scfg server.Config
	}{
		"nothing": {nil, careful, plain},
		"every one": {map[string]string{"FORGE_GIT_URL": "http://g.invalid/", "WORKER_CPU": "2", "WORKER_MEMORY": "3Gi", "WORKER_MEMORY_LIMIT": "5Gi", "WORKER_DISK": "6Gi", "WORKER_CPU_LIMIT": "7", "WORKER_RUNTIME_CLASS": "rc",
			"WORKER_NODE_SELECTOR": "pool=jobs, zone=", "MODEL": "m", "LEASE_SECONDS": "11", "BUILD_LIMIT_SECONDS": "12", "CHECK_LIMIT_SECONDS": "13", "START_LIMIT_SECONDS": "14", "MAX_STARTING": "15", "MAX_LOSSES": "16",
			"TRAIN_DEPTH": "17", "FORGE_PARALLEL": "18", "CLAIM_NAME": "short", "DATA_CLASS": "fake", "FLEET_ON_BEHALF_OF": "kim", "WORKER_ENV_FLEET_AGENT_CMD": "a", "WORKER_ENV_GOPROXY": "p", "WORKER_ENV_GOFLAGS": "f",
			"POD_IP": "fd00::2", "LISTEN": ":8181", "MIRROR_DIR": "/m", "WORKER_NAMESPACE": "w", "FLEET_CONTROLLER_SERVICE_HOST": "10.1.1.1", "MODEL_KEY": "k", "MODEL_USD_IN": "3", "MODEL_USD_OUT": "9", "MODEL_BETAS": "b1, b2",
			"MODEL_PRICES": `{"m":{"in":4,"out":20,"cache_write":5,"cache_write_1h":8,"cache_read":0.2}}`}, every,
			server.Config{OperatorToken: "o", ModelURL: "u", ModelKey: "k", USDIn: 3, USDOut: 9, Betas: []string{"b1", "b2"}, Prices: map[string]server.Price{"m": {In: 4, Out: 20, CacheWrite: 5, CacheWrite1h: 8, CacheRead: 0.2}}}},
		"the Service, no claims, one controller": {map[string]string{"FLEET_URL": "", "FLEET_CONTROLLER_SERVICE_HOST": "fd00::1", "SHARED_CLAIM": "off", "MAX_STARTING": "0", "POD_IP": "", "WORKER_ENV_OPERATOR_TOKEN": "x"},
			func() control.Config {
				c := careful
				c.URL, c.Claim, c.MaxStarting, c.Self = "http://[fd00::1]:8080", "", 0, ""
				return c
			}(), plain},
	} {
		c.set = maps.Clone(c.set)
		if c.set == nil {
			c.set = map[string]string{}
		}
		for _, k := range []string{"MIRROR_DIR", "WORKER_NAMESPACE", "WORKER_CPU_LIMIT", "WORKER_RUNTIME_CLASS", "WORKER_NODE_SELECTOR", "WORKER_ENV_OPERATOR_TOKEN"} {
			t.Setenv(k, "")
		}
		c.set["FLEET_REPO"] = "own/MyRepo"
		given(t, c.set)
		need, cfg, scfg, err := settings()
		if err != nil {
			t.Fatal(name, err)
		}
		if why := cfg.Protected([]string{".github/workflows/ci.yml"}, ""); why == "" {
			t.Error("no path needs the owner")
		}
		if why := cfg.Scope("---\nfiles: [a/]\n---\n", []string{"b/x"}, nil); why == "" {
			t.Error("a brief allows every path")
		}
		if why := cfg.NotLow("---\nfiles: [a/]\n---\n", []string{"b/x"}, nil); why == "" {
			t.Error("every change is of low risk")
		}
		cfg.Protected, cfg.Scope, cfg.NotLow = nil, nil, nil // functions cannot be compared
		for _, where := range []string{"Origin", "Site"} {   // the forge's address has tests of its own
			if f := reflect.ValueOf(&cfg).Elem().FieldByName(where); f.IsValid() {
				f.SetZero()
			}
		}
		if !reflect.DeepEqual(cfg, c.cfg) {
			t.Errorf("%s:\n%+v, want\n%+v", name, cfg, c.cfg)
		}
		if !reflect.DeepEqual(scfg, c.scfg) {
			t.Errorf("%s:\n%+v, want\n%+v", name, scfg, c.scfg)
		}
		want := map[string]string{"DATABASE_URL": "d", "OPERATOR_TOKEN": "o", "ATTEMPT_SECRET": strings.Repeat("s", 32), "FLEET_REPO": "own/MyRepo", "WORKER_IMAGE": "i", "MODEL_URL": "u", "FLEET_URL": c.cfg.URL,
			"MIRROR_DIR": "/var/lib/fleet", "WORKER_NAMESPACE": "fleet-work", "LISTEN": ":8080"}
		if name == "every one" {
			want["MIRROR_DIR"], want["WORKER_NAMESPACE"], want["LISTEN"] = "/m", "w", ":8181"
		}
		delete(need, "FORGE_URL")
		if !maps.Equal(need, want) {
			t.Errorf("%s: %v", name, need)
		}
	}
}

// What the person reads who has set something wrong: which setting, and what it may be.
func TestWordsAboutAWrongSetting(t *testing.T) {
	const number, price, count = " must be a number of seconds", " must be a number, 0 or more", " must be a number from 1 to a million"
	for _, c := range [][3]string{{"MODEL_URL", "", "MODEL_URL is not set"}, {"ATTEMPT_SECRET", strings.Repeat("s", 31), "ATTEMPT_SECRET must have at least 32 characters"},
		{"FLEET_URL", "", "FLEET_URL is not set, and there is no Service fleet-controller to take it from"},
		{"LEASE_SECONDS", "0", "LEASE_SECONDS" + number}, {"LEASE_SECONDS", "13", "LEASE_SECONDS may be 12 at most: a stop must end every worker within 15s"},
		{"BUILD_LIMIT_SECONDS", "2h", "BUILD_LIMIT_SECONDS" + number}, {"CHECK_LIMIT_SECONDS", "x", "CHECK_LIMIT_SECONDS" + number}, {"START_LIMIT_SECONDS", "-1", "START_LIMIT_SECONDS" + number},
		{"MAX_STARTING", "many", "MAX_STARTING" + price}, {"MODEL_USD_IN", "NaN", "MODEL_USD_IN" + price}, {"MODEL_USD_OUT", "Inf", "MODEL_USD_OUT" + price},
		{"MAX_LOSSES", "0", "MAX_LOSSES" + count}, {"TRAIN_DEPTH", "0.5", "TRAIN_DEPTH" + count}, {"FORGE_PARALLEL", "1000001", "FORGE_PARALLEL" + count},
		{"SHARED_CLAIM", "yes", `SHARED_CLAIM must be on or off, not "yes"`}, {"LISTEN", "8080", "LISTEN: address 8080: missing port in address"},
		{"WORKER_NODE_SELECTOR", "pool", `WORKER_NODE_SELECTOR: "pool" is not key=value`}, {"WORKER_NODE_SELECTOR", "=jobs", `WORKER_NODE_SELECTOR: "=jobs" is not key=value`}, {"WORKER_NODE_SELECTOR", "a=b,", `WORKER_NODE_SELECTOR: "" is not key=value`},
		{"MODEL_KEY", "", "MODEL_KEY is not set, and MODEL_LOGIN does not say that a subscription is used"}, {"MODEL_LOGIN", "both", `MODEL_LOGIN must be key, subscription or codex, not "both"`},
		{"MODEL_KEY", "sk-ant-oat01-x", "MODEL_KEY holds the token of a subscription, which works in Claude Code only: set MODEL_LOGIN=subscription and store it as CLAUDE_CODE_OAUTH_TOKEN"},
	} {
		given(t, map[string]string{"WORKER_NODE_SELECTOR": "", c[0]: c[1]})
		if need, _, _, err := settings(); err == nil || err.Error() != c[2] || need != nil {
			t.Errorf("%s=%s: %v, want %s", c[0], c[1], err, c[2])
		}
	}
}
