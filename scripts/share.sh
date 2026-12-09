#!/bin/sh
# Lays out reeve's plugin folder, share/reeve in an install: the marketplace
# and each provider's plugin, as in this repo. Claude Code reads a plugin
# from a folder in place, so an install that replaces this folder updates
# the plugin with the binary. Only files git tracks go in, so a stray
# .DS_Store can't change the release archives.
# Usage: scripts/share.sh <folder>
set -eu

dest=$1
rm -rf "$dest"
mkdir -p "$dest"
git ls-files -- .claude-plugin providers | grep -E '^(\.claude-plugin|providers/[^/]+/plugin)/' |
	while IFS= read -r f; do
		mkdir -p "$dest/$(dirname "$f")"
		cp "$f" "$dest/$f"
	done
[ -f "$dest/.claude-plugin/marketplace.json" ] || { echo "share: no .claude-plugin/marketplace.json tracked" >&2; exit 1; }
