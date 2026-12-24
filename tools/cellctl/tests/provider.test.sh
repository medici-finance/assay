#!/usr/bin/env bash
# provider.test.sh — cellctl's --provider / CELL_PROVIDER, against a fixture house cell.
#
# What it proves (each an `assert` below):
#   desk   no provider (unset CELL_PROVIDER, no --provider): launches exactly as before — no
#          ANTHROPIC_BASE_URL/ANTHROPIC_AUTH_TOKEN, dry-run says provider=anthropic
#          --provider <name> with CELL_PROVIDER_<NAME>_BASE_URL/_TOKEN_ENV declared and the named
#          token env var set in THIS shell: launches with ANTHROPIC_BASE_URL/ANTHROPIC_AUTH_TOKEN
#          exported from those, dry-run says provider=<name>
#          --provider <name> with the BASE_URL var missing: refused, names the missing variable
#          --provider <name> with the TOKEN_ENV var missing: refused, names the missing variable
#          --provider <name> with TOKEN_ENV declared but that env var unset in this shell: refused,
#          names the env var — and never the token value, because there is none to leak
#          CELL_PROVIDER in cell.env is the default when --provider is not given; --provider
#          overrides it for one run without touching cell.env
#   check  CELL_PROVIDER unset → n/a row, not a MISS (a provider is opt-in)
#          CELL_PROVIDER set and fully configured, token present → all three rows ok
#          CELL_PROVIDER set but the token env var is unset in this shell → MISS (per the brief:
#          "check MISSes when the token env var named by CELL_PROVIDER_<NAME>_TOKEN_ENV is unset")
#   up     --provider threads onto every role window's own `cellctl desk` invocation (the same
#          mechanism --model uses, verified in model-override.test.sh)
#   set    `cellctl set <cell> CELL_PROVIDER=<name>` and the CELL_PROVIDER_<NAME>_* keys are
#          accepted without --force (an unrelated key still needs it)
#   #1303  built-in `kimi`/`glm` presets (endpoint, token env NAME, default model) resolve with no
#          CELL_PROVIDER_<NAME>_* line and are overridden piecewise by one; CELL_PROVIDER_<NAME>_MODEL;
#          the launch unsets ANTHROPIC_API_KEY and exports ANTHROPIC_MODEL + the three
#          ANTHROPIC_DEFAULT_*_MODEL aliases; model precedence --model > per-role pin > provider
#          model; codex + provider refused; check/show rows name the env var and set/unset only
#
# No network: the "provider" here is a fake base URL, and the token is a fixture string in an
# env var this suite sets — nothing is sent anywhere. `claude` is a stub that records its argv
# and env instead of running. The assert strings are single-quoted on purpose (eval'd at assert
# time), and the variables they read look unused to a static pass.
# shellcheck disable=SC2016,SC2034
set -euo pipefail

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# The binary under test. $CELLCTL lets the SAME suite run against either implementation
# (the bash oracle, the default, or the Go port) — desk-containers/10.
CELLCTL="${CELLCTL:-$HERE/../testdata/cellctl-shell-oracle.sh}"; [[ "$CELLCTL" == /* ]] || CELLCTL="$PWD/$CELLCTL"
# Fail closed before the EXIT trap: on bash 3.2 `cd ""` succeeds, so a failed mktemp
# must never leave T at the caller's directory for the trap to delete (#6161).
made="$(mktemp -d "${TMPDIR:-/tmp}/cellctl-provider.XXXXXX")" || exit 1
[ -n "$made" ] && [ -d "$made" ] || exit 1
T="$(cd "$made" && pwd -P)" || exit 1
[ -n "$T" ] || exit 1
trap 'suite_status=$?; if declare -F private_deskwt_finish >/dev/null; then private_deskwt_finish || suite_status=1; fi; rm -rf "$T"; exit "$suite_status"' EXIT
fails=0
assert(){ if eval "$2"; then echo "  ok    $1"; else echo "  FAIL  $1"; fails=$((fails+1)); fi; }

unset CELL CELL_KIND CELL_FORGE CELL_REPO CELL_ROOTS CELL_COCKPIT CELLS_CONFIG ROLES DESKD \
      DESKD_ADDR DESKD_INDEX DESK_MODEL_DEFAULT DESK_MODEL_the_desk TMUX_SESSION CELL_ATTENDED \
      CELL_PROVIDER CELL_PROVIDER_ZAI_BASE_URL CELL_PROVIDER_ZAI_TOKEN_ENV ZAI_API_KEY \
      MODEL_OVERRIDE DESK_MODEL_OVERRIDE
# A host running claude against a provider carries these in its own shell; the "no provider" rows
# assert they are NOT exported, so an inherited value must never reach the fixture launch.
unset ANTHROPIC_BASE_URL ANTHROPIC_AUTH_TOKEN ANTHROPIC_API_KEY ANTHROPIC_MODEL \
      ANTHROPIC_DEFAULT_OPUS_MODEL ANTHROPIC_DEFAULT_SONNET_MODEL ANTHROPIC_DEFAULT_HAIKU_MODEL

# ---------------------------------------------------------------- fixtures
export HOME="$T/home"; mkdir -p "$HOME/.config/gh"
printf '[user]\n\tname = Example Operator\n\temail = operator@example.invalid\n' > "$HOME/.gitconfig"
export GIT_CONFIG_NOSYSTEM=1
source "$HERE/quiet-git.sh"
quiet_git "$T" || exit 1
export ASSAY_CONFIG_HOME="$T/operator-config"; mkdir -p "$ASSAY_CONFIG_HOME"
printf 'ASSAY_BLESS_LOGIN=example-human:1\nASSAY_TRUSTED_LOGINS=example-human:1\n' > "$ASSAY_CONFIG_HOME/roster.env"
git init -q --bare -b main "$T/origin.git"
git clone -q "$T/origin.git" "$T/seed" 2>/dev/null
mkdir -p "$T/seed/docs/streams"; echo "# streams" > "$T/seed/docs/streams/README.md"
git -C "$T/seed" add -A && git -C "$T/seed" -c user.name=x -c user.email=x@example.invalid commit -q -m seed
git -C "$T/seed" push -q origin main
git clone -q "$T/origin.git" "$T/checkout"
REPO="$T/checkout"
ROOTS="example-org/example-repo=$REPO"

export DESK_TOOLS_BIN="$T/desk-tools"; mkdir -p "$DESK_TOOLS_BIN" "$T/bin"
for v in deskboot deskroster deskwt deskboard deskdispatch deskpr deskfile deskpost desktoken; do
  printf '#!/usr/bin/env bash\nexit 0\n' > "$DESK_TOOLS_BIN/$v"; chmod +x "$DESK_TOOLS_BIN/$v"
done
printf '#!/usr/bin/env bash\necho "$HOME" > "%s/deskroster.home"\nexit 0\n' "$T" > "$DESK_TOOLS_BIN/deskroster"
chmod +x "$DESK_TOOLS_BIN/deskroster"
# claude stub: plugin housekeeping answers as enabled; anything else records env+argv instead of
# running (mirrors house-cell.test.sh's fixture exactly).
cat > "$T/bin/claude" <<'EOF'
#!/usr/bin/env bash
case "${1:-} ${2:-}" in
  "plugin enable") exit 0 ;;
  "plugin list") printf '[{"id":"assay@assay","version":"0.0.0","scope":"project","enabled":true}]\n'; exit 0 ;;
esac
{
  echo "ANTHROPIC_BASE_URL=${ANTHROPIC_BASE_URL:-}"
  echo "ANTHROPIC_AUTH_TOKEN=${ANTHROPIC_AUTH_TOKEN:-}"
  echo "ANTHROPIC_API_KEY=${ANTHROPIC_API_KEY-<unset>}"
  echo "ANTHROPIC_MODEL=${ANTHROPIC_MODEL-<unset>}"
  echo "ANTHROPIC_DEFAULT_OPUS_MODEL=${ANTHROPIC_DEFAULT_OPUS_MODEL-<unset>}"
  echo "ANTHROPIC_DEFAULT_SONNET_MODEL=${ANTHROPIC_DEFAULT_SONNET_MODEL-<unset>}"
  echo "ANTHROPIC_DEFAULT_HAIKU_MODEL=${ANTHROPIC_DEFAULT_HAIKU_MODEL-<unset>}"
  echo "ARGS=$*"
} > "$CELLCTL_TEST_OUT"
EOF
chmod +x "$T/bin/claude"
printf '#!/usr/bin/env bash\nexit 1\n' > "$T/bin/tmux"; chmod +x "$T/bin/tmux"
# shellcheck source=SCRIPTDIR/private-path.sh
source "$HERE/private-path.sh"
private_path "$T/bin"
private_deskwt "$T/bin"
export CELLS_ROOT="$T/cells" CLAUDE_CONFIG_DIR="$T/claude-config"; mkdir -p "$CLAUDE_CONFIG_DIR"
# regression: #2738 — normal-path isolation and real-launch positive control.
private_deskwt_check "$CELLCTL" "$REPO"

"$CELLCTL" new example-cell --kind house --repo "$REPO" --roots "$ROOTS" >/dev/null
CELL="$CELLS_ROOT/example-cell"

# ---------------------------------------------------------------- desk: no provider (baseline)
echo "[desk: no provider]"
out="$(DRY_RUN=1 "$CELLCTL" desk example-cell worker-desk 2>&1)"
assert "dry-run with no provider says provider=anthropic" 'grep -q "provider=anthropic" <<<"$out"'
export CELLCTL_TEST_OUT="$T/launch-baseline.env"
"$CELLCTL" desk example-cell worker-desk >/dev/null 2>&1
assert "no provider → ANTHROPIC_BASE_URL is NOT exported" 'grep -qx "ANTHROPIC_BASE_URL=" "$CELLCTL_TEST_OUT"'
assert "no provider → ANTHROPIC_AUTH_TOKEN is NOT exported" 'grep -qx "ANTHROPIC_AUTH_TOKEN=" "$CELLCTL_TEST_OUT"'

# ---------------------------------------------------------------- desk: --provider, fully configured
echo "[desk: --provider zai, fully configured]"
export CELL_PROVIDER_ZAI_BASE_URL="https://api.z.ai/api/anthropic"
export CELL_PROVIDER_ZAI_TOKEN_ENV="ZAI_API_KEY"
export ZAI_API_KEY="fixture-token-value-not-real"
out="$(DRY_RUN=1 "$CELLCTL" desk example-cell worker-desk --provider zai 2>&1)"
assert "dry-run with --provider zai says provider=zai" 'grep -q "provider=zai" <<<"$out"'
export CELLCTL_TEST_OUT="$T/launch-zai.env"
"$CELLCTL" desk example-cell worker-desk --provider zai >/dev/null 2>&1
assert "ANTHROPIC_BASE_URL exported from CELL_PROVIDER_ZAI_BASE_URL" 'grep -qxF "ANTHROPIC_BASE_URL=https://api.z.ai/api/anthropic" "$CELLCTL_TEST_OUT"'
assert "ANTHROPIC_AUTH_TOKEN exported from \$ZAI_API_KEY (never the var name)" 'grep -qxF "ANTHROPIC_AUTH_TOKEN=fixture-token-value-not-real" "$CELLCTL_TEST_OUT"'
assert "the model NAME is unaffected by the provider" 'grep -q -- "--model sonnet" "$CELLCTL_TEST_OUT"'

# ---------------------------------------------------------------- desk: missing pieces refuse cleanly
echo "[desk: provider misconfiguration refuses, never guesses]"
out="$(DRY_RUN=1 "$CELLCTL" desk example-cell worker-desk --provider nope 2>&1)" && rc=0 || rc=$?
assert "unknown provider (no BASE_URL declared) is refused" '[[ $rc -ne 0 ]] && grep -q "CELL_PROVIDER_NOPE_BASE_URL is not set" <<<"$out"'

unset CELL_PROVIDER_ZAI_TOKEN_ENV
out="$(DRY_RUN=1 "$CELLCTL" desk example-cell worker-desk --provider zai 2>&1)" && rc=0 || rc=$?
assert "BASE_URL set but TOKEN_ENV missing is refused, names the variable" '[[ $rc -ne 0 ]] && grep -q "CELL_PROVIDER_ZAI_TOKEN_ENV is not set" <<<"$out"'
export CELL_PROVIDER_ZAI_TOKEN_ENV="ZAI_API_KEY"

unset ZAI_API_KEY
out="$(DRY_RUN=1 "$CELLCTL" desk example-cell worker-desk --provider zai 2>&1)" && rc=0 || rc=$?
assert "TOKEN_ENV declared but unset in this shell is refused, names the env var" '[[ $rc -ne 0 ]] && grep -q "\$ZAI_API_KEY" <<<"$out" && grep -q "not set in this shell" <<<"$out"'
export ZAI_API_KEY="fixture-token-value-not-real"

# ---------------------------------------------------------------- CELL_PROVIDER default in cell.env
echo "[desk: CELL_PROVIDER default]"
printf 'CELL_PROVIDER=zai\n' >> "$CELL/cell.env"
out="$(DRY_RUN=1 "$CELLCTL" desk example-cell worker-desk 2>&1)"
assert "cell.env CELL_PROVIDER is used when --provider is not given" 'grep -q "provider=zai" <<<"$out"'
out="$(DRY_RUN=1 "$CELLCTL" desk example-cell worker-desk --provider anthropic 2>&1)" && rc=0 || rc=$?
# "anthropic" is not a declared provider name (no CELL_PROVIDER_ANTHROPIC_* vars) — an explicit
# --provider always resolves through the same mechanism, it does not special-case the word
# "anthropic" as "no provider". Declaring anthropic's own vars would be how to override BACK.
assert "an explicit --provider overrides cell.env's default for one run" '[[ $rc -ne 0 ]] && grep -q "CELL_PROVIDER_ANTHROPIC_BASE_URL is not set" <<<"$out"'
sed -i.bak '/^CELL_PROVIDER=zai$/d' "$CELL/cell.env"; rm -f "$CELL/cell.env.bak"

# ---------------------------------------------------------------- check
echo "[check]"
out="$("$CELLCTL" check example-cell 2>&1)"; rc=$?
assert "CELL_PROVIDER unset → n/a, not a MISS (opt-in), check still exits 0" '[[ $rc -eq 0 ]] && grep -q "n/a   provider — CELL_PROVIDER unset" <<<"$out"'

printf 'CELL_PROVIDER=zai\n' >> "$CELL/cell.env"
out="$("$CELLCTL" check example-cell 2>&1)"; rc=$?
assert "CELL_PROVIDER set + fully configured + token present → exits 0" '[[ $rc -eq 0 ]]'
assert "... base URL row ok" 'grep -q "ok    provider zai: CELL_PROVIDER_ZAI_BASE_URL" <<<"$out"'
assert "... token-env-name row ok" 'grep -q "ok    provider zai: CELL_PROVIDER_ZAI_TOKEN_ENV" <<<"$out"'
assert "... token-present row ok" 'grep -q "ok    provider zai: \$ZAI_API_KEY is set in this shell" <<<"$out"'

unset ZAI_API_KEY
out="$("$CELLCTL" check example-cell 2>&1)" && rc=0 || rc=$?
assert "the named token env var unset in THIS shell → MISS, check fails" '[[ $rc -eq 1 ]] && grep -q "MISS  provider zai: \$ZAI_API_KEY is set in this shell" <<<"$out"'
export ZAI_API_KEY="fixture-token-value-not-real"
sed -i.bak '/^CELL_PROVIDER=zai$/d' "$CELL/cell.env"; rm -f "$CELL/cell.env.bak"

# ---------------------------------------------------------------- up: threads to every role window
echo "[up: --provider threads to every role window]"
out="$(DRY_RUN=1 "$CELLCTL" up example-cell --cockpit tmux --provider zai 2>&1)"
assert "up --provider dry-run announces it" 'grep -q "provider=zai (override)" <<<"$out"'
assert "the-desk window command carries --provider zai" "grep -q \"the-desk: .*desk 'example-cell' 'the-desk' --provider 'zai'\" <<<\"\$out\""
assert "worker-desk window command carries --provider zai too" "grep -q \"worker-desk: .*desk 'example-cell' 'worker-desk' --provider 'zai'\" <<<\"\$out\""

# ---------------------------------------------------------------- set: known-key allowlist
echo "[set]"
out="$("$CELLCTL" set example-cell CELL_PROVIDER=zai 2>&1)" && rc=0 || rc=$?
assert "'cellctl set' accepts CELL_PROVIDER without --force" '[[ $rc -eq 0 ]] && grep -qx "CELL_PROVIDER=zai" "$CELL/cell.env"'
out="$("$CELLCTL" set example-cell CELL_PROVIDER_ZAI_BASE_URL=https://api.z.ai/api/anthropic 2>&1)" && rc=0 || rc=$?
assert "'cellctl set' accepts CELL_PROVIDER_<NAME>_BASE_URL without --force" '[[ $rc -eq 0 ]]'
out="$("$CELLCTL" set example-cell CELL_PROVIDER_ZAI_TOKEN_ENV=ZAI_API_KEY 2>&1)" && rc=0 || rc=$?
assert "'cellctl set' accepts CELL_PROVIDER_<NAME>_TOKEN_ENV without --force" '[[ $rc -eq 0 ]]'
out="$("$CELLCTL" set example-cell SOME_RANDOM_KEY=x 2>&1)" && rc=0 || rc=$?
assert "an unrelated unknown key still needs --force (the allowlist is not wide open)" '[[ $rc -ne 0 ]] && grep -q "not a known cell.env key" <<<"$out"'

out="$("$CELLCTL" set example-cell CELL_PROVIDER_ZAI_MODEL=glm-custom 2>&1)" && rc=0 || rc=$?
assert "'cellctl set' accepts CELL_PROVIDER_<NAME>_MODEL without --force (#1303)" '[[ $rc -eq 0 ]]'
sed -i.bak '/^CELL_PROVIDER=zai$/d; /^CELL_PROVIDER_ZAI_/d' "$CELL/cell.env"; rm -f "$CELL/cell.env.bak"
unset CELL_PROVIDER_ZAI_BASE_URL CELL_PROVIDER_ZAI_TOKEN_ENV

# ================================================================ #1303: presets, _MODEL, launch env
echo "[presets: kimi/glm resolve with no CELL_PROVIDER_<NAME>_* line]"
unset KIMI_API_KEY ZAI_API_KEY
out="$(DRY_RUN=1 "$CELLCTL" desk example-cell worker-desk --provider kimi 2>&1)" && rc=0 || rc=$?
assert "preset kimi with \$KIMI_API_KEY unset is refused naming the env var (never a value)" '[[ $rc -ne 0 ]] && grep -q "\$KIMI_API_KEY" <<<"$out" && grep -q "not set in this shell" <<<"$out"'
export KIMI_API_KEY="fixture-kimi-token-not-real"
out="$(DRY_RUN=1 "$CELLCTL" desk example-cell worker-desk --provider kimi 2>&1)" && rc=0 || rc=$?
assert "preset kimi resolves with only the env var exported (exit 0)" '[[ $rc -eq 0 ]] && grep -q "provider=kimi" <<<"$out"'
assert "with no --model and no per-role pin the preset model is used, tagged with its source" 'grep -q "model=k3\[1m\] (provider:kimi (CELL_PROVIDER_KIMI_MODEL))" <<<"$out"'
export CELLCTL_TEST_OUT="$T/launch-kimi.env"
ANTHROPIC_API_KEY="inherited-api-key-fixture" "$CELLCTL" desk example-cell worker-desk --provider kimi >/dev/null 2>&1
assert "ANTHROPIC_BASE_URL is the kimi preset endpoint" 'grep -qxF "ANTHROPIC_BASE_URL=https://api.kimi.com/coding" "$CELLCTL_TEST_OUT"'
assert "ANTHROPIC_AUTH_TOKEN comes from \$KIMI_API_KEY" 'grep -qxF "ANTHROPIC_AUTH_TOKEN=fixture-kimi-token-not-real" "$CELLCTL_TEST_OUT"'
assert "an inherited ANTHROPIC_API_KEY is UNSET for the launched process" 'grep -qxF "ANTHROPIC_API_KEY=<unset>" "$CELLCTL_TEST_OUT"'
assert "ANTHROPIC_MODEL is exported as the launch model" 'grep -qxF "ANTHROPIC_MODEL=k3[1m]" "$CELLCTL_TEST_OUT"'
assert "the three tier aliases are pinned to the provider model" 'grep -qxF "ANTHROPIC_DEFAULT_OPUS_MODEL=k3[1m]" "$CELLCTL_TEST_OUT" && grep -qxF "ANTHROPIC_DEFAULT_SONNET_MODEL=k3[1m]" "$CELLCTL_TEST_OUT" && grep -qxF "ANTHROPIC_DEFAULT_HAIKU_MODEL=k3[1m]" "$CELLCTL_TEST_OUT"'
assert "claude is launched with --model k3[1m]" 'grep -q -- "--model k3\[1m\]" "$CELLCTL_TEST_OUT"'

export CELLCTL_TEST_OUT="$T/launch-none.env"
ANTHROPIC_API_KEY="inherited-api-key-fixture" "$CELLCTL" desk example-cell worker-desk >/dev/null 2>&1
assert "no provider → ANTHROPIC_API_KEY is left alone and no model vars are exported (unchanged arm)" 'grep -qxF "ANTHROPIC_API_KEY=inherited-api-key-fixture" "$CELLCTL_TEST_OUT" && grep -qxF "ANTHROPIC_MODEL=<unset>" "$CELLCTL_TEST_OUT" && grep -qxF "ANTHROPIC_DEFAULT_SONNET_MODEL=<unset>" "$CELLCTL_TEST_OUT"'

echo "[presets: glm]"
export ZAI_API_KEY="fixture-zai-token-not-real"
export CELLCTL_TEST_OUT="$T/launch-glm.env"
"$CELLCTL" desk example-cell worker-desk --provider glm >/dev/null 2>&1
assert "glm preset endpoint + token env" 'grep -qxF "ANTHROPIC_BASE_URL=https://api.z.ai/api/anthropic" "$CELLCTL_TEST_OUT" && grep -qxF "ANTHROPIC_AUTH_TOKEN=fixture-zai-token-not-real" "$CELLCTL_TEST_OUT"'

# ================================================================ #6183: per-tier provider models retired
echo "[glm: every role and every tier alias runs the flat glm-5.3[1m] (per-tier provider keys retired, #6183)]"
assert "a MID-tier role (worker-desk) launches on the flat glm-5.3[1m]" 'grep -qxF "ANTHROPIC_MODEL=glm-5.3[1m]" "$CELLCTL_TEST_OUT" && grep -q -- "--model glm-5.3\[1m\]" "$CELLCTL_TEST_OUT"'
assert "ANTHROPIC_DEFAULT_OPUS/SONNET/HAIKU_MODEL all map to the flat glm-5.3[1m]" 'grep -qxF "ANTHROPIC_DEFAULT_OPUS_MODEL=glm-5.3[1m]" "$CELLCTL_TEST_OUT" && grep -qxF "ANTHROPIC_DEFAULT_SONNET_MODEL=glm-5.3[1m]" "$CELLCTL_TEST_OUT" && grep -qxF "ANTHROPIC_DEFAULT_HAIKU_MODEL=glm-5.3[1m]" "$CELLCTL_TEST_OUT"'
export CELLCTL_TEST_OUT="$T/launch-glm-top.env"
# the scaffolded house cell pins the-desk (as the real one does) — clear the pin for this block so
# the-desk resolves through the provider arm, then restore it (the suite's own sed idiom).
sed -i.bak '/^DESK_MODEL_the_desk=/d' "$CELL/cell.env"; rm -f "$CELL/cell.env.bak"
"$CELLCTL" desk example-cell the-desk --provider glm >/dev/null 2>&1
assert "a TOP-tier role (the-desk) launches on the same flat glm-5.3[1m]" 'grep -qxF "ANTHROPIC_MODEL=glm-5.3[1m]" "$CELLCTL_TEST_OUT" && grep -q -- "--model glm-5.3\[1m\]" "$CELLCTL_TEST_OUT"'
out="$(DRY_RUN=1 "$CELLCTL" desk example-cell worker-desk --provider glm 2>&1)" && rc=0 || rc=$?
assert "dry-run names the flat provider source for the mid role" '[[ $rc -eq 0 ]] && grep -q "model=glm-5.3\[1m\] (provider:glm (CELL_PROVIDER_GLM_MODEL))" <<<"$out"'
out="$(DRY_RUN=1 "$CELLCTL" desk example-cell the-desk --provider glm 2>&1)" && rc=0 || rc=$?
assert "dry-run names the flat provider source for the-desk" '[[ $rc -eq 0 ]] && grep -q "model=glm-5.3\[1m\] (provider:glm (CELL_PROVIDER_GLM_MODEL))" <<<"$out"'
printf 'DESK_MODEL_the_desk=fable\n' >> "$CELL/cell.env"
out="$("$CELLCTL" set example-cell CELL_PROVIDER_GLM_MODEL_MID=retired 2>&1)" && rc=0 || rc=$?
assert "cellctl set refuses a retired per-tier key as not a known cell.env key" '[[ $rc -ne 0 ]] && grep -q "not a known cell.env key" <<<"$out" && ! grep -q "CELL_PROVIDER_GLM_MODEL_MID" "$CELL/cell.env"'
out="$(DRY_RUN=1 "$CELLCTL" desk example-cell worker-desk --provider glm --model-mid x 2>&1)" && rc=0 || rc=$?
assert "the retired --model-mid flag is refused, not silently ignored" '[[ $rc -ne 0 ]]'
out="$(DRY_RUN=1 "$CELLCTL" up example-cell --provider glm --model-mid x 2>&1)" && rc=0 || rc=$?
assert "up refuses the retired --model-mid flag too" '[[ $rc -ne 0 ]]'

echo "[presets: cell.env lines override the preset piecewise]"
export CELL_PROVIDER_GLM_MODEL="glm-custom"
out="$(DRY_RUN=1 "$CELLCTL" desk example-cell worker-desk --provider glm 2>&1)" && rc=0 || rc=$?
assert "CELL_PROVIDER_GLM_MODEL overrides the preset model" '[[ $rc -eq 0 ]] && grep -q "model=glm-custom (provider:glm" <<<"$out"'
assert "the overridden flat model is what the mid role runs, sourced from the cell.env key" 'grep -q "model=glm-custom (provider:glm (CELL_PROVIDER_GLM_MODEL))" <<<"$out"'
export CELL_PROVIDER_GLM_BASE_URL="https://proxy.example.invalid/anthropic"
export CELLCTL_TEST_OUT="$T/launch-glm2.env"
"$CELLCTL" desk example-cell worker-desk --provider glm >/dev/null 2>&1
assert "CELL_PROVIDER_GLM_BASE_URL overrides the preset endpoint; token env stays the preset" 'grep -qxF "ANTHROPIC_BASE_URL=https://proxy.example.invalid/anthropic" "$CELLCTL_TEST_OUT" && grep -qxF "ANTHROPIC_AUTH_TOKEN=fixture-zai-token-not-real" "$CELLCTL_TEST_OUT"'
assert "the sonnet alias follows the overridden flat model" 'grep -qxF "ANTHROPIC_DEFAULT_SONNET_MODEL=glm-custom" "$CELLCTL_TEST_OUT" && grep -qxF "ANTHROPIC_MODEL=glm-custom" "$CELLCTL_TEST_OUT"'
unset CELL_PROVIDER_GLM_MODEL CELL_PROVIDER_GLM_BASE_URL

echo "[presets: model precedence — --model, then the per-role pin, then the provider model]"
out="$(DRY_RUN=1 "$CELLCTL" desk example-cell worker-desk --provider kimi --model my-explicit 2>&1)" && rc=0 || rc=$?
assert "--model still overrides for one run" '[[ $rc -eq 0 ]] && grep -q "model=my-explicit (override)" <<<"$out"'
export CELLCTL_TEST_OUT="$T/launch-kimi-explicit.env"
"$CELLCTL" desk example-cell worker-desk --provider kimi --model my-explicit >/dev/null 2>&1
assert "ANTHROPIC_MODEL follows the launch model while the tier aliases keep the provider model" 'grep -qxF "ANTHROPIC_MODEL=my-explicit" "$CELLCTL_TEST_OUT" && grep -qxF "ANTHROPIC_DEFAULT_SONNET_MODEL=k3[1m]" "$CELLCTL_TEST_OUT"'
printf 'DESK_MODEL_worker_desk=pinned-role-model\n' >> "$CELL/cell.env"
out="$(DRY_RUN=1 "$CELLCTL" desk example-cell worker-desk --provider kimi 2>&1)" && rc=0 || rc=$?
assert "a per-role pin wins over the provider model" '[[ $rc -eq 0 ]] && grep -q "model=pinned-role-model" <<<"$out" && ! grep -q "provider:kimi" <<<"$out"'
sed -i.bak '/^DESK_MODEL_worker_desk=/d' "$CELL/cell.env"; rm -f "$CELL/cell.env.bak"
out="$(DRY_RUN=1 "$CELLCTL" desk example-cell worker-desk --provider kimi --harness codex 2>&1)" && rc=0 || rc=$?
assert "codex harness + provider is refused" '[[ $rc -ne 0 ]] && grep -q "no codex equivalent" <<<"$out"'

echo "[check: preset provider rows name the env var and set/unset, never a value]"
printf 'CELL_PROVIDER=kimi\n' >> "$CELL/cell.env"
out="$("$CELLCTL" check example-cell 2>&1)" && rc=0 || rc=$?
assert "check passes on the kimi preset with \$KIMI_API_KEY set" '[[ $rc -eq 0 ]]'
assert "base URL row shows the preset endpoint tagged (preset)" 'grep -q "ok    provider kimi: CELL_PROVIDER_KIMI_BASE_URL=https://api.kimi.com/coding (preset)" <<<"$out"'
assert "token-env row names KIMI_API_KEY tagged (preset)" 'grep -q "ok    provider kimi: CELL_PROVIDER_KIMI_TOKEN_ENV (names the token env var, never the token)=KIMI_API_KEY (preset)" <<<"$out"'
assert "token-present row says set, never the value" 'grep -q "ok    provider kimi: \$KIMI_API_KEY is set in this shell" <<<"$out" && ! grep -q "fixture-kimi-token-not-real" <<<"$out"'
assert "model row shows the preset model" 'grep -q "ok    provider kimi: model=k3\[1m\] (preset" <<<"$out"'
unset KIMI_API_KEY
out="$("$CELLCTL" check example-cell 2>&1)" && rc=0 || rc=$?
assert "\$KIMI_API_KEY unset → MISS, check fails, no value anywhere" '[[ $rc -eq 1 ]] && grep -q "MISS  provider kimi: \$KIMI_API_KEY is set in this shell" <<<"$out"'
export KIMI_API_KEY="fixture-kimi-token-not-real"

echo "[show: provider lines]"
out="$("$CELLCTL" show example-cell 2>&1)" && rc=0 || rc=$?
assert "show reports the provider from cell.env and its preset detail with set/unset only" '[[ $rc -eq 0 ]] && grep -qx "\[show\] CELL_PROVIDER=kimi (cell.env)" <<<"$out" && grep -qx "\[show\] provider kimi base_url=https://api.kimi.com/coding (preset)" <<<"$out" && grep -qx "\[show\] provider kimi token_env=KIMI_API_KEY (preset; set in this shell)" <<<"$out" && grep -qx "\[show\] provider kimi model=k3\[1m\] (preset)" <<<"$out" && ! grep -q "fixture-kimi" <<<"$out"'
out="$("$CELLCTL" show example-cell --provider glm 2>&1)" && rc=0 || rc=$?
assert "show --provider glm: flag source + glm preset" 'grep -qx "\[show\] CELL_PROVIDER=glm (flag)" <<<"$out" && grep -qx "\[show\] provider glm model=glm-5.3\[1m\] (preset)" <<<"$out"'
sed -i.bak '/^CELL_PROVIDER=kimi$/d' "$CELL/cell.env"; rm -f "$CELL/cell.env.bak"

echo "[set/up: --provider kimi|glm]"
out="$("$CELLCTL" set example-cell --provider glm 2>&1)" && rc=0 || rc=$?
assert "cellctl set --provider glm persists CELL_PROVIDER=glm" '[[ $rc -eq 0 ]] && grep -qx "CELL_PROVIDER=glm" "$CELL/cell.env"'
out="$(DRY_RUN=1 "$CELLCTL" up example-cell --cockpit tmux --provider kimi 2>&1)" && rc=0 || rc=$?
assert "up --provider kimi threads onto every role window" "[[ \$rc -eq 0 ]] && grep -q \"worker-desk: .*desk 'example-cell' 'worker-desk' --provider 'kimi'\" <<<\"\$out\""
sed -i.bak '/^CELL_PROVIDER=glm$/d' "$CELL/cell.env"; rm -f "$CELL/cell.env.bak"


echo
if [[ "$fails" -eq 0 ]]; then echo "provider.test.sh: OK"; else echo "provider.test.sh: $fails FAILED"; exit 1; fi
