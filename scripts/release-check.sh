#!/bin/sh
# Rebuilds the release of the plugin's version into <dist> and checks that
# Formula/reeve.rb, which the release PR committed, matches it byte for byte.
# Usage: scripts/release-check.sh <dist> <platforms…>
set -eu

dist=$1
shift
version=$(sh scripts/release-version.sh)
formula=$(mktemp)
trap 'rm -f "$formula"' EXIT
sh scripts/release.sh "$version" "$dist" "$formula" "$@" >/dev/null
if ! cmp -s "$formula" Formula/reeve.rb; then
	echo "release check: Formula/reeve.rb doesn't match the $version archives built from this tree:" >&2
	diff Formula/reeve.rb "$formula" >&2 || true
	echo "Run make release-pr VERSION=$version on an up-to-date main and merge that pull request." >&2
	exit 1
fi
echo "release check: Formula/reeve.rb matches the $version archives in $dist"
