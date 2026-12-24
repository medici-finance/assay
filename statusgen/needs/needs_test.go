package needs

import (
	"slices"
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
		{script: `cat ../other/x ../library/x && grep '../lib/x' f`},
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
