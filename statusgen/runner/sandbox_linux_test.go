package runner

import "testing"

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
