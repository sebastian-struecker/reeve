#!/bin/sh
# Prints v<the plugin's version>. With --pending, prints it only when origin
# has no such tag yet: main holds a merged release PR that isn't released.
set -eu

manifest=providers/claude/plugin/.claude-plugin/plugin.json
version=v$(sed -n 's/.*"version": *"\([^"]*\)".*/\1/p' "$manifest")
[ "$version" != v ] || { echo "release: no version in $manifest" >&2; exit 1; }

if [ "${1:-}" = --pending ]; then
	tags=$(git ls-remote --tags origin "refs/tags/$version") || { echo "release: couldn't list origin's tags" >&2; exit 1; }
	[ -z "$tags" ] || exit 0
fi
echo "$version"
