#!/bin/sh
# Lays out reeve's plugin folder, share/reeve in an install: the marketplace
# and each provider's plugin, as in this repo. Claude Code reads a plugin
# from a folder in place, so an install that replaces this folder updates
# the plugin with the binary.
# Usage: scripts/share.sh <folder>
set -eu

dest=$1
rm -rf "$dest"
mkdir -p "$dest"
cp -R .claude-plugin "$dest/"
for plugin in providers/*/plugin; do
	mkdir -p "$dest/${plugin%/plugin}"
	cp -R "$plugin" "$dest/$plugin"
done
