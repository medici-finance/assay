package needs

import (
	"slices"
	"strings"
	"testing"
)

func TestOf(t *testing.T) {
	known := []string{"lib", "lib-two"}
	for _, c := range []struct {
		script string
		things []string
		repos  []string
		home   bool
	}{
		{script: `go test ./...`},
		// a call, however it is reached
		{`gh pr view 1 --json state`, []string{Forge}, nil, false},
		{`n=$(gh api user | jq .id); test "$n" = 1`, []string{Forge}, nil, false},
		{`test "$(gh pr list | wc -l)" -eq 0`, []string{Forge}, nil, false},
		{"echo `glab mr list`", []string{Forge}, nil, false},
		{`GH_PAGER= timeout 30s gh run list`, []string{Forge}, nil, false},
		{`cat ids | xargs -n 1 -I{} gh issue view {}`, []string{Forge}, nil, false},
		{`for i in 1 2; do gh issue view $i; done`, []string{Forge}, nil, false},
		{`if ! kubectl get pods; then exit 1; fi`, []string{Cluster}, nil, false},
		{`(cd k8s && kubectl apply -f x)`, []string{Cluster}, nil, false},
		{`flux build kustomization app --path x`, []string{Cluster}, nil, false},
		{`flux uninstall --dry-run`, []string{Cluster}, nil, false},
		{`bash -c 'psql -c "select 1"'`, []string{Database}, nil, false},
		{`env -u X /usr/bin/docker run x`, []string{Containers}, nil, false},
		{`cat <(curl https://a.test) 2>&1`, []string{Network}, nil, false},
		{`true &> out && gh api user`, []string{Forge}, nil, false},
		{"# gh\ngh api user", []string{Forge}, nil, false},
		{`git -C ../lib fetch origin main && docker ps`, []string{Containers, Network}, []string{"lib"}, false},
		{`git fetch`, []string{Network}, nil, false},
		{`curl -s http://127.0.0.1:8080/ok 2>&1 && true`, []string{Network}, nil, false},
		{`npx --no-install tool`, []string{Network}, nil, false},
		{`npm ci && npm test`, []string{Network}, nil, false},
		{`helm upgrade x .`, []string{Cluster}, nil, false},
		{`statusgen --root . --lint --forge`, []string{Forge}, nil, false},
		{`statusgen --lint --acceptance-forge`, []string{Forge}, nil, false},
		{`statusgen --corroborate --base main`, []string{Forge}, nil, false},
		{`statusgen --corroborate --base main --forge-snapshot s.json`, nil, nil, false},
		{`statusgen --root . --lint`, nil, nil, false},
		// a mention, or a call that stays on the machine
		{script: `grep -rn 'gh api user' . | wc -l`},
		{script: `grep -c "docker run" README.md; echo gh`},
		{script: `command -v gh`},
		{script: `for t in gh glab; do echo $t; done`},
		{script: `case "$x" in gh) echo a;; *) echo b;; esac`},
		{script: "cat <<'EOF' > f\ngh api user\nEOF\necho ok"},
		{script: `kubectl kustomize overlays/x | grep -c Job`},
		{script: `flux build kustomization app --path x --kustomization-file y --dry-run`},
		{script: `docker compose -f a.yaml config --volumes`},
		{script: `helm template . && gh --version`},
		{script: `./serve >log 2>&1 & sleep 1; curl -s http://127.0.0.1:8080/ok && kill %1`},
		{script: `git clone -q --shared . "$d" && git -C "$d" fetch ./x`},
		{script: `git log origin/main && npm test`},
		{script: `printf 'exit 0' > "$d/bin/gh"; PATH="$d/bin:$PATH" gh pr create`},
		{script: `./tools/gh list`},
		{script: `echo $((1 + 2)) # curl`},
		// neighbours
		{`cd ../lib && go test ./...`, nil, []string{"lib"}, false},
		{`diff ../lib/a "$PWD/../lib-two/a"`, nil, []string{"lib", "lib-two"}, false},
		{`tool --root=../lib`, nil, []string{"lib"}, false},
		{`cd "${LIB:-../lib}" && go test ./...`, nil, []string{"lib"}, false},
		{`L=${LIB:-../lib}; cat "$L/a"; cat "${M-../lib-two/b}"`, nil, []string{"lib", "lib-two"}, false},
		{`test -z "${X:+../lib/a}"`, nil, []string{"lib"}, false},
		{`for r in other lib; do (cd "../$r" && make); done`, nil, []string{"lib"}, false},
		{`for p in lib/a 'lib-two/b'; do cat "../${p}"; done`, nil, []string{"lib", "lib-two"}, false},
		{`up=$PWD/..; cat "$up/lib/a"`, nil, []string{"lib"}, false},
		{`timeout 9 bash -ec 'cd ../lib && make'`, nil, []string{"lib"}, false},
		{script: `cat ../other/x ../library/x && grep '../lib/x' f`},
		{script: `cat "${LIB:-../library}" "${LIB:-../other}"; for r in other library; do cat "../$r/x"; done`},
		{script: `for r in lib; do echo "$r ../$root"; done; echo "lib=../$libs"`},
		// the operator's home
		{`cat ~/.config/x`, nil, nil, true},
		{`test -f "$HOME/.config/x"`, nil, nil, true},
		{script: `grep '~/.config' f; echo "$HOME" a~/b`},
		{script: `export HOME=$(mktemp -d); touch "$HOME/x"`},
		// not closed: read to the end, no more
		{script: `echo "a`}, {script: `echo 'a`}, {script: "echo $(a `b"}, {script: `cat <<E`}, {script: `echo $((1`}, {script: `\`}, {script: ``},
	} {
		n := Of(c.script, known)
		if !slices.Equal(n.Things, c.things) || !slices.Equal(n.Repos, c.repos) || n.Home != c.home {
			t.Errorf("%s\n got %+v\nwant %v %v %v", c.script, n, c.things, c.repos, c.home)
		}
	}
}

func TestLogins(t *testing.T) {
	for script, want := range map[string][]string{
		`test -n "$GITHUB_TOKEN" && ./x`: {Forge},
		`cat "$KUBECONFIG"`:              {Cluster},
		`GH_TOKEN=x ./x "$GH_TOKEN"`:     nil,
		`echo '$GH_TOKEN'`:               nil,
	} {
		if n := Of(script, nil); !slices.Equal(n.Things, want) {
			t.Errorf("%s: %v, want %v", script, n.Things, want)
		}
	}
}

func TestVars(t *testing.T) {
	for script, want := range map[string][]string{
		`ROOT="$ROOT" ./x.sh`:                      {"ROOT"},
		`test -d "${CHECKOUT:?where}"`:             {"CHECKOUT"},
		`cd "$SRC/a" && ls ${OTHER}`:               {"OTHER", "SRC"},
		`echo "${ROOT:-.}" "${X1+y}" "${PR:=3}"`:   nil,
		`ROOT=$(pwd); echo "$ROOT"`:                nil,
		`export ROOT=.; echo "$ROOT"`:              nil,
		`for PR in 1 2; do echo $PR; done`:         nil,
		`read -r NAME < f; echo "$NAME"`:           nil,
		`echo '$ROOT' "$TMPDIR" $d $1 $$ "$Rxx" $`: nil,
		`PATH="$d:$PATH" x`:                        nil,
	} {
		if n := Of(script, nil); !slices.Equal(n.Vars, want) {
			t.Errorf("%s: %v, want %v", script, n.Vars, want)
		}
	}
}

func TestPaths(t *testing.T) {
	for script, want := range map[string][]string{
		`cd tool && go test ./...`:                  {"tool"},
		`(cd ./tool/x/ && true); cat docs/a.md b`:   {"tool/x", "docs/a.md"},
		`bash tests/x.sh one`:                       {"tests/x.sh"},
		`go test ./cmd/a/... && grep 'a/b' "$X/c"`:  {"cmd/a"}, // quoted, it is a pattern more often than a path
		`cat ../lib/a /etc/b http://a.test/x *.d/x`: nil,
		`cd "$d" && cat docs/a`:                     nil,
		// a program that changes to a folder reads its words there, and the next one does not
		`go -C deskd test ./in/a ./in/b/...; cat in/c`:                                                      {"deskd", "deskd/in/a", "deskd/in/b", "in/c"},
		`X=a/b timeout 9 go test -C=./deskd/ ./in/a`:                                                        {"deskd", "deskd/in/a"},
		`go mod tidy -C one; go work use -C two ./in/a; go telemetry on -C three; go --C four vet`:          {"one", "two", "two/in/a", "three", "four"},
		`{ GOPROXY=off go -C deskd test -count=1 ./internal/terminal ./internal/serve > "$o" 2>&1; c=$?; }`: {"deskd", "deskd/internal/terminal", "deskd/internal/serve"},
		`go -C . test ./in/a`:            {"in/a"},
		`go run ./cmd/a -C dir ./in/a`:   {"cmd/a", "in/a"},
		`go test ./in/a -args -C dir`:    {"in/a"},
		`tool/bin/go -C sub test ./in/a`: {"sub", "tool/bin/go", "sub/in/a"},
		`go -C`:                          nil,
		`make -kC own in/a; make -BsCtwo in/b; make -fC in/c in/d`: {"own", "own/in/a", "two", "two/in/b", "in/c", "in/d"},
		`go -C 'a b@c+d' test ./in/a`:                              {"a b@c+d", "a b@c+d/in/a"},
		`go -C sub run . <in/a >>in/b x/y 2>&1`:                    {"sub", "in/a", "in/b", "sub/x/y"},
		// a folder that is not written out below the start may be the start, so its words are read there
		`r=$(mktemp -d) && git -C "$r" init -q && git -C "$r" add -A && bash tool/x "$r"`: {"tool/x"},
		`git -C ~/.claude log --oneline -1 -- in/a.md`:                                    {"in/a.md"},
		`git --work-tree x -C sub log -- in/a; make --direc sub in/b`:                     {"in/a", "in/b"},
		`go -C "$d" test ./in/a`:                                                          {"in/a"},
		`go -C /src test ./in/a`:                                                          {"in/a"},
		`go -C ../lib test ./in/a`:                                                        {"in/a"},
		`go -C sub/../.. test ./in/a`:                                                     {"in/a"},
		`go -C "$(pwd)" test ./in/a`:                                                      {"in/a"},
		`go -C "sub$(x)" test ./in/a; make -C$(x) two in/b`:                               {"in/a", "in/b"},
		`git -C "$PWD" -C sub log -- in/a`:                                                {"in/a"},
		`git -C sub -C two log -- in/a`:                                                   {"in/a"},
		`git -c a.b=c -C sub show HEAD -- in/a`:                                           {"sub", "sub/in/a"},
		`git -C >in/a log in/b`:                                                           {"in/a", "in/b"},
		`git -C sub <in/b -C >in/a`:                                                       {"sub", "in/b", "in/a"},
		`git --no-pager commit -C old in/a`:                                               {"in/a"},
		`git -C sub grep -C 3 x in/a`:                                                     {"sub", "sub/in/a"},
		`make all -C sub -j4 in/a && make -Ctwo --directory`:                              {"sub", "sub/in/a", "two"},
		`gmake --directory=sub in/a; make --directory two`:                                {"sub", "sub/in/a", "two"},
		`tar -C out -xf in/a.tar`:                                                         {"in/a.tar"},
	} {
		n := Of(script, nil)
		if !slices.Equal(n.Paths, want) {
			t.Errorf("%s: %v, want %v", script, n.Paths, want)
		}
	}
}

func FuzzOf(f *testing.F) {
	f.Add("a $(b `c` \"d $(e)\") <<F\nF\n")
	f.Fuzz(func(t *testing.T, s string) { Of(s, []string{"lib"}) })
}

func TestNamed(t *testing.T) {
	for script, want := range map[string]string{
		"go test ./x/... docs":               "test x docs",
		"cd x && cat a.go ../y/b; tool/run":  "x x/a.go y/b x/tool/run",
		"cat ../out .git/HEAD /etc/hosts -f": "",
		"cd \"$HOME\" && cat a.go":           "",
		"grep -q 'a.*b' x/c >/dev/null":      "x/c",
		// what a folder is changed for is read there
		"cd x && go -C y test ./z; cat a": "x x/y x/y/test x/y/z x/a",
		"go vet -C=y ./z && cat a":        "y y/vet y/z a",
		"cd x && go -C y run . <in/a z/b": "x x/y x/y/run x/in/a x/y/z/b",
		// and nothing is lost when nobody can say where that is
		"cd x && git -C ../y show -- z":                            "x y x/show x/z",
		"git -C \"$PWD\" log -- sub/n":                             "log sub/n",
		"git -C \"$(git rev-parse --show-toplevel)\" log -- sub/n": "rev-parse log sub/n",
		"t=`pwd`; make -C \"$t\" z; make -C/src a":                 "z a",
	} {
		if got := strings.Join(Named(script), " "); got != want {
			t.Errorf("%q: %q, want %q", script, got, want)
		}
	}
}

// A refused name comes with its class, so that the author learns what the name would have steered.
func TestRefusedNamesTheClass(t *testing.T) {
	for class, names := range map[string]string{
		"path-and-home":       "PATH HOME XDG_CONFIG_HOME",
		"dynamic-loader":      "LD_PRELOAD LD_LIBRARY_PATH DYLD_INSERT_LIBRARIES",
		"interpreter-options": "NODE_OPTIONS PYTHONPATH PERL5LIB RUBYOPT",
		"tool-configuration":  "GH_CONFIG_DIR GH_TOKEN GITHUB_TOKEN GITLAB_TOKEN GIT_DIR GIT_SSH_COMMAND BASH_ENV",
		"agent-socket":        "SSH_AUTH_SOCK",
		"Assay":               "ASSAY_ROLE_SECRET_PG_FILE ASSAY_CELL_DEV_ENV_FILE ASSAY_OTHER",
		"container-engine":    "ASSAY_TEST_DOCKER_HOST DOCKER_HOST",
		"proxy":               "HTTPS_PROXY ALL_PROXY NO_PROXY",
		"toolchain":           "GOFLAGS GOPROXY CGO_ENABLED",
		"credential":          "NPM_TOKEN AWS_SECRET_ACCESS_KEY PGPASSWORD_SECRET",
	} {
		for n := range strings.FieldsSeq(names) {
			if why := Refused(n); !strings.Contains(why, "the "+class+" class") || !strings.Contains(why, "DEVENV_*") {
				t.Errorf("%s: %s", n, why)
			}
		}
	}
	for _, n := range []string{"devenv-port", "", "A B"} {
		if why := Refused(n); !strings.Contains(why, "not the name of a variable") {
			t.Errorf("%q: %s", n, why)
		}
	}
	if why := Refused("PGHOST"); why == "" || strings.Contains(why, " class") {
		t.Errorf("a name of no class: %q", why)
	}
	for _, n := range []string{"DEVENV_PGHOST", "ASSAY_TEST_POSTGRES_DSN", "ASSAY_DELIVERY_SHA"} {
		if why := Refused(n); why != "" {
			t.Errorf("%s: %s", n, why)
		}
	}
}
