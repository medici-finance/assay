#!/usr/bin/env bash
# Starts every tool a check may name, as the user a check runs as. The image build runs
# it, and it can be run again in a finished image.
set -uo pipefail
bad=0
has() { # has <what> <expected regex> <command...>
  local what=$1 want=$2 out; shift 2
  if out=$("$@" 2>&1) && grep -Eq -- "$want" <<<"$out"; then
    printf 'ok    %-12s %s\n' "$what" "$(grep -Em1 -- "$want" <<<"$out")"
  else
    printf 'FAIL  %-12s %s\n' "$what" "$out"; bad=1
  fi
}
t=$(mktemp -d) && cd "$t" || exit 1
trap 'rm -rf "$t"' EXIT

has user '^verify:.*:1000:1000:.*:/verify-home:' getent passwd "$(id -u)"
has go 'go1\.27\.5 ' env GOTOOLCHAIN=local go version
has 'go in front' '/statusgen$' bash -c 'readlink -f "$(command -v go)"'
has gofmt '^x.go$' bash -c 'echo "package  x" > x.go; gofmt -l x.go'
printf 'package main\nimport "C"\nfunc main() { println("cgo works") }\n' > cgo.go
has gcc 'cgo works' env CGO_ENABLED=1 GOCACHE="$t/cache" go run cgo.go
# The desk tools call this path by name.
has git 'version 2\.(4[6-9]|[5-9][0-9])' /usr/bin/git version
has 'git identity' '^none$' bash -c 'git config --get user.email || echo none'
has grep 'GNU grep' grep --version
has sed 'GNU sed' sed --version
has find 'GNU findutils' find --version
has diff 'GNU diffutils' diff --version
has cmp 'GNU diffutils' cmp --version
has tar 'GNU tar' tar --version
has awk '^3$' awk 'BEGIN { print 1 + 2 }'
has python3 '^3\.13\.[0-9]+ 6\.' /usr/bin/python3 -c 'import platform, yaml; print(platform.python_version(), yaml.__version__, yaml.CSafeLoader and "libyaml")'
has statusgen 'verifyrun' statusgen verifyrun --help
has yq 'mikefarah.* v4\.' yq --version
has jq '^jq-1\.7' jq --version
has kustomize 'v5\.8' kustomize version
has curl '^curl 8' curl --version
has make 'GNU Make 4' make --version
has patch 'GNU patch' patch --version
has shellcheck 'version: 0\.' shellcheck --version
has gitleaks '^8\.30' gitleaks version
has actionlint '^1\.7\.7' actionlint -version
has node '^v22\.' node --version
has js-yaml '^1$' node -e 'console.log(require("js-yaml").load("a: 1").a)'
has trufflehog '^trufflehog 3\.101\.0' trufflehog --version
has rg '^ripgrep 14' rg --version
for c in ps pgrep; do has $c 'procps' $c --version; done
for c in unshare timeout sha256sum od base64 comm xargs mktemp; do has $c "$c" $c --version; done
has shasum '^[0-9]' shasum --version
has postgres 'PostgreSQL\) 18\.' postgres --version
has initdb 'Success' initdb -D "$t/pg" --no-sync -A trust
has pg_ctl 'server started' pg_ctl -D "$t/pg" -w -l "$t/pg.log" -o "-k $t -c listen_addresses=" start
has psql '^ *2$' psql -h "$t" -d postgres -tc 'select 1 + 1'
has 'pg stop' 'server stopped' pg_ctl -D "$t/pg" -w stop
has verifypod 'usage: verifypod' bash -c 'verifypod 2>&1 || true'
# The importer lets a check name exactly these programs.
list=/usr/local/share/verify/tools.txt n=0
while read -r tool; do
  case $tool in ''|'#'*) continue ;; esac
  if command -v "$tool" >/dev/null; then n=$((n + 1)); else printf 'FAIL  %-12s listed in %s, not in the image\n' "$tool" $list; bad=1; fi
done < $list
[ $n -gt 0 ] && printf 'ok    %s programs of %s are there\n' $n $list || { printf 'FAIL  %s names no program\n' $list; bad=1; }
exit $bad
