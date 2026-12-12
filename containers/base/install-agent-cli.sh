#!/bin/sh
# npm ci verifies tarballs against the image's lock. A fresh directory
# prevents a previous install from masking an omitted optional package.
set -eu
locks=/opt/assay/agent-cli
package=@anthropic-ai/claude-code
version=$(node -p "require('$locks/package.json').dependencies['$package']")
if [ "${AGENT_CLI_PACKAGE-$package}" != "$package" ] || [ "${AGENT_CLI_VERSION-$version}" != "$version" ]; then
  echo "This image supports only $package@$version" >&2
  exit 2
fi
case $(uname -m) in
  x86_64) cpu=x64 ;;
  aarch64) cpu=arm64 ;;
  *) echo "Unsupported Linux architecture" >&2; exit 2 ;;
esac
prefix=${NPM_CONFIG_PREFIX:?}
mkdir -p "$prefix/bin" "$prefix/lib/node_modules/@anthropic-ai"
stage=$(mktemp -d "$prefix/lib/agent-cli.XXXXXXXX")
trap 'rm -rf "$stage"' EXIT
cp "$locks/package.json" "$locks/package-lock.json" "$stage/"
(cd "$stage" && npm ci --ignore-scripts --include=optional --no-audit --no-fund)
binary="$stage/node_modules/$package-linux-$cpu/claude"
test -x "$binary" || { echo "Missing verified Linux CLI" >&2; exit 1; }
install -m 0755 "$binary" "$stage/claude"
mv -fT "$stage/claude" "$prefix/bin/claude"
mkdir -p "$prefix/lib/node_modules/$package"
install -m 0644 "$stage/node_modules/$package/package.json" "$prefix/lib/node_modules/$package/package.json"
echo "Installed $package@$version"
