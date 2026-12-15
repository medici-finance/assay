// winparity — parity guard for the Windows build script against the Unix Makefile.
//
// The Windows counterpart to the root Makefile is scripts/build-windows.ps1. It
// mirrors the Makefile's `.PHONY` target set by hand, and a hand-kept mirror
// drifts: a target added to one file and not the other ships a Windows build
// that quietly lost (or invented) a target. This is the check that reddens on
// that state, the same way tools/skillslint's guardrail byte-diff and
// tools/pairedversions' front-door check redden on their own drift classes.
//
// It asserts two things about scripts/build-windows.ps1: (1) the set of targets
// between the `MAKEFILE-PARITY TARGETS (BEGIN/END)` markers equals the set of
// targets on the Makefile's `.PHONY:` line; and (2) the script is Windows
// PowerShell 5.1-clean — ASCII-only with no `>>>` in strings — so powershell.exe
// (not just pwsh 7) parses it (#678).
//
// FAIL-CLOSED, three-state. checked-clean is exit 0; a checked disagreement and
// a could-not-check are both non-zero and are reported as themselves. A file
// that could not be read or parsed has cleared nothing and never renders green
// (docs/three-state-instrument-rule.md).
//
// Usage:
//
//	go run . --root ../..     # from tools/winparity/
//	winparity --root .        # exit 0 = in parity, 1 = drift or could-not-check, 2 = usage error
//
// Network: none. It reads only two files under --root.
package main

import "os"

func main() {
	os.Exit(runCLI(os.Args[1:], os.Stdout, os.Stderr, cliEnv{lookupEnv: os.LookupEnv, check: checkMain}))
}
