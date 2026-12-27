package runner

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
)

func TestOnlyLoopback(t *testing.T) {
	lo, tun := iface{"lo", true, true, 2}, iface{"tunl0", false, false, 0}
	for _, c := range []struct {
		ifs []iface
		ok  bool
	}{
		{[]iface{lo}, true},
		{[]iface{lo, tun}, true},
		{nil, false},
		{[]iface{tun}, false},
		{[]iface{{"lo", true, false, 0}}, false},
		{[]iface{lo, {"eth0", false, true, 0}}, false},
		{[]iface{lo, {"eth0", false, false, 1}}, false},
	} {
		if why := onlyLoopback(c.ifs); (why == "") != c.ok {
			t.Errorf("%+v: %q", c.ifs, why)
		}
	}
}

// A process that a script leaves behind would keep the login for as long as it lives.
func TestNothingKeepsTheClusterLogin(t *testing.T) {
	rp := newRepo(t)
	head := rp.commit(map[string]string{"docs/streams/.pod-probes": "probe.sh\n", "probe.sh": "for by in setsid nohup env; do $by sleep 300 >/dev/null 2>&1 & done; (setsid setsid sleep 300 >/dev/null 2>&1 &); sleep 0.3\n"})
	config := filepath.Join(t.TempDir(), "only-this-test")
	res, seen, _ := ask(t, clusterRunner(t, rp, config), head, one("1", "cluster", "bash probe.sh"))
	if res.Result != fact.Pass {
		t.Fatalf("%+v %+v", res, seen)
	}
	envs, _ := filepath.Glob("/proc/[0-9]*/environ")
	for _, p := range envs {
		if b, err := os.ReadFile(p); err == nil && bytes.Contains(b, []byte(config)) {
			t.Errorf("%s still has the login", p)
		}
	}
}
