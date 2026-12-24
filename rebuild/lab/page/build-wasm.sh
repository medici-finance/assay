#!/bin/sh
# Builds desk commands for the browser: build-old.sh SRC_MODULE_ROOT DESK_DIR OUT TOOLS...
# The unix platform files are used as they are, with the build tag widened to js, and the
# toolchain's js syscall package is given the few unix calls they name (locks that always
# succeed, no process groups, no exec). No behaviour of the tools themselves is changed.
set -e
src=$1; desk=$2; out=$3; shift 3
w=$(mktemp -d); g=$(go env GOROOT)/src/syscall; printf '{"Replace":{' > "$w/o.json"
sed 's/^type SysProcAttr struct {/type SysProcAttr struct {\n\tSetpgid, Setsid bool\n\tPgid int\n\tPdeathsig Signal/' "$g/syscall_js.go" > "$w/sys.go"
cat > "$w/lab.go" <<'G'
package syscall

const LOCK_EX, LOCK_NB, LOCK_SH, LOCK_UN, RUSAGE_SELF, O_NOFOLLOW, O_NONBLOCK = 2, 4, 1, 8, 0, 0, 0

func Flock(int, int) error                                { return nil }
func Exec(string, []string, []string) error               { return ENOSYS }
func Getrusage(int, *Rusage) error                        { return ENOSYS }
G
printf '"%s":"%s","%s":"%s"' "$g/syscall_js.go" "$w/sys.go" "$g/zz_lab_js.go" "$w/lab.go" >> "$w/o.json"
cd "$src"
for f in $(grep -rlE '^//go:build (unix|!windows|linux \|\| darwin|unix && .*|linux)$' --include='*.go' . | grep -vE '_test.go|/testdata/|_linux.go|gitcore'); do
  n=$src/$(dirname "${f#./}")/zz_$(basename "$f" .go)_lab.go; t=$w/$(echo "$f" | tr / _)
  sed -e 's/^\/\/go:build .*/\/\/go:build js/' -e 's/"golang.org\/x\/sys\/unix"/unix "syscall"/' "$f" > "$t"; printf ',"%s":"%s"' "$n" "$t" >> "$w/o.json"
done
# Untagged files that import x/sys/unix are replaced in place, with the same names from syscall.
for f in $(grep -rl '"golang.org/x/sys/unix"' --include='*.go' . | grep -vE '_test.go|/testdata/|_linux.go|gitcore'); do
  grep -q '^//go:build' "$f" && continue
  t=$w/plain$(echo "$f" | tr / _); sed 's/"golang.org\/x\/sys\/unix"/unix "syscall"/' "$f" > "$t"; printf ',"%s":"%s"' "$src/${f#./}" "$t" >> "$w/o.json"
done
# The rebuilt kit reads /proc in a Linux-only file; the browser has no processes, so the same code finds none.
f=internal/kit/proc_linux.go
[ -f "$f" ] && { t=$w/proc.go; cp "$f" "$t"; printf ',"%s":"%s"' "$src/internal/kit/zz_proc_lab.go" "$t" >> "$w/o.json"; }
printf '}}' >> "$w/o.json"
cd "$desk"
for t in "$@"; do GOOS=js GOARCH=wasm GOFLAGS=-buildvcs=false go build -overlay "$w/o.json" -trimpath -ldflags "-s -w $LAB_LDFLAGS" -o "$out/$t.wasm" "./cmd/$t" 2>&1 | grep -v '^#' | head -20; done
rm -rf "$w"
