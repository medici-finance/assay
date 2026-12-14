#!/usr/bin/env bash
# migrate-cell.test.sh — offline refusal checks for migrate-cell.sh. Nothing here reaches a
# cluster, a database or Docker: every case stops in step 1, before any tool is needed.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd -P)
dir=""
trap '[ -z "$dir" ] || rm -rf "$dir"' EXIT
dir=$(mktemp -d)

kc="$dir/load.kubeconfig"
printf 'apiVersion: v1\nkind: Config\n' > "$kc"

run() {
	KUBECONFIG=/dev/null bash "$here/migrate-cell.sh" --cell example-cell --kubectl assay-pg/assay-pg \
		--load-kubeconfig "$kc" --target-dsn 'host=db.example.com' \
		--target-passfile "$dir/passfile" --backup-dir "$dir" 2>&1 || true
}

# The load kubeconfig holds a bearer credential, so it gets the same mode rule as a passfile.
chmod 0644 "$kc"
out=$(run)
case "$out" in
*"load kubeconfig '$kc' has mode 644"*) ;;
*) printf 'migrate-cell.sh accepted a group-readable --load-kubeconfig:\n%s\n' "$out" >&2; exit 1 ;;
esac

# Control: at 0600 the mode check passes and a later step-1 refusal fires instead.
chmod 0600 "$kc"
out=$(run)
case "$out" in
*"has mode"*) printf 'migrate-cell.sh refused a 0600 --load-kubeconfig:\n%s\n' "$out" >&2; exit 1 ;;
*"--target-dsn"*) ;;
*) printf 'migrate-cell.sh did not reach the DSN check:\n%s\n' "$out" >&2; exit 1 ;;
esac
