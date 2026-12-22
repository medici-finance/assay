#!/bin/sh
# Offline preflight checks only. All input is synthetic and the child is a shell stub.
set -eu
here=$(CDPATH='' cd "$(dirname "$0")" && pwd)
entry="$here/entrypoint.sh"
check() {
  label=$1 expected=$2 file=$3
  shift 3
  rc=0
  output=$(env -i PATH=/usr/bin:/bin ASSAY_DESK=worker-desk ASSAY_APP_PEM_FILE="$file" "$@" \
    sh "$entry" sh -c 'if [ "$1" = subscription ]; then
      test "$CLAUDE_CODE_OAUTH_TOKEN" = offline-oauth-marker || exit 6
    elif [ "${1#route-}" = "$1" ] && [ -z "${ANTHROPIC_API_KEY:-}${ANTHROPIC_AUTH_TOKEN:-}" ]; then
      exit 7
    fi
    echo child-ok' stub "$label" 2>&1) || rc=$?
  case "$output" in *offline-*) echo "$label leaked input" >&2; exit 1;; esac
  if [ "$rc" != "$expected" ]; then echo "$label expected $expected got $rc" >&2; exit 1; fi
  case "$expected:$output" in
    78:*child-ok*) echo "$label launched the child" >&2; exit 1 ;;
    0:*child-ok|78:*"refusing to start"*) ;;
    *) echo "$label missing expected result" >&2; exit 1 ;;
  esac
  echo "ok $label"
}
sub=CLAUDE_CODE_OAUTH_TOKEN=offline-oauth-marker
check subscription 0 "$entry" "$sub"
check no-model 78 "$entry"
check empty 78 "$entry" CLAUDE_CODE_OAUTH_TOKEN=
check whitespace 78 "$entry" 'CLAUDE_CODE_OAUTH_TOKEN=  '
check embedded-space 78 "$entry" 'CLAUDE_CODE_OAUTH_TOKEN=offline-invalid value'
case "$output" in
  *"no model credential found"*) echo "embedded-space reported a second, wrong cause" >&2; exit 1 ;;
esac
check missing-pem 78 "$here/missing-test-file" "$sub"
check api 0 "$entry" ANTHROPIC_API_KEY=offline-api-marker
check gateway 0 "$entry" ANTHROPIC_AUTH_TOKEN=offline-gateway-marker
# Launches that need no subscription keep working.
check route-bedrock-keys 0 "$entry" CLAUDE_CODE_USE_BEDROCK=1 \
  AWS_ACCESS_KEY_ID=offline-id AWS_SECRET_ACCESS_KEY=offline-secret
check route-bedrock-bearer 0 "$entry" CLAUDE_CODE_USE_BEDROCK=1 AWS_BEARER_TOKEN_BEDROCK=offline-bearer
check route-vertex-file 0 "$entry" CLAUDE_CODE_USE_VERTEX=1 "GOOGLE_APPLICATION_CREDENTIALS=$entry"
check route-identity-file 0 "$entry" "ANTHROPIC_IDENTITY_TOKEN_FILE=$entry"
for var in ANTHROPIC_API_KEY ANTHROPIC_AUTH_TOKEN ANTHROPIC_BASE_URL ANTHROPIC_CUSTOM_HEADERS \
           CLAUDE_CODE_USE_BEDROCK CLAUDE_CODE_USE_VERTEX CLAUDE_CODE_USE_FOUNDRY \
           CLAUDE_CODE_USE_ANTHROPIC_AWS CLAUDE_CODE_USE_ANTHROPIC_GOOGLE_CLOUD \
           CLAUDE_CODE_USE_MANTLE \
           ANTHROPIC_IDENTITY_TOKEN ANTHROPIC_IDENTITY_TOKEN_FILE ANTHROPIC_PROFILE \
           AWS_BEARER_TOKEN_BEDROCK GOOGLE_APPLICATION_CREDENTIALS; do
  check "conflict-$var" 78 "$entry" "$sub" "$var=offline-conflict"
done
