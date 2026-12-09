#!/bin/sh
# Prepares a release as one commit on a new branch release/<version>: the
# plugin's version, the "Unreleased" entries under a heading of their own,
# and Formula/reeve.rb with the checksums of the archives this tree builds.
# Run again for a version that is already set, it only rewrites the formula.
# Usage: scripts/release-pr.sh <version> <platforms…>
set -eu

version=v${1#v}
shift
case $version in
v[0-9]*.[0-9]*.[0-9]*) ;;
*) echo "release: VERSION must look like 1.2.3, not '${version#v}'" >&2; exit 2 ;;
esac
[ -z "$(git status --porcelain)" ] || { echo "release: commit or stash your changes first" >&2; exit 1; }
tags=$(git ls-remote --tags origin "refs/tags/$version") || { echo "release: couldn't list origin's tags" >&2; exit 1; }
[ -z "$tags" ] || { echo "release: $version is already released" >&2; exit 1; }

manifest=providers/claude/plugin/.claude-plugin/plugin.json
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

if [ "$(sh scripts/release-version.sh)" != "$version" ]; then
	# The entries between "## Unreleased" and the next heading.
	entries=$(awk '/^## /{ on = ($0 == "## Unreleased"); next } on && NF' CHANGELOG.md)
	[ -n "$entries" ] || { echo "release: nothing under \"## Unreleased\" in CHANGELOG.md" >&2; exit 1; }
	awk -v v="${version#v}" '{ print } $0 == "## Unreleased" && !done { print ""; print "## " v; done = 1 }' CHANGELOG.md >"$tmp/changelog"
	mv "$tmp/changelog" CHANGELOG.md
	sed "s/\"version\": *\"[^\"]*\"/\"version\": \"${version#v}\"/" "$manifest" >"$tmp/manifest"
	mv "$tmp/manifest" "$manifest"
fi

sh scripts/release.sh "$version" "$tmp/dist" Formula/reeve.rb "$@"
git switch -c "release/$version"
git add CHANGELOG.md "$manifest" Formula/reeve.rb
git commit -m "chore(release): ${version#v}"
echo "Push release/$version and open a pull request; merging it releases $version."
