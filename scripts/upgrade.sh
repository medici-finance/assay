#!/bin/sh
# upgrade.sh — the first `cellctl upgrade` of a machine whose Assay is too old to have that command.
# It fetches the newest release, compares it with the hash that this repository pins, and starts the
# cellctl in it. Nothing is installed here: cellctl asks first, and checks the release's signature too.
#
#   f=$(mktemp) && curl -fsSLo "$f" https://raw.githubusercontent.com/medici-finance/assay/main/scripts/upgrade.sh && sh "$f"
set -eu
stop() { echo "$*" >&2; exit 1; }

case "$(uname -s)-$(uname -m)" in
  Linux-x86_64) platform=linux-amd64 ;;
  Darwin-arm64) platform=darwin-arm64 ;;
  Darwin-x86_64) platform=darwin-amd64 ;;
  *) stop "There is no Assay release for $(uname -s) on $(uname -m)." ;;
esac
[ -z "${SUDO_USER:-}" ] || stop "Type it without sudo, as yourself: it asks for the root password when it needs it."

cache=${XDG_CACHE_HOME:-$HOME/.cache}/assay
mkdir -p "$cache"
curl -fsSLo "$cache/paired-versions.yaml" https://raw.githubusercontent.com/medici-finance/assay/main/plugins/assay/paired-versions.yaml ||
  stop "The list of versions could not be fetched from raw.githubusercontent.com. Let this machine through to it, then type the line again."
name=desk-tools-$platform.tar.gz
# "    linux-amd64:  desk-tools-linux-amd64.tar.gz  v1.2.3 <sha256>"
tag=$(awk -v n="$name" '$2 == n { print $3; exit }' "$cache/paired-versions.yaml")
want=$(awk -v n="$name" '$2 == n { print $4; exit }' "$cache/paired-versions.yaml")
case "$tag" in v[0-9]*) ;; *) stop "The list of versions names no $name." ;; esac
case "$tag$want" in *[!0-9a-z.]*) stop "The list of versions names no $name." ;; esac

dir=$cache/$tag file=$cache/$tag/assets/$name
mkdir -p "$dir/assets"
same() { [ "$( (sha256sum "$file" 2>/dev/null || shasum -a 256 "$file" 2>/dev/null) | cut -d' ' -f1)" = "$want" ]; }
if ! same; then
  url=https://github.com/medici-finance/assay/releases/download/$tag/$name
  echo "Fetching Assay $tag, about 800 MB."
  curl -fL --progress-bar -o "$file" "$url" ||
    stop "This machine could not fetch $url. Let it through to github.com and release-assets.githubusercontent.com, or fetch that file elsewhere, put it at $file and type the line again."
  same || stop "The file that came from $url is not the one that was released. It is not used."
fi
rm -rf "$dir/first"
mkdir "$dir/first"
tar -xzf "$file" -C "$dir/first" ./cellctl ./deskinstall ./upgrade-assay
exec "$dir/first/cellctl" upgrade --to "$tag" "$@"
