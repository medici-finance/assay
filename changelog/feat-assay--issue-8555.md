### Fixed
- `statusgen --lint` no longer reports `gotest-run-vacuous` on a Verify row that writes an anchored `go test -run '^Name$'` to a fresh `mktemp` file and requires `test "$(grep -c -F -e "--- PASS: Name " "$f")" -eq 1`: that count fails the row when the test did not run. Any other count assertion of this kind is still reported.
