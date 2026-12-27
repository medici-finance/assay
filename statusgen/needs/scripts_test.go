package needs

import "testing"

func TestStarts(t *testing.T) {
	for run, want := range map[string]string{
		"./tools/x.sh":                 "tools/x.sh",
		"tools/x.sh --fast 2>&1":       "tools/x.sh",
		"bash tools/x.sh a 'b c' >out": "tools/x.sh",
		"sh ./tools/x.sh\n":            "tools/x.sh",
		"./x.sh":                       "x.sh",
		"x.sh":                         "",
		"bash x.sh":                    "",
		"bash -x tools/x.sh":           "",
		"bash -c tools/x.sh":           "",
		"zsh tools/x.sh":               "",
		"/usr/bin/x":                   "",
		"~" + "/bin/x":                 "",
		"../x/y.sh":                    "",
		"a/../../x/y.sh":               "",
		"$D/x.sh":                      "",
		"V=1 tools/x.sh":               "",
		"! tools/x.sh":                 "",
		"tools/x.sh; true":             "",
		"tools/x.sh | cat":             "",
		"tools/x.sh && true":           "",
		"tools/x.sh || true":           "",
		"tools/x.sh &":                 "",
		"tools/x.sh $(id)":             "",
		"tools/x.sh `id`":              "",
		"tools/x.sh\ntrue":             "",
		"(tools/x.sh)":                 "",
		"cd tools":                     "",
		"":                             "",
	} {
		if got, ok := Starts(run); got != want || ok != (want != "") {
			t.Errorf("%q: %q %v, want %q", run, got, ok, want)
		}
	}
}

func TestCall(t *testing.T) {
	for run, want := range map[string]string{
		"bash k8s/a.sh": "k8s/a.sh", " sh ./a.sh x ": "a.sh", "k8s/a.sh --in=b 'c d'": "k8s/a.sh", "bash a.sh '$x; `y` # z'": "a.sh", "bash a//./b.sh": "a/b.sh",
		"bash ../a.sh": "", "bash a/../b.sh": "", "a.sh": "", "": "", "bash": "", "bash ''": "", "bash -c a.sh": "", "bash a.sh # b": "", "bash a.sh \"b\"": "", "bash a.sh b*": "", "bash a.sh ~": "", "bash a.sh {b,c}": "", "bash a.sh !b": "",
		"bash a.sh 'b\nc'": "", "bash a.sh \\\nb": "", "bash a.sh\rb": "", "bash a.sh\x00b": "", "bash a.sh 'b": "", "bash a.sh <<E\nb\nE": "", "( bash a.sh )": "",
	} {
		if got, ok := Call(run); got != want || ok != (want != "") {
			t.Errorf("%q: %q %v, want %q", run, got, ok, want)
		}
	}
}
