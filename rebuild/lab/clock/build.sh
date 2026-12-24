#!/bin/sh
# Builds a set of binaries whose time.Now starts at $LAB_CLOCK (RFC3339 seconds since epoch) and
# then runs at normal speed. The source under test is untouched: only the toolchain's
# time.Now is overlaid, identically for the old and the new build.
# usage: build.sh OUTDIR MODULE_DIR PACKAGES...
set -e
out=$1; mod=$2; shift 2
work=$(mktemp -d)
src=$(go env GOROOT)/src/time/time.go
sed 's/^\tsec, nsec, mono := runtimeNow()$/\tsec, nsec, mono := runtimeNow()\n\tif labShift != 0 {\n\t\tsec += labShift\n\t}/' "$src" > "$work/time.go"
cat >> "$work/time.go" <<'G'

// labShift is fixed at start-up from LAB_CLOCK, so every process of one run agrees.
var labShift = func() int64 {
	s, ok := syscall.Getenv("LAB_CLOCK")
	if !ok {
		return 0
	}
	var n int64
	for _, c := range []byte(s) {
		if c < '0' || c > '9' {
			return 0
		}
		n = n*10 + int64(c-'0')
	}
	sec, _, _ := runtimeNow()
	base := sec
	if s, ok := syscall.Getenv("LAB_CLOCK_BASE"); ok {
		base = 0
		for _, c := range []byte(s) {
			base = base*10 + int64(c-'0')
		}
	}
	return n - base
}()
G
sed -i 's/^import (/import (\n\t"syscall"/' "$work/time.go"
printf '{"Replace":{"%s":"%s"}}' "$src" "$work/time.go" > "$work/overlay.json"
cd "$mod"
go build -overlay "$work/overlay.json" -trimpath -ldflags "$LAB_LDFLAGS" -o "$out" "$@"
