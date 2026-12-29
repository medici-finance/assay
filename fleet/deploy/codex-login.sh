#!/usr/bin/env bash
# Sign in to Codex and put the login into the fleet's pool. Run it on your own computer, once for each login.
#
#   codex-login.sh [--context NAME] LOGIN               a ChatGPT login: shows an address and a code to type there
#   codex-login.sh [--context NAME] --key LOGIN         an API key, which it asks for without showing it
#   codex-login.sh [--context NAME] --renew LOGIN       a new login in place of one that is refused
#   codex-login.sh [--context NAME] --replace LOGIN     the same for one that still works
#
# LOGIN is a name of your choice, in small letters, digits and dashes. The board shows it, so do not use an account's address.
# The login is made in a new private directory, which is deleted in every case. Your own Codex login is not touched.
set -eu
say() { printf '%s\n' "$*" >&2; }
die() { say "error: $*"; exit 1; }
usage() { sed -n '2,12s/^# \{0,1\}//p' "$0"; exit 2; }
context='' act=add name='' key='' replace=''
while [ $# -gt 0 ]; do
  case $1 in
    --context) [ $# -ge 2 ] || usage; context=$2; shift ;;
    --key) key=1 ;;
    --renew) act=renew ;;
    --replace) replace=--replace ;;
    -*) usage ;;
    *) [ -z "$name" ] || usage; name=$1 ;;
  esac
  shift
done
[ -n "$name" ] || usage
case $name in *[!a-z0-9-]*|-*) die "a name has small letters, digits and dashes" ;; esac
command -v kubectl >/dev/null || die "kubectl is needed"
[ -n "$key" ] || command -v codex >/dev/null || die "Codex is needed: npm install -g @openai/codex"
[ -t 0 ] || die "run this in a terminal"
if [ -z "$context" ]; then
  context=$(kubectl config current-context 2>/dev/null) || die "no current kubectl context; add --context NAME"
  printf 'The login goes to the fleet on the cluster %s. Type that name to go on: ' "$context" >&2
  read -r answer
  [ "$answer" = "$context" ] || die "stopped, nothing changed"
fi
fleet() { kubectl --context "$context" -n fleet exec -i deploy/fleet-controller -c controller -- fleet "$@"; }
# Asked first, so that nobody signs in for nothing.
fleet codex list </dev/null >/dev/null || die "the fleet on $context gives no answer about its pool"
kind=chatgpt; [ -z "$key" ] || kind=key
fleet codex $act "$name" ${replace:+"$replace"} --ask=$kind </dev/null >/dev/null || die "the fleet would not take it, as said above. Nobody has to sign in, and nothing has changed"

umask 077
dir=$(mktemp -d "${TMPDIR:-/tmp}/codex-login.XXXXXX")
# Not "codex logout": that would end the login that the fleet has by then.
trap 'rm -rf "$dir"' EXIT
trap 'exit 130' HUP INT TERM QUIT
if [ -n "$key" ]; then
  printf 'OpenAI API key (not shown): ' >&2
  stty -echo; trap 'stty echo; rm -rf "$dir"' EXIT
  read -r value; stty echo; say ''
  case $value in ''|*[!A-Za-z0-9_-]*) die "that is no API key" ;; esac
  printf '{"auth_mode":"apikey","OPENAI_API_KEY":"%s"}' "$value" >"$dir/auth.json"
  value=''
else
  echo 'cli_auth_credentials_store = "file"' >"$dir/config.toml" # not in the keychain
  CODEX_HOME=$dir codex login --device-auth
  [ -s "$dir/auth.json" ] || die "Codex wrote no login"
fi
until fleet codex $act "$name" ${replace:+"$replace"} <"$dir/auth.json"; do
  printf 'The fleet did not take it. Enter tries again, n gives up and deletes this login: ' >&2
  read -r answer || answer=n
  [ -z "$answer" ] || die "not stored"
done
