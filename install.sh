#!/bin/sh
# Installs reeve, the quality gate for coding agents:
#   curl -fsSL https://raw.githubusercontent.com/sebastian-struecker/reeve/main/install.sh | sh
# REEVE_VERSION picks a release (default: the latest), REEVE_PREFIX the folder
# (default ~/.local), REEVE_BASE_URL where the archives come from.
set -eu

repo=sebastian-struecker/reeve
prefix=${REEVE_PREFIX:-$HOME/.local}

fail() { echo "reeve install: $*" >&2; exit 1; }

case $(uname -s) in
Darwin) os=darwin ;;
Linux) os=linux ;;
*) fail "unsupported system $(uname -s); reeve runs on macOS and Linux" ;;
esac
case $(uname -m) in
x86_64 | amd64) arch=amd64 ;;
arm64 | aarch64) arch=arm64 ;;
*) fail "unsupported CPU $(uname -m)" ;;
esac

if [ -n "${REEVE_BASE_URL:-}" ]; then
	base=$REEVE_BASE_URL
elif [ -n "${REEVE_VERSION:-}" ]; then
	base=https://github.com/$repo/releases/download/$REEVE_VERSION
else
	base=https://github.com/$repo/releases/latest/download
fi

asset=reeve_${os}_${arch}.tar.gz
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
curl -fsSL "$base/$asset" -o "$tmp/$asset" || fail "couldn't download $base/$asset"
curl -fsSL "$base/checksums.txt" -o "$tmp/checksums.txt" || fail "couldn't download $base/checksums.txt"

want=$(awk -v a="$asset" '$2 == a { print $1 }' "$tmp/checksums.txt")
if command -v sha256sum >/dev/null 2>&1; then
	have=$(sha256sum "$tmp/$asset" | awk '{ print $1 }')
else
	have=$(shasum -a 256 "$tmp/$asset" | awk '{ print $1 }')
fi
[ -n "$want" ] && [ "$want" = "$have" ] || fail "checksum mismatch for $asset"

mkdir -p "$tmp/x"
tar -xzf "$tmp/$asset" -C "$tmp/x"

# Renamed into place: a running hook never sees half a binary.
mkdir -p "$prefix/bin"
cp "$tmp/x/bin/reeve" "$prefix/bin/.reeve-new"
chmod 755 "$prefix/bin/.reeve-new"
mv -f "$prefix/bin/.reeve-new" "$prefix/bin/reeve"

# The plugin folder: Claude Code reads the plugin from here, so it follows
# this install. Swapped by renames, so a session starting meanwhile finds
# one. A release from before 0.16 has none.
if [ -d "$tmp/x/share/reeve" ]; then
	mkdir -p "$prefix/share"
	rm -rf "$prefix/share/.reeve-new" "$prefix/share/.reeve-old"
	cp -R "$tmp/x/share/reeve" "$prefix/share/.reeve-new"
	if [ -e "$prefix/share/reeve" ]; then mv "$prefix/share/reeve" "$prefix/share/.reeve-old"; fi
	mv "$prefix/share/.reeve-new" "$prefix/share/reeve"
	rm -rf "$prefix/share/.reeve-old"
else
	echo "note: this release carries no plugin folder; the plugin stays as claude has it" >&2
fi

echo "installed $("$prefix/bin/reeve" version) in $prefix/bin/reeve"
case ":$PATH:" in
*":$prefix/bin:"*) ;;
*) echo "note: $prefix/bin is not on your PATH; add it, for example in ~/.zshrc:"
   echo "    export PATH=\"$prefix/bin:\$PATH\"" ;;
esac
