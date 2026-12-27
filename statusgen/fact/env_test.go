package fact

import (
	"reflect"
	"testing"
)

func TestParseEnv(t *testing.T) {
	for _, c := range []struct {
		in   string
		want Env
		ok   bool
	}{
		{"", Env{}, true},
		{"tree", Env{Kind: "tree"}, true},
		{"Host", Env{Kind: "host"}, true},
		{"host:lab:DEVENV_X", Env{"host", "lab", []string{"DEVENV_X"}}, true},
		{"host::DEVENV_X", Env{"host", "", []string{"DEVENV_X"}}, true},
		{"service::DEVENV_X", Env{"service", "", []string{"DEVENV_X"}}, false},
		{"service:db:A, B", Env{"service", "db", []string{"A", "B"}}, true},
		{"cluster:dev", Env{Kind: "cluster", Name: "dev"}, true},
		{"service", Env{Kind: "service"}, false},
		{"tree:x", Env{Kind: "tree", Name: "x"}, false},
		{"cluster:dev:A", Env{"cluster", "dev", []string{"A"}}, false},
		{"moon", Env{Kind: "moon"}, false},
	} {
		if got, ok := ParseEnv(c.in); ok != c.ok || !reflect.DeepEqual(got, c.want) {
			t.Errorf("ParseEnv(%q) = %+v, %v", c.in, got, ok)
		}
	}
}
