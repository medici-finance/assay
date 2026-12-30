# Shared by install.sh and uninstall.sh.
die() { echo "error: $*" >&2; exit 1; }

# choose_context: sets $context from --context, or from the current one after the user types its name.
choose_context() {
  if [ -n "$context" ]; then
    kubectl config get-contexts "$context" >/dev/null 2>&1 || die "no kubectl context named '$context'"
  else
    context=$(kubectl config current-context 2>/dev/null) || die "no current kubectl context; pass --context NAME"
    [ -t 0 ] || die "not a terminal: pass --context NAME to say which cluster (current: $context)"
    local server answer
    server=$(kubectl config view --minify --context "$context" -o jsonpath='{.clusters[0].cluster.server}')
    echo "Cluster: $context ($server)"
    read -r -p "$1 Type the context name to go on: " answer
    [ "$answer" = "$context" ] || die "stopped, nothing changed"
  fi
  k get --raw /version >/dev/null || die "cannot reach cluster '$context'"
}

k() { kubectl --context "$context" "$@"; }

# ours NS: 0 = exists and was made by this installer, 1 = does not exist. Stops if it is someone else's, or if the cluster does not say:
# inside a condition "set -e" does not see that a read failed.
ours() {
  local label
  label=$(k get namespace "$1" --ignore-not-found -o jsonpath='{.metadata.name}/{.metadata.labels.app\.kubernetes\.io/part-of}') ||
    die "cannot read namespace '$1' on cluster '$context', so it is not known what is there; nothing changed"
  case $label in
    "") return 1 ;;
    "$1/assay-fleet") return 0 ;;
    *) die "namespace '$1' exists and does not belong to the fleet; nothing changed" ;;
  esac
}
