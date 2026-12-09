#!/bin/sh
# Builds the release archives, checksums.txt and the Homebrew formula.
# Usage: scripts/release.sh <version> <dist> <formula> <platforms…>
set -eu

version=$1 dist=$2 formula=$3
shift 3
repo=sebastian-struecker/reeve
go=${GO:-go}

# The release PR carries the formula's checksums and the workflow rebuilds
# the archives after the merge, so the build must not depend on the machine.
toolchain=$(awk '$1 == "toolchain" { print $2 }' go.mod)
[ -n "$toolchain" ] || toolchain=go$(awk '$1 == "go" { print $2 }' go.mod)
export GOTOOLCHAIN="$toolchain" GOFLAGS= GOAMD64=v1 GOARM64=v8.0 CGO_ENABLED=0

case $version in
v[0-9]*) ;;
*) echo "release: VERSION must look like v1.2.3, not '$version'" >&2; exit 2 ;;
esac

# Claude Code updates an installed plugin only when its version changes.
manifest=providers/claude/plugin/.claude-plugin/plugin.json
plugin=$(sed -n 's/.*"version": *"\([^"]*\)".*/\1/p' "$manifest")
if [ "$plugin" != "${version#v}" ]; then
	echo "release: $manifest has version $plugin; set it to ${version#v} and commit before tagging $version" >&2
	exit 1
fi
if ! grep -qx "## ${version#v}" CHANGELOG.md; then
	echo "release: CHANGELOG.md has no \"## ${version#v}\" heading" >&2
	exit 1
fi

if command -v sha256sum >/dev/null 2>&1; then sha() { sha256sum "$@"; }; else sha() { shasum -a 256 "$@"; }; fi

mkdir -p "$dist"
stage=$(mktemp -d)
trap 'rm -rf "$stage"' EXIT
"$go" build -o "$stage/archive" ./scripts/archive
assets=
for p in "$@"; do
	os=${p%/*} arch=${p#*/}
	dir=$stage/$os-$arch
	mkdir -p "$dir/bin"
	GOOS=$os GOARCH=$arch "$go" build -trimpath -buildvcs=false -ldflags "-s -w -X main.version=$version" -o "$dir/bin/reeve" ./cmd/reeve
	cp LICENSE README.md "$dir/"
	sh scripts/share.sh "$dir/share/reeve"
	asset=reeve_${os}_${arch}.tar.gz
	"$stage/archive" "$dist/$asset" "$dir"
	assets="$assets $asset"
done
# shellcheck disable=SC2086 # one word per asset
(cd "$dist" && sha $assets >checksums.txt)

sum() { awk -v a="$1" '$2 == a { print $1 }' "$dist/checksums.txt"; }
block() { # block <os> <arch>: the url and sha256 lines, if that platform was built
	s=$(sum "reeve_$1_$2.tar.gz")
	[ -n "$s" ] || return 0
	printf '      url "https://github.com/%s/releases/download/%s/reeve_%s_%s.tar.gz"\n      sha256 "%s"\n' "$repo" "$version" "$1" "$2" "$s"
}
arch_blocks() { # arch_blocks <os>
	arm=$(block "$1" arm64) intel=$(block "$1" amd64)
	[ -z "$arm" ] || printf '    on_arm do\n%s\n    end\n' "$arm"
	[ -z "$intel" ] || printf '    on_intel do\n%s\n    end\n' "$intel"
}
mac=$(arch_blocks darwin) linux=$(arch_blocks linux)
mkdir -p "$(dirname "$formula")"
{
	printf 'class Reeve < Formula\n'
	printf '  desc "Quality gate for coding agents: guards, checks and a done pipeline"\n'
	printf '  homepage "https://github.com/%s"\n' "$repo"
	printf '  version "%s"\n' "${version#v}"
	printf '  license "MIT"\n\n'
	[ -z "$mac" ] || printf '  on_macos do\n%s\n  end\n\n' "$mac"
	[ -z "$linux" ] || printf '  on_linux do\n%s\n  end\n\n' "$linux"
	printf '  def install\n    bin.install "bin/reeve"\n    share.install "share/reeve"\n  end\n\n'
	printf '  test do\n    assert_match version.to_s, shell_output("#{bin}/reeve version")\n  end\nend\n'
} >"$formula"
echo "release $version:$assets checksums.txt in $dist; formula $formula"
