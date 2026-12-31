#!/usr/bin/env bash
# Copies our addon into the game, or what it saved back out. See addon/README.md.
set -euo pipefail
cd "$(dirname "$0")/.."

: "${WOW_DIR:?set WOW_DIR to the game folder that holds Interface and WTF, such as \"/path/to/World of Warcraft/_forever_\"}"
[ -d "$WOW_DIR/WTF" ] || { echo "no WTF folder in $WOW_DIR: start the game once, or fix WOW_DIR" >&2; exit 1; }
addons="$WOW_DIR/Interface/AddOns"

case "${1:-}" in
install)
	rm -rf "$addons/ForeverHarvest"
	mkdir -p "$addons"
	cp -R addon/ForeverHarvest "$addons/"
	echo "installed in $addons/ForeverHarvest: restart the game"
	;;
harvest)
	# One file for each game account that ran the addon: take the newest.
	saved=$(ls -t "$WOW_DIR"/WTF/Account/*/SavedVariables/ForeverHarvest.lua 2>/dev/null | head -n 1 || true)
	[ -n "$saved" ] || { echo "nothing saved yet: open a vendor in game, then log out or type /reload" >&2; exit 1; }
	mkdir -p addon/harvest
	cp "$saved" addon/harvest/ForeverHarvest.lua
	echo "copied to addon/harvest/ForeverHarvest.lua: commit it"
	;;
remove)
	rm -rf "$addons/ForeverHarvest"
	echo "removed. What it saved stays in WTF."
	;;
*)
	echo "usage: WOW_DIR=<game folder> $0 install|harvest|remove" >&2
	exit 1
	;;
esac
